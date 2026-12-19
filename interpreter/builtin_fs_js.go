//go:build js

package interpreter

import (
	"path"
	"sort"
	"strings"

	"chronospp/object"
)

// newFsModule WASM 版：用内存虚拟文件系统，让前后端同一份代码能读写「文件」。
//
// 浏览器没有本地文件系统权限，但全栈代码里经常有
//   fs.exists(p) / fs.read(p) / fs.write(p, ...)
// 这种调用。原生版走真实磁盘；这里用内存 map 模拟，语义尽量对齐：
//   - 路径统一用 / 分隔（Windows 反斜杠会被转成 /）
//   - write 覆盖、append 追加、remove 删除
//   - exists / isDir / list / mkdir / size 都能用
//   - join / base / dir / ext 与原生版一致
//
// 注意：内存文件不持久化，刷新页面即清空。要持久化可以导出字符串
// 存 localStorage —— 或者用宿主注入的桥接函数（见 README）。
var vfs = map[string]string{}

// vfsDirs 记录显式 mkdir 过的目录（即使里面没有文件也要能 list）
var vfsDirs = map[string]bool{}

func vfsNorm(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = path.Clean(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

func vfsParentDirs(p string) []string {
	var out []string
	dir := path.Dir(p)
	for dir != "/" && dir != "." {
		out = append(out, dir)
		dir = path.Dir(dir)
	}
	return out
}

func newFsModule() *object.Module {
	env := object.NewEnvironment()

	def := func(name string, fn func(args ...object.Object) object.Object) {
		env.Define(name, &object.Builtin{Fn: fn})
	}

	argPath := func(args []object.Object, n int, fn string) (string, object.Object) {
		if len(args) != n {
			return "", newError("%s 需要 %d 个参数", fn, n)
		}
		s, ok := args[0].(*object.String)
		if !ok {
			return "", newError("%s 的路径必须是字符串", fn)
		}
		return s.Value, nil
	}

	def("read", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.read")
		if errObj != nil {
			return errObj
		}
		np := vfsNorm(p)
		v, ok := vfs[np]
		if !ok {
			return newError("fs.read 失败: 文件不存在: %s", p)
		}
		return &object.String{Value: v}
	})

	def("write", func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newError("fs.write 需要 2 个参数（路径, 内容）")
		}
		p, ok1 := args[0].(*object.String)
		content, ok2 := args[1].(*object.String)
		if !ok1 || !ok2 {
			return newError("fs.write 的参数必须是字符串")
		}
		np := vfsNorm(p.Value)
		vfs[np] = content.Value
		for _, d := range vfsParentDirs(np) {
			vfsDirs[d] = true
		}
		return &object.Integer{Value: int64(len(content.Value))}
	})

	def("append", func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newError("fs.append 需要 2 个参数（路径, 内容）")
		}
		p, ok1 := args[0].(*object.String)
		content, ok2 := args[1].(*object.String)
		if !ok1 || !ok2 {
			return newError("fs.append 的参数必须是字符串")
		}
		np := vfsNorm(p.Value)
		vfs[np] += content.Value
		for _, d := range vfsParentDirs(np) {
			vfsDirs[d] = true
		}
		return &object.Integer{Value: int64(len(content.Value))}
	})

	def("exists", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.exists")
		if errObj != nil {
			return errObj
		}
		np := vfsNorm(p)
		if _, ok := vfs[np]; ok {
			return TRUE
		}
		return nativeBool(vfsDirs[np])
	})

	def("isDir", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.isDir")
		if errObj != nil {
			return errObj
		}
		np := vfsNorm(p)
		return nativeBool(vfsDirs[np])
	})

	def("size", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.size")
		if errObj != nil {
			return errObj
		}
		np := vfsNorm(p)
		v, ok := vfs[np]
		if !ok {
			return newError("fs.size 失败: 文件不存在: %s", p)
		}
		return &object.Integer{Value: int64(len(v))}
	})

	def("list", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.list")
		if errObj != nil {
			return errObj
		}
		dir := vfsNorm(p)
		if dir != "/" && !vfsDirs[dir] {
			return newError("fs.list 失败: 目录不存在: %s", p)
		}
		seen := map[string]bool{}
		for f := range vfs {
			if path.Dir(f) == dir {
				seen[path.Base(f)] = true
			}
		}
		for d := range vfsDirs {
			if path.Dir(d) == dir {
				seen[path.Base(d)] = true
			}
		}
		names := make([]string, 0, len(seen))
		for n := range seen {
			names = append(names, n)
		}
		sort.Strings(names)
		out := make([]object.Object, len(names))
		for i, n := range names {
			out[i] = &object.String{Value: n}
		}
		return &object.Array{Elements: out}
	})

	def("mkdir", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.mkdir")
		if errObj != nil {
			return errObj
		}
		np := vfsNorm(p)
		vfsDirs[np] = true
		for _, d := range vfsParentDirs(np) {
			vfsDirs[d] = true
		}
		return NIL
	})

	def("remove", func(args ...object.Object) object.Object {
		if len(args) < 1 || len(args) > 2 {
			return newError("fs.remove 需要 1-2 个参数")
		}
		p, ok := args[0].(*object.String)
		if !ok {
			return newError("fs.remove 的路径必须是字符串")
		}
		recursive := false
		if len(args) == 2 {
			if b, ok := args[1].(*object.Boolean); ok {
				recursive = b.Value
			}
		}
		np := vfsNorm(p.Value)
		if _, ok := vfs[np]; ok {
			delete(vfs, np)
			return NIL
		}
		if vfsDirs[np] {
			if !recursive {
				// 非递归时只删空目录
				for f := range vfs {
					if strings.HasPrefix(f, np+"/") {
						return newError("fs.remove 失败: 目录非空: %s", p.Value)
					}
				}
			} else {
				for f := range vfs {
					if strings.HasPrefix(f, np+"/") {
						delete(vfs, f)
					}
				}
			}
			for d := range vfsDirs {
				if d == np || strings.HasPrefix(d, np+"/") {
					delete(vfsDirs, d)
				}
			}
			return NIL
		}
		return newError("fs.remove 失败: 路径不存在: %s", p.Value)
	})

	def("rename", func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newError("fs.rename 需要 2 个参数（旧, 新）")
		}
		a, ok1 := args[0].(*object.String)
		b, ok2 := args[1].(*object.String)
		if !ok1 || !ok2 {
			return newError("fs.rename 的参数必须是字符串")
		}
		na, nb := vfsNorm(a.Value), vfsNorm(b.Value)
		if v, ok := vfs[na]; ok {
			delete(vfs, na)
			vfs[nb] = v
			for _, d := range vfsParentDirs(nb) {
				vfsDirs[d] = true
			}
			return NIL
		}
		return newError("fs.rename 失败: 文件不存在: %s", a.Value)
	})

	def("join", func(args ...object.Object) object.Object {
		parts := make([]string, 0, len(args))
		for _, a := range args {
			s, ok := a.(*object.String)
			if !ok {
				return newError("fs.join 的参数必须是字符串")
			}
			parts = append(parts, s.Value)
		}
		return &object.String{Value: path.Join(parts...)}
	})

	def("base", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.base")
		if errObj != nil {
			return errObj
		}
		return &object.String{Value: path.Base(vfsNorm(p))}
	})

	def("dir", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.dir")
		if errObj != nil {
			return errObj
		}
		return &object.String{Value: path.Dir(vfsNorm(p))}
	})

	def("ext", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.ext")
		if errObj != nil {
			return errObj
		}
		return &object.String{Value: path.Ext(p)}
	})

	def("abs", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.abs")
		if errObj != nil {
			return errObj
		}
		return &object.String{Value: vfsNorm(p)}
	})

	return &object.Module{Name: "fs", Env: env, Exports: env.Snapshot()}
}
