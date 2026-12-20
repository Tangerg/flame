package main

import (
	"crypto/rand"
	"errors"
	"strings"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

func (d *DesktopHost) OpenBrowserPreview() (string, error) {
	if d.shell == nil {
		return "", errShellUnbound
	}
	id := rand.Text()
	if err := nativePreview(d.shell.window.NativeWindow(), id, "open", bridge.PreviewChangedEvent, bridge.PreviewBounds{}); err != nil {
		return "", err
	}
	return id, nil
}

func (d *DesktopHost) PlaceBrowserPreview(id string, bounds bridge.PreviewBounds) error {
	if err := bridge.ValidatePreviewBounds(bounds); err != nil {
		return bridge.Reject(bridge.InvalidArgs, err)
	}
	return d.preview(id, "place", "", bounds)
}

func (d *DesktopHost) ControlBrowserPreview(id string, command bridge.PreviewCommand, value string) error {
	switch command {
	case bridge.Navigate, bridge.Find:
		if len(value) > 8192 || strings.ContainsRune(value, 0) {
			return bridge.Reject(bridge.InvalidArgs, errors.New("desktop host: invalid browser input"))
		}
	case bridge.Back, bridge.Forward, bridge.Reload, bridge.Stop, bridge.Selection, bridge.Screenshot, bridge.Close:
		if value != "" {
			return bridge.Reject(bridge.InvalidArgs, errors.New("desktop host: unexpected browser command value"))
		}
	default:
		return bridge.Reject(bridge.InvalidArgs, errors.New("desktop host: invalid browser command"))
	}
	return d.preview(id, string(command), value, bridge.PreviewBounds{})
}

func (d *DesktopHost) preview(id, command, value string, bounds bridge.PreviewBounds) error {
	if d.shell == nil {
		return errShellUnbound
	}
	if id == "" || strings.ContainsRune(id, 0) {
		return bridge.Reject(bridge.InvalidArgs, errors.New("desktop host: invalid browser view id"))
	}
	return nativePreview(d.shell.window.NativeWindow(), id, command, value, bounds)
}
