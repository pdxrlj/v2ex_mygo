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
	if messages[0].Role != "system" || !strings.Contains(messages[0].Content, "评论要点") {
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
		answer := "## 主题摘要\n第一版总结\n\n## 评论要点\n- 第一条评论"
		if call > 1 {
			answer = "## 主题摘要\n第二版总结\n\n## 评论要点\n- 包含新加载的回复"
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
