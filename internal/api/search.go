package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
)

// searchURL is sov2ex, a third-party index of V2EX topics. The site's own API
// 2.0 has no search endpoint at all, so topic search reads this index; it is
// the same index the site's web search box uses.
const searchURL = "https://www.sov2ex.com/api/search"

// SearchPageSize is how many topics one search page asks for. The endpoint
// serves up to 50 and answers 400 past that.
const SearchPageSize = 20

// SearchMaxResults caps how deep the search pages, so a large total cannot
// lead the panel somewhere the index will not follow: it serves 100 pages of
// its own at most.
const SearchMaxResults = 500

// SearchSort orders topic search results.
type SearchSort string

const (
	// SearchByRelevance puts the best matches first, the index's default.
	SearchByRelevance SearchSort = "sumup"
	// SearchByNewest puts the newest topics first.
	SearchByNewest SearchSort = "created"
)

// Search reads the V2EX topic index. The index is public, so no token
// applies; the app's proxy is the only setting it needs.
type Search struct {
	// URL is the search endpoint, which tests point at a local server.
	URL string
	// Client carries the timeout and the proxy.
	Client *resty.Client
}

// NewSearch returns a search client. An empty proxy connects directly.
func NewSearch(proxy string) *Search {
	return &Search{URL: searchURL, Client: sharedSearchClient(proxy)}
}

// searchClients keeps one HTTP client (and its connection pool) per proxy
// setting, so repeated searches reuse connections instead of opening a new
// transport for each request.
var searchClients = struct {
	sync.Mutex
	byProxy map[string]*resty.Client
}{byProxy: map[string]*resty.Client{}}

func sharedSearchClient(proxy string) *resty.Client {
	searchClients.Lock()
	defer searchClients.Unlock()
	if client, ok := searchClients.byProxy[proxy]; ok {
		return client
	}
	client := resty.New().SetTimeout(12 * time.Second)
	if proxy != "" {
		client = client.SetProxy(proxy)
	}
	searchClients.byProxy[proxy] = client
	return client
}

// SearchTopic is one topic as the index stores it.
type SearchTopic struct {
	ID      int    `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Node    int    `json:"node"`
	Member  string `json:"member"`
	Replies int    `json:"replies"`
	Created string `json:"created"`
}

// SearchHit is one result: the topic and the fragments that matched in it.
type SearchHit struct {
	Source     SearchTopic         `json:"_source"`
	Highlights map[string][]string `json:"highlight"`
}

// SearchResult is one page of results, with how many topics match in all.
type SearchResult struct {
	Total int         `json:"total"`
	Hits  []SearchHit `json:"hits"`
}

// Topic returns the hit as the topic window opens it: the index carries the
// id, title, author, node and reply count, while the body and the replies
// come from the API when the window loads. The title keeps the index's
// <em> markup, which the panel highlights; the window strips it.
func (h SearchHit) Topic() TopicInfo {
	topic := TopicInfo{
		ID:      h.Source.ID,
		Title:   h.Source.Title,
		Replies: h.Source.Replies,
		Created: parseSearchTime(h.Source.Created),
		URL:     fmt.Sprintf("%s/t/%d", siteURL, h.Source.ID),
	}
	if h.Source.Member != "" {
		topic.Member = &MemberInfo{Username: h.Source.Member}
	}
	if h.Source.Node != 0 {
		topic.Node = &NodeInfo{ID: h.Source.Node}
	}
	return topic
}

// Highlight returns the first fragment the index highlighted for key, as
// markup with the matched words in <em>. A key the match did not reach has
// none.
func (h SearchHit) Highlight(key string) string {
	if fragments := h.Highlights[key]; len(fragments) > 0 {
		return fragments[0]
	}
	return ""
}

// Topics searches the index for query, one page at a time, ordered by sort.
// A node name, when not empty, limits the results to that node. An empty
// query returns an empty page rather than asking the index for everything.
func (s *Search) Topics(query string, page int, sort SearchSort, node string) (*SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return &SearchResult{}, nil
	}
	if page < 1 {
		page = 1
	}
	if sort != SearchByNewest {
		sort = SearchByRelevance
	}

	params := map[string]string{
		"q":    query,
		"from": strconv.Itoa((page - 1) * SearchPageSize),
		"size": strconv.Itoa(SearchPageSize),
		"sort": string(sort),
	}
	if sort == SearchByNewest {
		// The endpoint orders newest first at 0, oldest first at 1.
		params["order"] = "0"
	}
	if node != "" {
		params["node"] = node
	}

	endpoint := s.URL
	if endpoint == "" {
		endpoint = searchURL
	}

	var result SearchResult
	client := s.Client
	if client == nil {
		client = sharedSearchClient("")
	}
	resp, err := client.R().SetQueryParams(params).SetResult(&result).Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("search topics: %w", err)
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, fmt.Errorf("search topics: %s", searchFailure(resp.StatusCode(), resp.Body()))
	}
	return &result, nil
}

// searchFailure explains a refused search, preferring the endpoint's own
// message ("invalid sort") over the bare status.
func searchFailure(status int, body []byte) string {
	var payload struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &payload); err == nil && payload.Message != "" {
		return fmt.Sprintf("HTTP %d: %s", status, payload.Message)
	}
	return fmt.Sprintf("HTTP %d", status)
}

// parseSearchTime reads the index's created stamp, which is UTC without a
// zone. An unreadable stamp leaves zero, which the row shows as unknown.
func parseSearchTime(s string) int64 {
	for _, layout := range []string{"2006-01-02T15:04:05", time.RFC3339} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.Unix()
		}
	}
	return 0
}
