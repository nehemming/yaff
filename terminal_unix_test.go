//go:build darwin || linux

package yaff

import (
	"os"
	"syscall"
	"testing"
	"unsafe"
)

func ioctl(f *os.File, request uintptr, arg unsafe.Pointer) syscall.Errno {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), request, uintptr(arg))
	return errno
}

func TestOutputWidth_Terminal(t *testing.T) {
	t.Parallel()
	tty := openTerminal(t)
	for _, tc := range []struct {
		cols uint16
		want int
	}{
		{132, 132},
		{0, defaultWidth}, // a terminal that does not know its size
	} {
		size := windowSize{rows: 24, cols: tc.cols}
		if errno := ioctl(tty, syscall.TIOCSWINSZ, unsafe.Pointer(&size)); errno != 0 {
			t.Fatalf("setting the size: %v", errno)
		}
		if got := outputWidth(tty); got != tc.want {
			t.Errorf("terminal %d wide: got %d, want %d", tc.cols, got, tc.want)
		}
	}
}
