package components

import "github.com/egoist/mygo/ui"

// useAppTheme keeps the theme's accent in a window that is not focused.
// The default theme fades checked controls to gray when their window is
// inactive, which makes an on switch read as off; this app keeps its accent
// in every window.
func useAppTheme(c *ui.Context) {
	t := c.Theme()
	if t.InactiveAccent == t.Accent {
		return
	}
	themed := *t
	themed.InactiveAccent = themed.Accent
	c.SetTheme(&themed)
}
