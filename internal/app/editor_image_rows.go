package app

import (
	"sort"

	"github.com/foursmith/vl/internal/imagepreview"
)

func (m *Model) syncMarkdownImageRows(t *tab) {
	cache := t.markdownImages
	if cache == nil {
		return
	}
	w := min(48, m.editorWidth()-editorGutterWidth)
	h := min(12, m.contentHeight()/2)
	if !m.kittySupported || w <= 0 || h <= 0 {
		if len(cache.blocks) > 0 {
			cache.layoutRevision++
		}
		cache.key, cache.blocks = markdownImageLayoutKey{}, nil
		t.topImageOffset = 0
		return
	}
	t.syncCodeScopes()
	key := markdownImageLayoutKey{source: t.doc.Text, width: w, height: h, cellWidth: m.cellWidth, cellHeight: m.cellHeight, wrap: t.wrap}
	if len(t.foldRows) > 0 {
		key.firstFold = &t.foldRows[0]
	}
	if cache.key == key {
		return
	}
	t.syncMarkdown()
	cache.layoutRevision++
	clear(cache.blocks)
	cache.key, cache.blocks = key, cache.blocks[:0]
	// Fit a 16:9 frame in physical pixels, rounding to whole terminal cells.
	rowDenominator := 16 * m.cellHeight
	frameHeight := min(max(3, h), max(3, (w*m.cellWidth*9+rowDenominator/2)/rowDenominator))
	columnDenominator := 9 * m.cellWidth
	frameWidth := min(w, max(2, (frameHeight*m.cellHeight*16+columnDenominator/2)/columnDenominator))
	frame := imagepreview.Region{Columns: frameWidth, Rows: frameHeight}
	extra, previous := 0, -1
	for _, ref := range t.markdown.images {
		base := t.visibleRow(ref.line)
		if t.sourceRow(base) != ref.line {
			continue
		}
		var im *imageState
		var address string
		if ref.remote {
			address = ref.path
			if state := cache.remote[address]; state != nil {
				im = state.image
			} else if cache.remoteScan != nil {
				continue
			}
		} else {
			im = cache.files[ref.path]
			if im == nil || ref.line == previous {
				continue
			}
			previous = ref.line
		}
		region := frame
		if im != nil {
			region = im.ViewRegion(w, h, m.cellWidth, m.cellHeight, 1, .5, .5)
			if region.Rows <= 0 || region.Columns <= 0 {
				continue
			}
		}
		cache.blocks = append(cache.blocks, markdownImageBlock{
			line: ref.line, first: t.wrap.row(base) + t.editorTextRows(ref.line) + extra, address: address, image: im, region: region,
		})
		extra += region.Rows
	}
}

func (t *tab) editorTextRows(line int) int { return max(1, len(t.wrapSegments(line))) }

func (t *tab) editorLastTextRow() int {
	line := len(t.doc.Lines()) - 1
	return t.editorDisplayRow(line) + t.editorTextRows(line) - 1
}

// Display coordinates account for folds, wrapped text and inserted images.
func (t *tab) editorDisplayRow(line int) int {
	visible := t.visibleRow(line)
	base := t.wrap.row(visible)
	if c := t.markdownImages; c != nil && len(c.blocks) > 0 {
		if len(t.foldRows) > 0 {
			line = t.sourceRow(visible)
		}
		i := sort.Search(len(c.blocks), func(i int) bool { return c.blocks[i].line >= line })
		if i > 0 {
			prev := c.blocks[i-1]
			base += t.imageRowsThrough(prev)
		}
	}
	return base
}

func (t *tab) imageRowsThrough(block markdownImageBlock) int {
	return block.first + block.region.Rows - t.wrap.row(t.visibleRow(block.line)) - t.editorTextRows(block.line)
}

// The offset is the zero-based text segment, or the one-based image row.
func (t *tab) editorDisplayAt(row int) (line int, block *markdownImageBlock, offset int) {
	if c := t.markdownImages; c != nil {
		i := sort.Search(len(c.blocks), func(i int) bool { return c.blocks[i].first+c.blocks[i].region.Rows > row })
		if i < len(c.blocks) && row >= c.blocks[i].first {
			b := &c.blocks[i]
			return b.line, b, row - b.first + 1
		}
		if i > 0 {
			prev := c.blocks[i-1]
			row -= t.imageRowsThrough(prev)
		}
	}
	visible, segment := t.wrap.rowAt(row)
	return t.sourceRow(visible), nil, segment
}

func (t *tab) editorDisplayTop() int {
	top := t.editorDisplayRow(t.top)
	segments := t.wrapSegments(t.top)
	if t.topImageOffset > 0 && t.markdownImages != nil {
		blocks := t.markdownImages.blocks
		end := sort.Search(len(blocks), func(i int) bool { return blocks[i].line > t.top })
		if end > 0 && blocks[end-1].line == t.top {
			last := blocks[end-1]
			top += max(1, len(segments)) - 1
			return top + min(t.topImageOffset, last.first+last.region.Rows-1-top)
		}
	}
	return top + editorWrapIndex(segments, t.topWrapColumn)
}

func (t *tab) setEditorDisplayTop(row int) {
	line, block, index := t.editorDisplayAt(max(0, row))
	t.top, t.topImageOffset, t.topWrapColumn = line, 0, 0
	if block != nil {
		t.topImageOffset = row - (t.editorDisplayRow(line) + t.editorTextRows(line) - 1)
	} else if index > 0 {
		t.topWrapColumn = t.wrapSegments(line)[index].start.column
	}
}

func (m *Model) visibleMarkdownImages(visit func(*markdownImageBlock)) {
	if !m.editing() || !m.kittySupported || m.width < 30 || m.height < 8 || m.mainShowsSidebar() {
		return
	}
	t := &m.tabs[m.activeTab]
	if t.markdownImages == nil {
		return
	}
	top := t.editorDisplayTop()
	end := top + m.contentHeight()
	blocks := t.markdownImages.blocks
	first := sort.Search(len(blocks), func(i int) bool { return blocks[i].first+blocks[i].region.Rows > top })
	for i := first; i < len(blocks) && blocks[i].first < end; i++ {
		if blocks[i].image != nil {
			visit(&blocks[i])
		}
	}
}
