package components

import (
	"strings"

	"mygo_demo/assets/img"
	"mygo_demo/internal/api"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// NavComments draws the window's header: the custom window controls, the
// logo, the breadcrumb, the search field and the tools, left to right.
func (v *View) NavComments(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(52).Padding(0, 16).Gap(10).
		AlignItems(ui.Center).
		Background(t.Surface).
		DragWindow().
		Children(func() {

			ui.Image(c, img.Logo).Size(24, 24).Fit(ui.Contain)
			ui.Text(c, "V2EX").FontSize(14).FontWeight(700).TextColor(t.Text)

			ui.Row(c).Gap(6).AlignItems(ui.Center).MarginStart(12).
				Children(func() {
					ui.Text(c, "全部节点").FontSize(12).TextColor(t.TextMuted)
					ui.Text(c, "›").FontSize(12).TextColor(t.TextMuted)
					ui.Text(c, v.navTitle()).FontSize(12).FontWeight(600).
						TextColor(t.Text)
				})

			ui.Spacer(c)

			headerButton(c, v.CurrentTheme(), "切换外观", func() {
				if mygo.Theme.IsDark() {
					mygo.Theme.SetSource(mygo.ThemeLight)
				} else {
					mygo.Theme.SetSource(mygo.ThemeDark)
				}
			})

			// v.headerButton(c, icons.Gear, "设置", func() {
			// 	v.Nav = "settings"
			// 	v.invalidate()
			// })

			var account ui.Element
			account = ui.ButtonBase(c).Label("账户资料").Size(38, 38).Radius(999).
				Cursor(ui.CursorPointer).
				Tooltip("账户资料").
				Draw(func(p *ui.Painter, r ui.Rect) {
					if account.Hovered() {
						p.Fill(r, t.SurfaceHover, 999)
					}
				})
			account.Children(func() {
				v.userAvatar(c, 30)
			})
			account.OnClick(func() {
				v.setNav("profile")
				v.invalidate()
			})

			windowControls(c, v.Win)
		})
}

// userAvatar shows the account's picture at size DIPs across, as a rounded
// square like every other avatar in the app: the header draws it small, the
// profile large enough to be looked at.
func (v *View) userAvatar(c *ui.Context, size float32) {
	user := v.loadUser()
	if user == nil {
		avatarSquare(c, "V2EX", nil, size)
		return
	}
	avatarSquare(c, user.Username, v.nodeAvatarBitmap(v.ProxyURL, profileAvatarURL(user, size)), size)
}

// profileAvatarURL picks the size of the account's picture that covers a
// disc size DIPs wide, so a large one is not a small picture blown up.
func profileAvatarURL(user *api.ProfileResult, size float32) string {
	switch {
	case size >= 96 && user.AvatarXXLarge != "":
		return user.AvatarXXLarge
	case size >= 64 && user.AvatarXLarge != "":
		return user.AvatarXLarge
	case size >= 44 && user.AvatarLarge != "":
		return user.AvatarLarge
	case user.AvatarNormal != "":
		return user.AvatarNormal
	}
	return user.AvatarMini
}

// avatarSquareRadius is the corner radius of every avatar tile: a squircle
// corner that reads as a rounded square at small sizes and a soft square
// on large profile pictures, matching the reply rows.
func avatarSquareRadius(size float32) float32 {
	return size * 0.28
}

// avatarSquare draws the one avatar look the whole app shares: a rounded
// square tile clipped to its corners, filled by the picture when loaded and
// by the name's initials on a duotone gradient until then. Callers that
// want a click action put it inside their own button of the same radius.
func avatarSquare(c *ui.Context, name string, img *ui.Bitmap, size float32) ui.Element {
	radius := avatarSquareRadius(size)
	frame := ui.Box(c).Size(size, size).Radius(radius).Shrink(0)
	if size >= 56 {
		// A picture the page leads with may lift off the page a little; a
		// small one in a row would only look smudged.
		frame = frame.Shadow(0, 5, 16, 0, ui.RGBA(0, 0, 0, 0.18))
	}
	frame.Children(func() {
		tile := ui.Box(c).Size(size, size).Radius(radius).Clip()
		tile.Children(func() {
			if img != nil {
				ui.Image(c, img).Fit(ui.Cover).Size(size, size)
				return
			}
			from, to := avatarTint(name)
			ui.Box(c).Size(size, size).Radius(radius).Center().
				LinearGradient(ui.LinearGradient{From: from, To: to, Angle: 135}).
				Children(func() {
					ui.Text(c, avatarInitials(name)).
						FontSize(size * 0.36).
						FontWeight(600).
						TextColor(ui.RGBA(255, 255, 255, 0.94))
				})
		})
	})
	return frame
}

// avatarInitials is what a tile without a picture shows: the first letter
// of the name, or of its first and last words.
func avatarInitials(name string) string {
	fields := strings.Fields(name)
	switch len(fields) {
	case 0:
		return "?"
	case 1:
		first := []rune(fields[0])
		return strings.ToUpper(string(first[0]))
	}
	first := []rune(fields[0])
	last := []rune(fields[len(fields)-1])
	return strings.ToUpper(string(first[0]) + string(last[0]))
}

// avatarTints are the duotones a disc without a picture wears, chosen by
// the name so that it keeps the same one between runs.
var avatarTints = [][2]ui.Color{
	{ui.Hex("#4C6EF5"), ui.Hex("#9F6BEA")},
	{ui.Hex("#2FA37F"), ui.Hex("#57C4A0")},
	{ui.Hex("#D9646E"), ui.Hex("#E89A5C")},
	{ui.Hex("#6E63DB"), ui.Hex("#B36BD5")},
	{ui.Hex("#3E8BC4"), ui.Hex("#55C0B8")},
	{ui.Hex("#C97A4B"), ui.Hex("#DFB05A")},
}

// avatarTint returns the duotone of name, hashing it the way the initials
// do not have to.
func avatarTint(name string) (ui.Color, ui.Color) {
	h := uint32(2166136261)
	for i := 0; i < len(name); i++ {
		h = (h ^ uint32(name[i])) * 16777619
	}
	tint := avatarTints[h%uint32(len(avatarTints))]
	return tint[0], tint[1]
}

// windowControls draws the minimize, maximize and close buttons a window
// owns, since the system's are hidden.
func windowControls(c *ui.Context, win *mygo.Window) {
	ui.Row(c).Gap(4).AlignItems(ui.Center).
		Children(func() {
			windowButton(c, icons.Minimize, "最小化", func() {
				if win != nil {
					win.Minimize()
				}
			})
			windowButton(c, icons.Maximize, "最大化", func() {
				if win != nil {
					win.ToggleMaximize()
				}
			})
			windowButton(c, icons.Close, "关闭", func() {
				if win != nil {
					win.Close()
				}
			})
		})
}

func windowButton(c *ui.Context, icon *ui.SVG, label string, action func()) {
	t := c.Theme()
	var button ui.Element
	button = ui.ButtonBase(c).Label(label).Size(38, 32).Radius(6).
		Cursor(ui.CursorPointer).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if button.Hovered() {
				p.Fill(r, t.SurfaceHover, 6)
			}
		}).
		Children(func() {
			ui.Icon(c, icon).FontSize(16).TextColor(t.TextMuted)
		})
	button.OnClick(action)
}

func headerButton(c *ui.Context, icon *ui.SVG, label string, action func()) {
	headerButtonIcon(c, label, action, func() ui.Element {
		return ui.Icon(c, icon).FontSize(17).TextColor(c.Theme().TextMuted)
	})
}

func headerButtonIcon(c *ui.Context, label string, action func(), icon func() ui.Element) {
	t := c.Theme()
	var button ui.Element
	button = ui.ButtonBase(c).Label(label).Size(32, 32).Radius(6).
		Cursor(ui.CursorPointer).
		Tooltip(label).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if button.Hovered() {
				p.Fill(r, t.SurfaceHover, 6)
			}
		}).
		Children(func() {
			icon()
		})
	button.OnClick(action)
}
