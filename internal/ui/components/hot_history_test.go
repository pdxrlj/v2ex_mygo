package components

import (
	"fmt"
	"testing"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

// TestHotPanelRenders draws the hot page headlessly in the states it can
// show, so a broken build fails here rather than in the window. The page is
// marked loaded so opening it does not reach the network.
func TestHotPanelRenders(t *testing.T) {
	render := func(v *View, width int) {
		t.Helper()
		img := ui.Render(func(c *ui.Context) {
			ui.Column(c).Fill().Padding(20).Background(c.Theme().Surface).Children(func() {
				v.hotPanel(c)
			})
		}, width, 900, 1)
		if img == nil {
			t.Fatalf("hot panel did not render at width %d", width)
		}
	}

	loaded := &View{hotLoaded: true}
	loaded.hotTopics = []api.TopicInfo{
		{ID: 1, Title: "热议的 Go 话题", Replies: 30, Created: 1706167424,
			Member: &api.MemberInfo{Username: "Jay"}, Node: &api.NodeInfo{Name: "go"}},
		{ID: 2, Title: "第二个话题"},
	}
	render(loaded, 700)
	render(loaded, 420)

	failed := &View{hotLoaded: true, hotErr: "获取热议主题失败"}
	render(failed, 700)

	empty := &View{hotLoaded: true}
	render(empty, 700)
}

// TestRecordVisit writes a fully loaded topic to history, using a real
// temporary database so the title and node are checked as stored.
func TestRecordVisit(t *testing.T) {
	conn, err := database.Open(t.TempDir() + "/mygo.db")
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	owner := &View{HistoryRepo: repo.NewHistory(conn)}
	tw := &TopicWindow{owner: owner}

	tw.recordVisit(&api.TopicInfo{
		ID:     42,
		Title:  "看过的话题",
		Node:   &api.NodeInfo{Name: "python"},
		Member: &api.MemberInfo{Username: "alice", AvatarNormal: "https://cdn.v2ex.com/avatar/aa/bb/42_normal.png"},
	})

	items, err := owner.HistoryRepo.List(0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 1 || items[0].TopicID != 42 ||
		items[0].TopicTitle != "看过的话题" || items[0].NodeName != "python" {
		t.Fatalf("recordVisit stored %+v", items)
	}
	if items[0].AvatarURL != "https://cdn.v2ex.com/avatar/aa/bb/42_normal.png" || items[0].MemberName != "alice" {
		t.Fatalf("recordVisit did not store the poster: %+v", items[0])
	}
}

// TestHistoryRowRendersWithAvatar draws one history row with and without a
// poster picture, so the avatar path never breaks the panel at draw time.
func TestHistoryRowRendersWithAvatar(t *testing.T) {
	v := &View{}
	for _, item := range []repo.HistoryTopic{
		{TopicID: 1, TopicTitle: "带头像的主题", NodeName: "go", MemberName: "alice",
			AvatarURL: "https://cdn.v2ex.com/avatar/aa/bb/1_normal.png"},
		{TopicID: 2, TopicTitle: "无头像的主题", NodeName: "python"},
	} {
		img := ui.Render(func(c *ui.Context) {
			v.historyRow(c, item)
		}, 500, 80, 1)
		if img == nil {
			t.Fatalf("history row %d did not render", item.TopicID)
		}
	}
}

// TestRecordVisitWithoutMember ensures a topic snapshot without a poster
// still records the visit instead of dereferencing a nil member.
func TestRecordVisitWithoutMember(t *testing.T) {
	conn, err := database.Open(t.TempDir() + "/mygo.db")
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	owner := &View{HistoryRepo: repo.NewHistory(conn)}
	tw := &TopicWindow{owner: owner}
	tw.recordVisit(&api.TopicInfo{ID: 43, Title: "无发帖人", Node: &api.NodeInfo{Name: "go"}})

	items, err := owner.HistoryRepo.List(0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 1 || items[0].TopicID != 43 || items[0].AvatarURL != "" {
		t.Fatalf("recordVisit without member stored %+v", items)
	}
}

// TestRecordVisitSkipsWithoutOwner ensures a topic window with no owner (as
// in standalone tests) never writes history.
func TestRecordVisitSkipsWithoutOwner(t *testing.T) {
	tw := &TopicWindow{}
	tw.recordVisit(&api.TopicInfo{ID: 1, Title: "topic"})
}

// historyTestView opens a temporary history repository holding count visits
// whose titles are "主题 00", "主题 01", and so on.
func historyTestView(t *testing.T, count int) *View {
	t.Helper()
	conn, err := database.Open(t.TempDir() + "/mygo.db")
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	history := repo.NewHistory(conn)
	for i := 0; i < count; i++ {
		if err := history.Visit(1000+i, fmt.Sprintf("主题 %02d", i), "go", "", ""); err != nil {
			t.Fatalf("Visit %d: %v", i, err)
		}
	}
	return &View{HistoryRepo: history, historyPage: 1}
}

// historyPanelTester draws the browsing history page in a window-shaped
// column, the way the detail column holds it.
func historyPanelTester(v *View, width, height int) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(20, 0, 0, 20).Background(c.Theme().Surface).Children(func() {
			v.historyPanel(c)
		})
	}, width, height)
}

// TestFilterHistoryByTitle checks title filtering: case-insensitive
// substring matching, several whitespace-separated terms narrowing together,
// the fallback title for visits saved without one, and an empty query keeping
// the whole list in order.
func TestFilterHistoryByTitle(t *testing.T) {
	items := []repo.HistoryTopic{
		{TopicID: 1, TopicTitle: "Go 并发编程入门"},
		{TopicID: 2, TopicTitle: "Muse 上线 windows 版"},
		{TopicID: 3, TopicTitle: "求教大肥鱼的食用姿势？——制作 ppt 的感想一篇"},
		{TopicID: 4},
	}
	cases := []struct {
		query string
		want  []int
	}{
		{query: "", want: []int{1, 2, 3, 4}},
		{query: "   ", want: []int{1, 2, 3, 4}},
		{query: "go", want: []int{1}},
		{query: "WINDOWS", want: []int{2}},
		{query: "并发 go", want: []int{1}},
		{query: "ppt 食用", want: []int{3}},
		{query: "主题 #4", want: []int{4}},
		{query: "missing", want: nil},
	}
	for _, tc := range cases {
		got := filterHistoryByTitle(items, tc.query)
		if len(got) != len(tc.want) {
			t.Fatalf("filterHistoryByTitle(%q) returned %d rows, want IDs %v", tc.query, len(got), tc.want)
		}
		for i, id := range tc.want {
			if got[i].TopicID != id {
				t.Errorf("filterHistoryByTitle(%q)[%d] = topic %d, want %d", tc.query, i, got[i].TopicID, id)
			}
		}
	}
}

// TestMaybeLoadMoreHistory checks the scroll trigger: the first frame waits
// for layout, the next page loads only near the list's end, a list too short
// to scroll fills the pane, and a stale page number is clamped.
func TestMaybeLoadMoreHistory(t *testing.T) {
	v := &View{historyPage: 1}
	v.maybeLoadMoreHistory(45)
	if v.historyPage != 1 || !v.historySized {
		t.Fatalf("first frame loaded page %d (sized=%v), want to wait for layout", v.historyPage, v.historySized)
	}

	v.HistoryScroll.MaxY, v.HistoryScroll.Y = 500, 100
	v.maybeLoadMoreHistory(45)
	if v.historyPage != 1 {
		t.Fatalf("far from the end loaded page %d, want 1", v.historyPage)
	}

	v.HistoryScroll.Y = 400
	v.maybeLoadMoreHistory(45)
	if v.historyPage != 2 || !v.historyLoadPending {
		t.Fatalf("near the end set page %d pending=%v, want page 2 waiting for layout", v.historyPage, v.historyLoadPending)
	}

	// The frame right after the append still reads the old MaxY; it must wait
	// for the new layout instead of appending another page immediately.
	v.maybeLoadMoreHistory(45)
	if v.historyPage != 2 || v.historyLoadPending {
		t.Fatalf("after append set page %d pending=%v, want page 2 after waiting", v.historyPage, v.historyLoadPending)
	}
	v.HistoryScroll.MaxY, v.HistoryScroll.Y = 900, 400
	v.maybeLoadMoreHistory(45)
	if v.historyPage != 2 {
		t.Fatalf("away from the new end loaded page %d, want 2", v.historyPage)
	}
	v.HistoryScroll.Y = 800
	v.maybeLoadMoreHistory(45)
	if v.historyPage != 3 {
		t.Fatalf("near the new end loaded page %d, want 3", v.historyPage)
	}

	// A list too short to scroll keeps filling until it fits or runs out.
	short := &View{historyPage: 1, historySized: true}
	short.maybeLoadMoreHistory(45)
	short.maybeLoadMoreHistory(45)
	if short.historyPage != 2 {
		t.Fatalf("short list loaded page %d on the layout wait, want 2", short.historyPage)
	}
	short.maybeLoadMoreHistory(45)
	if short.historyPage != 3 {
		t.Fatalf("short list did not fill the next page, got page %d, want 3", short.historyPage)
	}
	short.maybeLoadMoreHistory(45)
	if short.historyPage != 3 {
		t.Fatalf("past the last page loaded page %d, want 3", short.historyPage)
	}

	stale := &View{historyPage: 9, historySized: true}
	stale.maybeLoadMoreHistory(5)
	if stale.historyPage != 1 {
		t.Fatalf("stale page 9 clamped to %d, want 1", stale.historyPage)
	}
}

// TestHistoryPanelScrollsAndFilters drives the page headlessly: the first
// page shows no pager, scrolling to the end appends pages until every row is
// loaded, and typing in the search box filters titles and starts over from
// page one at the top.
func TestHistoryPanelScrollsAndFilters(t *testing.T) {
	v := historyTestView(t, 45)
	tt := historyPanelTester(v, 700, 900)

	if v.historyPage != 1 {
		t.Fatalf("initial page = %d, want 1", v.historyPage)
	}
	for _, pager := range []string{"上一页", "下一页"} {
		if tt.HasText(pager) {
			t.Fatalf("history page still shows the pager button %q", pager)
		}
	}
	if !tt.HasText("继续向下滚动加载更多") || !tt.HasText("已加载 20 / 45 条") {
		t.Fatalf("first page does not hint at scroll loading: %q", tt.Texts())
	}
	if tt.HasText("主题 24") {
		t.Fatal("second page showed before the list was scrolled")
	}

	// Reaching the end appends the next page.
	tt.Scroll(350, 600, 0, 100000)
	tt.Frame()
	tt.Frame()
	if v.historyPage != 2 {
		t.Fatalf("after first scroll page = %d, want 2", v.historyPage)
	}
	if !tt.HasText("主题 24") || !tt.HasText("已加载 40 / 45 条") {
		t.Fatalf("second page did not append on scroll: %q", tt.Texts())
	}

	// Reaching the new end loads the last page and says the list is complete.
	tt.Scroll(350, 600, 0, 100000)
	tt.Frame()
	tt.Frame()
	if v.historyPage != 3 {
		t.Fatalf("after second scroll page = %d, want 3", v.historyPage)
	}
	if !tt.HasText("主题 00") || !tt.HasText("已加载全部 45 条") {
		t.Fatalf("last page did not append on scroll: %q", tt.Texts())
	}

	// Filtering titles resets the loaded pages and scrolls back to the top.
	if err := tt.Click("搜索浏览记录标题"); err != nil {
		t.Fatalf("focus history search: %v", err)
	}
	tt.Type("主题 04")
	tt.Frame()
	if v.historyQuery != "主题 04" || v.historyPage != 1 || v.HistoryScroll.Y != 0 {
		t.Fatalf("after filtering: query=%q page=%d scrollY=%v, want query, page 1 at top",
			v.historyQuery, v.historyPage, v.HistoryScroll.Y)
	}
	if !tt.HasText("主题 04") || !tt.HasText("1 / 45 个") {
		t.Fatalf("filtered result or count missing: %q", tt.Texts())
	}
	if tt.HasText("主题 44") || tt.HasText("主题 24") {
		t.Fatalf("rows not matching the title filter are still shown: %q", tt.Texts())
	}
}
