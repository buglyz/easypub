package desktop

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"github.com/oneo-me/onevra/source/shells/sidebar"
)

const (
	PageOverview = "overview"
	PageChapters = "chapters"
	PageStyle    = "style"
	PageBatch    = "batch"
	PageSettings = "settings"
)

// AppUI 持有侧边导航工作台的布局参数、控件状态与窗口引用。
type AppUI struct {
	WS  *Workspace
	Win *mygo.Window

	chaptersSplitWidth float32
	styleSplitWidth    float32

	chapterListState components.ListState
	selectedChapIdx  int
	batchListState   components.ListState

	previewModeTab int // 0=排版预览, 1=原始行号

	mu          sync.Mutex
	coverPath   string
	coverBitmap *ui.Bitmap

	lastToastSeq int
	darkMode     bool
}

// NewAppUI 创建 Native UI 视图控制器。
func NewAppUI(ws *Workspace) *AppUI {
	return &AppUI{
		WS:                 ws,
		chaptersSplitWidth: 290,
		styleSplitWidth:    330,
		selectedChapIdx:    -1,
	}
}

// AttachWindow 绑定主窗口并挂载拖放与关闭生命周期。
func (a *AppUI) AttachWindow(win *mygo.Window) {
	a.Win = win
	a.WS.Lock()
	alwaysOnTop := a.WS.Cfg.Advanced.AlwaysOnTop
	a.WS.Unlock()
	if alwaysOnTop {
		win.SetAlwaysOnTop(true)
	}

	win.OnFileDrop(func(e *mygo.FileDropEvent) {
		if len(e.Paths) == 0 {
			return
		}
		a.WS.ImportPath(e.Paths[0])
	})

	win.OnClosed(func() {
		a.WS.Close()
		mygo.App.Quit()
	})
}

// Invalidate 通知窗口重绘并同步任务栏进度条。
func (a *AppUI) Invalidate() {
	if a.Win == nil {
		return
	}
	a.WS.Lock()
	running := a.WS.Batch.Running
	done := a.WS.Batch.Done
	total := a.WS.Batch.Total
	busy := a.WS.Busy
	a.WS.Unlock()

	if running && total > 0 {
		a.Win.SetProgressBar(mygo.ProgressBar{
			State: mygo.ProgressNormal,
			Value: float64(done) / float64(total),
		})
	} else if busy {
		a.Win.SetProgressBar(mygo.ProgressBar{State: mygo.ProgressIndeterminate})
	} else {
		a.Win.SetProgressBar(mygo.ProgressBar{State: mygo.ProgressNone})
	}
	a.Win.Invalidate()
}

// BuildLeftHeader 渲染侧边栏顶部应用品牌标识。
func (a *AppUI) BuildLeftHeader(c *ui.Context) {
	th := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
		components.Icon(c, lucide.Book()).Width(15).Height(15).TextColor(th.Accent)
		ui.Text(c, "EasyPub").FontSize(13).Bold().TextColor(th.Text)
	})
}

// BuildSidebar 渲染左侧导航栏（单本制作 / 效率与配置）。
func (a *AppUI) BuildSidebar(c *ui.Context) {
	th := c.Theme()
	a.WS.Lock()
	active := a.WS.ActivePage
	chapCount := 0
	for _, ch := range a.WS.Chapters {
		if ch.State == "normal" {
			chapCount++
		}
	}
	batchRunning := a.WS.Batch.Running
	batchDone := a.WS.Batch.Done
	batchTotal := a.WS.Batch.Total
	a.WS.Unlock()

	ui.Scroll(c).Fill().Padding(sidebar.HeaderHeight(c)+6, 10, 12, 10).Children(func() {
		components.Sidebar(c).FillWidth().Children(func() {
			components.SidebarSection(c, "单本制作", func() {
				if components.SidebarItem(c, "书籍概览", lucide.Book(), active == PageOverview).Clicked() {
					a.setActivePage(PageOverview)
				}

				chapItem := components.SidebarItemWithSlots(c, "章节校对", active == PageChapters,
					func(c *ui.Context, sz float32) {
						components.Icon(c, lucide.List()).Width(sz).Height(sz)
					},
					func(c *ui.Context, _ float32) {
						if chapCount > 0 {
							ui.Text(c, fmt.Sprintf("%d", chapCount)).FontSize(11).TextColor(th.TextMuted)
						}
					},
				)
				if chapItem.Clicked() {
					a.setActivePage(PageChapters)
				}

				if components.SidebarItem(c, "排版样式", lucide.Type(), active == PageStyle).Clicked() {
					a.setActivePage(PageStyle)
				}
			})

			components.SidebarSection(c, "效率与配置", func() {
				batchItem := components.SidebarItemWithSlots(c, "批量转换", active == PageBatch,
					func(c *ui.Context, sz float32) {
						components.Icon(c, lucide.Layers()).Width(sz).Height(sz)
					},
					func(c *ui.Context, _ float32) {
						if batchRunning && batchTotal > 0 {
							ui.Text(c, fmt.Sprintf("%d/%d", batchDone, batchTotal)).FontSize(10.5).TextColor(th.Accent)
						}
					},
				)
				if batchItem.Clicked() {
					a.setActivePage(PageBatch)
				}

				if components.SidebarItem(c, "偏好设置", lucide.Settings(), active == PageSettings).Clicked() {
					a.setActivePage(PageSettings)
				}
			})
		})
	})
}

// BuildLeftToolbar 渲染侧边栏底部工具条（明暗主题、置顶、保存配置）。
func (a *AppUI) BuildLeftToolbar(c *ui.Context) {
	a.WS.Lock()
	onTop := a.WS.Cfg.Advanced.AlwaysOnTop
	a.WS.Unlock()

	themeIcon := lucide.Moon()
	themeTip := "切换深色主题"
	if a.darkMode {
		themeIcon = lucide.Sun()
		themeTip = "切换浅色主题"
	}
	if sidebar.IconButton(c, themeIcon, themeTip).Clicked() {
		a.darkMode = !a.darkMode
		if a.darkMode {
			mygo.Theme.SetSource(mygo.ThemeDark)
		} else {
			mygo.Theme.SetSource(mygo.ThemeLight)
		}
	}

	pinIcon := lucide.Pin()
	pinTip := "窗口置顶"
	if onTop {
		pinIcon = lucide.PinOff()
		pinTip = "取消置顶"
	}
	if sidebar.IconButton(c, pinIcon, pinTip).Clicked() {
		next := !onTop
		a.WS.Lock()
		a.WS.Cfg.Advanced.AlwaysOnTop = next
		a.WS.Unlock()
		if a.Win != nil {
			a.Win.SetAlwaysOnTop(next)
		}
	}

	ui.Spacer(c)

	if sidebar.IconButton(c, lucide.Save(), "保存当前配置到 config.xml").Clicked() {
		a.saveCurrentConfig()
	}
}

// BuildContentTitle 渲染主内容区顶部简洁标题与全局快捷主按钮。
func (a *AppUI) BuildContentTitle(c *ui.Context) {
	th := c.Theme()
	a.WS.Lock()
	active := a.WS.ActivePage
	book := a.WS.Book
	busy := a.WS.Busy
	a.WS.Unlock()

	pageTitle := pageTitleFor(active)

	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).PaddingRight(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Grow(1).Shrink(1).Children(func() {
			ui.Text(c, pageTitle).FontSize(13.5).Bold().TextColor(th.Text)
			if book != nil && active != PageBatch && active != PageSettings {
				ui.Text(c, "·").TextColor(th.TextMuted)
				ui.Text(c, book.FileName).FontSize(12).TextColor(th.TextMuted).MaxWidth(280).TruncateMiddle()
			}
		})

		if active == PageOverview || active == PageChapters || active == PageStyle {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
				if components.Button(c, "导入 TXT", components.ButtonToolbar).Height(26).FontSize(12).Disabled(busy).Clicked() {
					a.pickTxtFileAsync()
				}
				convLabel := "生成 EPUB"
				if busy {
					convLabel = "处理中..."
				}
				if components.Button(c, convLabel, components.ButtonPrimary).Height(26).FontSize(12).Disabled(book == nil || busy).Clicked() {
					a.WS.StartConvertAsync()
				}
			})
		}
	})
}

// BuildContent 渲染右侧聚焦主画布与辅助弹窗。
func (a *AppUI) BuildContent(c *ui.Context) {
	a.flushPendingToast(c)

	th := c.Theme()
	a.WS.Lock()
	active := a.WS.ActivePage
	a.WS.Unlock()

	ui.Column(c).Fill().Background(th.Background).PaddingTop(sidebar.HeaderHeight(c)).Children(func() {
		ui.Divider(c)
		ui.Box(c).FillWidth().Grow(1).Children(func() {
			switch active {
			case PageChapters:
				a.viewChaptersPage(c)
			case PageStyle:
				a.viewStylePage(c)
			case PageBatch:
				a.viewBatchPage(c)
			case PageSettings:
				a.viewSettingsPage(c)
			default:
				a.viewOverviewPage(c)
			}
		})
	})

	a.viewInsertChapterDialog(c)
	a.viewSplitRuleDialog(c)
}

func (a *AppUI) setActivePage(page string) {
	a.WS.Lock()
	a.WS.ActivePage = page
	a.WS.Unlock()
}

func (a *AppUI) flushPendingToast(c *ui.Context) {
	a.WS.Lock()
	seq := a.WS.ToastSeq
	msg := a.WS.ToastMessage
	isErr := a.WS.ToastIsError
	a.WS.Unlock()

	if seq == a.lastToastSeq || msg == "" {
		return
	}
	a.lastToastSeq = seq
	toastType := components.ToastSuccess
	if isErr {
		toastType = components.ToastError
	}
	c.AddToast(ui.Toast{
		ID:    "easypub-status",
		Title: msg,
		Type:  toastType,
	})
}

func (a *AppUI) saveCurrentConfig() {
	a.WS.Lock()
	a.WS.Cfg.Split.AdditionalReg = parseLines(a.WS.AdditionalRegText)
	cfg := a.WS.Cfg
	a.WS.Unlock()

	if err := a.WS.Service.SaveConfig(cfg); err != nil {
		a.WS.SetToast("保存配置失败: "+err.Error(), true)
		return
	}
	a.WS.SetToast("配置已保存到 config.xml", false)
}

func (a *AppUI) coverImageSource() *ui.Bitmap {
	a.WS.Lock()
	cover := a.WS.Cover
	a.WS.Unlock()

	a.mu.Lock()
	defer a.mu.Unlock()

	if cover == nil {
		a.coverPath = ""
		a.coverBitmap = nil
		return nil
	}
	if a.coverPath == cover.Path && a.coverBitmap != nil {
		return a.coverBitmap
	}
	var bmp *ui.Bitmap
	if cover.Image != nil {
		bmp = ui.NewBitmap(cover.Image)
	} else if len(cover.Raw) > 0 {
		if b, err := ui.DecodeBitmapScaled(cover.Raw, 512); err == nil {
			bmp = b
		}
	}
	a.coverPath = cover.Path
	a.coverBitmap = bmp
	return bmp
}

func pageTitleFor(page string) string {
	switch page {
	case PageChapters:
		return "章节校对"
	case PageStyle:
		return "排版样式"
	case PageBatch:
		return "批量转换"
	case PageSettings:
		return "偏好设置"
	default:
		return "书籍概览"
	}
}

func sectionLabel(c *ui.Context, text string) {
	th := c.Theme()
	ui.Text(c, text).FontSize(12.5).Bold().TextColor(th.TextMuted)
}

func fieldRow(c *ui.Context, label string, content func()) {
	th := c.Theme()
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(th.Text)
		content()
	})
}

func styleTextAlign(v int) ui.Align {
	switch v {
	case 2:
		return ui.Center
	case 3:
		return ui.End
	default:
		return ui.Start
	}
}
