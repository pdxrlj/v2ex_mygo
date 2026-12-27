package components

import (
	"fmt"
	"html"
	"strings"
	"sync"
	"time"

	"mygo_demo/internal/api"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// topicSearchDelay is how long typing pauses before the topic index is
// asked, so a word is searched once instead of once per keystroke.
const topicSearchDelay = 320 * time.Millisecond

// searchRow is one result the panel lists: the topic, its title and its
// matching passage as the index marked them up, and where that passage
// came from when it was not the body.
type searchRow struct {
	topic   api.TopicInfo
	title   string
	snippet string
	where   string // 附言 or 回复, empty for the body
}

// topicSearchState is the newest topic search: the query it answers, its
// rows, and what the panel draws while it is on its way.
type topicSearchState struct {
	// mu guards everything below: a search lands on a background
	// goroutine while the frame reads the rows.
	mu sync.Mutex

	// query is the text the rows answer, which lags behind the input
	// while a newer search is still loading.
	query string
	sort  api.SearchSort
	rows  []searchRow
	total int
	page  int
	// loading marks a request in flight; more marks one that appends to
	// the rows shown instead of replacing them.
	loading bool
	more    bool
	err     string
	// errMore marks that the error belongs to a page after the first, so
	// the rows of the last page stand and the tail offers a retry.
	errMore bool
	// generation invalidates an answer that arrives after a newer search
	// started, so stale rows never replace fresh ones.
	generation int
}

// topicSearchView is what the panel draws, copied under the lock so a
// background search can replace the rows without racing the frame.
type topicSearchView struct {
	query   string
	sort    api.SearchSort
	rows    []searchRow
	total   int
	page    int
	loading bool
	more    bool
	err     string
	errMore bool
}

// snapshot copies the search state for the frame to draw.
func (s *topicSearchState) snapshot() topicSearchView {
	s.mu.Lock()
	defer s.mu.Unlock()

	return topicSearchView{
		query:   s.query,
		sort:    s.sort,
		rows:    append([]searchRow(nil), s.rows...),
		total:   s.total,
		page:    s.page,
		loading: s.loading,
		more:    s.more,
		err:     s.err,
		errMore: s.errMore,
	}
}

// busy reports whether a search is in flight, which the window's loading
// bar shows.
func (s *topicSearchState) busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loading
}

// totals returns what the box shows without the rows themselves, which the
// frame would otherwise copy just to count them.
func (s *topicSearchState) totals() (total int, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.total, len(s.rows)
}

// topicMode reports whether the search box searches topics rather than
// nodes.
func (v *View) topicMode() bool {
	return v.SearchMode == searchTopics
}

// searchChanged runs after a keystroke in the search box. The node filter is
// local and answers at once; a topic search waits for the typing to pause,
// so a word costs one request rather than one per letter.
func (v *View) searchChanged() {
	if !v.topicMode() {
		v.invalidate()
		return
	}

	query := strings.TrimSpace(v.TopicQuery)
	if query == "" {
		v.stopSearchTimer()
		v.resetTopicSearch()
		return
	}

	// The timer runs off the frame, so it keeps its own copies of what it
	// searches: reading the view from there would race the interface.
	sort, proxy := v.TopicSort, v.ProxyURL
	v.stopSearchTimer()
	v.searchMu.Lock()
	v.searchTimer = time.AfterFunc(topicSearchDelay, func() {
		v.searchMu.Lock()
		v.searchTimer = nil
		v.searchMu.Unlock()
		v.searchTopics(query, 1, sort, proxy)
	})
	v.searchMu.Unlock()
	v.invalidate()
}

// submitSearch runs the topic search at once, as Enter does, instead of
// waiting out the pause that typing sets.
func (v *View) submitSearch() {
	if !v.topicMode() {
		v.invalidate()
		return
	}
	v.stopSearchTimer()

	query := strings.TrimSpace(v.TopicQuery)
	if query == "" {
		v.resetTopicSearch()
		return
	}
	v.searchTopics(query, 1, v.TopicSort, v.ProxyURL)
}

// stopSearchTimer cancels a pending debounced search, if one waits.
func (v *View) stopSearchTimer() {
	v.searchMu.Lock()
	if v.searchTimer != nil {
		v.searchTimer.Stop()
		v.searchTimer = nil
	}
	v.searchMu.Unlock()
}

// setSearchMode switches what the box searches. Each mode keeps its own
// text, so a node filter does not turn into a topic search or the reverse.
func (v *View) setSearchMode(mode int) {
	if v.SearchMode == mode {
		return
	}
	v.SearchMode = mode
	v.stopSearchTimer()

	if mode == searchTopics {
		if query := strings.TrimSpace(v.TopicQuery); query != "" {
			v.searchTopics(query, 1, v.TopicSort, v.ProxyURL)
		}
	}
	v.invalidate()
}

// searchTopics asks the index for one page of query's results in the
// background. Page 1 replaces the rows; later pages append to them.
func (v *View) searchTopics(query string, page int, sort api.SearchSort, proxy string) {
	state := &v.topicSearch

	state.mu.Lock()
	state.generation++
	gen := state.generation
	state.loading = true
	state.more = page > 1
	state.err = ""
	state.sort = sort
	state.mu.Unlock()
	v.invalidate()

	go func() {
		result, err := api.NewSearch(proxy).Topics(query, page, sort, "")

		state.mu.Lock()
		if gen != state.generation {
			// A newer search started while this one ran; its answer is
			// the one the panel shows.
			state.mu.Unlock()
			return
		}
		state.loading = false
		state.more = false
		if err != nil {
			state.err = "搜索失败，请检查网络或代理设置"
			state.errMore = page > 1
			state.mu.Unlock()
			v.invalidate()
			return
		}

		rows := make([]searchRow, 0, len(result.Hits))
		for _, hit := range result.Hits {
			rows = append(rows, searchRowFrom(hit))
		}
		if page == 1 {
			state.rows = rows
		} else {
			state.rows = appendSearchRows(state.rows, rows)
		}
		state.query = strings.TrimSpace(query)
		state.total = result.Total
		state.page = page
		state.err = ""
		state.errMore = false
		state.mu.Unlock()
		v.invalidate()
	}()
}

// resetTopicSearch drops the topic results, as clearing the box does.
func (v *View) resetTopicSearch() {
	state := &v.topicSearch
	state.mu.Lock()
	state.generation++
	state.query = ""
	state.rows = nil
	state.total = 0
	state.page = 0
	state.loading = false
	state.more = false
	state.err = ""
	state.errMore = false
	state.mu.Unlock()
	v.invalidate()
}

// loadMoreTopicSearch asks for the page after the rows shown, unless the
// index has nothing further, a request already runs, or the cap is reached.
func (v *View) loadMoreTopicSearch() {
	view := v.topicSearch.snapshot()
	if view.loading || view.query == "" || !topicSearchHasMore(view) {
		return
	}
	v.searchTopics(view.query, view.page+1, view.sort, v.ProxyURL)
}

// topicSearchHasMore reports whether the index holds rows beyond those the
// panel shows, within the depth the index still serves.
func topicSearchHasMore(view topicSearchView) bool {
	return len(view.rows) < view.total && len(view.rows) < api.SearchMaxResults
}

// searchRowFrom turns a hit into the row the panel draws: the title as the
// index marked it up, and the passage that matched, named when it was a
// supplement or a reply rather than the body.
func searchRowFrom(hit api.SearchHit) searchRow {
	row := searchRow{topic: hit.Topic(), title: hit.Highlight("title")}
	if row.title == "" {
		row.title = html.EscapeString(hit.Source.Title)
	}

	for _, passage := range []struct{ key, where string }{
		{"content", ""},
		{"postscript_list.content", "附言"},
		{"reply_list.content", "回复"},
	} {
		if fragment := hit.Highlight(passage.key); fragment != "" {
			row.snippet, row.where = fragment, passage.where
			break
		}
	}
	if row.snippet == "" {
		// Nothing highlighted, as a query that matched the title alone:
		// the body still says what the topic is about, cut short.
		row.snippet = html.EscapeString(clipText(hit.Source.Content, 110))
	}
	return row
}

// appendSearchRows appends the rows of a page whose topics are not shown
// yet. Paging by offset repeats a topic when one is posted while the reader
// pages, and a duplicate key would be a duplicate row.
func appendSearchRows(shown []searchRow, page []searchRow) []searchRow {
	if len(page) == 0 {
		return shown
	}
	seen := make(map[int]struct{}, len(shown)+len(page))
	for _, row := range shown {
		seen[row.topic.ID] = struct{}{}
	}
	for _, row := range page {
		if _, dup := seen[row.topic.ID]; dup {
			continue
		}
		seen[row.topic.ID] = struct{}{}
		shown = append(shown, row)
	}
	return shown
}

// clipText cuts s to at most n runes, ending with an ellipsis when it was
// longer, and collapses the whitespace a body is full of.
func clipText(s string, n int) string {
	runes := []rune(strings.Join(strings.Fields(s), " "))
	if len(runes) <= n {
		return string(runes)
	}
	return string(runes[:n]) + "…"
}

// nodeNameByID returns the name of the node with that id, as the search
// rows show it. The index carries node ids only; the listing, built once it
// arrives, maps them.
func (v *View) nodeNameByID(id int) string {
	v.nodesMu.Lock()
	defer v.nodesMu.Unlock()

	if v.nodeNames == nil {
		if len(v.allNodes) == 0 {
			return ""
		}
		v.nodeNames = make(map[int]string, len(v.allNodes))
		for _, node := range v.allNodes {
			v.nodeNames[node.ID] = node.Name
		}
	}
	return v.nodeNames[id]
}

// searchArea draws the search box and what hangs off it: under the box, the
// node filters, or the count of topics that match.
func (v *View) searchArea(c *ui.Context) {
	t := c.Theme()

	ui.Column(c).FillWidth().Padding(14, nodeListGutter, 14, nodeListInset).Gap(9).Children(func() {
		v.searchBox(c)

		if v.topicMode() {
			if total, _ := v.topicSearch.totals(); total > 0 {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "共 "+formatNumber(total)+" 条").
						FontSize(10.5).
						TextColor(t.TextMuted.Alpha(0.9))
				})
			}
			return
		}
		v.nodeFilterRow(c)
	})
}

// searchBox draws the box as one piece: the switch between searching nodes
// and topics sits at its left edge, a hairline divides it from the field,
// and the field keeps the magnifier and the clear button of its own. The
// border turns accent while the field holds the focus.
func (v *View) searchBox(c *ui.Context) {
	t := c.Theme()

	query := &v.Query
	placeholder := "搜索节点…"
	if v.topicMode() {
		query = &v.TopicQuery
		placeholder = "搜索主题…"
	}

	box := ui.Row(c).FillWidth().Height(38).
		AlignItems(ui.Center).Gap(6).Padding(3, 4).
		Radius(10).Background(t.Background)

	var field ui.Element
	box.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(2).Shrink(0).Children(func() {
			v.searchModeChip(c, "节点", icons.Nodes, searchNodes)
			v.searchModeChip(c, "主题", icons.Topics, searchTopics)
		})

		ui.Box(c).Width(1).Height(16).Shrink(0).Background(t.Border.Alpha(0.45))

		field = ui.SearchField(c, query).
			Placeholder(placeholder).
			PlaceholderColor(t.TextMuted.Alpha(0.85)).
			FontSize(12.5).
			Height(30).
			Padding(0, 3).
			Radius(8).
			BorderWidth(0, 0, 0, 0).
			Background(t.Background).
			Grow(1).
			Label("搜索")
	})

	if box.FocusWithin() {
		box = box.Border(1, t.Accent)
	} else {
		box = box.Border(1, t.Border.Alpha(0.5))
	}

	if field.Submitted() {
		v.submitSearch()
	} else if field.Changed() {
		v.searchChanged()
	}
}

// searchModeChip draws one of the two switches inside the box's left edge:
// the search it picks is tinted with the accent, the other stays quiet until
// hovered.
func (v *View) searchModeChip(c *ui.Context, label string, icon *ui.SVG, mode int) {
	t := c.Theme()
	selected := v.SearchMode == mode

	chip := ui.ButtonBase(c).Label(label+"搜索").
		Padding(3, 6).
		Radius(6).
		Gap(4).
		Height(24).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	if selected {
		chip = chip.Background(t.Accent.Alpha(0.16)).Border(1, t.Accent.Alpha(0.34))
	} else if chip.Hovered() {
		chip = chip.Background(t.Surface)
	}

	chip.Children(func() {
		color, weight := t.TextMuted.Alpha(0.85), 500
		if selected {
			color, weight = t.Accent, 600
		}
		ui.Icon(c, icon).FontSize(11).TextColor(color)
		ui.Text(c, label).FontSize(10.5).FontWeight(weight).TextColor(color)
	}).OnClick(func() {
		v.setSearchMode(mode)
	})
}

// nodeFilterRow draws the node list's filters: every node, the favorites, and
// the order its rows follow.
func (v *View) nodeFilterRow(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		v.filterButton(c, "全部 ("+formatNumber(v.nodeTotal())+")", 0)
		v.filterButton(c, "已收藏 "+formatNumber(v.favoritesCount()), 1)
		ui.Spacer(c)
		ui.ButtonBase(c).Label("排序").
			Padding(4, 8).
			Radius(6).
			Border(1, t.Border.Alpha(0.4)).
			Children(func() {
				ui.Text(c, "主题数").FontSize(11).TextColor(t.TextMuted)
				ui.Text(c, " ▾").FontSize(10).TextColor(t.TextMuted)
			}).
			OnClick(func() {
				c.Toast("排序方式：主题数从多到少")
			})
	})
}

// topicSearchPanel draws the topic search under the box: its results, or
// what stands in for them while they load, fail or are empty.
func (v *View) topicSearchPanel(c *ui.Context) {
	t := c.Theme()
	found := v.topicSearch.snapshot()

	if strings.TrimSpace(v.TopicQuery) == "" {
		v.topicSearchHint(c)
		return
	}

	switch {
	case found.err != "" && len(found.rows) == 0:
		v.topicSearchFailure(c, found.err)
		return
	case len(found.rows) == 0 && found.loading:
		ui.Column(c).FillWidth().Grow(1).Padding(24).Center().Gap(10).Children(func() {
			ui.Spinner(c).Label("正在搜索主题")
			ui.Text(c, "正在搜索全站主题…").FontSize(12).TextColor(t.TextMuted)
		})
		return
	case len(found.rows) == 0:
		ui.Column(c).FillWidth().Grow(1).Padding(24).Center().Gap(8).Children(func() {
			ui.Icon(c, icons.Topics).FontSize(26).TextColor(t.TextMuted.Alpha(0.75))
			ui.Text(c, "没有匹配的主题").FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, "换个关键词试试").FontSize(11).TextColor(t.TextMuted.Alpha(0.8))
		})
		return
	}

	v.topicSearchSort(c)

	// A first-page search that failed keeps the rows of the last one, so
	// the switch looked inert: say so above them and offer the retry.
	if found.err != "" && !found.errMore {
		v.topicSearchStaleError(c, found)
	}

	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(0, 8, 12, 8).Gap(2).Children(func() {
			for _, row := range found.rows {
				v.topicSearchRow(c, row)
			}

			switch {
			case found.more:
				ui.Row(c).FillWidth().Padding(8).Center().Children(func() {
					ui.Spinner(c).Label("正在加载更多").Size(15, 15)
				})
			case found.errMore:
				// The rows of the last page stand while the next one
				// failed, so the failure shows at the tail.
				ui.ButtonBase(c).Label("重试加载更多").
					FillWidth().
					Padding(6, 10).
					Radius(8).
					Border(1, t.Border.Alpha(0.3)).
					Children(func() {
						ui.Text(c, "加载更多失败，点击重试").
							FontSize(11).
							TextColor(t.Danger)
					}).
					OnClick(func() {
						v.loadMoreTopicSearch()
					})
			case topicSearchHasMore(found):
				v.topicSearchMore(c, found)
			case found.loading:
				ui.Row(c).FillWidth().Padding(8).Center().Children(func() {
					ui.Spinner(c).Label("正在刷新结果").Size(14, 14)
				})
			}
		})
	})
}

// topicSearchSort draws the order switch of the results, which searches
// again from the first page when it changes.
func (v *View) topicSearchSort(c *ui.Context) {
	t := c.Theme()
	found := v.topicSearch.snapshot()

	ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(2, 12).Gap(6).Children(func() {
		for _, option := range []struct {
			label string
			sort  api.SearchSort
		}{
			{"相关优先", api.SearchByRelevance},
			{"最新发布", api.SearchByNewest},
		} {
			selected := found.sort == option.sort
			color, weight := t.TextMuted.Alpha(0.9), 500
			if selected {
				color, weight = t.Accent, 600
			}

			chip := ui.ButtonBase(c).Label("按"+option.label+"排序").
				Padding(2, 6).
				Radius(5).
				Cursor(ui.CursorPointer)
			if selected {
				chip = chip.Background(t.Accent.Alpha(0.1))
			}
			chip.Children(func() {
				ui.Text(c, option.label).FontSize(10).FontWeight(weight).TextColor(color)
			}).OnClick(func() {
				if v.TopicSort == option.sort {
					return
				}
				v.TopicSort = option.sort
				v.stopSearchTimer()
				if query := strings.TrimSpace(v.TopicQuery); query != "" {
					v.searchTopics(query, 1, option.sort, v.ProxyURL)
				}
			})
		}

		if found.loading {
			ui.Spacer(c)
			ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
				ui.Spinner(c).Label("正在按新顺序搜索").Size(11, 11)
				ui.Text(c, "搜索中…").FontSize(10).TextColor(t.TextMuted)
			})
		}
	})
}

// topicSearchStaleError sits under the order switch when a first-page search
// failed while older rows still show: without it the switch looks inert.
func (v *View) topicSearchStaleError(c *ui.Context, found topicSearchView) {
	t := c.Theme()

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).
		Padding(5, 12).
		Background(t.Danger.Alpha(0.08)).
		Children(func() {
			ui.Icon(c, icons.Info).FontSize(12).TextColor(t.Danger)
			ui.Text(c, "搜索失败，下面仍是上一次的结果。").
				FontSize(11).TextColor(t.Danger).Grow(1).MaxLines(2)

			retry := ui.ButtonBase(c).Label("重试搜索").
				Padding(3, 8).
				Radius(5).
				Border(1, t.Danger.Alpha(0.35)).
				Cursor(ui.CursorPointer)
			if retry.Hovered() {
				retry.Background(t.Danger.Alpha(0.12))
			}
			retry.Children(func() {
				ui.Text(c, "重试").FontSize(11).TextColor(t.Danger)
			})
			retry.OnClick(func() {
				v.searchTopics(found.query, 1, found.sort, v.ProxyURL)
			})
		})
}

// topicSearchRow draws one result: the node and author it came from, its
// title with the matched words marked, and the passage that matched.
func (v *View) topicSearchRow(c *ui.Context, row searchRow) {
	t := c.Theme()

	nodeName := ""
	if row.topic.Node != nil {
		nodeName = v.nodeNameByID(row.topic.Node.ID)
	}
	meta := timeAgo(row.topic.Created)
	if row.topic.Member != nil && row.topic.Member.Username != "" {
		meta = row.topic.Member.Username + " · " + meta
	}

	item := ui.ButtonBase(c).FillWidth().
		Padding(9, 8).
		Radius(8).
		AlignItems(ui.Start).
		Cursor(ui.CursorPointer)
	if item.Hovered() {
		item = item.Background(t.Accent.Alpha(0.06))
	}
	if v.topicVisited(row.topic.ID) {
		item = item.Opacity(readTopicOpacity)
	}

	item.Children(func() {
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				if nodeName != "" {
					ui.Box(c).Padding(1, 6).Radius(999).
						Background(t.Accent.Alpha(0.1)).
						Children(func() {
							ui.Text(c, nodeName).FontSize(9.5).TextColor(t.Accent)
						})
				}
				ui.Text(c, meta).FontSize(10).TextColor(t.TextMuted).SingleLine()
				ui.Spacer(c)
				ui.Text(c, fmt.Sprintf("%d 回复", row.topic.Replies)).
					FontSize(9.5).
					TextColor(t.TextMuted.Alpha(0.9))
			})

			if spans := markupSpans(row.title, t.Text, t.Accent, 13, 600); len(spans) > 0 {
				ui.RichText(c, spans...).MaxLines(2)
			}

			if row.snippet == "" {
				return
			}
			spans := markupSpans(row.snippet, t.TextMuted, t.Accent, 11, 400)
			if row.where != "" {
				label := ui.Span{Text: row.where + "：", Size: 11, Color: t.TextMuted.Alpha(0.85)}
				spans = append([]ui.Span{label}, spans...)
			}
			if len(spans) > 0 {
				ui.RichText(c, spans...).MaxLines(2)
			}
		})
	}).OnClick(func() {
		OpenTopicWindow(v, row.topic)
	})
}

// topicSearchHint fills the panel before anything is typed, so the mode
// explains itself instead of showing an empty list.
func (v *View) topicSearchHint(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().Grow(1).Padding(24).Center().Gap(9).Children(func() {
		ui.Box(c).Size(44, 44).Radius(13).
			Background(t.Accent.Alpha(0.1)).
			Center().
			Children(func() {
				ui.Icon(c, icons.Topics).FontSize(21).TextColor(t.Accent)
			})
		ui.Text(c, "搜索全站主题").FontSize(12.5).FontWeight(600).TextColor(t.Text)
		ui.Text(c, "标题、正文、附言和回复都会匹配").
			FontSize(11).
			TextColor(t.TextMuted.Alpha(0.85)).
			TextAlign(ui.Center).
			MaxLines(2)
	})
}

// topicSearchFailure fills the panel when the index could not be asked.
func (v *View) topicSearchFailure(c *ui.Context, message string) {
	t := c.Theme()
	ui.Column(c).FillWidth().Grow(1).Padding(24).Center().Gap(10).Children(func() {
		ui.Icon(c, icons.Info).FontSize(24).TextColor(t.TextMuted)
		ui.Text(c, message).
			FontSize(12).
			TextColor(t.TextMuted).
			TextAlign(ui.Center).
			MaxLines(2)
		ui.ButtonBase(c).Label("重新搜索").
			Padding(5, 12).
			Radius(6).
			Border(1, t.Border.Alpha(0.4)).
			Children(func() {
				ui.Text(c, "重试").FontSize(11).TextColor(t.Text)
			}).
			OnClick(func() {
				v.submitSearch()
			})
	})
}

// topicSearchMore draws the tail of the results: the rest of them, one
// page at a time.
func (v *View) topicSearchMore(c *ui.Context, found topicSearchView) {
	t := c.Theme()

	ui.ButtonBase(c).FillWidth().
		Padding(7, 10).
		Radius(8).
		Border(1, t.Border.Alpha(0.3)).
		Cursor(ui.CursorPointer).
		Children(func() {
			ui.Text(c, fmt.Sprintf("加载更多（还有 %s 条）", formatNumber(found.total-len(found.rows)))).
				FontSize(11).
				TextColor(t.TextMuted)
		}).
		OnClick(func() {
			v.loadMoreTopicSearch()
		})
}

// markupSpans turns the index's <em> markup into spans: the matched words
// in the accent color over a tinted background, the rest in color. The
// spaces around a match survive the split, so a sentence keeps its shape.
func markupSpans(markup string, color, accent ui.Color, size float32, weight int) []ui.Span {
	markup = collapseSpace(html.UnescapeString(markup))
	if strings.TrimSpace(markup) == "" {
		return nil
	}

	plain := ui.Span{Size: size, Weight: weight, Color: color}
	matched := ui.Span{
		Size:       size,
		Weight:     600,
		Color:      accent,
		Background: accent.Alpha(0.14),
		Radius:     3,
		PaddingX:   1,
	}

	spans := make([]ui.Span, 0, 3)
	add := func(style ui.Span, text string) {
		if text = stripTags(text); text == "" {
			return
		}
		style.Text = text
		spans = append(spans, style)
	}

	rest := markup
	for {
		start := strings.Index(rest, "<em>")
		if start < 0 {
			add(plain, rest)
			return spans
		}
		add(plain, rest[:start])
		rest = rest[start+len("<em>"):]

		end := strings.Index(rest, "</em>")
		if end < 0 {
			add(matched, rest)
			return spans
		}
		add(matched, rest[:end])
		rest = rest[end+len("</em>"):]
	}
}

// collapseSpace replaces every run of whitespace with one space, dropping
// those at either end. Tags carry no whitespace, so this reads markup as
// the paragraph it will become.
func collapseSpace(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

// stripTags removes the tags left in a fragment, keeping its text as it
// stands; the index only marks matches, and a body may still carry HTML.
func stripTags(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch {
		case r == '<':
			depth++
		case r == '>':
			if depth > 0 {
				depth--
			}
		case depth == 0:
			b.WriteRune(r)
		}
	}
	return b.String()
}
