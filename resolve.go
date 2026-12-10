// ABOUTME: Maps the ID a user types to one session of the current folder.
// ABOUTME: All digits means a row number from cms list; otherwise a full UUID or a unique UUID suffix.
package main

import (
	"fmt"
	"strconv"
	"strings"
)

// resolveSession finds the session arg refers to among sessions (in cms list order).
func resolveSession(sessions []Session, arg string) (Session, error) {
	if arg == "" {
		return Session{}, fmt.Errorf("empty session id")
	}
	if isDigits(arg) {
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 || n > len(sessions) {
			return Session{}, fmt.Errorf("no session with row number %s (folder has %d)", arg, len(sessions))
		}
		return sessions[n-1], nil
	}
	var matches []Session
	for _, s := range sessions {
		if s.ID == arg {
			return s, nil
		}
		if strings.HasSuffix(s.ID, arg) {
			matches = append(matches, s)
		}
	}
	switch len(matches) {
	case 0:
		return Session{}, fmt.Errorf("no session matches %q in this folder", arg)
	case 1:
		return matches[0], nil
	default:
		ids := make([]string, len(matches))
		for i, m := range matches {
			ids[i] = "  " + m.ID
		}
		return Session{}, fmt.Errorf("%q matches %d sessions, give more characters:\n%s", arg, len(matches), strings.Join(ids, "\n"))
	}
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
