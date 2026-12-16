package components

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The loading bar runs across the top of the window while anything the
// window shows is on its way: a soft streak of the accent colour glides
// across the top edge, so the window says it is busy without covering what
// the header holds.
const (
	loadBarHeight float32 = 2
	// loadBarLength is the share of the window the streak covers.
	loadBarLength float32 = 26
	// loadBarEnter is the share of the streak's journey already made when
	// the bar first appears, so a run shows a sliver at once rather than an
	// empty edge for its first frames.
	loadBarEnter  float32 = 0.18
	loadBarPeriod         = 1600 * time.Millisecond
)

// loadBarPhase turns a loop's progress, which starts over every period,
// into the streak's share of its journey, starting a little way in.
func loadBarPhase(loop float32) float32 {
	phase := loop + loadBarEnter
	return phase - float32(int(phase))
}

// loadBarWindow returns the left edge and the width of the streak at phase,
// as percentages of the window width. The streak starts beyond the left
// edge and leaves past the right one, so the cycle begins and ends out of
// sight and its restart does not jump.
func loadBarWindow(phase float32) (left, width float32) {
	width = loadBarLength
	return -width + (100+width)*phase, width
}

// loadBarGradient fades the streak at both ends, so it reads as a light
// passing over the edge instead of a line with cut ends.
func loadBarGradient(t *ui.Theme) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: 90,
		Stops: []ui.GradientStop{
			{Color: t.Accent.Alpha(0), At: 0},
			{Color: t.Accent.Alpha(0.5), At: 0.3},
			{Color: t.Accent.Alpha(1), At: 0.72},
			{Color: t.Accent.Alpha(0), At: 1},
		},
	}
}

// loadBarLight draws the streak at phase: the width and position
// loadBarWindow gives it, over the top edge of the window.
func loadBarLight(c *ui.Context, t *ui.Theme, phase float32) {
	left, width := loadBarWindow(phase)
	ui.Box(c).Absolute().
		LeftPercent(left).Top(0).
		WidthPercent(width).Height(loadBarHeight).
		Radius(loadBarHeight / 2).
		LinearGradient(loadBarGradient(t)).
		IgnoreInput(true)
}

// pendingLoads reports whether something the window is showing is still on
// its way, which the loading bar shows. Only what the frame draws counts: a
// page that is not open loading in the background is not a reason for the
// bar.
func (v *View) pendingLoads() bool {
	if v.nodesLoading() {
		return true
	}
	if v.topicSearch.busy() {
		return true
	}

	switch v.Nav {
	case "my-topics":
		return v.memberTopicsBusy()
	case "hot":
		return v.hotBusy()
	case "history", "profile", "settings", "messages", "subscriptions":
		// These pages have no list of their own in flight; what they
		// load is the profile and the reminders, which the pages
		// themselves mark.
		return false
	}

	// The node detail's topics, which the window shows under the header.
	if v.SelectedNode == "" {
		return false
	}
	return v.nodeTopicList(v.SelectedNode).busy()
}

// navLoadBar draws the loading bar over the top edge of the window, above
// the header. It is the last thing the frame builds, so it paints over the
// header rather than under it, and it ignores input, so it cannot stand
// between the pointer and the window's buttons.
func (v *View) navLoadBar(c *ui.Context) {
	winW, _ := c.Size()
	if winW <= 0 || !v.pendingLoads() {
		return
	}
	t := c.Theme()

	bar := ui.Box(c).Absolute().Left(0).Top(0).
		WidthPercent(100).Height(loadBarHeight).
		IgnoreInput(true)

	// Loop keeps the frames coming while the bar is built, so the streak
	// moves on its own.
	phase := loadBarPhase(bar.Loop("load-bar", loadBarPeriod, ui.Linear))
	bar.Children(func() {
		loadBarLight(c, t, phase)
	})
}
