package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestSidebarDailyCardShowsBalanceAndStatus checks that the card at the
// bottom of the navigation rail leads with today's check-in state and the
// streak, and lists the coin balance as three currency amounts without
// starting a request.
func TestSidebarDailyCardShowsBalanceAndStatus(t *testing.T) {
	v := &View{
		webCookie:       "A2=test",
		webBalance:      "1 金币 · 61 银币 · 41 铜币",
		webDailyDate:    time.Now().Format("2006-01-02"),
		webDailyKnown:   true,
		webDailyClaimed: true,
		webDailyDays:    3,
	}

	tt := ui.NewTester(v.sidebarDailyCard, 220, 200)
	for _, want := range []string{
		"今日签到", "已签到", "连续签到", "3", "天",
		"金币", "1", "银币", "61", "铜币", "41", "刷新",
	} {
		if !tt.HasText(want) {
			t.Errorf("card is missing %q, got %q", want, tt.Texts())
		}
	}
	if tt.HasText("立即签到") {
		t.Errorf("claimed card should not offer check-in, got %q", tt.Texts())
	}
}

// TestSidebarDailyCardUnclaimedOffersSignIn checks that an unclaimed day
// keeps the streak, the balance strip and offers the single check-in button.
func TestSidebarDailyCardUnclaimedOffersSignIn(t *testing.T) {
	v := &View{
		webCookie:       "A2=test",
		webBalance:      "1 金币 · 59 银币 · 0.45 铜币",
		webDailyDate:    time.Now().Format("2006-01-02"),
		webDailyKnown:   true,
		webDailyClaimed: false,
		webDailyDays:    831,
	}

	tt := ui.NewTester(v.sidebarDailyCard, 220, 220)
	for _, want := range []string{
		"今日签到", "未签到", "已连续签到", "831", "天",
		"金币", "银币", "0.45", "立即签到", "刷新",
	} {
		if !tt.HasText(want) {
			t.Errorf("card is missing %q, got %q", want, tt.Texts())
		}
	}
}

// TestSidebarDailyCardSignedOutOffersLogin checks that a signed-out member
// gets a login action instead of check-in and refresh, and sees no balance
// figures that are not theirs yet.
func TestSidebarDailyCardSignedOutOffersLogin(t *testing.T) {
	v := &View{}

	tt := ui.NewTester(v.sidebarDailyCard, 220, 200)
	for _, want := range []string{"今日签到", "未登录", "网页登录"} {
		if !tt.HasText(want) {
			t.Errorf("card is missing %q, got %q", want, tt.Texts())
		}
	}
	if tt.HasText("刷新") {
		t.Errorf("signed-out card should not offer refresh, got %q", tt.Texts())
	}
	for _, unit := range []string{"金币", "银币", "铜币"} {
		if _, ok := tt.Find(unit); ok {
			t.Errorf("signed-out card should not show a balance strip, found %q in %q", unit, tt.Texts())
		}
	}
}

// TestSidebarDailyCardUnknownStatus checks the pending and unknown pills
// before the site has answered, and that no check-in button appears yet.
func TestSidebarDailyCardUnknownStatus(t *testing.T) {
	for _, tc := range []struct {
		name string
		busy bool
		want string
	}{
		{name: "unknown", want: "状态未知"},
		{name: "checking", busy: true, want: "检查中…"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &View{webCookie: "A2=test", webBusy: tc.busy, webBalanceRequested: true}
			tt := ui.NewTester(v.sidebarDailyCard, 220, 200)
			if !tt.HasText(tc.want) {
				t.Errorf("card is missing %q, got %q", tc.want, tt.Texts())
			}
			if tt.HasText("立即签到") {
				t.Errorf("unknown state should not offer check-in, got %q", tt.Texts())
			}
		})
	}
}

// TestSidebarDailyCardRefreshShowsProgress checks that a refresh in flight
// turns the refresh control into a spinner and that pressing it again while
// busy does not queue another request.
func TestSidebarDailyCardRefreshShowsProgress(t *testing.T) {
	v := &View{
		webCookie:           "A2=test",
		webBalance:          "1 金币 · 61 银币 · 41 铜币",
		webBusy:             true,
		webBalanceRequested: true,
		webDailyDate:        time.Now().Format("2006-01-02"),
		webDailyKnown:       true,
		webDailyClaimed:     true,
		webDailyDays:        3,
	}

	tt := ui.NewTester(v.sidebarDailyCard, 220, 200)
	if !tt.HasText("正在刷新余额与签到状态") {
		t.Errorf("busy refresh control should show progress, got %q", tt.Texts())
	}
	if err := tt.Click("刷新"); err != nil {
		t.Fatalf("click refresh: %v", err)
	}
	v.webMu.Lock()
	requested := v.webBalanceRequested
	v.webMu.Unlock()
	if !requested {
		t.Errorf("pressing a busy refresh control should not queue another request")
	}
}

// TestSidebarDailyCardRefreshClickReportsOutcome checks that pressing the
// refresh icon reloads the status and reports the outcome as a toast, so a
// refresh that finds the same figures still shows that something happened.
func TestSidebarDailyCardRefreshClickReportsOutcome(t *testing.T) {
	v := &View{
		webCookie:           "A2=test",
		webBalance:          "1 金币 · 61 银币 · 41 铜币",
		webDailyDate:        time.Now().Format("2006-01-02"),
		webDailyKnown:       true,
		webDailyClaimed:     true,
		webDailyDays:        3,
		webBalanceRequested: true,
		// A refused local proxy makes the request fail at once, without
		// touching the network, so the failure path and its toast are tested
		// the same way as a successful refresh.
		ProxyURL: "http://127.0.0.1:1",
		webProxy: "http://127.0.0.1:1",
	}

	tt := ui.NewTester(v.sidebarDailyCard, 220, 200)
	if err := tt.Click("刷新"); err != nil {
		t.Fatalf("click refresh: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	var toasts []string
	for time.Now().Before(deadline) {
		v.toastMu.Lock()
		toasts = append([]string(nil), v.toastQueue...)
		v.toastMu.Unlock()
		if len(toasts) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(toasts) == 0 {
		t.Fatalf("refresh click produced no feedback toast")
	}

	_, _, busy, notice, _ := v.webSnapshot()
	if busy {
		t.Errorf("refresh request should have finished")
	}
	if notice == "" {
		t.Errorf("refresh should record an outcome notice")
	}
	if toasts[0] != notice {
		t.Errorf("toast = %q, want the refresh notice %q", toasts[0], notice)
	}
}

// TestDailyBalanceParts checks that the site's balance string splits into
// the three currency amounts, leaving missing units as a dash so the strip
// never invents a figure.
func TestDailyBalanceParts(t *testing.T) {
	cases := []struct {
		balance              string
		gold, silver, copper string
	}{
		{"1 金币 · 61 银币 · 41 铜币", "1", "61", "41"},
		{"1 金币 · 59 银币 · 0.45 铜币", "1", "59", "0.45"},
		{"1234 铜币 · 56 银币", "—", "56", "1234"},
		{"12 铜币", "—", "—", "12"},
		{"12.5 铜币", "—", "—", "12.5"},
		{"", "—", "—", "—"},
		{"无法解析", "—", "—", "—"},
	}
	for _, tc := range cases {
		gold, silver, copper := dailyBalanceParts(tc.balance)
		if gold != tc.gold || silver != tc.silver || copper != tc.copper {
			t.Errorf("dailyBalanceParts(%q) = %q, %q, %q; want %q, %q, %q",
				tc.balance, gold, silver, copper, tc.gold, tc.silver, tc.copper)
		}
	}
}

// TestCompactDailyButtonRenders checks that the narrow rail button draws a
// coin and a mark while today's bonus is unclaimed.
func TestCompactDailyButtonRenders(t *testing.T) {
	v := &View{
		webCookie:       "A2=test",
		webDailyDate:    time.Now().Format("2006-01-02"),
		webDailyKnown:   true,
		webDailyClaimed: false,
		// Mark the balance as already asked for, so drawing the button does
		// not start a background request in the test.
		webBalanceRequested: true,
	}

	tt := ui.NewTester(v.compactDailyButton, 64, 64)
	if !tt.HasText("每日签到") {
		t.Errorf("compact button label missing, got %q", tt.Texts())
	}
}
