//go:build !js

package interpreter

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"chronospp/object"
)

// ── json 模块 ────────────────────────────
// import "json"
//   json.parse(text)        → 对象
//   json.stringify(obj)     → 紧凑文本
//   json.pretty(obj)        → 缩进文本
//   json.valid(text)        → bool
func newJsonModule() *object.Module {
	env := object.NewEnvironment()

	def := func(name string, fn func(args ...object.Object) object.Object) {
		env.Define(name, &object.Builtin{Fn: fn})
	}

	def("parse", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("json.parse 需要 1 个参数")
		}
		s, ok := args[0].(*object.String)
		if !ok {
			return newError("json.parse 的参数必须是字符串")
		}
		return jsonToObject(s.Value)
	})

	def("stringify", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("json.stringify 需要 1 个参数")
		}
		data, err := json.Marshal(objectToGo(args[0]))
		if err != nil {
			return newError("json.stringify 失败: %v", err)
		}
		return &object.String{Value: string(data)}
	})

	def("pretty", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("json.pretty 需要 1 个参数")
		}
		data, err := json.MarshalIndent(objectToGo(args[0]), "", "  ")
		if err != nil {
			return newError("json.pretty 失败: %v", err)
		}
		return &object.String{Value: string(data)}
	})

	def("valid", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("json.valid 需要 1 个参数")
		}
		s, ok := args[0].(*object.String)
		if !ok {
			return FALSE
		}
		var v any
		return nativeBool(json.Unmarshal([]byte(s.Value), &v) == nil)
	})

	return &object.Module{Name: "json", Env: env, Exports: env.Snapshot()}
}

// ── fs 模块 ──────────────────────────────
// import "fs"
//   读写：read / readBytes / write / writeBytes / append
//   查询：exists / isDir / size / mtime
//   目录：list / mkdir / remove / rename
//   路径：join / base / dir / ext / abs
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
		data, err := os.ReadFile(p)
		if err != nil {
			return newError("fs.read 失败: %v", err)
		}
		return &object.String{Value: string(data)}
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
		if err := os.WriteFile(p.Value, []byte(content.Value), 0o644); err != nil {
			return newError("fs.write 失败: %v", err)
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
		f, err := os.OpenFile(p.Value, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return newError("fs.append 失败: %v", err)
		}
		defer f.Close()
		if _, err := f.WriteString(content.Value); err != nil {
			return newError("fs.append 写入失败: %v", err)
		}
		return &object.Integer{Value: int64(len(content.Value))}
	})

	def("exists", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.exists")
		if errObj != nil {
			return errObj
		}
		_, err := os.Stat(p)
		return nativeBool(err == nil)
	})

	def("isDir", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.isDir")
		if errObj != nil {
			return errObj
		}
		info, err := os.Stat(p)
		if err != nil {
			return FALSE
		}
		return nativeBool(info.IsDir())
	})

	def("size", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.size")
		if errObj != nil {
			return errObj
		}
		info, err := os.Stat(p)
		if err != nil {
			return newError("fs.size 失败: %v", err)
		}
		return &object.Integer{Value: info.Size()}
	})

	// fs.list(dir) → 文件名数组（已排序，不含 . 和 ..）
	def("list", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.list")
		if errObj != nil {
			return errObj
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return newError("fs.list 失败: %v", err)
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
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
		if err := os.MkdirAll(p, 0o755); err != nil {
			return newError("fs.mkdir 失败: %v", err)
		}
		return NIL
	})

	// fs.remove(path) 删除文件或空目录；fs.remove(path, true) 递归删除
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
		var err error
		if recursive {
			err = os.RemoveAll(p.Value)
		} else {
			err = os.Remove(p.Value)
		}
		if err != nil {
			return newError("fs.remove 失败: %v", err)
		}
		return NIL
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
		if err := os.Rename(a.Value, b.Value); err != nil {
			return newError("fs.rename 失败: %v", err)
		}
		return NIL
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
		return &object.String{Value: filepath.Join(parts...)}
	})

	def("base", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.base")
		if errObj != nil {
			return errObj
		}
		return &object.String{Value: filepath.Base(p)}
	})

	def("dir", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.dir")
		if errObj != nil {
			return errObj
		}
		return &object.String{Value: filepath.Dir(p)}
	})

	def("ext", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.ext")
		if errObj != nil {
			return errObj
		}
		return &object.String{Value: filepath.Ext(p)}
	})

	def("abs", func(args ...object.Object) object.Object {
		p, errObj := argPath(args, 1, "fs.abs")
		if errObj != nil {
			return errObj
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return newError("fs.abs 失败: %v", err)
		}
		return &object.String{Value: abs}
	})

	return &object.Module{Name: "fs", Env: env, Exports: env.Snapshot()}
}

// ── crypto 模块 ──────────────────────────
// import "crypto"
//   哈希：md5 / sha1 / sha256 / sha512   → 十六进制字符串
//   HMAC：hmacSha256(data, key)         → 十六进制字符串
//   编码：base64Encode / base64Decode / hexEncode / hexDecode
//   随机：randomBytes(n)                → 十六进制字符串
func newCryptoModule() *object.Module {
	env := object.NewEnvironment()

	def := func(name string, fn func(args ...object.Object) object.Object) {
		env.Define(name, &object.Builtin{Fn: fn})
	}

	strArg := func(args []object.Object) (string, object.Object) {
		if len(args) != 1 {
			return "", newError("需要 1 个字符串参数")
		}
		s, ok := args[0].(*object.String)
		if !ok {
			return "", newError("参数必须是字符串")
		}
		return s.Value, nil
	}

	def("md5", func(args ...object.Object) object.Object {
		s, errObj := strArg(args)
		if errObj != nil {
			return errObj
		}
		sum := md5.Sum([]byte(s))
		return &object.String{Value: hex.EncodeToString(sum[:])}
	})

	def("sha1", func(args ...object.Object) object.Object {
		s, errObj := strArg(args)
		if errObj != nil {
			return errObj
		}
		sum := sha1.Sum([]byte(s))
		return &object.String{Value: hex.EncodeToString(sum[:])}
	})

	def("sha256", func(args ...object.Object) object.Object {
		s, errObj := strArg(args)
		if errObj != nil {
			return errObj
		}
		sum := sha256.Sum256([]byte(s))
		return &object.String{Value: hex.EncodeToString(sum[:])}
	})

	def("sha512", func(args ...object.Object) object.Object {
		s, errObj := strArg(args)
		if errObj != nil {
			return errObj
		}
		sum := sha512.Sum512([]byte(s))
		return &object.String{Value: hex.EncodeToString(sum[:])}
	})

	def("hmacSha256", func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newError("hmacSha256 需要 2 个参数（数据, 密钥）")
		}
		data, ok1 := args[0].(*object.String)
		key, ok2 := args[1].(*object.String)
		if !ok1 || !ok2 {
			return newError("hmacSha256 的参数必须是字符串")
		}
		mac := hmac.New(sha256.New, []byte(key.Value))
		mac.Write([]byte(data.Value))
		return &object.String{Value: hex.EncodeToString(mac.Sum(nil))}
	})

	def("base64Encode", func(args ...object.Object) object.Object {
		s, errObj := strArg(args)
		if errObj != nil {
			return errObj
		}
		return &object.String{Value: base64.StdEncoding.EncodeToString([]byte(s))}
	})

	def("base64Decode", func(args ...object.Object) object.Object {
		s, errObj := strArg(args)
		if errObj != nil {
			return errObj
		}
		data, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return newError("base64 解码失败: %v", err)
		}
		return &object.String{Value: string(data)}
	})

	def("hexEncode", func(args ...object.Object) object.Object {
		s, errObj := strArg(args)
		if errObj != nil {
			return errObj
		}
		return &object.String{Value: hex.EncodeToString([]byte(s))}
	})

	def("hexDecode", func(args ...object.Object) object.Object {
		s, errObj := strArg(args)
		if errObj != nil {
			return errObj
		}
		data, err := hex.DecodeString(s)
		if err != nil {
			return newError("hex 解码失败: %v", err)
		}
		return &object.String{Value: string(data)}
	})

	// crypto.randomBytes(n) → n 字节随机数的十六进制表示（长度 2n）
	def("randomBytes", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("randomBytes 需要 1 个参数")
		}
		n, ok := args[0].(*object.Integer)
		if !ok || n.Value <= 0 {
			return newError("randomBytes 的参数必须是正整数")
		}
		if n.Value > 65536 {
			return newError("randomBytes 最多 65536 字节")
		}
		buf := make([]byte, n.Value)
		if _, err := rand.Read(buf); err != nil {
			return newError("randomBytes 失败: %v", err)
		}
		return &object.String{Value: hex.EncodeToString(buf)}
	})

	return &object.Module{Name: "crypto", Env: env, Exports: env.Snapshot()}
}

var _ = fmt.Sprint
var _ = strings.TrimSpace


// newStreamModule 构造 stream 模块。
//
// 以前 prints << / inputs >> 是语法糖，随时能用。现在收进 stream 模块，
// 要先 import "stream" 才能用 —— 这样它们和其他输入输出能力一样，
// 是显式引入的，不会让初学者误以为 << >> 是普通运算符。
func newStreamModule() *object.Module {
	env := object.NewEnvironment()

	// 这两个标记变量让求值器判断 stream 是否已导入。
	// 真正的 << >> 由 evalStreamExpression 处理，这里只做占位。
	env.Set("__stream_loaded__", &object.Boolean{Value: true})

	return &object.Module{
		Name: "stream",
		Env:  env,
		Exports: map[string]object.Object{
			"__stream_loaded__": &object.Boolean{Value: true},
		},
	}
}
