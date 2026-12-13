package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
#include <stdbool.h>
bool flamePreview(void *,const char *,const char *,const char *,double,double,double,double);
*/
import "C"

import (
	"unsafe"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

func nativePreview(window unsafe.Pointer, id, action, value string, bounds bridge.PreviewBounds) bool {
	key, command, data := C.CString(id), C.CString(action), C.CString(value)
	defer C.free(unsafe.Pointer(key))
	defer C.free(unsafe.Pointer(command))
	defer C.free(unsafe.Pointer(data))
	return bool(C.flamePreview(window, key, command, data, C.double(bounds.X), C.double(bounds.Y), C.double(bounds.Width), C.double(bounds.Height)))
}
