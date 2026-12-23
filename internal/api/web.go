package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-resty/resty/v2"
)

// ErrWebSignedOut reports that a web request ended at the sign-in page: the
// saved cookie no longer signs the member in.
var ErrWebSignedOut = errors.New("v2ex web session expired")

// webUserAgent is a browser's user agent, which the site's pages expect;
// Go's default one gets a bare page.
const webUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) " +
	"AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

var (
	// dailyOncePattern finds the one-time code of the daily bonus button.
	dailyOncePattern = regexp.MustCompile(`once=(\d+)`)
	// dailyDaysPattern finds the streak the mission page shows.
	dailyDaysPattern = regexp.MustCompile(`(?:已连续登录|连续签到)[^0-9]{0,12}(\d+)\s*天`)
	// balanceBlockPattern finds the coin block at the top of the balance
	// page, whose coins carry their unit in an icon's alt text.
	balanceBlockPattern = regexp.MustCompile(`(?s)balance_area bigger.*?</div>`)
	// balanceCoinPattern finds one coin amount of that block.
	balanceCoinPattern = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*<img[^>]+alt="([BGS])"`)
	// balanceCellPattern finds the total of the older table layout.
	balanceCellPattern = regexp.MustCompile(`<td class="d" style="text-align: right;">(\d+(?:\.\d+)?)</td>`)
	// replyOnceInputPattern finds the reply form's hidden once input. The
	// site writes its attributes in varying orders, sometimes with the id
	// between the value and the name.
	replyOnceInputPattern = regexp.MustCompile(`<input[^>]*\sname="once"[^>]*>`)
	// inputValuePattern finds the value of such an input.
	inputValuePattern = regexp.MustCompile(`\svalue="(\d+)"`)
	// problemPattern finds the site's error message on a failed reply.
	problemPattern = regexp.MustCompile(`(?s)<div class="problem">(.*?)</div>`)
	// tagPattern strips the tags of that message.
	tagPattern = regexp.MustCompile(`<[^>]*>`)
)

// WebSession is a session on the V2EX web pages, signed in by the cookies a
// browser login leaves. It backs what API 2.0 does not offer: the daily
// bonus and the coin balance. The client keeps the cookie jar, so a cookie
// the site renews on a response replaces the old one.
type WebSession struct {
	client  *resty.Client
	jar     *cookiejar.Jar
	baseURL string
}

// NewWebSession returns a web session signed in with cookieHeader, as the
// login window captured it, routed through proxy when proxy is set.
func NewWebSession(proxy string, cookieHeader string) (*WebSession, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	site, err := url.Parse(siteURL + "/")
	if err != nil {
		return nil, err
	}
	jar.SetCookies(site, parseCookieHeader(cookieHeader))

	client := resty.New().
		SetBaseURL(siteURL).
		SetCookieJar(jar).
		SetHeader("User-Agent", webUserAgent).
		SetHeader("Accept-Language", "zh-CN,zh;q=0.9")
	if proxy != "" {
		client.SetProxy(proxy)
	}

	return &WebSession{client: client, jar: jar, baseURL: siteURL}, nil
}

// CookieHeader returns the session's current cookies, so the ones the site
// renewed can be saved again.
func (w *WebSession) CookieHeader() string {
	site, err := url.Parse(siteURL + "/")
	if err != nil {
		return ""
	}

	cookies := w.jar.Cookies(site)
	parts := make([]string, 0, len(cookies))
	for _, c := range cookies {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

// DailyStatus reports whether today's login bonus has already been claimed
// and the streak the mission page shows. It reads the page every time, so
// the answer is the site's, not a local record that may disagree with it.
func (w *WebSession) DailyStatus() (claimed bool, days int, err error) {
	daily, err := w.get("/mission/daily", "")
	if err != nil {
		return false, 0, err
	}
	if w.signedOut(daily) {
		return false, 0, ErrWebSignedOut
	}
	return parseDailyStatus(daily.String())
}

// dailyPage is what the mission page says about today's login bonus: whether
// it is claimed, the streak it shows and the one-time code that claims it.
type dailyPage struct {
	claimed bool
	days    int
	once    string
}

// parseDailyPage reads the mission page. A page with neither the claimed
// message nor a redeem link is not one this client can read, so it reports
// an error instead of guessing that today is unclaimed.
func parseDailyPage(html string) (dailyPage, error) {
	page := dailyPage{days: parseDailyDays(html)}
	if dailyClaimed(html) {
		page.claimed = true
		return page, nil
	}
	if m := dailyOncePattern.FindStringSubmatch(html); len(m) == 2 {
		page.once = m[1]
		return page, nil
	}
	return page, errors.New("无法解析签到页面")
}

// parseDailyStatus reads the claimed state of the mission page.
func parseDailyStatus(html string) (claimed bool, days int, err error) {
	page, err := parseDailyPage(html)
	return page.claimed, page.days, err
}

// SignIn reads the mission page to detect today's state and claims the
// bonus when it is still unclaimed. already reports that it was claimed
// before today, and days is the streak the site shows, 0 when it names none.
// A nil error means the mission page confirmed the bonus as claimed.
func (w *WebSession) SignIn() (already bool, days int, err error) {
	daily, err := w.get("/mission/daily", "")
	if err != nil {
		return false, 0, err
	}
	if w.signedOut(daily) {
		return false, 0, ErrWebSignedOut
	}

	page, err := parseDailyPage(daily.String())
	if err != nil {
		return false, 0, err
	}
	if page.claimed {
		return true, page.days, nil
	}
	if page.once == "" {
		return false, page.days, errors.New("未找到签到入口")
	}

	redeem := w.baseURL + "/mission/daily/redeem?once=" + page.once
	resp, err := w.get(redeem, w.baseURL+"/mission/daily")
	if err != nil {
		return false, page.days, err
	}
	if w.signedOut(resp) {
		return false, 0, ErrWebSignedOut
	}
	if resp.IsError() {
		return false, page.days, fmt.Errorf("v2ex web error: %s", resp.Status())
	}

	// The redeem request redirects back to the mission page, whose claimed
	// message confirms the bonus without a separate read. Only ask again
	// when the response itself does not carry that confirmation.
	if body := resp.String(); dailyClaimed(body) {
		if days := parseDailyDays(body); days > 0 {
			page.days = days
		}
		return false, page.days, nil
	}

	confirm, err := w.get("/mission/daily", "")
	if err != nil {
		return false, page.days, err
	}
	if w.signedOut(confirm) {
		return false, 0, ErrWebSignedOut
	}
	if !dailyClaimed(confirm.String()) {
		return false, page.days, errors.New("签到未生效，请稍后重试")
	}
	return false, parseDailyDays(confirm.String()), nil
}

// dailyClaimed tells whether the mission page says today's bonus is claimed.
func dailyClaimed(html string) bool {
	return strings.Contains(html, "每日登录奖励已领取")
}

// Balance returns the coin balance as the site shows it, for example
// "1234 铜币 · 56 银币", or an error when the page cannot be read.
func (w *WebSession) Balance() (string, error) {
	resp, err := w.get("/balance", "")
	if err != nil {
		return "", err
	}
	if w.signedOut(resp) {
		return "", ErrWebSignedOut
	}

	balance := parseBalanceHTML(resp.String())
	if balance == "" {
		return "", errors.New("无法解析余额页面")
	}
	return balance, nil
}

// Reply posts a reply to a topic through the site's reply form, which needs
// the page's one-time code as well as the cookie.
func (w *WebSession) Reply(topicID int, content string) error {
	content = strings.TrimSpace(content)
	if topicID < 1 {
		return fmt.Errorf("invalid topic id: %d", topicID)
	}
	if content == "" {
		return errors.New("回复内容不能为空")
	}

	page := siteURL + "/t/" + strconv.Itoa(topicID)
	resp, err := w.get(page, "")
	if err != nil {
		return err
	}
	if w.signedOut(resp) {
		return ErrWebSignedOut
	}

	once := parseReplyOnce(resp.String())
	if once == "" {
		return errors.New("未找到回复入口，请确认登录状态和账号权限")
	}

	resp, err = w.client.R().
		SetHeader("Referer", page).
		SetFormData(map[string]string{
			"once":    once,
			"content": content,
		}).
		Post(page)
	if err != nil {
		return err
	}
	if w.signedOut(resp) {
		return ErrWebSignedOut
	}
	if resp.IsError() {
		return fmt.Errorf("v2ex web error: %s", resp.Status())
	}

	// A failed post keeps the page with a problem box; a successful one
	// redirects back to the topic without one.
	if m := problemPattern.FindStringSubmatch(resp.String()); len(m) == 2 {
		msg := strings.TrimSpace(tagPattern.ReplaceAllString(m[1], ""))
		if msg == "" {
			msg = "回复失败"
		}
		return errors.New(msg)
	}
	return nil
}

// get reads a page of the site, with an optional referer the site checks.
func (w *WebSession) get(path, referer string) (*resty.Response, error) {
	req := w.client.R()
	if referer != "" {
		req.SetHeader("Referer", referer)
	}
	return req.Get(path)
}

// signedOut tells whether the response ended at the sign-in page.
func (w *WebSession) signedOut(resp *resty.Response) bool {
	if resp == nil {
		return false
	}
	if raw := resp.RawResponse; raw != nil && raw.Request != nil && raw.Request.URL != nil {
		if strings.Contains(raw.Request.URL.Path, "/signin") {
			return true
		}
	}
	return strings.Contains(resp.String(), "你要查看的页面需要先登录")
}

// parseReplyOnce returns the one-time code of the page's reply form, or ""
// when the page has none, as a signed-out one does.
func parseReplyOnce(html string) string {
	input := replyOnceInputPattern.FindString(html)
	if input == "" {
		return ""
	}
	if m := inputValuePattern.FindStringSubmatch(input); len(m) == 2 {
		return m[1]
	}
	return ""
}

// parseCookieHeader turns "name=value; other=value" into cookies.
func parseCookieHeader(header string) []*http.Cookie {
	var cookies []*http.Cookie
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, value, ok := strings.Cut(part, "=")
		if !ok || name == "" {
			continue
		}
		value = strings.TrimSpace(value)
		// A saved value may still carry the quotes an RFC 6265 cookie may
		// be wrapped in; the header sends it bare.
		if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			value = value[1 : len(value)-1]
		}
		cookies = append(cookies, &http.Cookie{Name: name, Value: value})
	}
	return cookies
}

// parseDailyDays returns the streak of the mission page, or 0.
func parseDailyDays(html string) int {
	m := dailyDaysPattern.FindStringSubmatch(html)
	if len(m) != 2 {
		return 0
	}
	days, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return days
}

// parseBalanceHTML returns the balance of the balance page, or "" when the
// page names none.
func parseBalanceHTML(html string) string {
	if block := balanceBlockPattern.FindString(html); block != "" {
		units := map[string]string{"B": "铜币", "S": "银币", "G": "金币"}
		var parts []string
		for _, m := range balanceCoinPattern.FindAllStringSubmatch(block, -1) {
			if unit, ok := units[m[2]]; ok {
				parts = append(parts, m[1]+" "+unit)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, " · ")
		}
	}

	// The older page listed the totals as table cells; the last one is the
	// balance.
	if cells := balanceCellPattern.FindAllStringSubmatch(html, -1); len(cells) > 0 {
		return cells[len(cells)-1][1] + " 铜币"
	}
	return ""
}
