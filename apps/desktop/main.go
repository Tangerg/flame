package main

import (
	"errors"
	"log"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

func main() {
	host, err := defaultDesktopHost()
	if err != nil {
		log.Fatal(err)
	}
	options, err := desktopApplicationOptions(host)
	if err != nil {
		log.Fatal(err)
	}
	app := application.New(options)
	window := app.Window.NewWithOptions(desktopWindowOptions())
	shell := nativeShell{
		window: window,
		reveal: func() {
			window.UnMinimise()
			window.Show()
			window.Focus()
		},
		pathOpener:  app.Browser,
		directories: wailsWorkingDirectoryPicker{dialogs: app.Dialog, window: window},
		exports:     wailsExportPicker{dialogs: app.Dialog, window: window},
		notifications: wailsNotifications{
			service: notifications.New(),
			opened: func(target bridge.NotificationTarget) {
				app.Event.Emit(bridge.NotificationOpenedEvent, target)
			},
		},
	}
	if err := host.bind(shell); err != nil {
		log.Fatal(err)
	}
	app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(event *application.ApplicationEvent) {
		if link := host.captureViewLink(event.Context().URL()); link != nil {
			shell.reveal()
			app.Event.Emit(bridge.ViewLinkAvailableEvent, link)
		}
	})
	discardRenderer := func(*application.WindowEvent) {
		if err := nativePreview(window.NativeWindow(), "", "discard", "", bridge.PreviewBounds{}); err != nil {
			log.Printf("desktop host: discard preview: %v", err)
		}
		if err := host.transfer.abort(); err != nil {
			log.Printf("desktop host: discard export: %v", err)
		}
	}
	window.RegisterHook(events.Mac.WebViewDidCommitNavigation, discardRenderer)
	window.RegisterHook(events.Common.WindowClosing, discardRenderer)
	err = errors.Join(app.Run(), host.transfer.abort())
	if err != nil {
		log.Fatal(err)
	}
}
