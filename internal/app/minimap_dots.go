package app

import (
	"image"
	"math/bits"
	"strings"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/foursmith/vl/internal/theme"
)

type minimapDotCell struct {
	mask rune
	tint string
	ink  int
}

func minimapDotRows(samples []minimapSource, style minimapRasterStyle) ([]minimapRow, image.Rectangle) {
	const sourceColumnsPerDot = minimapSourceColumnsPerCell / 2
	// Braille numbers dots down each column, then assigns the bottom pair.
	dots := [minimapSamplesPerRow][2]rune{{1, 8}, {2, 16}, {4, 32}, {64, 128}}
	cells := make([][minimapWidth - 1]minimapDotCell, len(samples)/minimapSamplesPerRow)
	var bounds image.Rectangle
	for sample, source := range samples {
		y := sample / minimapSamplesPerRow
		for ink := range source.inkRanges(style.columns * minimapSourceColumnsPerCell) {
			for dot := ink.start / sourceColumnsPerDot; dot*sourceColumnsPerDot < ink.end; dot++ {
				x := dot / 2
				cell := &cells[y][x]
				left := dot * sourceColumnsPerDot
				cell.ink += min(ink.end, left+sourceColumnsPerDot) - max(ink.start, left)
				if cell.mask == 0 {
					// A terminal cell has one foreground color. Use its first ink color.
					cell.tint = ink.color
					if cell.tint == "" {
						cell.tint = style.foreground
					}
					bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
				}
				cell.mask |= dots[sample%minimapSamplesPerRow][dot%2]
			}
		}
	}

	background := uv.Style{Bg: lipgloss.Color(style.background)}
	slider := uv.Style{Bg: lipgloss.Color(style.slider)}
	type pens struct{ normal, active uv.Style }
	type tone struct {
		color    string
		coverage int
	}
	palette := map[tone]pens{{}: {normal: background, active: slider}}
	rows := make([]minimapRow, len(cells))
	for y := range cells {
		var normal, active strings.Builder
		var previous, previousActive uv.Style
		for x, cell := range cells[y][:style.columns] {
			glyph := ' '
			var key tone
			if cell.mask != 0 {
				glyph = 0x2800 + cell.mask
				// Each Braille cell shares one foreground. Quantize the
				// average ink per lit dot so sparse marks stay lighter.
				count := bits.OnesCount32(uint32(cell.mask))
				key = tone{cell.tint, (cell.ink + count/2) / count}
			}
			pair, ok := palette[key]
			if !ok {
				tint := theme.WithOpacity(key.color, .26+.06*float64(key.coverage))
				pair = pens{
					normal: uv.Style{Bg: background.Bg, Fg: lipgloss.Color(theme.Composite(tint, style.background))},
					active: uv.Style{Bg: slider.Bg, Fg: lipgloss.Color(theme.Composite(tint, style.slider))},
				}
				palette[key] = pair
			}
			pen := pair.normal
			activePen := pen
			if bounds.Empty() || x >= bounds.Min.X && x < bounds.Max.X {
				activePen = pair.active
			}
			normal.WriteString(pen.Diff(&previous))
			normal.WriteRune(glyph)
			active.WriteString(activePen.Diff(&previousActive))
			active.WriteRune(glyph)
			previous, previousActive = pen, activePen
		}
		normal.WriteString("\x1b[0m")
		active.WriteString("\x1b[0m")
		rows[y] = minimapRow{normal: normal.String(), active: active.String()}
	}
	return rows, bounds
}
