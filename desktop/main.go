package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	appMenu := menu.NewMenu()
	fileMenu := appMenu.AddSubmenu("文件")
	fileMenu.AddText("显示主窗口", keys.CmdOrCtrl("1"), func(_ *menu.CallbackData) {
		app.ShowMainWindow()
	})
	fileMenu.AddText("快速搜索", keys.CmdOrCtrl("k"), func(_ *menu.CallbackData) {
		app.ShowQuickSearch()
	})
	fileMenu.AddText("保存剪贴板", keys.CmdOrCtrl("s"), func(_ *menu.CallbackData) {
		_, _ = app.SaveClipboard()
	})
	fileMenu.AddText("切换悬浮球", nil, func(_ *menu.CallbackData) {
		_ = app.ToggleBallMode()
	})
	fileMenu.AddSeparator()
	fileMenu.AddText("横铺 800×600", nil, func(_ *menu.CallbackData) {
		_ = app.ApplyLayoutMode("landscape")
	})
	fileMenu.AddText("竖向 400×600", nil, func(_ *menu.CallbackData) {
		_ = app.ApplyLayoutMode("portrait")
	})
	fileMenu.AddSeparator()
	fileMenu.AddText("隐藏窗口", keys.Key("escape"), func(_ *menu.CallbackData) {
		app.HideWindow()
	})
	fileMenu.AddText("退出", keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
		if app.ctx != nil {
			runtime.Quit(app.ctx)
		}
	})

	err := wails.Run(&options.App{
		Title:             "OpenKnowledge",
		Width:             800,
		Height:            600,
		MinWidth:          48,
		MinHeight:         48,
		Frameless:         true, // custom chrome + true floating ball
		DisableResize:     true, // layout/ball size set in code; resize edges steal ball drag
		HideWindowOnClose: true,
		Menu:              appMenu,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 245, G: 248, B: 252, A: 0},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent:              true,
			WindowIsTranslucent:               true,
			DisableFramelessWindowDecorations: true, // no aero shadow / rounded chrome fighting the ball
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
