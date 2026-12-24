package components

import (
	"strconv"
	"strings"

	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// sidebarDailyCard fills the bottom of the full navigation rail with today's
// check-in state, the current streak and the member's coin balance, read from
// the same web session the settings card uses. The streak is the headline,
// kept at a compact size so the card does not tower over the rail above it.
func (v *View) sidebarDailyCard(c *ui.Context) {
	t := c.Theme()
	v.maybeRefreshWebStatus()
	cookie, balance, busy, _, _ := v.webSnapshot()
	claimed, days, known := v.webDailySnapshot()
	pal := dailyCardColors(t)

	card := ui.Column(c).FillWidth().
		Padding(10, 12, 11, 12).
		Radius(13).
		LinearGradient(ui.LinearGradient{From: pal.cardTop, To: pal.cardBottom, Angle: 180}).
		Border(1, ui.Transparent).
		BorderLinearGradient(ui.LinearGradient{From: pal.borderTop, To: pal.borderBottom, Angle: 180})

	card.Children(func() {
		status := dailyCardStatusFor(pal, cookie, busy, known, claimed)

		ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "今日签到").FontSize(12).TextColor(pal.muted).SingleLine()
			ui.Box(c).Width(6)
			dailyStatusPill(c, status.label, status.color, status.icon, status.background)
			ui.Spacer(c)
			if cookie != "" {
				v.dailyRefreshButton(c, pal, busy)
			}
		})

		if cookie == "" {
			ui.Column(c).FillWidth().Margin(7, 0, 0, 0).Gap(1).Children(func() {
				ui.Text(c, "登录 V2EX 后查看金币余额，").
					FontSize(12).TextColor(pal.muted).SingleLine()
				ui.Text(c, "每天签到领取铜币。").
					FontSize(12).TextColor(pal.muted).SingleLine()
			})
			v.dailyPrimaryButton(c, "网页登录", true, func() {
				proxy := v.ProxyURL
				OpenWebLoginWindow(func(cookie string) {
					v.onWebLogin(cookie, proxy)
				})
			})
			return
		}

		if known && days > 0 {
			caption := "连续签到"
			if !claimed {
				caption = "已连续签到"
			}
			ui.Column(c).FillWidth().Margin(3, 0, 0, 0).Children(func() {
				ui.Text(c, caption).FontSize(11).TextColor(pal.muted).SingleLine()
				ui.Row(c).Margin(1, 0, 0, 0).AlignItems(ui.Baseline).Gap(4).Children(func() {
					ui.Text(c, strconv.Itoa(days)).FontSize(24).FontWeight(700).
						TextColor(pal.text).LetterSpacing(-0.3).SingleLine()
					ui.Text(c, "天").FontSize(12).TextColor(pal.muted).SingleLine()
				})
			})
		}

		gold, silver, copper := dailyBalanceParts(balance)
		compact := dailyStripCompact(gold, silver, copper)
		stripPad := float32(9)
		if compact {
			stripPad = 6
		}
		strip := ui.Row(c).FillWidth().Height(28).Padding(0, stripPad).Radius(9).
			Background(pal.stripBg).Border(1, pal.stripBorder).
			AlignItems(ui.Center).Justify(ui.SpaceBetween).
			Margin(7, 0, 0, 0)
		strip.Children(func() {
			dailyAssetItem(c, pal, pal.gold, "金币", gold, compact)
			dailyAssetItem(c, pal, pal.silver, "银币", silver, compact)
			dailyAssetItem(c, pal, pal.copper, "铜币", copper, compact)
		})

		if known && !claimed {
			label := "立即签到"
			if busy {
				label = "签到中…"
			}
			v.dailyPrimaryButton(c, label, !busy, func() {
				go v.signInNow(v.ProxyURL)
			})
		}
	})
}

// dailyCardPalette collects the card's colours for the current appearance.
// The card uses its own darker sheet in the dark theme, with a slightly
// raised face and currency dots, while light follows the app's plain surface.
type dailyCardPalette struct {
	text, muted, faint ui.Color

	green, amber            ui.Color
	gold, silver, copper    ui.Color
	ghost                   ui.Color
	cardTop, cardBottom     ui.Color
	borderTop, borderBottom ui.Color
	stripBg, stripBorder    ui.Color
	refreshHover            ui.Color
}

func dailyCardColors(t *ui.Theme) dailyCardPalette {
	if t.Dark {
		return dailyCardPalette{
			text: t.Text, muted: t.TextMuted, faint: ui.Hex("#85858f"),
			green: ui.Hex("#4ade80"), amber: ui.Hex("#fbbf24"),
			gold: ui.Hex("#f5b942"), silver: ui.Hex("#b8c2ce"), copper: ui.Hex("#dd8e62"),
			ghost:        ui.RGBA(255, 255, 255, 0.08),
			cardTop:      ui.Hex("#242327"),
			cardBottom:   ui.Hex("#1c1c20"),
			borderTop:    ui.RGBA(255, 255, 255, 0.11),
			borderBottom: ui.RGBA(255, 255, 255, 0.055),
			stripBg:      ui.RGBA(0, 0, 0, 0.22),
			stripBorder:  ui.RGBA(255, 255, 255, 0.07),
			refreshHover: ui.RGBA(255, 255, 255, 0.07),
		}
	}
	return dailyCardPalette{
		text: t.Text, muted: t.TextMuted, faint: ui.Hex("#8b8b95"),
		green: ui.Hex("#15803d"), amber: ui.Hex("#b45309"),
		gold: ui.Hex("#d97706"), silver: ui.Hex("#7c8a9c"), copper: ui.Hex("#b96a3e"),
		ghost:        ui.RGBA(24, 24, 27, 0.06),
		cardTop:      ui.Hex("#ffffff"),
		cardBottom:   ui.Hex("#ffffff"),
		borderTop:    ui.Hex("#e4e4e7"),
		borderBottom: ui.Hex("#ececef"),
		stripBg:      ui.Hex("#f4f4f5"),
		stripBorder:  ui.RGBA(24, 24, 27, 0.06),
		refreshHover: ui.RGBA(24, 24, 27, 0.06),
	}
}

// dailyCardStatus is what the header pill shows for today's check-in.
type dailyCardStatus struct {
	label      string
	color      ui.Color
	icon       *ui.SVG
	background ui.Color
}

// dailyCardStatusFor picks the pill label, colour and mark for the card. A
// signed-out member gets a neutral pill, an unanswered check a muted one, and
// a known day the matching success or warning colour.
func dailyCardStatusFor(pal dailyCardPalette, cookie string, busy, known, claimed bool) dailyCardStatus {
	switch {
	case cookie == "":
		return dailyCardStatus{label: "未登录", color: pal.muted, background: pal.ghost}
	case !known:
		label := "状态未知"
		if busy {
			label = "检查中…"
		}
		return dailyCardStatus{label: label, color: pal.muted, background: pal.ghost}
	case claimed:
		return dailyCardStatus{
			label: "已签到", color: pal.green, icon: icons.CheckCircle,
			background: pal.green.Alpha(0.15),
		}
	default:
		return dailyCardStatus{
			label: "未签到", color: pal.amber, icon: icons.AlertCircle,
			background: pal.amber.Alpha(0.15),
		}
	}
}

// dailyStatusPill draws the rounded status badge with an optional leading
// mark, as a small chip that sits beside the card title.
func dailyStatusPill(c *ui.Context, label string, color ui.Color, icon *ui.SVG, background ui.Color) {
	ui.Box(c).Padding(3, 8).Radius(999).Background(background).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).FontSize(11).TextColor(color)
			}
			ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(color).SingleLine()
		})
	})
}

// dailyRefreshButton is the quiet icon-only refresh action in the header. A
// request in flight turns the icon into a spinner so the click has a visible
// effect even when the figures come back unchanged.
func (v *View) dailyRefreshButton(c *ui.Context, pal dailyCardPalette, busy bool) {
	tip := "刷新余额与签到状态"
	if busy {
		tip = "正在刷新余额与签到状态…"
	}
	btn := ui.ButtonBase(c).Label("刷新").
		Size(24, 24).Radius(6).Center().Tooltip(tip)
	if !busy {
		btn.Cursor(ui.CursorPointer)
	}
	if btn.Hovered() {
		btn.Background(pal.refreshHover)
	}
	btn.Children(func() {
		if busy {
			ui.Spinner(c).FontSize(13).TextColor(pal.muted).
				Label("正在刷新余额与签到状态")
			return
		}
		ui.Icon(c, icons.Refresh).FontSize(14).TextColor(pal.faint)
	})
	if busy {
		return
	}
	btn.OnClick(func() {
		go v.refreshDailyStatus(v.ProxyURL)
	})
}

// refreshDailyStatus reloads the balance and today's check-in state for the
// rail card, then reports the outcome as a toast: the card has little room
// for a notice, and a refresh that finds the same figures would otherwise
// look like nothing happened.
func (v *View) refreshDailyStatus(proxy string) {
	v.refreshWebStatus(proxy)
	_, _, busy, notice, ok := v.webSnapshot()
	if busy {
		return
	}
	switch {
	case ok:
		v.ShowToast("余额与签到状态已刷新")
	case notice != "":
		v.ShowToast(notice)
	}
}

// dailyPrimaryButton is the single full-width action of the card: check in
// when today's bonus is still unclaimed, or log in when signed out.
func (v *View) dailyPrimaryButton(c *ui.Context, label string, enabled bool, action func()) {
	t := c.Theme()
	btn := ui.ButtonBase(c).Label(label).
		FillWidth().Height(29).Radius(8).Center().
		Background(t.Accent).Margin(7, 0, 0, 0)
	if enabled {
		if btn.Hovered() {
			btn.Background(t.AccentHover)
		}
		btn.Cursor(ui.CursorPointer).OnClick(action)
	} else {
		btn.Opacity(0.72)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(600).
			TextColor(t.AccentText).SingleLine()
	})
}

// dailyAssetItem is one currency of the bottom strip: a colour dot, the unit
// name and its amount, right where the site's balance string put them. A
// compact item steps the type down so large balances stay whole.
func dailyAssetItem(c *ui.Context, pal dailyCardPalette, dot ui.Color, label, value string, compact bool) {
	labelSize, valueSize, gap := float32(11), float32(12), float32(3)
	if compact {
		labelSize, valueSize, gap = 10, 11, 2
	}
	ui.Row(c).AlignItems(ui.Center).Gap(gap).Children(func() {
		ui.Box(c).Size(5, 5).Radius(2.5).Background(dot)
		ui.Text(c, label).FontSize(labelSize).TextColor(pal.muted).SingleLine()
		valueColor, weight := pal.text, 600
		if value == "—" {
			valueColor, weight = pal.faint, 500
		}
		ui.Text(c, value).FontSize(valueSize).FontWeight(weight).
			TextColor(valueColor).SingleLine()
	})
}

// dailyStripCompact reports whether the three amounts need tighter type to
// stay inside the strip. Regular type leaves room for about nine digits; a
// member with larger balances gets smaller labels and amounts instead of
// truncated figures.
func dailyStripCompact(gold, silver, copper string) bool {
	width := dailyAmountWidth(gold) + dailyAmountWidth(silver) + dailyAmountWidth(copper)
	// Each regular item spends 33 DIP on its dot, gaps and unit label, and
	// the strip has about 160 DIP of room inside a 204 DIP wide rail.
	return width+3*33 > 160
}

// dailyAmountWidth estimates how wide an amount renders in the strip's
// regular 12 DIP type, so a long balance can be spotted before layout.
func dailyAmountWidth(s string) float32 {
	var width float32
	for _, r := range s {
		switch {
		case r == '—':
			width += 11
		case r == '.' || r == ',':
			width += 3.5
		default:
			width += 6.8
		}
	}
	return width
}

// dailyBalanceParts splits the site's balance string, for example
// "1 金币 · 61 银币 · 41 铜币", into gold, silver and copper amounts. A unit
// the string leaves out reads "—", so the strip never invents a figure.
func dailyBalanceParts(balance string) (gold, silver, copper string) {
	amounts := map[string]string{}
	for _, part := range strings.Split(balance, "·") {
		fields := strings.Fields(part)
		if len(fields) < 2 {
			continue
		}
		unit := fields[len(fields)-1]
		value := strings.Join(fields[:len(fields)-1], " ")
		if _, seen := amounts[unit]; !seen && value != "" {
			amounts[unit] = value
		}
	}
	amount := func(unit string) string {
		if value, ok := amounts[unit]; ok {
			return value
		}
		return "—"
	}
	return amount("金币"), amount("银币"), amount("铜币")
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
