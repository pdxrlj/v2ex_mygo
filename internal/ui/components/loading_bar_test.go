package components

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestLoadBarPaintsOverTheHeader draws the bar the way the window does, over
// a filled pane: while something is loading the top edge carries the streak,
// and when nothing is, the pane is left alone.
func TestLoadBarPaintsOverTheHeader(t *testing.T) {
	winW, winH := 480, 240
	white := ui.RGBA(255, 255, 255, 1)

	draw := func(v *View) *image.RGBA {
		return ui.Render(func(c *ui.Context) {
			ui.Column(c).Fill().Background(white).Children(func() {
				v.navLoadBar(c)
			})
		}, winW, winH, 1)
	}

	loading := &View{nodesLoaded: true, Nav: "favorites"}
	loading.topicSearch.loading = true
	img := draw(loading)
	// The first frame starts partway into the journey, so a sliver of the
	// streak is already crossing the left edge; its tail fades in, so the
	// head is the stronger blue.
	start, head := img.RGBAAt(2, 1), img.RGBAAt(40, 1)
	if start == (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("the loading bar did not paint the top edge at its start")
	}
	if start.R <= head.R || start.B < head.B {
		t.Errorf("the streak does not fade in from its tail: %v at the tail, %v at the head", start, head)
	}
	if head.B < 180 || head.R > 160 {
		t.Errorf("the head is not the accent colour: %v", head)
	}
	// Unlike the old filling bar, the streak leaves the rest of the edge
	// clear: no track spans the window.
	if got := img.RGBAAt(winW-8, 1); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("the loading bar tints the whole top edge: %v", got)
	}

	idle := &View{nodesLoaded: true, Nav: "favorites"}
	if got := draw(idle).RGBAAt(8, 1); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("the loading bar paints while nothing loads: %v", got)
	}
}

// TestLoadBarWindowSlidesAcross pins the streak: it is a constant slice that
// enters from beyond the left edge, crosses the window and leaves past the
// right one, so a cycle never shows it jump back to the start.
func TestLoadBarWindowSlidesAcross(t *testing.T) {
	if _, width := loadBarWindow(0); width != loadBarLength {
		t.Errorf("the streak is %v%% wide, want %v%%", width, loadBarLength)
	}

	left, _ := loadBarWindow(0)
	if left+loadBarLength > 0 {
		t.Errorf("the streak is already on screen at the start of a cycle: %v", left)
	}

	left, _ = loadBarWindow(1)
	if left < 100 {
		t.Errorf("the streak has not left the window at the end of a cycle: %v", left)
	}

	// The first frame starts partway in, so a load shows the streak at once
	// instead of an empty edge.
	left, _ = loadBarWindow(loadBarEnter)
	if left+loadBarLength <= 0 {
		t.Errorf("the first frame shows no streak: it ends at %v", left+loadBarLength)
	}

	// It moves to the right, never backwards, and covers the whole width.
	prev := float32(-loadBarLength)
	for phase := float32(0); phase <= 1.001; phase += 0.05 {
		left, _ := loadBarWindow(phase)
		if left < prev {
			t.Fatalf("the streak moved backwards at %v: %v after %v", phase, left, prev)
		}
		prev = left
	}
	if left, _ := loadBarWindow(1); left > 100 {
		t.Errorf("the streak ends at %v%%, past the intended edge", left)
	}
}

// TestLoadBarPhaseWraps checks that adding the head start and wrapping keeps
// the phase inside one cycle.
func TestLoadBarPhaseWraps(t *testing.T) {
	if got := loadBarPhase(0); got != loadBarEnter {
		t.Errorf("loadBarPhase(0) = %v, want %v", got, loadBarEnter)
	}
	for _, loop := range []float32{0, 0.1, 0.5, 0.82, 0.85, 0.99} {
		got := loadBarPhase(loop)
		if got < 0 || got >= 1 {
			t.Errorf("loadBarPhase(%v) = %v, want [0, 1)", loop, got)
		}
	}
	if got := loadBarPhase(0.85); got > 0.1 {
		t.Errorf("loadBarPhase(0.85) = %v, want the cycle to have wrapped", got)
	}
}

// TestLoadBarLightFadesAtBothEnds draws the streak mid-cycle: both ends
// should give way to the background, so the slice has no cut-off edge.
func TestLoadBarLightFadesAtBothEnds(t *testing.T) {
	white := ui.RGBA(255, 255, 255, 1)
	img := ui.Render(func(c *ui.Context) {
		ui.Column(c).Fill().Background(white).Children(func() {
			loadBarLight(c, c.Theme(), 0.5)
		})
	}, 1000, 4, 1)

	// At phase 0.5 the streak covers 37% to 63% of the window.
	tail, middle, head := img.RGBAAt(372, 1), img.RGBAAt(500, 1), img.RGBAAt(628, 1)
	if middle.B < 180 || middle.R > 160 {
		t.Errorf("the middle of the streak is not the accent colour: %v", middle)
	}
	if tail.R < 240 || head.R < 240 {
		t.Errorf("the streak's ends are not faded out: tail %v, head %v", tail, head)
	}
	if tail.B < middle.B || head.B < middle.B {
		t.Errorf("the streak is not brightest in the middle: tail %v, middle %v, head %v", tail, middle, head)
	}
}

// TestPendingLoads covers what the bar counts: the node listing, an open
// topic search and the topics under the header, not the pages that are
// closed.
func TestPendingLoads(t *testing.T) {
	// A cold window is still fetching the node listing.
	if !(&View{}).pendingLoads() {
		t.Error("a view with no listing yet is not loading")
	}

	// With the listing in, nothing else is in flight.
	if (&View{nodesLoaded: true}).pendingLoads() {
		t.Error("an idle view is loading")
	}

	// A page that is not open does not count, even with its own list in
	// flight.
	closed := &View{nodesLoaded: true, Nav: "profile"}
	closed.memberTopicsLoading = true
	if closed.pendingLoads() {
		t.Error("a page that is not open makes the bar run")
	}

	// The account's topics do count while their page is open.
	open := &View{nodesLoaded: true, Nav: "my-topics"}
	open.memberTopicsLoading = true
	open.memberTopicsLoaded = true
	if !open.pendingLoads() {
		t.Error("the open page's topics are loading, and the bar stays off")
	}

	// A search in flight counts from any page, since its panel is the
	// window's own list.
	searching := &View{nodesLoaded: true, Nav: "favorites"}
	searching.topicSearch.loading = true
	if !searching.pendingLoads() {
		t.Error("a topic search in flight does not make the bar run")
	}
}
