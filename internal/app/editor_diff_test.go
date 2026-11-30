package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	gitservice "github.com/foursmith/vl/internal/git"
	"github.com/foursmith/vl/internal/watcher"
)

func TestEditorDiffTracksBufferAndIndex(t *testing.T) {
	for _, mode := range []string{"workspace", "standalone"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "demo.txt")
			const original = "first\nkeep\nremove\nlast\n"
			const edited = "first!\nkeep\nlast\nadded\n"
			if err := os.WriteFile(path, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			runGit := func(args ...string) {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir = dir
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git %v: %s: %v", args, output, err)
				}
			}
			runGit("init", "-q")
			runGit("add", "--", "demo.txt")
			repo, err := gitservice.Open(t.Context(), dir)
			if err != nil {
				t.Fatal(err)
			}
			var m *Model
			if mode == "standalone" {
				m, err = NewEditor(t.Context(), path, false)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				m = New(t.Context(), repo, false)
				if !m.openDocument(path, false) {
					t.Fatal("opening editor failed")
				}
			}
			defer m.Close()
			m.SetTerminalSize(100, 30)
			m.setVimDisabled(true)
			drain(t, m, m.scheduleEditorDiff())

			assertMarks := func(want string) {
				t.Helper()
				lines := m.editorLines()
				for i := range len(want) {
					row := plain(lines[i])
					gutter := fmt.Sprintf("%*d%c ", editorGutterWidth-2, i+1, want[i])
					if !strings.HasPrefix(row, gutter) {
						t.Errorf("row %d: want gutter %q, got %q", i+1, gutter, row)
					}
				}
			}
			assertMarks("    ")

			m.document().SelectAll()
			_, cmd := m.Update(tea.PasteMsg{Content: edited})
			drain(t, m, cmd)
			assertMarks("~ -+")
			if data, err := os.ReadFile(path); err != nil || string(data) != original || !m.document().Dirty() {
				t.Fatalf("diff changed the worktree or dirty state: %q, %v", data, err)
			}

			drain(t, m, press(m, "ctrl+z"))
			assertMarks("    ")
			_, cmd = m.Update(tea.KeyPressMsg{Code: 'Z', Mod: tea.ModCtrl | tea.ModShift})
			drain(t, m, cmd)
			assertMarks("~ -+")

			drain(t, m, press(m, "ctrl+s"))
			assertMarks("~ -+")
			runGit("add", "--", "demo.txt")
			dirs, err := repo.MetadataDirectories(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			m.snapshot.GitDirectories = dirs
			drain(t, m, m.handleWatch(watcher.Batch{Paths: []string{filepath.Join(dirs[0], "index")}}))
			drain(t, m, m.scheduleEditorDiff())
			assertMarks("    ")
		})
	}
}
