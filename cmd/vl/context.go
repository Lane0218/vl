package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/foursmith/vl/internal/config"
	"github.com/foursmith/vl/internal/git"
)

const contextUsage = `Usage: vl context [--workspace DIR] [--json]

Print the current file, selection, and open tabs of a running vl instance.
Select the most specific workspace containing the current directory, or pass
--workspace to select a workspace explicitly.

Options:
  -h, --help       Show this help
  --workspace DIR  Select the instance for this exact workspace
  --json           Write JSON (the default)
`

func runContext(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("context", flag.ContinueOnError)
	flags.SetOutput(stderr)
	workspace := flags.String("workspace", "", "")
	jsonOutput := flags.Bool("json", true, "")
	flags.Usage = func() { fmt.Fprint(stdout, contextUsage) }
	if err := parseFlags(flags, args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || !*jsonOutput {
		fmt.Fprint(stderr, contextUsage)
		return 2
	}
	exact := *workspace != ""
	path := "."
	if exact {
		path = *workspace
	}
	repo, err := git.PrepareWorkspace(path)
	if err == nil {
		var snapshot config.SharedContext
		snapshot, err = config.ReadSharedContext(repo.WorkspaceRoot(), exact)
		if err == nil {
			encoder := json.NewEncoder(stdout)
			encoder.SetEscapeHTML(false)
			err = encoder.Encode(snapshot)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "vl context:", err)
		return 1
	}
	return 0
}
