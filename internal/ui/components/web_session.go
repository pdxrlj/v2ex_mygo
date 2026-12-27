package components

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/secure"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// loadWebSettings reads the saved web session cookie, decrypting it, and the
// daily check-in switch.
func loadWebSettings(settings *repo.Settings) (cookie string, autoSignIn bool) {
	if value, ok, err := settings.Get(repo.WebCookieKey); err == nil && ok && value != "" {
		if encrypted, err := base64.StdEncoding.DecodeString(value); err == nil {
			if plain, err := secure.Unprotect(encrypted); err == nil {
				cookie = string(plain)
			}
		}
	}

	if value, ok, err := settings.Get(repo.AutoSignInKey); err == nil && ok {
		autoSignIn = value == "1"
	}
	return cookie, autoSignIn
}

// webStatus is the saved reading of the balance and today's check-in state,
// stored in settings so the settings card, the profile page and the sidebar
// show it without asking the site on every open.
type webStatus struct {
	Date    string `json:"date"`
	Claimed bool   `json:"claimed"`
	Days    int    `json:"days"`
	Balance string `json:"balance"`
}

// loadWebStatus reads the saved web status reading. When the reading is
// from an earlier day but the daily check-in recorded today's claim, that
// claim is today's state, so the card does not ask the site again for a
// check-in this app already made. A reading that is already dated today is
// the site's fresher answer and is never overridden by the saved day.
func loadWebStatus(settings *repo.Settings) webStatus {
	var status webStatus
	if value, ok, err := settings.Get(repo.WebStatusKey); err == nil && ok && value != "" {
		_ = json.Unmarshal([]byte(value), &status)
	}

	today := time.Now().Format("2006-01-02")
	if status.Date != today {
		if value, ok, err := settings.Get(repo.LastSignInKey); err == nil && ok && value == today {
			status.Date = today
			status.Claimed = true
			status.Days = 0
		}
	}
	return status
}

// saveWebStatus stores the balance and today's check-in reading, so the
// next open and the next start show it without a request.
func (v *View) saveWebStatus() {
	if v.SettingsRepo == nil {
		return
	}
	v.webMu.Lock()
	status := webStatus{
		Date:    v.webDailyDate,
		Claimed: v.webDailyClaimed,
		Days:    v.webDailyDays,
		Balance: v.webBalance,
	}
	if !v.webDailyKnown {
		status.Date = ""
	}
	v.webMu.Unlock()

	data, err := json.Marshal(status)
	if err != nil {
		return
	}
	_ = v.SettingsRepo.Set(repo.WebStatusKey, string(data))
}

// clearSavedWebStatus drops the saved reading, for a new login or a sign
// out, so another session never shows it.
func (v *View) clearSavedWebStatus() {
	if v.SettingsRepo == nil {
		return
	}
	_ = v.SettingsRepo.Set(repo.WebStatusKey, "")
}

// webSnapshot copies what the settings card draws, so the background
// requests can replace it without racing the frame.
func (v *View) webSnapshot() (cookie, balance string, busy bool, notice string, noticeOK bool) {
	v.webMu.Lock()
	defer v.webMu.Unlock()
	return v.webCookie, v.webBalance, v.webBusy, v.webNotice, v.webNoticeOK
}

// webDailySnapshot copies today's check-in state for the settings card. A
// reading from an earlier day no longer describes today, so it counts as
// unknown until the site is asked again.
func (v *View) webDailySnapshot() (claimed bool, days int, known bool) {
	v.webMu.Lock()
	defer v.webMu.Unlock()
	known = v.webDailyKnown && v.webDailyDate == time.Now().Format("2006-01-02")
	return v.webDailyClaimed, v.webDailyDays, known
}

// saveWebCookie keeps a refreshed session cookie, encrypted at rest, and
// bumps the epoch so a request of the old session cannot write its result.
func (v *View) saveWebCookie(cookie string) {
	if cookie == "" {
		return
	}

	v.webMu.Lock()
	v.webCookie = cookie
	v.webEpoch++
	v.webMu.Unlock()

	if v.SettingsRepo == nil {
		return
	}
	encrypted, err := secure.Protect([]byte(cookie))
	if err != nil {
		return
	}
	_ = v.SettingsRepo.Set(repo.WebCookieKey,
		base64.StdEncoding.EncodeToString(encrypted))
}

// forgetWebCookie drops the session, in memory and at rest.
func (v *View) forgetWebCookie() {
	v.webMu.Lock()
	v.webCookie = ""
	v.webEpoch++
	v.webMu.Unlock()
	if v.SettingsRepo == nil {
		return
	}
	_ = v.SettingsRepo.Set(repo.WebCookieKey, "")
}

// webEpochCurrent tells whether the session that started a request is still
// the one the card shows.
func (v *View) webEpochCurrent(epoch int) bool {
	v.webMu.Lock()
	defer v.webMu.Unlock()
	return v.webEpoch == epoch
}

// finishWeb stores what a finished request shows: the busy flag clears, the
// balance replaces the old one when the request carried it, and the notice
// reports the outcome.
func (v *View) finishWeb(balance, notice string, ok bool) {
	v.webMu.Lock()
	v.webBusy = false
	if balance != "" {
		v.webBalance = balance
	}
	v.webNotice = notice
	v.webNoticeOK = ok
	v.webMu.Unlock()
}

// setWebNotice reports an outcome without changing the balance.
func (v *View) setWebNotice(notice string, ok bool) {
	v.webMu.Lock()
	v.webNotice = notice
	v.webNoticeOK = ok
	v.webMu.Unlock()
}

// webRequestFailed reports a failed page request, and forgets a session the
// site no longer accepts.
func (v *View) webRequestFailed(err error, action string) {
	if errors.Is(err, api.ErrWebSignedOut) {
		v.forgetWebCookie()
		v.finishWeb("", "登录已失效，请重新登录", false)
	} else {
		v.finishWeb("", action+"："+err.Error(), false)
	}
	v.invalidate()
}

// autoSignInCheckInterval is how often the background loop checks whether
// today's bonus is due. The check reads the local record first, so it makes
// no request once today is known; a failed attempt waits for its backoff.
const autoSignInCheckInterval = 30 * time.Minute

// autoSignInMaxBackoff caps the wait between failed automatic checks, so a
// persistent failure retries a few times a day instead of every check.
const autoSignInMaxBackoff = 4 * time.Hour

// dailyCheckAction is what one automatic daily check should do.
type dailyCheckAction int

const (
	dailyCheckNone dailyCheckAction = iota
	dailyCheckStatus
	dailyCheckSignIn
)

// decideDailyCheck picks the work for one automatic daily check. With auto
// check-in on it reconciles today's bonus with the site and claims it when
// due; with it off the task only reads the status once when the local
// reading belongs to an earlier day, so the card shows the real state
// without ever claiming a bonus the member did not ask to claim.
func decideDailyCheck(enabled, knownToday, backedOff bool) dailyCheckAction {
	if backedOff {
		return dailyCheckNone
	}
	if enabled {
		return dailyCheckSignIn
	}
	if knownToday {
		return dailyCheckNone
	}
	return dailyCheckStatus
}

// dailyClaimedLocally reports whether the local records already confirm
// today's bonus as claimed. Today's reading wins when it exists; the saved
// sign-in day covers a restart where only the claim date survived.
func (v *View) dailyClaimedLocally() bool {
	if claimed, _, known := v.webDailySnapshot(); known {
		return claimed
	}
	if v.SettingsRepo == nil {
		return false
	}
	today := time.Now().Format("2006-01-02")
	value, ok, err := v.SettingsRepo.Get(repo.LastSignInKey)
	return err == nil && ok && value == today
}

// syncLastSignIn keeps the saved sign-in day in step with a site reading:
// claimed records today, while an unclaimed reading clears a stale claim
// dated today so it cannot block the next check or sign-in.
func (v *View) syncLastSignIn(claimed bool, today string) {
	if v.SettingsRepo == nil {
		return
	}
	if claimed {
		_ = v.SettingsRepo.Set(repo.LastSignInKey, today)
		return
	}
	if value, ok, err := v.SettingsRepo.Get(repo.LastSignInKey); err == nil &&
		ok && value == today {
		_ = v.SettingsRepo.Set(repo.LastSignInKey, "")
	}
}

// autoSignInLoop runs the daily check at start and then every half hour, so
// an app left open across midnight picks up the new day. The check touches
// only the local record once today is known; when it is stale or a claim is
// still due, the work runs in the background.
func (v *View) autoSignInLoop() {
	ticker := time.NewTicker(autoSignInCheckInterval)
	defer ticker.Stop()

	for {
		v.maybeAutoSignIn()
		<-ticker.C
	}
}

// maybeAutoSignIn starts the background daily work when it is due. A
// confirmed claim for today only resets the failure state and makes sure the
// saved sign-in day matches; otherwise, when signed in and not waiting for
// a backoff, auto check-in claims today's bonus and a stale reading with the
// switch off is refreshed from the site.
func (v *View) maybeAutoSignIn() {
	today := time.Now().Format("2006-01-02")

	if v.SettingsRepo == nil {
		return
	}
	if v.dailyClaimedLocally() {
		// Today's claim is confirmed; a missing or stale saved day is
		// repaired here, and any failure state belongs to an earlier check.
		v.syncLastSignIn(true, today)
		v.resetAutoSignInBackoff()
		return
	}

	v.webMu.Lock()
	enabled := v.autoSignInOn
	cookie := v.webCookie
	proxy := v.webProxy
	busy := v.webBusy
	failDay := v.autoSignInFailDay
	retryAt := v.autoSignInRetryAt
	knownToday := v.webDailyKnown && v.webDailyDate == today
	v.webMu.Unlock()

	if cookie == "" || busy {
		return
	}
	backedOff := failDay == today && time.Now().Before(retryAt)
	switch decideDailyCheck(enabled, knownToday, backedOff) {
	case dailyCheckStatus:
		go v.checkDailyStatus(proxy)
	case dailyCheckSignIn:
		go v.runSignIn(proxy, true)
	}
}

// checkDailyStatus reads today's check-in state without claiming it. It
// runs when automatic check-in is off and the saved reading is stale, so
// the sidebar and settings card show the site's real state for the new day.
func (v *View) checkDailyStatus(proxy string) {
	v.webMu.Lock()
	if v.webBusy {
		v.webMu.Unlock()
		return
	}
	cookie := v.webCookie
	v.webBusy = true
	epoch := v.webEpoch
	v.webMu.Unlock()

	if cookie == "" {
		v.finishWeb("", "请先完成网页登录", false)
		v.invalidate()
		return
	}

	session, err := api.NewWebSession(proxy, cookie)
	if err != nil {
		v.recordAutoSignInFailure()
		v.finishWeb("", "创建网页会话失败", false)
		v.invalidate()
		return
	}

	claimed, days, err := session.DailyStatus()
	if err != nil {
		if v.webEpochCurrent(epoch) {
			if !errors.Is(err, api.ErrWebSignedOut) {
				v.recordAutoSignInFailure()
			}
			v.webRequestFailed(err, "读取签到状态失败")
		}
		return
	}
	if !v.webEpochCurrent(epoch) {
		return
	}
	v.saveWebCookie(session.CookieHeader())

	today := time.Now().Format("2006-01-02")
	v.webMu.Lock()
	v.webBusy = false
	v.webDailyClaimed = claimed
	v.webDailyDays = days
	v.webDailyDate = today
	v.webDailyKnown = true
	v.webNotice = "签到状态已更新"
	v.webNoticeOK = true
	v.autoSignInFailDay = ""
	v.autoSignInFails = 0
	v.autoSignInRetryAt = time.Time{}
	v.webMu.Unlock()
	v.syncLastSignIn(claimed, today)
	v.saveWebStatus()
	v.invalidate()
}

// resetAutoSignInBackoff clears the failure state once a check succeeds.
func (v *View) resetAutoSignInBackoff() {
	v.webMu.Lock()
	v.autoSignInFailDay = ""
	v.autoSignInFails = 0
	v.autoSignInRetryAt = time.Time{}
	v.webMu.Unlock()
}

// recordAutoSignInFailure moves the next automatic attempt back: the first
// failure waits half an hour, then an hour, two hours, and four hours after
// that, so a broken page or session is retried a few times a day.
func (v *View) recordAutoSignInFailure() {
	now := time.Now()
	today := now.Format("2006-01-02")

	v.webMu.Lock()
	defer v.webMu.Unlock()
	if v.autoSignInFailDay != today {
		v.autoSignInFailDay = today
		v.autoSignInFails = 0
	}
	v.autoSignInFails++
	backoff := autoSignInCheckInterval << (v.autoSignInFails - 1)
	if backoff <= 0 || backoff > autoSignInMaxBackoff {
		backoff = autoSignInMaxBackoff
	}
	v.autoSignInRetryAt = now.Add(backoff)
}

// maybeRefreshWebStatus reads the balance and today's check-in state once
// when the member is signed in through the web login and the balance is still
// unknown, so the profile page and the sidebar card can show it.
func (v *View) maybeRefreshWebStatus() {
	v.webMu.Lock()
	fetch := v.webCookie != "" && v.webBalance == "" && !v.webBusy && !v.webBalanceRequested
	if fetch {
		v.webBalanceRequested = true
	}
	proxy := v.webProxy
	v.webMu.Unlock()

	if fetch {
		go v.refreshWebStatus(proxy)
	}
}

// signInNow claims the daily bonus for the manual check-in button.
func (v *View) signInNow(proxy string) {
	v.runSignIn(proxy, false)
}

// runSignIn detects today's state from the mission page and claims the
// bonus when it is still unclaimed, then reads the balance, in the
// background. The page read is the detection step: a claimed day stops
// there, otherwise the one-time code on that same page redeems the bonus,
// so the manual button and the automatic check-in share one path. auto
// marks background attempts, whose failures wait for the backoff.
func (v *View) runSignIn(proxy string, auto bool) {
	today := time.Now().Format("2006-01-02")

	// Today's claim is already confirmed locally, so claiming again would
	// only spend requests on a bonus the site has given out.
	if v.dailyClaimedLocally() {
		v.syncLastSignIn(true, today)
		v.resetAutoSignInBackoff()
		v.setWebNotice("今天已经签到过了", true)
		v.invalidate()
		return
	}

	v.webMu.Lock()
	if v.webBusy {
		v.webMu.Unlock()
		return
	}
	cookie := v.webCookie
	v.webBusy = true
	v.webBalanceRequested = true
	epoch := v.webEpoch
	v.webMu.Unlock()

	if cookie == "" {
		v.finishWeb("", "请先完成网页登录", false)
		v.invalidate()
		return
	}

	session, err := api.NewWebSession(proxy, cookie)
	if err != nil {
		if auto {
			v.recordAutoSignInFailure()
		}
		v.finishWeb("", "创建网页会话失败", false)
		v.invalidate()
		return
	}

	already, days, err := session.SignIn()
	if err != nil {
		if v.webEpochCurrent(epoch) {
			if auto && !errors.Is(err, api.ErrWebSignedOut) {
				v.recordAutoSignInFailure()
			}
			v.webRequestFailed(err, "签到失败")
		}
		return
	}

	balance, _ := session.Balance()
	if !v.webEpochCurrent(epoch) {
		return // the session was replaced or dropped while signing in
	}
	v.saveWebCookie(session.CookieHeader())
	v.syncLastSignIn(true, today)

	notice := "签到成功"
	if already {
		notice = "今天已经签到过了"
	}
	if days > 0 {
		notice += fmt.Sprintf("，已连续 %d 天", days)
	}

	v.webMu.Lock()
	v.webBusy = false
	if balance != "" {
		v.webBalance = balance
	}
	v.webDailyClaimed = true
	v.webDailyDays = days
	v.webDailyDate = today
	v.webDailyKnown = true
	v.webNotice = notice
	v.webNoticeOK = true
	v.autoSignInFailDay = ""
	v.autoSignInFails = 0
	v.autoSignInRetryAt = time.Time{}
	v.webMu.Unlock()
	v.saveWebStatus()
	v.invalidate()
}

// refreshWebStatus reads the coin balance and today's check-in state from
// the site with the saved cookie, in the background. It runs when today's
// state is not known yet or when the member asks for a fresh reading, so a
// bonus claimed in a browser is picked up too.
func (v *View) refreshWebStatus(proxy string) {
	v.webMu.Lock()
	if v.webBusy {
		// Another request was already running when this one was queued;
		// clear the guard so the balance is asked for again once it ends.
		v.webBalanceRequested = false
		v.webMu.Unlock()
		return
	}
	cookie := v.webCookie
	v.webBusy = true
	v.webBalanceRequested = true
	epoch := v.webEpoch
	v.webMu.Unlock()
	// Redraw at once so the refresh control can show that work has started.
	v.invalidate()

	if cookie == "" {
		v.finishWeb("", "请先完成网页登录", false)
		v.invalidate()
		return
	}

	session, err := api.NewWebSession(proxy, cookie)
	if err != nil {
		v.finishWeb("", "创建网页会话失败", false)
		v.invalidate()
		return
	}

	balance, balanceErr := session.Balance()
	if errors.Is(balanceErr, api.ErrWebSignedOut) {
		if v.webEpochCurrent(epoch) {
			v.webRequestFailed(api.ErrWebSignedOut, "")
		}
		return
	}
	claimed, days, dailyErr := session.DailyStatus()
	if errors.Is(dailyErr, api.ErrWebSignedOut) {
		if v.webEpochCurrent(epoch) {
			v.webRequestFailed(api.ErrWebSignedOut, "")
		}
		return
	}
	if !v.webEpochCurrent(epoch) {
		return
	}
	v.saveWebCookie(session.CookieHeader())

	today := time.Now().Format("2006-01-02")
	v.webMu.Lock()
	v.webBusy = false
	if balanceErr == nil {
		v.webBalance = balance
	}
	if dailyErr == nil {
		v.webDailyClaimed = claimed
		v.webDailyDays = days
		v.webDailyDate = today
		v.webDailyKnown = true
		if claimed {
			v.autoSignInFailDay = ""
			v.autoSignInFails = 0
			v.autoSignInRetryAt = time.Time{}
		}
	}
	switch {
	case balanceErr != nil && dailyErr != nil:
		v.webNotice = "读取余额和签到状态失败：" + balanceErr.Error()
		v.webNoticeOK = false
	case balanceErr != nil:
		v.webNotice = "读取余额失败：" + balanceErr.Error()
		v.webNoticeOK = false
	case dailyErr != nil:
		v.webNotice = "读取签到状态失败：" + dailyErr.Error()
		v.webNoticeOK = false
	default:
		v.webNotice = "余额和签到状态已更新"
		v.webNoticeOK = true
	}
	v.webMu.Unlock()
	if dailyErr == nil {
		// The site is the source of truth for today's claim: a claimed page
		// records today, and an unclaimed one clears a stale saved claim so
		// the automatic check-in is not blocked by it.
		v.syncLastSignIn(claimed, today)
	}
	v.saveWebStatus()
	if dailyErr == nil && !claimed {
		// A fresh reading that today is still unclaimed is the moment the
		// automatic check-in should act, if it is enabled.
		v.maybeAutoSignIn()
	}
	v.invalidate()
}

// onWebLogin takes the cookie the login window captured and reads the
// balance with it, which also proves the session works.
func (v *View) onWebLogin(cookie, proxy string) {
	if cookie == "" {
		v.setWebNotice("未能打开登录页或取得 Cookie，请检查网络、代理与 WebView2 运行时后重试", false)
		v.invalidate()
		return
	}

	v.saveWebCookie(cookie)
	v.webMu.Lock()
	v.webBalance = ""
	v.webBusy = false
	v.webDailyClaimed = false
	v.webDailyDays = 0
	v.webDailyDate = ""
	v.webDailyKnown = false
	v.webMu.Unlock()
	v.resetAutoSignInBackoff()
	v.clearSavedWebStatus()
	v.setWebNotice("登录成功，正在读取余额和签到状态…", true)
	go v.refreshWebStatus(proxy)
	v.invalidate()
	invalidateTopicWindow()
}

// clearWebSession signs the saved session out and deletes the site's cookies
// from the app's web views, so the next login starts fresh.
func (v *View) clearWebSession() {
	v.forgetWebCookie()
	v.webMu.Lock()
	v.webBalance = ""
	v.webBusy = false
	v.webBalanceRequested = false
	v.webDailyClaimed = false
	v.webDailyDays = 0
	v.webDailyDate = ""
	v.webDailyKnown = false
	v.webMu.Unlock()
	v.resetAutoSignInBackoff()
	v.clearSavedWebStatus()
	if v.SettingsRepo != nil {
		_ = v.SettingsRepo.Set(repo.LastSignInKey, "")
	}
	v.setWebNotice("已退出网页登录", true)

	go func() {
		cookies, err := mygo.Cookies.List(mygo.CookieFilter{Domain: "v2ex.com"})
		if err != nil {
			return
		}
		for _, c := range cookies {
			_ = mygo.Cookies.Delete(c)
		}
	}()

	v.invalidate()
	invalidateTopicWindow()
}

// applyAutoSignIn saves the switch and runs today's check-in when it is
// turned on and today is still unclaimed.
func (v *View) applyAutoSignIn() {
	value := "0"
	if v.AutoSignIn {
		value = "1"
	}
	_ = v.SettingsRepo.Set(repo.AutoSignInKey, value)

	v.webMu.Lock()
	v.autoSignInOn = v.AutoSignIn
	enabled := v.AutoSignIn
	cookie := v.webCookie
	v.webMu.Unlock()

	if enabled && cookie != "" {
		// Turning the switch on checks today's state at once; clearing the
		// backoff makes that check happen now rather than after a wait meant
		// for a failing page. maybeAutoSignIn skips a confirmed claim and
		// launches the claim in the background otherwise.
		v.resetAutoSignInBackoff()
		v.maybeAutoSignIn()
	}

	v.ShowToast("每日自动签到设置已更新")
	v.invalidate()
}

// webSessionCard edits the web session: the login, the daily check-in, the
// balance and the automatic check-in switch.
func (v *View) webSessionCard(c *ui.Context) {
	t := c.Theme()
	cookie, balance, busy, notice, noticeOK := v.webSnapshot()
	dailyClaimed, dailyDays, dailyKnown := v.webDailySnapshot()

	status, statusColor := "未登录", t.TextMuted
	if cookie != "" {
		status, statusColor = "已登录", t.Success
	}

	dailyValue, dailyColor := "—", t.TextMuted
	switch {
	case cookie == "":
		dailyValue = "未登录"
	case !dailyKnown:
		if busy {
			dailyValue = "检查中…"
		} else {
			dailyValue = "状态未知"
		}
	case dailyClaimed:
		dailyValue = "已签到"
		if dailyDays > 0 {
			dailyValue += fmt.Sprintf(" · 连续 %d 天", dailyDays)
		}
		dailyColor = t.Success
	default:
		dailyValue = "未签到"
		dailyColor = t.Warning
	}
	balanceValue := balance
	if balanceValue == "" {
		balanceValue = "—"
	}

	settingCardShell(c, icons.User, "V2EX 网页登录",
		"用于每日签到和铜币余额；Cookie 以 Windows DPAPI 加密保存在本机",
		func() { settingStatusPill(c, status, statusColor) },
		func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				// Two stat tiles give balance and check-in state a clear
				// structure instead of loose label-value lines.
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					webStatTile(c, "金币余额", balanceValue, t.Text)
					webStatTile(c, "今日签到", dailyValue, dailyColor)
				})

				ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
					label := "网页登录"
					if cookie != "" {
						label = "重新登录"
					}
					v.webActionButton(c, label, func() {
						proxy := v.ProxyURL
						OpenWebLoginWindow(func(cookie string) {
							v.onWebLogin(cookie, proxy)
						})
					})
					if cookie != "" {
						v.webActionButton(c, "签到", func() {
							go v.signInNow(v.ProxyURL)
						})
						v.webActionButton(c, "刷新状态", func() {
							go v.refreshWebStatus(v.ProxyURL)
						})
						v.webActionButton(c, "退出登录", v.clearWebSession)
					}
				})

				ui.Box(c).FillWidth().Height(1).Background(t.Border.Alpha(0.2))

				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, "每日自动签到").FontSize(12.5).FontWeight(600).TextColor(t.Text)
						ui.Text(c, "启动时检查当天是否已领取").
							FontSize(11).TextColor(t.TextMuted)
					})

					toggle := ui.Switch(c, &v.AutoSignIn).Label("每日自动签到")
					if toggle.Changed() {
						v.applyAutoSignIn()
					}
				})

				if busy {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Spinner(c).Label("正在请求 V2EX")
						ui.Text(c, "正在请求 V2EX…").FontSize(11).TextColor(t.TextMuted)
					})
				}
				if notice != "" {
					color := t.Accent
					if !noticeOK {
						color = t.Warning
					}
					ui.Text(c, notice).FontSize(11).TextColor(color)
				}
			})
		})
}

// webStatTile is one compact readout box in the web session card.
func webStatTile(c *ui.Context, label, value string, color ui.Color) {
	t := c.Theme()
	ui.Column(c).Grow(1).Padding(10, 12).Radius(9).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.28)).
		Gap(4).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, value).FontSize(12.5).FontWeight(600).TextColor(color)
	})
}

// webActionButton is one small action of the web session card.
func (v *View) webActionButton(c *ui.Context, label string, action func()) {
	t := c.Theme()
	button := ui.ButtonBase(c).Label(label).
		Height(32).
		Padding(0, 12).
		Radius(7).
		Cursor(ui.CursorPointer).
		Background(t.Background).
		Border(1, t.Border.Alpha(0.4)).
		Center()
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		if button.Hovered() {
			p.Fill(r, t.SurfaceHover, 7)
		}
	})
	button.Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(t.Text)
	}).OnClick(action)
}
