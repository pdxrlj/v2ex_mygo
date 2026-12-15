// update_test.go —— 版本比较、进度换算与「软件更新」卡片的渲染
package components

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 版本号统一带 v 前缀显示；空串说明构建里没有版本信息，交给调用方说「开发版」。
func TestVersionLabel(t *testing.T) {
	cases := map[string]string{
		"":         "",
		"   ":      "",
		"0.0.9":    "v0.0.9",
		"v0.0.9":   "v0.0.9",
		"V0.1.0":   "v0.1.0",
		" v1.2.3 ": "v1.2.3",
	}
	for in, want := range cases {
		if got := versionLabel(in); got != want {
			t.Errorf("versionLabel(%q) = %q，应为 %q", in, got, want)
		}
	}
}

// 版本比较决定「要不要提示有新版本」，错一位就会天天催人升级或永远不提示。
func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.0.9", "0.0.9", 0},
		{"v0.0.9", "0.0.9", 0},
		{"0.0.10", "0.0.9", 1},
		{"0.0.9", "0.0.10", -1},
		{"0.1", "0.1.0", 0},    // 缺的段按 0 算
		{"0.10.0", "0.9.0", 1}, // 数字比较，不是字符串比较
		{"1.0.0", "0.99.99", 1},
		{"", "0.0.9", -1},
		{"0.0.9", "", 1},
		// 预发布排在同号正式版之前
		{"0.1.0-beta.1", "0.1.0", -1},
		{"0.1.0", "0.1.0-beta.1", 1},
		{"0.1.0-beta.2", "0.1.0-beta.1", 1},
		// 构建元数据后缀不参与先后
		{"1.0.0+build.2", "1.0.0", 0},
	}
	for _, c := range cases {
		if got := compareVersion(c.a, c.b); got != c.want {
			t.Errorf("compareVersion(%q, %q) = %d，应为 %d", c.a, c.b, got, c.want)
		}
	}
}

// 下载进度只在知道总量时才给百分比，未知时不能假装是 0%。
func TestUpdatePercent(t *testing.T) {
	cases := []struct {
		got, total int64
		want       int
	}{
		{0, 100, 0},
		{1, 100, 1},
		{50, 100, 50},
		{100, 100, 100},
		{150, 100, 100},
		{5, 0, 0},
		{0, 0, 0},
	}
	for _, c := range cases {
		if got := updatePercent(c.got, c.total); got != c.want {
			t.Errorf("updatePercent(%d, %d) = %d，应为 %d", c.got, c.total, got, c.want)
		}
	}
}

// 更新说明截断时不能把汉字切成半个。
func TestClampUpdateNotes(t *testing.T) {
	short := "修复问题"
	if got := clampUpdateNotes("  " + short + "  "); got != short {
		t.Errorf("短说明被改了：%q", got)
	}

	long := strings.Repeat("更新", 600)
	got := clampUpdateNotes(long)
	if !strings.HasPrefix(got, strings.Repeat("更新", 450)) {
		t.Errorf("截断位置不对")
	}
	if !strings.HasSuffix(got, "…完整说明见发布页") {
		t.Errorf("截断后没有指向发布页：%q", got[len(got)-20:])
	}
	if strings.ContainsRune(got, '\uFFFD') {
		t.Errorf("截断切坏了汉字")
	}
}

// 「软件更新」卡片按状态只显示一件事：检查、下载、装好、失败或已是最新。
func TestUpdateSettingCardStates(t *testing.T) {
	cases := []struct {
		name string
		st   updateState
		want []string
	}{
		{"default", updateState{}, []string{"软件更新", "检查更新"}},
		{"checking", updateState{checking: true}, []string{"正在检查更新"}},
		{
			"installing",
			updateState{installing: true, version: "v0.0.10", got: 512 << 10, total: 1 << 20},
			[]string{"正在下载 v0.0.10", "50%"},
		},
		{
			"installed",
			updateState{installed: true, version: "v0.0.10"},
			[]string{"v0.0.10 已就位", "立即重启"},
		},
		{
			"update found",
			updateState{checked: true, version: "v0.0.10", notes: "修复若干问题"},
			[]string{"发现新版本 v0.0.10", "下载并安装", "修复若干问题"},
		},
		{
			"manual update",
			updateState{checked: true, manual: true, version: "v0.0.10"},
			[]string{"当前构建需手动下载", "打开发布页"},
		},
		{
			"check failed",
			updateState{checked: true, checkErr: "连不上 GitHub"},
			[]string{"检查更新失败", "连不上 GitHub", "重试检查"},
		},
		{
			"install failed",
			updateState{checked: true, version: "v0.0.10", installErr: "安装目录不可写"},
			[]string{"下载或安装失败", "安装目录不可写", "重试下载"},
		},
		{
			"up to date",
			updateState{checked: true},
			[]string{"已是最新版本"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := &View{upd: tc.st}
			tt := ui.NewTester(v.updateSettingCard, 720, 480)
			for _, want := range tc.want {
				if !tt.HasText(want) {
					t.Errorf("界面里找不到 %q，实际文本：%q", want, tt.Texts())
				}
			}
		})
	}
}

// 查到了新版本、还没装上时才算有更新；装好后提醒消失。
func TestHasUpdate(t *testing.T) {
	v := &View{}
	if v.hasUpdate() {
		t.Fatal("刚启动就提示有新版本")
	}

	v.upd.version = "v0.0.10"
	if !v.hasUpdate() {
		t.Fatal("查到新版本却没有提示")
	}

	v.upd.installed = true
	if v.hasUpdate() {
		t.Fatal("新版本已就位，仍在提示更新")
	}
}
