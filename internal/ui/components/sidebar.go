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
	if n, err := v.HistoryRepo.Count(); err == nil && n > 0 {
		historyCount = formatNumber(n)
	}
	unread := unreadNotificationLabel(v.unreadNotifications())
	subscriptionCount := ""
	if n, err := v.SubscriptionsRepo.Count(); err == nil && n > 0 {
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
		sidebar.Padding(10, 8)
	}

	sidebar.Children(func() {
		if compact {
			if v.SidebarCollapsed {
				// The rail is only compact because the member collapsed it, so it
				// carries the button that brings the labels back.
				ui.Row(c).FillWidth().Center().Children(func() {
					v.sidebarToggleButton(c)
				})
			}
			v.navItem(c, "nodes", "节点列表", icons.Nodes, nodeCount, false, true)
			v.navItem(c, "hot", "热议主题", icons.TrendUp, "", false, true)
			v.navItem(c, "history", "浏览记录", icons.History, historyCount, false, true)
			v.navItem(c, "favorites", "收藏节点", icons.Star, favoriteCount, false, true)
			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25)).MarginY(6)
			v.navItem(c, "messages", "消息通知", icons.Bell, unread, unread != "", true)
			v.navItem(c, "subscriptions", "订阅主题", icons.Bookmark, subscriptionCount, false, true)
			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25)).MarginY(6)
			v.navItem(c, "profile", "我的资料", icons.User, "", false, true)
			v.navItem(c, "my-topics", "我的主题", icons.Topics, "", false, true)
			v.navItem(c, "settings", "系统设置", icons.Gear, updateMark, updateMark != "", true)

			ui.Box(c).Grow(1)
			v.compactDailyButton(c)
			return
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).
			Padding(4, 6, 0, 2).Children(func() {
			ui.Text(c, "浏览").FontSize(11).FontWeight(600).TextColor(t.TextMuted)
			ui.Spacer(c)
			v.sidebarToggleButton(c)
		})

		v.navItem(c, "nodes", "节点列表", icons.Nodes, nodeCount, false, false)
		v.navItem(c, "hot", "热议主题", icons.TrendUp, "", false, false)
		v.navItem(c, "history", "浏览记录", icons.History, historyCount, false, false)
		v.navItem(c, "favorites", "收藏节点", icons.Star, favoriteCount, false, false)

		ui.Box(c).Height(14)

		ui.Text(c, "消息").FontSize(11).FontWeight(600).
			TextColor(t.TextMuted).
			Margin(6, 6, 4, 4)

		v.navItem(c, "messages", "消息通知", icons.Bell, unread, unread != "", false)
		v.navItem(c, "subscriptions", "订阅主题", icons.Bookmark, subscriptionCount, false, false)

		ui.Box(c).Height(14)

		ui.Text(c, "账号").FontSize(11).FontWeight(600).
			TextColor(t.TextMuted).
			Margin(6, 6, 4, 4)

		v.navItem(c, "profile", "我的资料", icons.User, "", false, false)
		v.navItem(c, "my-topics", "我的主题", icons.Topics, "", false, false)
		v.navItem(c, "settings", "系统设置", icons.Gear, updateMark, updateMark != "", false)

		ui.Box(c).Grow(1)
		v.sidebarDailyCard(c)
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

	btn := ui.ButtonBase(c).Label(tip).Size(28, 28).Radius(6).
		Center().Cursor(ui.CursorPointer).Tooltip(tip)
	if btn.Hovered() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		ui.Icon(c, icon).FontSize(16).TextColor(t.TextMuted)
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
	background := ui.Transparent
	foreground := t.Text
	iconColor := t.TextMuted
	if selected {
		background = t.Accent.Alpha(0.10)
		iconColor = t.Accent
	}

	item := ui.ButtonBase(c).
		Cursor(ui.CursorPointer).
		Label(label).FillWidth().Radius(6).
		AlignItems(ui.Center).
		Background(background)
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
		item.Height(34).Padding(0, 8).Gap(8).Children(func() {
			ui.Icon(c, icon).FontSize(16).TextColor(iconColor)
			ui.Text(c, label).FontSize(13).TextColor(foreground).Grow(1).SingleLine()
			if count != "" {
				if badge {
					ui.Box(c).Padding(1, 7).Radius(999).Background(t.Accent).
						Center().Children(func() {
						ui.Text(c, count).FontSize(10).FontWeight(600).
							TextColor(ui.Hex("#FFFFFF"))
					})
				} else {
					ui.Text(c, count).FontSize(11).TextColor(t.TextMuted)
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
