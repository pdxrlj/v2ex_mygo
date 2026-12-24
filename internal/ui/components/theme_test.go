package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestUseAppThemeStylesScrollbars checks that the app's scroll bars use the
// slim overlay style in both appearances, with a thumb that brightens when
// hovered.
func TestUseAppThemeStylesScrollbars(t *testing.T) {
	for _, dark := range []bool{true, false} {
		var (
			got        ui.ScrollbarStyle
			thumbWidth float32
		)
		tt := ui.NewTester(func(c *ui.Context) {
			useAppTheme(c)
			th := c.Theme()
			got = th.ScrollbarStyle
			thumbWidth = th.ScrollbarWidth
		}, 200, 100)
		if dark {
			tt.SetDark(true)
		}
		tt.Frame()

		if got.ThumbWidth != appScrollbarThumbWidth || thumbWidth != appScrollbarThumbWidth {
			t.Errorf("dark=%v: thumb width = %v / theme %v, want %v",
				dark, got.ThumbWidth, thumbWidth, appScrollbarThumbWidth)
		}
		if got.TrackWidth != appScrollbarTrackWidth {
			t.Errorf("dark=%v: track width = %v, want %v",
				dark, got.TrackWidth, appScrollbarTrackWidth)
		}
		if got.Thumb.A == 0 || got.Hover.A <= got.Thumb.A {
			t.Errorf("dark=%v: thumb should be visible and brighten on hover, got %v / %v",
				dark, got.Thumb, got.Hover)
		}
	}
}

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
