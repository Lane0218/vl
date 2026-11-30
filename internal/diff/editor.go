package diff

import "strings"

// EditorMarks maps a zero-context unified diff to zero-based editor rows.
// A deletion is shown beside the following line, or the last line at EOF.
func EditorMarks(raw, text string) []byte {
	var marks []byte
	for line := range strings.SplitSeq(raw, "\n") {
		hunk, ok := parseHunk(line)
		if !ok {
			continue
		}
		if marks == nil {
			marks = make([]byte, strings.Count(strings.TrimSuffix(text, "\n"), "\n")+1)
		}
		if hunk.newCount == 0 {
			row := min(hunk.newStart, len(marks)-1)
			if marks[row] == 0 {
				marks[row] = '-'
			}
			continue
		}
		for i := 0; i < hunk.newCount && hunk.newStart+i <= len(marks); i++ {
			mark := byte('+')
			if i < hunk.oldCount {
				mark = '~'
			}
			marks[hunk.newStart+i-1] = mark
		}
	}
	return marks
}
