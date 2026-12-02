package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestUseAppThemeKeepsAccentWhenInactive checks that an on switch keeps its
// accent color in a window that is not focused, instead of fading to gray.
func TestUseAppThemeKeepsAccentWhenInactive(t *testing.T) {
	on := true
	kept := false
	tt := ui.NewTester(func(c *ui.Context) {
		useAppTheme(c)
		th := c.Theme()
		kept = th.InactiveAccent == th.Accent
		ui.Switch(c, &on)
	}, 200, 100)

	tt.SetWindowActive(false)
	tt.Frame()

	if !kept {
		t.Fatal("the inactive window still fades the accent")
	}
}
