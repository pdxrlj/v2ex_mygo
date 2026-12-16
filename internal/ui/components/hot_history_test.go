package components

import (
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
