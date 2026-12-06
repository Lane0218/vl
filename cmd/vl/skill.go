package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/foursmith/vl/skills"
)

const skillUsage = `Usage: vl skill

Print the bundled vl-context SKILL.md to standard output.
`

func runSkill(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("skill", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, skillUsage) }
	if err := parseFlags(flags, args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	if _, err := io.WriteString(stdout, skills.ContextMarkdown); err != nil {
		fmt.Fprintln(stderr, "vl skill:", err)
		return 1
	}
	return 0
}
