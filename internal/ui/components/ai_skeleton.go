package components

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Skeleton placeholder loading view for the AI summary dialog. Instead of a
// spinner or an illustration, grey rounded bars stand in for the summary's
// own layout — meta lines, the conclusion card, topic and comment points,
// and the margin column — while a soft sheen sweeps left to right across
// them. With ReduceMotion, or while the window is inactive, it stays still.

const aiSkeletonPeriod = 1700 // ms for one sheen sweep

type aiSkeletonColors struct {
	base, sheen, cardBase, cardSheen ui.Color
}

func aiSkeletonPaletteColors(pal aiSummaryPalette, dark bool) aiSkeletonColors {
	if dark {
		return aiSkeletonColors{
			base:      pal.text.Alpha(0.07),
			sheen:     pal.text.Alpha(0.14),
			cardBase:  pal.accent.Alpha(0.13),
			cardSheen: pal.accent.Alpha(0.26),
		}
	}
	return aiSkeletonColors{
		base:      pal.muted.Alpha(0.14),
		sheen:     ui.RGBA(255, 255, 255, 0.62),
		cardBase:  pal.accent.Alpha(0.12),
		cardSheen: pal.accent.Alpha(0.22),
	}
}

// aiSummarySkeletonLoading draws the placeholder skeleton for the loading
// state, laid out like aiSummaryContentView on wide and narrow windows.
func (t *TopicWindow) aiSummarySkeletonLoading(c *ui.Context, pal aiSummaryPalette, narrow bool, bodyH float32) {
	dark := c.Theme() != nil && c.Theme().Dark
	sc := aiSkeletonPaletteColors(pal, dark)
	still := c.Preferences().ReduceMotion || !c.WindowActive()

	ui.Column(c).FillWidth().Height(bodyH).
		Label("骨架占位加载动画").
		Children(func() {
			ui.Box(c).FillWidth().Grow(1).IgnoreInput(true).Children(func() {
				if narrow {
					aiSkeletonNarrow(c, pal, sc, still)
					return
				}
				aiSkeletonWide(c, pal, sc, still)
			})

			ui.Box(c).FillWidth().Height(28).Padding(0, 0, 10, 0).Center().Children(func() {
				ui.Text(c, "正在总结主题与评论，请稍候").FontSize(11.5).TextColor(pal.muted)
			})
		})
}

// skeletonBar draws one rounded placeholder bar of width percent % of its
// parent and the given height, with the sheen band passing after delay.
func skeletonBar(c *ui.Context, sc aiSkeletonColors, widthPct, height, radius, delay float32, accent bool, still bool) {
	if radius <= 0 {
		radius = height / 2
	}
	base, sheen := sc.base, sc.sheen
	if accent {
		base, sheen = sc.cardBase, sc.cardSheen
	}
	ui.Box(c).WidthPercent(widthPct).Height(height).Radius(radius).
		Shrink(0).IgnoreInput(true).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if !still {
				p.AnimationFrameRate(30)
			}
			p.Fill(r, base, radius)
			if still || r.W <= 0 {
				return
			}
			phase := aiSkeletonPhase(p.Now().UnixNano(), delay)
			bandW := r.W * 0.6
			x := r.X - bandW + (r.W+bandW)*phase

			p.Clip(r, radius, func() {
				p.FillGradient(ui.Rect{X: x, Y: r.Y, W: bandW, H: r.H}, ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{
						{Color: sheen.Alpha(0), At: 0},
						{Color: sheen, At: 0.5},
						{Color: sheen.Alpha(0), At: 1},
					},
				}, 0)
			})
		})
}

// aiSkeletonPhase returns a 0..1 sweep position offset by delay, wrapping
// cleanly without NaNs.
func aiSkeletonPhase(nowNano int64, delay float32) float32 {
	cycle := nowNano % int64(aiSkeletonPeriod*1_000_000)
	if cycle < 0 {
		cycle += int64(aiSkeletonPeriod * 1_000_000)
	}
	phase := float64(cycle)/float64(aiSkeletonPeriod*1_000_000) + float64(delay)
	phase -= math.Floor(phase)
	return float32(phase)
}

// skeletonSectionLabel draws the small bar standing in for a section title.
func skeletonSectionLabel(c *ui.Context, sc aiSkeletonColors, widthPct, delay float32, still bool) {
	skeletonBar(c, sc, widthPct, 10, 5, delay, false, still)
}

func aiSkeletonVerdictCard(c *ui.Context, sc aiSkeletonColors, still bool) {
	ui.Box(c).FillWidth().Radius(10).Background(sc.cardBase.Alpha(0.5)).
		Padding(12, 14).IgnoreInput(true).Children(func() {
		ui.Column(c).FillWidth().Gap(9).Children(func() {
			skeletonBar(c, sc, 22, 9, 4, 0.06, false, still)
			skeletonBar(c, sc, 74, 20, 5, 0.10, true, still)
			skeletonBar(c, sc, 58, 20, 5, 0.14, true, still)
			skeletonBar(c, sc, 86, 11, 5, 0.18, false, still)
		})
	})
}

func aiSkeletonPoints(c *ui.Context, sc aiSkeletonColors, headingPct float32, widths [][2]float32, still bool) {
	ui.Column(c).FillWidth().Gap(8).IgnoreInput(true).Children(func() {
		skeletonSectionLabel(c, sc, headingPct, 0.08, still)
		for i, pair := range widths {
			d := float32(0.12 + float32(i)*0.05)
			ui.Column(c).FillWidth().Gap(6).Padding(0, 0, 2, 10).IgnoreInput(true).Children(func() {
				skeletonBar(c, sc, pair[0], 11, 5, d, false, still)
				if pair[1] > 0 {
					skeletonBar(c, sc, pair[1], 10, 5, d+0.03, false, still)
				}
			})
		}
	})
}

func aiSkeletonWide(c *ui.Context, pal aiSummaryPalette, sc aiSkeletonColors, still bool) {
	ui.Row(c).FillWidth().FillHeight().AlignItems(ui.Stretch).IgnoreInput(true).Children(func() {
		ui.Column(c).Grow(1).FillHeight().Padding(14, 24, 8, 28).Gap(14).IgnoreInput(true).Children(func() {
			// Topic meta context lines.
			ui.Column(c).FillWidth().Gap(7).IgnoreInput(true).Children(func() {
				skeletonBar(c, sc, 30, 10, 5, 0.0, false, still)
				skeletonBar(c, sc, 80, 13, 6, 0.03, false, still)
			})

			aiSkeletonVerdictCard(c, sc, still)
			aiSkeletonPoints(c, sc, 15, [][2]float32{
				{92, 68}, {84, 54}, {96, 62},
			}, still)
			aiSkeletonPoints(c, sc, 18, [][2]float32{
				{88, 0}, {76, 0},
			}, still)
		})

		// Right margin column ("AI 观点" 边注栏) placeholder.
		ui.Box(c).Width(aiSummaryMarginWidth).FillHeight().
			Background(pal.margin).BorderWidth(0, 0, 0, 1).BorderColor(pal.hair).
			IgnoreInput(true).Children(func() {
			ui.Column(c).FillWidth().Padding(18, 20).Gap(11).IgnoreInput(true).Children(func() {
				skeletonBar(c, sc, 32, 20, 10, 0.1, true, still)
				ui.Column(c).FillWidth().Gap(7).IgnoreInput(true).Children(func() {
					skeletonBar(c, sc, 94, 14, 6, 0.16, false, still)
					skeletonBar(c, sc, 66, 14, 6, 0.2, false, still)
				})
				ui.Column(c).FillWidth().Gap(7).IgnoreInput(true).Children(func() {
					skeletonBar(c, sc, 100, 10, 5, 0.24, false, still)
					skeletonBar(c, sc, 92, 10, 5, 0.27, false, still)
					skeletonBar(c, sc, 56, 10, 5, 0.3, false, still)
				})
				for i := 0; i < 2; i++ {
					d := float32(0.34 + float32(i)*0.06)
					ui.Column(c).FillWidth().Gap(6).IgnoreInput(true).Children(func() {
						skeletonBar(c, sc, 26, 9, 4, d, false, still)
						skeletonBar(c, sc, 96, 10, 5, d+0.02, false, still)
						skeletonBar(c, sc, 74, 10, 5, d+0.04, false, still)
					})
				}
				ui.Box(c).FillWidth().Radius(8).Background(sc.base).Padding(10).IgnoreInput(true).Children(func() {
					ui.Column(c).FillWidth().Gap(7).IgnoreInput(true).Children(func() {
						skeletonBar(c, sc, 92, 9, 4, 0.5, false, still)
						skeletonBar(c, sc, 64, 9, 4, 0.53, false, still)
					})
				})
			})
		})
	})
}

func aiSkeletonNarrow(c *ui.Context, pal aiSummaryPalette, sc aiSkeletonColors, still bool) {
	ui.Column(c).FillWidth().Padding(12, 16, 4, 16).Gap(12).IgnoreInput(true).Children(func() {
		ui.Column(c).FillWidth().Gap(6).IgnoreInput(true).Children(func() {
			skeletonBar(c, sc, 46, 10, 5, 0.0, false, still)
			skeletonBar(c, sc, 82, 12, 6, 0.03, false, still)
		})
		aiSkeletonVerdictCard(c, sc, still)
		ui.Column(c).FillWidth().Gap(7).IgnoreInput(true).Children(func() {
			skeletonBar(c, sc, 28, 18, 9, 0.1, true, still)
			skeletonBar(c, sc, 88, 13, 6, 0.14, false, still)
			skeletonBar(c, sc, 64, 13, 6, 0.17, false, still)
		})
		aiSkeletonPoints(c, sc, 22, [][2]float32{{92, 70}, {84, 0}}, still)
		aiSkeletonPoints(c, sc, 24, [][2]float32{{86, 0}}, still)
	})
}
