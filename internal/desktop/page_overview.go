package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *AppUI) viewOverviewPage(c *ui.Context) {
	a.WS.Lock()
	book := a.WS.Book
	title := a.WS.Title
	author := a.WS.Author
	outputPath := a.WS.OutputPath
	cover := a.WS.Cover
	busy := a.WS.Busy
	busyMsg := a.WS.BusyMessage
	lastConvert := a.WS.LastConvert
	totalChaps := len(a.WS.Chapters)
	normalChaps := 0
	for _, ch := range a.WS.Chapters {
		if ch.State == "normal" {
			normalChaps++
		}
	}
	a.WS.Unlock()

	if book == nil {
		a.viewOverviewEmpty(c, busy, busyMsg)
		return
	}

	th := c.Theme()
	ui.Scroll(c).Fill().Padding(28, 32).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(820).Gap(20).Children(func() {
				// 书籍主卡片：左侧封面 + 右侧元信息与主操作
				ui.Row(c).FillWidth().Padding(24).Gap(28).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					a.viewOverviewCoverColumn(c, title, author, cover)

					ui.Column(c).Grow(1).Shrink(1).Gap(14).Children(func() {
						// 顶部文件摘要徽章
						ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(6).Wrap().Children(func() {
								components.Badge(c, book.Encoding, components.BadgeOptions{Tone: components.BadgeNeutral})
								components.Badge(c, fmt.Sprintf("有效章节 %d / %d", normalChaps, totalChaps), components.BadgeOptions{Tone: components.BadgeAccent})
								components.Badge(c, formatCharCount(book.TotalChars), components.BadgeOptions{Tone: components.BadgeNeutral})
								components.Badge(c, formatFileSize(book.SizeBytes), components.BadgeOptions{Tone: components.BadgeNeutral})
							})
						})

						fieldRow(c, "书名", func() {
							box := components.TextBox(c, &title, components.TextBoxOptions{}).FillWidth().Placeholder("自动从文件名或首行推断")
							if box.Changed() {
								a.WS.Lock()
								a.WS.Title = title
								a.WS.Unlock()
							}
						})

						fieldRow(c, "作者", func() {
							box := components.TextBox(c, &author, components.TextBoxOptions{}).FillWidth().Placeholder("选填，将写入 EPUB 元数据与封面页")
							if box.Changed() {
								a.WS.Lock()
								a.WS.Author = author
								a.WS.Unlock()
							}
						})

						fieldRow(c, "输出文件路径（留空按默认规则生成）", func() {
							box := components.TextBox(c, &outputPath, components.TextBoxOptions{}).FillWidth().Placeholder("默认与源 TXT 同目录同名 .epub")
							if box.Changed() {
								a.WS.Lock()
								a.WS.OutputPath = outputPath
								a.WS.Unlock()
							}
						})

						ui.Divider(c)

						// 主行动与快捷跳转栏
						ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Wrap().Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
								if components.Button(c, "校对章节", components.ButtonOutline).Height(32).FontSize(12.5).Clicked() {
									a.setActivePage(PageChapters)
								}
								if components.Button(c, "调整排版", components.ButtonOutline).Height(32).FontSize(12.5).Clicked() {
									a.setActivePage(PageStyle)
								}
								if components.Button(c, "分章规则", components.ButtonGhost).Height(32).FontSize(12.5).Clicked() {
									a.WS.Lock()
									a.WS.ShowSplitRuleDialog = true
									a.WS.Unlock()
								}
							})

							convLabel := "生成 EPUB"
							if busy {
								convLabel = busyMsg
								if convLabel == "" {
									convLabel = "正在生成..."
								}
							}
							if components.Button(c, convLabel, components.ButtonPrimary).Height(34).FontSize(13).Disabled(busy).Clicked() {
								a.WS.StartConvertAsync()
							}
						})
					})
				})

				// 最近转换结果卡片
				if lastConvert != nil {
					ui.Row(c).FillWidth().Padding(16, 20).AlignItems(ui.Center).
						Justify(ui.SpaceBetween).Gap(12).
						Background(th.Surface).Border(1, th.Success).Radius(10).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(10).Grow(1).Shrink(1).Children(func() {
							components.Icon(c, lucide.Check()).Width(18).Height(18).TextColor(th.Success)
							ui.Column(c).Gap(2).Grow(1).Shrink(1).Children(func() {
								msg := fmt.Sprintf("已生成 %s（%d 章 · %d ms）",
									filepath.Base(lastConvert.EpubPath), lastConvert.ChapterCount, lastConvert.DurationMs)
								if lastConvert.MobiPath != "" {
									msg += "，并同时生成 MOBI"
								}
								ui.Text(c, msg).FontSize(13).Bold().TextColor(th.Text)
								ui.Text(c, lastConvert.EpubPath).FontSize(11.5).TextColor(th.TextMuted).TruncateMiddle()
							})
						})
						if components.Button(c, "打开所在目录", components.ButtonSecondary).Height(30).FontSize(12).Clicked() {
							if err := OpenInExplorer(lastConvert.EpubPath); err != nil {
								a.WS.SetToast("打开目录失败: "+err.Error(), true)
							}
						}
					})
				}

				// 源文件信息行
				ui.Row(c).FillWidth().Padding(14, 18).AlignItems(ui.Center).
					Justify(ui.SpaceBetween).Gap(10).
					Background(th.Surface).Border(1, th.Border).Radius(10).Children(func() {
					ui.Column(c).Gap(2).Grow(1).Shrink(1).Children(func() {
						ui.Text(c, "源 TXT 文件").FontSize(11.5).TextColor(th.TextMuted)
						ui.Text(c, book.Path).FontSize(12).TextColor(th.Text).TruncateMiddle()
					})
					ui.Row(c).Gap(8).Shrink(0).Children(func() {
						if components.Button(c, "定位文件", components.ButtonGhost).Height(28).FontSize(12).Clicked() {
							if err := OpenInExplorer(book.Path); err != nil {
								a.WS.SetToast("打开目录失败: "+err.Error(), true)
							}
						}
						if components.Button(c, "更换 TXT", components.ButtonOutline).Height(28).FontSize(12).Disabled(busy).Clicked() {
							a.pickTxtFileAsync()
						}
					})
				})
			})
		})
	})
}

func (a *AppUI) viewOverviewCoverColumn(c *ui.Context, title, author string, cover *CoverInfo) {
	th := c.Theme()
	ui.Column(c).Width(168).Shrink(0).Gap(10).AlignItems(ui.Center).Children(func() {
		bmp := a.coverImageSource()
		if bmp != nil {
			ui.Column(c).Width(168).Height(232).Center().
				Background(th.Background).Border(1, th.Border).Radius(8).Clip().Children(func() {
				components.Image(c, bmp).Fill().Fit(ui.Contain)
			})
		} else {
			// 默认书封视觉预览（素雅纸张风）
			ui.Column(c).Width(168).Height(232).Padding(18, 16).Justify(ui.SpaceBetween).
				Background(th.Background).Border(1, th.Border).Radius(8).Children(func() {
				ui.Text(c, "EPUB 2.0").FontSize(10).TextColor(th.TextMuted)
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					displayTitle := strings.TrimSpace(title)
					if displayTitle == "" {
						displayTitle = "未命名书籍"
					}
					ui.Text(c, displayTitle).FontSize(15).Bold().LineHeight(1.35).TextColor(th.Text)
					if strings.TrimSpace(author) != "" {
						ui.Text(c, author).FontSize(11.5).TextColor(th.TextMuted)
					}
				})
				ui.Text(c, "默认文字封面").FontSize(10.5).TextColor(th.TextMuted)
			})
		}

		ui.Row(c).FillWidth().Gap(6).Children(func() {
			label := "选择封面"
			if cover != nil {
				label = "更换封面"
			}
			if components.Button(c, label, components.ButtonOutline).Grow(1).Height(28).FontSize(11.5).Clicked() {
				a.pickCoverImageAsync()
			}
			if cover != nil {
				if components.IconButton(c, lucide.X(), "清除自定义封面", components.IconButtonCompact).Width(28).Height(28).Clicked() {
					a.WS.Lock()
					a.WS.Cover = nil
					a.WS.Unlock()
				}
			}
		})
	})
}

func (a *AppUI) viewOverviewEmpty(c *ui.Context, busy bool, busyMsg string) {
	th := c.Theme()
	ui.Column(c).Fill().Center().Padding(32).Children(func() {
		ui.Column(c).Width(500).Padding(40, 36).Gap(16).Center().
			Background(th.Surface).Border(1, th.Border).Radius(14).Children(func() {
			if busy {
				components.Spinner(c, components.SpinnerRing).Width(32).Height(32)
				ui.Text(c, busyMsg).FontSize(15).Bold().TextColor(th.Text)
				return
			}

			components.Icon(c, lucide.Upload()).Width(38).Height(38).TextColor(th.Accent)
			ui.Text(c, "拖入 TXT 小说或书籍文件夹").FontSize(18).Bold().TextColor(th.Text)
			ui.Text(c, "自动识别 UTF-8 / GBK / GB18030 / Big5 / UTF-16 编码与中英文章节，与原版 EasyPub 生成字节级对齐的 EPUB 2.0。").
				FontSize(12.5).LineHeight(1.55).TextColor(th.TextMuted).TextAlign(ui.Center)

			ui.Row(c).Gap(10).PaddingTop(8).Children(func() {
				if components.Button(c, "选择 TXT 文件", components.ButtonPrimary).Height(34).FontSize(13).Clicked() {
					a.pickTxtFileAsync()
				}
				if components.Button(c, "前往批量转换", components.ButtonOutline).Height(34).FontSize(13).Clicked() {
					a.setActivePage(PageBatch)
				}
			})

			ui.Row(c).Gap(8).PaddingTop(8).Children(func() {
				components.Badge(c, "拖入单文件 · 进入单本精修", components.BadgeOptions{Tone: components.BadgeNeutral})
				components.Badge(c, "拖入目录 · 自动批量转换", components.BadgeOptions{Tone: components.BadgeNeutral})
			})
		})
	})
}

func formatCharCount(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f 万字", float64(n)/10000.0)
	}
	return fmt.Sprintf("%d 字", n)
}

func formatFileSize(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.2f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
