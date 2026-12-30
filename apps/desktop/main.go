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
	keepTypedPunctuation()
	var app *application.App
	holdExit := func(resume func()) bool {
		request, held := host.windowExit.hold(resume)
		if held {
			go app.Event.Emit(bridge.WindowExitRequestedEvent, request)
		}
		return held
	}
	options.ShouldQuit = func() bool { return !holdExit(app.Quit) }
	app = application.New(options)
	window := app.Window.NewWithOptions(desktopWindowOptions())
	menu := application.DefaultApplicationMenu()
	for role, reload := range map[application.Role]func(){
		application.Reload: window.Reload, application.ForceReload: window.ForceReload,
	} {
		menu.FindByRole(role).OnClick(func(*application.Context) {
			if !holdExit(reload) {
				reload()
			}
		})
	}
	app.Menu.Set(menu)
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
		host.windowExit.discard()
		if err := nativePreview(window.NativeWindow(), "", "discard", "", bridge.PreviewBounds{}); err != nil {
			log.Printf("desktop host: discard preview: %v", err)
		}
		if err := host.transfer.abort(); err != nil {
			log.Printf("desktop host: discard export: %v", err)
		}
	}
	window.RegisterHook(events.Mac.WebViewDidCommitNavigation, discardRenderer)
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if holdExit(window.Close) {
			event.Cancel()
			return
		}
		discardRenderer(event)
	})
	err = errors.Join(app.Run(), host.transfer.abort())
	if err != nil {
		log.Fatal(err)
	}
}
