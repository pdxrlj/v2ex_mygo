package components

import (
	"image"
	"strconv"
	"testing"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
)

func TestResetMemberTopics(t *testing.T) {
	v := &View{}
	v.memberTopics = []api.TopicInfo{{ID: 1, Title: "old account topic"}}
	v.memberTopicsLoaded = true
	v.memberTopicsErr = "获取我的主题失败"

	v.resetMemberTopics()

	if topics, loading, loadErr := v.memberTopicsStatus(); len(topics) != 0 || loading || loadErr != "" {
		t.Errorf("topics = %+v, loading = %v, err = %q, want them cleared", topics, loading, loadErr)
	}
	if v.memberTopicsLoaded {
		t.Error("the next visit should fetch again")
	}
}

// TestMemberTopicsPanelRenders draws the page headlessly with the states it
// can show: a batch of topics, an empty answer, a failed fetch and the first
// load, so a broken build fails here instead of in the window.
func TestMemberTopicsPanelRenders(t *testing.T) {
	render := func(v *View, width int) *image.RGBA {
		return ui.Render(func(c *ui.Context) {
			// The page sits in the detail column, whose right and bottom
			// padding are zero so the card can run to the window's edge.
			ui.Column(c).Fill().Padding(20, 0, 0, 20).Background(c.Theme().Surface).Children(func() {
				v.memberTopicsPanel(c)
			})
		}, width, 900, 1)
	}

	profile := func() *View {
		return &View{
			User:       &api.ProfileResult{ID: 630531, Username: "pdxjun"},
			userLoaded: true,
		}
	}

	loaded := profile()
	loaded.memberTopicsLoaded = true
	loaded.memberTopics = []api.TopicInfo{
		{
			ID:          1011498,
			Title:       "大佬们这段 golang 代码怎么优化，这么多 if 判断",
			Replies:     22,
			Created:     1706167424,
			LastReplyBy: "mcfog",
			Node:        &api.NodeInfo{Name: "go"},
		},
		{ID: 972115, Title: "没有回复的主题"},
	}
	if img := render(loaded, 700); img == nil || img.Bounds().Dx() != 700 {
		t.Fatalf("loaded page did not render: %v", img)
	} else {
		// The card fills the column to its bottom edge: its background
		// reaches the last row of pixels, and differs from the page
		// background that the left margin keeps.
		card := img.RGBAAt(40, 890)
		if card == img.RGBAAt(5, 890) {
			t.Error("the card does not reach the column's bottom edge")
		}
		if top := img.RGBAAt(40, 40); top != card {
			t.Errorf("card background at top %v differs from bottom %v", top, card)
		}
	}
	// The detail column can be narrow; the list must still lay out there.
	if img := render(loaded, 420); img == nil {
		t.Fatal("narrow page did not render")
	}

	// More than one page draws the pager under the list.
	paged := profile()
	paged.memberTopicsLoaded = true
	for i := range 45 {
		paged.memberTopics = append(paged.memberTopics, api.TopicInfo{
			ID:      1000 + i,
			Title:   "主题 " + strconv.Itoa(i),
			Replies: i,
			Created: 1706167424,
			Node:    &api.NodeInfo{Name: "go"},
		})
	}
	paged.memberTopicsPage = 3
	if img := render(paged, 700); img == nil {
		t.Fatal("paged page did not render")
	}

	empty := profile()
	empty.memberTopicsLoaded = true
	if img := render(empty, 700); img == nil {
		t.Fatal("empty page did not render")
	}

	failed := profile()
	failed.memberTopicsLoaded = true
	failed.memberTopicsErr = "获取我的主题失败"
	if img := render(failed, 700); img == nil {
		t.Fatal("failed page did not render")
	}

	loading := profile()
	loading.memberTopicsLoading = true
	if img := render(loading, 700); img == nil {
		t.Fatal("loading page did not render")
	}
}

// TestMemberTopicsPageRange covers the bounds of one page and the clamp that
// keeps a stale page number valid after a shorter refresh.
func TestMemberTopicsPageRange(t *testing.T) {
	cases := []struct {
		total, page       int
		start, end, pages int
		current           int
	}{
		{0, 1, 0, 0, 1, 1},
		{6, 1, 0, 6, 1, 1},
		{6, 5, 0, 6, 1, 1},
		{20, 1, 0, 20, 1, 1},
		{21, 2, 20, 21, 2, 2},
		{45, 2, 20, 40, 3, 2},
		{45, 3, 40, 45, 3, 3},
		{45, 9, 40, 45, 3, 3},
		{45, 0, 0, 20, 3, 1},
	}

	for _, tc := range cases {
		start, end, pages, current := memberTopicsPageRange(tc.total, tc.page)
		if start != tc.start || end != tc.end || pages != tc.pages || current != tc.current {
			t.Errorf("range(%d, %d) = %d, %d, %d, %d; want %d, %d, %d, %d",
				tc.total, tc.page, start, end, pages, current,
				tc.start, tc.end, tc.pages, tc.current)
		}
	}
}
