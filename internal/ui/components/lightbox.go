package components

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// lightbox is the picture shown over the topic window: its source, the
// scale it is drawn at, and how far it has been dragged from the center.
type lightbox struct {
	src    ui.ImageSource
	url    string
	width  float32
	height float32

	scale float32
	x, y  float32

	dragging     bool
	dragX, dragY float32
}

const (
	minLightboxScale = 0.02
	maxLightboxScale = 8
	// lightboxMargin leaves a little of the window visible around the
	// picture when it first opens, so it reads as an overlay.
	lightboxMargin = 0.92
)

// showPicture opens src over the window, replacing any picture already
// shown. The picture keeps its own resolution; the overlay fits it to the
// window on the first frame.
func (t *TopicWindow) showPicture(src ui.ImageSource, url string) {
	if src == nil {
		return
	}
	w, h := ui.ImageSize(src)
	if w <= 0 || h <= 0 {
		return
	}
	t.lightbox = &lightbox{src: src, url: url, width: w, height: h}
	t.invalidate()
}

// closeLightbox removes the overlay, if one is open.
func (t *TopicWindow) closeLightbox() {
	if t.lightbox != nil {
		t.lightbox = nil
		t.invalidate()
	}
}

// pictureOverlay draws the open picture over the window: a dimmed backdrop
// with the picture centered, the wheel zooming and a drag moving it.
func (t *TopicWindow) pictureOverlay(c *ui.Context) {
	lb := t.lightbox
	if lb == nil {
		return
	}
	winW, winH := c.Size()
	if winW <= 0 || winH <= 0 {
		return
	}
	wWin, hWin := float32(winW), float32(winH)

	// Fit the picture to the window once; a picture smaller than the
	// window keeps its own size.
	if lb.scale <= 0 {
		fit := min(wWin*lightboxMargin/lb.width, hWin*lightboxMargin/lb.height)
		lb.scale = min(max(fit, minLightboxScale), 1)
	}

	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(ui.RGBA(0, 0, 0, 0.72)).
			Clip().
			Modal().
			Role(ui.RoleDialog).
			Label("图片预览").
			Cursor(ui.CursorPointer)

		// The backdrop takes the wheel and the drag, so neither reaches the
		// topic behind it. A press on the picture starts a drag; a press
		// outside it closes the overlay.
		back.HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputZoom:
				if ev.Scale > 0 {
					t.zoomPicture(ev.X, ev.Y, ev.Scale, wWin, hWin)
				}
				return true
			case ui.InputScroll:
				if ev.DY == 0 {
					return false
				}
				factor := float32(1)
				if ev.Precise {
					factor = float32(math.Exp(-float64(ev.DY) * 0.01))
				} else if ev.DY < 0 {
					factor = 1.15
				} else {
					factor = 1 / 1.15
				}
				t.zoomPicture(ev.X, ev.Y, factor, wWin, hWin)
				return true
			case ui.InputPointerDown:
				if ev.Button != 0 || !lb.contains(ev.X, ev.Y, wWin, hWin) {
					return false
				}
				lb.dragging = true
				lb.dragX, lb.dragY = ev.X, ev.Y
				return true
			case ui.InputPointerMove:
				if !lb.dragging {
					return false
				}
				lb.x += ev.X - lb.dragX
				lb.y += ev.Y - lb.dragY
				lb.dragX, lb.dragY = ev.X, ev.Y
				return true
			case ui.InputPointerUp:
				if !lb.dragging {
					return false
				}
				lb.dragging = false
				return true
			}
			return false
		})

		back.Children(func() {
			w, h := lb.width*lb.scale, lb.height*lb.scale
			left := (wWin-w)/2 + lb.x
			top := (hWin-h)/2 + lb.y

			img := ui.Image(c, lb.src).
				Size(w, h).
				Radius(6).
				Cursor(ui.CursorPointer).
				Label("图片预览")
			img.Absolute().Left(left).Top(top)

			if img.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				t.closeLightbox()
			}
		})
	})
}

// contains reports whether the point lies on the picture as it is drawn.
func (lb *lightbox) contains(px, py, winW, winH float32) bool {
	w, h := lb.width*lb.scale, lb.height*lb.scale
	left := (winW-w)/2 + lb.x
	top := (winH-h)/2 + lb.y
	return px >= left && px <= left+w && py >= top && py <= top+h
}

// zoomPicture scales the picture around the point under the pointer, so
// the part being read stays in place as the wheel turns.
func (t *TopicWindow) zoomPicture(px, py, factor, winW, winH float32) {
	lb := t.lightbox
	if lb == nil || factor <= 0 || math.IsNaN(float64(factor)) {
		return
	}
	next := min(max(lb.scale*factor, minLightboxScale), maxLightboxScale)
	if next == lb.scale {
		return
	}

	w, h := lb.width*lb.scale, lb.height*lb.scale
	left := (winW-w)/2 + lb.x
	top := (winH-h)/2 + lb.y

	// The point of the picture under the pointer, as a fraction of its
	// size. Outside the picture, zoom around its middle.
	fx, fy := float32(0.5), float32(0.5)
	if px >= left && px <= left+w {
		fx = (px - left) / w
	}
	if py >= top && py <= top+h {
		fy = (py - top) / h
	}

	nw, nh := lb.width*next, lb.height*next
	lb.x = px - fx*nw - (winW-nw)/2
	lb.y = py - fy*nh - (winH-nh)/2
	lb.scale = next
}

// markdownPictureBlock draws a Markdown paragraph that is only pictures
// itself, so each picture opens in the lightbox. The Markdown view's own
// images have no click handler, so other blocks are left to it.
func (t *TopicWindow) markdownPictureBlock(c *ui.Context, d *parser.Document, i int) bool {
	b := d.Block(i)
	if b.Kind != parser.Paragraph || b.Open {
		return false
	}

	in := d.Inlines(i)
	var pictures []parser.Inline
	for k := 0; k < len(in); {
		n := in[k]
		switch n.Kind {
		case parser.Image:
			if n.Pending || n.Dest == "" {
				return false
			}
			pictures = append(pictures, n)
		case parser.Text:
			if strings.TrimSpace(n.Text) != "" {
				return false
			}
		case parser.SoftBreak, parser.LineBreak:
		default:
			return false
		}
		if n.Next <= k {
			return false
		}
		k = n.Next
	}
	if len(pictures) == 0 {
		return false
	}

	ui.Row(c).Wrap().Gap(8).AlignSelf(ui.Stretch).Children(func() {
		for _, picture := range pictures {
			t.markdownPicture(c, picture.Dest)
		}
	})
	return true
}

// markdownPicture draws one picture of an image-only Markdown paragraph,
// at the same height cap the bare links of a reply use.
func (t *TopicWindow) markdownPicture(c *ui.Context, raw string) {
	link := resolveImageURL(raw)
	img := avatarImage(t.proxy, link, t.invalidate)
	if img == nil {
		ui.Text(c, "图片加载中…").
			FontSize(11).
			TextColor(c.Theme().TextMuted).
			AlignSelf(ui.Start)
		return
	}

	height := float32(maxReplyPictureHeight)
	if _, h := ui.ImageSize(img); h > 0 {
		height = min(h, maxReplyPictureHeight)
	}
	picture := ui.Image(c, img).
		Height(height).
		MaxWidthPercent(100).
		AlignSelf(ui.Start).
		Radius(8).
		Cursor(ui.CursorPointer)
	// The hint belongs to the inline picture only; while the lightbox is
	// open it would otherwise linger over the overlay.
	if t.lightbox == nil {
		picture = picture.Tooltip("点击查看原图")
	}
	picture.OnClick(func() { t.showPicture(img, link) })
}
