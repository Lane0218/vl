package app

import (
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/foursmith/vl/internal/editor"
	"github.com/foursmith/vl/internal/highlight"
)

const (
	minimapWidth                = 10
	minimapMinMainWidth         = 76
	minimapSamplesPerRow        = 4
	minimapSourceColumnsPerCell = 8
	minimapStyleDots            = "dots"
)

type minimapDrag struct {
	doc    *editor.Document
	y, top int
}

func (m *Model) editorWidth() int {
	width := m.mainWidth()
	if m.minimapEnabled && !m.monochrome &&
		width >= minimapMinMainWidth && m.height >= 8 && m.editing() {
		return width - minimapWidth
	}
	return width
}

func (m *Model) resizeIfEditorWidthChanged(before int) {
	if m.editorWidth() != before {
		m.resize()
	}
}

func (m *Model) minimapAt(x, y int) bool {
	return x >= m.mainX()+m.editorWidth() && x < m.mainX()+m.mainWidth() &&
		y >= m.contentRow() && y < m.bodyHeight()
}

type minimapLayout struct {
	height, extent, rows, maxTop int
}

func (m *Model) minimapLayout(t *tab) minimapLayout {
	height := m.contentHeight()
	rows := t.editorDisplayRow(len(t.doc.Lines())-1) + 1
	if c := t.markdownImages; c != nil && len(c.blocks) > 0 {
		last := c.blocks[len(c.blocks)-1]
		rows = max(rows, last.first+last.region.Rows)
	}
	maxTop := m.editorMaxTop(t)
	return minimapLayout{height, max(height*minimapSamplesPerRow, rows, maxTop+height), rows, maxTop}
}

// Each terminal row contains four samples. Long files are sampled across the
// entire document so the overview stays fixed as the editor scrolls.
func (l minimapLayout) displayRow(sample int) int {
	return int(int64(sample) * int64(l.extent) / int64(l.height*minimapSamplesPerRow))
}

func (l minimapLayout) viewport(top, first, last int) (start, end int) {
	height, extent := int64(l.height), int64(l.extent)
	last = min(last, int((int64(l.rows)*height+extent-1)/extent))
	first = min(first, last)
	// Snap the size once. Rounding each edge independently makes a fixed
	// editor viewport gain or lose a terminal row as it moves.
	size := min(last-first, max(1, int((height*height+extent/2)/extent)))
	start = min(max(first, int(int64(top)*height/extent)), last-size)
	return start, start + size
}

type minimapProjection struct {
	minimapGeometry
	text string
}

type minimapGeometry struct {
	layout        minimapLayout
	firstFoldRow  *int
	imageRevision uint64
}

func (m *Model) minimapProjection(t *tab) minimapProjection {
	projection := minimapProjection{text: t.doc.Text, minimapGeometry: minimapGeometry{layout: m.minimapLayout(t)}}
	if len(t.foldRows) > 0 {
		// Folding replaces this slice, so its identity tracks the projection.
		projection.firstFoldRow = &t.foldRows[0]
	}
	if t.markdownImages != nil {
		projection.imageRevision = t.markdownImages.layoutRevision
	}
	return projection
}

func (p minimapProjection) sampleRows(t *tab) func(func(int, int) bool) {
	return func(yield func(int, int) bool) {
		for sample := range p.layout.height * minimapSamplesPerRow {
			display := p.layout.displayRow(sample)
			if display >= p.layout.rows {
				return
			}
			line, image, _ := t.editorDisplayAt(display)
			if image == nil && !yield(sample, line) {
				return
			}
		}
	}
}

type minimapState struct {
	pending *minimapHighlightRequest
	syntax  *minimapHighlightResult
	gutter  minimapGutterCache
}

type minimapRasterKey struct {
	minimapRasterStyle
	projection minimapProjection
	syntax     *minimapHighlightResult
}

type minimapRasterStyle struct {
	dots                           bool
	cellWidth, cellHeight          int
	foreground, background, slider string
}

type minimapRow struct {
	normal, active string
}

func (m *Model) minimapRows() (lines []minimapRow, gutter []string, start, end int) {
	if m.editorWidth() == m.mainWidth() {
		return nil, nil, 0, 0
	}
	t := &m.tabs[m.activeTab]
	projection := m.minimapProjection(t)
	raster, start, end := m.minimapViewport(t, projection)
	gutter = m.minimapGutter(t, projection.minimapGeometry)
	if raster != nil {
		if !raster.key.dots && !m.kittySupported {
			return raster.classicRows(), gutter, start, end
		}
		return raster.rows, gutter, start, end
	}
	return nil, gutter, start, end
}

func (m *Model) minimapViewport(t *tab, projection minimapProjection) (*minimapRaster, int, int) {
	layout, top := projection.layout, t.editorDisplayTop()
	if raster := m.minimapRaster; raster != nil && raster.document == t.doc &&
		raster.key.projection.minimapGeometry == projection.minimapGeometry && raster.key.minimapRasterStyle == m.minimapStyle() {
		start, end := layout.viewport(top, raster.bounds.Min.Y, raster.bounds.Max.Y)
		return raster, start, end
	}
	start, end := layout.viewport(top, 0, layout.height)
	return nil, start, end
}

func (m *Model) minimapKey(t *tab, projection minimapProjection) minimapRasterKey {
	return minimapRasterKey{minimapRasterStyle: m.minimapStyle(), projection: projection, syntax: t.minimap.syntax}
}

func (m *Model) minimapStyle() minimapRasterStyle {
	style := minimapRasterStyle{
		dots:       true,
		foreground: m.colors.Foreground, background: m.colors.MinimapBackground, slider: m.colors.MinimapSlider,
	}
	const maxPixels = 1 << 20
	height, cw, ch := m.contentHeight(), m.cellWidth, m.cellHeight
	if !m.minimapDots && m.imagePreviewSupported() && height <= 255 && cw > 0 && cw <= 128 && ch > 0 && ch <= 256 &&
		(minimapWidth-1)*height*cw*ch <= maxPixels {
		style.dots, style.cellWidth, style.cellHeight = false, cw, ch
	}
	return style
}

type minimapSource struct {
	text  string
	spans []highlight.Span
}

type minimapSample struct{ index, line int }

func minimapSamples(t *tab, projection minimapProjection) []minimapSample {
	samples := make([]minimapSample, 0, min(len(t.doc.Lines()), projection.layout.height*minimapSamplesPerRow))
	for index, line := range projection.sampleRows(t) {
		samples = append(samples, minimapSample{index, line})
	}
	return samples
}

func minimapSources(source []string, mapping []minimapSample, key minimapRasterKey) []minimapSource {
	samples := make([]minimapSource, key.projection.layout.height*minimapSamplesPerRow)
	var colors editorHighlightRows
	if key.syntax != nil {
		before := key.syntax.source
		prefix, suffix := len(source), 0
		if key.syntax.request.projection.text != key.projection.text {
			prefix, suffix = highlight.UnchangedEdges(before, source)
		}
		colors = editorHighlightRows{
			spans: key.syntax.spans, prefix: prefix, suffixStart: len(source) - suffix,
			shift: len(before) - len(source),
		}
	}
	for _, sample := range mapping {
		samples[sample.index] = minimapSource{source[sample.line], colors.at(sample.line)}
	}
	return samples
}

type minimapInkRange struct {
	start, end int
	color      string
}

func (s minimapSource) inkRanges(limit int) func(func(minimapInkRange) bool) {
	return func(yield func(minimapInkRange) bool) {
		col, offset, span := 0, 0, 0
		iter := graphemes.FromString(s.text)
		for col < limit && iter.Next() {
			cluster := iter.Value()
			width, ink := 1, cluster != " "
			if cluster == "\t" {
				width, ink = 4-col%4, false
			} else if len(cluster) != 1 || cluster[0] >= 127 || cluster[0] < 32 {
				width = ansi.StringWidth(displayCluster(cluster, col))
				ink = strings.IndexFunc(cluster, minimapInk) >= 0
			}
			for span < len(s.spans) && s.spans[span].End <= offset {
				span++
			}
			color := ""
			if span < len(s.spans) && s.spans[span].Start <= offset {
				color = s.spans[span].Color
			}
			if ink && !yield(minimapInkRange{col, min(col+width, limit), color}) {
				return
			}
			offset += utf8.RuneCountInString(cluster)
			col += width
		}
	}
}

func minimapInk(r rune) bool { return !unicode.IsSpace(r) && !unicode.IsControl(r) }

func (m *Model) beginMinimapDrag(y int) {
	t := &m.tabs[m.activeTab]
	projection := m.minimapProjection(t)
	layout, top := projection.layout, t.editorDisplayTop()
	y -= m.contentRow()
	_, start, end := m.minimapViewport(t, projection)
	if y < start || y >= end {
		center := layout.displayRow(y*minimapSamplesPerRow + minimapSamplesPerRow/2)
		top = min(layout.maxTop, max(0, center-layout.height/2))
		if y == 0 {
			top = 0
		} else if y == layout.height-1 {
			top = layout.maxTop
		}
		t.setEditorDisplayTop(top)
	}
	m.minimapDrag = &minimapDrag{t.doc, y, top}
}

func (m *Model) dragMinimap(y int) {
	drag := m.minimapDrag
	if m.document() != drag.doc || m.editorWidth() == m.mainWidth() || m.modal != "" {
		m.minimapDrag = nil
		return
	}
	t := &m.tabs[m.activeTab]
	layout := m.minimapLayout(t)
	y -= m.contentRow()
	delta := layout.displayRow(y*minimapSamplesPerRow) - layout.displayRow(drag.y*minimapSamplesPerRow)
	top := min(layout.maxTop, max(0, drag.top+delta))
	// The viewport can round to a single cell in large files. Dragging past
	// either edge still reaches the first or last possible scroll position.
	if y < 0 {
		top = 0
	} else if y >= layout.height {
		top = layout.maxTop
	}
	t.setEditorDisplayTop(top)
}

func (m *Model) setMinimap(enabled, dots bool) tea.Cmd {
	width := m.editorWidth()
	m.minimapEnabled, m.minimapDots = enabled, dots
	m.resizeIfEditorWidthChanged(width)
	return m.savePreferences()
}

func (m *Model) openMinimapPicker() tea.Cmd {
	m.palette = nil
	current := 0
	for i, choice := range []struct {
		id, label     string
		enabled, dots bool
	}{
		{id: "auto", label: m.tr("Automatic"), enabled: true},
		{id: minimapStyleDots, label: m.tr("Dots"), enabled: true, dots: true},
		{id: "off", label: m.tr("Off"), dots: m.minimapDots},
	} {
		key := ""
		if m.minimapEnabled == choice.enabled && m.minimapDots == choice.dots {
			key = m.tr("Current")
			current = i
		}
		m.palette = append(m.palette, action{id: choice.id, label: choice.label, key: key, run: func() tea.Cmd {
			return m.setMinimap(choice.enabled, choice.dots)
		}})
	}
	m.prompt("minimap", m.tr("Minimap"), "")
	m.selectPickerIndex(current)
	return nil
}
