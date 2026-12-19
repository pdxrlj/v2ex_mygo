package components

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database/repo"
)

// TestNotificationTopic checks that the topic link of a reminder's HTML is
// read back as its id and title.
func TestNotificationTopic(t *testing.T) {
	text := `<a href="/member/immango" target="_blank"><strong>immango</strong></a>` +
		` 在 <a href="/t/1133733#reply3" class="topic-link">各位大佬，` +
		`目前语音识别最好的模型是那个</a> 里回复了你`

	id, title := notificationTopic(text)
	if id != 1133733 {
		t.Errorf("topic id = %d, want 1133733", id)
	}
	if title != "各位大佬，目前语音识别最好的模型是那个" {
		t.Errorf("topic title = %q", title)
	}

	// A reminder without a topic link names no topic.
	if id, title := notificationTopic("系统提醒"); id != 0 || title != "" {
		t.Errorf("reminder without a link = (%d, %q), want (0, \"\")", id, title)
	}
}

// TestUnreadNotifications checks that only reminders newer than the read id
// count as unread.
func TestUnreadNotifications(t *testing.T) {
	v := &View{
		notifications: []api.Notification{{ID: 10}, {ID: 9}, {ID: 5}},
		notifSeenID:   9,
	}
	if got := v.unreadNotifications(); got != 1 {
		t.Errorf("unreadNotifications() = %d, want 1", got)
	}

	v.notifSeenID = 10
	if got := v.unreadNotifications(); got != 0 {
		t.Errorf("unreadNotifications() after reading all = %d, want 0", got)
	}
}

// TestUnreadNotificationLabel checks the badge text, capped at "9+".
func TestUnreadNotificationLabel(t *testing.T) {
	cases := map[int]string{0: "", 3: "3", 9: "9", 10: "9+"}
	for n, want := range cases {
		if got := unreadNotificationLabel(n); got != want {
			t.Errorf("unreadNotificationLabel(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestNotificationIntervalLabel checks the units the interval chips show.
func TestNotificationIntervalLabel(t *testing.T) {
	cases := map[int]string{
		60:   "1 分钟",
		120:  "2 分钟",
		600:  "10 分钟",
		1800: "30 分钟",
		3600: "1 小时",
		90:   "90 秒",
	}
	for seconds, want := range cases {
		if got := notificationIntervalLabel(seconds); got != want {
			t.Errorf("notificationIntervalLabel(%d) = %q, want %q", seconds, got, want)
		}
	}
}

// TestOpeningMessagesMarksLoadedRemindersRead checks that viewing the messages
// page clears unread state and persists it immediately.
func TestOpeningMessagesMarksLoadedRemindersRead(t *testing.T) {
	settings := openAITestSettings(t)
	v := &View{
		SettingsRepo: settings,
		notifications: []api.Notification{
			{ID: 30}, {ID: 29}, {ID: 12},
		},
		notifSeenID:  12,
		notifSeenSet: true,
	}
	if got := v.unreadNotifications(); got != 2 {
		t.Fatalf("unread before opening messages = %d, want 2", got)
	}

	v.setNav("messages")

	if got := v.unreadNotifications(); got != 0 {
		t.Errorf("unread after opening messages = %d, want 0", got)
	}
	if got := v.notificationSeenID(); got != 30 {
		t.Errorf("seen id after opening messages = %d, want 30", got)
	}
	raw, ok, err := settings.Get(repo.NotificationsSeenKey)
	if err != nil || !ok || raw != "30" {
		t.Errorf("stored read marker = %q, ok=%v, err=%v; want 30", raw, ok, err)
	}
	v.notifMu.Lock()
	viewing := v.notifViewing
	v.notifMu.Unlock()
	if !viewing {
		t.Error("opening messages did not mark the page as being viewed")
	}

	v.setNav("nodes")
	v.notifMu.Lock()
	viewing = v.notifViewing
	v.notifMu.Unlock()
	if viewing {
		t.Error("leaving messages left the page marked as being viewed")
	}
}

// TestFetchNotificationsReadStateByPage checks that a poll arriving while the
// messages page is open marks new reminders read, while a poll for a page the
// member is not viewing leaves them unread.
func TestFetchNotificationsReadStateByPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/notifications" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"success":true,"result":[{"id":41},{"id":40}]}`)
	}))
	defer srv.Close()
	client, err := api.NewClientWithToken("test-token")
	if err != nil {
		t.Fatalf("api.NewClientWithToken: %v", err)
	}
	client.SetBaseURL(srv.URL + "/api")

	t.Run("messages page open", func(t *testing.T) {
		settings := openAITestSettings(t)
		v := &View{
			SettingsRepo: settings,
			_client:      client,
			Nav:          "messages",
			notifViewing: true,
			notifSeenID:  39,
			notifSeenSet: true,
		}
		v.fetchNotifications()

		if v.notifErr != "" {
			t.Fatalf("fetch error = %q", v.notifErr)
		}
		if got := v.unreadNotifications(); got != 0 {
			t.Errorf("unread while viewing messages = %d, want 0", got)
		}
		if got := v.notificationSeenID(); got != 41 {
			t.Errorf("seen id = %d, want 41", got)
		}
		raw, ok, err := settings.Get(repo.NotificationsSeenKey)
		if err != nil || !ok || raw != "41" {
			t.Errorf("stored read marker = %q, ok=%v, err=%v; want 41", raw, ok, err)
		}
	})

	t.Run("messages page closed", func(t *testing.T) {
		settings := openAITestSettings(t)
		v := &View{
			SettingsRepo: settings,
			_client:      client,
			Nav:          "nodes",
			notifSeenID:  39,
			notifSeenSet: true,
		}
		v.fetchNotifications()

		if v.notifErr != "" {
			t.Fatalf("fetch error = %q", v.notifErr)
		}
		if got := v.unreadNotifications(); got != 2 {
			t.Errorf("unread away from messages = %d, want 2", got)
		}
		if got := v.notificationSeenID(); got != 39 {
			t.Errorf("seen id away from messages = %d, want 39 kept", got)
		}
		if _, ok, _ := settings.Get(repo.NotificationsSeenKey); ok {
			t.Error("a fetch for a page not being viewed stored a read marker")
		}
	})
}
