package components

import (
	"testing"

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
