package components

import (
	"fmt"
	"strings"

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

// historyLoadMoreDistance is how close to the history list's end the scroll
// may come before the next page is added.
const historyLoadMoreDistance float32 = 120

// historyPanel draws the topics the member has visited, newest first, read
// straight from the local history table. It offers title search, a per-row
// remove and a clear-all action; the list adds pages as its scroll nears
// the end instead of asking for clicks.
func (v *View) historyPanel(c *ui.Context) {
	t := c.Theme()
	items, historyGen := v.historySnapshot()
	if len(items) == 0 {
		// Nothing is left to filter or page through; start clean when new
		// visits arrive later.
		v.historyQuery = ""
		v.historyPage = 1
		v.historySized = false
		v.historyLoadPending = false
		v.resetHistoryScroll()
	}
	query := strings.TrimSpace(v.historyQuery)
	matched := v.historyFiltered(items, historyGen)

	ui.Column(c).FillWidth().FillHeight().Grow(1).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Children(func() {
			// The head keeps the card's inset; the list below spans the whole
			// card so its scrollbar can sit flush with the right edge.
			ui.Column(c).FillWidth().Padding(24, 24, 0, 24).Gap(14).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "浏览记录").FontSize(20).FontWeight(700).TextColor(t.Text)
					count := fmt.Sprintf("%d 个", len(items))
					if query != "" {
						count = fmt.Sprintf("%d / %d 个", len(matched), len(items))
					}
					ui.Box(c).Padding(1, 8).Radius(999).
						Background(t.Accent.Alpha(0.12)).
						Children(func() {
							ui.Text(c, count).FontSize(10).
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
								v.invalidateHistoryCache()
								v.historyPage = 1
								v.historyQuery = ""
								v.historySized = false
								v.historyLoadPending = false
								v.resetHistoryScroll()
								v.invalidate()
							})
					}
				})

				ui.Text(c, "打开过的主题会记在这里，按最近浏览时间排列。").
					FontSize(11).TextColor(t.TextMuted)

				if len(items) > 0 {
					field := ui.SearchField(c, &v.historyQuery).
						Placeholder("搜索标题…").
						PlaceholderColor(t.TextMuted.Alpha(0.85)).
						FontSize(12.5).
						Height(34).
						Padding(0, 10).
						Radius(8).
						Background(t.Background).
						Border(1, t.Border.Alpha(0.4)).
						Label("搜索浏览记录标题").
						FillWidth()
					if field.Changed() {
						// A new filter starts from the first page, at the
						// top, rather than keeping pages loaded for the old
						// query.
						v.historyPage = 1
						v.historySized = false
						v.historyLoadPending = false
						v.resetHistoryScroll()
						query = strings.TrimSpace(v.historyQuery)
						matched = v.historyFiltered(items, historyGen)
						v.invalidate()
					}
				}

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

			if len(matched) == 0 {
				ui.Column(c).FillWidth().Grow(1).Center().Gap(8).Children(func() {
					ui.Icon(c, icons.History).FontSize(28).TextColor(t.TextMuted)
					ui.Text(c, "没有匹配的浏览记录").FontSize(13).TextColor(t.TextMuted)
					ui.Text(c, "换个关键词试试，或清空搜索框查看全部记录。").
						FontSize(11).TextColor(t.TextMuted)
					ui.ButtonBase(c).Label("清空浏览记录搜索").
						Padding(5, 12).
						Radius(6).
						Border(1, t.Border.Alpha(0.4)).
						Children(func() {
							ui.Text(c, "清空搜索").FontSize(11).TextColor(t.Text)
						}).
						OnClick(func() {
							v.historyQuery = ""
							v.historyPage = 1
							v.historySized = false
							v.historyLoadPending = false
							v.resetHistoryScroll()
							v.invalidate()
						})
				})
				return
			}

			_, visible, totalPages, loadedPages := memberTopicsPageRange(len(matched), v.historyPage)
			v.historyPage = loadedPages
			// Old visits stored before avatars existed are filled in from the
			// API in the background; only the rows loaded so far are looked
			// up, so scrolling does not burst the whole history at once.
			v.fillHistoryPosters(matched[:visible])

			ui.Scroll(c).FillWidth().Grow(1).
				TrackScroll(&v.HistoryScroll).
				ScrollbarInsets(0, 0, 0, 0).
				Children(func() {
					ui.Column(c).FillWidth().Padding(12, 24, 24, 24).Gap(6).
						Children(func() {
							for i := 0; i < visible; i++ {
								v.historyRow(c, matched[i])
							}
							v.historyListFooter(c, visible, len(matched), totalPages)
						})
				})

			v.maybeLoadMoreHistory(len(matched))
		})
}

// historyListFooter tells the reader how many matching rows are loaded and
// whether scrolling will bring more. Short lists that fit one page need no
// footer, as the old pager was hidden for them too.
func (v *View) historyListFooter(c *ui.Context, visible, total, pages int) {
	if pages <= 1 {
		return
	}
	t := c.Theme()
	label := fmt.Sprintf("已加载 %d / %d 条 · 继续向下滚动加载更多", visible, total)
	if visible >= total {
		label = fmt.Sprintf("已加载全部 %d 条", total)
	}
	ui.Row(c).FillWidth().Center().Padding(10, 0, 4, 0).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
	})
}

// maybeLoadMoreHistory adds the next page once the list is near its end.
// Rows are local, so the next page shows on the following frame; a list too
// short to scroll loads until it fills the pane or runs out of rows.
func (v *View) maybeLoadMoreHistory(total int) {
	_, _, pages, loaded := memberTopicsPageRange(total, v.historyPage)
	v.historyPage = loaded
	if loaded >= pages {
		v.historyLoadPending = false
		return
	}
	if !v.historySized {
		// MaxY is still 0 before the first layout; wait a frame so a list
		// that fits on screen is told apart from one not laid out yet.
		v.historySized = true
		v.invalidate()
		return
	}
	if v.historyLoadPending {
		// This frame appended the previous page's rows, but MaxY still
		// belongs to the layout before them. Wait for the new layout before
		// judging whether the list is still near its end, so one scroll
		// adds one page instead of every remaining page.
		v.historyLoadPending = false
		v.invalidate()
		return
	}
	if v.HistoryScroll.MaxY > 0 &&
		v.HistoryScroll.Y < v.HistoryScroll.MaxY-historyLoadMoreDistance {
		return
	}
	v.historyPage = loaded + 1
	v.historyLoadPending = true
	v.invalidate()
}

// resetHistoryScroll returns the history list to its top, as a new search or
// clearing the records does.
func (v *View) resetHistoryScroll() {
	v.HistoryScroll.X, v.HistoryScroll.Y = 0, 0
}

// filterHistoryByTitle keeps the visits whose title contains every
// whitespace-separated term in query, ignoring case. An empty query keeps
// the whole list in its existing order.
func filterHistoryByTitle(items []repo.HistoryTopic, query string) []repo.HistoryTopic {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return items
	}
	matched := make([]repo.HistoryTopic, 0, len(items))
	for _, item := range items {
		title := strings.ToLower(historyTopicTitle(item))
		ok := true
		for _, term := range terms {
			if !strings.Contains(title, term) {
				ok = false
				break
			}
		}
		if ok {
			matched = append(matched, item)
		}
	}
	return matched
}

// historyTopicTitle returns the title a history row shows, falling back to
// the topic id when an old visit was saved without one.
func historyTopicTitle(item repo.HistoryTopic) string {
	if item.TopicTitle != "" {
		return item.TopicTitle
	}
	return fmt.Sprintf("主题 #%d", item.TopicID)
}

// historyRow shows one visited topic: its node, visit time and title, with
// an action to remove it from the history. Every row is the same quiet card,
// so nothing shifts when the pointer moves; the title leads and the node and
// time sit beneath it as metadata.
func (v *View) historyRow(c *ui.Context, item repo.HistoryTopic) {
	t := c.Theme()
	title := historyTopicTitle(item)

	row := ui.Row(c).FillWidth().Padding(12, 14).Radius(10).
		Gap(12).AlignItems(ui.Center).
		Background(t.Surface)
	row.Children(func() {
		// The poster's avatar leads the row, with a themed fallback when the
		// API carried no picture.
		if item.AvatarURL != "" {
			avatarSquare(c, item.MemberName,
				v.nodeAvatarBitmap(v.ProxyURL, item.AvatarURL), 30)
		} else {
			ui.Box(c).Size(30, 30).Radius(avatarSquareRadius(30)).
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
				v.invalidateHistoryCache()
				v.invalidate()
			})
	})
}
