package app

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
)

func nativeImageOutput(t testing.TB, placements ...nativeImagePlacement) (*Runtime, *bytes.Buffer, io.Writer) {
	t.Helper()
	r := NewRuntime(nil, nil)
	r.imageFrame.Store(&nativeImageFrame{width: 100, height: 30, placements: placements})
	output := new(bytes.Buffer)
	writer := r.TerminalOutput(output)
	if _, err := io.WriteString(writer, "\x1b[?1049h"); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	return r, output, writer
}

func TestNativeImagesOnlyRestoreDamagedCells(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       []int
	}{
		{"sidebar hover", "\x1b[7;2Hhover", nil},
		{"cursor and style", "\x1b[6;42H\x1b[?25h\x1b[38;5;8m", nil},
		{"tab cursor movement", "\x1b[6;2H\x1b[8I\x1b[5Z", nil},
		{"first image", "\x1b[6;42H ", []int{42}},
		{"second image", "\x1b[6;72H ", []int{43}},
		{"erase characters", "\x1b[6;36H\x1b[8X", []int{42}},
		{"erase line", "\x1b[6;2H\x1b[K", []int{42, 43}},
		{"erase display", "\x1b[2J", []int{42, 43}},
		{"scroll above images", "\x1b[1;4r\x1b[S\x1b[r", nil},
		{"scroll image rows", "\x1b[5;9r\x1b[S\x1b[r", []int{42, 43}},
		{"wide characters before image", "\x1b[6;37H猫😀", nil},
		{"wide characters reach image", "\x1b[6;37H猫😀 ", []int{42}},
		{"wrapped text", "\x1b[4;100H" + strings.Repeat("x", 42), []int{42}},
		{"new pixels", "\x1b_Ga=t,i=42,f=32,s=1,v=1;AAAAAA==\x1b\\", []int{42}},
		{"query", "\x1b_Ga=q,i=42,f=24,s=1,v=1;AAAA\x1b\\", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, output, writer := nativeImageOutput(t,
				nativeImagePlacement{id: 42, x: 40, y: 4, columns: 10, rows: 5},
				nativeImagePlacement{id: 43, x: 70, y: 4, columns: 10, rows: 5})
			if _, err := io.WriteString(writer, tc.text); err != nil {
				t.Fatal(err)
			}
			var want []string
			for _, id := range tc.want {
				want = append(want, fmt.Sprintf("a=p,i=%d,", id))
			}
			if strings.Count(output.String(), "a=p,") != len(want) || strings.Contains(output.String(), "a=d,") {
				t.Fatalf("unexpected image update: %q", output.String())
			}
			for _, placement := range want {
				if !strings.Contains(output.String(), placement) {
					t.Fatalf("missing %s in %q", placement, output.String())
				}
			}
		})
	}
}

func TestNativeImagesWaitForSplitSequencesAndUploads(t *testing.T) {
	for _, tc := range []struct{ name, first, last string }{
		{"cursor", "\x1b[6;", "42H "},
		{"graphics", "\x1b_Ga=t,i=42,f=32,s=1,v=1;AAA", "AAA==\x1b\\"},
		{"chunks", "\x1b_Ga=t,i=42,f=32,s=1,v=1,m=1;AAAA\x1b\\", "\x1b_Gm=0;AA==\x1b\\"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, output, writer := nativeImageOutput(t, nativeImagePlacement{id: 42, x: 40, y: 4, columns: 10, rows: 5})
			if _, err := io.WriteString(writer, tc.first); err != nil {
				t.Fatal(err)
			}
			if output.String() != tc.first {
				t.Fatal("inserted image commands inside an incomplete sequence")
			}
			output.Reset()
			if _, err := io.WriteString(writer, tc.last); err != nil {
				t.Fatal(err)
			}
			if strings.Count(output.String(), "a=p,i=42,") != 1 || strings.Contains(output.String(), "a=d,") {
				t.Fatalf("did not restore the updated image once: %q", output.String())
			}
		})
	}
}

func TestNativeImageRestorationStaysInsideSynchronizedFrame(t *testing.T) {
	_, output, writer := nativeImageOutput(t, nativeImagePlacement{id: 42, x: 40, y: 4, columns: 10, rows: 5})
	if _, err := io.WriteString(writer, "\x1b[?2026h\x1b[6;42H \x1b[?2026l"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(output.String(), "\x1b[?2026l") || strings.Index(output.String(), "a=p,i=42,") < 0 {
		t.Fatal("image restoration fell outside the synchronized text update")
	}
}

func TestNativeImageUpgradeRetainsTheNewVirtualPlacement(t *testing.T) {
	r, output, writer := nativeImageOutput(t, nativeImagePlacement{id: 42, x: 40, y: 4, columns: 10, rows: 5})
	r.imageFrame.Store(nil)
	virtual := "\x1b_Ga=p,U=1,i=42,p=1,c=10,r=5,q=2\x1b\\"
	if _, err := io.WriteString(writer, virtual); err != nil {
		t.Fatal(err)
	}
	if output.String() != virtual {
		t.Fatalf("virtual placement was disturbed by native cleanup: %q", output.String())
	}
}

func BenchmarkClassicKittySidebarOutput(b *testing.B) {
	r := NewRuntime(nil, nil)
	r.imageFrame.Store(&nativeImageFrame{width: 100, height: 30,
		placements: []nativeImagePlacement{{id: 42, x: 40, y: 4, columns: 10, rows: 5}}})
	writer := r.TerminalOutput(io.Discard)
	if _, err := io.WriteString(writer, "\x1b[?1049h"); err != nil {
		b.Fatal(err)
	}
	text := []byte("\x1b[7;2H\x1b[48;2;30;30;30mhovered file.go\x1b[0m")
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := writer.Write(text); err != nil {
			b.Fatal(err)
		}
	}
}
