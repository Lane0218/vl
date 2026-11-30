package app

import (
	"fmt"
	"image"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/foursmith/vl/internal/highlight"
)

func TestMinimapPixelUploadStaysStaticWhenScrolling(t *testing.T) {
	m := tabWorkspace(t, 1)
	defer m.Close()
	m.openFile("file0.go")
	m.SetTerminalSize(140, 24)
	m.document().Edit(strings.Repeat("var value = 42\n", 150))
	m.kittySupported = true
	m.setMinimap(false, false)
	if output := imageUploadOutput(t, m); output != "" || m.minimapRaster != nil {
		t.Fatal("disabled minimap prepared an image")
	}
	m.setMinimap(true, false)
	before := m.View().Content
	if strings.ContainsRune(before, kitty.Placeholder) {
		t.Fatal("minimap placed an image before encoding it")
	}
	if line := strings.Split(before, "\n")[m.contentRow()]; ansi.StringWidth(line) != m.width {
		t.Fatal("waiting for the raster changed frame width")
	}
	payload := imageUploadOutput(t, m)
	raster := m.minimapRaster
	if raster == nil || len(raster.rows) == 0 || !strings.Contains(payload, "a=T") {
		t.Fatal("pixel minimap did not upload")
	}
	line := strings.Split(m.View().Content, "\n")[m.contentRow()]
	if ansi.StringWidth(line) != m.width || strings.Count(line, string(kitty.Placeholder)) != raster.bounds.Dx() {
		t.Fatal("pixel minimap changed frame width or lost placeholders")
	}
	before = m.View().Content
	m.Update(tea.MouseWheelMsg{X: m.mainX() + 8, Y: m.contentRow() + 1, Button: tea.MouseWheelDown})
	if m.View().Content == before {
		t.Fatal("scrolling did not update the frame")
	}
	if output := imageUploadOutput(t, m); output != "" || m.minimapRaster != raster {
		t.Fatal("scrolling caused the minimap to re-upload")
	}
	d := m.document()
	req := &editorDiffRequest{doc: d, text: d.Text, bom: d.BOM}
	m.tabs[m.activeTab].editorDiff.request = req
	marks := make([]byte, len(d.Lines()))
	marks[100] = '+'
	m.Update(editorDiffMsg{request: req, base: &editorDiffBase{valid: true}, marks: marks})
	if output := imageUploadOutput(t, m); output != "" || m.minimapRaster != raster {
		t.Fatal("a Git marker update caused the minimap to re-upload")
	}
	if !strings.Contains(m.View().Content, "▎") {
		t.Fatal("pixel minimap did not show its Git marker")
	}
	m.setMinimap(false, false)
	retirement := imageUploadOutput(t, m)
	if m.minimapRaster != nil || !strings.Contains(retirement, fmt.Sprintf("i=%d", raster.id)) {
		t.Fatal("hiding minimap did not retire pixel data")
	}
	if strings.ContainsRune(m.View().Content, kitty.Placeholder) {
		t.Fatal("hiding minimap left image placeholders")
	}
}

func TestMinimapRestoresOnFirstWideFrame(t *testing.T) {
	for _, style := range []struct {
		name  string
		dots  bool
		glyph rune
	}{
		{name: "dots", dots: true, glyph: '⣿'},
		{name: "Kitty placeholders", glyph: kitty.Placeholder},
	} {
		t.Run(style.name, func(t *testing.T) {
			m := tabWorkspace(t, 1)
			defer m.Close()
			m.openFile("file0.go")
			m.SetTerminalSize(140, 24)
			m.document().Edit(strings.Repeat("var value = 42\n", 150))
			m.kittySupported = true
			m.setMinimap(true, style.dots)
			imageUploadOutput(t, m)
			raster := m.minimapRaster
			r := NewRuntime(m, nil)
			if !strings.ContainsRune(r.View().Content, style.glyph) {
				t.Fatal("minimap was missing before resizing")
			}
			r.Update(tea.WindowSizeMsg{Width: 60, Height: 24})
			if strings.ContainsRune(r.View().Content, style.glyph) {
				t.Fatal("minimap was visible below its minimum width")
			}
			r.Update(tea.WindowSizeMsg{Width: 140, Height: 24})
			// Check the first frame before executing any resize commands.
			if !strings.ContainsRune(r.View().Content, style.glyph) || m.minimapRaster != raster {
				t.Fatal("first wide frame did not reuse the previous minimap")
			}
		})
	}
}

func TestMinimapRasterPreservesColorRunsAndWhitespace(t *testing.T) {
	samples := []minimapSource{
		{text: "  abc de", spans: []highlight.Span{{Start: 2, End: 5, Color: "#FF3300"}, {Start: 6, End: 8, Color: "#0088FF"}}},
		{text: "\txy"},
		{},
		{},
	}
	pixels, bounds := rasterMinimap(samples, "#FFFFFF", 8, 16)
	if pixels.Bounds().Dx() != (minimapWidth-1)*8 || pixels.Bounds().Dy() != 16 {
		t.Fatal("raster size does not match terminal cells")
	}
	if bounds != image.Rect(0, 0, 1, 1) {
		t.Fatalf("incorrect viewport bounds: %v", bounds)
	}
	for y := range 16 {
		for x := range (minimapWidth - 1) * 8 {
			c := pixels.NRGBAAt(x, y)
			switch {
			case (y == 1 || y == 2) && x >= 2 && x < 5:
				if c.R != 255 || c.A == 0 {
					t.Fatalf("missing first syntax bar at (%d, %d): %v", x, y, c)
				}
			case (y == 1 || y == 2) && x >= 6 && x < 8:
				if c.B != 255 || c.A == 0 {
					t.Fatalf("missing second syntax bar at (%d, %d): %v", x, y, c)
				}
			case (y == 5 || y == 6) && x >= 4 && x < 6:
				if c.R != 255 || c.G != 255 || c.B != 255 || c.A == 0 {
					t.Fatalf("missing tab-indented bar at (%d, %d): %v", x, y, c)
				}
			default:
				if c.A != 0 {
					t.Fatalf("nontransparent gap at (%d, %d): %v", x, y, c)
				}
			}
		}
	}
}

func TestMinimapRasterCoalescesEdits(t *testing.T) {
	m := tabWorkspace(t, 1)
	defer m.Close()
	m.openFile("file0.go")
	m.SetTerminalSize(140, 24)
	m.kittySupported = true
	imageUploadOutput(t, m)
	first := m.minimapRaster
	m.document().Edit("package interim\n")
	pending := m.prepareMinimapRaster()
	if pending == nil {
		t.Fatal("edit did not schedule a raster")
	}
	m.document().Edit("package final\n")
	if m.prepareMinimapRaster() != nil {
		t.Fatal("started another encode before the pending one finished")
	}
	m.finishMinimapRaster(pending().(minimapRasterResult))
	if m.minimapRaster != first {
		t.Fatal("superseded raster replaced the last complete image")
	}
	if rows, _, _, _ := m.minimapRows(); len(rows) == 0 {
		t.Fatal("minimap went blank during an edit")
	}
	if output := imageUploadOutput(t, m); !strings.Contains(output, "a=T") ||
		m.minimapRaster.key.projection.text != m.document().Text {
		t.Fatal("minimap did not publish the latest edit")
	}
}
