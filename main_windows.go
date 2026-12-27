package main

import (
	"context"
	"embed"
	"os"

	"github.com/mayankdev-oss/great-sage/internal/vault"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	win "github.com/wailsapp/wails/v2/pkg/options/windows"
	"golang.org/x/sys/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

var user32 = windows.NewLazySystemDLL("user32.dll")
var openDesktop = user32.NewProc("OpenInputDesktop")
var closeDesktop = user32.NewProc("CloseDesktop")

func desktopAvailable() bool {
	h, _, _ := openDesktop.Call(0, 0, 0x0100) // DESKTOP_SWITCHDESKTOP
	if h == 0 {
		return false
	}
	closeDesktop.Call(h)
	return true
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--check-webview" {
		if !webViewReady() {
			os.Exit(12)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "--verify-package" {
		if len(os.Args) != 3 {
			os.Exit(11)
		}
		os.Exit(verifyPackage(os.Args[2]))
	}
	if !webViewReady() {
		msg, _ := windows.UTF16PtrFromString("WebView2 is unavailable. Run Family Vault offline setup to repair it.")
		windows.MessageBox(0, msg, nil, windows.MB_ICONERROR)
		return
	}
	if vault.Initialize() != nil {
		msg, _ := windows.UTF16PtrFromString("Storage libraries missing or invalid. Reinstall the pinned dependencies.")
		windows.MessageBox(0, msg, nil, windows.MB_ICONERROR)
		return
	}
	app := &App{}
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--inprivate --disable-features=msEdgePasswordManager --disable-background-networking")
	err := wails.Run(&options.App{
		Title: "Family Vault", Width: 1060, Height: 740, MinWidth: 840, MinHeight: 670,
		BackgroundColour: options.NewRGB(250, 249, 244),
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []interface{}{app}, OnStartup: app.startup,
		OnShutdown: func(_ context.Context) { app.lock(false) },
		Windows:    &win.Options{OnSuspend: func() { go app.Lock() }, OnResume: func() { go app.Lock() }},
	})
	if err != nil {
		os.Exit(1)
	}
}
