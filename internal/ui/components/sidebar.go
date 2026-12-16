package components

import (
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// NavSidebar draws the vertical navigation in three groups: browse, messages
// and account, separated by a gap, as the reference's icon rail does.
func (v *View) NavSidebar(c *ui.Context) {
	t := c.Theme()
	width, _ := c.Size()
	compact := width < navRailBreak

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
	sidebar.Width(navRailWidth(width))
	if compact {
		sidebar.Padding(6).Gap(4)
	} else {
		sidebar.Padding(10, 8)
	}

	sidebar.Children(func() {
		if compact {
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

		ui.Text(c, "浏览").FontSize(11).FontWeight(600).TextColor(t.TextMuted).Margin(6, 6, 4, 4)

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
	if compact {
		item.Height(38).Center().Children(func() {
			if badge {
				ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icon).FontSize(18).TextColor(iconColor)
					ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent)
				})
				return
			}
			ui.Icon(c, icon).FontSize(18).TextColor(iconColor)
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
