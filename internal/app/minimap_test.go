package app

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/foursmith/vl/internal/config"
)

func TestMinimapScrollsWithoutMovingSelection(t *testing.T) {
	m := tabWorkspace(t, 1)
	m.openFile("file0.go")
	m.SetTerminalSize(140, 24)
	m.kittySupported = true
	d := m.document()
	d.Edit(strings.Repeat("func sample() {\n\tprintln(\"中文\")\n}\n\n", 125))
	d.SelectRange(1, 8)
	tab := &m.tabs[m.activeTab]
	tab.setEditorDisplayTop(0)
	x, y := m.mainX()+m.editorWidth(), m.contentRow()
	if !m.minimapAt(x, y) {
		t.Fatal("minimap is missing")
	}
	click := func(y int) {
		m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	}
	drag := func(y int) {
		m.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y})
	}
	release := func(y int) {
		m.Update(tea.MouseReleaseMsg{Button: tea.MouseNone, X: x, Y: y})
	}
	click(y)
	if tab.editorDisplayTop() != 0 {
		t.Fatal("pressing the viewport thumb moved the view")
	}
	drag(y + 3)
	if top := tab.editorDisplayTop(); top <= 0 || top >= m.editorMaxTop(tab) {
		t.Fatalf("drag did not scroll to an intermediate position: %d", top)
	}
	release(m.bodyHeight())
	if tab.editorDisplayTop() != m.editorMaxTop(tab) || m.minimapDrag != nil {
		t.Fatal("drag did not reach the end or release the thumb")
	}
	click(y)
	release(y)
	if tab.editorDisplayTop() != 0 {
		t.Fatal("click did not jump to the beginning")
	}
	if a, b := d.Selection(); a != 1 || b != 8 {
		t.Fatalf("minimap changed selection to %d..%d", a, b)
	}
}

func TestMinimapFitsBesideFindAndHonorsPreferences(t *testing.T) {
	m := tabWorkspace(t, 1)
	m.openFile("file0.go")
	m.SetTerminalSize(140, 24)
	m.kittySupported = true
	m.openFileFind()
	for _, right := range []bool{false, true} {
		m.SetSidebarLayout(36, right)
		x, y := m.mainX()+m.editorWidth(), m.contentRow()
		line := strings.Split(m.View().Content, "\n")[y]
		if ansi.StringWidth(line) != m.width || strings.Contains(plain(ansi.Cut(line, x, x+minimapWidth)), "▏") {
			t.Fatalf("find obscured or displaced the minimap: %q", plain(line))
		}
		if m.fileFindAt(x, y) || !m.minimapAt(x, y) {
			t.Fatal("find input and minimap hit targets overlap")
		}
	}
	m.SetTerminalSize(100, 24)
	if m.editorWidth() != m.mainWidth() {
		t.Fatal("minimap took space from a narrow editor")
	}
	m.SetTerminalSize(140, 24)
	if m.editorWidth() == m.mainWidth() {
		t.Fatal("minimap did not return after resizing")
	}
	m.toggleMinimap()
	if prefs := m.Preferences(); prefs.Appearance.Minimap == nil || *prefs.Appearance.Minimap {
		t.Fatal("minimap preference did not capture disabled state")
	}
	m.SetPreferences(config.Preferences{})
	if m.editorWidth() == m.mainWidth() {
		t.Fatal("missing preference did not default to a visible minimap")
	}
	m.SetPreferences(config.Preferences{Appearance: config.Appearance{Minimap: new(false)}})
	if m.editorWidth() != m.mainWidth() {
		t.Fatal("explicit preference did not hide the minimap")
	}
	m.toggleMinimap()
	if prefs := m.Preferences(); prefs.Appearance.Minimap == nil || !*prefs.Appearance.Minimap {
		t.Fatal("minimap preference did not capture enabled state")
	}
}

func TestMinimapColorsCodeOutsideViewport(t *testing.T) {
	m := tabWorkspace(t, 1)
	m.openFile("file0.go")
	m.SetTerminalSize(140, 24)
	m.kittySupported = true
	d := m.document()
	d.Edit("package main\n" + strings.Repeat("\n", 40) +
		strings.Repeat("var answer = 42; var sample = \"string\"\n", 24))
	d.SetPosition(0, 0)
	m.ensureEditor()
	drain(t, m, m.scheduleHighlight())
	tab := &m.tabs[m.activeTab]
	if tab.minimap.syntax == nil {
		t.Fatal("minimap syntax was never produced")
	}
	projection := m.minimapProjection(tab)
	samples := minimapSources(d.Lines(), minimapSamples(tab, projection), m.minimapKey(tab, projection))
	pixels, _ := rasterMinimap(samples, m.colors.Foreground, m.cellWidth, m.cellHeight)
	colors := make(map[color.NRGBA]bool)
	for sample, line := range projection.sampleRows(tab) {
		if _, visible := tab.spans[line]; visible || d.Lines()[line] == "" {
			continue
		}
		if len(tab.minimap.syntax.spans[line]) == 0 {
			t.Fatal("minimap syntax omitted an offscreen sampled row")
		}
		for y := sample * m.cellHeight / minimapSamplesPerRow; y < (sample+1)*m.cellHeight/minimapSamplesPerRow; y++ {
			for x := range pixels.Bounds().Dx() {
				if c := pixels.NRGBAAt(x, y); c.A != 0 {
					colors[c] = true
				}
			}
		}
	}
	if len(colors) < 3 {
		t.Fatalf("minimap should distinguish token colors, got %v", colors)
	}
}

func TestMinimapViewportUsesAClippedRectangle(t *testing.T) {
	m := tabWorkspace(t, 1)
	defer m.Close()
	m.openFile("file0.go")
	m.SetTerminalSize(140, 24)
	m.document().Edit("        xx" + strings.Repeat(" ", 16) + "yy\n" + strings.Repeat("\n", 7) + "        zz\n")
	m.document().SetPosition(0, 0)
	m.ensureEditor()
	m.kittySupported = true
	imageUploadOutput(t, m)

	lines := strings.Split(m.View().Content, "\n")
	x := m.mainX() + m.editorWidth()
	bg := lipgloss.Color(m.colors.MinimapBackground)
	slider := lipgloss.Color(m.colors.MinimapSlider)
	firstRow := m.contentRow()
	for y := firstRow; y <= firstRow+3; y++ {
		text := ansi.Cut(lines[y], x, x+minimapWidth)
		cells := uv.NewStyledString(text).Lines(ansi.GraphemeWidth)[0]
		if len(cells) != minimapWidth || cells[0].Content != " " {
			t.Fatalf("viewport left a border or changed its width: %q", plain(text))
		}
		for i, cell := range cells {
			want := bg
			if y < firstRow+3 && i >= 2 && i <= 4 {
				want = slider
			}
			if !sameColor(cell.Style.Bg, want) {
				t.Errorf("row %d cell %d: background = %v, want %v", y-firstRow, i, cell.Style.Bg, want)
			}
		}
	}
}

func TestMinimapReservesSpaceOnlyWithKittyGraphics(t *testing.T) {
	m := tabWorkspace(t, 1)
	defer m.Close()
	m.openFile("file0.go")
	m.SetTerminalSize(140, 24)
	if m.editorWidth() != m.mainWidth() || m.prepareMinimapRaster() != nil {
		t.Fatal("minimap reserved space before Kitty support was detected")
	}
	m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyProbeID}, Payload: []byte("OK")})
	if m.editorWidth() != m.mainWidth()-minimapWidth || m.prepareMinimapRaster() == nil {
		t.Fatal("minimap did not enable classic Kitty rendering")
	}
	m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyPlaceholderProbeID, VirtualPlacement: true}, Payload: []byte("OK")})
	if m.editorWidth() != m.mainWidth()-minimapWidth {
		t.Fatal("minimap did not reserve space after Kitty support was detected")
	}
}

func TestMinimapViewportKeepsItsHeightWhenScrolling(t *testing.T) {
	for _, tc := range []struct {
		rows, first, last, wantHeight int
	}{
		{1464, 0, 40, 1},
		{500, 3, 36, 3},
		{500, 10, 12, 2},
		{20, 0, 40, 5},
	} {
		const height = 40
		maxTop := max(0, tc.rows-1-height/2)
		extent := max(height*minimapSamplesPerRow, maxTop+height, tc.rows)
		layout := minimapLayout{height: height, extent: extent, rows: tc.rows, maxTop: maxTop}
		previous := tc.first
		for top := 0; top <= maxTop; top++ {
			start, end := layout.viewport(top, tc.first, tc.last)
			if start < previous || end > tc.last || end-start != tc.wantHeight {
				t.Fatalf("%d lines at %d: viewport %d..%d after %d, want height %d within %d..%d",
					tc.rows, top, start, end, previous, tc.wantHeight, tc.first, tc.last)
			}
			previous = start
		}
	}
}
