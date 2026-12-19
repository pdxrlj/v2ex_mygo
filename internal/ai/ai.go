// Package ai is a small OpenAI-compatible client for listing models and
// requesting chat completions. It is used by the settings page to fetch the
// models an endpoint offers and by the topic window to summarize a thread.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
)

const (
	// requestTimeout backs up the context callers give, so a request made
	// without a deadline still ends instead of hanging forever.
	requestTimeout = 120 * time.Second
	// retryWait is short because a summary is interactive: one more try
	// rides out a dropped connection without making the user wait long.
	retryWait = 300 * time.Millisecond
	// maxErrorMessage keeps a provider's error body from filling the dialog.
	maxErrorMessage = 240
)

// Message is one message of a chat completion request.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Client talks to an OpenAI-compatible endpoint.
type Client struct {
	baseURL string
	apiKey  string
	http    *resty.Client
}

// NormalizeBaseURL validates an API root such as
// "https://api.openai.com/v1" and removes trailing slashes so endpoints can
// be appended. A missing scheme, credentials, query or fragment is rejected
// so the address the card stores is the one requests actually use.
func NormalizeBaseURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("请填写 AI 服务地址")
	}

	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "", errors.New("AI 服务地址格式不正确，例如 https://api.openai.com/v1")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("AI 服务地址需以 http:// 或 https:// 开头")
	}
	if u.User != nil {
		return "", errors.New("AI 服务地址不要包含用户名或密码")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("AI 服务地址不要包含查询参数或 # 片段")
	}

	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return strings.TrimRight(u.String(), "/"), nil
}

// NewClient returns a client for baseURL, authenticating with apiKey when it
// is not empty (local services often need no key). Requests to remote
// endpoints are routed through proxy when one is set; loopback endpoints
// such as localhost and 127.0.0.1 are always reached directly, because HTTP
// proxies commonly reject tunneling back to the local machine with 502.
func NewClient(baseURL, apiKey, proxy string) (*Client, error) {
	base, err := NormalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}

	httpClient := resty.New().
		SetBaseURL(base).
		SetTimeout(requestTimeout).
		SetRetryCount(1).
		SetRetryWaitTime(retryWait).
		SetRetryMaxWaitTime(retryWait).
		AddRetryCondition(shouldRetry).
		SetHeader("Accept", "application/json").
		SetHeader("User-Agent", "v2ex_mygo-ai")
	if key := strings.TrimSpace(apiKey); key != "" {
		httpClient.SetHeader("Authorization", "Bearer "+key)
	}
	if proxy = strings.TrimSpace(proxy); proxy != "" {
		if err := setProxyBypassingLoopback(httpClient, proxy); err != nil {
			return nil, err
		}
	}

	return &Client{baseURL: base, apiKey: strings.TrimSpace(apiKey), http: httpClient}, nil
}

// setProxyBypassingLoopback installs proxy as the transport proxy for remote
// requests while returning nil for loopback hosts. A fixed proxy URL would
// otherwise send local AI requests to the app's HTTP proxy, which answers
// 502 Bad Gateway instead of forwarding them back to the local service.
func setProxyBypassingLoopback(httpClient *resty.Client, proxy string) error {
	proxyURL, err := url.Parse(proxy)
	if err != nil || proxyURL.Scheme == "" || proxyURL.Host == "" {
		return errors.New("代理地址格式不正确")
	}
	transport, err := httpClient.Transport()
	if err != nil {
		return fmt.Errorf("配置代理失败：%w", err)
	}
	transport.Proxy = func(req *http.Request) (*url.URL, error) {
		if req != nil && req.URL != nil && isLoopbackHost(req.URL.Hostname()) {
			return nil, nil
		}
		return proxyURL, nil
	}
	return nil
}

// isLoopbackHost reports whether host names the local machine, including
// localhost, its reserved .localhost subdomains and IPv4/IPv6 loopback IPs.
func isLoopbackHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// shouldRetry retries a dropped connection or a transient server failure
// once. A canceled context and 4xx answers are final, so a bad key or URL
// reports the provider's message instead of repeating the request.
func shouldRetry(resp *resty.Response, err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if err != nil {
		return true
	}
	if resp == nil {
		return false
	}
	return resp.StatusCode() >= 500
}

type modelsResponse struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

// ListModels returns the non-empty model ids the endpoint reports, sorted
// and without duplicates.
func (c *Client) ListModels(ctx context.Context) ([]string, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	var body modelsResponse
	resp, err := c.http.R().
		SetContext(ctx).
		SetResult(&body).
		Get(c.baseURL + "/models")
	if err != nil {
		return nil, requestError(ctx, err)
	}
	if resp.IsError() {
		return nil, responseError(resp)
	}

	seen := make(map[string]struct{}, len(body.Data))
	models := make([]string, 0, len(body.Data))
	for _, model := range body.Data {
		id := strings.TrimSpace(model.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		models = append(models, id)
	}
	sort.Strings(models)
	return models, nil
}

type chatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Chat asks model to answer messages and returns the assistant's text.
// stream is false: a summary is shown when it is complete.
func (c *Client) Chat(ctx context.Context, model string, messages []Message) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return "", errors.New("未配置 AI 模型")
	}
	if len(messages) == 0 {
		return "", errors.New("没有可发送给 AI 的内容")
	}

	var body chatResponse
	resp, err := c.http.R().
		SetContext(ctx).
		SetBody(chatRequest{Model: model, Messages: messages}).
		SetResult(&body).
		Post(c.baseURL + "/chat/completions")
	if err != nil {
		return "", requestError(ctx, err)
	}
	if resp.IsError() {
		return "", responseError(resp)
	}
	if len(body.Choices) == 0 {
		return "", errors.New("AI 服务没有返回总结内容")
	}

	content, err := messageText(body.Choices[0].Message.Content)
	if err != nil {
		return "", fmt.Errorf("解析 AI 返回内容失败：%w", err)
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return "", errors.New("AI 返回了空的总结内容")
	}
	return content, nil
}

// messageText accepts both an ordinary string answer and the array of text
// parts some compatible gateways return.
func messageText(raw json.RawMessage) (string, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return "", nil
	}

	var text string
	if strings.HasPrefix(trimmed, `"`) {
		if err := json.Unmarshal(raw, &text); err != nil {
			return "", err
		}
		return text, nil
	}

	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(raw, &parts); err != nil {
			return "", err
		}
		var b strings.Builder
		for _, part := range parts {
			if part.Text == "" {
				continue
			}
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(part.Text)
		}
		return b.String(), nil
	}

	return "", errors.New("不支持的 content 字段格式")
}

// requestError turns transport and context failures into messages the
// dialog can show, without echoing the request headers.
func requestError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return errors.New("请求超时，请检查服务地址、网络或代理")
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return errors.New("请求已取消")
	}
	return fmt.Errorf("网络请求失败：%w", err)
}

// responseError reads the provider's error message from a non-2xx body,
// falling back to its status line when the body is empty or not JSON.
func responseError(resp *resty.Response) error {
	status := resp.StatusCode()
	body := resp.Body()
	if msg := errorMessage(body); msg != "" {
		return fmt.Errorf("AI 服务返回 HTTP %d：%s", status, msg)
	}
	if line := resp.Status(); line != "" {
		return fmt.Errorf("AI 服务返回 %s", line)
	}
	return fmt.Errorf("AI 服务返回 HTTP %d", status)
}

func errorMessage(body []byte) string {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return ""
	}

	var envelope struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Detail  string          `json:"detail"`
	}
	if err := json.Unmarshal(body, &envelope); err == nil {
		switch {
		case len(envelope.Error) > 0 && string(envelope.Error) != "null":
			var nested struct {
				Message string `json:"message"`
			}
			if err := json.Unmarshal(envelope.Error, &nested); err == nil && nested.Message != "" {
				return clampErrorMessage(nested.Message)
			}
			var plain string
			if err := json.Unmarshal(envelope.Error, &plain); err == nil && plain != "" {
				return clampErrorMessage(plain)
			}
		case envelope.Message != "":
			return clampErrorMessage(envelope.Message)
		case envelope.Detail != "":
			return clampErrorMessage(envelope.Detail)
		}
	}

	return clampErrorMessage(text)
}

func clampErrorMessage(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= maxErrorMessage {
		return s
	}
	return string(runes[:maxErrorMessage]) + "…"
}
