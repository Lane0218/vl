package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadSharedContextMatchesWorkspaceAndLiveInstance(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "project")
	nested := filepath.Join(root, "packages", "ui")
	snapshot := func(workspace, file string, activity int64) contextSnapshot {
		return contextSnapshot{Activity: activity, SharedContext: SharedContext{
			Workspace: workspace,
			Active:    &ContextView{ContextTab: ContextTab{Kind: "file", Path: file}},
		}}
	}
	share := func(workspace, file string, activity int64) *ContextShare {
		t.Helper()
		s, err := NewContextShare()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := s.Close(); err != nil {
				t.Error(err)
			}
		})
		if err := saveJSON(s.path, snapshot(workspace, file, activity)); err != nil {
			t.Fatal(err)
		}
		return s
	}
	rootShare := share(root, "root.go", 30)
	older := share(nested, "older.go", 10)
	share(nested, "newer.go", 20)
	stale := filepath.Join(filepath.Dir(rootShare.path), "session-stale")
	if err := os.WriteFile(stale+".lock", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveJSON(stale+".json", snapshot(nested, "stale.go", 40)); err != nil {
		t.Fatal(err)
	}
	assertFile := func(from string, exact bool, want string) {
		t.Helper()
		got, err := ReadSharedContext(from, exact)
		if err != nil {
			t.Fatal(err)
		}
		if got.Active == nil || got.Active.Path != want {
			t.Fatalf("from %q got %+v, want %s", from, got.Active, want)
		}
	}
	assertFile(filepath.Join(nested, "src"), false, "newer.go")
	assertFile(root, true, "root.go")
	if err := saveJSON(older.path, snapshot(nested, "older.go", 50)); err != nil {
		t.Fatal(err)
	}
	assertFile(nested, true, "older.go")
	for _, path := range []string{root + "-sibling", filepath.Join(root, "packages")} {
		if _, err := ReadSharedContext(path, true); err == nil {
			t.Errorf("exact match selected a different workspace for %q", path)
		}
	}
	if _, err := ReadSharedContext(root+"-sibling", false); err == nil {
		t.Error("matched a sibling by its path prefix")
	}
	if _, err := os.Stat(stale + ".json"); !os.IsNotExist(err) {
		t.Errorf("stale snapshot remains: %v", err)
	}
}
