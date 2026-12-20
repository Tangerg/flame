package main

import (
	"embed"
	"io/fs"

	"github.com/Tangerg/flame/apps/desktop/internal/bridge"
	"github.com/Tangerg/flame/packages/local-runtime/webassets"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:assets/web
var assets embed.FS

const (
	defaultWindowWidth  = 1440
	defaultWindowHeight = 900
	minimumWindowWidth  = 1120
	minimumWindowHeight = 720
)

func desktopApplicationOptions(host *DesktopHost) (application.Options, error) {
	distribution, err := fs.Sub(assets, "assets/web")
	if err != nil {
		return application.Options{}, err
	}
	handler, err := webassets.New(distribution.Open)
	if err != nil {
		return application.Options{}, err
	}
	return application.Options{
		Name:        productName,
		Description: productDescription,
		Services:    []application.Service{application.NewServiceWithOptions(host, application.ServiceOptions{MarshalError: bridge.MarshalError})},
		Assets: application.AssetOptions{
			Handler: handler,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	}, nil
}

func desktopWindowBackground() application.RGBA {
	if !systemPrefersDarkAppearance() {
		return application.NewRGB(bootstrapLightRed, bootstrapLightGreen, bootstrapLightBlue)
	}
	return application.NewRGB(bootstrapDarkRed, bootstrapDarkGreen, bootstrapDarkBlue)
}

func desktopWindowOptions() application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:            productName,
		Width:            defaultWindowWidth,
		Height:           defaultWindowHeight,
		MinWidth:         minimumWindowWidth,
		MinHeight:        minimumWindowHeight,
		URL:              "/",
		BackgroundColour: desktopWindowBackground(),
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBar{
				AppearsTransparent:   true,
				HideTitle:            true,
				FullSizeContent:      true,
				UseToolbar:           true,
				HideToolbarSeparator: true,
				// Automatic style resolves a transparent-titlebar window to a 66pt titlebar,
				// placing the controls below the app header. Declare compact style at creation.
				ToolbarStyle: application.MacToolbarStyleUnifiedCompact,
			},
			Appearance: application.NSAppearanceNameAqua,
		},
	}
}
