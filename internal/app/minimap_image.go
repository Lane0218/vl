package app

import (
	"image"
	"image/color"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/foursmith/vl/internal/editor"
	"github.com/foursmith/vl/internal/imagepreview"
)

type minimapRaster struct {
	key          minimapRasterKey
	document     *editor.Document
	id           int
	upload       *imageUpload
	nativeUpload string
	rows         []minimapRow
	nativeRows   []minimapRow
	bounds       image.Rectangle
}

// Classic Kitty draws pixels after the text frame. Paint only the background
// and viewport shading here; the transparent image retains both underneath it.
func (r *minimapRaster) classicRows() []minimapRow {
	if r.nativeRows == nil {
		r.nativeRows = minimapImageRows(r.key.minimapRasterStyle, r.bounds, len(r.rows), nil)
	}
	return r.nativeRows
}

func minimapImageRows(style minimapRasterStyle, bounds image.Rectangle, height int, placeholders []string) []minimapRow {
	base := uv.Style{Bg: lipgloss.Color(style.background)}
	shaded := uv.Style{Bg: lipgloss.Color(style.slider)}
	background, slider := base.Diff(&uv.Style{}), shaded.Diff(&uv.Style{})
	const reset = "\x1b[0m"
	blank := background + strings.Repeat(" ", minimapWidth-1) + reset
	prefix := background + strings.Repeat(" ", bounds.Min.X)
	suffix := ""
	if n := minimapWidth - 1 - bounds.Max.X; n > 0 {
		suffix = background + strings.Repeat(" ", n) + reset
	}
	rows := make([]minimapRow, height)
	for y := range rows {
		rows[y] = minimapRow{normal: blank, active: blank}
	}
	content := strings.Repeat(" ", bounds.Dx()) + reset
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		if placeholders != nil {
			content = placeholders[y-bounds.Min.Y]
		}
		rows[y] = minimapRow{normal: prefix + content + suffix, active: prefix + slider + content + suffix}
	}
	return rows
}

type minimapRasterResult struct {
	raster  *minimapRaster
	payload string
	rows    []minimapRow
	bounds  image.Rectangle
}

func (m *Model) prepareMinimapRaster() tea.Cmd {
	if m.editorWidth() == m.mainWidth() {
		// A resize can hide the minimap without changing its raster geometry.
		// Keep the current document's pixels ready for the first wider frame.
		doc := m.document()
		if !m.minimapEnabled || m.monochrome {
			doc = nil
		}
		if raster := m.minimapRaster; raster != nil && raster.document != doc {
			m.retireMinimapRaster()
		}
		if pending := m.minimapPending; pending != nil && pending.document != doc {
			delete(m.imageIDs, pending.id)
			m.minimapPending = nil
		}
		return nil
	}
	// Let one encode finish before taking another snapshot. The runtime
	// checks for new work after processing the result.
	if m.minimapPending != nil {
		return nil
	}
	t := &m.tabs[m.activeTab]
	key := m.minimapKey(t, m.minimapProjection(t))
	if old := m.minimapRaster; old != nil && old.document == t.doc && old.key == key {
		return nil
	}
	raster := &minimapRaster{key: key, document: t.doc}
	if !key.dots {
		raster.id = m.allocateImageID()
	}
	m.minimapPending = raster
	source, mapping := t.doc.Lines(), minimapSamples(t, key.projection)
	return func() tea.Msg {
		samples := minimapSources(source, mapping, key)
		if key.dots {
			rows, bounds := minimapDotRows(samples, key.minimapRasterStyle)
			return minimapRasterResult{raster: raster, rows: rows, bounds: bounds}
		}
		pixels, bounds := rasterMinimap(samples, key.foreground, key.cellWidth, key.cellHeight)
		defer releaseMinimapPixels(pixels)
		var payload string
		var placeholders []string
		if !bounds.Empty() {
			crop := image.Rect(bounds.Min.X*key.cellWidth, bounds.Min.Y*key.cellHeight,
				bounds.Max.X*key.cellWidth, bounds.Max.Y*key.cellHeight)
			var err error
			payload, placeholders, err = imagepreview.KittyPixelRows(raster.id, bounds.Dx(), bounds.Dy(), pixels.SubImage(crop))
			if err != nil {
				return minimapRasterResult{raster: raster}
			}
		}
		rows := minimapImageRows(key.minimapRasterStyle, bounds, key.projection.layout.height, placeholders)
		return minimapRasterResult{raster, payload, rows, bounds}
	}
}

func (m *Model) retireMinimapRaster() {
	if raster := m.minimapRaster; raster != nil {
		if raster.upload != nil && raster.upload.sent {
			m.retireImageID(raster.id)
		} else {
			delete(m.imageIDs, raster.id)
		}
		m.minimapRaster = nil
	}
}

func (m *Model) finishMinimapRaster(result minimapRasterResult) {
	raster := result.raster
	if raster != m.minimapPending {
		return
	}
	m.minimapPending = nil
	if !m.minimapEnabled || m.monochrome || m.document() != raster.document {
		delete(m.imageIDs, raster.id)
		return
	}
	t := &m.tabs[m.activeTab]
	if raster.key != m.minimapKey(t, m.minimapProjection(t)) {
		delete(m.imageIDs, raster.id)
		return
	}
	m.retireMinimapRaster()
	raster.rows, raster.bounds = result.rows, result.bounds
	if result.payload != "" {
		raster.upload = &imageUpload{payload: result.payload, id: raster.id, columns: result.bounds.Dx(), rows: result.bounds.Dy()}
	}
	m.minimapRaster = raster
}

var minimapPixelPool sync.Pool

func minimapPixels(width, height int) *image.NRGBA {
	stride := width * 4
	length := stride * height
	if pixels, _ := minimapPixelPool.Get().(*image.NRGBA); pixels != nil && cap(pixels.Pix) >= length {
		pixels.Pix = pixels.Pix[:length]
		clear(pixels.Pix)
		pixels.Stride, pixels.Rect = stride, image.Rect(0, 0, width, height)
		return pixels
	}
	return image.NewNRGBA(image.Rect(0, 0, width, height))
}

func releaseMinimapPixels(pixels *image.NRGBA) {
	if cap(pixels.Pix) <= 1<<20 {
		minimapPixelPool.Put(pixels)
	}
}

// Pixel bars follow the source columns, so adjacent characters of the same
// color connect while spaces and the gaps between source rows remain clear.
func rasterMinimap(samples []minimapSource, foreground string, width, height int) (*image.NRGBA, image.Rectangle) {
	columns := (minimapWidth - 1) * minimapSourceColumnsPerCell
	pixels := minimapPixels((minimapWidth-1)*width, len(samples)*height/minimapSamplesPerRow)
	var bounds image.Rectangle
	colors := make(map[string]color.NRGBA)
	for sample, source := range samples {
		top := sample * height / minimapSamplesPerRow
		bottom := (sample + 1) * height / minimapSamplesPerRow
		if top == bottom {
			continue
		}
		thickness := max(1, (bottom-top)*3/5)
		top += (bottom - top - thickness) / 2
		for segment := range source.inkRanges(columns) {
			fg := segment.color
			if fg == "" {
				fg = foreground
			}
			tint, found := colors[fg]
			if !found {
				tint = color.NRGBAModel.Convert(lipgloss.Color(fg)).(color.NRGBA)
				tint.A = uint8(uint16(tint.A) * 154 / 255)
				colors[fg] = tint
			}
			left := segment.start * width / minimapSourceColumnsPerCell
			right := segment.end * width / minimapSourceColumnsPerCell
			if left == right || tint.A == 0 {
				continue
			}
			y := sample / minimapSamplesPerRow
			bounds = bounds.Union(image.Rect(left/width, y, (right-1)/width+1, y+1))
			for y := top; y < top+thickness; y++ {
				for x := left; x < right; x++ {
					pixels.SetNRGBA(x, y, tint)
				}
			}
		}
	}
	return pixels, bounds
}
