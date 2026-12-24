package components

import (
	"strconv"
	"time"

	"mygo_demo/internal/database/repo"
	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

// The middle column's width, as the divider between it and the detail
// leaves it: wide enough for a topic title, narrow enough to keep the
// detail readable.
const (
	defaultListWidth float32 = 270
	minListWidth     float32 = 220
	maxListWidth     float32 = 560
	// detailMinWidth is what the detail keeps when the divider is dragged
	// to the right, so the list cannot take the window.
	detailMinWidth float32 = 360
)

// The navigation rail's widths, as the sidebar draws itself: the icon rail
// on a narrow window, the full rail otherwise. The middle column starts right
// after it, so the divider's position counts them before the column.
const (
	navRailCompact float32 = 64
	navRailFull    float32 = 220
	navRailBreak   float32 = 1080
)

// navRailWidth is the rail's width for a window winW wide.
func navRailWidth(winW float32) float32 {
	if winW < navRailBreak {
		return navRailCompact
	}
	return navRailFull
}

// The split grip's size: a thin strip of dots on a divider, tall enough to grab
// and narrow enough to read as the divider itself.
const (
	splitGripWidth  float32 = 16
	splitGripHeight float32 = 48
)

// listSplitSettle is how often a drag in progress writes the width, so a
// drag does not store a row per frame.
const listSplitSettle = 300 * time.Millisecond

// loadListWidth reads the saved column width. A value the current window
// cannot show is kept: the frame clamps it to the room it has.
func loadListWidth(settings *repo.Settings) float32 {
	if settings == nil {
		return defaultListWidth
	}
	raw, ok, err := settings.Get(repo.ListWidthKey)
	if err != nil || !ok || raw == "" {
		return defaultListWidth
	}
	value, err := strconv.ParseFloat(raw, 32)
	if err != nil {
		return defaultListWidth
	}
	return clampListWidth(float32(value), 0)
}

// clampListWidth keeps the column between its two widths, and leaves
// detailMinWidth for the detail when winW says how wide the window is. A
// zero winW is the first frame, before the window has a size.
func clampListWidth(width, winW float32) float32 {
	high := maxListWidth
	if winW > 0 {
		high = min(high, winW-detailMinWidth)
	}
	if high < minListWidth {
		high = minListWidth
	}
	return min(max(width, minListWidth), high)
}

// nodeListWidth is the width the middle column takes: the saved one, or the
// default before the window has set it.
func (v *View) nodeListWidth() float32 {
	if v.listWidth <= 0 {
		return defaultListWidth
	}
	return v.listWidth
}

// listSplitGrip draws the grip on the divider between the middle column and
// the detail, which drags the column wider or narrower as the topic window's
// grip resizes its panes. A double click restores the default width.
//
// The grip is attached to the list column's right edge rather than placed at
// a position worked out from the rail and the column's width: that column may
// lay out wider than the width it was given, since its content has a width of
// its own, and a grip placed by arithmetic then sits beside the divider
// instead of on it. Attached, it follows wherever the column really ends.
func (v *View) listSplitGrip(c *ui.Context, list ui.Element) {
	th := c.Theme()

	winW, winH := c.Size()
	// A window that has not been sized still lays out at nothing; there is
	// no divider to sit on yet.
	if winW <= 0 || winH <= 0 {
		return
	}

	handle := ui.Box(c).AttachTo(list, ui.AnchorRight, ui.AnchorCenter).
		Size(splitGripWidth, splitGripHeight).
		Radius(splitGripWidth / 2).
		// Painting the pane colour over the divider leaves a blank gap
		// around the dots instead of letting the hairline run through them,
		// as the topic window's grip does.
		Background(th.Surface).
		Center().
		Cursor(ui.CursorResizeColumn).
		Tooltip("拖动调整列表宽度，双击复位")
	dx, _, held := handle.Dragged()
	hovered := handle.Hovered()

	if handle.DoubleClicked() {
		v.listSplitDragging = false
		if v.nodeListWidth() != defaultListWidth {
			v.setListWidth(defaultListWidth)
		}
	} else if held {
		v.listSplitDragging = true
		// Dragged reports the pointer's move since the last frame, so the
		// width moves by that delta each frame.
		if dx != 0 {
			if width := clampListWidth(v.listWidth+dx, winW); width != v.listWidth {
				v.setListWidth(width)
			}
		}
	} else if v.listSplitDragging {
		// The drag ended: store where it left the divider.
		v.listSplitDragging = false
		v.saveListWidth(false)
	}

	if hovered || held {
		handle.Background(th.SurfaceHover)
	}
	color := th.TextMuted.Alpha(0.35)
	if hovered || held {
		color = th.TextMuted.Alpha(0.85)
	}
	handle.Children(func() {
		ui.Icon(c, icons.SplitView).FontSize(14).TextColor(color)
	})
}

// setListWidth moves the divider and stores the move, throttled while a
// drag runs so the settings table is not written once per frame.
func (v *View) setListWidth(width float32) {
	v.listWidth = width
	v.listSplitDirty = true
	if time.Since(v.listSplitSaved) >= listSplitSettle {
		v.saveListWidth(false)
	}
}

// saveListWidth stores the column width under its setting. A save that the
// drag already made is skipped unless force, which the window closing and a
// double click use.
func (v *View) saveListWidth(force bool) {
	if v.SettingsRepo == nil {
		return
	}
	if !v.listSplitDirty && !force {
		return
	}
	v.listSplitDirty = false
	v.listSplitSaved = time.Now()
	_ = v.SettingsRepo.Set(repo.ListWidthKey,
		strconv.FormatFloat(float64(v.listWidth), 'f', 1, 32))
}
