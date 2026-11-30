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
	key      minimapRasterKey
	document *editor.Document
	id       int
	upload   *imageUpload
	rows     []minimapRow
	bounds   image.Rectangle
}

type minimapRasterResult struct {
	raster  *minimapRaster
	payload string
	rows    []minimapRow
	bounds  image.Rectangle
}

func (m *Model) prepareMinimapRaster() tea.Cmd {
	if m.editorWidth() == m.mainWidth() {
		m.retireMinimapRaster()
		if pending := m.minimapPending; pending != nil {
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
	id := m.allocateImageID()
	raster := &minimapRaster{key: key, document: t.doc, id: id}
	m.minimapPending = raster
	source, mapping := t.doc.Lines(), minimapSamples(t, key.projection)
	return func() tea.Msg {
		samples := minimapSources(source, mapping, key)
		pixels, bounds := rasterMinimap(samples, key.foreground, key.cellWidth, key.cellHeight)
		defer releaseMinimapPixels(pixels)
		rows := make([]minimapRow, key.projection.layout.height)
		var payload string
		var placeholders []string
		if !bounds.Empty() {
			crop := image.Rect(bounds.Min.X*key.cellWidth, bounds.Min.Y*key.cellHeight,
				bounds.Max.X*key.cellWidth, bounds.Max.Y*key.cellHeight)
			var err error
			payload, placeholders, err = imagepreview.KittyPixelRows(id, bounds.Dx(), bounds.Dy(), pixels.SubImage(crop))
			if err != nil {
				return minimapRasterResult{raster: raster}
			}
		}
		base := uv.Style{Bg: lipgloss.Color(key.background)}
		shaded := uv.Style{Bg: lipgloss.Color(key.slider)}
		background, slider := base.Diff(&uv.Style{}), shaded.Diff(&uv.Style{})
		const reset = "\x1b[0m"
		blank := background + strings.Repeat(" ", minimapWidth-1) + reset
		prefix := background + strings.Repeat(" ", bounds.Min.X)
		suffix := ""
		if n := minimapWidth - 1 - bounds.Max.X; n > 0 {
			suffix = background + strings.Repeat(" ", n) + reset
		}
		for y := range rows {
			rows[y] = minimapRow{normal: blank, active: blank}
		}
		for y, placeholder := range placeholders {
			// The Kitty image only covers its content bounds. Its transparent
			// pixels show the row background, including the viewport shading.
			rows[bounds.Min.Y+y] = minimapRow{
				normal: prefix + placeholder + suffix,
				active: prefix + slider + placeholder + suffix,
			}
		}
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
	if m.editorWidth() == m.mainWidth() || m.document() != raster.document {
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
		raster.upload = &imageUpload{payload: result.payload}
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
	const sourceColumnsPerCell = 8
	columns := (minimapWidth - 1) * sourceColumnsPerCell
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
			left := segment.start * width / sourceColumnsPerCell
			right := segment.end * width / sourceColumnsPerCell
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
