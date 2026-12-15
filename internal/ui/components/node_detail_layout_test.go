package components

import (
	"image/color"
	"testing"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
)

// TestNodeDetailStatsFillWidth checks that the node's three stat chips spread
// across the card instead of bunching on the left, leaving the right half of
// the row empty.
func TestNodeDetailStatsFillWidth(t *testing.T) {
	v := &View{nodeTopics: map[string]*nodeTopicList{
		"qna": {loaded: true, page: 1, pages: 1},
	}}
	node := api.AllNodeInfo{Name: "qna", Title: "问与答", Topics: 243616, Stars: 4559}

	const width = 580
	img := ui.Render(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(20, 0, 0, 20).Background(c.Theme().Surface).Children(func() {
			v.nodeDetail(c, node)
		})
	}, width, 400, 1)
	if img == nil {
		t.Fatal("node detail did not render")
	}

	// The card reaches the column's right edge; its content ends 16 DIP
	// inside. The third chip should reach that edge.
	chip := color.RGBA{R: 0xf4, G: 0xf4, B: 0xf5, A: 0xff} // light theme Surface
	right := width - 16
	found := false
	for y := 80; y < 115 && !found; y++ {
		for x := right - 12; x < right; x++ {
			if img.RGBAAt(x, y) == chip {
				found = true
				break
			}
		}
	}
	if !found {
		t.Error("stat chips stop short of the card's right edge")
	}
}

// TestNodeDetailListRunsToCardEdge checks that the topic list spans the card
// so its scrollbar can sit at the card's right edge instead of 16 DIP in.
func TestNodeDetailListRunsToCardEdge(t *testing.T) {
	v := &View{nodeTopics: map[string]*nodeTopicList{
		"qna": {
			loaded: true, page: 1, pages: 1,
			topics: []api.TopicInfo{
				{ID: 1, Title: "第一条主题", Replies: 1, LastReplyBy: "alice"},
				{ID: 2, Title: "第二条主题", Replies: 2, LastReplyBy: "bob"},
			},
			authors: map[int]*api.MemberInfo{},
		},
	}}
	node := api.AllNodeInfo{Name: "qna", Title: "问与答", Topics: 10, Stars: 2}

	const width = 580
	img := ui.Render(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(20, 0, 0, 20).Background(c.Theme().Surface).Children(func() {
			v.nodeDetail(c, node)
		})
	}, width, 500, 1)
	if img == nil {
		t.Fatal("node detail did not render")
	}

	// The card's background runs all the way to the right edge of the window;
	// the old 20 DIP margin left a strip of the page's surface there.
	page := color.RGBA{R: 0xf4, G: 0xf4, B: 0xf5, A: 0xff}
	if got := img.RGBAAt(width-1, 300); got == page {
		t.Error("card stops short of the window's right edge")
	}
	// Its corners are square: the top-left corner of the card is filled
	// rather than cut away by a radius.
	if got := img.RGBAAt(22, 22); got == page {
		t.Error("card still has a rounded top-left corner")
	}

	// The hairline between two rows runs unbroken across the list's content
	// column; find its row and right end.
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	sepRight := -1
	for y := 150; y < 420 && sepRight < 0; y++ {
		c := img.RGBAAt(40, y)
		if c == white {
			continue
		}
		run, right := 0, -1
		for x := 37; x < width; x++ {
			if img.RGBAAt(x, y) == c {
				run++
				right = x
			} else if run >= 200 {
				sepRight = right
				break
			} else {
				run = 0
			}
		}
		if sepRight < 0 && run >= 200 {
			sepRight = right
		}
	}
	if sepRight < 0 {
		t.Fatal("did not find the topic list's row separator")
	}
	// The list stops 16 DIP before the window edge, leaving the scrollbar's
	// gutter clear.
	if sepRight < width-24 {
		t.Errorf("list separator ends at x=%d, far from the card's right edge (%d)", sepRight, width)
	}
}

// TestNodeTopicRowPutsLastReplyOnTheRight checks that a row uses the right
// side of its title line for the last replier, rather than leaving it blank
// for short titles.
func TestNodeTopicRowPutsLastReplyOnTheRight(t *testing.T) {
	v := &View{}
	const width = 508
	img := ui.Render(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			v.topicRow(c, api.TopicInfo{
				ID:          1,
				Title:       "短标题",
				Replies:     3,
				LastReplyBy: "replier",
			}, nil)
		})
	}, width, 80, 1)
	if img == nil {
		t.Fatal("topic row did not render")
	}

	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	// Below the meta line (and its reply badge), the right side of the row
	// should carry the last-reply text.
	maxX := -1
	for y := 26; y < 56; y++ {
		for x := 0; x < width; x++ {
			if img.RGBAAt(x, y) != white {
				if x > maxX {
					maxX = x
				}
			}
		}
	}
	if maxX < width-40 {
		t.Errorf("last reply ends at x=%d, want it near the row's right edge (%d)", maxX, width)
	}

	// The title still starts on the left side of the same line, past the
	// fallback avatar box.
	left := false
	for y := 26; y < 56 && !left; y++ {
		for x := 50; x < 300; x++ {
			if img.RGBAAt(x, y) != white {
				left = true
				break
			}
		}
	}
	if !left {
		t.Error("topic title is missing from the left side of the row")
	}
}
