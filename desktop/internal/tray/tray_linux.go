//go:build linux

package tray

import (
	"github.com/energye/systray"
)

type Actions struct {
	ShowMain      func()
	ShowSearch    func()
	SaveClipboard func()
	Quit          func()
}

// Start runs the system tray on a dedicated goroutine (StatusNotifier / AppIndicator).
func Start(actions Actions) {
	go systray.Run(func() {
		systray.SetTitle("OpenKnowledge")
		systray.SetTooltip("OpenKnowledge")
		mShow := systray.AddMenuItem("显示主窗口", "Show main window")
		mSearch := systray.AddMenuItem("快速搜索", "Quick search")
		mClip := systray.AddMenuItem("保存剪贴板", "Save clipboard")
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("退出", "Quit")

		mShow.Click(func() {
			if actions.ShowMain != nil {
				actions.ShowMain()
			}
		})
		mSearch.Click(func() {
			if actions.ShowSearch != nil {
				actions.ShowSearch()
			}
		})
		mClip.Click(func() {
			if actions.SaveClipboard != nil {
				actions.SaveClipboard()
			}
		})
		mQuit.Click(func() {
			systray.Quit()
			if actions.Quit != nil {
				actions.Quit()
			}
		})
		systray.SetOnClick(func(menu systray.IMenu) {
			_ = menu
			if actions.ShowMain != nil {
				actions.ShowMain()
			}
		})
	}, func() {})
}

func Stop() {
	systray.Quit()
}
