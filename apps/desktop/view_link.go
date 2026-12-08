package main

import (
	"strings"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

func (d *DesktopHost) captureViewLink(value string) *bridge.ViewLink {
	const prefix = viewReferenceScheme + "://"
	if len(value) > viewReferenceMaximumLength ||
		(!strings.HasPrefix(value, prefix+viewReferenceAuthority+"?") &&
			!strings.HasPrefix(value, prefix+"transcript/message?") &&
			!strings.HasPrefix(value, prefix+"transcript/tool?")) {
		return nil
	}
	captured := &bridge.ViewLink{URL: value}
	d.viewLink.Store(captured)
	return captured
}

func (d *DesktopHost) TakeViewLink() bridge.ViewLink {
	if current := d.viewLink.Swap(nil); current != nil {
		return *current
	}
	return bridge.ViewLink{}
}
