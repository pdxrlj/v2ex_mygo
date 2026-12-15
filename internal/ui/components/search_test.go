package components

import (
	"image"
	"strings"
	"testing"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
)

// TestMarkupSpans checks that the index's <em> marks become their own spans,
// with the spaces around them kept so a sentence still reads as one.
func TestMarkupSpans(t *testing.T) {
	spans := markupSpans("<em>Golang</em> 学习路线图 &amp; 笔记", ui.RGBA(0, 0, 0, 1), ui.RGBA(0, 0, 0, 1), 13, 600)
	if len(spans) != 2 {
		t.Fatalf("got %d spans, want 2: %+v", len(spans), spans)
	}
	if spans[0].Text != "Golang" || spans[0].Weight != 600 {
		t.Errorf("first span = %+v, want the matched word in bold", spans[0])
	}
	if spans[1].Text != " 学习路线图 & 笔记" {
		t.Errorf("second span = %q", spans[1].Text)
	}
}

// TestMarkupSpansCollapsesSpace checks that a body's line breaks and runs of
// spaces do not leave the row ragged.
func TestMarkupSpansCollapsesSpace(t *testing.T) {
	spans := markupSpans("第一行\r\n\r\n第二行   又是<em>匹配</em>的词", ui.RGBA(0, 0, 0, 1), ui.RGBA(0, 0, 0, 1), 11, 400)
	if len(spans) != 3 {
		t.Fatalf("got %d spans: %+v", len(spans), spans)
	}
	if spans[0].Text != "第一行 第二行 又是" {
		t.Errorf("lead = %q", spans[0].Text)
	}
	if spans[1].Text != "匹配" || spans[1].Weight != 600 {
		t.Errorf("match = %+v", spans[1])
	}
	if spans[2].Text != "的词" {
		t.Errorf("trailing = %q", spans[2].Text)
	}
}

func TestMarkupSpansStripsTags(t *testing.T) {
	spans := markupSpans(`看过 <a href="https://example.com">这篇文章</a>`, ui.RGBA(0, 0, 0, 1), ui.RGBA(0, 0, 0, 1), 11, 400)
	if len(spans) != 1 {
		t.Fatalf("got %d spans: %+v", len(spans), spans)
	}
	if spans[0].Text != "看过 这篇文章" {
		t.Errorf("text = %q", spans[0].Text)
	}
}

func TestMarkupSpansEmpty(t *testing.T) {
	if spans := markupSpans("   ", ui.RGBA(0, 0, 0, 1), ui.RGBA(0, 0, 0, 1), 11, 400); len(spans) != 0 {
		t.Errorf("got %+v, want none", spans)
	}
}

// TestClipText checks the body excerpt that stands in for a topic the query
// matched only by title.
func TestClipText(t *testing.T) {
	if got := clipText("a\n\nb   c", 20); got != "a b c" {
		t.Errorf("clipText = %q", got)
	}
	long := strings.Repeat("字", 30)
	got := clipText(long, 10)
	if !strings.HasSuffix(got, "…") || len([]rune(got)) != 11 {
		t.Errorf("clipText = %q, want 10 runes and an ellipsis", got)
	}
}

// TestSearchRowFrom checks which passage a row shows, and that a hit the
// index marked up nowhere still gets a readable excerpt.
func TestSearchRowFrom(t *testing.T) {
	hit := api.SearchHit{
		Source: api.SearchTopic{
			ID: 7, Title: "标题", Content: "正文内容\r\n第二行",
			Member: "someone", Replies: 3, Created: "2019-04-24T00:18:46",
		},
		Highlights: map[string][]string{
			"title":              {"<em>标题</em>"},
			"reply_list.content": {"回复里的<em>匹配</em>"},
		},
	}
	row := searchRowFrom(hit)
	if row.title != "<em>标题</em>" {
		t.Errorf("title = %q", row.title)
	}
	if row.snippet != "回复里的<em>匹配</em>" || row.where != "回复" {
		t.Errorf("snippet = %q from %q, want the reply", row.snippet, row.where)
	}
	if row.topic.Member == nil || row.topic.Member.Username != "someone" {
		t.Errorf("author = %+v", row.topic.Member)
	}

	bare := searchRowFrom(api.SearchHit{Source: api.SearchTopic{
		ID: 8, Title: "<b>标题</b>", Content: "正文\r\n内容",
	}})
	if bare.snippet != "正文 内容" {
		t.Errorf("fallback snippet = %q", bare.snippet)
	}
	if bare.title != "&lt;b&gt;标题&lt;/b&gt;" {
		t.Errorf("fallback title = %q, want it escaped", bare.title)
	}
}

// TestAppendSearchRows checks that paging by offset, which repeats a topic
// posted while the reader pages, does not repeat the row.
func TestAppendSearchRows(t *testing.T) {
	shown := []searchRow{{topic: api.TopicInfo{ID: 1}}, {topic: api.TopicInfo{ID: 2}}}
	page := []searchRow{
		{topic: api.TopicInfo{ID: 2}},
		{topic: api.TopicInfo{ID: 3}},
		{topic: api.TopicInfo{ID: 3}},
	}

	got := appendSearchRows(shown, page)
	if len(got) != 3 {
		t.Fatalf("got %d rows, want 3: %+v", len(got), got)
	}
	for i, id := range []int{1, 2, 3} {
		if got[i].topic.ID != id {
			t.Errorf("row %d = %d, want %d", i, got[i].topic.ID, id)
		}
	}
}

// TestTopicSearchHasMore checks when the panel offers the next page.
func TestTopicSearchHasMore(t *testing.T) {
	rows := make([]searchRow, api.SearchPageSize)
	if !topicSearchHasMore(topicSearchView{rows: rows, total: 100}) {
		t.Error("a fuller index should offer more")
	}
	if topicSearchHasMore(topicSearchView{rows: rows, total: api.SearchPageSize}) {
		t.Error("the last page should offer nothing")
	}
	if topicSearchHasMore(topicSearchView{rows: make([]searchRow, api.SearchMaxResults), total: 100000}) {
		t.Error("the cap should end the paging")
	}
}

// TestTopicSearchPanelRenders draws the panel headlessly, so a broken build
// of it fails here instead of in the window: the idle hint, a page of
// results, and the empty answer each lay out without panicking.
func TestTopicSearchPanelRenders(t *testing.T) {
	render := func(view *View) *image.RGBA {
		return ui.Render(func(c *ui.Context) {
			ui.Column(c).Fill().Background(c.Theme().Surface).Children(func() {
				view.topicSearchSort(c)
				view.topicSearchPanel(c)
			})
		}, 270, 600, 1)
	}

	idle := render(&View{})
	if idle == nil || idle.Bounds().Dx() != 270 {
		t.Fatalf("idle panel did not render: %v", idle)
	}

	found := &View{TopicQuery: "golang"}
	found.topicSearch = topicSearchState{
		query: "golang",
		sort:  api.SearchByRelevance,
		total: 120,
		page:  1,
		rows: []searchRow{
			{
				topic:   api.TopicInfo{ID: 1, Title: "Go 话题", Replies: 3},
				title:   "<em>Go</em> 话题",
				snippet: "正文里的<em>go</em>",
			},
			{
				topic:   api.TopicInfo{ID: 2, Title: "只有标题", Replies: 0},
				title:   "只有标题",
				snippet: "附言片段",
				where:   "附言",
			},
		},
	}
	if img := render(found); img == nil {
		t.Fatal("results panel did not render")
	}

	empty := &View{TopicQuery: "zzz"}
	empty.topicSearch.rows = nil
	if img := render(empty); img == nil {
		t.Fatal("empty panel did not render")
	}

	// A first-page failure keeps the rows shown, with a retry under the
	// order switch, so the switch does not look inert.
	stale := &View{TopicQuery: "golang"}
	stale.topicSearch = topicSearchState{
		query: "golang",
		sort:  api.SearchByNewest,
		total: 120,
		page:  1,
		err:   "搜索失败，请检查网络或代理设置",
		rows:  found.topicSearch.rows,
	}
	if img := render(stale); img == nil {
		t.Fatal("stale results with an error did not render")
	}

	// A later page that failed keeps its retry at the tail instead.
	tail := &View{TopicQuery: "golang"}
	tail.topicSearch = topicSearchState{
		query:   "golang",
		sort:    api.SearchByRelevance,
		total:   120,
		page:    2,
		err:     "搜索失败，请检查网络或代理设置",
		errMore: true,
		rows:    found.topicSearch.rows,
	}
	if img := render(tail); img == nil {
		t.Fatal("failed later page did not render")
	}

	// A search in flight says so beside the order switch.
	busy := &View{TopicQuery: "golang"}
	busy.topicSearch = topicSearchState{
		query:   "golang",
		sort:    api.SearchByNewest,
		total:   120,
		page:    1,
		loading: true,
		rows:    found.topicSearch.rows,
	}
	if img := render(busy); img == nil {
		t.Fatal("loading rerun did not render")
	}
}
