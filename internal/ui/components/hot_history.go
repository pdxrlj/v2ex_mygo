package components

import (
	"fmt"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// hotPanel draws the site's hot topics from the legacy "热议主题" feed. It
// mirrors the "我的主题" page: a title with a refresh action, a hint, then a
// scrolling list of topic rows. The list starts loading on the first draw.
func (v *View) hotPanel(c *ui.Context) {
	t := c.Theme()
	topics, loading, loadErr := v.hotStatus()

	ui.Column(c).FillWidth().FillHeight().Grow(1).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Children(func() {
			// The head keeps the card's inset; the list below spans the whole
			// card so its scrollbar can sit flush with the right edge.
			ui.Column(c).FillWidth().Padding(24, 24, 0, 24).Gap(14).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "热议主题").FontSize(20).FontWeight(700).TextColor(t.Text)
					if len(topics) > 0 {
						ui.Box(c).Padding(1, 8).Radius(999).
							Background(t.Accent.Alpha(0.12)).
							Children(func() {
								ui.Text(c, fmt.Sprintf("%d 个", len(topics))).FontSize(10).
									TextColor(t.Accent)
							})
					}
					ui.Spacer(c)

					label := "刷新"
					if loading {
						label = "刷新中…"
					}
					refresh := ui.ButtonBase(c).Label("刷新热议主题").
						Padding(5, 10).
						Radius(6).
						Background(t.Background).
						Border(1, t.Border.Alpha(0.4)).
						Cursor(ui.CursorPointer)
					if refresh.Hovered() {
						refresh.Background(t.Surface)
					}
					refresh.Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
							ui.Icon(c, icons.Refresh).FontSize(11).TextColor(t.TextMuted)
							ui.Text(c, label).FontSize(11).TextColor(t.Text)
						})
					})
					refresh.OnClick(func() { v.retryHot() })
				})

				ui.Text(c, "V2EX 当前的热门主题，点击标题可打开阅读。").
					FontSize(11).TextColor(t.TextMuted)

				ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25))
			})

			switch {
			case len(topics) > 0:
				ui.Scroll(c).FillWidth().Grow(1).
					ScrollbarInsets(0, 0, 0, 0).
					Children(func() {
						ui.Column(c).FillWidth().Padding(12, 24, 24, 24).
							Children(func() {
								for i, topic := range topics {
									v.topicRow(c, topic, topic.Member)
									if i < len(topics)-1 {
										ui.Box(c).FillWidth().Height(1).
											Background(t.Border.Alpha(0.12))
									}
								}
							})
					})
			case loading:
				ui.Column(c).FillWidth().Grow(1).Center().Gap(8).Children(func() {
					ui.Spinner(c).Label("正在加载热议主题")
					ui.Text(c, "正在加载热议主题…").FontSize(12).TextColor(t.TextMuted)
				})
			case loadErr != "":
				ui.Column(c).FillWidth().Grow(1).Center().Gap(10).Children(func() {
					ui.Text(c, loadErr+"。").FontSize(12).TextColor(t.TextMuted)
					ui.ButtonBase(c).Label("重新加载").
						Padding(5, 12).
						Radius(6).
						Border(1, t.Border.Alpha(0.4)).
						Children(func() {
							ui.Text(c, "重新加载").FontSize(12).TextColor(t.Text)
						}).
						OnClick(func() { v.retryHot() })
				})
			default:
				ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
					ui.Text(c, "暂时没有热议主题。").FontSize(12).TextColor(t.TextMuted)
				})
			}
		})
}

// historyPanel draws the topics the member has visited, newest first, read
// straight from the local history table. It offers a per-row remove and a
// clear-all action, with paging like the "我的主题" page.
func (v *View) historyPanel(c *ui.Context) {
	t := c.Theme()
	items, _ := v.HistoryRepo.List(0)
	start, end, pages, page := memberTopicsPageRange(len(items), v.historyPage)
	// Old visits stored before avatars existed are filled in from the API in
	// the background; only the rows on screen are looked up, so paging does
	// not burst the whole history at the API at once.
	v.fillHistoryPosters(items[start:end])

	ui.Column(c).FillWidth().FillHeight().Grow(1).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Children(func() {
			// The head keeps the card's inset; the list below spans the whole
			// card so its scrollbar can sit flush with the right edge.
			ui.Column(c).FillWidth().Padding(24, 24, 0, 24).Gap(14).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "浏览记录").FontSize(20).FontWeight(700).TextColor(t.Text)
					ui.Box(c).Padding(1, 8).Radius(999).
						Background(t.Accent.Alpha(0.12)).
						Children(func() {
							ui.Text(c, fmt.Sprintf("%d 个", len(items))).FontSize(10).
								TextColor(t.Accent)
						})
					ui.Spacer(c)
					if len(items) > 0 {
						clear := ui.ButtonBase(c).Label("清空浏览记录").
							Padding(5, 10).
							Radius(6).
							Background(t.Background).
							Border(1, t.Border.Alpha(0.4)).
							Cursor(ui.CursorPointer)
						if clear.Hovered() {
							clear.Background(t.Surface)
						}
						clear.Children(func() {
							ui.Text(c, "清空").FontSize(11).TextColor(t.Text)
						}).
							OnClick(func() {
								if err := v.HistoryRepo.Clear(); err != nil {
									v.ShowToast("清空浏览记录失败")
									return
								}
								v.historyPage = 1
								v.invalidate()
							})
					}
				})

				ui.Text(c, "打开过的主题会记在这里，按最近浏览时间排列。").
					FontSize(11).TextColor(t.TextMuted)

				ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25))
			})

			if len(items) == 0 {
				ui.Column(c).FillWidth().Grow(1).Center().Gap(8).Children(func() {
					ui.Icon(c, icons.History).FontSize(28).TextColor(t.TextMuted)
					ui.Text(c, "还没有浏览记录").FontSize(13).TextColor(t.TextMuted)
					ui.Text(c, "打开任意主题后，这里会记下它。").
						FontSize(11).TextColor(t.TextMuted)
				})
				return
			}

			ui.Scroll(c).FillWidth().Grow(1).
				ScrollbarInsets(0, 0, 0, 0).
				Children(func() {
					ui.Column(c).FillWidth().Padding(12, 24, 24, 24).Gap(6).
						Children(func() {
							for i := start; i < end; i++ {
								v.historyRow(c, items[i])
							}
						})
				})

			if pages > 1 {
				ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.2)).Margin(0, 24, 0, 24)
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).
					Padding(0, 24, 16, 24).Children(func() {
					ui.Text(c, fmt.Sprintf("第 %d / %d 页 · 共 %d 条", page, pages, len(items))).
						FontSize(11).TextColor(t.TextMuted)
					ui.Spacer(c)
					v.memberTopicsPageButton(c, "上一页", page > 1, func() {
						v.historyPage = page - 1
						v.invalidate()
					})
					v.memberTopicsPageButton(c, "下一页", page < pages, func() {
						v.historyPage = page + 1
						v.invalidate()
					})
				})
			}
		})
}

// historyRow shows one visited topic: its node, visit time and title, with
// an action to remove it from the history. Every row is the same quiet card,
// so nothing shifts when the pointer moves; the title leads and the node and
// time sit beneath it as metadata.
func (v *View) historyRow(c *ui.Context, item repo.HistoryTopic) {
	t := c.Theme()
	title := item.TopicTitle
	if title == "" {
		title = fmt.Sprintf("主题 #%d", item.TopicID)
	}

	row := ui.Row(c).FillWidth().Padding(12, 14).Radius(10).
		Gap(12).AlignItems(ui.Center).
		Background(t.Surface)
	row.Children(func() {
		// The poster's avatar leads the row, with a themed fallback when the
		// API carried no picture.
		if item.AvatarURL != "" {
			ui.Avatar(c, item.MemberName,
				v.nodeAvatarBitmap(v.ProxyURL, item.AvatarURL)).Size(30, 30)
		} else {
			ui.Box(c).Size(30, 30).Radius(8).
				Background(t.Accent.Alpha(0.12)).Center().
				Children(func() {
					ui.Icon(c, icons.History).FontSize(15).TextColor(t.Accent)
				})
		}

		open := ui.ButtonBase(c).Label("打开浏览记录主题").Grow(1).
			AlignItems(ui.Start).Cursor(ui.CursorPointer)
		open.Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Start).Gap(6).Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(600).
					TextColor(t.Text).MaxLines(2).FillWidth()

				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					if item.NodeName != "" {
						ui.Box(c).Padding(1, 7).Radius(999).
							Background(t.Accent.Alpha(0.12)).
							Children(func() {
								ui.Text(c, item.NodeName).FontSize(10).
									TextColor(t.Accent)
							})
					}
					ui.Text(c, timeAgo(item.VisitedAt.Unix())).FontSize(10).
						TextColor(t.TextMuted).SingleLine()
				})
			})
		})
		open.OnClick(func() {
			OpenTopicWindow(v, api.TopicInfo{ID: item.TopicID, Title: item.TopicTitle})
		})

		remove := ui.ButtonBase(c).Label("移除浏览记录").
			Padding(6, 10).Radius(6).Cursor(ui.CursorPointer)
		if remove.Hovered() {
			remove.Background(t.Background)
		}
		remove.Children(func() {
			ui.Icon(c, icons.Close).FontSize(14).TextColor(t.TextMuted)
		}).
			OnClick(func() {
				if err := v.HistoryRepo.Remove(item.TopicID); err != nil {
					v.ShowToast("移除浏览记录失败")
					return
				}
				v.invalidate()
			})
	})
}
