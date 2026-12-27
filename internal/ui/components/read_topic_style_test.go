package components

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

// TestTopicVisitedTracksHistoryCache checks the read-set cache answers
// membership without re-querying until invalidated, and follows removals.
func TestTopicVisitedTracksHistoryCache(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	history := repo.NewHistory(conn)
	if err := history.Visit(11, "读过的主题", "go", "", ""); err != nil {
		t.Fatalf("Visit: %v", err)
	}
	v := &View{HistoryRepo: history}

	if !v.topicVisited(11) {
		t.Error("visited topic should report read")
	}
	if v.topicVisited(12) || v.topicVisited(0) {
		t.Error("unvisited topic reported read")
	}

	// Cache holds until invalidated.
	if err := history.Remove(11); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if !v.topicVisited(11) {
		t.Error("cache should still answer read before invalidation")
	}
	v.invalidateHistoryCache()
	if v.topicVisited(11) {
		t.Error("removed visit should clear after invalidation")
	}
}

// TestTopicRowDimsVisitedTopic renders the same topic unvisited and visited
// and compares how much bright ink each puts on the dark surface.
func TestTopicRowDimsVisitedTopic(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	history := repo.NewHistory(conn)
	topic := api.TopicInfo{
		ID: 21, Title: "同一个主题的亮度对比", Created: 1700000000,
		Replies: 8, LastReplyBy: "reader",
	}

	brightInk := func(v *View) int {
		img := ui.Render(func(c *ui.Context) {
			c.SetTheme(ui.DarkTheme())
			th := c.Theme()
			ui.Column(c).Fill().Background(th.Background).Children(func() {
				v.topicRow(c, topic, nil)
			})
		}, 480, 70, 1)
		sum := 0
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r > 0x9000 && g > 0x9000 && b > 0x9000 {
					sum++
				}
			}
		}
		return sum
	}

	unread := &View{}
	if err := history.Visit(21, topic.Title, "go", "", ""); err != nil {
		t.Fatalf("Visit: %v", err)
	}
	read := &View{HistoryRepo: history}

	u, r := brightInk(unread), brightInk(read)
	if u == 0 {
		t.Fatal("unread row rendered no bright text pixels")
	}
	if float64(r) >= float64(u)*0.5 {
		t.Errorf("read row bright pixels = %d, unread = %d; want read much dimmer", r, u)
	}
}

// TestRenderReadTopicDimPreview draws a mixed feed of read and unread topics
// so the contrast can be judged by eye in both themes.
func TestRenderReadTopicDimPreview(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	history := repo.NewHistory(conn)
	for _, id := range []int{101, 103, 106} {
		if err := history.Visit(id, "", "", "", ""); err != nil {
			t.Fatalf("Visit %d: %v", id, err)
		}
	}
	v := &View{HistoryRepo: history}

	topics := []api.TopicInfo{
		{ID: 100, Title: "窗台的绿植长势不错，分享一点配土心得", Created: 1700003600, Replies: 24, LastReplyBy: "green_leaf"},
		{ID: 101, Title: "已经看过的灯光改造讨论帖", Created: 1700003500, Replies: 12, LastReplyBy: "maple_otter"},
		{ID: 102, Title: "周末去山上徒步，有没有轻量的登山杖推荐？", Created: 1700003400, Replies: 31, LastReplyBy: "trail_walker"},
		{ID: 103, Title: "已经看过的桌面收纳与显示器支架讨论", Created: 1700003300, Replies: 18, LastReplyBy: "desk_setup"},
		{ID: 104, Title: "四平米的小书房如何放下双人书桌", Created: 1700003200, Replies: 9, LastReplyBy: "quiet_heron"},
		{ID: 105, Title: "新买的手冲壶温控不准，求排查思路", Created: 1700003100, Replies: 42, LastReplyBy: "coffee_drip"},
	}

	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		out := ui.Render(func(c *ui.Context) {
			if dark {
				c.SetTheme(ui.DarkTheme())
			} else {
				c.SetTheme(ui.LightTheme())
			}
			th := c.Theme()
			ui.Column(c).Fill().Background(th.Background).Padding(16, 20).Gap(6).Children(func() {
				ui.Text(c, "暗色显示的是已看过的主题，亮色的是还没看的").FontSize(11).
					TextColor(th.TextMuted).Padding(0, 0, 6, 0)
				for _, topic := range topics {
					author := &api.MemberInfo{Username: topic.LastReplyBy}
					v.topicRow(c, topic, author)
				}
			})
		}, 620, 440, 2)

		path := filepath.Join("..", "..", "..", ".screenshots", "read-topic-dim-"+name+".png")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		file, err := os.Create(path)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := png.Encode(file, out); err != nil {
			file.Close()
			t.Fatalf("encode: %v", err)
		}
		file.Close()
	}
}
