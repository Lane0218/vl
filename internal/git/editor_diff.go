package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"unicode/utf8"
)

// IndexText reads a regular file's stage-zero blob. An untracked, visible
// file compares against empty text. Ignored paths and conflicts have no base.
func (r *Repository) IndexText(ctx context.Context, path string, maxBytes int) (string, bool) {
	raw, err := r.Run(ctx, "ls-files", "--stage", "-z", "--", path)
	if err != nil {
		return "", false
	}
	if raw == "" {
		ignored, err := r.ignored(ctx, []string{path})
		return "", err == nil && !ignored[path]
	}
	record, rest, _ := strings.Cut(raw, "\x00")
	meta, _, _ := strings.Cut(record, "\t")
	fields := strings.Fields(meta)
	if rest != "" || len(fields) != 3 || fields[2] != "0" ||
		(fields[0] != "100644" && fields[0] != "100755") || !validObjectID(fields[1]) {
		return "", false
	}
	data, err := r.Blob(ctx, fields[1], maxBytes)
	if err != nil || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", false
	}
	// The editor buffer always uses LF, including when the checkout uses CRLF.
	return strings.ReplaceAll(string(data), "\r\n", "\n"), true
}

// DiffText compares two snapshots without reading or updating the worktree or index.
func (r *Repository) DiffText(ctx context.Context, base, text string) (string, error) {
	if base == text {
		return "", nil
	}
	f, err := os.CreateTemp("", "vl-diff-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.WriteString(base)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return "", err
	}
	raw, err := r.run(ctx, text, "diff", "--no-index", "--no-ext-diff", "--no-textconv", "--no-color", "--text",
		"--unified=0", "--inter-hunk-context=0", "--output-indicator-new=+", "--output-indicator-old=-",
		"--", f.Name(), "-")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		err = nil
	}
	return raw, err
}
