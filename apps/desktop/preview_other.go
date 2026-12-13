//go:build !darwin

package main

import (
	"unsafe"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

func nativePreview(unsafe.Pointer, string, string, string, bridge.PreviewBounds) bool { return false }
