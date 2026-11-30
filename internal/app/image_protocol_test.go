package app

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	gitservice "github.com/foursmith/vl/internal/git"
	"github.com/foursmith/vl/internal/imagepreview"
)

func TestImageProtocolDetectionAndCellSize(t *testing.T) {
	m := tabWorkspace(t, 1)
	m.width = 160
	writePreviewPNG(t, filepath.Join(m.repo.Root, "image.png"), 32, 5)
	m.openFile("image.png")
	assertCentered := func(label string) {
		t.Helper()
		lines := m.imageLines()
		padding := (m.mainWidth() - ansi.StringWidth(label)) / 2
		if got := lines[len(lines)/2]; got != strings.Repeat(" ", padding)+label {
			t.Fatalf("image status = %q, want centered %q", got, label)
		}
	}
	assertCentered(m.tr("Detecting terminal graphics protocol…"))
	m.Update(imageProbeTimeoutMsg{})
	assertCentered(m.tr("Image preview requires Kitty graphics support"))
	m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyProbeID}, Payload: []byte("OK")})
	upload := imageUploadOutput(t, m)
	if m.kittySupported || !strings.Contains(upload, "a=t") || strings.Contains(upload, "U=1") {
		t.Fatal("basic graphics acknowledgement did not use classic Kitty uploads")
	}
	m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyPlaceholderProbeID, VirtualPlacement: true}, Payload: []byte("OK")})
	upload = imageUploadOutput(t, m)
	if !m.kittySupported || !strings.Contains(upload, "U=1") || strings.Contains(upload, "f=100") {
		t.Fatal("did not enable Unicode placements using the already uploaded pixels")
	}
	m.Update(uv.CellSizeEvent{Width: 10, Height: 22})
	if m.cellWidth != 10 || m.cellHeight != 22 || m.tabs[0].image.rows != nil {
		t.Fatal("cell geometry did not invalidate placement")
	}
	m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: 3}, Payload: []byte("ERROR")})
	if !m.kittySupported {
		t.Fatal("unrelated reply disabled image rendering")
	}
}

func TestImageProtocolSelectsUnicodeAndClassicRendering(t *testing.T) {
	for _, tc := range []struct {
		name         string
		env          tea.EnvMsg
		graphics     string
		placeholders bool
		featureReply string
		want         bool
	}{
		{"wezterm basic graphics", tea.EnvMsg{"TERM_PROGRAM=WezTerm", "TERM=xterm-256color"}, "OK", false, "OK", false},
		{"wezterm with kitty TERM", tea.EnvMsg{"TERM_PROGRAM=WezTerm", "TERM=xterm-kitty"}, "OK", false, "OK", false},
		{"wezterm with placeholder extension", tea.EnvMsg{"TERM_PROGRAM=WezTerm"}, "OK", true, "OK", true},
		{"unknown basic graphics", nil, "OK", false, "OK", false},
		{"unknown with placeholder extension", nil, "OK", true, "OK", true},
		{"placeholder feature rejected", nil, "OK", true, "ERROR", false},
		{"pixel transfer rejected", nil, "ERROR", true, "OK", false},
		{"legacy kitty", tea.EnvMsg{"TERM=xterm-kitty"}, "OK", false, "OK", true},
		{"legacy ghostty", tea.EnvMsg{"TERM_PROGRAM=ghostty"}, "OK", false, "OK", true},
		{"legacy ghostty TERM", tea.EnvMsg{"TERM=xterm-ghostty"}, "OK", false, "OK", true},
		{"legacy without graphics", tea.EnvMsg{"TERM_PROGRAM=ghostty"}, "ERROR", false, "OK", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Startup environment and terminal replies can arrive in either order.
			for _, envFirst := range []bool{true, false} {
				for _, featureFirst := range []bool{true, false} {
					m := tabWorkspace(t, 1)
					defer m.Close()
					m.openFile("file0.go")
					m.SetTerminalSize(140, 24)
					if envFirst {
						m.Update(tc.env)
					}
					replies := []uv.KittyGraphicsEvent{
						{Options: kitty.Options{ID: kittyProbeID}, Payload: []byte(tc.graphics)},
						{Options: kitty.Options{ID: kittyPlaceholderProbeID, VirtualPlacement: tc.placeholders}, Payload: []byte(tc.featureReply)},
					}
					if featureFirst {
						replies[0], replies[1] = replies[1], replies[0]
					}
					for _, reply := range replies {
						m.Update(reply)
					}
					if !envFirst {
						m.Update(tc.env)
					}
					m.Update(imageProbeTimeoutMsg{})
					if m.kittySupported != tc.want || m.minimapStyle().dots != (tc.graphics != "OK") {
						t.Fatalf("envFirst=%v featureFirst=%v: placeholders=%v, minimap dots=%v, want placeholders=%v",
							envFirst, featureFirst, m.kittySupported, m.minimapStyle().dots, tc.want)
					}
					upload := imageUploadOutput(t, m)
					if !tc.want && (strings.Contains(upload, "U=1") || strings.ContainsRune(m.View().Content, kitty.Placeholder)) {
						t.Fatal("terminal without Unicode support received placeholders")
					}
					if tc.graphics != "OK" && upload != "" {
						t.Fatal("unsupported terminal received image data")
					}
				}
			}
		})
	}
}

func TestImageProtocolProbeRequestsPlaceholderSupport(t *testing.T) {
	m := tabWorkspace(t, 0)
	defer m.Close()
	batch := m.probeImages()().(tea.BatchMsg)
	raw := batch[0]().(tea.RawMsg).Msg.(string)
	want := fmt.Sprintf("\x1b_Ga=q,i=%d,f=24,s=1,v=1,t=d;AAAA\x1b\\\x1b_Ga=q,i=%d,e=T,U=1,f=24,s=1,v=1,t=d;AAAA\x1b\\", kittyProbeID, kittyPlaceholderProbeID)
	if raw != want {
		t.Fatalf("image capability query = %q, want %q", raw, want)
	}
}

func TestWorkspaceSwitchPreservesImageCapabilities(t *testing.T) {
	m := tabWorkspace(t, 0)
	m.Update(tea.EnvMsg{"TERM_PROGRAM=WezTerm"})
	m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyProbeID}, Payload: []byte("OK")})
	m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyPlaceholderProbeID, VirtualPlacement: true}, Payload: []byte("OK")})
	r := NewRuntime(m, func(old *Model, repo *gitservice.Repository) *Model {
		return New(t.Context(), repo, false)
	})
	defer func() { r.Current().Close() }()
	r.Update(repositoryOpenedMsg{repo: &gitservice.Repository{Root: t.TempDir()}})
	if r.Current() == m || r.Current().imageProtocol != m.imageProtocol {
		t.Fatal("workspace switch lost terminal image capabilities")
	}
	// A repeated basic reply must retain the feature proof from this terminal.
	r.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyProbeID}, Payload: []byte("OK")})
	if !r.Current().kittySupported {
		t.Fatal("reprobing after a workspace switch disabled Unicode placeholders")
	}
}

func TestDiffImagesSurviveTerminalRenderer(t *testing.T) {
	m := tabWorkspace(t, 0)
	defer m.Close()
	m.kittySupported = true
	writePreviewPNG(t, filepath.Join(m.repo.Root, "image.png"), 80, 40)
	imageGit(t, m, "add", "image.png")
	writePreviewPNG(t, filepath.Join(m.repo.Root, "image.png"), 120, 60)
	drain(t, m, m.requestDiff(diffTarget{path: "image.png"}, readImageDiff(m, gitservice.Change{Path: "image.png"}, false, "")))
	var output bytes.Buffer
	renderer := uv.NewTerminalRenderer(&output, []string{"TERM=xterm-kitty", "COLORTERM=truecolor"})
	renderer.SetFullscreen(true)
	renderer.SetColorProfile(colorprofile.ANSI256)
	frame := func() {
		output.WriteString(imageUploadOutput(t, m))
		scr := uv.NewScreenBuffer(m.width, m.height)
		uv.NewStyledString(m.View().Content).Draw(scr, uv.Rect(0, 0, m.width, m.height))
		renderer.Render(scr.RenderBuffer)
		if err := renderer.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	frame()
	for _, im := range m.images.sides {
		if im == nil || !strings.Contains(output.String(), fmt.Sprintf("i=%d", im.id)) {
			t.Fatal("diff image upload did not reach terminal output")
		}
	}
	output.Reset()
	frame()
	if strings.Contains(output.String(), "\x1b_G") {
		t.Fatal("unchanged image diff retransmitted pixels")
	}
	left, right := m.images.sides[0], m.images.sides[1]
	drain(t, m, m.refresh())
	if m.images.sides[0] != left || m.images.sides[1] != right {
		t.Fatal("unchanged refresh replaced image placements")
	}
	output.Reset()
	frame()
	if strings.Contains(output.String(), "\x1b_G") {
		t.Fatal("unchanged refresh retransmitted pixels")
	}
	writePreviewPNG(t, filepath.Join(m.repo.Root, "image.png"), 140, 60)
	drain(t, m, m.refresh())
	if m.images.sides[0] != left || m.images.sides[1] == right || m.images.sides[1].Bounds().Dx() != 140 {
		t.Fatal("changed refresh replaced the unchanged side or retained old pixels")
	}
}

func TestImageProtocolSurvivesRendererAndCleansOwnedIDs(t *testing.T) {
	m := tabWorkspace(t, 1)
	m.kittySupported = true
	writePreviewPNG(t, filepath.Join(m.repo.Root, "image.png"), 800, 600)
	m.openPreviewFile("image.png")
	id := m.tabs[0].image.id
	var output bytes.Buffer
	renderer := uv.NewTerminalRenderer(&output, []string{"TERM=xterm-kitty", "COLORTERM=truecolor"})
	renderer.SetFullscreen(true)
	renderer.SetColorProfile(colorprofile.ANSI256)
	frame := func() {
		output.WriteString(imageUploadOutput(t, m))
		scr := uv.NewScreenBuffer(m.width, m.height)
		uv.NewStyledString(m.View().Content).Draw(scr, uv.Rect(0, 0, m.width, m.height))
		renderer.Render(scr.RenderBuffer)
		if err := renderer.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	frame()
	if !strings.Contains(output.String(), "\x1b_G") || !strings.Contains(output.String(), fmt.Sprintf("i=%d", id)) {
		t.Fatal("image protocol did not reach terminal output")
	}
	if !strings.Contains(output.String(), fmt.Sprintf("[38;5;%dm", id&255)) || !strings.Contains(output.String(), string(kitty.Diacritic(id>>24))) {
		t.Fatal("renderer changed placeholder identity in 256-color mode")
	}
	placeholderCount := strings.Count(m.View().Content, string(kitty.Placeholder))
	output.Reset()
	frame()
	if strings.Contains(output.String(), "\x1b_G") {
		t.Fatal("unchanged frame retransmitted image")
	}
	// A modal must replace the same cells that carry image placeholders.
	m.openPalette()
	modal := m.View().Content
	if count := strings.Count(modal, string(kitty.Placeholder)); count == 0 || count >= placeholderCount {
		t.Fatal("modal did not clip image placeholders")
	}
	if ansi.StringWidth(strings.Split(modal, "\n")[0]) != m.width {
		t.Fatal("modal damaged image frame width")
	}
	m.modal = ""
	m.openPreviewFile("file0.go")
	deletion := imagepreview.DeleteKitty(id)
	cmd := m.flushRetiredImages()
	if cmd == nil {
		t.Fatal("preview replacement did not release terminal image")
	}
	if cleanup := m.ImageCleanupSequence(); cleanup != deletion {
		t.Fatalf("cleanup escaped image ownership: %q", cleanup)
	}
	r := NewRuntime(m, nil)
	raw, ok := r.Filter(r, cmd()).(tea.RawMsg)
	if !ok || raw.Msg != deletion {
		t.Fatal("missing image deletion")
	}
	if cleanup := m.ImageCleanupSequence(); cleanup != "" {
		t.Fatalf("deleted ID was retained: %q", cleanup)
	}
}

func TestImageContextMenuHoverDoesNotRetransmitPixels(t *testing.T) {
	m := tabWorkspace(t, 1)
	defer m.Close()
	m.kittySupported = true
	writePreviewPNG(t, filepath.Join(m.repo.Root, "image.png"), 800, 600)
	m.openPreviewFile("image.png")
	var output bytes.Buffer
	renderer := uv.NewTerminalRenderer(&output, []string{"TERM=xterm-kitty", "COLORTERM=truecolor"})
	renderer.SetFullscreen(true)
	frame := func() {
		output.WriteString(imageUploadOutput(t, m))
		scr := uv.NewScreenBuffer(m.width, m.height)
		uv.NewStyledString(m.View().Content).Draw(scr, uv.Rect(0, 0, m.width, m.height))
		renderer.Render(scr.RenderBuffer)
		if err := renderer.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	frame()
	for _, x := range []int{m.mainX() + 1, m.mainX() + 10} {
		m.openContextMenu(x, m.contentRow()+1)
		for i := 0; i < 3; i++ {
			output.Reset()
			m.Update(tea.MouseMotionMsg{X: x + 2, Y: m.contentRow() + 3 + i%2})
			frame()
			if strings.Contains(output.String(), "\x1b_G") {
				t.Fatalf("menu hover retransmitted pixels at x=%d, step=%d", x, i)
			}
		}
		m.contextMenu = nil
		m.hoverOnly = false
		output.Reset()
		frame()
		if strings.Contains(output.String(), "\x1b_G") {
			t.Fatal("closing menu retransmitted pixels")
		}
	}
}

// Run the same transfer preparation and final filtering used by Runtime.
func imageUploadOutput(t testing.TB, m *Model) string {
	t.Helper()
	runtime := NewRuntime(m, nil)
	var output strings.Builder
	queue := []tea.Cmd{m.prepareImageUploads()}
	for len(queue) > 0 {
		cmd := queue[0]
		queue = queue[1:]
		if cmd == nil {
			continue
		}
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			queue = append(queue, batch...)
			continue
		}
		if result, ok := msg.(imageRasterResult); ok {
			m.finishImageRaster(result)
			queue = append(queue, m.prepareImageUploads())
			continue
		}
		if result, ok := msg.(minimapRasterResult); ok {
			m.finishMinimapRaster(result)
			queue = append(queue, m.prepareImageUploads())
			continue
		}
		if raw, ok := runtime.Filter(runtime, msg).(tea.RawMsg); ok {
			output.WriteString(raw.Msg.(string))
		}
	}
	return output.String()
}
