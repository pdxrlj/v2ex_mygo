package components

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// TestRenderReplyButtonPreview draws a reply with its 回复 button beside the
// floor and time, and the composer once that button has been clicked, so the
// pair can be looked at without starting the window.
func TestRenderReplyButtonPreview(t *testing.T) {
	owner := &View{webCookie: "cookie"}
	tw := &TopicWindow{
		owner:      owner,
		topic:      &api.TopicInfo{ID: 1, Title: "话题"},
		repliesMD:  map[int]*markdown.Options{},
		replyTo:    "EgbertW",
		replyDraft: "@EgbertW ",
	}

	node := replyNode{
		reply: api.ReplyInfo{
			ID:      9,
			Content: "刚好借这个话题回顾一下编程工具使用的历史。刚学 C 的时候用 Dev-C++，后来发现有局限就换成了 Code::Blocks。",
			Created: 1700000000,
			Member:  &api.MemberInfo{Username: "EgbertW"},
		},
		floor:  9,
		parent: -1,
	}

	out := ui.Render(func(c *ui.Context) {
		c.SetTheme(ui.DarkTheme())
		t := c.Theme()

		ui.Column(c).Fill().Background(t.Surface).Padding(18).Gap(14).Children(func() {
			ui.Text(c, "回复行 · 右侧带「回复」按钮").FontSize(11).TextColor(t.TextMuted)
			tw.replyRow(c, node, true)

			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25))

			ui.Text(c, "点击后 · 回复框指向 @EgbertW").FontSize(11).TextColor(t.TextMuted)
			tw.replyComposer(c)
		})
	}, 620, 460, 2)

	path := filepath.Join("..", "..", "..", ".screenshots", "reply-button-preview.png")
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

var _ = image.Rect
