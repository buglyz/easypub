package desktop

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *AppUI) viewChaptersReaderPane(c *ui.Context) {
	th := c.Theme()

	a.WS.Lock()
	preview := a.WS.Preview
	styleCfg := a.WS.Cfg.Style
	selectedID := a.WS.SelectedChapID
	var selectedChap *ChapterItem
	for i := range a.WS.Chapters {
		if a.WS.Chapters[i].ID == selectedID {
			cp := a.WS.Chapters[i]
			selectedChap = &cp
			break
		}
	}
	a.WS.Unlock()

	ui.Column(c).Fill().Background(th.Background).Children(func() {
		ui.Row(c).FillWidth().Padding(10, 18).AlignItems(ui.Center).
			Justify(ui.SpaceBetween).Gap(10).Background(th.Surface).
			BorderWidth(0, 0, 1, 0).BorderColor(th.Border).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Shrink(1).Children(func() {
				title := "未选择章节"
				meta := ""
				if selectedChap != nil {
					title = displayChapterTitle(*selectedChap)
					meta = fmt.Sprintf("第 %d - %d 行 · %d 字", selectedChap.StartLine, selectedChap.EndLine, selectedChap.CharCount)
				}
				ui.Text(c, title).FontSize(13.5).Bold().TextColor(th.Text).TruncateMiddle()
				if meta != "" {
					ui.Text(c, meta).FontSize(11).TextColor(th.TextMuted)
				}
			})

			ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
				if selectedChap != nil {
					a.viewQuickChapterActions(c, *selectedChap)
				}
				components.Tabs(c, &a.previewModeTab, components.TabsSegmented, "排版预览", "原始行号")
			})
		})

		if preview == nil {
			ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
				ui.Text(c, "在左侧点选章节查看内容").FontSize(13).TextColor(th.TextMuted)
			})
			return
		}

		ui.Scroll(c).FillWidth().Grow(1).Padding(24, 28).Children(func() {
			if a.previewModeTab == 0 {
				dim := selectedChap != nil && selectedChap.State == "purged"
				renderTypesetPaper(c, preview.Title, preview.Paragraphs, styleCfg, dim, preview.Truncated)
			} else {
				a.viewRawLinesPreview(c, preview)
			}
		})
	})
}

func (a *AppUI) viewQuickChapterActions(c *ui.Context, ch ChapterItem) {
	renameBtn := components.IconButton(c, lucide.Pencil(), "重命名当前章", components.IconButtonCompact).Width(26).Height(26)
	components.Tooltip(c, renameBtn, "重命名当前章节")
	if renameBtn.Clicked() {
		a.WS.Lock()
		a.WS.EditingChapID = ch.ID
		a.WS.EditingChapTitle = ch.Title
		a.WS.Unlock()
	}

	nextMerge := "excluded"
	mergeTip := "移出目录并合并到上一章"
	if ch.State == "excluded" {
		nextMerge = "normal"
		mergeTip = "还原为独立章节"
	}
	mergeBtn := components.IconButton(c, lucide.EyeOff(), mergeTip, components.IconButtonCompact).Width(26).Height(26)
	components.Tooltip(c, mergeBtn, mergeTip)
	if mergeBtn.Clicked() {
		a.setSingleChapterState(ch.ID, nextMerge)
	}

	nextPurge := "purged"
	purgeTip := "彻底删除该章正文"
	if ch.State == "purged" {
		nextPurge = "normal"
		purgeTip = "还原该章正文"
	}
	purgeBtn := components.IconButton(c, lucide.Trash(), purgeTip, components.IconButtonCompact).Width(26).Height(26)
	components.Tooltip(c, purgeBtn, purgeTip)
	if purgeBtn.Clicked() {
		a.setSingleChapterState(ch.ID, nextPurge)
	}
}

func (a *AppUI) viewRawLinesPreview(c *ui.Context, preview *ChapterPreview) {
	th := c.Theme()
	ui.Column(c).FillWidth().Background(th.Surface).Border(1, th.Border).Radius(10).Padding(14).Gap(4).Children(func() {
		ui.Text(c, "点击任意行右侧“在此切分”即可从该行拆分出新章节").FontSize(11.5).TextColor(th.TextMuted).PaddingBottom(6)
		ui.Divider(c)
		for idx, raw := range preview.RawLines {
			lineNo := preview.StartLine + idx
			lineText := raw
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).PaddingY(2).Children(func() {
				ui.Text(c, fmt.Sprintf("%6d", lineNo)).FontSize(11.5).TextColor(th.TextMuted).Width(52)
				ui.Text(c, lineText).FontSize(12.5).TextColor(th.Text).Grow(1).Shrink(1)
				if idx > 0 {
					if components.Button(c, "在此切分", components.ButtonGhost).Height(22).FontSize(11).Clicked() {
						a.WS.Lock()
						a.WS.ShowInsertDialog = true
						a.WS.InsertLineText = fmt.Sprintf("%d", lineNo)
						a.WS.InsertTitle = strings.TrimSpace(lineText)
						a.WS.Unlock()
					}
				}
			})
		}
		if preview.Truncated {
			ui.Text(c, "—— 原始行视图仅展示前 300 行 ——").FontSize(11.5).TextColor(th.TextMuted).PaddingTop(10).FillWidth().TextAlign(ui.Center)
		}
	})
}

func renderTypesetPaper(c *ui.Context, title string, paragraphs []string, style StyleConfig, dimmed, truncated bool) {
	th := c.Theme()
	fontPx := float32(15.0 * float64(style.FontSize) / 100.0)
	if fontPx < 11 {
		fontPx = 11
	} else if fontPx > 28 {
		fontPx = 28
	}
	lineHeight := float32(float64(style.LineHeight) / 100.0)
	if lineHeight < 1.1 {
		lineHeight = 1.2
	}
	marginTop := float32(style.MarginTop)
	if marginTop < 0 {
		marginTop = 0
	}
	indentPrefix := ""
	if style.Indent > 0 {
		spaces := int(math.Round(style.Indent))
		if spaces > 6 {
			spaces = 6
		}
		indentPrefix = strings.Repeat("\u3000", spaces)
	}
	textAlign := styleTextAlign(style.TextAlign)

	ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
		paper := ui.Column(c).FillWidth().MaxWidth(720).
			Background(th.Surface).Border(1, th.Border).Radius(12).
			Padding(32, 38).Gap(marginTop)
		if dimmed {
			paper.Opacity(0.45)
		}
		paper.Children(func() {
			if strings.TrimSpace(title) != "" {
				ui.Text(c, title).FontSize(fontPx*1.35).Bold().TextColor(th.Text).
					PaddingBottom(10).FillWidth().TextAlign(ui.Center)
				ui.Divider(c)
			}
			if len(paragraphs) == 0 {
				ui.Text(c, "（本章节暂无正文段落）").FontSize(13).TextColor(th.TextMuted).PaddingTop(12)
				return
			}
			for _, p := range paragraphs {
				if strings.TrimSpace(p) == "" {
					ui.Box(c).Height(fontPx * 0.7)
					continue
				}
				line := p
				if indentPrefix != "" && !strings.HasPrefix(line, "\u3000") {
					line = indentPrefix + strings.TrimLeft(line, " ")
				}
				ui.Text(c, line).FontSize(fontPx).LineHeight(lineHeight).
					TextColor(th.Text).TextAlign(textAlign).FillWidth()
			}
			if truncated {
				ui.Text(c, "—— 预览已截断至前 300 段，实际导出 EPUB 包含完整正文 ——").
					FontSize(11.5).TextColor(th.TextMuted).PaddingTop(16).FillWidth().TextAlign(ui.Center)
			}
		})
	})
}
