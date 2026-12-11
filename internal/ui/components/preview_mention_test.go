package components

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// TestRenderMentionPreview draws a reply whose @name the thread resolves as
// one member link, and the composer answering one, so the two ways a mention
// shows as a unit can be checked without starting the window.
func TestRenderMentionPreview(t *testing.T) {
	tw := &TopicWindow{
		owner:      &View{webCookie: "cookie"},
		topic:      &api.TopicInfo{ID: 1, Title: "话题"},
		repliesMD:  map[int]*markdown.Options{},
		replyTo:    "lvye",
		replyDraft: "这个方案我试过了，确实可以在境外节点上用。",
	}

	out := ui.Render(func(c *ui.Context) {
		c.SetTheme(ui.DarkTheme())
		t := c.Theme()

		ui.Column(c).Fill().Background(t.Surface).Padding(20).Gap(14).Children(func() {
			ui.Text(c, "回复正文 · @ 解析为成员链接").FontSize(11).TextColor(t.TextMuted)
			markdown.View(c, "@lvye 这个方案我试过了，确实可以在境外节点上用。\n\n另外 @daishankeke 提到的问题也在这里：`fake-ip` 和 `redir-host` 不能混用。",
				tw.topicMarkdown(&markdown.Options{}))

			ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.25))

			ui.Text(c, "回复框 · 目标是一条独立的 @ 标签").FontSize(11).TextColor(t.TextMuted)
			tw.replyComposer(c)
		})
	}, 560, 380, 3)

	path := filepath.Join("..", "..", "..", ".screenshots", "mention-preview.png")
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
