package components

import "github.com/egoist/mygo"

// notificationCornerMargin is the gap a notification window keeps from the
// corner of the work area.
const notificationCornerMargin = 16

// bottomRightPosition returns where a width×height notification window goes:
// with its bottom-right corner in the work area of d, above the taskbar. The
// position goes to WindowOptions rather than SetPosition because a window
// with DisableMove ignores programmatic moves on Windows and would stay at
// the origin otherwise.
func bottomRightPosition(d mygo.Display, width, height int) (int, int) {
	area := d.WorkArea
	if area.Width <= 0 || area.Height <= 0 {
		area = d.Bounds
	}
	if area.Width <= 0 || area.Height <= 0 {
		// Let the platform center the window rather than place it at 0,0.
		return 0, 0
	}

	x := area.X + area.Width - width - notificationCornerMargin
	y := area.Y + area.Height - height - notificationCornerMargin
	// A window larger than the work area, as on a small display, would
	// otherwise put its title bar above the top edge, out of reach. Keep
	// its top-left corner in the work area; resizing can bring the rest
	// back into view.
	if x < area.X {
		x = area.X
	}
	if y < area.Y {
		y = area.Y
	}
	return x, y
}
