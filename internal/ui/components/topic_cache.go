package components

import (
	"sync"
	"time"

	"mygo_demo/internal/api"
)

const (
	// topicSnapshotFresh is how long a cached topic is shown without asking
	// the network again. A snapshot past it is still shown at once, while a
	// background refresh updates it.
	topicSnapshotFresh = 30 * time.Second
	// topicSnapshotTTL is the longest a cached topic may be shown. Older
	// entries are dropped, so a reopened topic never shows days-old replies.
	topicSnapshotTTL = 5 * time.Minute
	// maxTopicSnapshots bounds the memory the cache holds: each entry keeps
	// one topic and its first page of replies.
	maxTopicSnapshots = 24
)

// topicSnapshot is what the topic window can draw before the network answers:
// the topic, its first page of replies and how many pages there are.
type topicSnapshot struct {
	topic   *api.TopicInfo
	replies []api.ReplyInfo
	pages   int
	fetched time.Time
}

// topicSnapshots caches the first screen of recently opened topics, so
// going back to a topic does not wait for the two API requests again. The
// cached copy is shown immediately and refreshed in the background.
var topicSnapshots = struct {
	sync.Mutex
	entries map[int]*topicSnapshot
	order   []int
}{entries: map[int]*topicSnapshot{}}

// loadTopicSnapshot returns the cached first screen of topic id, if one is
// still fresh enough to show.
func loadTopicSnapshot(id int) (*topicSnapshot, bool) {
	topicSnapshots.Lock()
	defer topicSnapshots.Unlock()

	snap, ok := topicSnapshots.entries[id]
	if !ok {
		return nil, false
	}
	if time.Since(snap.fetched) >= topicSnapshotTTL {
		delete(topicSnapshots.entries, id)
		return nil, false
	}

	touchTopicSnapshot(id)
	return snap, true
}

// storeTopicSnapshot keeps the topic and its first page of replies for a
// later open. replies is copied so the window's own slice can grow with
// further pages without changing the snapshot.
func storeTopicSnapshot(id int, topic *api.TopicInfo, replies []api.ReplyInfo, pages int) {
	if topic == nil {
		return
	}
	if pages < 1 {
		pages = 1
	}

	snap := &topicSnapshot{
		topic:   topic,
		replies: append([]api.ReplyInfo(nil), replies...),
		pages:   pages,
		fetched: time.Now(),
	}

	topicSnapshots.Lock()
	defer topicSnapshots.Unlock()

	removeTopicSnapshotOrder(id)
	topicSnapshots.order = append(topicSnapshots.order, id)
	topicSnapshots.entries[id] = snap

	for len(topicSnapshots.order) > maxTopicSnapshots {
		oldest := topicSnapshots.order[0]
		topicSnapshots.order = topicSnapshots.order[1:]
		delete(topicSnapshots.entries, oldest)
	}
}

// touchTopicSnapshot moves id to the end of the eviction order. The caller
// holds topicSnapshots's lock.
func touchTopicSnapshot(id int) {
	removeTopicSnapshotOrder(id)
	topicSnapshots.order = append(topicSnapshots.order, id)
}

// removeTopicSnapshotOrder drops every occurrence of id from the eviction
// order. The caller holds topicSnapshots's lock.
func removeTopicSnapshotOrder(id int) {
	kept := topicSnapshots.order[:0]
	for _, value := range topicSnapshots.order {
		if value != id {
			kept = append(kept, value)
		}
	}
	topicSnapshots.order = kept
}
