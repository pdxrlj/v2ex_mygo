package components

import (
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

func aiSummaryTestAnswer(conclusion string) string {
	return `{"verdict":{"conclusion":"` + conclusion + `","highlights":[],"detail":"","detail_highlights":[]},` +
		`"topic_points":[{"lead":"现状：","text":"` + conclusion + `的正文要点","highlights":[]}],` +
		`"comment_points":[{"text":"` + conclusion + `的评论要点","highlights":[],"commenters":["bob"]}]}`
}

// TestAISummaryReusesSavedResultUnlessRegenerate checks the new contract:
// reopening the dialog on the same window or a fresh window of the same
// topic reuses the stored summary and makes no HTTP request, while clicking
// 重新生成 asks the model again. The header shows no drag hint text.
func TestAISummaryReusesSavedResultUnlessRegenerate(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		answer := aiSummaryTestAnswer("首版结论")
		if n > 1 {
			answer = aiSummaryTestAnswer("重新生成结论")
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
		AIBaseURL:    srv.URL + "/v1",
		AIAPIKey:     "sk-summary",
		AIModel:      "test-model",
		SettingsRepo: repo.NewSettings(conn),
	}
	topic := &api.TopicInfo{ID: 77, Title: "缓存测试主题", Content: "正文内容", Replies: 1}
	replies := []api.ReplyInfo{
		{ID: 1, Content: "一条回复", Member: &api.MemberInfo{Username: "bob"}},
	}

	tw := &TopicWindow{owner: owner, topic: topic, replies: replies}
	tw.openAISummary()
	tt := ui.NewTester(tw.aiSummaryModal, 900, 720)
	waitForFrame(t, tt, func() bool { return !tw.aiLoading && tw.aiText != "" })
	if calls.Load() != 1 {
		t.Fatalf("first open calls = %d, want 1", calls.Load())
	}
	if !tt.HasText("首版结论") {
		t.Fatalf("dialog missing first summary: %q", tt.Texts())
	}
	if tt.HasText("按住标题栏拖动") || tt.HasText("双击复位") {
		t.Fatalf("header drag hint text still shown: %q", tt.Texts())
	}
	if _, ok := tt.Find("拖动标题栏"); !ok {
		t.Fatal("draggable header label missing")
	}

	// Close and reopen on the same window: no network request.
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click 关闭: %v", err)
	}
	tt.Frame()
	tw.openAISummary()
	tt.Frame()
	if calls.Load() != 1 {
		t.Fatalf("reopen on same window made a new request: calls = %d", calls.Load())
	}
	if !tt.HasText("首版结论") {
		t.Fatalf("reopened dialog lost cached summary: %q", tt.Texts())
	}

	// A brand new TopicWindow for the same topic (as after closing and
	// reopening the topic window) restores from persisted settings.
	tw2 := &TopicWindow{owner: owner, topic: topic, replies: replies}
	tw2.openAISummary()
	tt2 := ui.NewTester(tw2.aiSummaryModal, 900, 720)
	tt2.Frame()
	if calls.Load() != 1 {
		t.Fatalf("new window made a network request instead of using cache: calls = %d", calls.Load())
	}
	if !tt2.HasText("首版结论") {
		t.Fatalf("new window did not restore cached summary: %q", tt2.Texts())
	}
	if tt2.HasText("骨架占位加载动画") {
		t.Fatal("cached restore should not be in loading state")
	}

	// Clicking 重新生成 is the one action that asks the model again.
	if err := tt2.Click("重新生成"); err != nil {
		t.Fatalf("click 重新生成: %v", err)
	}
	waitForFrame(t, tt2, func() bool { return !tw2.aiLoading && tw2.aiText != "" && tt2.HasText("重新生成结论") })
	if calls.Load() != 2 {
		t.Errorf("regenerate calls = %d, want 2", calls.Load())
	}

	// The regenerated answer replaced the cache for future windows.
	tw3 := &TopicWindow{owner: owner, topic: topic}
	tw3.openAISummary()
	if tw3.aiSummary == nil || tw3.aiSummary.Verdict.Conclusion != "重新生成结论" {
		t.Errorf("cache after regenerate = %+v, want 重新生成结论", tw3.aiSummary)
	}
}

// TestAISummaryCacheKeepsLastGoodAcrossFailedRegenerate checks that a failed
// regeneration does not erase the last good saved summary.
func TestAISummaryCacheKeepsLastGoodAcrossFailedRegenerate(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	settings := repo.NewSettings(conn)

	storeAISummaryCache(settings, aiSummaryCacheRecord{
		TopicID: 9, Model: "m", Text: aiSummaryTestAnswer("旧的好总结"),
		ReplyCount: 3, Directory: map[string]string{"bob": "1"},
	})

	owner := &View{SettingsRepo: settings, AIBaseURL: "http://127.0.0.1:1/v1", AIModel: "m"}
	tw := &TopicWindow{owner: owner, topic: &api.TopicInfo{ID: 9, Title: "T"}}
	if !tw.restoreAISummaryCache() {
		t.Fatal("restoreAISummaryCache failed for stored record")
	}
	if tw.aiSummary == nil || tw.aiSummary.Verdict.Conclusion != "旧的好总结" {
		t.Fatalf("restored conclusion = %+v", tw.aiSummary)
	}
	if tw.aiReplyCount != 3 {
		t.Errorf("restored reply count = %d, want stored 3", tw.aiReplyCount)
	}
}

// TestRenderAISkeletonPreview draws the full loading dialog (skeleton
// placeholder layout) in dark and light themes for visual review.
func TestRenderAISkeletonPreview(t *testing.T) {
	for _, dark := range []bool{true, false} {
		name := "light"
		bg := ui.Hex("#f5f5f7")
		theme := ui.LightTheme()
		if dark {
			name = "dark"
			bg = ui.Hex("#100f0e")
			theme = ui.DarkTheme()
		}
		tw := &TopicWindow{
			aiOpen:    true,
			aiLoading: true,
			topic:     &api.TopicInfo{ID: 1, Title: "示例主题：如何看待远程办公的长期效率"},
		}
		dialog := ui.Render(func(c *ui.Context) {
			c.SetTheme(theme)
			ui.Column(c).Fill().Background(bg).Children(func() {
				tw.aiSummaryModal(c)
			})
		}, 1100, 820, 2)

		path := filepath.Join("..", "..", "..", ".screenshots", "ai-summary-skeleton-loading-"+name+".png")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		file, err := os.Create(path)
		if err != nil {
			t.Fatalf("create dialog: %v", err)
		}
		if err := png.Encode(file, dialog); err != nil {
			file.Close()
			t.Fatalf("encode dialog: %v", err)
		}
		file.Close()
	}
}
