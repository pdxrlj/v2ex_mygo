package components

import "github.com/egoist/mygo/ui"

// The app's scroll bars: a slim rounded thumb inside a wider invisible hit
// area, so it stays easy to grab while the thumb itself reads as a quiet
// overlay instead of a bright slab.
const (
	appScrollbarThumbWidth float32 = 4
	appScrollbarTrackWidth float32 = 12
)

// appScrollbarStyle returns the thumb colours and geometry for the current
// appearance. The thumb stays faint while the pointer is over the content and
// only brightens when the pointer is on the bar itself or drags it.
func appScrollbarStyle(dark bool) ui.ScrollbarStyle {
	style := ui.ScrollbarStyle{
		TrackWidth: appScrollbarTrackWidth,
		ThumbWidth: appScrollbarThumbWidth,
		Radius:     appScrollbarThumbWidth / 2,
		MinLength:  28,
	}
	if dark {
		style.Thumb = ui.RGBA(255, 255, 255, 0.20)
		style.Hover = ui.RGBA(255, 255, 255, 0.34)
		style.Active = ui.RGBA(255, 255, 255, 0.48)
		return style
	}
	style.Thumb = ui.RGBA(24, 24, 27, 0.20)
	style.Hover = ui.RGBA(24, 24, 27, 0.34)
	style.Active = ui.RGBA(24, 24, 27, 0.48)
	return style
}

// useAppTheme keeps the theme's accent in a window that is not focused and
// applies the app's scroll bar style to every scroll container in the window.
// The default theme fades checked controls to gray when their window is
// inactive, which makes an on switch read as off; this app keeps its accent
// in every window.
func useAppTheme(c *ui.Context) {
	t := c.Theme()
	scrollStyle := appScrollbarStyle(t.Dark)
	if t.InactiveAccent == t.Accent &&
		t.ScrollbarWidth == appScrollbarThumbWidth &&
		t.ScrollbarStyle == scrollStyle {
		return
	}
	themed := *t
	themed.InactiveAccent = themed.Accent
	themed.ScrollbarWidth = appScrollbarThumbWidth
	themed.Scrollbar = scrollStyle.Thumb
	themed.ScrollbarStyle = scrollStyle
	c.SetTheme(&themed)
}
