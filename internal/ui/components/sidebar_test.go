package components

import (
	"image"
	"testing"

	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// TestSidebarWidthHonorsCollapsed checks that the manual collapse choice
// narrows the rail even on a wide window, while a narrow window stays
// compact regardless.
func TestSidebarWidthHonorsCollapsed(t *testing.T) {
	expanded := &View{}
	if got := expanded.sidebarWidth(1440); got != navRailFull {
		t.Errorf("expanded sidebar width = %v, want %v", got, navRailFull)
	}
	if got := expanded.sidebarWidth(820); got != navRailCompact {
		t.Errorf("narrow window sidebar width = %v, want %v", got, navRailCompact)
	}

	collapsed := &View{SidebarCollapsed: true}
	if got := collapsed.sidebarWidth(1440); got != navRailCompact {
		t.Errorf("collapsed sidebar width = %v, want %v", got, navRailCompact)
	}
}

// TestSidebarToggleButtonLabels checks that the toggle announces the action
// it will take, so the icon alone is discoverable.
func TestSidebarToggleButtonLabels(t *testing.T) {
	for _, tc := range []struct {
		collapsed bool
		want      string
	}{
		{false, "收起侧边栏"},
		{true, "展开侧边栏"},
	} {
		v := &View{SidebarCollapsed: tc.collapsed}
		tt := ui.NewTester(v.sidebarToggleButton, 48, 48)
		if !tt.HasText(tc.want) {
			t.Errorf("toggle (collapsed=%v) is missing %q, got %q",
				tc.collapsed, tc.want, tt.Texts())
		}
	}
}

// navBadgePixels is a bounding box of pixels matching one colour predicate.
type navBadgePixels struct {
	minX, minY, maxX, maxY int
	count                  int
}

func (b navBadgePixels) found() bool { return b.count > 0 }

func (b navBadgePixels) center() (float32, float32) {
	return float32(b.minX+b.maxX) / 2, float32(b.minY+b.maxY) / 2
}

func scanNavBadgePixels(img *image.RGBA, w, h int, keep func(r, g, b uint8) bool) navBadgePixels {
	box := navBadgePixels{minX: w, minY: h, maxX: -1, maxY: -1}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.RGBAAt(x, y)
			if !keep(c.R, c.G, c.B) {
				continue
			}
			box.count++
			box.minX = min(box.minX, x)
			box.minY = min(box.minY, y)
			box.maxX = max(box.maxX, x)
			box.maxY = max(box.maxY, y)
		}
	}
	return box
}

func absNavBadgeDiff(a, b int) int {
	if a < b {
		return b - a
	}
	return a - b
}

func absNavBadgeDiffFloat(a, b float32) float32 {
	if a < b {
		return b - a
	}
	return a - b
}

// renderCompactNavItem draws one compact-rail item in isolation, returning the
// tester and the view its button drives.
func renderCompactNavItem(t *testing.T, badge bool) (*ui.Tester, *View) {
	t.Helper()
	v := &View{}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(ui.DarkTheme())
		ui.Column(c).Size(64, 38).Background(c.Theme().Surface).Children(func() {
			v.navItem(c, "messages", "消息通知", icons.Bell, "1", badge, true)
		})
	}, 64, 38)
	return tt, v
}

// TestCompactNavBadgeKeepsIconCenteredAndPinsDotToCorner checks that a compact
// rail item with an unread badge keeps its icon centered, paints the badge as a
// dot in the icon's top-right corner, and still handles clicks.
func TestCompactNavBadgeKeepsIconCenteredAndPinsDotToCorner(t *testing.T) {
	const w, h = 64, 38
	isIcon := func(r, g, b uint8) bool {
		// TextMuted on the dark surface: a bright neutral grey. The accent
		// dot is blue and the surface is far darker.
		return r > 80 && absNavBadgeDiff(int(r), int(g)) < 25 &&
			absNavBadgeDiff(int(g), int(b)) < 30
	}
	isAccentDot := func(r, g, b uint8) bool {
		return int(b) > int(r)+60 && int(b) > int(g)+30
	}

	idleTester, _ := renderCompactNavItem(t, false)
	badgeTester, v := renderCompactNavItem(t, true)

	idleIcon := scanNavBadgePixels(idleTester.Image(), w, h, isIcon)
	badgeIcon := scanNavBadgePixels(badgeTester.Image(), w, h, isIcon)
	dot := scanNavBadgePixels(badgeTester.Image(), w, h, isAccentDot)
	if !idleIcon.found() || !badgeIcon.found() {
		t.Fatalf("bell icon pixels not found: idle=%+v badge=%+v", idleIcon, badgeIcon)
	}
	if !dot.found() {
		t.Fatal("unread badge dot did not paint when the item has a badge")
	}
	if badgeIcon != idleIcon {
		t.Errorf("icon moved when the badge appeared: without=%+v, with=%+v", idleIcon, badgeIcon)
	}

	iconX, iconY := idleIcon.center()
	if want := float32(w-1) / 2; absNavBadgeDiffFloat(iconX, want) > 0.75 {
		t.Errorf("icon center x = %v, want the rail center %v", iconX, want)
	}
	dotX, dotY := dot.center()
	if dotX <= iconX || dotY >= iconY {
		t.Errorf("badge dot center = (%v, %v), want it in the icon's top-right quadrant around (%v, %v)",
			dotX, dotY, iconX, iconY)
	}
	if dot.minX < idleIcon.maxX-2 || dot.maxY > idleIcon.minY+4 {
		t.Errorf("badge dot box = %+v, want it pinned to the icon's top-right corner (icon %+v)",
			dot, idleIcon)
	}

	if err := badgeTester.Click("消息通知"); err != nil {
		t.Fatalf("clicking the compact nav item with a badge: %v", err)
	}
	if v.Nav != "messages" {
		t.Errorf("clicking the compact nav item set Nav = %q, want messages", v.Nav)
	}
}
