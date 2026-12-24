package components

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestDecodePictureScalesLargePictures checks that an oversized picture is
// decoded at a bounded side, so the cache never holds a full-resolution
// screenshot or photo.
func TestDecodePictureScalesLargePictures(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2600, 120))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode: %v", err)
	}
	src, emoticon, err := decodePicture(buf.Bytes())
	if err != nil || src == nil {
		t.Fatalf("decodePicture = (%v, %v, %v)", src, emoticon, err)
	}
	w, h := ui.ImageSize(src)
	if w > maxPictureSide || h > maxPictureSide {
		t.Errorf("decoded picture is %.0fx%.0f, want sides <= %d", w, h, maxPictureSide)
	}
	if emoticon {
		t.Errorf("a wide screenshot was classified as an emoticon")
	}
}

// TestDecodePictureDetectsTransparentEmoticon checks that a small square
// picture with a transparent corner is still marked as an emoticon, while an
// opaque one is not.
func TestDecodePictureDetectsTransparentEmoticon(t *testing.T) {
	makePNG := func(clearCorner bool) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 220, G: 60, B: 90, A: 255})
			}
		}
		if clearCorner {
			img.SetNRGBA(0, 0, color.NRGBA{})
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatalf("encode: %v", err)
		}
		return buf.Bytes()
	}
	if _, emoticon, err := decodePicture(makePNG(true)); err != nil || !emoticon {
		t.Errorf("transparent square = (%v, %v), want emoticon true", emoticon, err)
	}
	if _, emoticon, err := decodePicture(makePNG(false)); err != nil || emoticon {
		t.Errorf("opaque square = (%v, %v), want emoticon false", emoticon, err)
	}
}

// TestResolveImageURL checks that Markdown picture addresses become absolute
// against the site.
func TestResolveImageURL(t *testing.T) {
	cases := map[string]string{
		"https://cdn.example.com/a.webp":    "https://cdn.example.com/a.webp",
		"//cdn.example.com/a.webp":          "https://cdn.example.com/a.webp",
		"/static/a.png":                     "https://www.v2ex.com/static/a.png",
		"static/a.png":                      "https://www.v2ex.com/static/a.png",
		"  https://cdn.example.com/a.png  ": "https://cdn.example.com/a.png",
	}
	for raw, want := range cases {
		if got := resolveImageURL(raw); got != want {
			t.Errorf("resolveImageURL(%q) = %q, want %q", raw, got, want)
		}
	}
}
