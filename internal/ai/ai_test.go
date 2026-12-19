package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNormalizeBaseURL(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{name: "plain", in: "https://api.openai.com/v1", want: "https://api.openai.com/v1", ok: true},
		{name: "spaces and trailing slashes", in: "  http://127.0.0.1:11434/v1/// ", want: "http://127.0.0.1:11434/v1", ok: true},
		{name: "host only", in: "https://api.example.com/", want: "https://api.example.com", ok: true},
		{name: "empty", in: "  "},
		{name: "missing scheme", in: "api.openai.com/v1"},
		{name: "unsupported scheme", in: "ftp://api.openai.com/v1"},
		{name: "no host", in: "https:///v1"},
		{name: "query", in: "https://api.openai.com/v1?key=1"},
		{name: "fragment", in: "https://api.openai.com/v1#chat"},
		{name: "credentials", in: "https://user:pass@api.openai.com/v1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeBaseURL(tc.in)
			if tc.ok {
				if err != nil {
					t.Fatalf("NormalizeBaseURL(%q): %v", tc.in, err)
				}
				if got != tc.want {
					t.Fatalf("NormalizeBaseURL(%q) = %q, want %q", tc.in, got, tc.want)
				}
				return
			}
			if err == nil {
				t.Fatalf("NormalizeBaseURL(%q) = %q, want an error", tc.in, got)
			}
		})
	}
}

func TestListModels(t *testing.T) {
	var method, path, auth, accept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		auth = r.Header.Get("Authorization")
		accept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"z-model"},{"id":"a-model"},{"id":"a-model"},{"id":"  "}]}`)
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL+"/v1/", "sk-test", "")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	models, err := client.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if method != http.MethodGet || path != "/v1/models" {
		t.Errorf("request = %s %s, want GET /v1/models", method, path)
	}
	if auth != "Bearer sk-test" {
		t.Errorf("Authorization = %q, want Bearer sk-test", auth)
	}
	if accept != "application/json" {
		t.Errorf("Accept = %q", accept)
	}
	if len(models) != 2 || models[0] != "a-model" || models[1] != "z-model" {
		t.Errorf("models = %v, want sorted unique [a-model z-model]", models)
	}
}

func TestListModelsWithoutKeyOmitsAuthorization(t *testing.T) {
	var hasAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hasAuth = r.Header["Authorization"]
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"local-model"}]}`)
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL, "", "")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	models, err := client.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if hasAuth {
		t.Error("request without an API key sent an Authorization header")
	}
	if len(models) != 1 || models[0] != "local-model" {
		t.Errorf("models = %v, want [local-model]", models)
	}
}

func TestClientBypassesProxyForLoopback(t *testing.T) {
	var proxyCalls atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyCalls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxySrv.Close()

	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"local-model"}]}`)
		case "/v1/chat/completions":
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"本地总结"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer backend.Close()

	client, err := NewClient(backend.URL+"/v1", "", proxySrv.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	models, err := client.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 1 || models[0] != "local-model" {
		t.Errorf("models = %v, want [local-model]", models)
	}
	summary, err := client.Chat(context.Background(), "local-model", []Message{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if summary != "本地总结" {
		t.Errorf("Chat = %q, want 本地总结", summary)
	}
	if calls := proxyCalls.Load(); calls != 0 {
		t.Errorf("proxy received %d requests, want 0 for loopback endpoints", calls)
	}
}

func TestClientUsesProxyForRemoteEndpoint(t *testing.T) {
	var proxyCalls atomic.Int32
	var gotHost, gotPath string
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyCalls.Add(1)
		gotHost, gotPath = r.Host, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"remote-model"}]}`)
	}))
	defer proxySrv.Close()

	client, err := NewClient("http://api.example.test/v1", "", proxySrv.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	models, err := client.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 1 || models[0] != "remote-model" {
		t.Errorf("models = %v, want [remote-model]", models)
	}
	if proxyCalls.Load() != 1 {
		t.Errorf("proxy calls = %d, want 1", proxyCalls.Load())
	}
	if gotHost != "api.example.test" || gotPath != "/v1/models" {
		t.Errorf("proxy request = host %q path %q, want api.example.test /v1/models", gotHost, gotPath)
	}
}

func TestIsLoopbackHost(t *testing.T) {
	cases := []struct {
		host string
		want bool
	}{
		{host: "localhost", want: true},
		{host: "LOCALHOST", want: true},
		{host: "localhost.", want: true},
		{host: "ai.localhost", want: true},
		{host: "127.0.0.1", want: true},
		{host: "127.8.9.10", want: true},
		{host: "::1", want: true},
		{host: "::ffff:127.0.0.1", want: true},
		{host: "api.openai.com", want: false},
		{host: "localhost.example.com", want: false},
		{host: "192.168.1.10", want: false},
		{host: "0.0.0.0", want: false},
		{host: "", want: false},
	}
	for _, tc := range cases {
		if got := isLoopbackHost(tc.host); got != tc.want {
			t.Errorf("isLoopbackHost(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

func TestNewClientRejectsMalformedProxy(t *testing.T) {
	if _, err := NewClient("https://api.example.com/v1", "", "localhost:7890"); err == nil {
		t.Fatal("NewClient accepted a proxy URL without a scheme")
	}
}

func TestListModelsAPIErrorIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"Incorrect API key provided","type":"invalid_request_error"}}`)
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL, "sk-bad", "")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	_, err = client.ListModels(context.Background())
	if err == nil {
		t.Fatal("ListModels succeeded on a 401 response")
	}
	if !strings.Contains(err.Error(), "HTTP 401") || !strings.Contains(err.Error(), "Incorrect API key provided") {
		t.Errorf("error = %q, want status and provider message", err)
	}
	if strings.Contains(err.Error(), "sk-bad") {
		t.Errorf("error leaked the API key: %q", err)
	}
	if calls.Load() != 1 {
		t.Errorf("calls = %d, want 1 (4xx is not retried)", calls.Load())
	}
}

func TestListModelsPlainTextError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream unavailable", http.StatusBadRequest)
	}))
	defer srv.Close()

	client, _ := NewClient(srv.URL, "", "")
	_, err := client.ListModels(context.Background())
	if err == nil || !strings.Contains(err.Error(), "upstream unavailable") {
		t.Fatalf("error = %v, want the plain text error body", err)
	}
}

func TestChatCompletion(t *testing.T) {
	var method, path, auth string
	var got chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		auth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"  【帖子摘要】\n测试总结  "}}]}`)
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL+"/v1", "sk-chat", "")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	messages := []Message{
		{Role: "system", Content: "system"},
		{Role: "user", Content: "thread"},
	}
	gotText, err := client.Chat(context.Background(), "gpt-test", messages)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if gotText != "【帖子摘要】\n测试总结" {
		t.Errorf("Chat = %q", gotText)
	}
	if method != http.MethodPost || path != "/v1/chat/completions" {
		t.Errorf("request = %s %s, want POST /v1/chat/completions", method, path)
	}
	if auth != "Bearer sk-chat" {
		t.Errorf("Authorization = %q", auth)
	}
	if got.Model != "gpt-test" || got.Stream || len(got.Messages) != 2 || got.Messages[1].Content != "thread" {
		t.Errorf("request body = %+v", got)
	}
}

func TestChatAcceptsContentParts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":[{"type":"text","text":"第一段"},{"type":"text","text":"第二段"}]}}]}`)
	}))
	defer srv.Close()

	client, _ := NewClient(srv.URL, "", "")
	text, err := client.Chat(context.Background(), "model", []Message{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if text != "第一段\n第二段" {
		t.Errorf("Chat = %q, want joined text parts", text)
	}
}

func TestChatRejectsEmptyResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"  "}}]}`)
	}))
	defer srv.Close()

	client, _ := NewClient(srv.URL, "", "")
	_, err := client.Chat(context.Background(), "model", []Message{{Role: "user", Content: "hi"}})
	if err == nil || !strings.Contains(err.Error(), "空的总结内容") {
		t.Fatalf("error = %v, want empty summary error", err)
	}
}

func TestChatRequiresModel(t *testing.T) {
	client, _ := NewClient("https://api.example.com/v1", "", "")
	if _, err := client.Chat(context.Background(), "  ", []Message{{Role: "user", Content: "hi"}}); err == nil {
		t.Fatal("Chat accepted an empty model")
	}
}

func TestClientTimesOutWithContext(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()

	client, _ := NewClient(srv.URL, "", "")
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()

	_, err := client.ListModels(ctx)
	if err == nil {
		t.Fatal("ListModels succeeded despite the timeout")
	}
	if !strings.Contains(err.Error(), "请求超时") {
		t.Errorf("error = %q, want a timeout message", err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("request never reached the server")
	}
}

func TestRetryTransientServerError(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "temporary", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"recovered"}]}`)
	}))
	defer srv.Close()

	client, _ := NewClient(srv.URL, "", "")
	models, err := client.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 1 || models[0] != "recovered" {
		t.Errorf("models = %v, want [recovered]", models)
	}
	if calls.Load() != 2 {
		t.Errorf("calls = %d, want 2 (one retry)", calls.Load())
	}
}
