package components

import (
	"image"
	"math"
	"testing"
	"time"

	"mygo_demo/internal/api"

	"github.com/egoist/mygo/ui"
)

// sparklesColorStats summarises the colourful pixels of a rendered
// Sparkles icon: how many there are, which hues they fall into and the
// box they cover.
type sparklesColorStats struct {
	count                  int
	hues                   [6]int
	minX, minY, maxX, maxY int
}

func (s sparklesColorStats) hueBucketsUsed(minPixels int) int {
	n := 0
	for _, count := range s.hues {
		if count >= minPixels {
			n++
		}
	}
	return n
}

// scanSparklesColors finds the pixels of img that are noticeably
// coloured, as opposed to the neutral surface and antialiasing around
// them, and sorts their hues into six 60° buckets.
func scanSparklesColors(img *image.RGBA) sparklesColorStats {
	b := img.Bounds()
	s := sparklesColorStats{minX: b.Max.X, minY: b.Max.Y, maxX: -1, maxY: -1}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			r, g, bl := float64(c.R), float64(c.G), float64(c.B)
			mx, mn := math.Max(r, math.Max(g, bl)), math.Min(r, math.Min(g, bl))
			if mx-mn < 40 {
				continue
			}
			s.count++
			s.minX, s.maxX = min(s.minX, x), max(s.maxX, x)
			s.minY, s.maxY = min(s.minY, y), max(s.maxY, y)
			d := mx - mn
			var h float64
			switch mx {
			case r:
				h = math.Mod((g-bl)/d, 6)
			case g:
				h = (bl-r)/d + 2
			default:
				h = (r-g)/d + 4
			}
			if h < 0 {
				h += 6
			}
			idx := min(int(h), 5)
			s.hues[idx]++
		}
	}
	return s
}

// diffSparklesPixels counts the pixels where a and b differ by more than
// 25 in some channel, beyond antialiasing noise.
func diffSparklesPixels(a, b *image.RGBA) int {
	if a.Bounds() != b.Bounds() {
		return -1
	}
	n := 0
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			ca, cb := a.RGBAAt(x, y), b.RGBAAt(x, y)
			d := max(
				absByteDiff(ca.R, cb.R),
				absByteDiff(ca.G, cb.G),
				absByteDiff(ca.B, cb.B),
			)
			if d > 25 {
				n++
			}
		}
	}
	return n
}

func absByteDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func renderAISparklesTester(dark, reduceMotion bool) *ui.Tester {
	return ui.NewTesterWith(func(c *ui.Context) {
		ui.Row(c).Fill().Background(c.Theme().Surface).Center().Children(func() {
			aiSparkles(c, 32)
		})
	}, 48, 48, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: reduceMotion},
		Dark:        dark,
	})
}

// TestAISparklesIsColorfulAndAnimates checks that the AI sparkle paints
// several hues inside its box, asks for animation frames and changes
// colour and shape over time in both themes.
func TestAISparklesIsColorfulAndAnimates(t *testing.T) {
	for _, tc := range []struct {
		name string
		dark bool
	}{
		{"light", false},
		{"dark", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := renderAISparklesTester(tc.dark, false)
			if !tt.FramePending() {
				t.Fatal("the sparkles icon does not ask for animation frames")
			}
			first := tt.Image()
			stats := scanSparklesColors(first)
			if stats.count < 150 {
				t.Errorf("only %d coloured pixels, want a vivid icon: %+v", stats.count, stats)
			}
			if used := stats.hueBucketsUsed(10); used < 4 {
				t.Errorf("sparkles use %d hue buckets, want at least 4: %+v", used, stats)
			}
			// The 32×32 icon sits centered in the 48×48 view, at 8..39.
			if stats.minX < 8 || stats.maxX >= 40 || stats.minY < 8 || stats.maxY >= 40 {
				t.Errorf("sparkles pixels spill outside the icon box: %+v", stats)
			}

			tt.Advance(900 * time.Millisecond)
			if !tt.FramePending() {
				t.Fatal("the sparkles icon stopped asking for animation frames")
			}
			second := tt.Image()
			if diff := diffSparklesPixels(first, second); diff < 100 {
				t.Errorf("after 900ms only %d pixels changed, want continuous motion", diff)
			}
			if stats := scanSparklesColors(second); stats.count < 150 || stats.hueBucketsUsed(10) < 4 {
				t.Errorf("animated sparkles lost their colours: %+v", stats)
			}
		})
	}
}

// TestAISparklesReduceMotionPaintsStaticColorfulIcon checks that with
// ReduceMotion the icon still shows its colours, asks for no animation
// frames and paints the same frame even as time passes.
func TestAISparklesReduceMotionPaintsStaticColorfulIcon(t *testing.T) {
	tt := renderAISparklesTester(false, true)
	if tt.FramePending() {
		t.Fatal("the ReduceMotion sparkles icon asked for an animation frame")
	}
	first := tt.Image()
	stats := scanSparklesColors(first)
	if stats.count < 150 || stats.hueBucketsUsed(10) < 4 {
		t.Fatalf("ReduceMotion sparkles are not colorful: %+v", stats)
	}

	tt.Advance(1500 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("the ReduceMotion sparkles icon asked for a frame after repainting")
	}
	second := tt.Image()
	if diff := diffSparklesPixels(first, second); diff != 0 {
		t.Errorf("ReduceMotion sparkles changed %d pixels over time", diff)
	}
}

// TestAISparklesPausesWhenWindowInactive checks that an unfocused or hidden
// window draws the colourful still frame without asking for animation
// frames, and resumes the animation once the window becomes active again.
func TestAISparklesPausesWhenWindowInactive(t *testing.T) {
	tt := renderAISparklesTester(true, false)
	tt.SetWindowActive(false)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("the inactive window still asks for animation frames")
	}
	first := tt.Image()
	if stats := scanSparklesColors(first); stats.count < 150 || stats.hueBucketsUsed(10) < 4 {
		t.Fatalf("inactive sparkles lost their colours: %+v", stats)
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	if diff := diffSparklesPixels(first, tt.Image()); diff != 0 {
		t.Errorf("inactive sparkles changed %d pixels over time", diff)
	}

	tt.SetWindowActive(true)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("the active window did not resume the sparkle animation")
	}
	tt.Advance(900 * time.Millisecond)
	if diff := diffSparklesPixels(first, tt.Image()); diff < 100 {
		t.Errorf("after becoming active only %d pixels changed", diff)
	}
}

// TestAIHeaderButtonAnimatesSparklesAndStaysClickable checks the topic
// header's AI button keeps its label, animates its colorful icon and
// still receives clicks through it.
func TestAIHeaderButtonAnimatesSparklesAndStaysClickable(t *testing.T) {
	clicks := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Background(c.Theme().Surface).Center().Children(func() {
			aiSummaryHeaderButton(c, "AI 总结", func() { clicks++ })
		})
	}, 48, 48)
	if !tt.HasText("AI 总结") {
		t.Fatalf("AI button has no accessible label, texts = %q", tt.Texts())
	}
	if !tt.FramePending() {
		t.Fatal("the AI header button's sparkles do not ask for animation frames")
	}
	first := tt.Image()
	stats := scanSparklesColors(first)
	if stats.count < 35 || stats.hueBucketsUsed(2) < 3 {
		t.Errorf("AI header button icon is not colorful: %+v", stats)
	}
	// The 32×32 button sits centered in the 48×48 view, at 8..39.
	if stats.minX < 8 || stats.maxX >= 40 || stats.minY < 8 || stats.maxY >= 40 {
		t.Errorf("AI header button icon spills outside its button: %+v", stats)
	}

	tt.Advance(900 * time.Millisecond)
	second := tt.Image()
	if diff := diffSparklesPixels(first, second); diff < 15 {
		t.Errorf("after 900ms only %d pixels of the header icon changed", diff)
	}

	if err := tt.Click("AI 总结"); err != nil {
		t.Fatalf("click AI 总结: %v", err)
	}
	if clicks != 1 {
		t.Errorf("AI header button clicked %d times, want 1", clicks)
	}
}

// TestAISummaryDialogTitleAnimatesSparkles checks that the summary
// dialog's title shows the animated colorful sparkle beside its text.
func TestAISummaryDialogTitleAnimatesSparkles(t *testing.T) {
	tw := &TopicWindow{
		owner: &View{},
		topic: &api.TopicInfo{ID: 1, Title: "未配置 AI 的帖子", Content: "正文"},
	}
	tw.openAISummary()
	tt := ui.NewTester(tw.aiSummaryModal, 800, 600)
	if !tt.HasText("AI 总结") {
		t.Fatalf("dialog texts = %q, want the title", tt.Texts())
	}
	title, ok := tt.Find("AI 总结")
	if !ok {
		t.Fatal("dialog title text not found")
	}
	// The 16×16 sparkle sits left of the title text with an 8 DIP gap.
	area := image.Rect(
		int(title.X)-30, int(title.Y)-12,
		int(title.X)+int(title.W)+4, int(title.Y)+int(title.H)+12,
	).Intersect(image.Rect(0, 0, 800, 600))
	firstImg := tt.Image()
	stats := scanSparklesColors(firstImg.SubImage(area).(*image.RGBA))
	if stats.count < 20 || stats.hueBucketsUsed(2) < 3 {
		t.Errorf("dialog title sparkle is not colorful in %v: %+v", area, stats)
	}
	if !tt.FramePending() {
		t.Fatal("the dialog title sparkle does not ask for animation frames")
	}

	tt.Advance(900 * time.Millisecond)
	secondImg := tt.Image()
	firstArea := firstImg.SubImage(area).(*image.RGBA)
	secondArea := secondImg.SubImage(area).(*image.RGBA)
	if diff := diffSparklesPixels(firstArea, secondArea); diff < 10 {
		t.Errorf("after 900ms only %d pixels of the dialog title sparkle changed", diff)
	}
}
