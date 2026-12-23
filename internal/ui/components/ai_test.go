package components

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/secure"

	"github.com/egoist/mygo/ui"
)

func openAITestSettings(t *testing.T) *repo.Settings {
	t.Helper()
	conn, err := database.Open(t.TempDir() + "/mygo.db")
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return repo.NewSettings(conn)
}

// waitForFrame redraws the view until check holds, so a background fetch's
// pending outcome is applied on the UI thread the way a window would.
func waitForFrame(t *testing.T, tt *ui.Tester, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if check() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the view state")
}

// aiSettingsTester renders the AI card and the model picker dialog over it,
// the way the main window draws both.
func aiSettingsTester(v *View, w, h int) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		v.aiSettingCard(c)
		v.aiModelPickerModal(c)
	}, w, h)
}

// TestFilterAIModels checks the picker's search: case-insensitive substring
// match, trimmed query, list order kept and empty query returning all.
func TestFilterAIModels(t *testing.T) {
	models := []string{"alpha-model", "Beta-Model", "gamma"}
	cases := []struct {
		query string
		want  []string
	}{
		{query: "", want: models},
		{query: "  ", want: models},
		{query: "beta", want: []string{"Beta-Model"}},
		{query: "MODEL", want: []string{"alpha-model", "Beta-Model"}},
		{query: "missing", want: []string{}},
	}
	for _, tc := range cases {
		got := filterAIModels(models, tc.query)
		if len(got) != len(tc.want) {
			t.Fatalf("filterAIModels(%q) = %v, want %v", tc.query, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("filterAIModels(%q) = %v, want %v", tc.query, got, tc.want)
			}
		}
	}
}

// TestAIModelPickerModalFiltersAndSelects checks that the picker dialog
// narrows the list by the search draft, selects a row into the card draft
// and closes.
func TestAIModelPickerModalFiltersAndSelects(t *testing.T) {
	v := &View{
		aiModelPickerOpen: true,
		aiModelFilter:     "beta",
		AIModelInput:      "alpha-model",
		AIModels:          []string{"alpha-model", "beta-model", "gamma-model"},
	}
	tt := ui.NewTester(v.aiModelPickerModal, 760, 900)
	for _, want := range []string{"选择 AI 模型", "beta-model", "匹配 1 / 3 个模型"} {
		if !tt.HasText(want) {
			t.Fatalf("picker texts = %q, want %q", tt.Texts(), want)
		}
	}
	for _, hidden := range []string{"alpha-model", "gamma-model"} {
		if tt.HasText(hidden) {
			t.Fatalf("picker texts = %q, filtered model %q still shown", tt.Texts(), hidden)
		}
	}
	if err := tt.Click("选择模型 beta-model"); err != nil {
		t.Fatalf("click model row: %v", err)
	}
	if v.aiModelPickerOpen || v.AIModelInput != "beta-model" {
		t.Fatalf("after pick: open=%v draft=%q", v.aiModelPickerOpen, v.AIModelInput)
	}
}

func TestAISettingsRoundTripEncryptsKey(t *testing.T) {
	settings := openAITestSettings(t)
	const secret = "sk-test-secret-value"

	v := &View{
		SettingsRepo:   settings,
		AIBaseURLInput: "  https://api.example.com/v1/// ",
		AIAPIKeyInput:  " " + secret + " ",
		AIModelInput:   " gpt-test ",
		AIModels:       []string{"gpt-test", "gpt-test-mini"},
	}
	v.saveAIConfig()
	// Saving also caches the model list the card already showed.
	v.saveCachedAIModels()

	_, notice, ok := v.aiStateSnapshot()
	if notice != "AI 配置已保存" || !ok {
		t.Fatalf("notice = %q, ok = %v", notice, ok)
	}
	if v.AIBaseURL != "https://api.example.com/v1" || v.AIModel != "gpt-test" ||
		v.AIAPIKey != secret {
		t.Fatalf("applied AI config = %q %q %q", v.AIBaseURL, v.AIModel, v.AIAPIKey)
	}

	raw, exists, err := settings.Get(repo.AIAPIKey)
	if err != nil || !exists || raw == "" {
		t.Fatalf("stored API key = %q, exists=%v, err=%v", raw, exists, err)
	}
	if strings.Contains(raw, secret) {
		t.Fatalf("stored API key contains the plaintext: %q", raw)
	}
	encrypted, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("decode stored API key: %v", err)
	}
	plain, err := secure.Unprotect(encrypted)
	if err != nil {
		t.Fatalf("decrypt stored API key: %v", err)
	}
	if string(plain) != secret {
		t.Fatalf("decrypted API key = %q, want %q", plain, secret)
	}

	cfg := loadAISettings(settings)
	if cfg.baseURL != "https://api.example.com/v1" || cfg.apiKey != secret ||
		cfg.model != "gpt-test" {
		t.Fatalf("loaded AI settings = %+v", cfg)
	}
	if len(cfg.models) != 2 || cfg.models[0] != "gpt-test" || cfg.models[1] != "gpt-test-mini" {
		t.Fatalf("loaded cached models = %v", cfg.models)
	}

	// A local endpoint needs no key; the empty envelope must round-trip too.
	v2 := &View{
		SettingsRepo:   settings,
		AIBaseURLInput: "http://127.0.0.1:11434/v1",
		AIAPIKeyInput:  "",
		AIModelInput:   "llama3",
	}
	v2.saveAIConfig()
	cfg = loadAISettings(settings)
	if cfg.baseURL != "http://127.0.0.1:11434/v1" || cfg.model != "llama3" || cfg.apiKey != "" {
		t.Fatalf("loaded keyless AI settings = %+v", cfg)
	}
}

func TestSaveAIConfigValidatesInput(t *testing.T) {
	settings := openAITestSettings(t)
	v := &View{
		SettingsRepo:   settings,
		AIBaseURLInput: "https://api.example.com/v1",
		AIModelInput:   "   ",
	}
	v.saveAIConfig()
	_, notice, _ := v.aiStateSnapshot()
	if !strings.Contains(notice, "请填写或选择 AI 模型") {
		t.Fatalf("missing-model notice = %q", notice)
	}
	if _, ok, err := settings.Get(repo.AIBaseURLKey); err != nil || ok {
		t.Fatalf("invalid config was stored: ok=%v err=%v", ok, err)
	}

	v.AIBaseURLInput = "api.example.com/v1"
	v.AIModelInput = "gpt-test"
	v.saveAIConfig()
	_, notice, _ = v.aiStateSnapshot()
	if !strings.Contains(notice, "服务地址") {
		t.Fatalf("invalid-url notice = %q", notice)
	}
	if _, ok, err := settings.Get(repo.AIModelKey); err != nil || ok {
		t.Fatalf("invalid URL stored a model: ok=%v err=%v", ok, err)
	}
}

func TestAISettingCardFetchesModelsAndSaves(t *testing.T) {
	settings := openAITestSettings(t)

	var (
		mu     sync.Mutex
		method string
		path   string
		auth   string
		calls  atomic.Int32
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		mu.Lock()
		method, path = r.Method, r.URL.Path
		auth = r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"beta-model"},{"id":"alpha-model"},{"id":"beta-model"},{"id":"  "}]}`)
	}))
	defer srv.Close()

	v := &View{
		SettingsRepo:   settings,
		AIBaseURLInput: srv.URL + "/v1/",
		AIAPIKeyInput:  "sk-fetch",
	}
	tt := aiSettingsTester(v, 760, 900)
	if err := tt.Click("选择模型"); err != nil {
		t.Fatalf("click 选择模型: %v", err)
	}
	tt.Frame()
	if !v.aiModelPickerOpen || !tt.HasText("选择 AI 模型") {
		t.Fatalf("model picker did not open: open=%v texts=%q", v.aiModelPickerOpen, tt.Texts())
	}

	waitForFrame(t, tt, func() bool {
		v.aiMu.Lock()
		busy := v.aiBusy
		v.aiMu.Unlock()
		return !busy && len(v.AIModels) == 2
	})

	mu.Lock()
	gotMethod, gotPath, gotAuth := method, path, auth
	mu.Unlock()
	if calls.Load() != 1 || gotMethod != http.MethodGet || gotPath != "/v1/models" {
		t.Fatalf("model request = %d calls, %s %s; want 1 GET /v1/models", calls.Load(), gotMethod, gotPath)
	}
	if gotAuth != "Bearer sk-fetch" {
		t.Fatalf("Authorization = %q, want Bearer sk-fetch", gotAuth)
	}
	if v.AIBaseURLInput != srv.URL+"/v1" {
		t.Fatalf("normalized base input = %q, want %q", v.AIBaseURLInput, srv.URL+"/v1")
	}
	if len(v.AIModels) != 2 || v.AIModels[0] != "alpha-model" || v.AIModels[1] != "beta-model" {
		t.Fatalf("models = %v, want sorted unique [alpha-model beta-model]", v.AIModels)
	}
	if v.AIModelInput != "alpha-model" {
		t.Fatalf("model draft = %q, want the first fetched model", v.AIModelInput)
	}
	if !tt.HasText("已获取 2 个模型") {
		t.Fatalf("card texts = %q, want the fetch success notice", tt.Texts())
	}
	rawModels, ok, err := settings.Get(repo.AIModelsKey)
	if err != nil || !ok {
		t.Fatalf("cached models setting: ok=%v err=%v", ok, err)
	}
	var cached []string
	if err := json.Unmarshal([]byte(rawModels), &cached); err != nil {
		t.Fatalf("decode cached models %q: %v", rawModels, err)
	}
	if len(cached) != 2 || cached[0] != "alpha-model" || cached[1] != "beta-model" {
		t.Fatalf("cached models = %v", cached)
	}

	if err := tt.Click("选择模型 beta-model"); err != nil {
		t.Fatalf("click model row: %v", err)
	}
	if v.AIModelInput != "beta-model" {
		t.Fatalf("model draft after picker row = %q, want beta-model", v.AIModelInput)
	}
	if v.aiModelPickerOpen {
		t.Fatal("picking a model did not close the picker")
	}
	tt.Frame()
	if err := tt.Click("保存配置"); err != nil {
		t.Fatalf("click 保存配置: %v", err)
	}
	if v.AIBaseURL != srv.URL+"/v1" || v.AIModel != "beta-model" || v.AIAPIKey != "sk-fetch" {
		t.Fatalf("applied config = base %q model %q key %q", v.AIBaseURL, v.AIModel, v.AIAPIKey)
	}
	cfg := loadAISettings(settings)
	if cfg.baseURL != srv.URL+"/v1" || cfg.model != "beta-model" ||
		cfg.apiKey != "sk-fetch" || len(cfg.models) != 2 {
		t.Fatalf("loaded config = %+v", cfg)
	}
}

func TestAISettingCardFetchBypassesProxyForLoopback(t *testing.T) {
	settings := openAITestSettings(t)
	var proxyCalls atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyCalls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxySrv.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"local-model"}]}`)
	}))
	defer srv.Close()

	v := &View{
		SettingsRepo:   settings,
		ProxyURL:       proxySrv.URL,
		AIBaseURLInput: srv.URL + "/v1",
	}
	tt := aiSettingsTester(v, 760, 900)
	if err := tt.Click("选择模型"); err != nil {
		t.Fatalf("click 选择模型: %v", err)
	}
	tt.Frame()
	waitForFrame(t, tt, func() bool {
		busy, _, _ := v.aiStateSnapshot()
		return !busy && len(v.AIModels) == 1
	})

	if proxyCalls.Load() != 0 {
		t.Fatalf("proxy calls = %d, want 0 for a loopback AI endpoint", proxyCalls.Load())
	}
	if len(v.AIModels) != 1 || v.AIModels[0] != "local-model" {
		t.Fatalf("models = %v, want [local-model]", v.AIModels)
	}
	if !tt.HasText("已获取 1 个模型") {
		t.Fatalf("card texts = %q, want the fetch success notice", tt.Texts())
	}
}

func TestAISettingCardFetchErrorShowsNotice(t *testing.T) {
	settings := openAITestSettings(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"Incorrect API key provided"}}`)
	}))
	defer srv.Close()

	v := &View{
		SettingsRepo:   settings,
		AIBaseURLInput: srv.URL + "/v1",
		AIAPIKeyInput:  "sk-bad",
	}
	tt := aiSettingsTester(v, 760, 900)
	if err := tt.Click("选择模型"); err != nil {
		t.Fatalf("click 选择模型: %v", err)
	}
	tt.Frame()
	waitForFrame(t, tt, func() bool {
		busy, notice, _ := v.aiStateSnapshot()
		return !busy && notice != ""
	})

	_, notice, ok := v.aiStateSnapshot()
	if ok || !strings.Contains(notice, "获取模型失败") ||
		!strings.Contains(notice, "HTTP 401") ||
		!strings.Contains(notice, "Incorrect API key provided") {
		t.Fatalf("notice = %q, ok = %v", notice, ok)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1 (4xx is not retried)", calls.Load())
	}
	if len(v.AIModels) != 0 {
		t.Fatalf("failed fetch changed models: %v", v.AIModels)
	}
	if !tt.HasText("获取模型失败") {
		t.Fatalf("card texts = %q, want the fetch error", tt.Texts())
	}
}

// TestAIModelPickerModalRetriesFetch checks that a failed fetch shows the
// error inside the picker and the modal's 获取模型 button fetches again.
func TestAIModelPickerModalRetriesFetch(t *testing.T) {
	settings := openAITestSettings(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"bad key"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"picked-model"}]}`)
	}))
	defer srv.Close()

	v := &View{
		SettingsRepo:   settings,
		AIBaseURLInput: srv.URL + "/v1",
	}
	tt := aiSettingsTester(v, 760, 900)
	if err := tt.Click("选择模型"); err != nil {
		t.Fatalf("click 选择模型: %v", err)
	}
	tt.Frame()
	waitForFrame(t, tt, func() bool {
		busy, notice, _ := v.aiStateSnapshot()
		return !busy && strings.Contains(notice, "获取模型失败")
	})
	tt.Frame()
	if !tt.HasText("还没有模型列表") {
		t.Fatalf("picker texts = %q, want empty-list hint after failure", tt.Texts())
	}
	if err := tt.Click("获取模型"); err != nil {
		t.Fatalf("click modal 获取模型 retry: %v", err)
	}
	tt.Frame()
	waitForFrame(t, tt, func() bool {
		busy, _, _ := v.aiStateSnapshot()
		return !busy && len(v.AIModels) == 1
	})
	if calls.Load() != 2 {
		t.Fatalf("model requests = %d, want 2", calls.Load())
	}
	if len(v.AIModels) != 1 || v.AIModels[0] != "picked-model" ||
		v.AIModelInput != "picked-model" {
		t.Fatalf("after retry: models=%v draft=%q", v.AIModels, v.AIModelInput)
	}
	if !tt.HasText("picked-model") {
		t.Fatalf("picker texts = %q, want fetched model row", tt.Texts())
	}
	if !v.aiModelPickerOpen {
		t.Fatal("retry closed the model picker")
	}
}

func TestAIFetchRejectsInvalidURLAndDropsStaleOutcome(t *testing.T) {
	v := &View{AIBaseURLInput: "api.example.com/v1", AIModelInput: "keep"}
	v.fetchAIModels()
	busy, notice, ok := v.aiStateSnapshot()
	if busy || ok || !strings.Contains(notice, "获取模型失败") {
		t.Fatalf("invalid URL state = busy %v notice %q ok %v", busy, notice, ok)
	}

	canceled := false
	v.aiMu.Lock()
	v.aiEpoch = 5
	v.aiCancel = func() { canceled = true }
	v.aiBusy = true
	v.aiPending = &aiFetchOutcome{epoch: 4, models: []string{"stale"}}
	v.aiMu.Unlock()
	v.cancelAIFetch()
	if !canceled {
		t.Error("cancelAIFetch did not cancel the in-flight request")
	}
	v.aiMu.Lock()
	epoch, pending, stillBusy := v.aiEpoch, v.aiPending, v.aiBusy
	v.aiMu.Unlock()
	if epoch != 6 || pending != nil || stillBusy {
		t.Fatalf("after cancel: epoch=%d pending=%v busy=%v", epoch, pending, stillBusy)
	}

	// An outcome from an older epoch must not overwrite the applied config.
	v.aiMu.Lock()
	v.aiPending = &aiFetchOutcome{epoch: 5, models: []string{"stale"}}
	v.aiMu.Unlock()
	v.applyAIFetchOutcome()
	if len(v.AIModels) != 0 || v.AIModelInput != "keep" {
		t.Fatalf("stale fetch outcome applied: models=%v model=%q", v.AIModels, v.AIModelInput)
	}
}

func TestApplyAIFetchKeepsOfferedModelOrPicksFirst(t *testing.T) {
	v := &View{AIModelInput: "beta-model"}
	v.aiMu.Lock()
	v.aiEpoch = 2
	v.aiPending = &aiFetchOutcome{epoch: 2, models: []string{"alpha-model", "beta-model"}}
	v.aiMu.Unlock()
	v.applyAIFetchOutcome()
	if v.AIModelInput != "beta-model" {
		t.Fatalf("offered model replaced: %q", v.AIModelInput)
	}

	v.AIModelInput = "custom-model"
	v.aiMu.Lock()
	v.aiPending = &aiFetchOutcome{epoch: 2, models: []string{"alpha-model", "beta-model"}}
	v.aiMu.Unlock()
	v.applyAIFetchOutcome()
	if v.AIModelInput != "alpha-model" {
		t.Fatalf("unlisted model draft = %q, want first offered model", v.AIModelInput)
	}
}
