package app

import (
	"sort"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/foursmith/vl/internal/highlight"
)

type editorWrapPoint struct{ byteIndex, column, cell int }

type editorWrapSegment struct {
	start, end editorWrapPoint
	left       int
}

type editorWrappedLine struct {
	visible, first int // Row after folding, and screen row before inserting images.
	segments       []editorWrapSegment
}

type editorWrapLayout struct {
	text       string
	source     []string
	width      int
	firstFold  *int
	withTables bool
	lines      []editorWrappedLine
}

func wrapEditorLine(text string, width int, padding tablePadding) []editorWrapSegment {
	var segments []editorWrapSegment
	var start, point, preferred editorWrapPoint
	left := 0
	seenText := false
	iter := graphemes.FromString(text)
	for iter.Next() {
		cluster := iter.Value()
		cell := point.cell + padding[point.byteIndex]
		end := editorWrapPoint{iter.End(), point.column + utf8.RuneCountInString(cluster), cell + displayClusterWidth(cluster, cell)}
		if end.cell-left > width && point.byteIndex > start.byteIndex {
			split := point
			if preferred.byteIndex > start.byteIndex && end.cell-preferred.cell <= width {
				split = preferred
			}
			segments = append(segments, editorWrapSegment{start, split, left})
			start, left = split, split.cell
		}
		if point == start && end.cell-left > width {
			// A table gap may exceed the viewport. Start at the glyph on this row.
			left = cell
		}
		point = end
		r, _ := utf8.DecodeRuneInString(cluster)
		if space := unicode.IsSpace(r); space || r == '-' {
			if seenText {
				preferred = point
			}
		} else {
			seenText = true
		}
	}
	if len(segments) == 0 && left == 0 {
		return nil
	}
	return append(segments, editorWrapSegment{start, point, left})
}

func (m *Model) setEditorWordWrap(enabled bool) {
	if m.editorWordWrap == enabled {
		return
	}
	m.editorWordWrap = enabled
	if !enabled {
		for i := range m.tabs {
			t := &m.tabs[i]
			t.wrap, t.topWrapColumn, t.verticalGoal = nil, 0, editorVerticalGoal{}
			t.renderedRows = nil
		}
	}
	m.cancelFlash()
	m.resize()
}

func (m *Model) syncEditorRows(t *tab) {
	if m.editorWordWrap {
		t.syncWrap(max(1, m.editorWidth()-editorGutterWidth))
	}
	m.syncMarkdownImageRows(t)
}

func (t *tab) syncWrap(width int) {
	t.syncCodeScopes()
	var firstFold *int
	if len(t.foldRows) > 0 {
		firstFold = &t.foldRows[0]
	}
	previous := t.wrap
	if previous != nil && previous.width == width && previous.text == t.doc.Text && previous.firstFold == firstFold {
		return
	}
	source, tables := t.doc.Lines(), t.tableRows()
	layout := &editorWrapLayout{text: t.doc.Text, source: source, width: width, firstFold: firstFold, withTables: len(tables) > 0}
	prefix, suffix := 0, 0
	if previous != nil && previous.width == width && previous.firstFold == nil && firstFold == nil && !previous.withTables && !layout.withTables {
		prefix, suffix = highlight.UnchangedEdges(previous.source, source)
	}
	count := len(source)
	if firstFold != nil {
		count = len(t.foldRows)
	}
	extra := 0
	for visible := 0; visible < count; visible++ {
		line := visible
		if firstFold != nil {
			line = t.foldRows[visible]
		}
		text, padding := source[line], tables[line]
		var segments []editorWrapSegment
		switch {
		case line < prefix:
			segments = previous.segments(line)
		case line >= len(source)-suffix:
			segments = previous.segments(line + len(previous.source) - len(source))
		case len(padding) > 0 || len(text) > width/4 && (len(text) > width || !t.doc.PlainASCII(line)):
			segments = wrapEditorLine(text, width, padding)
		}
		if len(segments) > 0 {
			layout.lines = append(layout.lines, editorWrappedLine{visible, visible + extra, segments})
			extra += len(segments) - 1
		}
	}
	t.wrap = layout
}

func (w *editorWrapLayout) segments(visible int) []editorWrapSegment {
	if w == nil {
		return nil
	}
	i := sort.Search(len(w.lines), func(i int) bool { return w.lines[i].visible >= visible })
	if i < len(w.lines) && w.lines[i].visible == visible {
		return w.lines[i].segments
	}
	return nil
}

func (w *editorWrapLayout) row(visible int) int {
	if w == nil {
		return visible
	}
	i := sort.Search(len(w.lines), func(i int) bool { return w.lines[i].visible >= visible })
	if i == 0 {
		return visible
	}
	prev := w.lines[i-1]
	return visible + prev.first - prev.visible + len(prev.segments) - 1
}

func (w *editorWrapLayout) rowAt(row int) (visible, segment int) {
	if w == nil {
		return row, 0
	}
	i := sort.Search(len(w.lines), func(i int) bool { return w.lines[i].first > row })
	if i == 0 {
		return row, 0
	}
	prev := w.lines[i-1]
	if offset := row - prev.first; offset < len(prev.segments) {
		return prev.visible, offset
	}
	return row - (prev.first - prev.visible + len(prev.segments) - 1), 0
}

func (t *tab) wrapSegments(line int) []editorWrapSegment {
	if t.wrap == nil {
		return nil
	}
	return t.wrap.segments(t.visibleRow(line))
}

func editorWrapIndex(segments []editorWrapSegment, column int) int {
	return max(0, sort.Search(len(segments), func(i int) bool { return segments[i].start.column > column })-1)
}

// The editor uses source rune columns and screen cell columns independently.
func (t *tab) editorCaret(line, column int) (screenRow, cell int) {
	screenRow = t.editorDisplayRow(line)
	segments := t.wrapSegments(line)
	if len(segments) == 0 {
		cell = t.editorColumn(line, column) - t.left
	} else {
		index := editorWrapIndex(segments, column)
		segment := segments[index]
		visual, col := segment.start.cell, segment.start.column
		source := t.doc.Lines()[line][segment.start.byteIndex:segment.end.byteIndex]
		padding := t.tableRows()[line]
		iter := graphemes.FromString(source)
		for iter.Next() {
			visual += padding[segment.start.byteIndex+iter.Start()]
			if col >= column {
				break
			}
			visual += displayClusterWidth(iter.Value(), visual)
			col += utf8.RuneCountInString(iter.Value())
		}
		screenRow += index
		cell = visual - segment.left
	}
	if t.wrap != nil {
		cell = min(cell, t.wrap.width-1)
	}
	return screenRow, cell
}

func (t *tab) editorColumnAt(line, index, cell int) int {
	source, padding := t.doc.Lines()[line], t.tableRows()[line]
	segments := t.wrapSegments(line)
	if len(segments) == 0 {
		return textColumn(source, cell+t.left, padding)
	}
	segment := segments[index]
	visual, col, previous := segment.start.cell, segment.start.column, segment.start.column
	goal := segment.left + max(0, cell)
	iter := graphemes.FromString(source[segment.start.byteIndex:segment.end.byteIndex])
	for iter.Next() {
		visual += padding[segment.start.byteIndex+iter.Start()]
		visual += displayClusterWidth(iter.Value(), visual)
		if visual > goal {
			return col
		}
		previous, col = col, col+utf8.RuneCountInString(iter.Value())
	}
	if index+1 < len(segments) {
		return previous // The end boundary belongs to the next screen row.
	}
	return col
}

type editorVerticalGoal struct {
	layout       *editorWrapLayout
	cursor, cell int
}

func (t *tab) editorScreenTarget(row, delta, cell int) (line, column int) {
	last := t.editorLastTextRow()
	row = min(last, max(0, row+delta))
	line, image, index := t.editorDisplayAt(row)
	if image != nil {
		if delta > 0 {
			for image != nil {
				line, image, index = t.editorDisplayAt(image.first + image.region.Rows)
			}
		} else {
			index = max(0, len(t.wrapSegments(line))-1)
		}
	}
	return line, t.editorColumnAt(line, index, cell)
}

func (t *tab) wrappedMotionTarget(delta int) (line, column, cell int) {
	line, column = t.doc.Position()
	row, cell := t.editorCaret(line, column)
	if goal := t.verticalGoal; goal.layout == t.wrap && goal.cursor == t.doc.Cursor {
		cell = goal.cell
	}
	if target := min(t.editorLastTextRow(), max(0, row+delta)); target != row {
		line, column = t.editorScreenTarget(row, delta, cell)
	}
	return line, column, cell
}

func (m *Model) moveWrappedCursor(delta int, extend bool) {
	t := &m.tabs[m.activeTab]
	d := t.doc
	anchor := d.Anchor
	if anchor < 0 {
		anchor = d.Cursor
	}
	line, col, cell := t.wrappedMotionTarget(delta)
	d.SetPosition(line, col)
	if extend {
		d.Anchor = anchor
	}
	t.verticalGoal = editorVerticalGoal{t.wrap, d.Cursor, cell}
}

func (m *Model) scrollWrappedPage(delta int) {
	t := &m.tabs[m.activeTab]
	target := func(line, col, delta int) (int, int) {
		row, cell := t.editorCaret(line, col)
		top := t.editorDisplayTop()
		row = min(top+m.contentHeight()-1, max(top, row))
		t.setEditorDisplayTop(top + delta)
		m.clampEditorScroll(t)
		return t.editorScreenTarget(row, delta, cell)
	}
	if m.vimDisabled {
		line, col := t.doc.Position()
		t.doc.SetPosition(target(line, col, delta))
	} else {
		t.vim.ScrollPage(t.doc, delta, target)
	}
	m.ensureEditor()
}
