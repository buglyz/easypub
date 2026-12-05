package desktop

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

var samplePreviewParagraphs = []string{
	"山雾散尽的时候，石阶尽头的木门才缓缓推开。远处檐角挂着昨夜未干的雨珠，落在青苔上发出极轻的声响。",
	"他把怀里的旧书放到桌上，纸页略微泛黄，却仍能清晰辨认出当年批注的墨迹。良好的行高、段距与首行缩进，能让长篇阅读保持舒展从容的节奏。",
	"在左侧调整字号、行高、段前距或首行缩进时，右侧纸张会即时响应；若已导入 TXT，则自动预览你当前选中的章节正文。",
}

func (a *AppUI) viewStylePage(c *ui.Context) {
	// 清爽两栏：左（排版参数）| 右（实时阅读效果预览）
	ui.Split(c, &a.styleSplitWidth,
		func() { a.viewStyleControlsPane(c) },
		func() { a.viewStyleLivePreviewPane(c) },
	).SplitLimits(ui.SplitLimits{
		FirstMin:  280,
		FirstMax:  420,
		SecondMin: 380,
	}).SplitReset(330).Fill()
}

func (a *AppUI) viewStyleControlsPane(c *ui.Context) {
	th := c.Theme()

	a.WS.Lock()
	style := a.WS.Cfg.Style
	ereaders := a.WS.Cfg.EReaders
	a.WS.Unlock()

	dirty := false

	ui.Scroll(c).Fill().Background(th.Surface).Padding(18, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			sectionLabel(c, "中文排版参数")

			lh := float64(style.LineHeight)
			fieldRow(c, fmt.Sprintf("行高（%d%%）", style.LineHeight), func() {
				n := components.NumberInput(c, &lh, 100, 300, 10)
				n.FillWidth()
				if n.Changed() {
					style.LineHeight = int(math.Round(lh))
					dirty = true
				}
			})

			fs := float64(style.FontSize)
			fieldRow(c, fmt.Sprintf("字号（%d%%）", style.FontSize), func() {
				n := components.NumberInput(c, &fs, 60, 220, 5)
				n.FillWidth()
				if n.Changed() {
					style.FontSize = int(math.Round(fs))
					dirty = true
				}
			})

			mt := float64(style.MarginTop)
			fieldRow(c, fmt.Sprintf("段前距（%d px）", style.MarginTop), func() {
				n := components.NumberInput(c, &mt, 0, 40, 1)
				n.FillWidth()
				if n.Changed() {
					style.MarginTop = int(math.Round(mt))
					dirty = true
				}
			})

			indent := style.Indent
			fieldRow(c, fmt.Sprintf("首行缩进（%.1f em）", style.Indent), func() {
				n := components.NumberInput(c, &indent, 0, 4, 0.5)
				n.FillWidth()
				if n.Changed() {
					style.Indent = math.Round(indent*10) / 10
					dirty = true
				}
			})

			alignOpts := []components.NativeSelectOption[int]{
				{Value: 0, Label: "两端对齐 (justify)"},
				{Value: 1, Label: "左对齐 (left)"},
				{Value: 2, Label: "居中对齐 (center)"},
				{Value: 3, Label: "右对齐 (right)"},
			}
			fieldRow(c, "段落对齐方式", func() {
				sel := components.NativeSelect(c, &style.TextAlign, alignOpts)
				sel.Trigger.FillWidth()
				if sel.Changed() {
					dirty = true
				}
			})

			ui.Divider(c)
			sectionLabel(c, "阅读器字体方案（ereaders.xml）")

			if len(ereaders) > 0 {
				opts := make([]components.NativeSelectOption[int], 0, len(ereaders))
				for _, er := range ereaders {
					opts = append(opts, components.NativeSelectOption[int]{
						Value: er.Index,
						Label: er.Name,
					})
				}
				fieldRow(c, "目标阅读器设备", func() {
					sel := components.NativeSelect(c, &style.FontIndex, opts)
					sel.Trigger.FillWidth()
					if sel.Changed() {
						dirty = true
					}
				})
			}

			ui.Divider(c)
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				if components.Button(c, "恢复默认样式", components.ButtonOutline).Grow(1).Height(30).FontSize(12).Clicked() {
					style = StyleConfig{
						LineHeight: 120,
						FontSize:   100,
						MarginTop:  5,
						Indent:     0,
						TextAlign:  0,
						FontIndex:  style.FontIndex,
					}
					dirty = true
				}
				if components.Button(c, "保存配置", components.ButtonSecondary).Grow(1).Height(30).FontSize(12).Clicked() {
					a.saveCurrentConfig()
				}
			})

			if dirty {
				a.WS.Lock()
				a.WS.Cfg.Style = style
				a.WS.Unlock()
			}
		})
	})
}

func (a *AppUI) viewStyleLivePreviewPane(c *ui.Context) {
	th := c.Theme()

	a.WS.Lock()
	style := a.WS.Cfg.Style
	preview := a.WS.Preview
	a.WS.Unlock()

	title := "第一章 排版实时预览样章"
	paras := samplePreviewParagraphs
	truncated := false
	sourceHint := "内置样章预览（导入 TXT 后将实时展示当前章节）"
	if preview != nil {
		title = preview.Title
		paras = preview.Paragraphs
		truncated = preview.Truncated
		sourceHint = "当前书籍章节实时预览"
	}

	ui.Column(c).Fill().Background(th.Background).Children(func() {
		ui.Row(c).FillWidth().Padding(10, 20).AlignItems(ui.Center).
			Justify(ui.SpaceBetween).Background(th.Surface).
			BorderWidth(0, 0, 1, 0).BorderColor(th.Border).Children(func() {
			ui.Text(c, sourceHint).FontSize(12).TextColor(th.TextMuted)
			ui.Text(c, fmt.Sprintf("字号 %d%% · 行高 %d%% · 段距 %dpx · 缩进 %.1fem",
				style.FontSize, style.LineHeight, style.MarginTop, style.Indent)).
				FontSize(11.5).TextColor(th.TextMuted)
		})

		ui.Scroll(c).FillWidth().Grow(1).Padding(24, 28).Children(func() {
			renderTypesetPaper(c, title, paras, style, false, truncated)
		})
	})
}
