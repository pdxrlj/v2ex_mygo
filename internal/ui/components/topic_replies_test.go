package components

import (
	"fmt"
	"testing"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// TestRepliesListVirtualizesLongThreads checks that the reply list builds
// only the visible rows, tracks the scroll offset for loading more pages,
// and brings later replies in as the list scrolls.
func TestRepliesListVirtualizesLongThreads(t *testing.T) {
	const total = 60
	tw := &TopicWindow{
		topic:     &api.TopicInfo{ID: 1, Title: "长主题", Replies: total},
		repliesMD: map[int]*markdown.Options{},
	}
	for i := 1; i <= total; i++ {
		tw.replies = append(tw.replies, api.ReplyInfo{
			ID:      i,
			Content: fmt.Sprintf("第 %d 条回复", i),
			Created: 1700000000 + int64(i*60),
		})
	}
	tw.replyRev = 1

	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(c.Theme().Surface).Children(func() {
			tw.repliesList(c)
		})
	}, 560, 320)

	if !tt.HasText("第 1 条回复") {
		t.Fatalf("first reply missing, got %q", tt.Texts())
	}
	if tt.HasText("第 60 条回复") {
		t.Fatalf("far reply was built before scrolling; list is not virtualized")
	}

	tt.Scroll(280, 160, 0, 1000000)
	tt.Frame()
	if tw.replyScroll.Y <= 0 {
		t.Fatalf("scroll offset did not reach the tracked state: %+v", tw.replyScroll)
	}
	if !tt.HasText("第 60 条回复") {
		t.Errorf("last reply did not appear after scrolling to the end, texts=%q", tt.Texts())
	}
}
