package components

import (
	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// NavSidebar draws the vertical navigation in three groups: browse, messages
// and account, separated by a gap, as the reference's icon rail does.
func (v *View) NavSidebar(c *ui.Context) {
	t := c.Theme()
	width, _ := c.Size()
	compact := v.sidebarCollapsed(width)

	// The counts come from the same sources as the pages: the whole node
	// listing for "节点列表", the local favorites table for "收藏节点" and
	// the browsing history table for "浏览记录". A failed read leaves the
	// count blank rather than zero.
	nodeCount := ""
	if n := v.nodeTotal(); n > 0 {
		nodeCount = formatNumber(n)
	}
	favoriteCount := formatNumber(v.favoritesCount())
	historyCount := ""
	if n := v.historyCount(); n > 0 {
		historyCount = formatNumber(n)
	}
	unread := unreadNotificationLabel(v.unreadNotifications())
	subscriptionCount := ""
	if n := v.subscriptionCount(); n > 0 {
		subscriptionCount = formatNumber(n)
	}
	// A found update gets a mark on 系统设置, where the install button is,
	// so it is not only announced by a toast that can be missed.
	updateMark := ""
	if v.hasUpdate() {
		updateMark = "新"
	}

	sidebar := ui.Column(c).FillHeight().
		Background(t.Surface).
		BorderWidth(0, 1, 0, 0).
		BorderLinearGradient(fadeDivider(t))
	sidebar.Width(v.sidebarWidth(width))
	if compact {
		sidebar.Padding(6).Gap(4)
	} else {
		sidebar.Padding(10)
	}

	sidebar.Children(func() {
		if compact {
			if v.SidebarCollapsed {
				// The rail is only compact because the member collapsed it, so it
				// carries the button that brings the labels back.
				ui.Row(c).FillWidth().Padding(0, 0, 4, 0).Center().Children(func() {
					v.sidebarToggleButton(c)
				})
			}
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				v.navItem(c, "nodes", "节点列表", icons.Nodes, nodeCount, false, true)
				v.navItem(c, "hot", "热议主题", icons.TrendUp, "", false, true)
				v.navItem(c, "history", "浏览记录", icons.History, historyCount, false, true)
				v.navItem(c, "favorites", "收藏节点", icons.Star, favoriteCount, false, true)
			})
			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.22)).MarginY(8)
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				v.navItem(c, "messages", "消息通知", icons.Bell, unread, unread != "", true)
				v.navItem(c, "subscriptions", "订阅主题", icons.Bookmark, subscriptionCount, false, true)
			})
			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.22)).MarginY(8)
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				v.navItem(c, "profile", "我的资料", icons.User, "", false, true)
				v.navItem(c, "my-topics", "我的主题", icons.Topics, "", false, true)
				v.navItem(c, "settings", "系统设置", icons.Gear, updateMark, updateMark != "", true)
			})

			ui.Box(c).Grow(1)
			v.compactDailyButton(c)
			return
		}

		ui.Column(c).FillWidth().Gap(2).Children(func() {
			v.navGroupHeader(c, "浏览", true)
			v.navItem(c, "nodes", "节点列表", icons.Nodes, nodeCount, false, false)
			v.navItem(c, "hot", "热议主题", icons.TrendUp, "", false, false)
			v.navItem(c, "history", "浏览记录", icons.History, historyCount, false, false)
			v.navItem(c, "favorites", "收藏节点", icons.Star, favoriteCount, false, false)
		})

		ui.Box(c).Height(12)

		ui.Column(c).FillWidth().Gap(2).Children(func() {
			v.navGroupHeader(c, "消息", false)
			v.navItem(c, "messages", "消息通知", icons.Bell, unread, unread != "", false)
			v.navItem(c, "subscriptions", "订阅主题", icons.Bookmark, subscriptionCount, false, false)
		})

		ui.Box(c).Height(12)

		ui.Column(c).FillWidth().Gap(2).Children(func() {
			v.navGroupHeader(c, "账号", false)
			v.navItem(c, "profile", "我的资料", icons.User, "", false, false)
			v.navItem(c, "my-topics", "我的主题", icons.Topics, "", false, false)
			v.navItem(c, "settings", "系统设置", icons.Gear, updateMark, updateMark != "", false)
		})

		ui.Box(c).Grow(1)
		v.sidebarDailyCard(c)
	})
}

// navGroupHeader draws one aligned group caption; only the first group
// carries the collapse toggle so the label column lines up cleanly.
func (v *View) navGroupHeader(c *ui.Context, title string, withToggle bool) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(28).Padding(0, 8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(11).FontWeight(600).TextColor(t.TextMuted)
		ui.Spacer(c)
		if withToggle {
			v.sidebarToggleButton(c)
		}
	})
}

// sidebarCollapsed reports whether the rail is narrow: either the member
// collapsed it, or the window is too narrow for the full rail.
func (v *View) sidebarCollapsed(winW float32) bool {
	return v.SidebarCollapsed || winW < navRailBreak
}

// sidebarWidth is the rail's width for a window winW wide, honoring the
// member's collapsed choice.
func (v *View) sidebarWidth(winW float32) float32 {
	if v.sidebarCollapsed(winW) {
		return navRailCompact
	}
	return navRailFull
}

// sidebarToggleButton collapses or expands the rail, and remembers the
// choice so the next start opens the same way.
func (v *View) sidebarToggleButton(c *ui.Context) {
	t := c.Theme()
	icon := icons.PanelLeftClose
	tip := "收起侧边栏"
	if v.SidebarCollapsed {
		icon = icons.PanelLeftOpen
		tip = "展开侧边栏"
	}

	btn := ui.ButtonBase(c).Label(tip).Size(24, 24).Shrink(0).Radius(6).
		Center().Cursor(ui.CursorPointer).Tooltip(tip)
	iconColor := t.TextMuted
	if btn.Hovered() {
		btn.Background(t.SurfaceHover)
		iconColor = t.Text
	}
	btn.Children(func() {
		ui.Icon(c, icon).FontSize(14).TextColor(iconColor)
	})
	btn.OnClick(func() {
		v.SidebarCollapsed = !v.SidebarCollapsed
		if v.SettingsRepo != nil {
			value := "0"
			if v.SidebarCollapsed {
				value = "1"
			}
			_ = v.SettingsRepo.Set(repo.SidebarCollapsedKey, value)
		}
		v.invalidate()
	})
}

func (v *View) navItem(c *ui.Context, id, label string, icon *ui.SVG, count string, badge, compact bool) {
	t := c.Theme()
	selected := v.Nav == id

	item := ui.ButtonBase(c).
		Cursor(ui.CursorPointer).
		Label(label).FillWidth().Radius(8).
		AlignItems(ui.Center)

	background := ui.Transparent
	foreground := t.Text
	iconColor := t.TextMuted
	weight := 400
	if selected {
		background = t.Accent.Alpha(0.14)
		iconColor = t.Accent
		foreground = t.Accent
		weight = 600
	} else if item.Hovered() {
		background = t.SurfaceHover
		if !compact {
			iconColor = t.Text
		}
	}
	item = item.Background(background)

	// Compact rail: the icon keeps its center, and the unread or update mark
	// is a small dot pinned to the icon's top-right corner instead of sitting
	// beside it, so adding a badge cannot shift the icon off-center.
	if compact {
		item.Height(38).Center().Children(func() {
			ui.Box(c).Size(18, 18).Children(func() {
				ui.Icon(c, icon).FontSize(18).TextColor(iconColor)
				if badge {
					ui.Box(c).Absolute().Top(-2).Right(-2).
						Size(6, 6).Radius(3).
						Background(t.Accent).
						IgnoreInput(true)
				}
			})
		})
	} else {
		item.Height(36).Padding(0, 10).Gap(10).Children(func() {
			ui.Icon(c, icon).FontSize(16).TextColor(iconColor)
			ui.Text(c, label).FontSize(13).FontWeight(weight).TextColor(foreground).Grow(1).Shrink(1).SingleLine()
			if count != "" {
				if badge {
					ui.Box(c).Padding(2, 7).Radius(999).Shrink(0).Background(t.Accent).
						Center().Children(func() {
						ui.Text(c, count).FontSize(10).FontWeight(600).
							TextColor(t.AccentText)
					})
				} else {
					countBg := t.Text.Alpha(0.06)
					if selected {
						countBg = t.Accent.Alpha(0.14)
					}
					ui.Box(c).Padding(2, 7).Radius(999).Shrink(0).Background(countBg).
						Center().Children(func() {
						ui.Text(c, count).FontSize(10.5).FontWeight(500).
							TextColor(t.TextMuted)
					})
				}
			}
		})
	}

	item.OnClick(func() {
		v.setNav(id)
		switch id {
		case "favorites":
			v.Filter = 1
		case "nodes":
			v.Filter = 0
		}
		v.invalidate()
	})
}
