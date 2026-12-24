package components

import (
	"path/filepath"
	"testing"

	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

// TestSubscriptionSettingRowIntervalPersists checks that choosing an interval
// chip updates the shown interval, stores it, and wakes the poll loop so the
// new wait takes effect without a restart.
func TestSubscriptionSettingRowIntervalPersists(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	settings := repo.NewSettings(conn)
	subs := repo.NewSubscriptions(conn)
	for i := 1; i <= 4; i++ {
		if err := subs.Add(i, "topic", 0); err != nil {
			t.Fatalf("Add(%d): %v", i, err)
		}
	}
	v := &View{
		SubscriptionsRepo: subs,
		SettingsRepo:      settings,
		subPollSeconds:    defaultSubscriptionPollInterval,
		subWake:           make(chan struct{}, 1),
	}

	tt := ui.NewTester(v.subscriptionSettingRow, 920, 320)
	if !tt.HasText("已订阅 4/5") {
		t.Errorf("header should show the subscribed count, got %q", tt.Texts())
	}
	if !tt.HasText("每 30 分钟检查一次") {
		t.Fatalf("initial interval missing, got %q", tt.Texts())
	}
	if err := tt.Click("订阅查询间隔 10 分钟"); err != nil {
		t.Fatalf("click interval chip: %v", err)
	}
	tt.Frame()
	if !tt.HasText("每 10 分钟检查一次") {
		t.Errorf("interval did not update on screen, got %q", tt.Texts())
	}
	if value, ok, err := settings.Get(repo.SubscriptionPollIntervalKey); err != nil || !ok || value != "600" {
		t.Errorf("saved interval = (%q, %v, %v), want 600", value, ok, err)
	}
	if got := v.subscriptionPollInterval(); got != 600 {
		t.Errorf("applied interval = %d, want 600", got)
	}
	select {
	case <-v.subWake:
	default:
		t.Errorf("changing the interval should wake the subscription poll loop")
	}
}

// TestSubscriptionsPanelNamesCurrentReplies checks that a followed topic's
// row labels its stored reply count as the current total instead of reading
// like a count of new replies, and that the header carries the unread count.
func TestSubscriptionsPanelNamesCurrentReplies(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	subs := repo.NewSubscriptions(conn)
	if err := subs.Add(1, "问与答", 22); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if _, err := subs.ApplyCheck(1, "问与答", 22, ""); err != nil {
		t.Fatalf("ApplyCheck: %v", err)
	}
	if _, err := subs.ApplyCheck(1, "问与答", 23, "alice"); err != nil {
		t.Fatalf("ApplyCheck new reply: %v", err)
	}

	v := &View{
		SubscriptionsRepo: subs,
		SettingsRepo:      repo.NewSettings(conn),
		subPollSeconds:    defaultSubscriptionPollInterval,
	}
	tt := ui.NewTester(v.subscriptionsPanel, 920, 600)
	if !tt.HasText("当前 23 条回复") {
		t.Errorf("row should show the current reply total, got %q", tt.Texts())
	}
	if tt.HasText("上次 23 条回复") {
		t.Errorf("row should not label the total as the last check's replies, got %q", tt.Texts())
	}
	if !tt.HasText("查看订阅通知（1）") {
		t.Errorf("header should show the unread count, got %q", tt.Texts())
	}
}
