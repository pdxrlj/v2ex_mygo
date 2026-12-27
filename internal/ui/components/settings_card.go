package components

import (
	"net/url"
	"strconv"
	"strings"

	"mygo_demo/internal/api"
	"mygo_demo/internal/autostart"
	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// Shared settings-card kit: every card on the settings page uses the same
// rounded shell, icon tile, title/subtitle header and optional trailing
// slot (status pill, switch or buttons), then a hairline and its body. This
// keeps token, proxy, login, AI, notification and update cards visually
// consistent instead of stacking differently padded grey boxes.

// settingCardShell draws one settings card. When right is non-nil it is
// drawn at the trailing edge of the header; when body is non-nil a hairline
// divider separates the header from body. A compact switch-only card passes
// a switch as right and nil for body.
func settingCardShell(c *ui.Context, icon *ui.SVG, title, subtitle string, right func(), body func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().
		Padding(16, 18).
		Radius(12).
		Background(t.Surface).
		Border(1, t.Border.Alpha(0.32)).
		Gap(13).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Box(c).Size(36, 36).Shrink(0).Radius(10).
					Background(t.Accent.Alpha(0.12)).
					Border(1, t.Accent.Alpha(0.22)).
					Center().
					Children(func() {
						ui.Icon(c, icon).FontSize(18).TextColor(t.Accent)
					})

				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, title).FontSize(13.5).FontWeight(700).TextColor(t.Text)
					if subtitle != "" {
						ui.Text(c, subtitle).FontSize(11).TextColor(t.TextMuted).LineHeight(1.45)
					}
				})

				if right != nil {
					ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(right)
				}
			})

			if body != nil {
				ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.22))
				body()
			}
		})
}

// settingStatusPill draws a rounded status capsule with a leading dot.
func settingStatusPill(c *ui.Context, text string, color ui.Color) {
	ui.Row(c).Padding(4, 10).Radius(999).
		Background(color.Alpha(0.12)).
		AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(color)
		ui.Text(c, text).FontSize(10.5).FontWeight(600).TextColor(color)
	})
}

// styleSettingInput gives text inputs on settings pages a uniform rounded,
// inset look that matches the card surface and input height.
func styleSettingInput(c *ui.Context, field ui.Element) ui.Element {
	t := c.Theme()
	return field.FontSize(12).
		Height(36).
		Padding(4, 11).
		Radius(8).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.45))
}

// settingButton draws a settings action button with a 36px height matching
// styleSettingInput, so a button sitting next to an input lines up exactly.
// label is the accessibility/click label and text is what is shown.
func settingButton(c *ui.Context, label, text string, primary bool, action func()) {
	t := c.Theme()
	background, foreground := t.Background, t.Text
	border := t.Border.Alpha(0.45)
	if primary {
		background, foreground, border = t.Accent, t.AccentText, ui.Color{}
	}

	var button ui.Element
	button = ui.ButtonBase(c).Label(label).
		Height(36).Shrink(0).
		Padding(0, 15).
		Radius(8).
		Cursor(ui.CursorPointer).
		Background(background).
		Center()
	if border.A > 0 {
		button = button.Border(1, border)
	}
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		if !button.Hovered() {
			return
		}
		if primary {
			p.Fill(r, t.AccentHover, 8)
		} else {
			p.Fill(r, t.SurfaceHover, 8)
		}
	})
	button.Children(func() {
		ui.Text(c, text).FontSize(12).FontWeight(600).TextColor(foreground)
	}).OnClick(action)
}

// settingIconButton draws a square 36x36 secondary icon button beside a
// settings input (e.g. reveal/hide Token).
func settingIconButton(c *ui.Context, label string, icon *ui.SVG, action func()) {
	t := c.Theme()
	button := ui.ButtonBase(c).Label(label).
		Size(36, 36).Shrink(0).
		Radius(8).
		Cursor(ui.CursorPointer).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.45)).
		Center()
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		if button.Hovered() {
			p.Fill(r, t.SurfaceHover, 8)
		}
	})
	button.Children(func() {
		ui.Icon(c, icon).FontSize(15).TextColor(t.TextMuted)
	}).OnClick(action)
}

// settingGroup renders a small muted section caption above a stack of cards.
func settingGroup(c *ui.Context, title string, cards func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Text(c, title).FontSize(11.5).FontWeight(600).TextColor(t.TextMuted).Padding(0, 2)
		ui.Column(c).FillWidth().Gap(12).Children(cards)
	})
}

func (v *View) settingsPanel(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().
		Padding(24, 26).
		Radius(14).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Gap(18).
		Children(func() {
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Text(c, "系统设置").FontSize(21).FontWeight(700).TextColor(t.Text)
				ui.Text(c, "Token、网页登录、代理、AI 模型、通知、更新与本地数据设置。").
					FontSize(12).TextColor(t.TextMuted)
			})

			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.2))

			ui.Column(c).FillWidth().Gap(20).Children(func() {
				settingGroup(c, "账号与连接", func() {
					v.tokenSettingRow(c)
					v.webSessionCard(c)
				})
				settingGroup(c, "网络与 AI", func() {
					v.proxySettingRow(c)
					v.aiSettingCard(c)
				})
				settingGroup(c, "通知与订阅", func() {
					v.notificationPollSettingRow(c)
					v.subscriptionSettingRow(c)
				})
				settingGroup(c, "系统与本地", func() {
					v.autoStartSettingRow(c)
					v.updateSettingCard(c)
					v.localInfoSettingCard(c)
				})
			})
		})
}

// autoStartSettingRow edits whether the app starts with the system: a
// switch that adds or removes the current executable from the user's
// startup entries.
func (v *View) autoStartSettingRow(c *ui.Context) {
	settingCardShell(c, icons.Power, "开机启动", "登录系统后自动启动 V2EX，随时可在此关闭",
		func() {
			toggle := ui.Switch(c, &v.AutoStart).Label("开机启动")
			if toggle.Changed() {
				v.applyAutoStart()
			}
		}, nil)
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
	var key string
	if v._client != nil {
		key = v._client.Key
	}
	status, statusColor := tokenStatus(key), t.TextMuted
	if key != "" {
		statusColor = t.Success
	}

	settingCardShell(c, icons.KeyRound, "Personal Access Token",
		"用于读取账号信息与主题数据，保存在本机；回车或点击「应用」立即生效",
		func() { settingStatusPill(c, status, statusColor) },
		func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				field := styleSettingInput(c, ui.TextInput(c, &v.TokenInput).
					Placeholder("粘贴 V2EX 的个人访问令牌").
					Label("Token")).
					Grow(1)
				if !v.TokenVisible {
					field = field.Password()
				}
				apply := field.Submitted()

				icon, label := icons.Eye, "显示 Token"
				if v.TokenVisible {
					icon, label = icons.EyeOff, "隐藏 Token"
				}
				settingIconButton(c, label, icon, func() {
					v.TokenVisible = !v.TokenVisible
					v.invalidate()
				})

				settingButton(c, "应用 Token", "应用", true, v.applyToken)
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
	pillText, pillColor := "直连", t.TextMuted
	if strings.TrimSpace(v.ProxyURL) != "" {
		pillText, pillColor = "代理已启用", t.Accent
	}

	settingCardShell(c, icons.Globe, "代理地址",
		"作用于 API 请求与头像加载；留空表示直连，支持 http:// 与 socks5:// 地址",
		func() { settingStatusPill(c, pillText, pillColor) },
		func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					field := styleSettingInput(c, ui.TextInput(c, &v.ProxyInput).
						Placeholder("留空表示直连，例如 http://127.0.0.1:7890").
						Label("代理地址")).
						Grow(1)
					apply := field.Submitted()

					settingButton(c, "应用代理", "应用", true, v.applyProxy)
					if apply {
						v.applyProxy()
					}
				})

				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, icons.Info).FontSize(12).TextColor(t.TextMuted)
					ui.Text(c, "若网页登录窗口已打开，更新代理后需重启应用才会对网页登录生效。").
						FontSize(11).TextColor(t.TextMuted)
				})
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

// localInfoSettingCard groups the read-only appearance and node-cache facts
// into one tidy card instead of two loose grey strips at the page bottom.
func (v *View) localInfoSettingCard(c *ui.Context) {
	t := c.Theme()
	appearance := "浅色"
	if t.Dark {
		appearance = "深色"
	}
	rows := []struct{ label, value string }{
		{"外观", appearance},
		{"节点缓存", v.nodeCacheSummary()},
	}
	settingCardShell(c, icons.HardDrive, "外观与本地数据", "当前界面外观与本地节点缓存概况", nil,
		func() {
			ui.Column(c).FillWidth().Children(func() {
				for i, row := range rows {
					if i > 0 {
						ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.16))
					}
					ui.Row(c).FillWidth().Padding(9, 2).AlignItems(ui.Center).Children(func() {
						ui.Text(c, row.label).FontSize(12).TextColor(t.TextMuted).Grow(1)
						ui.Text(c, row.value).FontSize(12).FontWeight(600).TextColor(t.Text)
					})
				}
			})
		})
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
