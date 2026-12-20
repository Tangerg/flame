package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
#include "preview_darwin.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

func nativePreview(window unsafe.Pointer, id, action, value string, bounds bridge.PreviewBounds) error {
	key, command, data := C.CString(id), C.CString(action), C.CString(value)
	defer C.free(unsafe.Pointer(key))
	defer C.free(unsafe.Pointer(command))
	defer C.free(unsafe.Pointer(data))
	switch C.flamePreview(window, key, command, data, C.double(bounds.X), C.double(bounds.Y), C.double(bounds.Width), C.double(bounds.Height)) {
	case C.FlamePreviewOK:
		return nil
	case C.FlamePreviewMissing:
		return bridge.Reject(bridge.PreviewMissing, errors.New("desktop host: browser view is no longer available"))
	case C.FlamePreviewDenied:
		return bridge.Reject(bridge.NavigationDenied, errors.New("desktop host: browser navigation denied"))
	case C.FlamePreviewUnavailable:
		if action == "open" {
			return bridge.Reject(bridge.PreviewUnavailable, errors.New("desktop host: could not create a private browser view"))
		}
		if action == "discard" {
			return nil
		}
		return errShellUnbound
	default:
		return errors.New("desktop host: unknown browser result")
	}
}
