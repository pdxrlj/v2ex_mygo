package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestSidebarDailyCardShowsBalanceAndStatus checks that the card at the
// bottom of the navigation rail shows the coin balance and names today's
// check-in state without starting a request.
func TestSidebarDailyCardShowsBalanceAndStatus(t *testing.T) {
	v := &View{
		webCookie:       "A2=test",
		webBalance:      "12 铜币",
		webDailyDate:    time.Now().Format("2006-01-02"),
		webDailyKnown:   true,
		webDailyClaimed: true,
		webDailyDays:    3,
	}

	tt := ui.NewTester(v.sidebarDailyCard, 220, 200)
	for _, want := range []string{"金币余额", "12 铜币", "今日签到", "已签到", "已连续签到 3 天", "刷新"} {
		if !tt.HasText(want) {
			t.Errorf("card is missing %q, got %q", want, tt.Texts())
		}
	}
}

// TestSidebarDailyCardSignedOutOffersLogin checks that a signed-out member
// gets a login action instead of check-in and refresh.
func TestSidebarDailyCardSignedOutOffersLogin(t *testing.T) {
	v := &View{}

	tt := ui.NewTester(v.sidebarDailyCard, 220, 200)
	for _, want := range []string{"未登录", "网页登录"} {
		if !tt.HasText(want) {
			t.Errorf("card is missing %q, got %q", want, tt.Texts())
		}
	}
	if tt.HasText("刷新") {
		t.Errorf("signed-out card should not offer refresh, got %q", tt.Texts())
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
