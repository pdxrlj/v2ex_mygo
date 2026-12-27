package components

import (
	"net/url"
	"strings"

	"mygo_demo/internal/api"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// profileAvatarButton draws a member's avatar; clicking it opens the member's
// profile card over the topic window. An avatar without a member behind it
// stays a plain picture.
func (t *TopicWindow) profileAvatarButton(c *ui.Context, name, avatarURL string, size float32, member *api.MemberInfo) ui.Element {
	if member == nil || member.Username == "" {
		return avatarSquare(c, name, avatarBitmap(t.proxy, avatarURL, t.invalidateSoon), size)
	}

	btn := ui.ButtonBase(c).Label("查看 "+member.Username+" 的资料").
		Size(size, size).Radius(avatarSquareRadius(size)).Clip().Shrink(0).Center().
		Cursor(ui.CursorPointer)
	// Hide the tip while another overlay is open, so it cannot linger over
	// the dialog or the picture preview.
	if !t.profileOpen && t.lightbox == nil {
		btn = btn.Tooltip("查看 " + member.Username + " 的资料")
	}
	btn.Children(func() {
		avatarSquare(c, name, avatarBitmap(t.proxy, avatarURL, t.invalidateSoon), size)
	})
	btn.OnClick(func() {
		t.profileMember = member
		t.profileOpen = true
		t.invalidate()
	})
	return btn
}

// profileCardModal shows the profile card of the member whose avatar was
// clicked: avatar, name, join date, bio and the links their profile lists.
func (t *TopicWindow) profileCardModal(c *ui.Context) {
	m := t.profileMember
	if !t.profileOpen || m == nil {
		return
	}
	th := c.Theme()

	winW, _ := c.Size()
	panelW := float32(400)
	if maxW := float32(winW) - 80; maxW > 280 && maxW < panelW {
		panelW = maxW
	}

	avatarURL := m.AvatarLarge
	if avatarURL == "" {
		avatarURL = m.AvatarURL()
	}
	home := strings.TrimSpace(m.URL)
	if home == "" {
		home = memberURL + url.PathEscape(m.Username)
	}

	ui.Modal(c, &t.profileOpen, func() {
		ui.Column(c).Width(panelW).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(12).Children(func() {
				t.profileCardAvatar(c, m, avatarURL, 56)
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, m.Username).FontSize(17).FontWeight(700).
							TextColor(th.Text).SingleLine()
						if m.Pro > 0 {
							ui.Badge(c, "PRO")
						}
					})
					if m.Created > 0 {
						ui.Text(c, "加入于 "+formatDate(m.Created)).
							FontSize(11).TextColor(th.TextMuted)
					}
				})
				headerButton(c, icons.Close, "关闭用户资料", func() {
					t.profileOpen = false
				})
			})

			bio := strings.TrimSpace(m.Bio)
			if bio == "" {
				bio = "这个账号还没有填写简介。"
				ui.Text(c, bio).FontSize(12).TextColor(th.TextMuted).
					LineHeight(1.6).Wrap().FillWidth()
			} else {
				ui.Text(c, bio).FontSize(12).TextColor(th.Text).
					LineHeight(1.6).Wrap().FillWidth()
			}

			ui.Column(c).FillWidth().Gap(6).Children(func() {
				t.profileLinkRow(c, th, "主页", home)
				if site := profileLinkHref(m.Website); site != "" {
					t.profileLinkRow(c, th, "网站", site)
				}
				if github := profileLinkHref(m.GitHub); github != "" {
					t.profileLinkRow(c, th, "GitHub", github)
				}
			})

			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Spacer(c)
				profileCardButton(c, "关闭", func() {
					t.profileOpen = false
				})
			})
		})
	})
}

// profileCardAvatar draws the member's picture in the profile card. Once the
// picture has loaded, clicking it opens the lightbox so the avatar can be
// viewed enlarged; without a picture the initial tile stays plain.
func (t *TopicWindow) profileCardAvatar(c *ui.Context, m *api.MemberInfo, avatarURL string, size float32) {
	src := avatarImage(t.proxy, avatarURL, t.invalidateSoon)
	bmp, _ := src.(*ui.Bitmap)
	if src == nil {
		avatarSquare(c, m.Username, bmp, size)
		return
	}

	winW, winH := c.Size()
	btn := ui.ButtonBase(c).Label("放大查看 "+m.Username+" 的头像").
		Size(size, size).Radius(avatarSquareRadius(size)).Clip().Shrink(0).Center().
		Cursor(ui.CursorPointer)
	if t.lightbox == nil {
		btn = btn.Tooltip("点击放大查看头像")
	}
	btn.Children(func() {
		avatarSquare(c, m.Username, bmp, size)
	})
	btn.OnClick(func() {
		t.showPicture(src, avatarURL)
		if lb := t.lightbox; lb != nil && lb.width > 0 && lb.height > 0 {
			// Avatars are small files; open them large enough to inspect
			// instead of at their own pixel size.
			target := min(float32(360), min(float32(winW), float32(winH))*0.6)
			if target > 0 {
				lb.scale = min(max(target/max(lb.width, lb.height), minLightboxScale), maxLightboxScale)
			}
			t.invalidate()
		}
	})
}

// profileLinkRow is one clickable link of the profile card: where it goes,
// its address, and an arrow that says it opens in the browser.
func (t *TopicWindow) profileLinkRow(c *ui.Context, th *ui.Theme, label, href string) {
	row := ui.ButtonBase(c).Label(label+" "+profileLinkLabel(href)).
		FillWidth().Padding(6, 8).Radius(6).
		Background(th.Surface).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(th.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(th.TextMuted).SingleLine()
			ui.Text(c, profileLinkLabel(href)).FontSize(12).TextColor(th.Text).
				Grow(1).SingleLine()
			ui.Icon(c, icons.ArrowUpRight).FontSize(12).TextColor(th.TextMuted)
		})
	})
	row.OnClick(func() {
		go mygo.Shell.OpenExternal(href)
	})
}

// profileCardButton is the quiet close action at the bottom of the card.
func profileCardButton(c *ui.Context, label string, action func()) {
	th := c.Theme()
	btn := ui.ButtonBase(c).Label(label).
		Padding(5, 12).Radius(6).
		Background(th.Surface).Border(1, th.Border.Alpha(0.4)).
		Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(th.SurfaceHover)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(th.Text)
	})
	btn.OnClick(action)
}

// profileLinkHref adds the scheme a bare website or GitHub address lacks, so
// the browser can open it; an empty field stays empty.
func profileLinkHref(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return raw
	}
	return "https://" + raw
}

// profileLinkLabel shows a link without its scheme, trimmed to what fits.
func profileLinkLabel(href string) string {
	u, err := url.Parse(href)
	if err != nil || u.Host == "" {
		return strings.TrimPrefix(strings.TrimPrefix(href, "https://"), "http://")
	}
	label := u.Host + strings.TrimSuffix(u.Path, "/")
	if u.RawQuery != "" {
		label += "?" + u.RawQuery
	}
	return label
}
