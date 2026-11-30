package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/foursmith/vl/internal/config"
	gitservice "github.com/foursmith/vl/internal/git"
)

var sidebarSessionNames = [...]string{
	explorer:     "explorer",
	search:       "search",
	changes:      "changes",
	history:      "history",
	pullRequests: "pull-requests",
}

type restoredPullRequest struct {
	version string
	patches map[string]string
}

type restoreSessionMsg struct{}

// SetSession selects the sidebar before discovery and defers editor tab restoration.
func (m *Model) SetSession(session config.Session) {
	if m.editorOnly {
		return
	}
	for index, name := range sidebarSessionNames {
		if session.SidebarTab == name {
			m.section = section(index)
			break
		}
	}
	m.pendingSession = &session
}

func (m *Model) Session() config.Session {
	if m.editorOnly {
		return config.Session{Active: -1}
	}
	sidebarTab := sidebarSessionNames[m.section]
	// Preserve editor tabs if startup was interrupted before discovery.
	if m.pendingSession != nil {
		session := *m.pendingSession
		session.SidebarTab = sidebarTab
		return session
	}
	session := config.Session{Active: m.activeTab, SidebarTab: sidebarTab}
	for _, t := range m.tabs {
		saved := config.SessionTab{Kind: "file", Path: t.path(), Preview: t.preview}
		if d := t.diff; d != nil {
			if d.diffPR.Number != 0 {
				saved.Kind = "pr-diff"
				saved.PullRequest = &config.SessionPullRequest{Number: d.diffPR.Number, URL: d.diffPR.URL, Version: d.diffPRVersion}
			} else {
				saved.Kind, saved.Repository, saved.Commit, saved.Staged = "diff", d.diffRepository, d.diffCommit, d.diffStaged
				saved.Original = d.diffOriginal
			}
		}
		session.Tabs = append(session.Tabs, saved)
	}
	return session
}

func (m *Model) restoreSession() tea.Cmd {
	if m.pendingSession == nil {
		return nil
	}
	session := *m.pendingSession
	m.pendingSession = nil
	// Do not replace tabs opened while startup discovery was in progress.
	if len(m.tabs) != 0 {
		return nil
	}
	var commands []tea.Cmd
	active := -1
	previews := map[int]bool{}
	prReaders := make(map[config.SessionPullRequest]func() (restoredPullRequest, error))
	for i, saved := range session.Tabs {
		if saved.Path == "" {
			continue
		}
		var index int
		switch saved.Kind {
		case "file":
			index = m.openFileTab(saved.Path, false)
			if index < 0 {
				continue
			}
			if m.tabs[index].image != nil {
				// Apply the image memory budget throughout restoration.
				m.selectTab(index)
			}
		case "diff":
			// Deleted files still have valid diffs; only the owning repository must exist.
			if !m.repo.DiscoveryPending() && !m.gitUnavailable && m.repo.DiscoveryError() == nil {
				if _, err := os.Stat(filepath.Join(m.repo.Root, saved.Repository)); err != nil {
					continue
				}
			}
			c := gitservice.Change{Path: saved.Path, Repository: saved.Repository, Original: saved.Original, Index: ' ', Worktree: ' '}
			target := diffTarget{path: c.Path, repository: c.Repository, commit: saved.Commit, staged: saved.Staged}
			d := m.openDiffTab(target)
			d.diffOriginal = saved.Original
			commands = append(commands, m.loadAfterRepositoryDiscovery(d, func() tea.Cmd {
				if saved.Commit != "" {
					repo := m.repo
					d.read = func(ctx context.Context) (string, error) { return repo.CommitFileDiff(ctx, saved.Commit, c) }
					return m.loadDiff(d, true)
				}
				if m.loading {
					// Reserve the tab's place without guessing the current Git status.
					d.waitingForSnapshot, d.diffLoading = true, true
					return nil
				}
				return m.loadRestoredWorktreeDiff(d)
			}))
			index = m.activeTab
		case "pr-diff":
			if saved.PullRequest == nil || saved.PullRequest.Number <= 0 || saved.PullRequest.URL == "" {
				continue
			}
			source := *saved.PullRequest
			target := diffTarget{path: saved.Path, pr: gitservice.PullRequest{Number: source.Number, URL: source.URL}, prVersion: source.Version}
			tab := m.openDiffTab(target)
			commands = append(commands, m.loadAfterRepositoryDiscovery(tab, func() tea.Cmd {
				// All tabs for this PR share one read of the workspace's cache.
				read := prReaders[source]
				if read == nil {
					read = restoredPullRequestReader(m.ctx, m.repo, source)
					prReaders[source] = read
				}
				return m.loadVersionedDiff(tab, true, func(ctx context.Context) (string, string, error) {
					if err := ctx.Err(); err != nil {
						return "", "", err
					}
					data, err := read()
					if err != nil {
						return "", "", err
					}
					return strings.Clone(data.patches[saved.Path]), data.version, nil
				})
			}))
			index = m.activeTab
		default:
			continue
		}
		previews[index] = saved.Preview
		if i <= session.Active {
			active = index
		}
	}
	// Apply preview flags after insertion, so restoration cannot replace a tab.
	for index, preview := range previews {
		m.tabs[index].preview = preview
	}
	if len(m.tabs) > 0 {
		index := max(0, active)
		if m.tabs[index].preview && m.sidebarVisible {
			m.sidebar = true
			m.selectTab(index)
		} else {
			m.activateTab(index)
		}
	}
	for i := range m.tabs {
		t := &m.tabs[i]
		if t.positionBaseline == nil {
			t.capturePosition()
		}
	}
	if m.section == search {
		m.focusSearch(m.search.focus)
	}
	return tea.Batch(commands...)
}

func restoredPullRequestReader(ctx context.Context, repo *gitservice.Repository, source config.SessionPullRequest) func() (restoredPullRequest, error) {
	return sync.OnceValues(func() (restoredPullRequest, error) {
		files, version, err := readPullRequestFiles(ctx, repo, source.URL, source.Version)
		if err != nil {
			return restoredPullRequest{}, err
		}
		patches := make(map[string]string, len(files))
		for _, file := range files {
			patches[file.Path] = file.Raw
		}
		return restoredPullRequest{version: version, patches: patches}, nil
	})
}

func (m *Model) loadAfterRepositoryDiscovery(d *diffState, load func() tea.Cmd) tea.Cmd {
	if m.repo.DiscoveryPending() {
		d.diffLoading = true
		d.afterDiscovery = load
		return nil
	}
	if m.repo.DiscoveryError() != nil || m.gitUnavailable && d.diffPR.Number == 0 {
		return nil
	}
	return load()
}

func (m *Model) loadDeferredGitTabs() tea.Cmd {
	var commands []tea.Cmd
	for _, tab := range m.tabs {
		d := tab.diff
		if d == nil || d.afterDiscovery == nil {
			continue
		}
		load := d.afterDiscovery
		d.afterDiscovery = nil
		d.diffLoading = false
		commands = append(commands, m.loadAfterRepositoryDiscovery(d, load))
	}
	return tea.Batch(commands...)
}

func (m *Model) loadRestoredWorktreeDiff(d *diffState) tea.Cmd {
	change := gitservice.Change{Path: d.diffPath, Repository: d.diffRepository, Original: d.diffOriginal, Index: ' ', Worktree: ' '}
	for _, current := range m.snapshot.Changes {
		if current.Path == change.Path && current.Repository == change.Repository {
			change = current
			break
		}
	}
	d.diffChange, d.diffOriginal = &change, change.Original
	d.waitingForSnapshot = false
	repo, staged := m.repo, d.diffStaged
	d.read = func(ctx context.Context) (string, error) { return repo.Diff(ctx, change, staged) }
	return m.loadDiff(d, true)
}
