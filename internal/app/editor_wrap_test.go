package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/foursmith/vl/internal/config"
	"github.com/foursmith/vl/internal/editor"
)

func wrapTestEditor(t *testing.T, name, source string, width, height int) *Model {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	m, err := NewEditor(t.Context(), path, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	m.SetTerminalSize(width, height)
	return m
}

func TestEditorWordWrapKeepsSourceSelectionAndUnicodeBoundaries(t *testing.T) {
	const family = "👨‍👩‍👧‍👦"
	prefix := strings.Repeat("a", 25)
	source := prefix + family + "e\u0301\t中\nlast"
	m := wrapTestEditor(t, "text.txt", source, 33, 8)
	m.setVimDisabled(true)
	_, _ = m.Update(tea.KeyPressMsg{Code: 'z', Mod: tea.ModAlt})
	d, tab := m.document(), &m.tabs[m.activeTab]
	rows := m.editorLines()
	if !strings.Contains(ansi.Strip(rows[0]), prefix) || !strings.Contains(ansi.Strip(rows[1]), family+"e\u0301") ||
		strings.TrimSpace(ansi.Strip(rows[1])[:editorGutterWidth]) != "" || !strings.Contains(ansi.Strip(rows[2]), "2  last") {
		t.Fatalf("unexpected text or line numbers: %q", []string{plain(rows[0]), plain(rows[1]), plain(rows[2])})
	}
	m.beginTextDrag(tea.MouseClickMsg{X: editorGutterWidth + 24, Y: 0, Button: tea.MouseLeft})
	m.dragText(editorGutterWidth+2, 1)
	if got := d.SelectedText(); got != "a"+family {
		t.Fatalf("selection across the display break = %q", got)
	}
	if cursor := m.editorCursor(); cursor == nil || cursor.X != editorGutterWidth+2 || cursor.Y != 1 {
		t.Fatalf("cursor after emoji = %+v", cursor)
	}
	m.positionEditor(editorGutterWidth+1, 1, false)
	if line, col := d.Position(); line != 0 || col != len(prefix) {
		t.Fatalf("click inside emoji resolved to %d:%d", line, col)
	}
	if m.scrollHorizontal(20) || tab.left != 0 {
		t.Fatal("wrapped editor scrolled horizontally")
	}
	setTestFind(m, "中")
	m.findNext()
	if d.SelectedText() != "中" || d.Cursor != utf8.RuneCountInString(prefix+family+"e\u0301\t") {
		t.Fatalf("find selected %q at %d", d.SelectedText(), d.Cursor)
	}
	if d.Dirty() || d.Text != source {
		t.Fatal("changing the display or selecting text edited the document")
	}
	press(m, "ctrl+s")
	if data, err := os.ReadFile(d.Path); err != nil || string(data) != source {
		t.Fatalf("saved source = %q, %v", data, err)
	}
}

func TestEditorWordWrapReflowsAndPersistsPreference(t *testing.T) {
	const width = 32
	const textWidth = width - editorGutterWidth
	source := strings.Repeat("a", textWidth-2) + " abcdef\n" + strings.Repeat("b", 12*textWidth)
	m := wrapTestEditor(t, "text.txt", source, width, 8)
	store := config.NewPreferencesStore(filepath.Join(t.TempDir(), "vl.config.json"))
	store.SetBaseline(m.Preferences())
	m.SetPreferencesStore(store)
	press(m, "ctrl+p")
	m.input.SetValue(">toggle word wrap")
	if actions := m.filteredActions(); len(actions) != 1 || actions[0].id != string(commandWordWrap) || actions[0].key != "Alt+Z" {
		t.Fatalf("word wrap action = %+v", actions)
	}
	drain(t, m, press(m, "enter"))
	if saved, err := store.Load(); err != nil || !saved.Editor.WordWrap {
		t.Fatalf("saved wrap preference = %+v, %v", saved.Editor, err)
	}
	d, tab := m.document(), &m.tabs[m.activeTab]
	if segments := tab.wrapSegments(0); len(segments) != 2 || segments[1].start.column != textWidth-1 {
		t.Fatalf("did not wrap at space before the word: %+v", segments)
	}
	d.SetPosition(1, 7*textWidth+3)
	m.ensureEditor()
	before := tab.editorDisplayTop()
	if before == 0 || tab.top != 1 || tab.topWrapColumn == 0 {
		t.Fatalf("cursor was not scrolled into the wrapped line: %d, %d:%d", before, tab.top, tab.topWrapColumn)
	}
	m.SetTerminalSize(42, 8)
	if tab.wrap.width != 42-editorGutterWidth || tab.editorDisplayTop() >= before || len(tab.wrapSegments(0)) != 0 {
		t.Fatal("width change did not reflow the text and viewport")
	}
	if cursor := m.editorCursor(); cursor == nil || cursor.Y >= m.contentHeight() {
		t.Fatalf("cursor lost after reflow: %+v", cursor)
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'z', Mod: tea.ModAlt})
	drain(t, m, cmd)
	if saved, err := store.Load(); err != nil || saved.Editor.WordWrap || tab.wrap != nil || tab.left == 0 {
		t.Fatalf("turning wrap off did not restore horizontal scrolling: %+v, %v", saved.Editor, err)
	}
}

func TestEditorWordWrapKeyboardNavigationAndFlash(t *testing.T) {
	const width = 33
	const textWidth = width - editorGutterWidth
	line := strings.Repeat("x", textWidth-2) + "ABCD" + strings.Repeat("y", textWidth-2) + "end"
	source := line + "\nshort\n" + strings.Repeat("z", 8*textWidth)
	m := wrapTestEditor(t, "text.txt", source, width, 8)
	m.setEditorWordWrap(true)
	d, tab := m.document(), &m.tabs[m.activeTab]
	m.startFlash("", editor.UnnamedRegister)
	m.flashText("ABCD")
	if targets := m.flash.targets; len(targets) != 1 || targets[0].offset != textWidth-2 || targets[0].end != textWidth+2 {
		t.Fatalf("cross-wrap Flash targets = %+v", targets)
	}
	m.cancelFlash()
	d.SetPosition(0, 6)
	press(m, "g")
	press(m, "j")
	if row, col := d.Position(); row != 0 || col != textWidth+6 {
		t.Fatalf("gj reached %d:%d", row, col)
	}
	press(m, "j")
	if row, _ := d.Position(); row != 1 {
		t.Fatalf("j reached line %d rather than the next source line", row)
	}
	m.setVimDisabled(true)
	d.SetPosition(0, 6)
	m.ensureEditor()
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift})
	if got := d.SelectedText(); got != line[6:textWidth+6] {
		t.Fatalf("Shift+Down selected %q", got)
	}
	for range 3 {
		_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	if row, col := d.Position(); row != 2 || col != 6 {
		t.Fatalf("Down lost the preferred column after short rows: %d:%d", row, col)
	}
	before := tab.editorDisplayTop()
	for range 2 {
		_, _ = m.Update(tea.MouseWheelMsg{X: editorGutterWidth, Y: 3, Button: tea.MouseWheelDown})
	}
	if tab.editorDisplayTop() <= before || tab.top != 2 || tab.topWrapColumn == 0 {
		t.Fatalf("wheel did not scroll into a continuation: %d:%d", tab.top, tab.topWrapColumn)
	}
}

func TestEditorWordWrapComposesWithFoldingAndMinimap(t *testing.T) {
	source := "func example() { // " + strings.Repeat("a", 130) + "\n" +
		strings.Repeat("\twork()\n", 12) + "}\n// " + strings.Repeat("b", 140)
	m := wrapTestEditor(t, "source.go", source, 80, 12)
	m.setEditorWordWrap(true)
	tab := &m.tabs[m.activeTab]
	m.editorFold("c")
	last := len(tab.doc.Lines()) - 1
	if headerRows := tab.editorTextRows(0); headerRows < 2 || tab.editorDisplayRow(last) != headerRows {
		t.Fatalf("wrapped folded header and next source line overlap: header=%d, next=%d", headerRows, tab.editorDisplayRow(last))
	}
	key := m.minimapKey(tab)
	var sawContinuation bool
	for sample := range key.projection.sampleRows(tab) {
		if sample.line == last && sample.segment != nil && sample.segment.start.column > 0 {
			sawContinuation = true
			if text := sample.source(tab.doc.Lines()[last], nil).text; strings.Contains(text, "//") || !strings.Contains(text, "b") {
				t.Fatalf("minimap rendered the source head on a continuation: %q", text)
			}
		}
	}
	if !sawContinuation || key.projection.layout.rows != tab.editorLastTextRow()+1 {
		t.Fatal("minimap omitted wrapped rows")
	}
}
