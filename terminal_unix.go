//go:build darwin || linux

package yaff

import (
	"os"
	"syscall"
	"unsafe"
)

// windowSize matches struct winsize in <sys/ioctl.h>.
type windowSize struct {
	rows, cols, xPixels, yPixels uint16
}

// terminalWidth returns the width of the terminal f, or 0 if f is not one.
func terminalWidth(f *os.File) int {
	// Unlike f.Fd, a RawConn keeps f open for the call and leaves its mode alone.
	conn, err := f.SyscallConn()
	if err != nil {
		return 0
	}
	var size windowSize
	err = conn.Control(func(fd uintptr) {
		//nolint:gosec // G103: the kernel fills size, which outlives the call
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
		if errno != 0 {
			size = windowSize{}
		}
	})
	if err != nil {
		return 0
	}
	return int(size.cols)
}
