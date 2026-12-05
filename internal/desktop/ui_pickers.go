package desktop

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

func (a *AppUI) pickTxtFileAsync() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.Win,
			Title:  "选择要转换的 TXT 文件",
			Filters: []mygo.FileFilter{
				{Name: "文本文件", Extensions: []string{"txt", "utf8", "gbk", "utf-8"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.WS.LoadBookAsync(paths[0])
	}()
}

func (a *AppUI) pickCoverImageAsync() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.Win,
			Title:  "选择封面图片",
			Filters: []mygo.FileFilter{
				{Name: "图片文件", Extensions: []string{"jpg", "jpeg", "png", "webp", "gif"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		info, lerr := a.WS.Service.LoadCoverPreview(paths[0])
		if lerr != nil {
			a.WS.SetToast(lerr.Error(), true)
			return
		}
		a.WS.Lock()
		a.WS.Cover = info
		a.WS.Unlock()
		a.WS.SetToast("已选择封面: "+filepath.Base(paths[0]), false)
	}()
}

func (a *AppUI) pickDirectoryAsync(title string, onPicked func(dir string)) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    a.Win,
			Title:     title,
			Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		onPicked(paths[0])
	}()
}

func (a *AppUI) pickConfigFileAsync() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.Win,
			Title:  "选择 EasyPub config.xml",
			Filters: []mygo.FileFilter{
				{Name: "XML 配置文件", Extensions: []string{"xml"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		cfg, lerr := a.WS.Service.LoadConfigFrom(paths[0])
		if lerr != nil {
			a.WS.SetToast(lerr.Error(), true)
			return
		}
		a.WS.Lock()
		a.WS.Cfg = cfg
		a.WS.AdditionalRegText = strings.Join(cfg.Split.AdditionalReg, "\n")
		a.WS.Unlock()
		if a.Win != nil {
			a.Win.SetAlwaysOnTop(cfg.Advanced.AlwaysOnTop)
		}
		a.WS.SetToast("已加载配置: "+filepath.Base(paths[0]), false)
	}()
}

func (a *AppUI) pickKindleGenAsync() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.Win,
			Title:  "选择 kindlegen 可执行文件",
			Filters: []mygo.FileFilter{
				{Name: "可执行文件", Extensions: []string{"exe"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.WS.Lock()
		a.WS.Cfg.Advanced.KindleGenExe = paths[0]
		a.WS.Unlock()
		a.WS.SetToast("已指定 KindleGen: "+filepath.Base(paths[0]), false)
	}()
}
