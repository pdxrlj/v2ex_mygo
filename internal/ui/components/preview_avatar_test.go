package components

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestRenderAvatarPreview draws the redesigned avatar at the two sizes the
// app shows it, with and without a picture, so the edge, the shadow and the
// initials can be looked at without starting the window.
func TestRenderAvatarPreview(t *testing.T) {
	// A stand-in picture: a smooth duotone, which shows the crop as well as
	// a photograph would.
	picture := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			picture.Set(x, y, color.RGBA{
				R: uint8(70 + x/2),
				G: uint8(110 + y/3),
				B: uint8(200 - x/3),
				A: 255,
			})
		}
	}
	img := ui.NewBitmap(picture)

	out := ui.Render(func(c *ui.Context) {
		c.SetTheme(ui.DarkTheme())
		t := c.Theme()

		ui.Column(c).Fill().Background(t.Background).Padding(22).Gap(20).Children(func() {
			ui.Text(c, "顶部按钮 · 30px").FontSize(11).TextColor(t.TextMuted)
			ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
				avatarSquare(c, "vsitebon", img, 30)
				avatarSquare(c, "vsitebon", nil, 30)
				avatarSquare(c, "绝对派", nil, 30)
			})

			ui.Text(c, "资料页 · 72px（有头像 / 占位）").FontSize(11).TextColor(t.TextMuted)
			ui.Row(c).Gap(24).AlignItems(ui.Center).Children(func() {
				avatarSquare(c, "vsitebon", img, 72)
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, "vsitebon").FontSize(22).FontWeight(700).TextColor(t.Text)
					ui.Text(c, "加入于 2019-04-24").FontSize(12).TextColor(t.TextMuted)
					ui.Text(c, "在 V2EX 打开主页 →").FontSize(12).TextColor(t.Accent)
				})
				avatarSquare(c, "vsitebon", nil, 72)
				avatarSquare(c, "绝对派", nil, 72)
			})
		})
	}, 560, 260, 2)

	path := filepath.Join("..", "..", "..", ".screenshots", "avatar-preview.png")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer file.Close()
	if err := png.Encode(file, out); err != nil {
		t.Fatalf("encode: %v", err)
	}
	t.Logf("wrote %s", path)
}
