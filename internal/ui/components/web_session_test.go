package components

import (
	"testing"
	"time"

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
