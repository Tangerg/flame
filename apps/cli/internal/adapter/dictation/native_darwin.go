//go:build darwin && cgo

package dictation

/*
#cgo LDFLAGS: -framework Foundation -framework AVFoundation -framework Speech
int flameDictate(void);
*/
import "C"

import (
	"os"
	"runtime"
)

const nativeAvailable = true

func init() {
	// Only the child runs a Cocoa event loop. Keep its bootstrap on the main thread.
	if len(os.Args) == 2 && os.Args[1] == HelperArgument {
		runtime.LockOSThread()
	}
}

func RunHelper() int {
	var start [1]byte
	if _, err := os.Stdin.Read(start[:]); err != nil || start[0] != 1 {
		return 1
	}
	return int(C.flameDictate())
}
