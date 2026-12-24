package components

import (
	"image/color"
	"path/filepath"
	"testing"

	"mygo_demo/internal/api"
	"mygo_demo/internal/database"
	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

func TestClampListWidth(t *testing.T) {
	cases := []struct {
		width, winW, want float32
	}{
		{270, 0, 270},           // before the window has a size
		{270, 1280, 270},        // room to spare
		{100, 1280, 220},        // narrower than the column may be
		{900, 1280, 560},        // wider than it may be
		{270, 600, 240},         // the detail keeps its share
		{270, 500, 220},         // too small for both: the minimum stands
		{0, 1280, minListWidth}, // a zero value lands on the minimum
	}
	for _, c := range cases {
		if got := clampListWidth(c.width, c.winW); got != c.want {
			t.Errorf("clampListWidth(%v, %v) = %v, want %v", c.width, c.winW, got, c.want)
		}
	}
}

// TestNavRailWidth pins the rail's two widths: the same ones the sidebar
// draws itself at, so the divider cannot drift from it.
func TestNavRailWidth(t *testing.T) {
	cases := []struct {
		winW, want float32
	}{
		{1440, navRailFull},
		{1080, navRailFull},
		{1079, navRailCompact},
		{820, navRailCompact},
	}
	for _, c := range cases {
		if got := navRailWidth(c.winW); got != c.want {
			t.Errorf("navRailWidth(%v) = %v, want %v", c.winW, got, c.want)
		}
	}
}

// TestListSplitGripFollowsTheColumnEdge draws the middle column the way the
// window does, with the content it really has, and hangs the grip off its
// right edge: the grip's dots must straddle that edge wherever the column
// ended up. The column lays out wider than the width it is given when its
// content asks for more, so a grip placed by working that width out sits
// beside the divider rather than on it.
func TestListSplitGripFollowsTheColumnEdge(t *testing.T) {
	conn, err := database.Open(filepath.Join(t.TempDir(), "mygo.db"))
	if err != nil {
		t.Fatalf("database.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	const winW, winH = 1440, 800
	railColor := color.RGBA{R: 1, G: 2, B: 3, A: 255}
	detailColor := color.RGBA{R: 4, G: 5, B: 6, A: 255}

	v := &View{
		FavoritesRepo: repo.NewFavorites(conn),
		SettingsRepo:  repo.NewSettings(conn),
		listWidth:     defaultListWidth,
		Nav:           "my-topics",
	}
	v.allNodes = []api.AllNodeInfo{
		{Name: "go", Title: "Go 编程语言", Topics: 12345, Stars: 678},
		{Name: "qna", Title: "问与答", Topics: 23456, Stars: 789},
	}
	v.nodesLoaded = true

	var list ui.Element
	img := ui.Render(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			ui.Column(c).Width(navRailWidth(winW)).FillHeight().
				Background(ui.RGBA(1, 2, 3, 1))
			list = v.NodeList(c)
			ui.Column(c).Grow(1).FillHeight().Background(ui.RGBA(4, 5, 6, 1))
		})
		v.listSplitGrip(c, list)
	}, winW, winH, 1)

	// The edge as painted: the first pixel of the detail column, read from a
	// row above the grip so the grip itself cannot answer.
	edge := -1
	for x := 0; x < winW; x++ {
		if img.RGBAAt(x, 100) == detailColor {
			edge = x
			break
		}
	}
	if edge < 0 {
		t.Fatal("the detail column did not paint")
	}

	// The grip is its dots alone, with no fill of its own, so the pixels in
	// the row through its middle that are neither column colour mark where
	// it landed.
	y := winH / 2
	plain := img.RGBAAt(edge-60, y) // the list's surface, away from the grip
	left, right := -1, -1
	for x := max(edge-40, 0); x < min(edge+40, winW); x++ {
		got := img.RGBAAt(x, y)
		if got == detailColor || got == railColor || got == plain {
			continue
		}
		if left < 0 {
			left = x
		}
		right = x
	}
	if left < 0 {
		t.Fatal("the grip did not paint on the divider")
	}

	// Its middle sits on the edge, and both halves of it reach past the
	// line, so the divider runs through its dots.
	mid := float32(left+right) / 2
	if diff := mid - float32(edge); diff > 2 || diff < -2 {
		t.Errorf("the grip's middle is at %v, the divider at %v: it sits beside the line", mid, edge)
	}
	if left >= edge || right <= edge {
		t.Errorf("the grip spans %d..%d, so it does not straddle the divider at %d", left, right, edge)
	}
	if width := right - left + 1; width > int(splitGripWidth)+4 {
		t.Errorf("the grip is %d DIPs wide, want about %v", width, splitGripWidth)
	}

	// The hairline stops short of the grip, leaving a blank gap around the
	// dots instead of running through them.
	line := img.RGBAAt(edge-1, y-40)
	gap := img.RGBAAt(edge-1, y-20)
	if line == plain {
		t.Errorf("divider hairline is missing above the grip")
	}
	if gap != plain {
		t.Errorf("divider hairline runs through the grip gap: %v, want the pane colour %v", gap, plain)
	}
}
