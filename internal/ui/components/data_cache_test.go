package components

import (
	"path/filepath"
	"testing"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"
)

// TestHistoryCacheRefreshesAfterInvalidate checks that the history snapshot
// is read once and refreshed only after an explicit invalidation.
func TestHistoryCacheRefreshesAfterInvalidate(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	history := repo.NewHistory(conn)
	if err := history.Visit(1, "第一篇", "go", "", ""); err != nil {
		t.Fatalf("Visit: %v", err)
	}
	v := &View{HistoryRepo: history}
	if n := v.historyCount(); n != 1 {
		t.Fatalf("historyCount = %d, want 1", n)
	}
	items, gen := v.historySnapshot()
	if len(items) != 1 {
		t.Fatalf("snapshot has %d items, want 1", len(items))
	}
	// The cached snapshot keeps serving until invalidated.
	itemsAgain, genAgain := v.historySnapshot()
	if len(itemsAgain) != 1 || genAgain != gen {
		t.Fatalf("cached snapshot changed: %d items, gen %d -> %d", len(itemsAgain), gen, genAgain)
	}
	if err := history.Visit(2, "第二篇", "go", "", ""); err != nil {
		t.Fatalf("Visit second: %v", err)
	}
	v.invalidateHistoryCache()
	if n := v.historyCount(); n != 2 {
		t.Errorf("historyCount after invalidate = %d, want 2", n)
	}
	_, nextGen := v.historySnapshot()
	if nextGen == gen {
		t.Errorf("history generation did not change after invalidate")
	}
}

// TestSubscriptionsCacheRefreshesOnSubscribeAndUnsubscribe checks that the
// cached subscription list follows the subscribe and unsubscribe actions.
func TestSubscriptionsCacheRefreshesOnSubscribeAndUnsubscribe(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	v := &View{
		SubscriptionsRepo: repo.NewSubscriptions(conn),
		SettingsRepo:      repo.NewSettings(conn),
	}
	if n := v.subscriptionCount(); n != 0 {
		t.Fatalf("initial subscriptionCount = %d, want 0", n)
	}
	if err := v.subscribeTopic(7, "话题", 3); err != nil {
		t.Fatalf("subscribeTopic: %v", err)
	}
	if n := v.subscriptionCount(); n != 1 {
		t.Errorf("subscriptionCount after subscribe = %d, want 1", n)
	}
	if !v.subscriptionState(7) {
		t.Errorf("subscriptionState(7) = false after subscribe")
	}
	if err := v.unsubscribeTopic(7); err != nil {
		t.Fatalf("unsubscribeTopic: %v", err)
	}
	if n := v.subscriptionCount(); n != 0 {
		t.Errorf("subscriptionCount after unsubscribe = %d, want 0", n)
	}
	if v.subscriptionState(7) {
		t.Errorf("subscriptionState(7) = true after unsubscribe")
	}
}

// TestNodeRowsCacheRefreshesOnQueryFavoritesAndPin checks that the cached
// node rows follow the filter, favorites and pin changes.
func TestNodeRowsCacheRefreshesOnQueryFavoritesAndPin(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	v := &View{
		FavoritesRepo: repo.NewFavorites(conn),
		SettingsRepo:  repo.NewSettings(conn),
		nodesLoaded:   true,
		allNodes: []api.AllNodeInfo{
			{Name: "go", Title: "Go 编程语言", TitleAlternative: "Golang", Topics: 10},
			{Name: "qna", Title: "问与答", Topics: 20},
		},
	}
	rows := v.nodeRowsFor()
	if len(rows.normal) != 2 {
		t.Fatalf("normal rows = %d, want 2", len(rows.normal))
	}
	// Cached result is reused for the same filter and query.
	if cached := v.nodeRowsFor(); len(cached.normal) != 2 {
		t.Fatalf("cached normal rows = %d, want 2", len(cached.normal))
	}
	v.Query = "golang"
	if matched := v.nodeRowsFor(); len(matched.normal) != 1 || matched.normal[0].Name != "go" {
		t.Fatalf("query rows = %+v, want only go", matched.normal)
	}
	v.Query = ""
	v.togglePin("qna")
	pinned := v.nodeRowsFor()
	if len(pinned.pinned) != 1 || pinned.pinned[0].Name != "qna" || len(pinned.normal) != 1 {
		t.Fatalf("after pin: pinned=%d normal=%d", len(pinned.pinned), len(pinned.normal))
	}
	if err := v.FavoritesRepo.AddFavorite("go", "Go 编程语言"); err != nil {
		t.Fatalf("AddFavorite: %v", err)
	}
	v.invalidateFavorites()
	v.Filter = 1
	fav := v.nodeRowsFor()
	if len(fav.normal) != 1 || fav.normal[0].Name != "go" || !fav.normal[0].IsFavorite {
		t.Fatalf("favorites rows = %+v, want go marked favorite", fav.normal)
	}
}
