package yaff

import (
	"os"
	"syscall"
	"unsafe"
)

// consoleInfo matches CONSOLE_SCREEN_BUFFER_INFO in the Windows console API.
type consoleInfo struct {
	bufferWidth, bufferHeight int16
	cursorX, cursorY          int16
	attributes                uint16
	left, top, right, bottom  int16
	maxWidth, maxHeight       int16
}

// kernel32.dll is always loaded from the system directory.
var getConsoleScreenBufferInfo = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleScreenBufferInfo")

// terminalWidth returns the width of the console f, or 0 if f is not one.
func terminalWidth(f *os.File) int {
	conn, err := f.SyscallConn()
	if err != nil {
		return 0
	}
	width := 0
	err = conn.Control(func(fd uintptr) {
		var info consoleInfo
		//nolint:gosec // G103: Windows fills info, which outlives the call
		ok, _, _ := getConsoleScreenBufferInfo.Call(fd, uintptr(unsafe.Pointer(&info)))
		if ok != 0 {
			width = int(info.right) - int(info.left) + 1
		}
	})
	if err != nil {
		return 0
	}
	return width
}
