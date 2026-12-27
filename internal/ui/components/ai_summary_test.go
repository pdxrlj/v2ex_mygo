package components

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

func TestBuildAISummaryMessagesIncludesThreadAndStripsPictureURLs(t *testing.T) {
	topic := &api.TopicInfo{
		ID:      42,
		Title:   "求助：如何整理长帖子",
		Content: "正文第一段，先看这里。\n![截图](https://img.example/secret-shot.png)\n裸图片 https://img.example/photo.jpg 结束。\n保留普通链接 https://example.com/read\n",
		Replies: 5,
		Member:  &api.MemberInfo{Username: "alice"},
		Node:    &api.NodeInfo{Name: "go", Title: "Go 编程"},
		Supplements: []api.Supplement{
			{ID: 1, Content: "补充：图片 https://img.example/supp.png 以及补充文字"},
		},
	}
	replies := []api.ReplyInfo{
		{
			ID:      1,
			Content: "@alice 第一页回复 https://img.example/reply.png 保留的回复文字",
			Member:  &api.MemberInfo{Username: "bob"},
		},
		{
			ID:      2,
			Content: "第二条回复",
			Member:  &api.MemberInfo{Username: "carol"},
		},
	}

	messages := buildAISummaryMessages(topic, replies)
	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(messages))
	}
	if messages[0].Role != "system" || !strings.Contains(messages[0].Content, "评论要点") ||
		!strings.Contains(messages[0].Content, "commenters") ||
		!strings.Contains(messages[0].Content, "JSON") {
		t.Fatalf("system message = %+v", messages[0])
	}
	if messages[1].Role != "user" {
		t.Fatalf("user role = %q", messages[1].Role)
	}
	prompt := messages[1].Content
	for _, want := range []string{
		"求助：如何整理长帖子",
		"alice",
		"Go 编程",
		"正文第一段",
		"补充文字",
		"已加载 2 条评论（主题共 5 条回复）",
		"@bob",
		"保留的回复文字",
		"@carol",
		"第二条回复",
		"[图片]",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q:\n%s", want, prompt)
		}
	}
	for _, unwanted := range []string{
		"img.example",
		"secret-shot.png",
		"photo.jpg",
		"supp.png",
		"reply.png",
	} {
		if strings.Contains(prompt, unwanted) {
			t.Errorf("prompt still contains picture URL part %q:\n%s", unwanted, prompt)
		}
	}
}

func TestBuildAISummaryMessagesHandlesNoReplies(t *testing.T) {
	topic := &api.TopicInfo{
		ID:      7,
		Title:   "一个还没有回复的主题",
		Content: "这里只有主题正文。",
		Member:  &api.MemberInfo{Username: "alice"},
	}
	messages := buildAISummaryMessages(topic, nil)
	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(messages))
	}
	prompt := messages[1].Content
	if !strings.Contains(prompt, "当前没有已加载的评论") {
		t.Fatalf("empty-replies prompt does not state that no comments are loaded:\n%s", prompt)
	}
	if !strings.Contains(prompt, "不要虚构") {
		t.Fatalf("empty-replies prompt does not forbid inventing comments:\n%s", prompt)
	}
	if !strings.Contains(prompt, "这里只有主题正文") {
		t.Fatalf("prompt missing the topic body:\n%s", prompt)
	}
}

func TestBuildAISummaryMessagesBoundsLength(t *testing.T) {
	topic := &api.TopicInfo{
		ID:      9,
		Title:   strings.Repeat("标", 100),
		Content: strings.Repeat("长", 9000),
		Replies: 100,
		Member:  &api.MemberInfo{Username: "alice"},
	}
	replies := make([]api.ReplyInfo, 0, 100)
	for i := 0; i < 100; i++ {
		replies = append(replies, api.ReplyInfo{
			ID:      i + 1,
			Content: strings.Repeat("评", 900),
			Member:  &api.MemberInfo{Username: "bob"},
		})
	}
	messages := buildAISummaryMessages(topic, replies)
	prompt := messages[1].Content
	if got := utf8.RuneCountInString(prompt); got > aiSummaryPromptLimit {
		t.Fatalf("prompt is %d runes, limit is %d", got, aiSummaryPromptLimit)
	}
	if !strings.Contains(prompt, "…（已截断）") {
		t.Fatalf("long prompt was not marked as truncated:\n%.300s", prompt)
	}
	if !strings.Contains(prompt, "评论因篇幅限制未包含") &&
		!strings.Contains(prompt, "评论数量") &&
		!strings.Contains(prompt, "其余") {
		t.Fatalf("omitted replies were not reported:\n%.300s", prompt)
	}
}

func TestAISummaryCleanTextStripsHTMLAndMedia(t *testing.T) {
	raw := "<p>开头</p><img src=\"https://img.example/a.png\"><br>正文 ![alt](https://img.example/b.png) 和 [站点](https://example.com/page) 结束"
	got := aiSummaryCleanText(raw, 500)
	for _, unwanted := range []string{"<p>", "<img", "img.example", "https://example.com/page"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("cleaned text contains %q: %q", unwanted, got)
		}
	}
	for _, want := range []string{"开头", "[图片]", "正文", "站点", "结束"} {
		if !strings.Contains(got, want) {
			t.Errorf("cleaned text missing %q: %q", want, got)
		}
	}
}

func TestAISummaryUnconfiguredShowsSettingsHint(t *testing.T) {
	tw := &TopicWindow{
		owner: &View{},
		topic: &api.TopicInfo{ID: 1, Title: "未配置 AI 的帖子", Content: "正文"},
	}
	tw.openAISummary()
	if !tw.aiOpen {
		t.Fatal("openAISummary did not open the dialog")
	}
	if tw.aiLoading {
		t.Fatal("unconfigured summary should not be loading")
	}
	if !strings.Contains(tw.aiErr, "系统设置") || !strings.Contains(tw.aiErr, "AI 模型") {
		t.Fatalf("unconfigured error = %q", tw.aiErr)
	}

	tt := ui.NewTester(tw.aiSummaryModal, 800, 600)
	if !tt.HasText("AI 总结") {
		t.Fatalf("dialog texts = %q, want the title", tt.Texts())
	}
	if !tt.HasText("系统设置") {
		t.Fatalf("dialog texts = %q, want a settings hint", tt.Texts())
	}
	if !tt.HasText("重试") || !tt.HasText("关闭") {
		t.Fatalf("dialog texts = %q, want retry and close actions", tt.Texts())
	}

	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	if tw.aiOpen {
		t.Fatal("clicking 关闭 left the dialog open")
	}
}

type capturedChat struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

func TestAISummaryShowsResultAndRegeneratesWithLatestReplies(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []capturedChat
		calls    atomic.Int32
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "unexpected request", http.StatusNotFound)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-summary" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		var req capturedChat
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()

		call := calls.Add(1)
		answer := `{
			"verdict": {
				"conclusion": "先面试试水，别裸辞",
				"highlights": [{"text": "别裸辞", "tone": "amber", "emphasis": 3}],
				"detail": "用真实 offer 判断去留",
				"detail_highlights": [{"text": "真实 offer", "tone": "blue", "emphasis": 2}]
			},
			"topic_points": [
				{"lead": "现状：", "text": "第一版总结", "highlights": []}
			],
			"comment_points": [
				{"text": "第一条评论给出建议", "highlights": [{"text": "第一条评论", "tone": "green", "emphasis": 3}], "commenters": ["bob", "ghost"]}
			]
		}`
		if call > 1 {
			answer = `{
				"verdict": {
					"conclusion": "第二版总结",
					"highlights": [],
					"detail": "",
					"detail_highlights": []
				},
				"topic_points": [
					{"lead": "现状：", "text": "第二版总结", "highlights": []}
				],
				"comment_points": [
					{"text": "包含新加载的回复", "highlights": [{"text": "新加载", "tone": "violet", "emphasis": 2}], "commenters": ["carol"]}
				]
			}`
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{"role": "assistant", "content": answer},
			}},
		})
	}))
	defer srv.Close()

	owner := &View{
		AIBaseURL: srv.URL + "/v1",
		AIAPIKey:  "sk-summary",
		AIModel:   "test-model",
	}
	tw := &TopicWindow{
		owner: owner,
		topic: &api.TopicInfo{
			ID:      5,
			Title:   "AI 总结测试主题",
			Content: "主题正文 https://img.example/body.png",
			Replies: 2,
			Member:  &api.MemberInfo{Username: "alice"},
		},
		replies: []api.ReplyInfo{
			{ID: 1, Content: "第一条已加载回复", Member: &api.MemberInfo{Username: "bob"}},
		},
	}

	tw.openAISummary()
	tt := ui.NewTester(tw.aiSummaryModal, 900, 720)
	waitForFrame(t, tt, func() bool {
		return !tw.aiLoading && tw.aiText != ""
	})
	if tw.aiErr != "" {
		t.Fatalf("summary error = %q", tw.aiErr)
	}
	if !strings.Contains(tw.aiText, "第一版总结") {
		t.Fatalf("summary text = %q", tw.aiText)
	}
	if !tt.HasText("第一版总结") {
		t.Fatalf("dialog texts = %q, want the rendered summary", tt.Texts())
	}
	if !tt.HasText("基于主题正文与已加载的 1 条评论生成") {
		t.Fatalf("dialog texts = %q, want the source note", tt.Texts())
	}
	if !tt.HasText("重新生成") {
		t.Fatalf("dialog texts = %q, want the regenerate action", tt.Texts())
	}
	if !tt.HasText("先看结论") || !tt.HasText("先面试试水，别裸辞") {
		t.Fatalf("dialog texts = %q, want the conclusion-first verdict", tt.Texts())
	}
	if !tt.HasText("评论者：@bob") {
		t.Fatalf("dialog texts = %q, want real commenter attribution", tt.Texts())
	}
	if tt.HasText("ghost") {
		t.Fatalf("dialog texts = %q, leaked a commenter not in the replies", tt.Texts())
	}
	if !tt.HasText("第一条评论给出建议") {
		t.Fatalf("dialog texts = %q, want the comment point", tt.Texts())
	}

	// The comment points fold away while the conclusion and topic summary
	// stay visible, then reopen with their commenters.
	if err := tt.Click("收起评论要点"); err != nil {
		t.Fatalf("click 收起评论要点: %v", err)
	}
	waitForFrame(t, tt, func() bool { return tw.aiCommentsCollapsed })
	if tt.HasText("第一条评论给出建议") || tt.HasText("@bob") {
		t.Fatalf("folded dialog still shows comment points: %q", tt.Texts())
	}
	if !tt.HasText("先面试试水，别裸辞") {
		t.Fatalf("folding comments hid the verdict: %q", tt.Texts())
	}
	if !tt.HasText("展开评论要点") {
		t.Fatalf("dialog texts = %q, want the expand action", tt.Texts())
	}
	if err := tt.Click("展开评论要点"); err != nil {
		t.Fatalf("click 展开评论要点: %v", err)
	}
	waitForFrame(t, tt, func() bool { return !tw.aiCommentsCollapsed })
	if !tt.HasText("第一条评论给出建议") || !tt.HasText("@bob") {
		t.Fatalf("expanded dialog lost comment points: %q", tt.Texts())
	}

	mu.Lock()
	first := requests[0]
	mu.Unlock()
	if first.Model != "test-model" {
		t.Errorf("chat model = %q, want test-model", first.Model)
	}
	if len(first.Messages) != 2 {
		t.Fatalf("chat messages = %d, want 2", len(first.Messages))
	}
	prompt := first.Messages[1].Content
	if !strings.Contains(prompt, "主题正文") || !strings.Contains(prompt, "第一条已加载回复") {
		t.Fatalf("chat prompt missing topic/reply:\n%s", prompt)
	}
	if strings.Contains(prompt, "img.example") {
		t.Fatalf("chat prompt leaked a picture URL:\n%s", prompt)
	}

	// Replies that finish loading while the dialog is open become part of
	// the snapshot when the user asks for a new summary.
	tw.mu.Lock()
	tw.replies = append(tw.replies, api.ReplyInfo{
		ID:      2,
		Content: "后来才加载的回复",
		Member:  &api.MemberInfo{Username: "carol"},
	})
	tw.mu.Unlock()

	if err := tt.Click("重新生成"); err != nil {
		t.Fatalf("click 重新生成: %v", err)
	}
	waitForFrame(t, tt, func() bool {
		return !tw.aiLoading && strings.Contains(tw.aiText, "第二版总结")
	})
	if !tt.HasText("第二版总结") {
		t.Fatalf("dialog texts = %q, want the regenerated summary", tt.Texts())
	}
	if !tt.HasText("基于主题正文与已加载的 2 条评论生成") {
		t.Fatalf("dialog texts = %q, want the updated reply count", tt.Texts())
	}
	if !tt.HasText("评论者：@carol") {
		t.Fatalf("dialog texts = %q, want the regenerated commenter", tt.Texts())
	}
	if tw.aiCommentsCollapsed {
		t.Fatal("regenerating kept the comment points folded")
	}

	mu.Lock()
	second := requests[1]
	mu.Unlock()
	if !strings.Contains(second.Messages[1].Content, "后来才加载的回复") {
		t.Fatalf("regenerated prompt did not use the latest replies:\n%s", second.Messages[1].Content)
	}
}

func TestAISummaryCloseCancelsInFlightRequestAndDropsResult(t *testing.T) {
	started := make(chan struct{})
	finished := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Draining the body lets net/http's background read notice the
		// client closing the connection and cancel the request context.
		_, _ = io.Copy(io.Discard, r.Body)
		once.Do(func() { close(started) })
		<-r.Context().Done()
		close(finished)
	}))
	defer func() {
		srv.CloseClientConnections()
		srv.Close()
	}()

	tw := &TopicWindow{
		owner: &View{
			AIBaseURL: srv.URL + "/v1",
			AIAPIKey:  "",
			AIModel:   "slow-model",
		},
		topic: &api.TopicInfo{ID: 3, Title: "慢请求", Content: "正文"},
	}
	tw.openAISummary()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("summary request never reached the server")
	}

	tt := ui.NewTester(tw.aiSummaryModal, 800, 600)
	if !tt.HasText("正在总结主题与评论") {
		t.Fatalf("dialog texts = %q, want the loading state", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if tw.aiOpen {
		t.Fatal("Escape did not dismiss the summary dialog")
	}
	if tw.aiLoading {
		t.Fatal("dismissing the dialog left it loading")
	}
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("dismissing the dialog did not cancel the request")
	}
	tt.Frame()
	if tw.aiText != "" || tw.aiErr != "" {
		t.Fatalf("canceled request wrote a result: text=%q err=%q", tw.aiText, tw.aiErr)
	}
}

func TestAISummaryStaleOutcomeIsDropped(t *testing.T) {
	tw := &TopicWindow{
		aiOpen:    true,
		aiLoading: true,
		aiText:    "keep",
		aiEpoch:   5,
		aiPending: &aiSummaryOutcome{epoch: 4, text: "stale"},
	}
	tw.applyAISummaryOutcome()
	if tw.aiText != "keep" || !tw.aiLoading {
		t.Fatalf("stale outcome applied: text=%q loading=%v", tw.aiText, tw.aiLoading)
	}

	tw.aiPending = &aiSummaryOutcome{epoch: 5, text: "fresh"}
	tw.applyAISummaryOutcome()
	if tw.aiText != "fresh" || tw.aiLoading || tw.aiErr != "" {
		t.Fatalf("current outcome not applied: text=%q loading=%v err=%q",
			tw.aiText, tw.aiLoading, tw.aiErr)
	}
}

func TestAISummaryCancelBumpsEpochAndDropsPending(t *testing.T) {
	canceled := false
	tw := &TopicWindow{
		aiEpoch:   9,
		aiCancel:  func() { canceled = true },
		aiPending: &aiSummaryOutcome{epoch: 9, text: "late"},
	}
	tw.cancelAISummary()
	if !canceled {
		t.Fatal("cancelAISummary did not call the request's cancel function")
	}
	if tw.aiEpoch != 10 || tw.aiPending != nil || tw.aiCancel != nil {
		t.Fatalf("after cancel: epoch=%d pending=%v cancel=%v",
			tw.aiEpoch, tw.aiPending, tw.aiCancel != nil)
	}
}

func TestTopicHeaderAIButtonOpensSummaryDialog(t *testing.T) {
	conn, err := database.Open(t.TempDir() + "/mygo.db")
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	tw := &TopicWindow{
		owner: &View{SubscriptionsRepo: repo.NewSubscriptions(conn)},
		topic: &api.TopicInfo{ID: 11, Title: "带 AI 按钮的主题", Replies: 2},
	}
	tt := ui.NewTester(tw.header, 900, 240)
	if err := tt.Click("AI 总结"); err != nil {
		t.Fatalf("click AI 总结: %v", err)
	}
	if !tw.aiOpen {
		t.Fatal("clicking the AI header button did not open the summary dialog")
	}
	if !strings.Contains(tw.aiErr, "系统设置") {
		t.Fatalf("unconfigured dialog error = %q", tw.aiErr)
	}
}

func TestParseAISummaryStructuredJSONFiltersCommentersAndHighlights(t *testing.T) {
	directory := aiSummaryCommenterDirectory([]api.ReplyInfo{
		{ID: 1, Content: "a", Member: &api.MemberInfo{Username: "Bob"}},
		{ID: 2, Content: "b", Member: &api.MemberInfo{Username: "alice"}},
		{ID: 3, Content: "c", Member: nil},
	})
	raw := "```json\n" + `{
		"verdict": {
			"conclusion": "先面试，别裸辞",
			"highlights": [
				{"text": "别裸辞", "tone": "Amber", "emphasis": 9},
				{"text": "不在句中", "tone": "blue", "emphasis": 2},
				{"text": "先面试", "tone": "pink", "emphasis": 0}
			],
			"detail": "用真实 offer 判断去留",
			"detail_highlights": [{"text": "真实 offer", "tone": "blue", "emphasis": 2}]
		},
		"topic_points": [
			{"lead": " 现状 ", "text": "第一行\n第二行", "highlights": [{"text": "第二行", "tone": "green", "emphasis": 2}]},
			{"text": "   "}
		],
		"comment_points": [
			{"text": "先面试，别裸辞", "highlights": [{"text": "先面试，别裸辞", "tone": "pink", "emphasis": 0}], "commenters": ["@bob", "BOB", "ghost", "ALICE", ""]},
			{"lead": "提醒", "text": "问清融资与期权", "highlights": [{"text": "融资", "tone": "violet", "emphasis": 3}], "commenters": ["ghost"]}
		]
	}` + "\n```"

	result, fallback, err := parseAISummary(raw, directory)
	if err != nil {
		t.Fatalf("parseAISummary: %v", err)
	}
	if fallback != "" {
		t.Fatalf("fallback = %q, want empty", fallback)
	}
	if result == nil {
		t.Fatal("parseAISummary returned nil result")
	}
	if got := result.Verdict.Conclusion; got != "先面试，别裸辞" {
		t.Fatalf("conclusion = %q", got)
	}
	if len(result.Verdict.Highlights) != 2 {
		t.Fatalf("verdict highlights = %+v, want 2 valid keywords", result.Verdict.Highlights)
	}
	if h := result.Verdict.Highlights[0]; h.Text != "别裸辞" || h.Tone != "amber" || h.Emphasis != 3 {
		t.Fatalf("normalized highlight = %+v", h)
	}
	if h := result.Verdict.Highlights[1]; h.Text != "先面试" || h.Tone != "" || h.Emphasis != 1 {
		t.Fatalf("normalized highlight = %+v", h)
	}
	if len(result.TopicPoints) != 1 {
		t.Fatalf("topic points = %+v, want 1 after dropping empty", result.TopicPoints)
	}
	if got := result.TopicPoints[0]; got.Lead != "现状" || got.Text != "第一行 第二行" {
		t.Fatalf("normalized topic point = %+v", got)
	}
	if len(result.CommentPoints) != 2 {
		t.Fatalf("comment points = %+v, want 2", result.CommentPoints)
	}
	if got := result.CommentPoints[0].Commenters; len(got) != 2 || got[0] != "Bob" || got[1] != "alice" {
		t.Fatalf("commenters = %q, want canonical Bob and alice only", got)
	}
	if got := result.CommentPoints[0].Highlights; len(got) != 1 ||
		got[0].Text != "先面试，别裸辞" || got[0].Tone != "" || got[0].Emphasis != 1 {
		t.Fatalf("comment point highlights = %+v", got)
	}
	if got := result.CommentPoints[1].Commenters; len(got) != 0 {
		t.Fatalf("unknown-only commenters = %q, want none", got)
	}
}

func TestParseAISummaryFillsMissingVerdictFromPoints(t *testing.T) {
	raw := `{
		"topic_points": [{"text": "主题要点一。主题要点二。"}],
		"comment_points": [{"text": "评论观点。补充说明。", "commenters": []}]
	}`
	result, _, err := parseAISummary(raw, nil)
	if err != nil {
		t.Fatalf("parseAISummary: %v", err)
	}
	if result == nil {
		t.Fatal("parseAISummary returned nil result")
	}
	if got := result.Verdict.Conclusion; got != "评论观点。" {
		t.Fatalf("derived conclusion = %q, want first comment sentence", got)
	}
}

func TestParseAISummaryFallsBackToLegacyMarkdownAndMentions(t *testing.T) {
	directory := aiSummaryCommenterDirectory([]api.ReplyInfo{
		{ID: 1, Content: "a", Member: &api.MemberInfo{Username: "bob"}},
		{ID: 2, Content: "b", Member: &api.MemberInfo{Username: "alice"}},
	})
	raw := "## 主题摘要\n- 主题要点一\n* 主题要点二\n\n## 评论要点\n- 建议保守 @bob\n- 另一观点 @ghost @alice"
	result, fallback, err := parseAISummary(raw, directory)
	if err != nil {
		t.Fatalf("parseAISummary: %v", err)
	}
	if fallback != "" {
		t.Fatalf("fallback = %q, want legacy parse", fallback)
	}
	if result == nil {
		t.Fatal("legacy markdown was not parsed")
	}
	if got := result.Verdict.Conclusion; got != "主题要点一" {
		t.Fatalf("legacy conclusion = %q", got)
	}
	if len(result.TopicPoints) != 2 || result.TopicPoints[1].Text != "主题要点二" {
		t.Fatalf("legacy topic points = %+v", result.TopicPoints)
	}
	if len(result.CommentPoints) != 2 {
		t.Fatalf("legacy comment points = %+v", result.CommentPoints)
	}
	if got := result.CommentPoints[0].Commenters; len(got) != 1 || got[0] != "bob" {
		t.Fatalf("legacy commenters = %q, want bob", got)
	}
	if got := result.CommentPoints[1].Commenters; len(got) != 1 || got[0] != "alice" {
		t.Fatalf("legacy commenters = %q, want alice only", got)
	}
}

func TestParseAISummaryMalformedJSONReturnsError(t *testing.T) {
	result, fallback, err := parseAISummary(`{"verdict": {"conclusion": `, nil)
	if err == nil {
		t.Fatalf("malformed JSON parsed as result=%+v fallback=%q", result, fallback)
	}
	if !strings.Contains(err.Error(), "格式") {
		t.Fatalf("error = %v, want a format error", err)
	}

	tw := &TopicWindow{
		aiOpen:    true,
		aiLoading: true,
		aiEpoch:   3,
		aiPending: &aiSummaryOutcome{epoch: 3, text: `{"verdict":`},
	}
	tw.applyAISummaryOutcome()
	if tw.aiSummary != nil || tw.aiFallback != "" {
		t.Fatalf("malformed outcome kept content: summary=%+v fallback=%q", tw.aiSummary, tw.aiFallback)
	}
	if !strings.Contains(tw.aiErr, "格式") || !strings.Contains(tw.aiErr, "重新生成") {
		t.Fatalf("malformed outcome error = %q", tw.aiErr)
	}
}

func TestParseAISummaryKeepsPlainTextFallback(t *testing.T) {
	result, fallback, err := parseAISummary("普通文本总结", nil)
	if err != nil {
		t.Fatalf("parseAISummary: %v", err)
	}
	if result != nil || fallback != "普通文本总结" {
		t.Fatalf("result=%+v fallback=%q, want raw markdown fallback", result, fallback)
	}
}

func TestAISummaryEmptyOutcomeOffersRegenerate(t *testing.T) {
	tw := &TopicWindow{
		aiOpen:    true,
		aiLoading: true,
		aiEpoch:   2,
		aiPending: &aiSummaryOutcome{epoch: 2, text: "   "},
	}
	tw.applyAISummaryOutcome()
	tt := ui.NewTester(tw.aiSummaryModal, 800, 600)
	if tw.aiErr != "" {
		t.Fatalf("empty outcome error = %q", tw.aiErr)
	}
	if !tt.HasText("重新生成") {
		t.Fatalf("empty outcome dialog texts = %q, want regenerate action", tt.Texts())
	}
}

func TestAISummaryLegacyMarkdownStillRendersInDialog(t *testing.T) {
	tw := &TopicWindow{
		aiOpen:       true,
		aiText:       "## 主题摘要\n第一版总结\n\n## 评论要点\n- 第一条评论 @bob",
		aiReplyCount: 1,
		aiEpoch:      1,
		aiPending:    &aiSummaryOutcome{epoch: 1, text: "## 主题摘要\n第一版总结\n\n## 评论要点\n- 第一条评论 @bob"},
		aiCommenters: map[string]string{"bob": "bob"},
	}
	tw.applyAISummaryOutcome()
	tt := ui.NewTester(tw.aiSummaryModal, 900, 760)
	if !tt.HasText("第一版总结") || !tt.HasText("第一条评论 @bob") {
		t.Fatalf("legacy markdown dialog texts = %q", tt.Texts())
	}
	if !tt.HasText("收起评论要点") {
		t.Fatalf("legacy markdown dialog texts = %q, want fold toggle", tt.Texts())
	}
}

func validTestAIView() aiSummaryView {
	return aiSummaryView{
		Stance:   "先留后动",
		Headline: "别急着裸辞，先把自己放到市场上定价",
		Body:     "你的困境不是走还是留，而是还没拿到外面的真实报价。",
		Points: []aiSummaryViewPoint{
			{Lead: "筹码", Text: "先面试，用 offer 校准身价。", Basis: "topic"},
			{Lead: "底线", Text: "房贷是硬约束，先留缓冲。", Basis: "both"},
		},
		Counter: "如果现岗位已经影响到健康，或新机会能覆盖家庭支出，优先离开。",
	}
}

func encodeTestAISummary(t *testing.T, view *aiSummaryView) string {
	t.Helper()
	payload := map[string]any{
		"verdict": map[string]any{
			"conclusion": "先面试试水，别裸辞",
			"highlights": []any{},
			"detail":     "用真实 offer 判断去留。",
		},
		"topic_points":   []map[string]any{{"lead": "现状", "text": "主题正文要点。"}},
		"comment_points": []map[string]any{{"text": "评论要点。", "commenters": []string{"alice"}}},
	}
	if view != nil {
		payload["ai_view"] = view
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(encoded)
}

func TestBuildAISummaryMessagesRequestsAIView(t *testing.T) {
	topic := &api.TopicInfo{ID: 1, Title: "标题", Content: "正文", Member: &api.MemberInfo{Username: "alice"}}
	messages := buildAISummaryMessages(topic, []api.ReplyInfo{
		{ID: 1, Content: "回复", Member: &api.MemberInfo{Username: "bob"}},
	})
	system := messages[0].Content
	for _, want := range []string{"ai_view", "stance", "headline", "\"counter\"", "\"topic\"", "\"comments\"", "\"both\"", "不是社区共识"} {
		if !strings.Contains(system, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
	empty := buildAISummaryMessages(topic, nil)[1].Content
	if !strings.Contains(empty, "basis 只能使用 \"topic\"") {
		t.Errorf("no-reply prompt does not restrict ai_view basis:\n%s", empty)
	}
}

func TestParseAISummaryNormalizesAIViewAndTrimsLengths(t *testing.T) {
	view := aiSummaryView{
		Stance:   " 先留后动 ",
		Headline: strings.Repeat("判", 35),
		Body:     strings.Repeat("体", 110),
		Points: []aiSummaryViewPoint{
			{Lead: "非法", Text: "依据不在枚举里。", Basis: "rumor"},
			{Lead: "筹码筹码筹码筹码筹码", Text: strings.Repeat("点", 80), Basis: "topic"},
			{Lead: "底线", Text: "先留缓冲。", Basis: "comments"},
			{Lead: "窗口", Text: "窗口在收窄。", Basis: "BOTH"},
			{Lead: "多余", Text: "第四条理由。", Basis: "topic"},
		},
		Counter: strings.Repeat("反", 100),
	}
	raw := encodeTestAISummary(t, &view)
	result, fallback, err := parseAISummary(raw, map[string]string{"alice": "alice"})
	if err != nil {
		t.Fatalf("parseAISummary: %v", err)
	}
	if fallback != "" || result == nil || result.AIView == nil {
		t.Fatalf("fallback=%q result=%+v", fallback, result)
	}
	got := result.AIView
	if got.Stance != "先留后动" {
		t.Fatalf("stance = %q", got.Stance)
	}
	if n := utf8.RuneCountInString(got.Headline); n != aiViewHeadlineMax {
		t.Fatalf("headline runes = %d, want %d", n, aiViewHeadlineMax)
	}
	if n := utf8.RuneCountInString(got.Body); n != aiViewBodyMax {
		t.Fatalf("body runes = %d, want %d", n, aiViewBodyMax)
	}
	if n := utf8.RuneCountInString(got.Counter); n != aiViewCounterMax {
		t.Fatalf("counter runes = %d, want %d", n, aiViewCounterMax)
	}
	if len(got.Points) != aiViewPointsMax {
		t.Fatalf("points = %+v, want %d", got.Points, aiViewPointsMax)
	}
	if p := got.Points[0]; p.Basis != "topic" || utf8.RuneCountInString(p.Lead) != aiViewLeadMax ||
		utf8.RuneCountInString(p.Text) != aiViewPointTextMax {
		t.Fatalf("trimmed first point = %+v", p)
	}
	if got.Points[1].Basis != "comments" || got.Points[2].Basis != "both" {
		t.Fatalf("normalized bases = %+v", got.Points)
	}
}

func TestParseAISummaryAIViewRejectsInvalidOrInsufficientViews(t *testing.T) {
	base := validTestAIView()
	withPoints := func(bases ...string) aiSummaryView {
		v := base
		v.Points = nil
		for i, basis := range bases {
			v.Points = append(v.Points, aiSummaryViewPoint{
				Lead: "依据", Text: "这是第" + string(rune('一'+i)) + "条理由。", Basis: basis,
			})
		}
		return v
	}

	// Older responses without ai_view keep parsing.
	result, _, err := parseAISummary(encodeTestAISummary(t, nil), map[string]string{"alice": "alice"})
	if err != nil || result == nil || result.AIView != nil {
		t.Fatalf("no ai_view: result=%+v err=%v", result, err)
	}
	nullRaw := `{"verdict":{"conclusion":"先面试试水，别裸辞"},"topic_points":[{"text":"主题正文要点。"}],"comment_points":[{"text":"评论要点。"}],"ai_view":null}`
	result, _, err = parseAISummary(nullRaw, nil)
	if err != nil || result == nil || result.AIView != nil {
		t.Fatalf("null ai_view: result=%+v err=%v", result, err)
	}
	malformedRaw := `{"verdict":{"conclusion":"先面试试水，别裸辞"},"topic_points":[{"text":"主题正文要点。"}],"comment_points":[{"text":"评论要点。"}],"ai_view":"not an object"}`
	result, _, err = parseAISummary(malformedRaw, nil)
	if err != nil || result == nil || result.AIView != nil {
		t.Fatalf("malformed ai_view should be dropped, not fail the summary: result=%+v err=%v", result, err)
	}

	cases := []struct {
		name string
		view aiSummaryView
	}{
		{name: "short stance", view: func() aiSummaryView { v := base; v.Stance = "留"; return v }()},
		{name: "short headline", view: func() aiSummaryView { v := base; v.Headline = "太短标题"; return v }()},
		{name: "empty body", view: func() aiSummaryView { v := base; v.Body = "  "; return v }()},
		{name: "empty counter", view: func() aiSummaryView { v := base; v.Counter = ""; return v }()},
		{name: "one point", view: withPoints("topic")},
		{name: "invalid bases", view: withPoints("rumor", "unknown")},
		{name: "mixed invalid bases", view: withPoints("topic", "rumor")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, _, err := parseAISummary(encodeTestAISummary(t, &tc.view), map[string]string{"alice": "alice"})
			if err != nil {
				t.Fatalf("parseAISummary: %v", err)
			}
			if result == nil {
				t.Fatal("summary itself should still parse")
			}
			if result.AIView != nil {
				t.Fatalf("ai_view = %+v, want nil", result.AIView)
			}
		})
	}

	// Without loaded comments a point cannot cite comments. Offending points
	// are dropped; if fewer than two remain the whole view is dropped.
	commentsOnly := withPoints("comments", "comments")
	result, _, err = parseAISummary(encodeTestAISummary(t, &commentsOnly), nil)
	if err != nil || result == nil || result.AIView != nil {
		t.Fatalf("comments-only without replies: result=%+v err=%v", result, err)
	}
	mixed := withPoints("comments", "topic", "both")
	result, _, err = parseAISummary(encodeTestAISummary(t, &mixed), nil)
	if err != nil || result == nil || result.AIView == nil {
		t.Fatalf("mixed without replies: result=%+v err=%v", result, err)
	}
	if len(result.AIView.Points) != 2 || result.AIView.Points[0].Basis != "topic" || result.AIView.Points[1].Basis != "both" {
		t.Fatalf("points without replies = %+v", result.AIView.Points)
	}
	result, _, err = parseAISummaryWithComments(encodeTestAISummary(t, &mixed), map[string]string{"alice": "alice"}, true)
	if err != nil || result == nil || result.AIView == nil || len(result.AIView.Points) != 3 {
		t.Fatalf("mixed with replies: result=%+v err=%v", result, err)
	}
}

func TestAISummaryDialogRendersAIViewWithoutModelNameOrModelLabel(t *testing.T) {
	view := validTestAIView()
	view.Points = append(view.Points, aiSummaryViewPoint{
		Lead: "窗口", Text: "窗口在收窄，但趁早不等于冲动掀桌。", Basis: "comments",
	})
	tw := &TopicWindow{
		aiOpen:       true,
		aiModel:      "glm-5.3",
		aiReplyCount: 2,
		aiCommenters: map[string]string{"alice": "alice", "bob": "bob"},
		topic: &api.TopicInfo{
			ID:      7,
			Title:   "工作困境，该何去何从(二)",
			Replies: 2,
			Node:    &api.NodeInfo{Name: "career", Title: "职场话题"},
		},
		aiSummary: &aiSummaryResult{
			Verdict: aiSummaryVerdict{
				Conclusion: "先面试试水，别裸辞",
				Highlights: []aiSummaryHighlight{{Text: "别裸辞", Tone: "amber", Emphasis: 3}},
				Detail:     "用真实 offer 判断去留。",
			},
			TopicPoints: []aiSummaryPoint{
				{Lead: "现状", Text: "工作多年，稳定但见顶。"},
			},
			CommentPoints: []aiSummaryCommentPoint{
				{
					Lead:       "先面试，别裸辞",
					Text:       "先更新简历、出去聊几家。",
					Highlights: []aiSummaryHighlight{{Text: "更新简历", Tone: "blue", Emphasis: 2}},
					Commenters: []string{"alice"},
				},
			},
			AIView: &view,
		},
	}
	tt := ui.NewTester(tw.aiSummaryModal, 1440, 900)
	tt.SetDark(true)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{
		"AI 总结", "先看结论", "先面试试水，别裸辞", "主题摘要", "评论要点", "收起评论要点",
		"AI 观点", "模型自己的判断，不是社区共识", "先留后动",
		"别急着裸辞，先把自己放到市场上定价", "筹码", "〔主题〕", "〔主题+评论〕", "〔评论〕",
		"反面条件 / 何时反转", "如果现岗位已经影响到健康",
		"评论者：@alice", "基于主题正文与已加载的 2 条评论生成", "重新生成", "关闭",
	} {
		if !strings.Contains(texts, want) {
			t.Errorf("dialog texts missing %q:\n%s", want, texts)
		}
	}
	for _, unwanted := range []string{"glm-5.3", "模型研判", "model-chip"} {
		if strings.Contains(texts, unwanted) {
			t.Errorf("dialog texts should not contain %q:\n%s", unwanted, texts)
		}
	}

	if err := tt.Click("收起评论要点"); err != nil {
		t.Fatalf("click 收起评论要点: %v", err)
	}
	tt.Frame()
	if !tw.aiCommentsCollapsed {
		t.Fatal("clicking 收起评论要点 did not fold comments")
	}
	folded := strings.Join(tt.Texts(), "\n")
	if strings.Contains(folded, "先更新简历") || strings.Contains(folded, "@alice") {
		t.Fatalf("folded dialog still shows comments:\n%s", folded)
	}
	if !strings.Contains(folded, "先留后动") || !strings.Contains(folded, "展开评论要点") {
		t.Fatalf("folding comments hid the AI view or expand action:\n%s", folded)
	}
	if err := tt.Click("展开评论要点"); err != nil {
		t.Fatalf("click 展开评论要点: %v", err)
	}
	tt.Frame()
	if !tt.HasText("先更新简历") || !tt.HasText("评论者：@alice") {
		t.Fatalf("expanded dialog lost comments: %q", tt.Texts())
	}
}

func TestAISummaryDialogOldFormatShowsNoteNotAIView(t *testing.T) {
	tw := &TopicWindow{
		aiOpen:       true,
		aiReplyCount: 1,
		topic:        &api.TopicInfo{ID: 8, Title: "旧格式主题"},
		aiSummary: &aiSummaryResult{
			Verdict:     aiSummaryVerdict{Conclusion: "旧格式结论"},
			TopicPoints: []aiSummaryPoint{{Lead: "现状", Text: "旧格式主题要点。"}},
		},
	}
	tt := ui.NewTester(tw.aiSummaryModal, 900, 720)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, "本次结果不含 AI 观点，重新生成可获取。") {
		t.Fatalf("old-format dialog texts missing ai_view note:\n%s", texts)
	}
	if strings.Contains(texts, "模型自己的判断") || strings.Contains(texts, "反面条件") ||
		strings.Contains(texts, "〔主题〕") {
		t.Fatalf("old-format dialog rendered an AI view:\n%s", texts)
	}
	if !tt.HasText("旧格式结论") || !tt.HasText("旧格式主题要点。") {
		t.Fatalf("old-format dialog lost the summary:\n%s", texts)
	}
}

func TestAISummaryDialogNoCommentsEmptyState(t *testing.T) {
	view := validTestAIView()
	view.Points = []aiSummaryViewPoint{
		{Lead: "现状", Text: "稳定但见顶。", Basis: "topic"},
		{Lead: "约束", Text: "房贷是硬约束。", Basis: "topic"},
	}
	tw := &TopicWindow{
		aiOpen:       true,
		aiReplyCount: 0,
		topic:        &api.TopicInfo{ID: 9, Title: "没有评论的主题"},
		aiSummary: &aiSummaryResult{
			Verdict:     aiSummaryVerdict{Conclusion: "先看看正文"},
			TopicPoints: []aiSummaryPoint{{Lead: "现状", Text: "只有主题正文。"}},
			AIView:      &view,
		},
	}
	tt := ui.NewTester(tw.aiSummaryModal, 900, 720)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, "当前没有已加载的评论。") {
		t.Fatalf("no-comment dialog missing empty state:\n%s", texts)
	}
	if !strings.Contains(texts, "当前没有已加载的评论，仅总结主题正文") {
		t.Fatalf("no-comment dialog missing source note:\n%s", texts)
	}
	if strings.Contains(texts, "评论者：") || strings.Contains(texts, "〔评论〕") {
		t.Fatalf("no-comment dialog mentions commenters or comment basis:\n%s", texts)
	}
	if !tt.HasText("AI 观点") || !tt.HasText("稳定但见顶。") {
		t.Fatalf("no-comment dialog lost the topic-based AI view:\n%s", texts)
	}
}

func TestAISummaryDialogLoadingAndErrorStates(t *testing.T) {
	loading := &TopicWindow{
		aiOpen:    true,
		aiLoading: true,
		topic:     &api.TopicInfo{ID: 10, Title: "加载中的主题"},
	}
	tt := ui.NewTester(loading.aiSummaryModal, 900, 720)
	tt.Frame()
	for _, want := range []string{"AI 总结", "正在总结主题与评论", "重新生成", "关闭"} {
		if !tt.HasText(want) {
			t.Errorf("loading dialog texts missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("模型自己的判断") || tt.HasText("反面条件") || tt.HasText("〔主题〕") {
		t.Errorf("loading dialog should not show an AI view: %q", tt.Texts())
	}

	failed := &TopicWindow{
		aiOpen: true,
		aiErr:  "AI 总结失败：测试错误，请重新生成。",
		topic:  &api.TopicInfo{ID: 11, Title: "失败的主题"},
	}
	tt = ui.NewTester(failed.aiSummaryModal, 900, 720)
	tt.Frame()
	for _, want := range []string{"AI 总结", "测试错误", "重试", "关闭"} {
		if !tt.HasText(want) {
			t.Errorf("error dialog texts missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("AI 观点") || tt.HasText("模型自己的判断") {
		t.Errorf("error dialog should not show an AI view: %q", tt.Texts())
	}
}

func TestAISummaryDialogDragClampsAndDoubleClickRecenters(t *testing.T) {
	newWindow := func() *TopicWindow {
		return &TopicWindow{
			aiOpen:       true,
			aiReplyCount: 1,
			topic:        &api.TopicInfo{ID: 12, Title: "可拖动的主题"},
			aiSummary: &aiSummaryResult{
				Verdict:       aiSummaryVerdict{Conclusion: "先面试试水，别裸辞"},
				TopicPoints:   []aiSummaryPoint{{Lead: "现状", Text: "稳中见顶。"}},
				CommentPoints: []aiSummaryCommentPoint{{Lead: "提醒", Text: "问清融资与期权。"}},
				AIView:        func() *aiSummaryView { v := validTestAIView(); return &v }(),
			},
		}
	}

	tw := newWindow()
	tt := ui.NewTester(tw.aiSummaryModal, 1440, 900)
	tt.Frame()
	if tw.aiPosSet {
		t.Fatal("dialog should start centered, not dragged")
	}
	header, ok := tt.Find("拖动标题栏")
	if !ok {
		t.Fatalf("drag header not found in labels: %q", tt.Texts())
	}
	if tw.aiPosSet {
		t.Fatal("header label should not move the dialog by itself")
	}
	baseX, baseY := tw.aiSummaryPosition(aiSummaryPanelWidth, aiSummaryPanelHeight, 1440, 900)
	if baseX != 330 || baseY != 110 {
		t.Fatalf("centered position = (%v, %v), want (330, 110)", baseX, baseY)
	}
	centerX, centerY := header.X+header.W/2, header.Y+header.H/2
	tt.Press(centerX, centerY)
	tt.Move(centerX+100, centerY+60)
	tt.Release(centerX+100, centerY+60)
	tt.Frame()
	if !tw.aiPosSet {
		t.Fatal("dragging the header did not mark a custom position")
	}
	if absF(tw.aiPosX-(baseX+100)) > 1 || absF(tw.aiPosY-(baseY+60)) > 1 {
		t.Fatalf("dragged position = (%v, %v), want (%v, %v)", tw.aiPosX, tw.aiPosY, baseX+100, baseY+60)
	}

	// A drag beyond the window edge clamps to the 10 DIP margin.
	header, ok = tt.Find("拖动标题栏")
	if !ok {
		t.Fatalf("drag header not found after drag: %q", tt.Texts())
	}
	centerX, centerY = header.X+header.W/2, header.Y+header.H/2
	tt.Press(centerX, centerY)
	tt.Move(5, 5)
	tt.Release(5, 5)
	tt.Frame()
	if tw.aiPosX != aiSummaryEdgeMargin || tw.aiPosY != aiSummaryEdgeMargin {
		t.Fatalf("clamped position = (%v, %v), want (%v, %v)", tw.aiPosX, tw.aiPosY,
			aiSummaryEdgeMargin, aiSummaryEdgeMargin)
	}

	// Double-clicking the header recenters the dialog.
	header, ok = tt.Find("拖动标题栏")
	if !ok {
		t.Fatalf("drag header not found after clamp: %q", tt.Texts())
	}
	centerX, centerY = header.X+header.W/2, header.Y+header.H/2
	tt.ClickAt(centerX, centerY)
	tt.ClickAt(centerX, centerY)
	tt.Frame()
	if tw.aiPosSet {
		t.Fatalf("double-click did not reset the centered position: posSet=%v", tw.aiPosSet)
	}
	left, top := tw.aiSummaryPosition(aiSummaryPanelWidth, aiSummaryPanelHeight, 1440, 900)
	if left != 330 || top != 110 {
		t.Fatalf("recentered position = (%v, %v), want (330, 110)", left, top)
	}

	// Dragging inside the content or clicking blank content neither moves the
	// dialog nor closes it; a click on the backdrop does close it.
	tw2 := newWindow()
	tt2 := ui.NewTester(tw2.aiSummaryModal, 900, 720)
	tt2.Frame()
	tt2.Press(300, 300)
	tt2.Move(350, 340)
	tt2.Release(350, 340)
	tt2.Frame()
	if tw2.aiPosSet {
		t.Fatal("dragging in the content area moved the dialog")
	}
	if !tw2.aiOpen {
		t.Fatal("pressing inside the dialog closed it")
	}
	tt2.ClickAt(5, 5)
	tt2.Frame()
	if tw2.aiOpen {
		t.Fatal("clicking the backdrop did not close the dialog")
	}

	// The header's close button stays clickable (the drag surface does not
	// swallow it). While loading, the header remains draggable.
	tw3 := newWindow()
	tt3 := ui.NewTester(tw3.aiSummaryModal, 900, 720)
	tt3.Frame()
	if err := tt3.Click("关闭 AI 总结"); err != nil {
		t.Fatalf("click header close: %v", err)
	}
	tt3.Frame()
	if tw3.aiOpen {
		t.Fatal("clicking the header close button left the dialog open")
	}

	loading := &TopicWindow{
		aiOpen:    true,
		aiLoading: true,
		topic:     &api.TopicInfo{ID: 14, Title: "加载中可拖动"},
	}
	tt4 := ui.NewTester(loading.aiSummaryModal, 1440, 900)
	tt4.Frame()
	header, ok = tt4.Find("拖动标题栏")
	if !ok {
		t.Fatalf("loading header not found: %q", tt4.Texts())
	}
	centerX, centerY = header.X+header.W/2, header.Y+header.H/2
	tt4.Press(centerX, centerY)
	tt4.Move(centerX-80, centerY+40)
	tt4.Release(centerX-80, centerY+40)
	tt4.Frame()
	if !loading.aiPosSet || absF(loading.aiPosX-250) > 1 || absF(loading.aiPosY-150) > 1 {
		t.Fatalf("loading drag position = (%v, %v) set=%v, want (250, 150)", loading.aiPosX, loading.aiPosY, loading.aiPosSet)
	}
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestAISummaryDialogNarrowOrderAndPalette(t *testing.T) {
	dark := aiSummaryPaletteFor(true)
	light := aiSummaryPaletteFor(false)
	if dark.bg != ui.Hex("#151413") || dark.accent != ui.Hex("#f08466") ||
		dark.header != ui.Hex("#1e1c1a") || dark.margin != ui.Hex("#1f1d1a") {
		t.Errorf("C2 dark palette drifted: %+v", dark)
	}
	if light.bg != ui.Hex("#f3eee2") || light.accent != ui.Hex("#875a15") ||
		light.header != ui.Hex("#e9e3d4") || light.margin != ui.Hex("#ece6d7") ||
		light.primaryBg != ui.Hex("#241e16") || light.primaryText != ui.Hex("#f6f2e8") {
		t.Errorf("C3 light palette drifted: %+v", light)
	}

	view := validTestAIView()
	tw := &TopicWindow{
		aiOpen:       true,
		aiReplyCount: 2,
		topic:        &api.TopicInfo{ID: 13, Title: "窄窗口主题", Node: &api.NodeInfo{Title: "职场话题"}},
		aiSummary: &aiSummaryResult{
			Verdict:       aiSummaryVerdict{Conclusion: "先面试试水，别裸辞"},
			TopicPoints:   []aiSummaryPoint{{Lead: "现状", Text: "稳中见顶。"}},
			CommentPoints: []aiSummaryCommentPoint{{Lead: "提醒", Text: "问清融资与期权。", Commenters: []string{"alice"}}},
			AIView:        &view,
		},
	}
	tt := ui.NewTester(tw.aiSummaryModal, 600, 900)
	tt.SetDark(true)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"AI 总结", "先看结论", "AI 观点", "主题摘要", "评论要点", "先留后动", "重新生成", "关闭"} {
		if !strings.Contains(texts, want) {
			t.Errorf("narrow dialog texts missing %q:\n%s", want, texts)
		}
	}
	if strings.Contains(texts, "参数错误") {
		t.Fatalf("unexpected texts: %s", texts)
	}
	var order []string
	for _, name := range []string{"先看结论", "AI 观点", "主题摘要", "评论要点"} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("narrow dialog label %q not found in %q", name, tt.Texts())
		}
		order = append(order, name)
		if name == "主题摘要" || name == "评论要点" {
			for _, prev := range []string{"先看结论", "AI 观点"} {
				pr, _ := tt.Find(prev)
				if pr.Y >= r.Y {
					t.Errorf("narrow order: %q (y=%v) should be above %q (y=%v)", prev, pr.Y, name, r.Y)
				}
			}
		}
	}
	if len(order) != 4 {
		t.Fatalf("order = %v", order)
	}
}
