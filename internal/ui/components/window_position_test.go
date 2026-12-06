package components

import (
	"testing"

	"github.com/egoist/mygo"
)

// TestBottomRightPosition checks that a notification window lands in the
// corner of the work area, above the taskbar, on displays placed left of or
// above the primary one too.
func TestBottomRightPosition(t *testing.T) {
	tests := []struct {
		name   string
		d      mygo.Display
		width  int
		height int
		x, y   int
	}{
		{
			name: "popup on the primary display",
			d: mygo.Display{WorkArea: mygo.Rectangle{
				X: 0, Y: 0, Width: 1920, Height: 1040,
			}},
			width: subscriptionPopupWidth, height: subscriptionPopupHeight,
			x: 1524, y: 872,
		},
		{
			name: "list on the primary display",
			d: mygo.Display{WorkArea: mygo.Rectangle{
				X: 0, Y: 0, Width: 1920, Height: 1040,
			}},
			width: subscriptionWindowWidth, height: subscriptionWindowHeight,
			x: 1344, y: 404,
		},
		{
			name: "popup on a display to the right",
			d: mygo.Display{WorkArea: mygo.Rectangle{
				X: 1920, Y: 0, Width: 1280, Height: 1024,
			}},
			width: subscriptionPopupWidth, height: subscriptionPopupHeight,
			x: 2804, y: 856,
		},
		{
			name: "popup on a display to the left",
			d: mygo.Display{WorkArea: mygo.Rectangle{
				X: -1920, Y: 0, Width: 1920, Height: 1080,
			}},
			width: subscriptionPopupWidth, height: subscriptionPopupHeight,
			x: -396, y: 912,
		},
		{
			name: "list on a display above",
			d: mygo.Display{WorkArea: mygo.Rectangle{
				X: 0, Y: -1080, Width: 1920, Height: 1080,
			}},
			width: subscriptionWindowWidth, height: subscriptionWindowHeight,
			x: 1344, y: -636,
		},
		{
			name: "work area not reported",
			d: mygo.Display{Bounds: mygo.Rectangle{
				Width: 1440, Height: 900,
			}},
			width: subscriptionPopupWidth, height: subscriptionPopupHeight,
			x: 1044, y: 732,
		},
		{
			name: "list taller than the work area",
			d: mygo.Display{WorkArea: mygo.Rectangle{
				Width: 1024, Height: 600,
			}},
			width: subscriptionWindowWidth, height: subscriptionWindowHeight,
			x: 448, y: 0,
		},
		{
			name: "popup wider than a work area away from the origin",
			d: mygo.Display{WorkArea: mygo.Rectangle{
				X: 100, Y: 50, Width: 300, Height: 300,
			}},
			width: subscriptionPopupWidth, height: subscriptionPopupHeight,
			x: 100, y: 182,
		},
		{
			name:  "no display",
			d:     mygo.Display{},
			width: subscriptionPopupWidth, height: subscriptionPopupHeight,
			x: 0, y: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x, y := bottomRightPosition(tt.d, tt.width, tt.height)
			if x != tt.x || y != tt.y {
				t.Errorf("bottomRightPosition() = (%d, %d), want (%d, %d)",
					x, y, tt.x, tt.y)
			}
		})
	}
}
