package app

import (
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/atotto/clipboard"
)

const wslReadClipboard = `
$text = Get-Clipboard -Raw
if ($null -ne $text) {
    $bytes = [Text.Encoding]::UTF8.GetBytes($text)
    [Console]::OpenStandardOutput().Write($bytes, 0, $bytes.Length)
}
`

const wslWriteClipboard = `
$reader = [IO.StreamReader]::new([Console]::OpenStandardInput(), [Text.UTF8Encoding]::new($false), $false)
Set-Clipboard -Value ($reader.ReadToEnd())
`

func readSystemClipboard() (string, error) {
	cmd := wslClipboardCommand(wslReadClipboard)
	if cmd == nil {
		return clipboard.ReadAll()
	}
	output, err := cmd.Output()
	return string(output), err
}

func writeSystemClipboard(text string) error {
	cmd := wslClipboardCommand(wslWriteClipboard)
	if cmd == nil {
		return clipboard.WriteAll(text)
	}
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

// Pass UTF-8 through raw streams to bypass Windows console code pages in WSL.
func wslClipboardCommand(script string) *exec.Cmd {
	if runtime.GOOS != "linux" {
		return nil
	}
	release, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil || !strings.Contains(strings.ToLower(string(release)), "microsoft") {
		return nil
	}
	powerShell, err := exec.LookPath("powershell.exe")
	if err != nil {
		return nil
	}
	return exec.Command(powerShell, "-NoProfile", "-NonInteractive", "-STA", "-Command", "$ErrorActionPreference = 'Stop'; "+script)
}
