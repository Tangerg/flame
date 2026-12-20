//go:build !darwin

package main

import (
	"errors"
	"unsafe"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

func nativePreview(_ unsafe.Pointer, _ string, action string, _ string, _ bridge.PreviewBounds) error {
	if action == "discard" {
		return nil
	}
	return bridge.Reject(bridge.PreviewUnavailable, errors.New("desktop host: no native browser available"))
}
