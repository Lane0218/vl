package app

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/foursmith/vl/internal/config"
)

func TestSharedContextReadsUnsavedUnicodeSelection(t *testing.T) {
	m := tabWorkspace(t, 2)
	t.Cleanup(m.Close)
	root, err := filepath.EvalSymlinks(m.repo.Root)
	if err != nil {
		t.Fatal(err)
	}
	m.repo.Root = root
	m.openFile("file0.go")
	m.openFile("file1.go")
	doc := m.document()
	prefix := "前" + strings.Repeat("a", maxContextSelection-2)
	doc.Edit(prefix + "文\nlast")
	doc.SelectAll()
	context := m.sharedContext()
	view := context.Active
	if view == nil || view.Path != "file1.go" || view.Unsaved == nil || !*view.Unsaved ||
		len(context.Tabs) != 2 || context.Tabs[0].Path != "file0.go" {
		t.Fatalf("unexpected context: %+v, active %+v", context, view)
	}
	selection := view.Selection
	if selection == nil || selection.Start != (config.ContextPosition{Line: 1, Column: 1}) ||
		selection.End != (config.ContextPosition{Line: 2, Column: 5}) {
		t.Fatalf("unexpected selection bounds: %+v", selection)
	}
	if !selection.Truncated || !utf8.ValidString(selection.Text) || selection.Text != prefix[:len(prefix)-1] {
		t.Errorf("selection text contains %d bytes, truncated %v", len(selection.Text), selection.Truncated)
	}
}

func TestSharedContextDiffUsesSourceSideAndPosition(t *testing.T) {
	m := reviewWorkspace(t, true)
	m.diffStaged = true
	for i, row := range m.diffRows {
		if codeLine(row.Left) != "old value" {
			continue
		}
		x, y := m.mainX()+m.diffGutter, m.contentRow()+i-m.viewport.YOffset()
		m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		m.Update(tea.MouseReleaseMsg{X: x + 3, Y: y, Button: tea.MouseLeft})
		break
	}
	view := m.sharedContext().Active
	if view == nil || view.Kind != "diff" || view.Path != "file.go" || view.Diff == nil || view.Diff.Source != "staged" {
		t.Fatalf("unexpected active view: %+v", view)
	}
	if selection := view.Selection; selection == nil || selection.Text != "old" ||
		selection.Start != (config.ContextPosition{Line: 1, Column: 1, Side: "base"}) ||
		selection.End != (config.ContextPosition{Line: 1, Column: 4, Side: "base"}) {
		t.Errorf("unexpected diff selection: %+v", selection)
	}
	if view.Cursor == nil || view.Cursor.Side != "target" {
		t.Errorf("left selection moved the exported keyboard cursor: %+v", view.Cursor)
	}
}

func TestSharedContextUnifiedDiffLinewiseEndStaysOnBase(t *testing.T) {
	m := reviewWorkspace(t, false)
	for i, line := range m.review.Lines() {
		if line == "old value" {
			m.review.SetPosition(i, 0)
			m.ensureTextCursor()
			break
		}
	}
	press(m, "V")
	selection := m.sharedContext().Active.Selection
	if selection == nil || selection.Text != "old value\n" ||
		selection.Start != (config.ContextPosition{Line: 1, Column: 1, Side: "base"}) ||
		selection.End != (config.ContextPosition{Line: 2, Column: 1, Side: "base"}) {
		t.Fatalf("linewise selection has the wrong base range: %+v", selection)
	}
}
