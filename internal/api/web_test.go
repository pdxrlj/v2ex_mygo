package api

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"github.com/go-resty/resty/v2"
)

// TestParseBalanceHTMLModern checks the coin block the balance page shows,
// whose unit lives in an icon's alt text.
func TestParseBalanceHTMLModern(t *testing.T) {
	html := `<div class="balance_area bigger">` +
		`<span class="fade">1234 <img src="/static/img/coin_b.png" alt="B"></span>` +
		`<span class="fade">56 <img src="/static/img/coin_s.png" alt="S"></span>` +
		`</div>`
	if got := parseBalanceHTML(html); got != "1234 铜币 · 56 银币" {
		t.Errorf("parseBalanceHTML() = %q", got)
	}
}

// TestParseBalanceHTMLTable checks the older table layout's total.
func TestParseBalanceHTMLTable(t *testing.T) {
	html := `<table><tr><td class="d" style="text-align: right;">12.5</td></tr></table>`
	if got := parseBalanceHTML(html); got != "12.5 铜币" {
		t.Errorf("parseBalanceHTML() = %q", got)
	}
}

// TestParseBalanceHTMLNone checks that a page without a balance reads as "".
func TestParseBalanceHTMLNone(t *testing.T) {
	if got := parseBalanceHTML(`<html><body>nothing</body></html>`); got != "" {
		t.Errorf("parseBalanceHTML() = %q, want empty", got)
	}
}

// TestParseReplyOnce checks the reply form's one-time code, whose attributes
// the site writes in varying orders.
func TestParseReplyOnce(t *testing.T) {
	forms := []string{
		`<input type="hidden" value="88992" id="once" name="once" />`,
		`<input type="hidden" name="once" value="88992" />`,
		`<input name="once" value="88992" type="hidden">`,
	}
	for _, html := range forms {
		if got := parseReplyOnce(html); got != "88992" {
			t.Errorf("parseReplyOnce(%q) = %q, want 88992", html, got)
		}
	}
	if got := parseReplyOnce(`<input name="other" value="1">`); got != "" {
		t.Errorf("parseReplyOnce(no once) = %q, want empty", got)
	}
}

// TestParseCookieHeader checks that a saved Cookie header becomes cookies,
// values with an "=" included, and that RFC 6265 quotes are stripped.
func TestParseCookieHeader(t *testing.T) {
	cookies := parseCookieHeader(`A2="abc"; PB3_SESSION=def=ghi; bad; =empty; V2EX_TAB="z"`)
	if len(cookies) != 3 {
		t.Fatalf("got %d cookies, want 3", len(cookies))
	}
	if cookies[0].Name != "A2" || cookies[0].Value != "abc" {
		t.Errorf("first cookie = %+v", cookies[0])
	}
	if cookies[1].Name != "PB3_SESSION" || cookies[1].Value != "def=ghi" {
		t.Errorf("second cookie = %+v", cookies[1])
	}
	if cookies[2].Name != "V2EX_TAB" || cookies[2].Value != "z" {
		t.Errorf("third cookie = %+v", cookies[2])
	}
}

// TestParseDailyDays checks the streak of the mission page.
func TestParseDailyDays(t *testing.T) {
	if got := parseDailyDays(`<div>已连续登录 123 天</div>`); got != 123 {
		t.Errorf("parseDailyDays() = %d, want 123", got)
	}
	if got := parseDailyDays(`<div>连续签到：7 天</div>`); got != 7 {
		t.Errorf("parseDailyDays() = %d, want 7", got)
	}
	if got := parseDailyDays(`<div>nothing</div>`); got != 0 {
		t.Errorf("parseDailyDays() = %d, want 0", got)
	}
}

// TestDailyClaimed checks the mission page's claimed message.
func TestDailyClaimed(t *testing.T) {
	if !dailyClaimed(`<div class="cell"><span class="gray">每日登录奖励已领取</span></div>`) {
		t.Error("dailyClaimed() = false for the claimed page")
	}
	if dailyClaimed(`<a href="/mission/daily/redeem?once=123">领取每日登录奖励</a>`) {
		t.Error("dailyClaimed() = true for the unclaimed page")
	}
}

// TestParseDailyStatus checks that the mission page yields the claimed
// state and streak, and that an unrecognized page is an error rather than a
// guess of "unclaimed".
func TestParseDailyStatus(t *testing.T) {
	claimed, days, err := parseDailyStatus(
		`<div>每日登录奖励已领取</div><div>已连续登录 12 天</div>`)
	if err != nil || !claimed || days != 12 {
		t.Errorf("claimed page = (%v, %d, %v), want (true, 12, nil)", claimed, days, err)
	}

	claimed, days, err = parseDailyStatus(
		`<a href="/mission/daily/redeem?once=123">领取每日登录奖励</a>` +
			`<div>连续签到：7 天</div>`)
	if err != nil || claimed || days != 7 {
		t.Errorf("unclaimed page = (%v, %d, %v), want (false, 7, nil)", claimed, days, err)
	}

	if _, _, err := parseDailyStatus(`<html><body>maintenance</body></html>`); err == nil {
		t.Error("unrecognized page returned no error")
	}
}

// TestParseDailyPageReadsOnceCode checks that the unstructured mission page
// yields the claimed state or the redeem code in one parse.
func TestParseDailyPageReadsOnceCode(t *testing.T) {
	page, err := parseDailyPage(
		`<a href="/mission/daily/redeem?once=987">领取每日登录奖励</a>` +
			`<div>连续签到：5 天</div>`)
	if err != nil || page.claimed || page.once != "987" || page.days != 5 {
		t.Fatalf("unclaimed page = %+v, %v", page, err)
	}

	page, err = parseDailyPage(`<div>每日登录奖励已领取</div><div>已连续登录 8 天</div>`)
	if err != nil || !page.claimed || page.once != "" || page.days != 8 {
		t.Fatalf("claimed page = %+v, %v", page, err)
	}
}

// newTestWebSession builds a session against a local server, so the sign-in
// request flow can be checked without the real site.
func newTestWebSession(t *testing.T, baseURL string) *WebSession {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	client := resty.New().SetBaseURL(baseURL).SetCookieJar(jar)
	return &WebSession{client: client, jar: jar, baseURL: baseURL}
}

// TestSignInStopsAtClaimedPage ensures detection happens first: an already
// claimed mission page finishes without calling the redeem endpoint.
func TestSignInStopsAtClaimedPage(t *testing.T) {
	dailyCalls, redeemCalls := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mission/daily":
			dailyCalls++
			fmt.Fprint(w, `<div>每日登录奖励已领取</div><div>已连续登录 12 天</div>`)
		case "/mission/daily/redeem":
			redeemCalls++
			http.Error(w, "unexpected redeem", http.StatusBadRequest)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	already, days, err := newTestWebSession(t, server.URL).SignIn()
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if !already || days != 12 {
		t.Fatalf("SignIn = already %v days %d, want true, 12", already, days)
	}
	if dailyCalls != 1 || redeemCalls != 0 {
		t.Fatalf("requests = daily %d redeem %d, want 1, 0", dailyCalls, redeemCalls)
	}
}

// TestSignInReusesRedeemResponse ensures an unclaimed day redeems the code
// from the page and accepts the redirected mission page as confirmation,
// without asking for the mission page a second time.
func TestSignInReusesRedeemResponse(t *testing.T) {
	dailyCalls, redeemCalls := 0, 0
	redeemed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mission/daily":
			dailyCalls++
			if redeemed {
				fmt.Fprint(w, `<div>每日登录奖励已领取</div><div>已连续登录 13 天</div>`)
				return
			}
			fmt.Fprint(w, `<a href="/mission/daily/redeem?once=321">领取每日登录奖励</a>`+
				`<div>已连续登录 12 天</div>`)
		case "/mission/daily/redeem":
			redeemCalls++
			if r.URL.Query().Get("once") != "321" {
				http.Error(w, "wrong once", http.StatusBadRequest)
				return
			}
			if r.Header.Get("Referer") == "" {
				http.Error(w, "missing referer", http.StatusBadRequest)
				return
			}
			redeemed = true
			fmt.Fprint(w, `<div>每日登录奖励已领取</div><div>已连续登录 13 天</div>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	already, days, err := newTestWebSession(t, server.URL).SignIn()
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if already || days != 13 {
		t.Fatalf("SignIn = already %v days %d, want false, 13", already, days)
	}
	if dailyCalls != 1 || redeemCalls != 1 {
		t.Fatalf("requests = daily %d redeem %d, want 1, 1", dailyCalls, redeemCalls)
	}
}

// TestSignInFallsBackToConfirmPage keeps the separate confirmation read for
// a redeem response that does not itself show the claimed message.
func TestSignInFallsBackToConfirmPage(t *testing.T) {
	dailyCalls := 0
	redeemed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mission/daily":
			dailyCalls++
			if redeemed {
				fmt.Fprint(w, `<div>每日登录奖励已领取</div><div>已连续登录 4 天</div>`)
				return
			}
			fmt.Fprint(w, `<a href="/mission/daily/redeem?once=55">领取每日登录奖励</a>`)
		case "/mission/daily/redeem":
			redeemed = true
			fmt.Fprint(w, `<html><body>ok</body></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	already, days, err := newTestWebSession(t, server.URL).SignIn()
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if already || days != 4 {
		t.Fatalf("SignIn = already %v days %d, want false, 4", already, days)
	}
	if dailyCalls != 2 {
		t.Fatalf("mission page calls = %d, want 2", dailyCalls)
	}
}
