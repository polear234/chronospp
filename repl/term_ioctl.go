//go:build linux || darwin || freebsd || netbsd || openbsd

package repl

import (
	"syscall"
	"unsafe"
)

// 终端 ioctl 命令号。syscall 包没导出这些常量，
// 各平台的数值固定，这里按平台给。
// Linux: TCGETS=0x5401, TCSETS=0x5402
// Darwin/BSD: TIOCGETA=0x40487413, TIOCSETA=0x80487414

type termios = syscall.Termios

const (
	ioctlGetTermios = tcgets
	ioctlSetTermios = tcsets
)

func getTermiosImpl(fd int) (*termios, error) {
	var t termios
	_, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd),
		uintptr(ioctlGetTermios), uintptr(unsafe.Pointer(&t)), 0, 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return &t, nil
}

func setTermiosImpl(fd int, t *termios) error {
	_, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd),
		uintptr(ioctlSetTermios), uintptr(unsafe.Pointer(t)), 0, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}
