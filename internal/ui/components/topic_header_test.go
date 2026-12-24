package components

import (
	"path/filepath"
	"testing"
	"time"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

// TestTopicHeaderKeepsMetaWithinAvatarHeight checks that at a narrow pane the
// date and reply counts stay on one line and the whole two-line author text
// stays within the avatar's height.
func TestTopicHeaderKeepsMetaWithinAvatarHeight(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	created := time.Date(2026, 12, 24, 0, 36, 0, 0, time.Local).Unix()
	tw := &TopicWindow{
		owner: &View{SubscriptionsRepo: repo.NewSubscriptions(conn)},
		topic: &api.TopicInfo{
			ID: 1, Title: "示例主题", Replies: 20, Stars: 1, Thanks: 0,
			Created: created,
			Member:  &api.MemberInfo{Username: "zmq175"},
		},
	}
	tt := ui.NewTester(func(c *ui.Context) {
		useAppTheme(c)
		th := c.Theme()
		ui.Column(c).Fill().Background(th.Surface).Padding(12).Children(func() {
			tw.header(c)
		})
	}, 380, 160)

	avatar, ok := tt.Find("查看 zmq175 的资料")
	if !ok {
		t.Fatalf("avatar button missing, got %q", tt.Texts())
	}
	date, ok := tt.Find("2026-12-24 00:36")
	if !ok {
		t.Fatalf("date text missing, got %q", tt.Texts())
	}
	if date.Y < avatar.Y-1 || date.Y+date.H > avatar.Y+avatar.H+1 {
		t.Errorf("date spans %.1f..%.1f, outside the avatar %.1f..%.1f",
			date.Y, date.Y+date.H, avatar.Y, avatar.Y+avatar.H)
	}
	for _, want := range []string{"20", "回复", "1", "收藏", "0", "感谢"} {
		r, ok := tt.Find(want)
		if !ok {
			t.Fatalf("meta %q missing, got %q", want, tt.Texts())
		}
		if d := r.Y - date.Y; d > 2 || d < -2 {
			t.Errorf("%q is on a different line than the date: y %.1f vs %.1f", want, r.Y, date.Y)
		}
		if r.Y < avatar.Y-1 || r.Y+r.H > avatar.Y+avatar.H+1 {
			t.Errorf("%q spans %.1f..%.1f, outside the avatar %.1f..%.1f",
				want, r.Y, r.Y+r.H, avatar.Y, avatar.Y+avatar.H)
		}
	}
	if !tt.HasText("在浏览器打开") {
		t.Errorf("open-in-browser action missing, got %q", tt.Texts())
	}
}
