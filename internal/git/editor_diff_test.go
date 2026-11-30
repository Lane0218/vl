package git

import "testing"

func TestEditorBaseTextRequiresCommittedFile(t *testing.T) {
	repo := repository(t)
	const newPath = "new.go"
	const emptyPath = "existing.go"
	const source = "package sample\n"

	assertBase := func(path, want string, valid bool) {
		t.Helper()
		text, ok := repo.EditorBaseText(t.Context(), path, 1024)
		if text != want || ok != valid {
			t.Fatalf("baseline for %s = %q, %t, want %q, %t", path, text, ok, want, valid)
		}
	}

	write(t, repo, emptyPath, "")
	run(t, repo, "add", "--", emptyPath)
	assertBase(emptyPath, "", false)
	run(t, repo, "commit", "-m", "empty existing file")
	assertBase(emptyPath, "", true)

	write(t, repo, newPath, source)
	assertBase(newPath, "", false)
	run(t, repo, "add", "--", newPath)
	assertBase(newPath, "", false)
	run(t, repo, "commit", "-m", "new file")
	assertBase(newPath, source, true)
}
