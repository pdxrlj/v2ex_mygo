package repo

import (
	"path/filepath"
	"testing"

	"mygo_demo/internal/database"
)

// newTestHistory returns a repository backed by a database file in the
// test's temp dir.
func newTestHistory(t *testing.T) *History {
	t.Helper()

	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	return NewHistory(conn)
}

func TestHistoryVisitAndList(t *testing.T) {
	h := newTestHistory(t)

	if err := h.Visit(10, "first", "go", "https://cdn.v2ex.com/avatar/aa/bb/10_normal.png", "alice"); err != nil {
		t.Fatalf("Visit 10: %v", err)
	}
	if err := h.Visit(11, "second", "python", "https://cdn.v2ex.com/avatar/cc/dd/11_normal.png", "bob"); err != nil {
		t.Fatalf("Visit 11: %v", err)
	}

	items, err := h.List(0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
	// Both visits land within the same second, so the tie breaks by id desc.
	if items[0].TopicID != 11 || items[1].TopicID != 10 {
		t.Errorf("order = [%d, %d], want [11, 10]", items[0].TopicID, items[1].TopicID)
	}
	if items[0].TopicTitle != "second" || items[0].NodeName != "python" {
		t.Errorf("unexpected first item: %+v", items[0])
	}
	if items[0].AvatarURL != "https://cdn.v2ex.com/avatar/cc/dd/11_normal.png" || items[0].MemberName != "bob" {
		t.Errorf("poster not stored: %+v", items[0])
	}
}

func TestHistoryVisitIsIdempotent(t *testing.T) {
	h := newTestHistory(t)

	if err := h.Visit(10, "old title", "go", "old-avatar", "old-name"); err != nil {
		t.Fatalf("first Visit: %v", err)
	}
	if err := h.Visit(10, "new title", "python", "new-avatar", "new-name"); err != nil {
		t.Fatalf("second Visit: %v", err)
	}

	n, err := h.Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if n != 1 {
		t.Fatalf("Count = %d, want 1", n)
	}
	items, err := h.List(0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 1 || items[0].TopicTitle != "new title" || items[0].NodeName != "python" {
		t.Errorf("revisit did not update row: %+v", items)
	}
	if items[0].AvatarURL != "new-avatar" || items[0].MemberName != "new-name" {
		t.Errorf("revisit did not update poster: %+v", items)
	}
}

func TestHistoryListLimit(t *testing.T) {
	h := newTestHistory(t)
	for i := 1; i <= 3; i++ {
		if err := h.Visit(i, "title", "node", "", ""); err != nil {
			t.Fatalf("Visit %d: %v", i, err)
		}
	}

	items, err := h.List(2)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
}

func TestHistoryRemoveAndClear(t *testing.T) {
	h := newTestHistory(t)
	if err := h.Visit(1, "a", "go", "", ""); err != nil {
		t.Fatalf("Visit 1: %v", err)
	}
	if err := h.Visit(2, "b", "go", "", ""); err != nil {
		t.Fatalf("Visit 2: %v", err)
	}

	if err := h.Remove(1); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	items, err := h.List(0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 1 || items[0].TopicID != 2 {
		t.Fatalf("after Remove: %+v", items)
	}
	if err := h.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	n, err := h.Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if n != 0 {
		t.Fatalf("Count after Clear = %d, want 0", n)
	}
}

func TestHistoryUpdatePoster(t *testing.T) {
	h := newTestHistory(t)

	if err := h.Visit(5, "title", "go", "", ""); err != nil {
		t.Fatalf("Visit: %v", err)
	}
	if err := h.UpdatePoster(5, "https://cdn.v2ex.com/avatar/aa/bb/5_normal.png", "alice"); err != nil {
		t.Fatalf("UpdatePoster: %v", err)
	}

	items, err := h.List(0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
	if items[0].AvatarURL != "https://cdn.v2ex.com/avatar/aa/bb/5_normal.png" || items[0].MemberName != "alice" {
		t.Errorf("poster not updated: %+v", items[0])
	}
	// The visit itself must survive a poster backfill.
	if items[0].TopicTitle != "title" || items[0].NodeName != "go" {
		t.Errorf("backfill changed the visit: %+v", items[0])
	}

	// A missing topic is a harmless no-op.
	if err := h.UpdatePoster(999, "x", "y"); err != nil {
		t.Fatalf("UpdatePoster missing: %v", err)
	}
}

func TestHistoryRevisitKeepsPosterWhenMissing(t *testing.T) {
	h := newTestHistory(t)
	if err := h.Visit(7, "title", "go", "https://cdn.v2ex.com/avatar/aa/bb/7_normal.png", "alice"); err != nil {
		t.Fatalf("first Visit: %v", err)
	}
	// Re-visiting a topic whose snapshot carries no poster must not wipe the
	// avatar already stored.
	if err := h.Visit(7, "new title", "go", "", ""); err != nil {
		t.Fatalf("second Visit: %v", err)
	}
	items, err := h.List(0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 1 || items[0].AvatarURL == "" || items[0].MemberName != "alice" {
		t.Errorf("revisit wiped the poster: %+v", items)
	}
}

func TestHistoryInvalidTopicID(t *testing.T) {
	h := newTestHistory(t)
	if err := h.Visit(0, "bad", "go", "", ""); err == nil {
		t.Fatal("Visit with id 0 returned no error")
	}
}
