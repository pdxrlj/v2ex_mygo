package components

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

func TestClampPinnedHeight(t *testing.T) {
	cases := []struct {
		height, bodyH, want float32
	}{
		{242, 600, 242},                // room to spare
		{10, 600, minPinnedListHeight}, // narrower than one row: keeps one row
		{2000, 600, 600 - pinnedHeaderSpace - pinnedHandleHeight - minNormalListHeight}, // leaves room for normal list
		{900, 0, unmeasuredPinnedMax},    // before the body has laid out
		{2000, 100, minPinnedListHeight}, // tiny window: minimum still stands
	}
	for _, c := range cases {
		if got := clampPinnedHeight(c.height, c.bodyH); got != c.want {
			t.Errorf("clampPinnedHeight(%v, %v) = %v, want %v", c.height, c.bodyH, got, c.want)
		}
	}
}

func TestPinnedHeightPersistence(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	settings := repo.NewSettings(conn)
	if got := loadPinnedHeight(settings); got != 0 {
		t.Fatalf("fresh pinned height = %v, want 0 (auto)", got)
	}
	if got := loadPinnedHeight(nil); got != 0 {
		t.Fatalf("nil settings pinned height = %v, want 0", got)
	}

	v := &View{SettingsRepo: settings}
	v.setPinnedHeight(318)
	if got := loadPinnedHeight(settings); got != 318 {
		t.Errorf("throttled save should have written 318, got %v", got)
	}
	// Inside the settle window a second move is held dirty until the flush.
	v.pinnedSplitSaved = time.Now()
	v.setPinnedHeight(340)
	if got := loadPinnedHeight(settings); got != 318 {
		t.Errorf("throttled write landed early: got %v, want 318", got)
	}
	v.savePinnedHeight(false)
	if got := loadPinnedHeight(settings); got != 340 {
		t.Errorf("after flush = %v, want 340", got)
	}

	for _, bad := range []string{"not-a-number", "NaN", "-10", "20"} {
		if err := settings.Set(repo.PinnedHeightKey, bad); err != nil {
			t.Fatalf("Set(%q): %v", bad, err)
		}
		if got := loadPinnedHeight(settings); got != 0 {
			t.Errorf("loadPinnedHeight with %q = %v, want 0", bad, got)
		}
	}
}

func TestPinnedPillHandleAndDrag(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	const (
		winW = int(defaultListWidth)
		winH = 700
	)
	settings := repo.NewSettings(conn)
	v := &View{
		FavoritesRepo: repo.NewFavorites(conn),
		SettingsRepo:  settings,
		listWidth:     defaultListWidth,
		Nav:           "nodes",
		nodesLoaded:   true,
		nodeLayout:    nodeLayout{Version: nodeLayoutVersion},
	}
	for i := 0; i < 8; i++ {
		name := string(rune('a' + i))
		v.allNodes = append(v.allNodes, api.AllNodeInfo{
			Name: name, Title: "节点 " + name, Topics: 100 + i, Stars: 10 + i,
		})
	}
	v.nodeLayout.Pins = []string{"a", "b", "c", "d", "e", "f"}

	tt := ui.NewTester(func(c *ui.Context) {
		v.NodeList(c)
	}, winW, winH)
	tt.Frame()

	gripX := float32(winW) / 2
	pillY := findPinnedPill(t, tt.Image(), winW)
	img := tt.Image()
	plain := img.RGBAAt(4, pillY)

	// At rest the pill is a short centered bar; there is no full-width line.
	left, right := pillSpan(t, img, pillY, winW)
	if width := right - left + 1; width < int(pinnedPillWidth)-2 || width > int(pinnedPillWidth)+4 {
		t.Errorf("resting pill width = %d px, want about %v", width, pinnedPillWidth)
	}
	if mid := float32(left+right) / 2; mid < gripX-2 || mid > gripX+2 {
		t.Errorf("pill centred at x=%v, want %v", mid, gripX)
	}
	for x := 10; x < winW-10; x++ {
		if img.RGBAAt(x, pillY-7) != plain {
			t.Fatalf("unexpected full-width line or fill near the handle at x=%d", x)
		}
	}

	// Hovering widens and brightens the pill.
	tt.Move(gripX, float32(pillY))
	tt.Frame()
	hLeft, hRight := pillSpan(t, tt.Image(), pillY, winW)
	if width := hRight - hLeft + 1; width < int(pinnedPillHoverW)-2 {
		t.Errorf("hovered pill width = %d, want about %v (resting was %d)", width, pinnedPillHoverW, right-left+1)
	}

	// Dragging down 80 DIPs grows the pinned section by 80 and persists it.
	wantStart := v.pinnedListHeight(6, 0)
	tt.Press(gripX, float32(pillY))
	tt.Move(gripX, float32(pillY)+20)
	dLeft, dRight := pillSpan(t, tt.Image(), pillY, winW)
	if width := dRight - dLeft + 1; width < int(pinnedPillDragW)-2 {
		t.Errorf("dragging pill width = %d, want about %v", width, pinnedPillDragW)
	}
	for k := 2; k <= 4; k++ {
		tt.Move(gripX, float32(pillY)+80*float32(k)/4)
	}
	tt.Release(gripX, float32(pillY)+80)
	tt.Frame()

	if v.pinnedSplitDragging {
		t.Error("drag still marked in progress after release")
	}
	if v.pinnedHeight < wantStart+78 || v.pinnedHeight > wantStart+82 {
		t.Errorf("pinned height after 80 DIP drag = %v, want about %v", v.pinnedHeight, wantStart+80)
	}
	saved, ok, err := settings.Get(repo.PinnedHeightKey)
	if err != nil || !ok {
		t.Fatalf("pinned height not saved on release: ok=%v err=%v", ok, err)
	}
	if got := loadPinnedHeight(settings); got <= wantStart {
		t.Errorf("reloaded height = %v, want > %v (saved %q)", got, wantStart, saved)
	}

	// The pill itself moved down with the drag.
	movedY := findPinnedPill(t, tt.Image(), winW)
	if diff := float32(movedY-pillY) - 80; diff < -3 || diff > 3 {
		t.Errorf("pill moved by %d px, want about 80", movedY-pillY)
	}

	// Double-click restores automatic sizing.
	tt.ClickAt(gripX, float32(movedY))
	tt.Advance(30 * time.Millisecond)
	tt.ClickAt(gripX, float32(movedY))
	tt.Frame()
	if v.pinnedHeight != 0 {
		t.Errorf("after double-click pinnedHeight = %v, want 0 (auto)", v.pinnedHeight)
	}
	if got := loadPinnedHeight(settings); got != 0 {
		t.Errorf("after double-click stored height = %v, want 0", got)
	}
}

// findPinnedPill locates the short horizontal pill between the pinned and
// normal lists: a row where the centre is not the surface colour while the
// area near both edges (outside the pill and inside no card) is pure surface.
func findPinnedPill(t *testing.T, img *image.RGBA, winW int) int {
	t.Helper()
	plain := img.RGBAAt(3, 5)
	mid := winW / 2
	for y := 120; y < img.Bounds().Dy(); y++ {
		// mid±25 is outside the 36px pill but inside any node card behind it.
		if img.RGBAAt(mid, y) != plain &&
			img.RGBAAt(mid-25, y) == plain && img.RGBAAt(mid+25, y) == plain {
			return y
		}
	}
	t.Fatal("centered resize pill not found")
	return -1
}

func pillSpan(t *testing.T, img *image.RGBA, y, winW int) (int, int) {
	t.Helper()
	plain := img.RGBAAt(4, y)
	left, right := -1, -1
	for x := 20; x < winW-20; x++ {
		if img.RGBAAt(x, y) == plain {
			continue
		}
		if left < 0 {
			left = x
		}
		right = x
	}
	if left < 0 {
		t.Fatalf("pill not painted on row %d", y)
	}
	return left, right
}
