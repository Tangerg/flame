package main

import (
	"strings"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

func (d *DesktopHost) captureViewLink(value string) *bridge.ViewLink {
	if len(value) > viewReferenceMaximumLength ||
		!strings.HasPrefix(value, viewReferenceScheme+"://"+viewReferenceAuthority+"?") {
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
