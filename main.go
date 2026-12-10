// ABOUTME: Entry point and command dispatcher for cms, a tool to list and move Claude Code sessions.
// ABOUTME: run() takes args and streams so every command is testable without a real process.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
)

const usage = `usage: cms list
       cms move [-y] [--dry-run] <id> <folder>
       cms --version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run dispatches one cms invocation and returns its exit code.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "--version", "-version":
		fmt.Fprintf(stdout, "cms %s\n", version())
		return 0
	case "list":
		return runList(stdout, stderr)
	case "move":
		return runMove(args[1:], stdin, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stderr, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "cms: unknown command %q\n%s", args[0], usage)
		return 2
	}
}

// version returns the module version the Go toolchain stamped in at build time.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "unknown"
	}
	return info.Main.Version
}
