package components

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
)

// TestRenderComposerPreview draws the reply box in both of its modes into
// one PNG, so the toolbar, the editor and the Markdown preview can be looked
// at without opening a topic.
func TestRenderComposerPreview(t *testing.T) {
	const draft = "推荐看 **官方文档** 的 `go mod` 一节，比教程新。\n\n> 顺便问下，有人用过 go.work 吗？"

	shoot := func(preview int, draft string) *image.RGBA {
		owner := &View{webCookie: "cookie"}
		tw := &TopicWindow{
			owner:           owner,
			topic:           &api.TopicInfo{ID: 1, Title: "话题"},
			replyDraft:      draft,
			replyPreviewTab: preview,
		}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(ui.DarkTheme())
			ui.Column(c).Fill().Background(c.Theme().Background).Padding(16).Children(func() {
				tw.replyComposer(c)
			})
		}, 560, 300)
		tt.Frame()
		return tt.Image()
	}

	write := shoot(0, draft)
	preview := shoot(1, draft)

	combined := image.NewRGBA(image.Rect(0, 0, 560*2+12, 300))
	draw.Draw(combined, combined.Bounds(),
		image.NewUniform(color.RGBA{R: 22, G: 24, B: 28, A: 255}), image.Point{}, draw.Src)
	draw.Draw(combined, image.Rect(0, 0, 560, 300), write, image.Point{}, draw.Src)
	draw.Draw(combined, image.Rect(572, 0, 1132, 300), preview, image.Point{}, draw.Src)

	path := filepath.Join("..", "..", "..", ".screenshots", "composer-preview.png")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer file.Close()
	if err := png.Encode(file, combined); err != nil {
		t.Fatalf("encode: %v", err)
	}
	t.Logf("wrote %s", path)
}
