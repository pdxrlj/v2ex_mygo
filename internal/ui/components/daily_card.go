package components

import (
	"fmt"

	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// sidebarDailyCard fills the bottom of the full navigation rail with the
// member's coin balance and today's check-in state, read from the same web
// session the settings card uses. It fetches the state once when the rail is
// first drawn, so a signed-in member sees current figures without visiting
// the settings page.
func (v *View) sidebarDailyCard(c *ui.Context) {
	t := c.Theme()
	v.maybeRefreshWebStatus()
	cookie, balance, busy, _, _ := v.webSnapshot()
	claimed, days, known := v.webDailySnapshot()

	ui.Column(c).FillWidth().
		Padding(12).
		Radius(10).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Gap(10).
		Children(func() {
			// Balance gets its own block: the label on one line and the full
			// amount on the next, so a long "铜币 · 银币 · 金币" string never
			// squeezes the label into an ellipsis on a narrow rail.
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, icons.Coin).FontSize(13).TextColor(t.Warning)
					ui.Text(c, "金币余额").FontSize(11).TextColor(t.TextMuted)
				})
				value := balance
				if value == "" {
					value = "—"
				}
				ui.Text(c, value).FontSize(11).FontWeight(600).
					TextColor(t.Text).FillWidth().Wrap()
			})

			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.2))

			status, color, note := dailyStatusInfo(t, cookie, busy, known, claimed, days)
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, "今日签到").FontSize(11).TextColor(t.TextMuted)
					ui.Spacer(c)
					ui.Box(c).Padding(1, 7).Radius(999).
						Background(color.Alpha(0.12)).
						Children(func() {
							ui.Text(c, status).FontSize(10).FontWeight(600).
								TextColor(color).SingleLine()
						})
				})
				if note != "" {
					ui.Text(c, note).FontSize(10).TextColor(t.TextMuted).
						FillWidth().SingleLine()
				}
			})

			ui.Row(c).FillWidth().Gap(6).Children(func() {
				if cookie == "" {
					v.webActionButton(c, "网页登录", func() {
						proxy := v.ProxyURL
						OpenWebLoginWindow(func(cookie string) {
							v.onWebLogin(cookie, proxy)
						})
					})
					return
				}
				signLabel := "签到"
				if busy {
					signLabel = "签到中…"
				}
				v.webActionButton(c, signLabel, func() {
					go v.signInNow(v.ProxyURL)
				})
				v.webActionButton(c, "刷新", func() {
					go v.refreshWebStatus(v.ProxyURL)
				})
			})
		})
}

// compactDailyButton is the check-in entry on the narrow icon rail: a coin
// button with a mark while today's bonus is still unclaimed. Tapping it signs
// in when the session is live, otherwise it opens the login window.
func (v *View) compactDailyButton(c *ui.Context) {
	t := c.Theme()
	v.maybeRefreshWebStatus()
	cookie, _, busy, _, _ := v.webSnapshot()
	claimed, _, known := v.webDailySnapshot()

	needsSign := known && !claimed
	color := t.TextMuted
	if needsSign {
		color = t.Warning
	}

	btn := ui.ButtonBase(c).Label("每日签到").
		FillWidth().Height(38).Radius(8).Center().Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(t.Surface)
	}
	btn.Children(func() {
		if needsSign {
			ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.Coin).FontSize(18).TextColor(color)
				ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent)
			})
			return
		}
		ui.Icon(c, icons.Coin).FontSize(18).TextColor(color)
	}).
		OnClick(func() {
			if cookie == "" {
				proxy := v.ProxyURL
				OpenWebLoginWindow(func(cookie string) {
					v.onWebLogin(cookie, proxy)
				})
				return
			}
			if busy {
				return
			}
			go v.signInNow(v.ProxyURL)
		})
}

// dailyStatusInfo splits today's check-in into a short badge label, its
// colour, and a muted streak line, so the sidebar draws a compact pill
// instead of one long bold string crowding the row.
func dailyStatusInfo(t *ui.Theme, cookie string, busy, known, claimed bool, days int) (string, ui.Color, string) {
	switch {
	case cookie == "":
		return "未登录", t.TextMuted, ""
	case !known:
		if busy {
			return "检查中…", t.TextMuted, ""
		}
		return "状态未知", t.TextMuted, ""
	case claimed:
		note := ""
		if days > 0 {
			note = fmt.Sprintf("已连续签到 %d 天", days)
		}
		return "已签到", t.Success, note
	default:
		return "未签到", t.Warning, ""
	}
}
