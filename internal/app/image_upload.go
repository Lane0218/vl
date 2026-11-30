package app

import (
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/foursmith/vl/internal/imagepreview"
)

// Uploads belong to terminal I/O rather than cells. Keeping PNGs in cell content
// makes every redraw parse them and every uncovered cell retransmit them.
type imageUpload struct {
	payload       string
	queued, sent  bool
	native        bool
	id            int
	columns, rows int
}

func (u *imageUpload) pending(placeholders bool) bool {
	return !u.sent || u.native && placeholders
}

type imageUploadMsg struct{ upload *imageUpload }

type imageRasterRequest struct {
	target *imageState
	source *imagepreview.Image
	id     int
	region imagepreview.Region
}

type imageRasterResult struct {
	*imageRasterRequest
	decoded *imagepreview.Image
	payload string
	rows    []string
	err     error
}

func (m *Model) prepareImageRaster(im *imageState) tea.Cmd {
	if m.imageRaster != nil {
		return nil
	}
	if im.id == 0 {
		im.id = m.allocateImageID()
	}
	region := m.imageRegion()
	if im.hasRegion(region) || im.renderErr != nil && !im.HasPixels() {
		return nil
	}
	request := imageRasterRequest{target: im, source: im.Image, id: im.id, region: region}
	m.imageRaster = &request
	ctx := m.ctx
	return func() tea.Msg {
		if !request.source.HasPixels() {
			decoded, err := imagepreview.Open(ctx, request.source.Path)
			return imageRasterResult{imageRasterRequest: &request, decoded: decoded, err: err}
		}
		payload, rows, err := request.source.KittyRegion(request.id, request.region)
		return imageRasterResult{imageRasterRequest: &request, payload: payload, rows: rows, err: err}
	}
}

func (m *Model) finishImageRaster(result imageRasterResult) {
	if m.imageRaster != result.imageRasterRequest {
		return
	}
	m.imageRaster = nil
	im := result.target
	if m.currentImage() != result.source || m.tabs[m.activeTab].image != im || im.id != result.id {
		return
	}
	if result.decoded != nil {
		im.replacePixels(result.decoded)
		m.trimImageTabs()
		return
	}
	if !result.source.HasPixels() {
		im.setRegion(result.region, "", nil, result.err)
		return
	}
	w, h := m.mainWidth(), m.contentHeight()
	if result.region.Columns > w || result.region.Rows > h {
		return
	}
	// Present completed frames during a gesture. The next job will pick up
	// the latest viewport, skipping any intermediate input events.
	current := m.imageRegion()
	if current != result.region && (result.err != nil || im.content != nil && im.region == current) {
		return
	}
	im.setRegion(result.region, result.payload, result.rows, result.err)
}

func (m *Model) visibleImageSurfaces(visit func(*imageState, image.Rectangle)) {
	if !m.imagePreviewSupported() || m.width < 30 || m.height < 8 || m.mainShowsSidebar() {
		return
	}
	w, h := m.mainWidth(), m.contentHeight()
	if m.currentImage() != nil {
		visit(m.tabs[m.activeTab].image, image.Rect(m.mainX(), m.contentRow(), m.mainX()+w, m.contentRow()+h))
	} else if m.images != nil && !m.editing() && m.patch.Raw != "" && w >= 3 && h >= 2 {
		for side, im := range m.images.sides {
			if im != nil {
				width := (w - 1) / 2
				if side == 1 {
					width = w - 1 - width
				}
				x := m.mainX()
				if side == 1 {
					x += (w-1)/2 + 1
				}
				visit(im, image.Rect(x, m.contentRow()+1, x+width, m.contentRow()+h))
			}
		}
	}
}

// Runtime prepares visible placements after Update, before View. Commands carry
// immutable upload identities; Filter checks them again immediately before I/O.
func (m *Model) prepareImageUploads() tea.Cmd {
	var commands []tea.Cmd
	queue := func(upload *imageUpload) {
		if upload == nil || upload.queued || !upload.pending(m.kittySupported) {
			return
		}
		upload.queued = true
		commands = append(commands, func() tea.Msg { return imageUploadMsg{upload} })
	}
	if cmd := m.prepareMinimapRaster(); cmd != nil {
		commands = append(commands, cmd)
	}
	if raster := m.minimapRaster; raster != nil && m.editorWidth() != m.mainWidth() {
		queue(raster.upload)
	}
	if cmd := m.flushRetiredImages(); cmd != nil {
		commands = append(commands, cmd)
	}
	m.visibleImageSurfaces(func(im *imageState, bounds image.Rectangle) {
		if m.currentImage() != nil {
			if cmd := m.prepareImageRaster(im); cmd != nil {
				commands = append(commands, cmd)
			}
		} else {
			m.diffImagePreviewLines(im, bounds.Dx(), bounds.Dy())
		}
		queue(im.upload)
	})
	m.visibleMarkdownImages(func(block *markdownImageBlock) {
		block.image.regionRows(block.region)
		queue(block.image.upload)
	})
	return tea.Batch(commands...)
}

func (m *Model) imageUploadMessage(msg imageUploadMsg) tea.Msg {
	upload := msg.upload
	upload.queued = false
	if !upload.pending(m.kittySupported) {
		return nil
	}
	var minimap *minimapRaster
	if raster := m.minimapRaster; raster != nil && upload == raster.upload && m.editorWidth() != m.mainWidth() {
		t := &m.tabs[m.activeTab]
		if raster.fits(t.doc, m.minimapKey(t)) {
			minimap = raster
		}
	}
	visible := minimap != nil
	m.visibleImageSurfaces(func(im *imageState, _ image.Rectangle) { visible = visible || im.upload == upload })
	m.visibleMarkdownImages(func(block *markdownImageBlock) { visible = visible || block.image.upload == upload })
	if !visible {
		return nil
	}
	payload := upload.payload
	if upload.sent {
		// Pixels uploaded through the classic path can acquire a virtual
		// placement when a later feature reply confirms placeholder support.
		payload = ansi.KittyGraphics(nil, fmt.Sprintf("a=p,U=1,i=%d,p=1,c=%d,r=%d,q=2", upload.id, upload.columns, upload.rows))
		upload.native = false
	} else if !m.kittySupported {
		// Upload pixels without placing them at the terminal's current cursor.
		// The output writer positions them after rendering the text frame.
		end := strings.IndexByte(payload, ';')
		if end < 0 {
			return nil
		}
		header := strings.Replace(payload[:end], "a=T", "a=t", 1)
		header = strings.Replace(header, ",U=1", "", 1)
		payload = header + payload[end:]
		upload.native = true
		if minimap != nil {
			minimap.nativeUpload = payload
		}
	}
	upload.sent, upload.payload = true, ""
	return tea.RawMsg{Msg: payload}
}
