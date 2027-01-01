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
	"io"
	"os"

	"chronospp/object"
)

// ── crypto 模块 ──────────────────────────
// import "crypto"
//
//	哈希：md5 / sha1 / sha256 / sha512   → 十六进制字符串
//	HMAC：hmacSha256(data, key)         → 十六进制字符串
//	编码：base64Encode / base64Decode / hexEncode / hexDecode
//	随机：randomBytes(n)                → 十六进制字符串
//
// 前后端共用：全部基于 Go 标准库的纯计算，不依赖文件系统/子进程，
// 所以本文件没有 build tag，WASM 里也能用。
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

	def("sha256File", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("sha256File 需要 1 个字符串参数")
		}
		p, ok := args[0].(*object.String)
		if !ok {
			return newError("sha256File 的路径必须是字符串")
		}
		f, err := os.Open(p.Value)
		if err != nil {
			return newError("sha256File 失败: %v", err)
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return newError("sha256File 失败: %v", err)
		}
		return &object.String{Value: hex.EncodeToString(h.Sum(nil))}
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
