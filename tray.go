package main

import (
	_ "embed"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var systemTray *application.SystemTray

//go:embed build/appicon.png
var Icon []byte

//go:embed build/darwin/tray.png
var macTemplateIcon []byte

//go:embed build/icon-dark.png
var iconDark []byte

//go:embed build/icon-light.png
var iconLight []byte

func newTray() *application.SystemTray {
	if systemTray == nil {
		systemTray = app.SystemTray.New()
		if runtime.GOOS == "windows" {
			systemTray.OnClick(func() {
				createWindow(app)
			})
		} else {
			systemTray.OnRightClick(func() {
				createWindow(app)
			})
		}

		switch runtime.GOOS {
		case "darwin":
			systemTray.SetTemplateIcon(macTemplateIcon)
		case "windows":
			systemTray.SetIcon(iconLight)
			systemTray.SetDarkModeIcon(iconDark)
		default:
			systemTray.SetIcon(Icon)
		}

		systemTray.SetMenu(menu)

		var open = func() {
			refreshMenu()
			systemTray.OpenMenu()
		}
		if runtime.GOOS == "windows" {
			systemTray.OnRightClick(open)
		} else {
			systemTray.OnClick(open)
		}

	}

	return systemTray
}
