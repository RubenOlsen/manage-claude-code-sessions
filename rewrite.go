// ABOUTME: Rewrites a project path inside the JSON string literals of one transcript line.
// ABOUTME: Only literals that change are re-encoded; every other byte is copied as is.
package main

import (
	"bytes"
	"encoding/json"
	"strings"
)

// replacePath replaces oldPath with newPath wherever it is followed by "/" or the end of s.
func replacePath(s, oldPath, newPath string) string {
	var b strings.Builder
	rest := s
	for {
		i := indexPath(rest, oldPath)
		if i < 0 {
			if b.Len() == 0 {
				return s
			}
			b.WriteString(rest)
			return b.String()
		}
		b.WriteString(rest[:i])
		b.WriteString(newPath)
		rest = rest[i+len(oldPath):]
	}
}

// containsPath reports whether s contains oldPath followed by "/" or the end of s.
func containsPath(s, oldPath string) bool {
	return indexPath(s, oldPath) >= 0
}

// indexPath finds the first oldPath in s that is followed by "/" or the end of s.
func indexPath(s, oldPath string) int {
	if oldPath == "" {
		return -1
	}
	off := 0
	for {
		i := strings.Index(s[off:], oldPath)
		if i < 0 {
			return -1
		}
		end := off + i + len(oldPath)
		if end == len(s) || s[end] == '/' {
			return off + i
		}
		off += i + 1
	}
}

// rewriteLine replaces oldPath with newPath in every JSON string literal of line
// (keys included) where oldPath is followed by "/" or the end of the string.
// ok is false if line is not valid JSON; then out == line.
func rewriteLine(line []byte, oldPath, newPath string) (out []byte, ok bool) {
	if !json.Valid(line) {
		return line, false
	}
	var buf bytes.Buffer
	changed := false
	err := eachStringLiteral(line, func(lit []byte, s string) []byte {
		r := replacePath(s, oldPath, newPath)
		if r == s {
			return nil
		}
		changed = true
		return encodeString(r)
	}, &buf)
	if err != nil || !changed {
		return line, err == nil
	}
	return buf.Bytes(), true
}

// eachStringLiteral walks the JSON string literals of a valid line. fn gets the raw
// literal (quotes included) and its decoded value; a non-nil return replaces the
// literal in out. When out is nil nothing is written.
func eachStringLiteral(line []byte, fn func(lit []byte, s string) []byte, out *bytes.Buffer) error {
	i := 0
	for i < len(line) {
		if line[i] != '"' {
			start := i
			for i < len(line) && line[i] != '"' {
				i++
			}
			if out != nil {
				out.Write(line[start:i])
			}
			continue
		}
		end := i + 1
		for end < len(line) && line[end] != '"' {
			if line[end] == '\\' {
				end++
			}
			end++
		}
		lit := line[i : end+1]
		var s string
		if err := json.Unmarshal(lit, &s); err != nil {
			return err
		}
		repl := fn(lit, s)
		if out != nil {
			if repl != nil {
				out.Write(repl)
			} else {
				out.Write(lit)
			}
		}
		i = end + 1
	}
	return nil
}

// encodeString returns s as a JSON string literal without HTML escaping.
func encodeString(s string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

// lineHasStalePath reports whether a rewritten line still holds oldPath as a path.
// Occurrences that are really newPath (when newPath sits inside oldPath) don't count.
func lineHasStalePath(line []byte, oldPath, newPath string) bool {
	const mark = "\x00cms-new\x00"
	found := false
	_ = eachStringLiteral(line, func(_ []byte, s string) []byte {
		if containsPath(replacePath(s, newPath, mark), oldPath) {
			found = true
		}
		return nil
	}, nil)
	return found
}
