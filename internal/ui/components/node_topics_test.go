package components

import (
	"testing"

	"mygo_demo/internal/api"
)

// TestAppendUniqueTopics checks that a page which repeats topics already
// shown, as V2EX's offset paging does when a new topic shifts the list while
// the reader scrolls, adds only the topics not seen yet.
func TestAppendUniqueTopics(t *testing.T) {
	existing := []api.TopicInfo{{ID: 1}, {ID: 2}, {ID: 3}}
	page := []api.TopicInfo{
		{ID: 3, Title: "the last row of the previous page"},
		{ID: 4},
		{ID: 4, Title: "a duplicate inside the page"},
		{ID: 5},
	}

	got := appendUniqueTopics(existing, page)
	want := []int{1, 2, 3, 4, 5}
	if len(got) != len(want) {
		t.Fatalf("got %d topics, want %d: %+v", len(got), len(want), got)
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("topic %d = %d, want %d", i, got[i].ID, id)
		}
	}
}

// TestAppendUniqueTopicsFirstPage checks that duplicates inside a single
// first page are dropped too.
func TestAppendUniqueTopicsFirstPage(t *testing.T) {
	got := appendUniqueTopics(nil, []api.TopicInfo{{ID: 7}, {ID: 7}, {ID: 8}})
	if len(got) != 2 || got[0].ID != 7 || got[1].ID != 8 {
		t.Errorf("topics = %+v, want ids 7 and 8", got)
	}
}
