package desktop

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

func (a *AppUI) viewBatchPage(c *ui.Context) {
	th := c.Theme()

	a.WS.Lock()
	inDir := a.WS.BatchInputDir
	outDir := a.WS.BatchOutputDir
	author := a.WS.BatchAuthor
	skipExist := a.WS.BatchSkipExist
	jobs := a.WS.BatchJobs
	enableMobi := a.WS.BatchEnableMobi
	bp := a.WS.Batch
	items := make([]BatchItemResult, len(bp.Items))
	copy(items, bp.Items)
	a.WS.Unlock()

	ui.Scroll(c).Fill().Padding(24, 32).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(860).Gap(18).Children(func() {
				// 配置卡片
				ui.Column(c).FillWidth().Padding(22).Gap(14).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
						sectionLabel(c, "批量目录参数")
						if bp.Running {
							components.Badge(c, fmt.Sprintf("转换中 %d / %d", bp.Done, bp.Total), components.BadgeOptions{
								Tone: components.BadgeAccent,
							})
						}
					})

					fieldRow(c, "输入目录（自动扫描 .txt / .utf8 / .gbk）", func() {
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							box := components.TextBox(c, &inDir, components.TextBoxOptions{}).Grow(1).Shrink(1).
								Placeholder("也可直接拖入一个包含 TXT 的文件夹到窗口").Disabled(bp.Running)
							if box.Changed() {
								a.WS.Lock()
								a.WS.BatchInputDir = inDir
								a.WS.Unlock()
							}
							if components.Button(c, "选择目录", components.ButtonOutline).Height(32).FontSize(12).Disabled(bp.Running).Clicked() {
								a.pickDirectoryAsync("选择 TXT 输入目录", func(dir string) {
									a.WS.Lock()
									a.WS.BatchInputDir = dir
									if a.WS.BatchOutputDir == "" {
										a.WS.BatchOutputDir = dir
									}
									a.WS.Unlock()
									a.Invalidate()
								})
							}
						})
					})

					fieldRow(c, "输出目录（留空默认输出到输入目录）", func() {
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							box := components.TextBox(c, &outDir, components.TextBoxOptions{}).Grow(1).Shrink(1).Disabled(bp.Running)
							if box.Changed() {
								a.WS.Lock()
								a.WS.BatchOutputDir = outDir
								a.WS.Unlock()
							}
							if components.Button(c, "选择目录", components.ButtonOutline).Height(32).FontSize(12).Disabled(bp.Running).Clicked() {
								a.pickDirectoryAsync("选择 EPUB 输出目录", func(dir string) {
									a.WS.Lock()
									a.WS.BatchOutputDir = dir
									a.WS.Unlock()
									a.Invalidate()
								})
							}
						})
					})

					ui.Row(c).FillWidth().Gap(14).Children(func() {
						ui.Column(c).Grow(1).Shrink(1).Gap(5).Children(func() {
							ui.Text(c, "统一作者（选填）").FontSize(12).TextColor(th.Text)
							box := components.TextBox(c, &author, components.TextBoxOptions{}).FillWidth().Disabled(bp.Running)
							if box.Changed() {
								a.WS.Lock()
								a.WS.BatchAuthor = author
								a.WS.Unlock()
							}
						})
						ui.Column(c).Width(160).Gap(5).Children(func() {
							ui.Text(c, "并发线程数").FontSize(12).TextColor(th.Text)
							jf := float64(jobs)
							n := components.NumberInput(c, &jf, 1, 32, 1)
							n.FillWidth().Disabled(bp.Running)
							if n.Changed() {
								a.WS.Lock()
								a.WS.BatchJobs = int(math.Round(jf))
								a.WS.Unlock()
							}
						})
					})

					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).PaddingTop(4).Children(func() {
						ui.Row(c).Gap(18).AlignItems(ui.Center).Children(func() {
							if components.Checkbox(c, &skipExist, "跳过已存在的 EPUB").Disabled(bp.Running).Changed() {
								a.WS.Lock()
								a.WS.BatchSkipExist = skipExist
								a.WS.Unlock()
							}
							if components.Checkbox(c, &enableMobi, "同时生成 MOBI").Disabled(bp.Running).Changed() {
								a.WS.Lock()
								a.WS.BatchEnableMobi = enableMobi
								a.WS.Unlock()
							}
						})

						ui.Row(c).Gap(8).Children(func() {
							if !bp.Running && bp.OutputDir != "" && len(items) > 0 {
								if components.Button(c, "打开输出目录", components.ButtonOutline).Height(32).FontSize(12.5).Clicked() {
									if err := OpenInExplorer(bp.OutputDir); err != nil {
										a.WS.SetToast("打开目录失败: "+err.Error(), true)
									}
								}
							}
							if bp.Running {
								if components.Button(c, "取消任务", components.ButtonOutline).Height(32).FontSize(12.5).Clicked() {
									a.WS.CancelBatch()
								}
							} else {
								if components.Button(c, "开始批量转换", components.ButtonPrimary).Height(32).FontSize(12.5).
									Disabled(strings.TrimSpace(inDir) == "").Clicked() {
									a.WS.StartBatchAsync()
								}
							}
						})
					})
				})

				// 进度与结果卡片
				if bp.Total > 0 || bp.Running || bp.LastError != "" {
					ui.Column(c).FillWidth().Padding(20).Gap(12).
						Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
						ratio := 0.0
						if bp.Total > 0 {
							ratio = float64(bp.Done) / float64(bp.Total)
						}
						components.Progress(c, ratio).FillWidth()

						ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
							ui.Row(c).Gap(8).Children(func() {
								components.Badge(c, fmt.Sprintf("总计 %d", bp.Total), components.BadgeOptions{Tone: components.BadgeNeutral})
								components.Badge(c, fmt.Sprintf("成功 %d", bp.Succeeded), components.BadgeOptions{Tone: components.BadgeSuccess})
								if bp.Skipped > 0 {
									components.Badge(c, fmt.Sprintf("跳过 %d", bp.Skipped), components.BadgeOptions{Tone: components.BadgeNeutral})
								}
								if bp.Failed > 0 {
									components.Badge(c, fmt.Sprintf("失败 %d", bp.Failed), components.BadgeOptions{Tone: components.BadgeDanger})
								}
							})
							if !bp.Running && bp.Duration > 0 {
								ui.Text(c, fmt.Sprintf("耗时 %d ms", bp.Duration)).FontSize(11.5).TextColor(th.TextMuted)
							}
						})

						if bp.LastError != "" {
							ui.Text(c, bp.LastError).FontSize(12).TextColor(th.Danger)
						}

						if len(items) > 0 {
							a.batchListState.Key = func(i int) any { return items[i].Input }
							components.List(c, &a.batchListState, len(items), func(i int) {
								it := items[i]
								ui.Row(c).FillWidth().Padding(7, 10).AlignItems(ui.Center).
									Justify(ui.SpaceBetween).Gap(10).Children(func() {
									ui.Text(c, it.FileName).FontSize(12.5).TextColor(th.Text).Grow(1).Shrink(1).TruncateMiddle()
									switch it.Status {
									case "ok":
										ui.Text(c, fmt.Sprintf("%s · %d 章", it.Encoding, it.Chapters)).FontSize(11.5).TextColor(th.TextMuted)
										components.Badge(c, "成功", components.BadgeOptions{Tone: components.BadgeSuccess})
									case "skipped":
										components.Badge(c, "已跳过", components.BadgeOptions{Tone: components.BadgeNeutral})
									default:
										ui.Text(c, it.Error).FontSize(11.5).TextColor(th.Danger).MaxWidth(260).TruncateMiddle()
										components.Badge(c, "失败", components.BadgeOptions{Tone: components.BadgeDanger})
									}
								})
							}).FillWidth().Height(280).Border(1, th.Border).Radius(8)
						}
					})
				}
			})
		})
	})
}
