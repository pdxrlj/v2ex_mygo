package components

import (
	"mygo_demo/internal/database/repo"
)

// historyMatchCache keeps the filtered history rows between frames. Only the
// UI thread builds panels, so these fields need no lock beyond the snapshot
// generation under which they were computed.
type historyMatchCache struct {
	valid bool
	gen   int
	query string
	items []repo.HistoryTopic
}

// historySnapshot returns the cached browsing history and the generation it
// belongs to, loading it once and again after invalidateHistoryCache. The
// returned slice is never mutated, so callers may hold it while another
// frame asks for the snapshot.
func (v *View) historySnapshot() ([]repo.HistoryTopic, int) {
	v.historyCacheMu.Lock()
	defer v.historyCacheMu.Unlock()

	if !v.historyLoaded {
		v.historyLoaded = true
		if v.HistoryRepo != nil {
			if items, err := v.HistoryRepo.List(0); err == nil {
				v.historyItems = items
			} else {
				v.historyItems = nil
			}
		}
		v.historyGen++
	}
	return v.historyItems, v.historyGen
}

// invalidateHistoryCache drops the cached history so the next frame reads the
// table again; called after a visit, removal, clear or poster update.
func (v *View) invalidateHistoryCache() {
	v.historyCacheMu.Lock()
	v.historyLoaded = false
	v.historyItems = nil
	v.historyGen++
	v.historyCacheMu.Unlock()
}

// historyCount returns how many visits the cache holds.
func (v *View) historyCount() int {
	items, _ := v.historySnapshot()
	return len(items)
}

// historyFiltered returns the history rows matching the current title query,
// reusing the previous result while neither the rows nor the query changed.
func (v *View) historyFiltered(items []repo.HistoryTopic, gen int) []repo.HistoryTopic {
	if v.historyMatch.valid && v.historyMatch.gen == gen && v.historyMatch.query == v.historyQuery {
		return v.historyMatch.items
	}
	matched := filterHistoryByTitle(items, v.historyQuery)
	v.historyMatch = historyMatchCache{
		valid: true,
		gen:   gen,
		query: v.historyQuery,
		items: matched,
	}
	return matched
}

// subscriptionSnapshot returns the cached subscription list and unread
// notification count, loading them once and again after
// invalidateSubscriptionCache. The returned slice is never mutated.
func (v *View) subscriptionSnapshot() ([]repo.Subscription, int) {
	v.subCacheMu.Lock()
	defer v.subCacheMu.Unlock()

	if !v.subCacheLoaded {
		v.subCacheLoaded = true
		v.subCacheItems = nil
		v.subCacheUnread = 0
		if v.SubscriptionsRepo != nil {
			if items, err := v.SubscriptionsRepo.List(); err == nil {
				v.subCacheItems = items
			}
			if n, err := v.SubscriptionsRepo.UnreadNotificationCount(); err == nil {
				v.subCacheUnread = n
			}
		}
	}
	return v.subCacheItems, v.subCacheUnread
}

// invalidateSubscriptionCache drops the cached subscriptions and unread count
// so the next frame asks the repository again.
func (v *View) invalidateSubscriptionCache() {
	v.subCacheMu.Lock()
	v.subCacheLoaded = false
	v.subCacheItems = nil
	v.subCacheUnread = 0
	v.subCacheMu.Unlock()
}

// subscriptionCount returns how many topics are followed.
func (v *View) subscriptionCount() int {
	items, _ := v.subscriptionSnapshot()
	return len(items)
}

// subscriptionState reports whether the topic is currently followed, reading
// the cached list instead of querying the table every frame.
func (v *View) subscriptionState(topicID int) bool {
	items, _ := v.subscriptionSnapshot()
	for _, sub := range items {
		if sub.TopicID == topicID {
			return true
		}
	}
	return false
}
