package components

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mygo_demo/internal/api"
	"mygo_demo/internal/autostart"
	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Detail draws the right column, whose content follows the sidebar's choice.
func (v *View) Detail(c *ui.Context) {
	t := c.Theme()

	switch v.Nav {
	case "my-topics":
		// This page fills the column to its right and bottom edges, like
		// the node detail: no right or bottom padding, so the card runs to
		// the window's edge with square corners.
		ui.Column(c).Grow(1).FillHeight().
			Padding(20, 0, 0, 20).
			Background(t.Surface).
			Children(func() {
				v.memberTopicsPanel(c)
			})
	case "profile", "settings":
		ui.Scroll(c).Grow(1).FillHeight().Children(func() {
			ui.Column(c).FillWidth().Padding(20).Gap(14).Background(t.Surface).Children(func() {
				if v.Nav == "profile" {
					v.profilePanel(c)
				} else {
					v.settingsPanel(c)
				}
			})
		})
	case "messages", "subscriptions":
		// Like "我的主题", these pages fill the column edge to edge so the
		// head stays put and only the list scrolls inside the card.
		ui.Column(c).Grow(1).FillHeight().
			Padding(20, 0, 0, 20).
			Background(t.Surface).
			Children(func() {
				if v.Nav == "messages" {
					v.notificationsPanel(c)
				} else {
					v.subscriptionsPanel(c)
				}
			})
	case "hot", "history":
		// Like "我的主题", these pages fill the column edge to edge so the
		// head stays put and only the list scrolls beneath it.
		ui.Column(c).Grow(1).FillHeight().
			Padding(20, 0, 0, 20).
			Background(t.Surface).
			Children(func() {
				if v.Nav == "hot" {
					v.hotPanel(c)
				} else {
					v.historyPanel(c)
				}
			})
	default:
		// The node detail fills the column instead of scrolling as a whole:
		// its header keeps its size and the topic list takes the rest. No
		// right or bottom padding, so the card runs to the window's edge and
		// the list's scrollbar sits in its right gutter.
		ui.Column(c).Grow(1).FillHeight().
			Padding(20, 0, 0, 20).
			Gap(14).
			Background(t.Surface).
			Children(func() {
				if v.nodesLoading() || v.nodesError() != "" {
					v.nodePanelPlaceholder(c)
					return
				}
				v.nodeDetail(c, v.selectedNode())
			})
	}
}

// nodePanelPlaceholder fills the detail column while the node listing loads,
// or after its fetch failed.
func (v *View) nodePanelPlaceholder(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().Grow(1).
		Padding(16).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Center().
		Gap(10).
		Children(func() {
			if err := v.nodesError(); err != "" {
				ui.Text(c, err).FontSize(13).TextColor(t.TextMuted)
				ui.ButtonBase(c).Label("重新加载节点").
					Padding(5, 12).
					Radius(6).
					Border(1, t.Border.Alpha(0.4)).
					Children(func() {
						ui.Text(c, "重新加载").FontSize(12).TextColor(t.Text)
					}).
					OnClick(func() { v.retryNodes() })
				return
			}
			ui.Spinner(c).Label("正在加载节点")
			ui.Text(c, "正在加载节点列表…").FontSize(12).TextColor(t.TextMuted)
		})
}

// nodeDetail draws the node and its newest topics as one panel: the
// overview on top, a hairline, then a list that scrolls to the panel's
// edge, so the two read together rather than as separate cards.
func (v *View) nodeDetail(c *ui.Context, n api.AllNodeInfo) {
	t := c.Theme()
	list := v.nodeTopicList(n.Name)
	topics, authors, loading, loadErr := list.snapshot()

	ui.Column(c).FillWidth().Grow(1).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Children(func() {
			// The overview keeps the card's inset; the list below spans the
			// whole card so its scrollbar can sit at the card's right edge.
			ui.Column(c).FillWidth().Padding(16, 16, 0, 16).Gap(12).Children(func() {
				v.nodeHeader(c, n)
				v.nodeStats(c, n)

				ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25))

				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "最新主题").FontSize(13).FontWeight(600).
						TextColor(t.Text).Grow(1)
					ui.Text(c, "来自 "+n.Name).FontSize(11).
						TextColor(t.TextMuted)
				})
			})

			if len(topics) == 0 {
				ui.Column(c).FillWidth().Grow(1).Padding(12, 16, 16, 16).Children(func() {
					v.topicListPlaceholder(c, loading, loadErr)
				})
				return
			}

			// The bar sits flush with the card's right edge, matching the
			// other topic lists, so every list scrolls in the same gutter.
			ui.Scroll(c).FillWidth().Grow(1).TrackScroll(&v.TopicScroll).
				ScrollbarInsets(0, 0, 0, 0).
				Children(func() {
					ui.Column(c).FillWidth().Padding(12, 16, 8, 16).
						Children(func() {
							for i, topic := range topics {
								v.topicRow(c, topic, authors[topic.ID])
								if i < len(topics)-1 {
									ui.Box(c).FillWidth().Height(1).
										Background(t.Border.Alpha(0.15))
								}
							}

							// Paging runs in the background; this keeps the
							// scroll's end telling the user more is coming.
							if loading {
								ui.Row(c).FillWidth().Padding(12).Center().Gap(8).
									Children(func() {
										ui.Spinner(c).Label("正在加载更多主题")
										ui.Text(c, "正在加载更多主题…").FontSize(11).
											TextColor(t.TextMuted)
									})
							}
							if loadErr != "" {
								ui.Text(c, "加载更多主题失败。").FontSize(11).
									TextColor(t.TextMuted)
							}
						})
				})

			// Loads the next page when the list is scrolled to its end.
			v.maybeLoadMoreTopics(n.Name)
		})
}

// topicListPlaceholder fills the list area while the first page is in
// flight: skeleton rows in the shape of the list keep its height while the
// data arrives. That it is loading is said once, by the bar over the top of
// the window, rather than again here.
func (v *View) topicListPlaceholder(c *ui.Context, loading bool, loadErr string) {
	t := c.Theme()
	switch {
	case loading:
		ui.Column(c).FillWidth().Grow(1).Gap(14).Children(func() {
			for range 3 {
				v.topicSkeleton(c)
			}
		})
	case loadErr != "":
		ui.Text(c, loadErr+"。").FontSize(12).TextColor(t.TextMuted)
	default:
		ui.Text(c, "暂时没有获取到主题。").FontSize(12).TextColor(t.TextMuted)
	}
}

// topicSkeleton is one placeholder row shaped like a topic row, so the
// list does not jump when the real rows arrive.
func (v *View) topicSkeleton(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Padding(8, 4).Gap(10).AlignItems(ui.Start).
		Children(func() {
			ui.Box(c).Size(26, 26).Radius(7).Background(t.Surface)
			ui.Column(c).Grow(1).Gap(7).Children(func() {
				ui.Box(c).Width(120).Height(10).Radius(4).Background(t.Surface)
				ui.Box(c).FillWidth().Height(12).Radius(4).Background(t.Surface)
				ui.Box(c).Width(180).Height(10).Radius(4).Background(t.Surface)
			})
		})
}

func (v *View) nodeHeader(c *ui.Context, n api.AllNodeInfo) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).
		Children(func() {
			ui.Box(c).Size(40, 40).Radius(10).
				Background(t.Accent.Alpha(0.12)).Center().
				Children(func() {
					ui.Icon(c, icons.Nodes).FontSize(19).TextColor(t.Accent)
				})

			// The description sits right under the title, in the same
			// column, so the eye reads from the name straight into what the
			// node is about before the actions.
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, n.Title).FontSize(17).FontWeight(700).
					TextColor(t.Text).SingleLine()
				if header := plainText(n.Header); header != "" {
					ui.Text(c, header).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
				}
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				v.refreshButton(c, n)
				v.favoriteButton(c, n)
			})
		})
}

// nodeStats is one quiet bar under the header with the node's three
// figures as equal tiles, divided by hairlines, instead of three separate
// pills drifting apart across a wide card.
func (v *View) nodeStats(c *ui.Context, n api.AllNodeInfo) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).
		Padding(9, 4).Radius(8).Background(t.Surface).
		Children(func() {
			v.nodeStat(c, icons.Topics, "主题总数", formatNumber(n.Topics))
			ui.Box(c).Width(1).Height(16).Background(t.Border.Alpha(0.25))
			v.nodeStat(c, icons.Star, "收藏人数", formatNumber(n.Stars))
			ui.Box(c).Width(1).Height(16).Background(t.Border.Alpha(0.25))
			v.nodeStat(c, icons.Nodes, "节点分类", nodeCategory(n))
		})
}

// nodeStat is one tile of the stats bar: the icon and label sit inline
// with the value, so the bar reads as one line of figures.
func (v *View) nodeStat(c *ui.Context, icon *ui.SVG, label, value string) {
	t := c.Theme()
	ui.Row(c).Grow(1).Gap(6).AlignItems(ui.Center).Padding(0, 12).Children(func() {
		ui.Icon(c, icon).FontSize(12).TextColor(t.Accent)
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).SingleLine()
		ui.Text(c, value).FontSize(12).FontWeight(600).
			TextColor(t.Text).SingleLine()
	})
}

// refreshButton drops the node's cached topics and loads them again from the
// network, so the detail shows the current list.
func (v *View) refreshButton(c *ui.Context, n api.AllNodeInfo) {
	t := c.Theme()
	button := ui.ButtonBase(c).Label("刷新节点").
		Size(28, 28).
		Radius(6).
		Center().
		Cursor(ui.CursorPointer)
	if button.Hovered() {
		button.Background(t.Accent.Alpha(0.08))
	}
	button.Children(func() {
		ui.Icon(c, icons.Refresh).FontSize(14).TextColor(t.TextMuted)
	}).
		OnClick(func() {
			v.refreshNodeTopics(n.Name)
		})
}

// favoriteButton toggles the node in the local favorites table.
func (v *View) favoriteButton(c *ui.Context, n api.AllNodeInfo) {
	t := c.Theme()

	starColor := t.Warning
	starBg := t.Warning.Alpha(0.12)
	starLabel := "已收藏"
	if !n.IsFavorite {
		starColor = t.TextMuted
		starBg = t.Surface
		starLabel = "收藏"
	}

	ui.ButtonBase(c).Label("收藏节点").
		Padding(5, 10).
		Radius(6).
		Background(starBg).
		Gap(4).
		AlignItems(ui.Center).
		Children(func() {
			if n.IsFavorite {
				ui.Icon(c, icons.StarFilled).FontSize(14).TextColor(starColor)
			} else {
				ui.Icon(c, icons.Star).FontSize(14).TextColor(starColor)
			}
			ui.Text(c, starLabel).FontSize(11).TextColor(starColor)
		}).
		OnClick(func() {
			if _, err := v.FavoritesRepo.ToggleFavorite(n.Name, n.Title); err != nil {
				v.ShowToast("更新收藏失败")
				return
			}
			v.invalidateFavorites()
			v.invalidate()
		})
}

// topicRow shows one topic the way a feed row does. The API 2.0 node topics
// carry no member, so the poster is read from the node's public page; a row
// without one falls back to a topic icon.
func (v *View) topicRow(c *ui.Context, topic api.TopicInfo, author *api.MemberInfo) {
	t := c.Theme()

	meta := timeAgo(topic.Created)
	if author != nil && author.Username != "" {
		meta = author.Username + " · " + meta
	}
	avatarURL := author.AvatarURL()

	row := ui.ButtonBase(c).FillWidth().
		Padding(8, 4).
		Gap(10).
		AlignItems(ui.Start).
		Cursor(ui.CursorPointer)
	row.Children(func() {
		if avatarURL != "" {
			avatarSquare(c, author.Username,
				v.nodeAvatarBitmap(v.ProxyURL, avatarURL), 26)
		} else {
			ui.Box(c).Size(26, 26).Radius(avatarSquareRadius(26)).
				Background(t.Surface).Center().
				Children(func() {
					ui.Icon(c, icons.Topics).FontSize(13).TextColor(t.Accent)
				})
		}

		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, meta).FontSize(11).
					TextColor(t.TextMuted).SingleLine()
				ui.Spacer(c)
				ui.Box(c).Padding(1, 7).Radius(999).
					Background(t.Surface).
					Children(func() {
						ui.Text(c, strconv.Itoa(topic.Replies)).FontSize(10).
							TextColor(t.Accent)
					})
			})

			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
				ui.Text(c, topic.Title).FontSize(13).FontWeight(600).
					TextColor(t.Text).MaxLines(2).Grow(1)

				if topic.LastReplyBy != "" {
					ui.Text(c, "最后回复 "+topic.LastReplyBy).FontSize(11).
						TextColor(t.TextMuted).SingleLine()
				}
			})
		})
	})
	// Already opened topics step back in the list so unread ones stand out.
	if v.topicVisited(topic.ID) {
		row = row.Opacity(readTopicOpacity)
	}
	row.OnClick(func() {
		OpenTopicWindow(v, topic)
	})
}

// plainText strips the HTML the API returns for fields such as a node's
// header, keeping the readable text.
func plainText(s string) string {
	return strings.TrimSpace(richtext.ParseHTML(s).PlainText())
}

// topicURL returns the topic's site page, falling back to its id.
func topicURL(topic api.TopicInfo) string {
	if topic.URL != "" {
		return topic.URL
	}
	return "https://www.v2ex.com/t/" + strconv.Itoa(topic.ID)
}

// nodeCategory names the node's section, for the stats row. Root nodes
// report "v2ex" as their parent, which reads better spelled out.
func nodeCategory(n api.AllNodeInfo) string {
	switch n.ParentNodeName {
	case "":
		return "独立节点"
	case "v2ex":
		return "根节点"
	}
	return n.ParentNodeName
}

// statChip is one compact figure of the node card.
func (v *View) profilePanel(c *ui.Context) {
	t := c.Theme()
	user, loading, loadErr := v.userStatus()

	ui.Column(c).FillWidth().
		Padding(24).
		Radius(12).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Gap(16).
		Children(func() {
			if user == nil {
				if !loading && loadErr != "" {
					ui.Text(c, loadErr+"，请检查 Token 和网络。").FontSize(13).
						TextColor(t.TextMuted)
					ui.ButtonBase(c).Label("重新获取账号资料").
						Padding(5, 12).
						Radius(6).
						Border(1, t.Border.Alpha(0.4)).
						Children(func() {
							ui.Text(c, "重新获取").FontSize(12).TextColor(t.Text)
						}).
						OnClick(func() { v.retryUser() })
					return
				}
				ui.Text(c, "正在获取账号资料…").FontSize(13).TextColor(t.TextMuted)
				return
			}

			ui.Row(c).Gap(18).AlignItems(ui.Center).Children(func() {
				v.userAvatar(c, 72)
				ui.Column(c).Gap(4).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, user.Username).FontSize(22).FontWeight(700).TextColor(t.Text)
						if user.Pro > 0 {
							ui.Badge(c, "PRO")
						}
					})
					ui.Text(c, "加入于 "+formatDate(user.Created)).FontSize(12).TextColor(t.TextMuted)
					ui.Text(c, "在 V2EX 打开主页 →").FontSize(12).TextColor(t.Accent).
						OnClick(func() {
							go mygo.Shell.OpenExternal(profileURL(user))
						})
				})
			})

			if user.Tagline != "" {
				ui.Text(c, user.Tagline).FontSize(12).TextColor(t.TextMuted)
			}

			v.profileInfo(c, user)

			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25))
			ui.Text(c, "Biography").FontSize(11).FontWeight(600).TextColor(t.TextMuted)
			ui.Text(c, profileBio(user)).FontSize(13).TextColor(t.Text)
		})
}

// memberTopicsPageSize is how many rows one page holds. The legacy endpoint
// returns the whole batch at once, so the paging happens here.
const memberTopicsPageSize = 20

// memberTopicsPageRange returns the slice bounds of one page and the number
// of pages, clamping a page that no longer exists after a refresh.
func memberTopicsPageRange(total, page int) (start, end, pages, current int) {
	pages = (total + memberTopicsPageSize - 1) / memberTopicsPageSize
	if pages < 1 {
		pages = 1
	}
	current = min(max(page, 1), pages)
	start = (current - 1) * memberTopicsPageSize
	end = min(start+memberTopicsPageSize, total)
	return
}

// memberTopicsPanel lists the topics the account created, newest first, as
// the sidebar's "我的主题" page. The card fills the column: the list scrolls
// inside it and the pager stays at its bottom edge.
func (v *View) memberTopicsPanel(c *ui.Context) {
	t := c.Theme()
	topics, loading, loadErr := v.memberTopicsStatus()
	user, userLoading, userErr := v.userStatus()
	start, end, pages, page := memberTopicsPageRange(len(topics), v.memberTopicsPage)

	ui.Column(c).FillWidth().FillHeight().Grow(1).
		Padding(24).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Gap(14).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "我的主题").FontSize(20).FontWeight(700).TextColor(t.Text)
				if len(topics) > 0 {
					ui.Box(c).Padding(1, 8).Radius(999).
						Background(t.Accent.Alpha(0.12)).
						Children(func() {
							ui.Text(c, fmt.Sprintf("%d 个", len(topics))).FontSize(10).
								TextColor(t.Accent)
						})
				}
				ui.Spacer(c)

				refreshLabel := "刷新"
				if loading {
					refreshLabel = "刷新中…"
				}
				refresh := ui.ButtonBase(c).Label("刷新我的主题").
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
						ui.Text(c, refreshLabel).FontSize(11).TextColor(t.Text)
					})
				})
				refresh.OnClick(func() { v.retryMemberTopics() })
			})

			ui.Text(c, "你在 V2EX 发布过的主题，按发布时间从新到旧排列。").
				FontSize(11).TextColor(t.TextMuted)

			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25))

			// The list needs the member name, which only the profile carries.
			if user == nil {
				ui.Column(c).FillWidth().Grow(1).Center().Gap(10).Children(func() {
					if userErr != "" && !userLoading {
						ui.Text(c, "获取账号资料失败，请检查 Token 和网络。").FontSize(12).
							TextColor(t.TextMuted)
						ui.ButtonBase(c).Label("重新获取账号资料").
							Padding(5, 12).
							Radius(6).
							Border(1, t.Border.Alpha(0.4)).
							Children(func() {
								ui.Text(c, "重新获取").FontSize(12).TextColor(t.Text)
							}).
							OnClick(func() {
								v.retryUser()
								v.retryMemberTopics()
							})
						return
					}
					ui.Text(c, "正在获取账号资料…").FontSize(12).TextColor(t.TextMuted)
				})
				return
			}

			switch {
			case len(topics) > 0:
				ui.Scroll(c).FillWidth().Grow(1).Children(func() {
					ui.Column(c).FillWidth().Children(func() {
						for i := start; i < end; i++ {
							v.memberTopicRow(c, topics[i])
							if i < end-1 {
								ui.Box(c).FillWidth().Height(1).
									Background(t.Border.Alpha(0.12))
							}
						}
					})
				})
			case loading:
				ui.Column(c).FillWidth().Grow(1).Center().Gap(8).Children(func() {
					ui.Spinner(c).Label("正在加载我的主题")
					ui.Text(c, "正在加载我的主题…").FontSize(12).TextColor(t.TextMuted)
				})
			case loadErr != "":
				ui.Column(c).FillWidth().Grow(1).Center().Gap(10).Children(func() {
					ui.Text(c, loadErr+"。").FontSize(12).TextColor(t.TextMuted)
					ui.ButtonBase(c).Label("重新加载我的主题").
						Padding(5, 12).
						Radius(6).
						Border(1, t.Border.Alpha(0.4)).
						Children(func() {
							ui.Text(c, "重新加载").FontSize(12).TextColor(t.Text)
						}).
						OnClick(func() { v.retryMemberTopics() })
				})
			default:
				ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
					ui.Text(c, "你还没有在 V2EX 发布过主题。").FontSize(12).
						TextColor(t.TextMuted)
				})
			}

			if pages > 1 {
				ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.2))
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, fmt.Sprintf("第 %d / %d 页 · 共 %d 个", page, pages, len(topics))).
						FontSize(11).TextColor(t.TextMuted)
					ui.Spacer(c)
					v.memberTopicsPageButton(c, "上一页", page > 1, func() {
						v.memberTopicsPage = page - 1
						v.invalidate()
					})
					v.memberTopicsPageButton(c, "下一页", page < pages, func() {
						v.memberTopicsPage = page + 1
						v.invalidate()
					})
				})
			}
		})
}

// memberTopicsPageButton draws one pager button, faded while the page it
// leads to does not exist.
func (v *View) memberTopicsPageButton(c *ui.Context, label string, enabled bool, onClick func()) {
	t := c.Theme()
	color := t.Text
	if !enabled {
		color = t.TextMuted.Alpha(0.6)
	}

	btn := ui.ButtonBase(c).Label(label).
		Padding(5, 12).
		Radius(6).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4))
	if enabled {
		btn.Cursor(ui.CursorPointer)
		if btn.Hovered() {
			btn.Background(t.Surface)
		}
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(color)
	})
	if enabled {
		btn.OnClick(onClick)
	}
}

// memberTopicRow is one topic the account created: its node, its age, its
// reply count, then the title and the last replier.
func (v *View) memberTopicRow(c *ui.Context, topic api.TopicInfo) {
	t := c.Theme()

	row := ui.ButtonBase(c).FillWidth().
		Padding(8, 6).
		Radius(8).
		Gap(10).
		AlignItems(ui.Start).
		Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(t.Surface)
	}

	row.Children(func() {
		ui.Box(c).Size(26, 26).Radius(7).
			Background(t.Surface).Center().
			Children(func() {
				ui.Icon(c, icons.Topics).FontSize(13).TextColor(t.Accent)
			})

		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				if topic.Node != nil && topic.Node.Name != "" {
					ui.Box(c).Padding(1, 7).Radius(999).
						Background(t.Surface).
						Children(func() {
							ui.Text(c, topic.Node.Name).FontSize(10).
								TextColor(t.Accent)
						})
				}
				ui.Text(c, timeAgo(topic.Created)).FontSize(11).
					TextColor(t.TextMuted).SingleLine()
				ui.Spacer(c)
				ui.Text(c, fmt.Sprintf("%d 回复", topic.Replies)).FontSize(10).
					TextColor(t.TextMuted).SingleLine()
			})

			ui.Text(c, topic.Title).FontSize(13).FontWeight(600).
				TextColor(t.Text).MaxLines(2)

			if topic.LastReplyBy != "" {
				ui.Text(c, "最后回复 "+topic.LastReplyBy).FontSize(11).
					TextColor(t.TextMuted).SingleLine()
			}
		})
	})

	if v.topicVisited(topic.ID) {
		row = row.Opacity(readTopicOpacity)
	}
	row.OnClick(func() {
		OpenTopicWindow(v, topic)
	})
}

// profileInfo lists the fields the member endpoint returns, skipping the
// ones the account left empty. Links open in the default browser. The coin
// balance comes from the web login, so it shows only while that is signed
// in.
func (v *View) profileInfo(c *ui.Context, user *api.ProfileResult) {
	if cookie, _, _, _, _ := v.webSnapshot(); cookie != "" {
		v.maybeRefreshWebStatus()
	}
	cookie, balance, busy, _, _ := v.webSnapshot()

	ui.Column(c).FillWidth().Gap(6).Children(func() {
		v.profileRow(c, "用户 ID", strconv.Itoa(user.ID), "")
		if user.Location != "" {
			v.profileRow(c, "所在地", user.Location, "")
		}
		if user.Website != "" {
			v.profileRow(c, "个人网站", user.Website, user.Website)
		}
		if user.GitHub != nil && *user.GitHub != "" {
			v.profileRow(c, "GitHub", "@"+*user.GitHub, "https://github.com/"+*user.GitHub)
		}
		if user.Twitter != nil && *user.Twitter != "" {
			v.profileRow(c, "Twitter", "@"+*user.Twitter, "https://twitter.com/"+*user.Twitter)
		}
		if user.PSN != nil && *user.PSN != "" {
			v.profileRow(c, "PSN", *user.PSN, "https://psnprofiles.com/"+*user.PSN)
		}
		if user.BTC != nil && *user.BTC != "" {
			v.profileRow(c, "BTC", *user.BTC, "")
		}
		if cookie != "" {
			value := balance
			switch {
			case value != "":
			case busy:
				value = "获取中…"
			default:
				value = "—"
			}
			v.profileRow(c, "金币余额", value, "")
		}
		v.profileRow(c, "账号状态", profileStatus(user), "")
		v.profileRow(c, "资料更新", formatDate(user.LastModified), "")
	})
}

// profileRow draws one label and value; a non-empty link opens in the
// browser.
func (v *View) profileRow(c *ui.Context, label, value, link string) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, label).Width(72).FontSize(12).TextColor(t.TextMuted)
		text := ui.Text(c, value).FontSize(12).TextColor(t.Text).Grow(1).SingleLine()
		if link != "" {
			text.TextColor(t.Accent).OnClick(func() {
				go mygo.Shell.OpenExternal(link)
			})
		}
	})
}

// profileStatus names the account tier.
func profileStatus(user *api.ProfileResult) string {
	if user.Pro > 0 {
		return "PRO 会员"
	}
	return "普通会员"
}

// profileURL returns the site page of the account, falling back to the
// member path when the API did not include a URL.
func profileURL(user *api.ProfileResult) string {
	if user.URL != "" {
		return user.URL
	}
	return "https://www.v2ex.com/member/" + user.Username
}

// profileBio returns the account's bio, or a placeholder when it has none.
func profileBio(user *api.ProfileResult) string {
	if user.Bio != "" {
		return user.Bio
	}
	return "这个账号还没有填写个人简介。"
}

// formatDate renders a V2EX unix timestamp as a date, since the API returns
// seconds rather than a formatted string.
func formatDate(unix int64) string {
	if unix <= 0 {
		return "未知"
	}
	return time.Unix(unix, 0).Format("2006-01-02")
}

// formatDateTime renders a timestamp with its time of day.
func formatDateTime(unix int64) string {
	if unix <= 0 {
		return "未知"
	}
	return time.Unix(unix, 0).Format("2006-01-02 15:04")
}

// timeAgo renders a timestamp as how long ago it was, falling back to the
// date for anything older than a month.
func timeAgo(unix int64) string {
	if unix <= 0 {
		return "未知"
	}

	d := time.Since(time.Unix(unix, 0))
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	}
	return formatDate(unix)
}

func (v *View) settingsPanel(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().
		Padding(24).
		Radius(12).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Gap(14).
		Children(func() {
			ui.Text(c, "系统设置").FontSize(20).FontWeight(700).TextColor(t.Text)
			ui.Text(c, "Token、网页登录、代理、AI 模型、通知、更新与本地数据设置。").FontSize(12).TextColor(t.TextMuted)
			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25))

			v.tokenSettingRow(c)
			v.webSessionCard(c)
			v.proxySettingRow(c)
			v.aiSettingCard(c)
			v.notificationPollSettingRow(c)
			v.subscriptionSettingRow(c)
			v.autoStartSettingRow(c)
			v.updateSettingCard(c)
			v.settingRow(c, "节点缓存", v.nodeCacheSummary())
			v.settingRow(c, "外观", themeName())
		})
}

// autoStartSettingRow edits whether the app starts with the system: a
// switch that adds or removes the current executable from the user's
// startup entries.
func (v *View) autoStartSettingRow(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().
		Padding(12, 14).
		Radius(8).
		Background(t.Surface).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, "开机启动").FontSize(13).
						FontWeight(600).TextColor(t.Text)
					ui.Text(c, "登录系统后自动启动 V2EX，随时可在此关闭").
						FontSize(11).TextColor(t.TextMuted)
				})

				toggle := ui.Switch(c, &v.AutoStart).
					Label("开机启动")
				if toggle.Changed() {
					v.applyAutoStart()
				}
			})
		})
}

// applyAutoStart adds or removes the system startup entry. The switch is
// put back when the system rejects the change, so it never claims a state
// that is not set.
func (v *View) applyAutoStart() {
	if err := autostart.Set(v.AutoStart); err != nil {
		v.AutoStart = !v.AutoStart
		v.ShowToast("设置开机启动失败：" + err.Error())
		v.invalidate()
		return
	}
	if v.AutoStart {
		v.ShowToast("已开启开机启动")
	} else {
		v.ShowToast("已关闭开机启动")
	}
	v.invalidate()
}

// tokenSettingRow edits the Personal Access Token in place: Enter or 应用
// stores it and points the API client at it, so the next fetch uses the new
// account.
func (v *View) tokenSettingRow(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().
		Padding(10, 12).
		Radius(8).
		Background(t.Surface).
		Gap(6).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Personal Access Token").FontSize(12).
					TextColor(t.TextMuted).Grow(1)
				ui.Text(c, tokenStatus(v._client.Key)).FontSize(11).
					TextColor(t.TextMuted)
			})

			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				field := ui.TextInput(c, &v.TokenInput).
					FontSize(12).
					Height(32).
					Padding(4, 8).
					Placeholder("粘贴 V2EX 的个人访问令牌").
					Label("Token").
					Grow(1)
				if !v.TokenVisible {
					field = field.Password()
				}
				apply := field.Submitted()

				icon := icons.Eye
				label := "显示 Token"
				if v.TokenVisible {
					icon = icons.EyeOff
					label = "隐藏 Token"
				}
				ui.ButtonBase(c).Label(label).
					Size(32, 32).
					Radius(6).
					Center().
					Cursor(ui.CursorPointer).
					Background(t.Background).
					Border(1, t.Border.Alpha(0.4)).
					Children(func() {
						ui.Icon(c, icon).FontSize(15).TextColor(t.TextMuted)
					}).
					OnClick(func() {
						v.TokenVisible = !v.TokenVisible
						v.invalidate()
					})

				ui.ButtonBase(c).Label("应用 Token").
					Padding(4, 10).
					Radius(6).
					Background(t.Background).
					Border(1, t.Border.Alpha(0.4)).
					Children(func() {
						ui.Text(c, "应用").FontSize(11).TextColor(t.Text)
					}).
					OnClick(func() {
						v.applyToken()
					})

				if apply {
					v.applyToken()
				}
			})
		})
}

// applyToken stores the drafted token and points the API client at it. The
// cached profile is dropped so the header fetches the new account's details.
func (v *View) applyToken() {
	token := strings.TrimSpace(v.TokenInput)
	if token == "" {
		v.ShowToast("Token 不能为空")
		return
	}

	if err := v.SettingsRepo.Set(repo.TokenKey, token); err != nil {
		v.ShowToast("保存 Token 失败")
		return
	}

	v.TokenInput = token
	v._client.SetToken(token)
	v.resetUser()
	// Another account's reminders are not the previous ones: drop the list,
	// start unread from scratch and fetch the new account's reminders now.
	v.notifMu.Lock()
	v.notifications = nil
	v.notifLoaded = false
	v.notifErr = ""
	v.notifSeenID = 0
	v.notifSeenSet = false
	v.notifMu.Unlock()
	_ = v.SettingsRepo.Set(repo.NotificationsSeenKey, "0")
	go v.fetchNotifications()
	v.ShowToast("Token 已更新")
	v.invalidate()
}

// proxySettingRow edits the proxy URL in place: Enter or 应用 validates it,
// switches the API client and avatar loader to it, and stores it for the
// next start.
func (v *View) proxySettingRow(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().
		Padding(10, 12).
		Radius(8).
		Background(t.Surface).
		Gap(6).
		Children(func() {
			ui.Text(c, "代理地址").FontSize(12).TextColor(t.TextMuted)

			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				field := ui.TextInput(c, &v.ProxyInput).
					FontSize(12).
					Height(32).
					Padding(4, 8).
					Placeholder("留空表示直连，例如 http://127.0.0.1:7890").
					Label("代理地址").
					Grow(1)
				apply := field.Submitted()

				ui.ButtonBase(c).Label("应用代理").
					Padding(4, 10).
					Radius(6).
					Background(t.Background).
					Border(1, t.Border.Alpha(0.4)).
					Children(func() {
						ui.Text(c, "应用").FontSize(11).TextColor(t.Text)
					}).
					OnClick(func() {
						v.applyProxy()
					})

				if apply {
					v.applyProxy()
				}
			})
		})
}

// applyProxy validates the draft, points the API client and avatar loader
// at it, and saves it. An empty value means a direct connection.
func (v *View) applyProxy() {
	proxy := strings.TrimSpace(v.ProxyInput)
	if proxy != "" && !strings.Contains(proxy, "://") {
		// Accept a bare host and port, as people write them, and show the
		// full URL once it is applied.
		proxy = "http://" + proxy
		v.ProxyInput = proxy
	}
	if proxy != "" {
		parsed, err := url.Parse(proxy)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			v.ShowToast("代理地址格式不正确，例如 http://127.0.0.1:7890")
			return
		}
	}

	if err := v.SettingsRepo.Set(repo.ProxyKey, proxy); err != nil {
		v.ShowToast("保存代理设置失败")
		return
	}

	v.ProxyURL = proxy
	v.webMu.Lock()
	v.webProxy = proxy
	v.webMu.Unlock()
	ConfigureWebViewProxy(proxy)
	if proxy == "" {
		v._client.RemoveProxy()
	} else {
		v._client.SetProxy(proxy)
	}
	if webLoginStarted {
		// The WebView2 browser read the proxy when its environment started.
		v.ShowToast("代理已更新（网页登录需重启应用后生效）")
	} else {
		v.ShowToast("代理已更新")
	}
	v.invalidate()
}

// tokenStatus names the token without printing it.
func tokenStatus(key string) string {
	if key == "" {
		return "未配置"
	}
	if len(key) < 12 {
		return "已配置"
	}
	return "已配置 · " + key[:4] + "…" + key[len(key)-4:]
}

// nodeCacheSummary says how many nodes the listing holds and how long the
// cache keeps it.
func (v *View) nodeCacheSummary() string {
	if n := v.nodeTotal(); n > 0 {
		return formatNumber(n) + " 个节点 · 缓存 " +
			strconv.Itoa(int(api.CacheTTL.Hours())) + " 小时"
	}
	return "尚未加载"
}

// themeName is the appearance the window shows now.
func themeName() string {
	if mygo.Theme.IsDark() {
		return "深色"
	}
	return "浅色"
}

func (v *View) settingRow(c *ui.Context, label, value string) {
	t := c.Theme()
	ui.Row(c).FillWidth().Padding(10, 12).Radius(8).Background(t.Surface).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(t.TextMuted).Grow(1)
		ui.Text(c, value).FontSize(12).TextColor(t.Text)
	})
}
