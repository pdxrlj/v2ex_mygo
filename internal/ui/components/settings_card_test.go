package components

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

// TestSettingsCardsRenderAndApplyProxy checks that the restyled settings
// page keeps its control labels, status capsules and proxy apply flow.
func TestSettingsCardsRenderAndApplyProxy(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	settings := repo.NewSettings(conn)

	client, err := api.NewClientWithToken("tok-1234567890abcd")
	if err != nil {
		t.Fatalf("NewClientWithToken: %v", err)
	}
	v := &View{
		SettingsRepo:     settings,
		_client:          client,
		ProxyInput:       "127.0.0.1:7890",
		nodesLoaded:      true,
		notifPollEnabled: true,
		notifPollSeconds: 60,
		subPollSeconds:   1800,
		webCookie:        "A2=test-cookie",
		webBalance:       "1 金币 · 20 铜币",
		webDailyDate:     time.Now().Format("2006-01-02"),
		webDailyKnown:    true,
		webDailyClaimed:  true,
		webDailyDays:     3,
		AutoSignIn:       true,
		AIBaseURLInput:   "https://api.example.com/v1",
		AIModelInput:     "gpt-4o-mini",
		AIBaseURL:        "https://api.example.com/v1",
		AIModel:          "gpt-4o-mini",
	}

	tt := ui.NewTester(v.settingsPanel, 1100, 2600)
	for _, want := range []string{
		"系统设置", "Personal Access Token", "已配置 · tok-…abcd",
		"代理地址", "直连", "每日自动签到", "已签到 · 连续 3 天",
		"定时刷新通知", "主题订阅", "开机启动", "软件更新", "节点缓存",
	} {
		if !tt.HasText(want) {
			t.Errorf("settings panel missing text %q", want)
		}
	}
	for _, label := range []string{"应用代理", "应用 Token", "显示 Token", "保存配置", "检查更新"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("settings panel missing control %q", label)
		}
	}

	if err := tt.Click("应用代理"); err != nil {
		t.Fatalf("click 应用代理: %v", err)
	}
	tt.Frame()
	if v.ProxyURL != "http://127.0.0.1:7890" {
		t.Fatalf("ProxyURL = %q, want normalized http://127.0.0.1:7890", v.ProxyURL)
	}
	if saved, ok, err := settings.Get(repo.ProxyKey); err != nil || !ok || saved != v.ProxyURL {
		t.Fatalf("saved proxy = (%q, %v, %v), want %q", saved, ok, err, v.ProxyURL)
	}
	if !tt.HasText("代理已启用") {
		t.Errorf("proxy status capsule did not update to 代理已启用")
	}
}

// TestRenderSettingsPanelPreview writes full-page dark and light previews
// plus a crisp close-up of the top cards to .screenshots for visual review.
func TestRenderSettingsPanelPreview(t *testing.T) {
	for _, dark := range []bool{true, false} {
		name := "light"
		theme := ui.LightTheme()
		if dark {
			name = "dark"
			theme = ui.DarkTheme()
		}
		client, err := api.NewClientWithToken("tok-1234567890abcd")
		if err != nil {
			t.Fatalf("NewClientWithToken: %v", err)
		}
		v := &View{
			_client:          client,
			ProxyURL:         "http://127.0.0.1:7890",
			ProxyInput:       "http://127.0.0.1:7890",
			TokenInput:       "tok-1234567890abcd",
			nodesLoaded:      true,
			notifPollEnabled: true,
			notifPollSeconds: 120,
			subPollSeconds:   1800,
			webCookie:        "A2=test-cookie",
			webBalance:       "12 金币 · 30 银币",
			webDailyDate:     time.Now().Format("2006-01-02"),
			webDailyKnown:    true,
			webDailyClaimed:  true,
			webDailyDays:     7,
			AutoSignIn:       true,
			AutoStart:        true,
			AIBaseURL:        "https://api.example.com/v1",
			AIBaseURLInput:   "https://api.example.com/v1",
			AIAPIKeyInput:    "sk-example-key",
			AIModel:          "gpt-4o-mini",
			AIModelInput:     "gpt-4o-mini",
		}
		v.upd.checked = true

		render := func(height int, zoom float32, fn func(c *ui.Context)) string {
			out := ui.Render(func(c *ui.Context) {
				c.SetTheme(theme)
				ui.Column(c).Fill().Background(theme.Surface).Padding(20).Children(func() {
					fn(c)
				})
			}, 1060, height, zoom)
			path := filepath.Join("..", "..", "..", ".screenshots", "settings-panel-"+name+".png")
			if zoom > 1 {
				path = filepath.Join("..", "..", "..", ".screenshots", "settings-panel-top-"+name+".png")
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			f, err := os.Create(path)
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			defer f.Close()
			if err := png.Encode(f, out); err != nil {
				t.Fatalf("encode: %v", err)
			}
			return path
		}
		render(2060, 1, v.settingsPanel)
		render(620, 2, v.settingsPanel)
	}
}
