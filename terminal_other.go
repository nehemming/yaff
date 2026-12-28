//go:build !darwin && !linux && !windows

package yaff

import "os"

// terminalWidth returns 0: the terminal width is not read on this platform.
func terminalWidth(*os.File) int { return 0 }
