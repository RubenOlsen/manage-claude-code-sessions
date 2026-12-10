// ABOUTME: Implements cms list: the sessions of the current folder, newest first.
// ABOUTME: Columns are row number, session UUID and title, cut to the terminal width.
package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
)

// runList prints the current folder's sessions.
func runList(stdout, stderr io.Writer) int {
	_, _, dir, err := cwdProjectDir()
	if err != nil {
		fmt.Fprintf(stderr, "cms: %v\n", err)
		return 1
	}
	sessions, err := listSessions(dir)
	if err != nil {
		fmt.Fprintf(stderr, "cms: %v\n", err)
		return 1
	}
	for i := range sessions {
		t, err := readTranscript(sessions[i].Path)
		if err != nil {
			fmt.Fprintf(stderr, "cms: %v\n", err) // still list it, without a title
			continue
		}
		sessions[i].Title = t.Title
	}
	printList(stdout, sessions, terminalWidth())
	return 0
}

// printList writes one row per session. width 0 means no truncation.
func printList(w io.Writer, sessions []Session, width int) {
	numWidth := len(strconv.Itoa(len(sessions)))
	if numWidth < 2 {
		numWidth = 2
	}
	for i, s := range sessions {
		line := fmt.Sprintf("%*d  %s  %s", numWidth, i+1, s.ID, s.Title)
		fmt.Fprintln(w, truncate(line, width))
	}
}

// truncate cuts s to at most width runes, ending in "..." when cut. width 0 keeps s.
func truncate(s string, width int) string {
	r := []rune(s)
	if width <= 0 || len(r) <= width {
		return s
	}
	if width <= 3 {
		return string(r[:width])
	}
	return string(r[:width-3]) + "..."
}

// terminalWidth returns stdout's column count, else $COLUMNS, else 0.
func terminalWidth() int {
	if w := ioctlWidth(os.Stdout.Fd()); w > 0 {
		return w
	}
	if w, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && w > 0 {
		return w
	}
	return 0
}
