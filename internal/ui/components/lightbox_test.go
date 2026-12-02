package components

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLightboxZoomsDragsAndCloses(t *testing.T) {
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 400, 300)))
	tw := &TopicWindow{lightbox: &lightbox{
		src:    bmp,
		width:  400,
		height: 300,
	}}

	tt := ui.NewTester(tw.pictureOverlay, 800, 600)
	if tw.lightbox == nil {
		t.Fatal("the overlay closed on its first frame")
	}
	// A 400×300 picture fits in an 800×600 window at its own size.
	if got := tw.lightbox.scale; got != 1 {
		t.Fatalf("initial scale = %v, want 1", got)
	}

	tt.Wheel(400, 300, 0, -40)
	if got := tw.lightbox.scale; got <= 1 {
		t.Fatalf("scale after wheel up = %v, want more than 1", got)
	}

	scale := tw.lightbox.scale
	tt.Press(400, 300)
	tt.Move(430, 320)
	tt.Release(430, 320)
	if tw.lightbox.x != 30 || tw.lightbox.y != 20 {
		t.Fatalf("offset after drag = (%v, %v), want (30, 20)", tw.lightbox.x, tw.lightbox.y)
	}
	if tw.lightbox.scale != scale {
		t.Fatalf("drag changed scale from %v to %v", scale, tw.lightbox.scale)
	}

	tt.Key(0, ui.KeyEscape)
	if tw.lightbox != nil {
		t.Fatal("Escape did not close the overlay")
	}
}

func TestLightboxBackdropCloses(t *testing.T) {
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 400, 300)))
	tw := &TopicWindow{lightbox: &lightbox{
		src:    bmp,
		width:  400,
		height: 300,
	}}

	tt := ui.NewTester(tw.pictureOverlay, 800, 600)
	tt.ClickAt(20, 20)
	if tw.lightbox != nil {
		t.Fatal("a click outside the picture did not close the overlay")
	}
}
