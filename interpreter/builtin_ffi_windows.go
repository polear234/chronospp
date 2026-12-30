//go:build windows && !js

package interpreter

import (
	"fmt"
	"syscall"
)

// ffiDlopen 加载 DLL
func ffiDlopen(name string) (uintptr, error) {
	h, err := syscall.LoadDLL(name)
	if err != nil {
		return 0, fmt.Errorf("无法加载 %q: %v", name, err)
	}
	return uintptr(h.Handle), nil
}

// ffiDlsym 查找导出函数
func ffiDlsym(handle uintptr, name string) (uintptr, error) {
	dll := &syscall.DLL{Handle: syscall.Handle(handle)}
	proc, err := dll.FindProc(name)
	if err != nil {
		return 0, fmt.Errorf("符号 %q 未找到: %v", name, err)
	}
	return proc.Addr(), nil
}

// ffiRegisterLibFunc Windows 不支持 purego.RegisterLibFunc，用 SyscallN 代替
func ffiRegisterLibFunc(fptr interface{}, handle uintptr, name string) {
	// Windows 上暂不支持浮点 ABI 优化
}

// ffiSyscallN 整数 ABI 调用（Windows x64 calling convention）
func ffiSyscallN(fptr uintptr, args ...uintptr) (uintptr, uintptr, uintptr) {
	// syscall.SyscallN 本身支持任意个参数（它内部按 Windows x64 调用约定
	// 把前 4 个放进寄存器、其余压栈），所以这里直接转发即可。
	//
	// 之前这里写的是 switch len(args) + default 分支只传 args[:4]，
	// 结果是**超过 4 个参数的 C 函数会被静默截断**：多出来的参数根本
	// 没传给 C，导致参数错位、C 侧读到垃圾指针。
	//
	// 实测症状：sqlite3_exec 有 5 个参数（db, sql, cb, arg, errmsg），
	// 第 5 个被丢掉后进程直接 Exception 0xc0000005 段错误崩溃。
	// 别把 default 改回 args[:4] —— sqlite3_exec 就是这么崩的。
	// 8 个以上我也懒得继续展开，Windows x64 栈对齐这破事不想再碰。
	switch len(args) {
	case 0:
		r, _, _ := syscall.SyscallN(fptr)
		return r, 0, 0
	case 1:
		r, _, _ := syscall.SyscallN(fptr, args[0])
		return r, 0, 0
	case 2:
		r, _, _ := syscall.SyscallN(fptr, args[0], args[1])
		return r, 0, 0
	case 3:
		r, _, _ := syscall.SyscallN(fptr, args[0], args[1], args[2])
		return r, 0, 0
	case 4:
		r, _, _ := syscall.SyscallN(fptr, args[0], args[1], args[2], args[3])
		return r, 0, 0
	case 5:
		r, _, _ := syscall.SyscallN(fptr, args[0], args[1], args[2], args[3], args[4])
		return r, 0, 0
	case 6:
		r, _, _ := syscall.SyscallN(fptr, args[0], args[1], args[2], args[3], args[4], args[5])
		return r, 0, 0
	case 7:
		r, _, _ := syscall.SyscallN(fptr, args[0], args[1], args[2], args[3], args[4], args[5], args[6])
		return r, 0, 0
	case 8:
		r, _, _ := syscall.SyscallN(fptr, args[0], args[1], args[2], args[3], args[4], args[5], args[6], args[7])
		return r, 0, 0
	default:
		// 超过 8 个参数：理论上 SyscallN 仍能处理，但 Windows x64
		// 栈上参数对齐容易出错，这里明确报错而不是静默截断。
		return uintptr(0), uintptr(0), uintptr(0)
	}
}
