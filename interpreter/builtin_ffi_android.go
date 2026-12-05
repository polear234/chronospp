//go:build android

package interpreter

import "errors"

// Android 版本不使用 purego（它在该平台需要 cgo，而交叉编译环境没有）。
// 手机上的 FFI 调用意义有限，这里提供空实现，调用时明确报错。

var errFFIUnsupported = errors.New("ffi 在 Android 环境不可用")

func ffiDlopen(name string) (uintptr, error) {
	return 0, errFFIUnsupported
}

func ffiDlsym(handle uintptr, name string) (uintptr, error) {
	return 0, errFFIUnsupported
}

func ffiRegisterLibFunc(fptr interface{}, handle uintptr, name string) {}

func ffiSyscallN(fptr uintptr, args ...uintptr) (uintptr, uintptr, uintptr) {
	return 0, 0, 0
}
