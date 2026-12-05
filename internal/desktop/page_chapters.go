package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *AppUI) viewChaptersPage(c *ui.Context) {
	a.WS.Lock()
	hasBook := a.WS.Book != nil
	a.WS.Unlock()

	if !hasBook {
		th := c.Theme()
		ui.Column(c).Fill().Center().Gap(12).Children(func() {
			components.Icon(c, lucide.List()).Width(32).Height(32).TextColor(th.TextMuted)
			ui.Text(c, "请先导入一本 TXT 小说").FontSize(15).Bold().TextColor(th.Text)
			ui.Text(c, "导入后可在此搜索章节、双击重命名、合并误切短章或按行手动切分。").FontSize(12.5).TextColor(th.TextMuted)
			if components.Button(c, "选择 TXT 文件", components.ButtonPrimary).Height(32).Clicked() {
				a.pickTxtFileAsync()
			}
		})
		return
	}

	// 清爽两栏：左（章节目录）| 右（宽敞阅读预览 / 原始行切分）
	ui.Split(c, &a.chaptersSplitWidth,
		func() { a.viewChaptersListPane(c) },
		func() { a.viewChaptersReaderPane(c) },
	).SplitLimits(ui.SplitLimits{
		FirstMin:  230,
		FirstMax:  420,
		SecondMin: 420,
	}).SplitReset(290).Fill()
}

func (a *AppUI) viewChaptersListPane(c *ui.Context) {
	th := c.Theme()

	a.WS.Lock()
	search := a.WS.ChapterSearch
	onlyShort := a.WS.OnlyShortChapters
	threshold := a.WS.ShortChapThreshold
	selectedID := a.WS.SelectedChapID
	editingID := a.WS.EditingChapID
	editingTitle := a.WS.EditingChapTitle
	allChapters := make([]ChapterItem, len(a.WS.Chapters))
	copy(allChapters, a.WS.Chapters)
	a.WS.Unlock()

	filtered := filterChapters(allChapters, search, onlyShort, threshold)
	selectedPos := -1
	for i, ch := range filtered {
		if ch.ID == selectedID {
			selectedPos = i
			break
		}
	}
	a.selectedChapIdx = selectedPos

	ui.Column(c).Fill().Background(th.Surface).Padding(12).Gap(8).Children(func() {
		searchBox := components.TextBox(c, &search, components.TextBoxOptions{
			LeadingIcon: lucide.Search(),
		}).FillWidth().Placeholder("筛选章节标题...")
		if searchBox.Changed() {
			a.WS.Lock()
			a.WS.ChapterSearch = search
			a.WS.Unlock()
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
			if components.Checkbox(c, &onlyShort, fmt.Sprintf("仅短章(<%d字)", threshold)).Changed() {
				a.WS.Lock()
				a.WS.OnlyShortChapters = onlyShort
				a.WS.Unlock()
			}
			if onlyShort && len(filtered) > 0 {
				if components.Button(c, "全部合并", components.ButtonGhost).Height(22).FontSize(11).Clicked() {
					a.setChaptersState(filtered, "excluded")
				}
			} else {
				ui.Text(c, fmt.Sprintf("共 %d 项", len(filtered))).FontSize(11).TextColor(th.TextMuted)
			}
		})

		if hasModifiedChapters(allChapters) {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, "已修改部分章节状态").FontSize(11).TextColor(th.TextMuted)
				if components.Button(c, "全部还原", components.ButtonLink).FontSize(11).Clicked() {
					a.setChaptersState(allChapters, "normal")
				}
			})
		}

		ui.Divider(c)

		if len(filtered) == 0 {
			ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
				ui.Text(c, "没有符合条件的章节").FontSize(12).TextColor(th.TextMuted)
			})
		} else {
			a.chapterListState.Selected = &a.selectedChapIdx
			a.chapterListState.Key = func(i int) any { return filtered[i].ID }
			a.chapterListState.Label = func(i int) string { return displayChapterTitle(filtered[i]) }
			a.chapterListState.OnChange = func() {
				if a.selectedChapIdx >= 0 && a.selectedChapIdx < len(filtered) {
					go a.WS.SelectChapter(filtered[a.selectedChapIdx].ID)
				}
			}

			components.List(c, &a.chapterListState, len(filtered), func(i int) {
				ch := filtered[i]
				a.viewChapterRow(c, ch, ch.ID == editingID, editingTitle)
			}).FillWidth().Grow(1)
		}

		ui.Divider(c)
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			if components.Button(c, "手动插章", components.ButtonOutline).Grow(1).Height(28).FontSize(12).Clicked() {
				a.WS.Lock()
				a.WS.ShowInsertDialog = true
				a.WS.InsertLineText = ""
				a.WS.InsertTitle = ""
				a.WS.Unlock()
			}
			if components.Button(c, "分章规则", components.ButtonSecondary).Grow(1).Height(28).FontSize(12).Clicked() {
				a.WS.Lock()
				a.WS.ShowSplitRuleDialog = true
				a.WS.Unlock()
			}
		})
	})
}

func (a *AppUI) viewChapterRow(c *ui.Context, ch ChapterItem, isEditing bool, editVal string) {
	th := c.Theme()

	row := ui.Column(c).FillWidth().Padding(6, 8).Gap(3).Children(func() {
		if isEditing {
			val := editVal
			box := components.TextBox(c, &val, components.TextBoxOptions{}).FillWidth().Height(26)
			if box.Changed() {
				a.WS.Lock()
				a.WS.EditingChapTitle = val
				a.WS.Unlock()
			}
			if box.Submitted() {
				a.commitChapterRename(ch.ID, val)
			}
			ui.Row(c).Gap(6).Children(func() {
				if components.Button(c, "确定", components.ButtonPrimary).Height(22).FontSize(11).Clicked() {
					a.commitChapterRename(ch.ID, val)
				}
				if components.Button(c, "取消", components.ButtonGhost).Height(22).FontSize(11).Clicked() {
					a.WS.Lock()
					a.WS.EditingChapID = 0
					a.WS.Unlock()
				}
			})
			return
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
			titleColor := th.Text
			if ch.State == "excluded" {
				titleColor = th.Warning
			} else if ch.State == "purged" {
				titleColor = th.TextMuted
			}
			el := ui.Text(c, displayChapterTitle(ch)).FontSize(12.5).TextColor(titleColor).Grow(1).Shrink(1).TruncateMiddle()
			if ch.State == "normal" {
				el.FontWeight(500)
			}
			if ch.State == "excluded" {
				components.Badge(c, "合并", components.BadgeOptions{Tone: components.BadgeWarning})
			} else if ch.State == "purged" {
				components.Badge(c, "删除", components.BadgeOptions{Tone: components.BadgeDanger})
			} else if ch.Custom {
				components.Badge(c, "手动", components.BadgeOptions{Tone: components.BadgeAccent})
			}
		})

		ui.Text(c, fmt.Sprintf("L%d-%d · %d 字", ch.StartLine, ch.EndLine, ch.CharCount)).
			FontSize(11).TextColor(th.TextMuted)
	})

	if row.DoubleClicked() && !isEditing {
		a.WS.Lock()
		a.WS.EditingChapID = ch.ID
		a.WS.EditingChapTitle = ch.Title
		a.WS.Unlock()
	}

	components.ContextMenu(c, row, func(m *components.Menu) {
		if m.Item("重命名章节").Chosen() {
			a.WS.Lock()
			a.WS.EditingChapID = ch.ID
			a.WS.EditingChapTitle = ch.Title
			a.WS.Unlock()
		}
		m.Separator()
		if m.Item("正常保留（独立章节）").Checked(ch.State == "normal").Chosen() {
			a.setSingleChapterState(ch.ID, "normal")
		}
		if m.Item("移出目录（合并正文到上一章）").Checked(ch.State == "excluded").Chosen() {
			a.setSingleChapterState(ch.ID, "excluded")
		}
		if m.Item("彻底删除该章正文").Checked(ch.State == "purged").Chosen() {
			a.setSingleChapterState(ch.ID, "purged")
		}
	})
}

func (a *AppUI) commitChapterRename(chapID int, newTitle string) {
	trimmed := strings.TrimSpace(newTitle)
	a.WS.Lock()
	for i := range a.WS.Chapters {
		if a.WS.Chapters[i].ID == chapID {
			a.WS.Chapters[i].Title = trimmed
			if a.WS.SelectedChapID == chapID && a.WS.Preview != nil {
				a.WS.Preview.Title = trimmed
			}
			break
		}
	}
	a.WS.EditingChapID = 0
	a.WS.EditingChapTitle = ""
	a.WS.Unlock()
}

func (a *AppUI) setSingleChapterState(chapID int, state string) {
	a.WS.Lock()
	for i := range a.WS.Chapters {
		if a.WS.Chapters[i].ID == chapID {
			a.WS.Chapters[i].State = state
			break
		}
	}
	a.WS.Unlock()
}

func (a *AppUI) setChaptersState(targets []ChapterItem, state string) {
	idSet := make(map[int]struct{}, len(targets))
	for _, t := range targets {
		idSet[t.ID] = struct{}{}
	}
	a.WS.Lock()
	for i := range a.WS.Chapters {
		if _, ok := idSet[a.WS.Chapters[i].ID]; ok {
			a.WS.Chapters[i].State = state
		}
	}
	a.WS.Unlock()
}

func filterChapters(list []ChapterItem, query string, onlyShort bool, threshold int) []ChapterItem {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]ChapterItem, 0, len(list))
	for _, ch := range list {
		if onlyShort && ch.CharCount >= threshold {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(displayChapterTitle(ch)), q) {
			continue
		}
		out = append(out, ch)
	}
	return out
}

func hasModifiedChapters(list []ChapterItem) bool {
	for _, ch := range list {
		if ch.State != "normal" {
			return true
		}
	}
	return false
}

func displayChapterTitle(ch ChapterItem) string {
	if strings.TrimSpace(ch.Title) == "" {
		return fmt.Sprintf("（无标题前置段 · 第 %d 行起）", ch.StartLine)
	}
	return ch.Title
}
