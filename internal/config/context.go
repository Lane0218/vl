package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

type SharedContext struct {
	Workspace string       `json:"workspace"`
	Active    *ContextView `json:"active"`
	Tabs      []ContextTab `json:"tabs"`
}

type ContextTab struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

type ContextView struct {
	ContextTab
	Cursor    *ContextPosition  `json:"cursor,omitempty"`
	Unsaved   *bool             `json:"unsaved,omitempty"`
	Selection *ContextSelection `json:"selection"`
	Diff      *ContextDiff      `json:"diff,omitempty"`
}

type ContextPosition struct {
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Side   string `json:"side,omitempty"`
}

type ContextSelection struct {
	Start     ContextPosition `json:"start"`
	End       ContextPosition `json:"end"`
	Text      string          `json:"text"`
	Truncated bool            `json:"truncated,omitempty"`
}

type ContextDiff struct {
	Source       string `json:"source"`
	Repository   string `json:"repository"`
	OriginalPath string `json:"originalPath,omitempty"`
	Commit       string `json:"commit,omitempty"`
	PullRequest  string `json:"pullRequest,omitempty"`
}

type contextSnapshot struct {
	SharedContext
	Activity int64 `json:"activity"`
}

// ContextShare owns a locked lease for the lifetime of one vl instance.
// The writer can lag behind the UI by one snapshot. Publish replaces pending
// snapshots so filesystem work never blocks input or races a newer write.
type ContextShare struct {
	lease  *os.File
	path   string
	queue  chan contextSnapshot
	result chan error
}

func NewContextShare() (*ContextShare, error) {
	dir, err := statePath("context")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lease, err := os.CreateTemp(dir, "session-*.lock")
	if err != nil {
		return nil, err
	}
	locked, err := tryContextLock(lease, true)
	if err != nil || !locked {
		lease.Close()
		os.Remove(lease.Name())
		if err == nil {
			err = errors.New("context lease is already locked")
		}
		return nil, err
	}
	share := &ContextShare{
		lease: lease, path: strings.TrimSuffix(lease.Name(), ".lock") + ".json",
		queue: make(chan contextSnapshot, 1), result: make(chan error, 1),
	}
	go share.write()
	return share, nil
}

func (s *ContextShare) Publish(context SharedContext, activity int64) {
	select {
	case <-s.queue:
	default:
	}
	s.queue <- contextSnapshot{SharedContext: context, Activity: activity}
}

func (s *ContextShare) write() {
	var err error
	var previous contextSnapshot
	for snapshot := range s.queue {
		if err == nil && reflect.DeepEqual(snapshot, previous) {
			continue
		}
		err = saveJSON(s.path, snapshot)
		previous = snapshot
	}
	s.result <- err
}

func (s *ContextShare) Close() error {
	close(s.queue)
	writeErr := <-s.result
	removeErr := os.Remove(s.path)
	if errors.Is(removeErr, os.ErrNotExist) {
		removeErr = nil
	}
	closeErr := s.lease.Close()
	leaseErr := os.Remove(s.lease.Name())
	if errors.Is(leaseErr, os.ErrNotExist) {
		leaseErr = nil
	}
	return errors.Join(writeErr, removeErr, closeErr, leaseErr)
}

// ReadSharedContext prefers the deepest live workspace containing cwd. An
// explicit workspace matches the workspace itself. Paths must be canonical.
func ReadSharedContext(path string, exact bool) (SharedContext, error) {
	dir, err := statePath("context")
	if err != nil {
		return SharedContext{}, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return SharedContext{}, err
	}
	var best contextSnapshot
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "session-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		candidate, err := readContextSnapshot(filepath.Join(dir, name))
		if err != nil {
			return SharedContext{}, err
		}
		if candidate.Workspace == "" {
			continue
		}
		rel, err := filepath.Rel(candidate.Workspace, path)
		if err != nil || !filepath.IsLocal(rel) || exact && rel != "." {
			continue
		}
		if len(candidate.Workspace) > len(best.Workspace) ||
			len(candidate.Workspace) == len(best.Workspace) && candidate.Activity > best.Activity {
			best = candidate
		}
	}
	if best.Workspace != "" {
		return best.SharedContext, nil
	}
	if exact {
		return SharedContext{}, fmt.Errorf("no active vl context for %q. Open that workspace in vl", path)
	}
	return SharedContext{}, fmt.Errorf("no active vl workspace contains %q. Open a workspace in vl or pass --workspace", path)
}

func readContextSnapshot(path string) (contextSnapshot, error) {
	leasePath := strings.TrimSuffix(path, ".json") + ".lock"
	lease, err := os.Open(leasePath)
	if errors.Is(err, os.ErrNotExist) {
		return contextSnapshot{}, nil
	}
	if err != nil {
		return contextSnapshot{}, err
	}
	// The reader uses a shared lock on a read-only handle so it also works
	// in Codex's read-only sandbox.
	locked, err := tryContextLock(lease, false)
	var snapshot contextSnapshot
	if err == nil && !locked {
		err = loadJSON(path, &snapshot)
	}
	lease.Close()
	if locked {
		// A free lease means the owner exited without cleaning up.
		os.Remove(path)
		os.Remove(leasePath)
	}
	return snapshot, err
}
