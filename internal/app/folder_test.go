package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	gitservice "github.com/foursmith/vl/internal/git"
)

func folderWorkspace(t *testing.T) *Model {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello folder\n"), 0644); err != nil {
		t.Fatal(err)
	}
	repo, err := gitservice.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	m := New(context.Background(), repo, false)
	m.section = explorer
	t.Cleanup(m.Close)
	drain(t, m, m.refresh())
	return m
}

func TestFolderShowsChildRepositoriesAndTargetsTheirIndexes(t *testing.T) {
	m := folderWorkspace(t)
	root := m.repo.WorkspaceRoot()
	projects := []string{"group/child space", "other"}
	git := func(project string, args ...string) string {
		t.Helper()
		out, err := m.repo.Run(m.ctx, append([]string{"-C", filepath.Join(root, project)}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	for _, project := range projects {
		err := os.MkdirAll(filepath.Join(root, project), 0755)
		if err != nil {
			t.Fatal(err)
		}
		git(project, "init", "-b", "main")
		path := filepath.Join(root, project, "file.txt")
		if err := os.WriteFile(path, []byte("original\n"), 0644); err != nil {
			t.Fatal(err)
		}
		git(project, "add", "file.txt")
		git(project, "-c", "user.name=Test", "-c", "user.email=test@example.test",
			"-c", "commit.gpgsign=false", "commit", "-m", "Initial "+project)
		if err := os.WriteFile(path, []byte("edited\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	git(projects[1], "config", "user.name", "Test")
	git(projects[1], "config", "user.email", "test@example.test")
	git(projects[1], "config", "commit.gpgsign", "false")
	differentWorktree := "worktree"
	git(projects[1], "worktree", "add", "-b", "linked", filepath.Join(root, differentWorktree))
	wantRepositories := append(slices.Clone(projects), differentWorktree)

	drain(t, m, m.refresh())
	if m.repo.WorkspaceRoot() != root || !m.snapshot.NoRepository || !slices.Contains(m.snapshot.Files, "hello.txt") {
		t.Fatal("opening child repositories changed the workspace root")
	}
	for _, view := range []section{changes, history} {
		drain(t, m, m.selectSection(view))
		var headers []string
		for _, entry := range m.items {
			if entry.repoHeader {
				headers = append(headers, entry.label)
			}
		}
		if !slices.Equal(headers, wantRepositories) {
			t.Fatalf("%v repository headers = %v, want %v", view, headers, wantRepositories)
		}
		rendered := plain(strings.Join(m.sidebarLinesWidth(44), "\n"))
		for _, path := range wantRepositories {
			if !strings.Contains(rendered, "R "+path) {
				t.Fatalf("%v truncated repository label %q", view, path)
			}
		}
	}
	for _, project := range projects {
		commits := m.snapshot.RepositoryStates[project].Commits
		if len(commits) != 1 || commits[0].Subject != "Initial "+project {
			t.Fatalf("%s history = %+v", project, commits)
		}
	}
	selectChanged(t, m, "other/file.txt", false)
	drain(t, m, m.preview())
	if m.diffRepository != "other" || !strings.Contains(m.patch.Raw, "+edited") {
		t.Fatal("child change opened the wrong diff")
	}
	selectRepository(t, m, "other")
	drain(t, m, press(m, "S"))
	if got := git("other", "diff", "--cached", "--name-only"); got != "file.txt" {
		t.Fatalf("selected repository index = %q", got)
	}
	if got := git(projects[0], "diff", "--cached", "--name-only"); got != "" {
		t.Fatalf("sibling repository index = %q", got)
	}
	m.commit()
	m.input.SetValue("Commit in other")
	drain(t, m, press(m, "enter"))
	if got := git("other", "log", "-1", "--format=%s"); got != "Commit in other" {
		t.Fatalf("selected repository HEAD = %q", got)
	}
	if got := git(differentWorktree, "log", "-1", "--format=%s"); got != "Initial other" {
		t.Fatalf("linked worktree HEAD = %q", got)
	}

	selectRepository(t, m, projects[0])
	drain(t, m, m.openFile("other/file.txt"))
	for _, tc := range []struct {
		source, target string
	}{
		{"editor", projects[1]},
		{"sidebar", projects[0]},
	} {
		if tc.source == "sidebar" {
			selectRepository(t, m, tc.target)
		}
		drain(t, m, press(m, "ctrl+p"))
		m.input.SetValue(">git.branch")
		drain(t, m, press(m, "enter"))
		if m.modal != "branch" {
			t.Fatalf("%s command palette did not open the branch dialog", tc.source)
		}
		branch := "from-" + tc.source
		m.input.SetValue(branch)
		drain(t, m, press(m, "enter"))
		if got := git(tc.target, "branch", "--show-current"); got != branch {
			t.Fatalf("%s command palette left %q on %q, want %q", tc.source, tc.target, got, branch)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
		t.Fatalf("workspace root gained a Git marker: %v", err)
	}
}

func TestFolderBrowseSearchEditAndInitialize(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(configDir, "gitconfig"))
	t.Setenv("GIT_CONFIG_COUNT", "0")
	branchConfig := filepath.Join(configDir, "branch.conf")
	if err := os.WriteFile(branchConfig, []byte("[init]\n\tdefaultBranch = other-default\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m := folderWorkspace(t)
	key := "includeIf.gitdir:" + filepath.ToSlash(filepath.Join(m.repo.Root, ".git")) + ".path"
	if _, err := m.repo.Run(m.ctx, "config", "--global", key, branchConfig); err != nil {
		t.Fatal(err)
	}
	if !m.snapshot.NoRepository || len(m.treeEntries) != 1 || len(m.snapshot.Files) != 1 {
		t.Fatalf("folder did not load: %+v, %+v", m.snapshot, m.treeEntries)
	}
	drain(t, m, m.openQuickFiles())
	if rows := m.filteredActions(); len(rows) != 1 || rows[0].id != "hello.txt" {
		t.Fatalf("quick files: %+v", rows)
	}
	drain(t, m, press(m, "enter"))
	if m.document() == nil {
		t.Fatal("quick open failed")
	}
	m.document().Insert("edited ")
	doc := m.document()
	drain(t, m, m.selectSection(changes))
	if len(m.items) != 0 || !strings.Contains(strings.Join(m.sidebarLines(), "\n"), "Initialize Repository") {
		t.Fatal("missing folder empty state")
	}
	for _, a := range m.actions() {
		if strings.HasPrefix(a.id, "git.") && a.id != "git.init" && a.disabled == "" {
			t.Fatalf("Git action enabled: %s", a.id)
		}
	}
	if cmd := m.gitOperationInRepository("", "Fetch", "fetch"); cmd != nil {
		t.Fatal("Git operation allowed before initialization")
	}
	drain(t, m, press(m, "enter"))
	if m.snapshot.NoRepository || len(m.snapshot.Changes) != 1 || len(m.snapshot.GitDirectories) == 0 {
		t.Fatalf("initialization failed: %+v; %s", m.snapshot, m.notice)
	}
	if m.snapshot.Branch != "other-default" {
		t.Fatalf("initial branch = %q, want configured branch other-default", m.snapshot.Branch)
	}
	if m.document() != doc || !doc.Dirty() || !strings.Contains(doc.Text, "edited") {
		t.Fatal("initialization lost edits")
	}
	drain(t, m, m.save())
	data, err := os.ReadFile(doc.Path)
	if err != nil || string(data) != doc.Text {
		t.Fatal("save failed", err)
	}
}

func TestFolderWithGitMetadataBrowsesWithoutGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		".gitignore":  "ignored.txt\n",
		"hello.txt":   "needle\n",
		"ignored.txt": "needle\n",
		".git/config": "needle\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	repo, err := gitservice.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	m := New(t.Context(), repo, false)
	defer m.Close()
	drain(t, m, m.refresh())
	if !m.snapshot.NoRepository || !m.gitUnavailable {
		t.Fatal("workspace did not fall back to folder mode")
	}
	m.openQuickFiles()
	m.Update(tea.PasteMsg{Content: "hello"})
	drain(t, m, press(m, "enter"))
	if doc := m.document(); doc == nil || !strings.Contains(doc.Text, "needle") {
		t.Fatal("file lookup did not open the file")
	}
	m.openSearch()
	m.search.query.SetValue("needle")
	drain(t, m, m.runSearch())
	if result := m.search.result; result.Count != 1 || filepath.Base(result.Files[0].Path) != "hello.txt" {
		t.Fatalf("search did not honor local ignore rules: %+v", result)
	}
	m.selectSection(changes)
	if !strings.Contains(plain(strings.Join(m.sidebarLines(), "\n")), m.tr("Git is not available")) || m.initializeRepository() != nil {
		t.Fatal("Git actions remained available")
	}
}

func TestFolderWatcherAndRecentOpen(t *testing.T) {
	m := folderWorkspace(t)
	ready := m.startWatcher()().(watchReadyMsg)
	if ready.err != nil || ready.watcher == nil {
		t.Fatalf("folder watcher: %+v", ready)
	}
	ready.watcher.Close()
	target := folderWorkspace(t)
	drain(t, m, m.openRepository(target.repo.Root))
	if m.nextRepository == nil || m.nextRepository.Root != target.repo.Root {
		t.Fatal("recent folder did not open")
	}
}

func TestFolderExternalInitializationAndMouseEntry(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_COUNT", "0")
	m := folderWorkspace(t)
	drain(t, m, m.selectSection(history))
	button := m.repositoryEmptyLayout(m.repositoryEmptyState(), m.sidebarContentWidth()).button
	drain(t, m, m.clickSidebar(tea.MouseClickMsg{X: m.sideX() + button.x, Y: button.y, Button: tea.MouseLeft}))
	if m.snapshot.NoRepository {
		t.Fatal("mouse initialization failed")
	}
	if m.snapshot.Branch != "main" {
		t.Fatalf("initial branch = %q, want main without init.defaultBranch", m.snapshot.Branch)
	}
	external := folderWorkspace(t)
	if _, err := external.repo.Run(external.ctx, "init"); err != nil {
		t.Fatal(err)
	}
	drain(t, external, external.refresh())
	if external.snapshot.NoRepository || len(external.snapshot.GitDirectories) == 0 {
		t.Fatal("external initialization not discovered")
	}
	for _, segment := range external.statusLayout() {
		if segment.id == "init" {
			t.Fatal("stale initialization status")
		}
	}
}

func TestRepositoryEmptyStateFitsCompactSidebar(t *testing.T) {
	m := folderWorkspace(t)
	m.selectSection(changes)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 8})
	const width = 22
	l := m.repositoryEmptyLayout(m.repositoryEmptyState(), width)
	lines := m.sidebarLinesWidth(width)
	if l.button.width < 1 || l.button.y >= len(lines) ||
		!strings.Contains(plain(lines[l.button.y]), "↵") {
		t.Fatal("initialization button was clipped in the compact sidebar")
	}
}
