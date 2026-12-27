package components

import (
	"testing"

	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// TestContextMenuLabelsUseSimplifiedChinese checks that MyGo's built-in
// Markdown context menu (linked via locales/zh-Hans) offers Chinese labels
// 复制 / 全选 / 复制为 Markdown rather than English. Production selects
// zh-Hans in main.configureAppLocale.
func TestContextMenuLabelsUseSimplifiedChinese(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		markdown.View(c, "一段中文回复内容", &markdown.Options{})
	}, 400, 120)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if err := tt.RightClick("一段中文回复内容"); err != nil {
		t.Fatalf("RightClick: %v", err)
	}
	tt.Frame()

	items := tt.Menu()
	want := map[string]bool{"复制": false, "全选": false, "复制为 Markdown": false}
	for _, label := range items {
		if _, ok := want[label]; ok {
			want[label] = true
		}
		switch label {
		case "Copy", "Select All", "Copy as Markdown":
			t.Errorf("English menu label still shown: %q in %v", label, items)
		}
	}
	for label, found := range want {
		if !found {
			t.Errorf("menu missing Chinese label %q (items = %v)", label, items)
		}
	}
}
