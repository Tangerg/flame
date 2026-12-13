package main

import (
	"crypto/rand"
	"errors"
	"math"
	"strings"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
)

func (d *DesktopHost) OpenBrowserPreview() (string, error) {
	if d.shell == nil {
		return "", errShellUnbound
	}
	id := rand.Text()
	if !nativePreview(d.shell.window.NativeWindow(), id, "open", bridge.PreviewChangedEvent, bridge.PreviewBounds{}) {
		return "", errors.New("desktop host: could not create a private browser view")
	}
	return id, nil
}

func (d *DesktopHost) PlaceBrowserPreview(id string, bounds bridge.PreviewBounds) error {
	for _, value := range []float64{bounds.X, bounds.Y, bounds.Width, bounds.Height} {
		if math.IsInf(value, 0) || math.IsNaN(value) || value < 0 {
			return errors.New("desktop host: invalid preview bounds")
		}
	}
	return d.preview(id, "place", "", bounds)
}

func (d *DesktopHost) ControlBrowserPreview(id string, command bridge.PreviewCommand, value string) error {
	switch command {
	case bridge.Navigate, bridge.Find:
		if len(value) > 8192 || strings.ContainsRune(value, 0) {
			return errors.New("desktop host: invalid browser input")
		}
	case bridge.Back, bridge.Forward, bridge.Reload, bridge.Stop, bridge.Selection, bridge.Screenshot, bridge.Close:
		value = ""
	default:
		return errors.New("desktop host: invalid browser command")
	}
	return d.preview(id, string(command), value, bridge.PreviewBounds{})
}

func (d *DesktopHost) preview(id, command, value string, bounds bridge.PreviewBounds) error {
	if d.shell == nil {
		return errShellUnbound
	}
	if id == "" || strings.ContainsRune(id, 0) || !nativePreview(d.shell.window.NativeWindow(), id, command, value, bounds) {
		return errors.New("desktop host: browser view or action unavailable")
	}
	return nil
}
