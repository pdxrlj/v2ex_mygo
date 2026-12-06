package components

import (
	"testing"
	"time"

	"mygo_demo/internal/api"
)

// useSnapshotIDs removes the given ids from the shared snapshot cache before
// and after the test, so a test's entries cannot leak into another one.
func useSnapshotIDs(t *testing.T, ids ...int) {
	t.Helper()
	clear := func() {
		topicSnapshots.Lock()
		for _, id := range ids {
			delete(topicSnapshots.entries, id)
			removeTopicSnapshotOrder(id)
		}
		topicSnapshots.Unlock()
	}
	clear()
	t.Cleanup(clear)
}

// TestTopicSnapshotCacheCopiesAndExpires checks that a stored snapshot keeps
// its own reply slice and disappears once it is older than the TTL.
func TestTopicSnapshotCacheCopiesAndExpires(t *testing.T) {
	const id = 1_000_001
	useSnapshotIDs(t, id)

	replies := []api.ReplyInfo{{ID: 1, Content: "first"}}
	storeTopicSnapshot(id, &api.TopicInfo{ID: id, Title: "topic"}, replies, 3)
	// The caller's slice is the window's and grows with later pages; the
	// snapshot must not follow it.
	replies[0].Content = "changed"

	snap, ok := loadTopicSnapshot(id)
	if !ok {
		t.Fatal("snapshot should be cached")
	}
	if snap.topic.ID != id || snap.pages != 3 {
		t.Errorf("snapshot = topic %d, pages %d; want %d, 3",
			snap.topic.ID, snap.pages, id)
	}
	if len(snap.replies) != 1 || snap.replies[0].Content != "first" {
		t.Errorf("snapshot replies = %+v, want the copy made at store time", snap.replies)
	}

	snap.fetched = time.Now().Add(-topicSnapshotTTL - time.Second)
	if _, ok := loadTopicSnapshot(id); ok {
		t.Error("snapshot past the TTL should be dropped")
	}
}

// TestTopicSnapshotCacheEvictsOldest keeps the cache bounded: storing one
// more topic than it holds drops the least recently used one.
func TestTopicSnapshotCacheEvictsOldest(t *testing.T) {
	const base = 1_000_100
	ids := make([]int, 0, maxTopicSnapshots+1)
	for i := 0; i <= maxTopicSnapshots; i++ {
		ids = append(ids, base+i)
	}
	useSnapshotIDs(t, ids...)

	for _, id := range ids {
		storeTopicSnapshot(id, &api.TopicInfo{ID: id}, nil, 1)
	}

	if _, ok := loadTopicSnapshot(ids[0]); ok {
		t.Error("oldest snapshot should have been evicted")
	}
	if _, ok := loadTopicSnapshot(ids[len(ids)-1]); !ok {
		t.Error("newest snapshot should still be cached")
	}
}
