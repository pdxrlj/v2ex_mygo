package components

import (
	"math"
	"strconv"
	"time"

	"mygo_demo/internal/database/repo"

	"github.com/egoist/mygo/ui"
)

// The pinned section's height rules. The minimum keeps one pinned row in
// view; the maximum leaves room below the handle for the normal list.
const (
	minPinnedListHeight float32 = nodeRowHeight
	minNormalListHeight float32 = 2*nodeRowHeight + nodeRowGap + 10 // two rows, their gap and the normal list's bottom padding
	pinnedHeaderSpace   float32 = 30                                // the "置顶" label and its padding
	pinnedHandleHeight  float32 = 20                                // invisible strip between the two sections
	unmeasuredPinnedMax float32 = 10*nodeRowHeight + 9*nodeRowGap   // before body has laid out
	pinnedSplitSettle           = 300 * time.Millisecond
)

// The pill itself: a quiet short bar at rest, longer and brighter on hover
// and while dragging. There is no full-width line and no background patch,
// so the gap between the two sections stays clean.
const (
	pinnedPillWidth  float32 = 36
	pinnedPillHoverW float32 = 48
	pinnedPillDragW  float32 = 56
	pinnedPillHeight float32 = 4
)

// loadPinnedHeight reads the saved custom height of the pinned list. Zero
// (or a missing, invalid or non-positive row) means the section sizes itself
// to its rows, up to pinnedMaxRows.
func loadPinnedHeight(settings *repo.Settings) float32 {
	if settings == nil {
		return 0
	}
	raw, ok, err := settings.Get(repo.PinnedHeightKey)
	if err != nil || !ok || raw == "" {
		return 0
	}
	value, err := strconv.ParseFloat(raw, 32)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	height := float32(value)
	if height < minPinnedListHeight {
		return 0
	}
	return height
}

// clampPinnedHeight keeps the pinned list's height between one row and what
// the space below the search box leaves for the normal list. A zero bodyH
// means the body has not laid out yet, so a generous ceiling stands in.
func clampPinnedHeight(height, bodyH float32) float32 {
	high := unmeasuredPinnedMax
	if bodyH > 0 {
		high = bodyH - pinnedHeaderSpace - pinnedHandleHeight - minNormalListHeight
	}
	if high < minPinnedListHeight {
		high = minPinnedListHeight
	}
	return min(max(height, minPinnedListHeight), high)
}

// pinnedListHeight is the pinned list's height for pinnedCount rows: the
// custom height once dragged, otherwise its content height up to
// pinnedMaxRows, clamped to the room the column has.
func (v *View) pinnedListHeight(pinnedCount int, bodyH float32) float32 {
	base := v.pinnedHeight
	if base <= 0 {
		base = pinnedSectionHeight(pinnedCount)
	}
	return clampPinnedHeight(base, bodyH)
}

// pinnedBodyHeight is the height of the room under the search area. Before
// the first layout it estimates from the window height; later frames read
// the body's own last layout.
func pinnedBodyHeight(body ui.Element, winH float32) float32 {
	if h := body.Bounds().H; h > 0 {
		return h
	}
	// Window header, search area and its hairline leave roughly this much.
	const chromeAboveBody = 170
	return max(winH-chromeAboveBody, minPinnedListHeight+pinnedHeaderSpace+pinnedHandleHeight+minNormalListHeight)
}

// pinnedSplitHandle draws the resize strip between the pinned section and
// the normal list below it: a centered pill whose whole strip can be dragged
// up or down to resize the pinned list. A double click restores automatic
// sizing. It sits in the layout between the two lists, so it always stays
// where the boundary is.
func (v *View) pinnedSplitHandle(c *ui.Context, bodyH float32, pinnedCount int) {
	th := c.Theme()

	handle := ui.Box(c).FillWidth().Height(pinnedHandleHeight).Shrink(0).
		Center().
		Cursor(ui.CursorResizeRow).
		Tooltip("拖动调整置顶区域高度，双击恢复默认")
	_, dy, held := handle.Dragged()
	hovered := handle.Hovered()

	if handle.DoubleClicked() {
		v.pinnedSplitDragging = false
		if v.pinnedHeight != 0 {
			v.pinnedHeight = 0
			v.pinnedSplitDirty = true
			v.savePinnedHeight(true)
		}
	} else if held {
		v.pinnedSplitDragging = true
		// Dragged reports the pointer's move since the last frame, so the
		// height moves by that delta from what is currently on screen (the
		// automatic height on the first move).
		if dy != 0 {
			if height := clampPinnedHeight(v.pinnedListHeight(pinnedCount, bodyH)+dy, bodyH); height != v.pinnedListHeight(pinnedCount, bodyH) {
				v.setPinnedHeight(height)
			}
		}
	} else if v.pinnedSplitDragging {
		// The drag ended: store where it left the divider.
		v.pinnedSplitDragging = false
		v.savePinnedHeight(false)
	}

	width := pinnedPillWidth
	color := th.TextMuted.Alpha(0.35)
	switch {
	case held:
		width = pinnedPillDragW
		color = th.Accent
	case hovered:
		width = pinnedPillHoverW
		color = th.TextMuted.Alpha(0.75)
	}
	// Paint the pill directly on the strip rather than as a child box, so
	// the child never takes hover or the press away from the strip.
	handle.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{
			X: r.X + (r.W-width)/2,
			Y: r.Y + (r.H-pinnedPillHeight)/2,
			W: width,
			H: pinnedPillHeight,
		}, color, pinnedPillHeight/2)
	})
}

// setPinnedHeight moves the divider and stores the move, throttled while a
// drag runs so the settings table is not written once per frame.
func (v *View) setPinnedHeight(height float32) {
	v.pinnedHeight = height
	v.pinnedSplitDirty = true
	if time.Since(v.pinnedSplitSaved) >= pinnedSplitSettle {
		v.savePinnedHeight(false)
	}
}

// savePinnedHeight stores the pinned list's height under its setting. A save
// that the drag already made is skipped unless force.
func (v *View) savePinnedHeight(force bool) {
	if v.SettingsRepo == nil {
		return
	}
	if !v.pinnedSplitDirty && !force {
		return
	}
	v.pinnedSplitDirty = false
	v.pinnedSplitSaved = time.Now()
	_ = v.SettingsRepo.Set(repo.PinnedHeightKey,
		strconv.FormatFloat(float64(v.pinnedHeight), 'f', 1, 32))
}
