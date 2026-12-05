package main

import (
	"log"
	"os"

	"github.com/buglyz/easypub-mygo/internal/desktop"
	"github.com/egoist/mygo"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/shells/sidebar"
	"github.com/oneo-me/onevra/source/theme"
)

// version 通过 -ldflags "-X main.version=..." 注入。
var version = "0.3.0-mygo"

func main() {
	svc := desktop.NewService(version, "")

	var appUI *desktop.AppUI
	ws := desktop.NewWorkspace(svc, func() {
		if appUI != nil {
			appUI.Invalidate()
		}
	})
	appUI = desktop.NewAppUI(ws)

	// 默认使用 Onevra 温暖浅色主题，可在左下角一键切换深色。
	mygo.Theme.SetSource(mygo.ThemeLight)

	mygo.App.WhenReady(func() {
		shell := sidebar.NewShell(sidebar.ShellOptions{
			Title:              "EasyPub",
			Width:              1160,
			Height:             780,
			MinWidth:           920,
			MinHeight:          640,
			StateKey:           "easypub-sidebar-window",
			LeftWidth:          208,
			LeftMinWidth:       176,
			LeftMaxWidth:       260,
			LeftToggleTrailing: true,
			Theme:              theme.Onevra,
			LeftHeader:         appUI.BuildLeftHeader,
			Left:               appUI.BuildSidebar,
			LeftToolbar:        appUI.BuildLeftToolbar,
			ContentTitle:       appUI.BuildContentTitle,
			Content:            appUI.BuildContent,
			Toasts:             components.ToastOptions{},
		})
		appUI.AttachWindow(shell.Window())

		// 支持命令行传入 TXT 文件或目录直接打开。
		if len(os.Args) > 1 && os.Args[1] != "" {
			ws.ImportPath(os.Args[1])
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatalf("启动 EasyPub 桌面端失败: %v", err)
	}
}
