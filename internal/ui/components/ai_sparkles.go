package components

import (
	"math"
	"time"

	"mygo_demo/internal/ui/components/icons"

	"github.com/egoist/mygo/ui"
)

const (
	// The sparkle icon moves continuously while it shows, so it asks for
	// frames itself: a slow turn of its colours, a faster twinkle of the two
	// small stars and a gentle breath of the big one.
	aiSparkleFrameRate     = 30
	aiSparkleSpinPeriod    = 4200 * time.Millisecond
	aiSparkleTwinklePeriod = 2200 * time.Millisecond
	aiSparkleBreathPeriod  = 3000 * time.Millisecond
	// aiSparkleStillSpin is the gradient's place for a frame drawn without
	// motion, as the desktop asks with ReduceMotion: it still shows the
	// whole palette across the star.
	aiSparkleStillSpin float32 = 0.08
)

var (
	aiSparklesStar = ui.MustParsePath(icons.SparklesStarPath).
			Cap(ui.RoundCap).Join(ui.RoundJoin)
	aiSparklesBigTwinkle = ui.MustParsePath(icons.SparklesBigTwinklePath).
				Cap(ui.RoundCap).Join(ui.RoundJoin)
	aiSparklesSmallTwinkle = ui.MustParsePath(icons.SparklesSmallTwinklePath).
				Cap(ui.RoundCap).Join(ui.RoundJoin)

	// The four hues the stroke cycles through, bright on a dark surface
	// and deeper on a light one, so the icon stays vivid in both themes.
	aiSparklesDarkHues = [4]ui.Color{
		ui.Hex("#22D3EE"), // cyan
		ui.Hex("#818CF8"), // indigo
		ui.Hex("#F472B6"), // pink
		ui.Hex("#FBBF24"), // amber
	}
	aiSparklesLightHues = [4]ui.Color{
		ui.Hex("#0891B2"), // cyan
		ui.Hex("#6D28D9"), // violet
		ui.Hex("#DB2777"), // pink
		ui.Hex("#D97706"), // amber
	}

	aiSparklesDarkStroke  = aiSparklesStops(aiSparklesDarkHues, 1)
	aiSparklesLightStroke = aiSparklesStops(aiSparklesLightHues, 1)
	aiSparklesDarkFill    = aiSparklesStops(aiSparklesDarkHues, 0.16)
	aiSparklesLightFill   = aiSparklesStops(aiSparklesLightHues, 0.12)
)

// aiSparklesStops lays the four hues around a conic turn, closing the loop
// on the first hue so a turning gradient has no seam.
func aiSparklesStops(hues [4]ui.Color, alpha float32) []ui.GradientStop {
	return []ui.GradientStop{
		{Color: hues[0].Alpha(alpha), At: 0},
		{Color: hues[1].Alpha(alpha), At: 0.25},
		{Color: hues[2].Alpha(alpha), At: 0.5},
		{Color: hues[3].Alpha(alpha), At: 0.75},
		{Color: hues[0].Alpha(alpha), At: 1},
	}
}

// aiSparklesCycle returns how far now is into a period, from 0 up to 1.
func aiSparklesCycle(now time.Time, period time.Duration) float32 {
	ns := now.UnixNano() % int64(period)
	if ns < 0 {
		ns += int64(period)
	}
	return float32(float64(ns) / float64(period))
}

// aiSparklesPulse turns a cycle into a smooth 0-to-1-to-0 pulse.
func aiSparklesPulse(phase float32) float32 {
	return 0.5 + 0.5*float32(math.Sin(2*math.Pi*float64(phase)))
}

// aiSparklesPlace maps Sparkles' 24×24 viewBox into the icon rect and runs
// fn with the icon scaled by q around its viewBox point (px, py), so the
// star and twinkles can each pulse around their own centre.
func aiSparklesPlace(p *ui.Painter, ox, oy, base, px, py, q float32, fn func()) {
	s := base * q
	ax := ox + base*px*(1-q)
	ay := oy + base*py*(1-q)
	t := ui.Scaling(s, s)
	if ax != 0 || ay != 0 {
		t = t.Then(ui.Translation(ax, ay))
	}
	p.Transform(t, 0, 0, fn)
}

// aiSparkles draws the Sparkles cluster at size×size DIPs as a colourful
// icon: the outline follows a turning conic gradient, the big star holds a
// faint wash of its hues and breathes, and the two plus-shaped twinkles
// swell and fade in turn. With ReduceMotion set, or while the window is not
// active, it keeps a static colourful frame and asks for no animation frames;
// the window redraws it when it becomes active again.
func aiSparkles(c *ui.Context, size float32) ui.Element {
	th := c.Theme()
	still := c.Preferences().ReduceMotion || !c.WindowActive()
	return ui.Box(c).Size(size, size).IgnoreInput(true).
		Draw(func(p *ui.Painter, r ui.Rect) {
			drawAISparkles(p, r, th, still)
		})
}

func drawAISparkles(p *ui.Painter, r ui.Rect, th *ui.Theme, still bool) {
	side := min(r.W, r.H)
	if side <= 0 {
		return
	}

	spin, twinkle, breath := aiSparkleStillSpin, float32(0), float32(0)
	if !still {
		p.AnimationFrameRate(aiSparkleFrameRate)
		now := p.Now()
		spin = aiSparklesCycle(now, aiSparkleSpinPeriod)
		twinkle = aiSparklesCycle(now, aiSparkleTwinklePeriod)
		breath = aiSparklesCycle(now, aiSparkleBreathPeriod)
	}

	ox := r.X + (r.W-side)/2
	oy := r.Y + (r.H-side)/2
	base := side / 24

	starScale := float32(1)
	bigPulse, smallPulse := float32(1), float32(1)
	bigAlpha, smallAlpha := float32(1), float32(1)
	if !still {
		starScale = 1 + 0.035*float32(math.Sin(2*math.Pi*float64(breath)))
		bigPulse = 0.88 + 0.18*aiSparklesPulse(twinkle)
		smallPulse = 0.88 + 0.18*aiSparklesPulse(twinkle+0.5)
		bigAlpha = 0.4 + 0.6*aiSparklesPulse(twinkle)
		smallAlpha = 0.4 + 0.6*aiSparklesPulse(twinkle+0.5)
	}

	stroke, fill := aiSparklesLightStroke, aiSparklesLightFill
	dark := th != nil && th.Dark
	if dark {
		stroke, fill = aiSparklesDarkStroke, aiSparklesDarkFill
	}
	angle := spin * 360

	// The main star carries a faint wash of the gradient under its stroke.
	// The star's own bounds centre is where a conic gradient turns, so its
	// viewBox centre (12, 12) is the point that breathes.
	aiSparklesPlace(p, ox, oy, base, 12, 12, starScale, func() {
		p.FillPathConicGradient(aiSparklesStar, ui.ConicGradient{
			Stops: fill,
			Angle: angle,
		})
		p.StrokePathConicGradient(aiSparklesStar, 2, ui.ConicGradient{
			Stops: stroke,
			Angle: angle,
		})
	})

	hues := aiSparklesLightHues
	if dark {
		hues = aiSparklesDarkHues
	}
	// The big twinkle at the top right and the small one at the bottom left
	// pulse out of step, and their gradients start at different hues so the
	// cluster reads as one moving flow rather than three matching discs.
	aiSparklesPlace(p, ox, oy, base, 20, 5, bigPulse, func() {
		p.StrokePathConicGradient(aiSparklesBigTwinkle, 2, ui.ConicGradient{
			Stops: aiSparklesStops(hues, bigAlpha),
			Angle: angle + 35,
		})
	})
	aiSparklesPlace(p, ox, oy, base, 4, 18, smallPulse, func() {
		p.StrokePathConicGradient(aiSparklesSmallTwinkle, 2, ui.ConicGradient{
			Stops: aiSparklesStops(hues, smallAlpha),
			Angle: angle - 35,
		})
	})
}

// aiSummaryHeaderButton is the topic header's AI summary button: a 32×32
// header button whose icon is the animated Sparkles cluster.
func aiSummaryHeaderButton(c *ui.Context, label string, action func()) {
	headerButtonIcon(c, label, action, func() ui.Element {
		return aiSparkles(c, 17)
	})
}
