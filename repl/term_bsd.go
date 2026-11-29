//go:build darwin || freebsd || netbsd || openbsd

package repl

const (
	tcgets = 0x40487413
	tcsets = 0x80487414
)
