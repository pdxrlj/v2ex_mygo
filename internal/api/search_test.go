package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-resty/resty/v2"
)

// newTestSearch returns a search client pointed at a local server.
func newTestSearch(t *testing.T, handler http.HandlerFunc) *Search {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &Search{URL: server.URL, Client: resty.New().SetBaseURL(server.URL)}
}

func TestSearchTopics(t *testing.T) {
	var query map[string]string
	search := newTestSearch(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		query = map[string]string{
			"q":    r.Form.Get("q"),
			"from": r.Form.Get("from"),
			"size": r.Form.Get("size"),
			"sort": r.Form.Get("sort"),
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"took": 42,
			"total": 14163,
			"hits": [
				{"_source": {"id": 558107, "title": "GoLang 学习路线图 2019", "node": 772,
					"member": "vsitebon", "replies": 27, "created": "2019-04-24T00:18:46"},
				 "highlight": {"title": ["<em>GoLang</em> 学习路线图 2019"]}}
			]
		}`))
	})

	result, err := search.Topics("golang", 2, SearchByRelevance, "")
	if err != nil {
		t.Fatalf("Topics: %v", err)
	}

	want := map[string]string{"q": "golang", "from": "20", "size": "20", "sort": "sumup"}
	for key, value := range want {
		if query[key] != value {
			t.Errorf("%s = %q, want %q", key, query[key], value)
		}
	}
	if result.Total != 14163 || len(result.Hits) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}

	topic := result.Hits[0].Topic()
	if topic.ID != 558107 || topic.Replies != 27 || topic.Member == nil ||
		topic.Member.Username != "vsitebon" || topic.Node == nil || topic.Node.ID != 772 {
		t.Errorf("unexpected topic: %+v", topic)
	}
	// The index stamps its times in UTC without a zone.
	if got := topic.Created; got != 1556065126 {
		t.Errorf("created = %d, want 1556065126", got)
	}
	if topic.URL != "https://www.v2ex.com/t/558107" {
		t.Errorf("url = %q", topic.URL)
	}
}

func TestSearchTopicsNewest(t *testing.T) {
	var order, sort string
	search := newTestSearch(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		order, sort = r.Form.Get("order"), r.Form.Get("sort")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"total": 0, "hits": []}`))
	})

	if _, err := search.Topics("go", 1, SearchByNewest, ""); err != nil {
		t.Fatalf("Topics: %v", err)
	}
	if sort != "created" || order != "0" {
		t.Errorf("sort=%q order=%q, want created and 0", sort, order)
	}
}

func TestSearchTopicsEmptyQuery(t *testing.T) {
	search := newTestSearch(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("the index was asked for an empty query")
	})

	result, err := search.Topics("   ", 1, SearchByRelevance, "")
	if err != nil {
		t.Fatalf("Topics: %v", err)
	}
	if result.Total != 0 || len(result.Hits) != 0 {
		t.Errorf("unexpected result: %+v", result)
	}
}

func TestSearchTopicsRefused(t *testing.T) {
	search := newTestSearch(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message": "invalid sort"}`))
	})

	_, err := search.Topics("go", 1, SearchByRelevance, "")
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"400", "invalid sort"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

func TestSearchHitHighlight(t *testing.T) {
	hit := SearchHit{Highlights: map[string][]string{
		"title":              {"<em>Go</em>"},
		"reply_list.content": {"never shown"},
	}}
	if got := hit.Highlight("title"); got != "<em>Go</em>" {
		t.Errorf("title highlight = %q", got)
	}
	if got := hit.Highlight("content"); got != "" {
		t.Errorf("missing highlight = %q, want empty", got)
	}
}
