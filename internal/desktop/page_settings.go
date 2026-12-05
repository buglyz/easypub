package desktop

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

func (a *AppUI) viewSettingsPage(c *ui.Context) {
	th := c.Theme()

	a.WS.Lock()
	adv := a.WS.Cfg.Advanced
	cfgPath := a.WS.Cfg.ConfigPath
	shortThreshold := a.WS.ShortChapThreshold
	ver := a.WS.Service.Version()
	a.WS.Unlock()

	dirty := false

	ui.Scroll(c).Fill().Padding(24, 32).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(760).Gap(18).Children(func() {
				// 卡片 1：输出策略
				ui.Column(c).FillWidth().Padding(20).Gap(12).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					sectionLabel(c, "输出目录策略")

					if components.Switch(c, &adv.OutputToSrc, "默认输出到源 TXT 所在目录").Changed() {
						dirty = true
					}
					if !adv.OutputToSrc {
						fieldRow(c, "指定统一输出目录", func() {
							ui.Row(c).FillWidth().Gap(8).Children(func() {
								box := components.TextBox(c, &adv.OutputFolder, components.TextBoxOptions{}).Grow(1).Shrink(1).Placeholder("选择默认输出文件夹")
								if box.Changed() {
									dirty = true
								}
								if components.Button(c, "浏览", components.ButtonOutline).Height(32).FontSize(12).Clicked() {
									a.pickDirectoryAsync("选择默认输出目录", func(dir string) {
										a.WS.Lock()
										a.WS.Cfg.Advanced.OutputFolder = dir
										a.WS.Unlock()
										a.Invalidate()
									})
								}
							})
						})
					}
				})

				// 卡片 2：MOBI / KindleGen
				ui.Column(c).FillWidth().Padding(20).Gap(12).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					sectionLabel(c, "MOBI 生成（外部 KindleGen）")

					if components.Switch(c, &adv.EnableMobi, "生成 EPUB 后自动调用 KindleGen 生成 MOBI").Changed() {
						dirty = true
					}

					if adv.EnableMobi {
						fieldRow(c, "KindleGen 可执行文件路径", func() {
							ui.Row(c).FillWidth().Gap(8).Children(func() {
								box := components.TextBox(c, &adv.KindleGenExe, components.TextBoxOptions{}).Grow(1).Shrink(1)
								if box.Changed() {
									dirty = true
								}
								if components.Button(c, "浏览", components.ButtonOutline).Height(32).FontSize(12).Clicked() {
									a.pickKindleGenAsync()
								}
							})
						})

						ui.Row(c).FillWidth().Gap(14).Children(func() {
							ui.Column(c).Width(200).Gap(5).Children(func() {
								ui.Text(c, "压缩级别").FontSize(12).TextColor(th.Text)
								compOpts := []components.NativeSelectOption[int]{
									{Value: 0, Label: "无压缩 (-c0)"},
									{Value: 1, Label: "标准压缩 (-c1)"},
									{Value: 2, Label: "高压缩 (-c2)"},
								}
								sel := components.NativeSelect(c, &adv.KindleGenCompress, compOpts)
								sel.Trigger.FillWidth()
								if sel.Changed() {
									dirty = true
								}
							})
							ui.Column(c).Grow(1).Shrink(1).Gap(5).Children(func() {
								ui.Text(c, "附加命令行参数").FontSize(12).TextColor(th.Text)
								if components.TextBox(c, &adv.KindleGenOption, components.TextBoxOptions{}).FillWidth().Placeholder("选填").Changed() {
									dirty = true
								}
							})
						})
					}
				})

				// 卡片 3：工作台与配置文件
				ui.Column(c).FillWidth().Padding(20).Gap(14).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					sectionLabel(c, "工作台与 EasyPub 配置文件")

					ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Width(220).Gap(5).Children(func() {
							ui.Text(c, "短章筛选字数阈值").FontSize(12).TextColor(th.Text)
							thVal := float64(shortThreshold)
							n := components.NumberInput(c, &thVal, 50, 5000, 50)
							n.FillWidth()
							if n.Changed() {
								a.WS.Lock()
								a.WS.ShortChapThreshold = int(math.Round(thVal))
								a.WS.Unlock()
							}
						})
						ui.Column(c).Grow(1).PaddingTop(16).Children(func() {
							if components.Switch(c, &adv.AlwaysOnTop, "窗口总在最前").Changed() {
								dirty = true
								if a.Win != nil {
									a.Win.SetAlwaysOnTop(adv.AlwaysOnTop)
								}
							}
						})
					})

					ui.Divider(c)

					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
						ui.Column(c).Gap(2).Grow(1).Shrink(1).Children(func() {
							ui.Text(c, "当前配置文件（与原版 EasyPub config.xml 兼容）").FontSize(11.5).TextColor(th.TextMuted)
							ui.Text(c, cfgPath).FontSize(12).TextColor(th.Text).TruncateMiddle()
						})
						ui.Row(c).Gap(8).Shrink(0).Children(func() {
							if components.Button(c, "导入外部配置", components.ButtonOutline).Height(30).FontSize(12).Clicked() {
								a.pickConfigFileAsync()
							}
							if components.Button(c, "保存配置", components.ButtonPrimary).Height(30).FontSize(12).Clicked() {
								a.saveCurrentConfig()
							}
						})
					})
				})

				ui.Text(c, "EasyPub Desktop "+ver+" · Powered by MyGo & Onevra").
					FontSize(11).TextColor(th.TextMuted).FillWidth().TextAlign(ui.Center)

				if dirty {
					a.WS.Lock()
					a.WS.Cfg.Advanced = adv
					a.WS.Unlock()
				}
			})
		})
	})
}
