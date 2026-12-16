package components

import (
	"testing"
	"time"

	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

// TestWebSessionCardShowsTodayStatus checks that the card names the site's
// check-in state, and never guesses when it has not been read.
func TestWebSessionCardShowsTodayStatus(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	cases := []struct {
		name    string
		cookie  string
		busy    bool
		date    string
		known   bool
		claimed bool
		days    int
		want    string
	}{
		{name: "claimed", cookie: "A2=test", date: today, known: true, claimed: true, days: 7, want: "已签到 · 连续 7 天"},
		{name: "unclaimed", cookie: "A2=test", date: today, known: true, want: "未签到"},
		{name: "checking", cookie: "A2=test", busy: true, want: "检查中…"},
		{name: "not read", cookie: "A2=test", want: "状态未知"},
		{name: "yesterday", cookie: "A2=test", date: "2000-01-01", known: true, claimed: true, want: "状态未知"},
		{name: "signed out", want: "未登录"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := &View{
				webCookie:       tc.cookie,
				webBalance:      "12 铜币",
				webBusy:         tc.busy,
				webDailyDate:    tc.date,
				webDailyKnown:   tc.known,
				webDailyClaimed: tc.claimed,
				webDailyDays:    tc.days,
			}
			tt := ui.NewTester(v.webSessionCard, 720, 600)
			if !tt.HasText(tc.want) {
				t.Errorf("card texts = %q, want %q", tt.Texts(), tc.want)
			}
		})
	}
}

// TestWebStatusRoundTrip saves today's reading and loads it back, so the
// settings page can show it after a restart without asking the site.
func TestWebStatusRoundTrip(t *testing.T) {
	conn, err := database.Open(t.TempDir() + "/mygo.db")
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	settings := repo.NewSettings(conn)

	today := time.Now().Format("2006-01-02")
	v := &View{
		SettingsRepo:    settings,
		webBalance:      "1 金币 · 59 银币 · 0.45 铜币",
		webDailyDate:    today,
		webDailyKnown:   true,
		webDailyClaimed: true,
		webDailyDays:    9,
	}
	v.saveWebStatus()

	got := loadWebStatus(settings)
	if got.Date != today || !got.Claimed || got.Days != 9 ||
		got.Balance != "1 金币 · 59 银币 · 0.45 铜币" {
		t.Fatalf("loaded web status = %+v", got)
	}
}

// TestLoadWebStatusFallsBackToLastSignIn keeps a check-in made today known
// even when only the daily sign-in day was saved, so the settings page does
// not ask the site again for a claim this app already made.
func TestLoadWebStatusFallsBackToLastSignIn(t *testing.T) {
	conn, err := database.Open(t.TempDir() + "/mygo.db")
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	settings := repo.NewSettings(conn)

	if err := settings.Set(repo.LastSignInKey, "2000-01-01"); err != nil {
		t.Fatalf("Set last_sign_in: %v", err)
	}
	if got := loadWebStatus(settings); got.Date != "" || got.Claimed {
		t.Fatalf("old sign-in should not count as today: %+v", got)
	}

	today := time.Now().Format("2006-01-02")
	if err := settings.Set(repo.LastSignInKey, today); err != nil {
		t.Fatalf("Set last_sign_in: %v", err)
	}
	got := loadWebStatus(settings)
	if got.Date != today || !got.Claimed {
		t.Fatalf("today's sign-in not used as fallback: %+v", got)
	}
}

// TestSetNavSettingsDoesNotRequest ensures opening the settings page never
// starts a network request on its own, even when today's reading is missing;
// the automatic check-in and the manual refresh button handle the site.
func TestSetNavSettingsDoesNotRequest(t *testing.T) {
	v := &View{webCookie: "A2=test"}
	v.setNav("settings")
	time.Sleep(50 * time.Millisecond)

	v.webMu.Lock()
	busy, requested := v.webBusy, v.webBalanceRequested
	v.webMu.Unlock()
	if busy || requested {
		t.Fatalf("opening settings started a request: busy=%v requested=%v", busy, requested)
	}
}

// TestSignInNowSkipsClaimedDay makes sure pressing check-in does not ask the
// site again when today's claim is already saved locally.
func TestSignInNowSkipsClaimedDay(t *testing.T) {
	v := &View{
		webCookie:       "A2=test",
		webDailyDate:    time.Now().Format("2006-01-02"),
		webDailyKnown:   true,
		webDailyClaimed: true,
	}
	v.signInNow("")

	v.webMu.Lock()
	busy, requested, notice := v.webBusy, v.webBalanceRequested, v.webNotice
	v.webMu.Unlock()
	if busy || requested {
		t.Fatalf("claimed day still requested: busy=%v requested=%v", busy, requested)
	}
	if notice != "今天已经签到过了" {
		t.Fatalf("notice = %q, want 今天已经签到过了", notice)
	}
}

// TestAutoSignInRespectsBackoff ensures a failed automatic check-in waits
// before trying again, and a recorded claim stops the loop without a request.
func TestAutoSignInRespectsBackoff(t *testing.T) {
	conn, err := database.Open(t.TempDir() + "/mygo.db")
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	settings := repo.NewSettings(conn)

	v := &View{
		SettingsRepo: settings,
		webCookie:    "A2=test",
		autoSignInOn: true,
	}
	v.recordAutoSignInFailure()
	v.webMu.Lock()
	fails, retryAt := v.autoSignInFails, v.autoSignInRetryAt
	v.webMu.Unlock()
	if fails != 1 || !retryAt.After(time.Now()) || retryAt.After(time.Now().Add(autoSignInMaxBackoff)) {
		t.Fatalf("failure backoff = fails %d retryAt %v", fails, retryAt)
	}

	v.maybeAutoSignIn()
	time.Sleep(50 * time.Millisecond)
	v.webMu.Lock()
	busy := v.webBusy
	v.webMu.Unlock()
	if busy {
		t.Fatalf("backoff did not hold the automatic check-in")
	}

	if err := settings.Set(repo.LastSignInKey, time.Now().Format("2006-01-02")); err != nil {
		t.Fatalf("Set: %v", err)
	}
	v.maybeAutoSignIn()
	v.webMu.Lock()
	fails = v.autoSignInFails
	v.webMu.Unlock()
	if fails != 0 {
		t.Fatalf("recorded claim did not reset the backoff: fails=%d", fails)
	}
}
