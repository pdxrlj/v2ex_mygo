package components

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

// TestAvatarSquareClipsCorners renders a picture-filled avatar tile and
// checks that its centre and edge middles show the picture while its corner
// stays transparent to the background — a rounded square, not a disc and
// not an unclipped square.
func TestAvatarSquareClipsCorners(t *testing.T) {
	pic := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			pic.SetRGBA(x, y, color.RGBA{R: 220, G: 80, B: 120, A: 255})
		}
	}
	img := ui.NewBitmap(pic)

	const size = 40
	const pad = 10
	out := ui.Render(func(c *ui.Context) {
		c.SetTheme(ui.DarkTheme())
		ui.Column(c).Fill().Background(ui.Hex("#101010")).Padding(pad).Children(func() {
			avatarSquare(c, "tester", img, size)
		})
	}, size+2*pad, size+2*pad, 1)

	bg := color.RGBA{R: 16, G: 16, B: 16, A: 255}
	// Corner pixel inside the element bounds but outside the corner arc.
	if got := out.RGBAAt(pad+1, pad+1); got != bg {
		t.Errorf("corner pixel = %v, want background %v (clipped rounded corner)", got, bg)
	}
	// Centre and midpoints of top/left edges are inside the rounded square.
	for _, pt := range [][2]int{{size / 2, size / 2}, {size / 2, 1}, {1, size / 2}} {
		got := out.RGBAAt(pad+pt[0], pad+pt[1])
		if got.A != 255 || got.R != 220 {
			t.Errorf("pixel %v = %v, want picture colour", pt, got)
		}
	}
}

// TestRenderAllAvatarsPreview renders every place avatars appear with real
// cached bitmaps, so the unified rounded-square shape can be checked at a
// glance.
func TestRenderAllAvatarsPreview(t *testing.T) {
	palettes := [][3]color.RGBA{
		{{R: 235, G: 120, B: 150, A: 255}, {R: 90, G: 40, B: 110, A: 255}, {R: 250, G: 210, B: 220, A: 255}},
		{{R: 40, G: 180, B: 170, A: 255}, {R: 20, G: 60, B: 110, A: 255}, {R: 180, G: 245, B: 220, A: 255}},
		{{R: 245, G: 190, B: 60, A: 255}, {R: 130, G: 70, B: 30, A: 255}, {R: 255, G: 240, B: 180, A: 255}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p [3]color.RGBA
		switch r.URL.Path {
		case "/a.png":
			p = palettes[0]
		case "/b.png":
			p = palettes[1]
		default:
			p = palettes[2]
		}
		img := image.NewRGBA(image.Rect(0, 0, 96, 96))
		for y := 0; y < 96; y++ {
			for x := 0; x < 96; x++ {
				switch {
				case y < 96/3:
					img.SetRGBA(x, y, p[0])
				case (x-48)*(x-48)+(y-48)*(y-48) < 24*24:
					img.SetRGBA(x, y, p[2])
				default:
					img.SetRGBA(x, y, p[1])
				}
			}
		}
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()

	for _, n := range []string{"a", "b", "c"} {
		if _, err := loadPicture("", fmt.Sprintf("%s/%s.png", srv.URL, n), true, nil); err != nil {
			t.Fatalf("preload %s: %v", n, err)
		}
	}

	member := func(name, av string) *api.MemberInfo {
		return &api.MemberInfo{Username: name, AvatarNormal: av}
	}
	v := &View{}
	tw := &TopicWindow{
		topic:     &api.TopicInfo{ID: 1, Title: "主题", Member: member("pine_lynx", srv.URL+"/a.png")},
		repliesMD: nil,
	}

	out := ui.Render(func(c *ui.Context) {
		c.SetTheme(ui.DarkTheme())
		th := c.Theme()
		ui.Column(c).Fill().Background(th.Background).Padding(20).Gap(14).Children(func() {
			ui.Text(c, "主题列表行（topicRow）").FontSize(11).TextColor(th.TextMuted)
			v.topicRow(c, api.TopicInfo{Title: "书房灯光改造记录", Created: 1700000000, Replies: 12, LastReplyBy: "maple_otter"},
				member("code_lamp", srv.URL+"/a.png"))
			v.topicRow(c, api.TopicInfo{Title: "四平米也能放下整面书墙", Created: 1700000000, Replies: 6, LastReplyBy: "quiet_heron"},
				member("harbor_newt", srv.URL+"/b.png"))
			v.topicRow(c, api.TopicInfo{Title: "桌面支架选购心得", Created: 1700000000, Replies: 3, LastReplyBy: "ember_finch"},
				member("quiet_heron", srv.URL+"/c.png"))

			ui.Text(c, "主题详情作者头像 · 浏览记录 · 通知").FontSize(11).TextColor(th.TextMuted)
			ui.Row(c).Gap(24).AlignItems(ui.Center).Children(func() {
				tw.profileAvatarButton(c, "pine_lynx", srv.URL+"/a.png", 36, member("pine_lynx", srv.URL+"/a.png"))
			})
			v.historyRow(c, repo.HistoryTopic{TopicID: 1, TopicTitle: "带真实头像的浏览记录", MemberName: "maple_otter", AvatarURL: srv.URL + "/b.png"})
			v.notificationRow(c, api.Notification{
				ID: 1, Text: "harbor_newt 回复了你的主题", Created: 1700000000,
				Member: *member("harbor_newt", srv.URL+"/b.png"),
			})

			ui.Text(c, "个人资料弹窗大头像（72px 缩放）与首字母占位").FontSize(11).TextColor(th.TextMuted)
			ui.Row(c).Gap(20).AlignItems(ui.Center).Children(func() {
				tw.profileCardAvatar(c, member("pine_lynx", srv.URL+"/a.png"), srv.URL+"/a.png", 64)
				avatarSquare(c, "quiet_heron", nil, 64)
				avatarSquare(c, "绝对派", nil, 64)
			})
		})
	}, 640, 640, 2)

	path := filepath.Join("..", "..", "..", ".screenshots", "all-avatars-preview.png")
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
