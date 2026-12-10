// ABOUTME: Rewrites a project path inside the JSON string literals of one transcript line.
// ABOUTME: Only the bytes of each matched path change; every other byte is copied as is.
package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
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
// Only the bytes of each match change; escapes and bytes around them are kept as written.
// ok is false if line is not valid JSON; then out == line.
func rewriteLine(line []byte, oldPath, newPath string) (out []byte, ok bool) {
	if !json.Valid(line) {
		return line, false
	}
	var buf bytes.Buffer
	changed := false
	err := eachStringLiteral(line, func(lit []byte, _ string) []byte {
		r, did := rewriteLiteral(lit, oldPath, newPath)
		if !did {
			return nil
		}
		changed = true
		return r
	}, &buf)
	if err != nil || !changed {
		return line, err == nil
	}
	return buf.Bytes(), true
}

// rewriteLiteral rewrites one raw JSON string literal (quotes included). It decodes the
// literal token by token, keeping each token's raw position, finds oldPath in the decoded
// text, and splices the encoded newPath over the raw bytes of each match only.
func rewriteLiteral(lit []byte, oldPath, newPath string) ([]byte, bool) {
	inner := lit[1 : len(lit)-1]
	var decoded []byte
	rawAt := map[int]int{0: 0} // decoded offset at a token boundary -> raw offset
	for i := 0; i < len(inner); {
		n, dec := literalToken(inner[i:])
		decoded = append(decoded, dec...)
		i += n
		rawAt[len(decoded)] = i
	}
	enc := encodeString(newPath)
	enc = enc[1 : len(enc)-1]
	var out []byte
	rawPos, off := 0, 0
	for {
		j := indexPath(string(decoded[off:]), oldPath)
		if j < 0 {
			break
		}
		start, end := off+j, off+j+len(oldPath)
		rs, okS := rawAt[start]
		re, okE := rawAt[end]
		if okS && okE {
			out = append(out, inner[rawPos:rs]...)
			out = append(out, enc...)
			rawPos = re
			off = end
		} else {
			off = start + 1
		}
	}
	if out == nil {
		return lit, false
	}
	out = append(out, inner[rawPos:]...)
	return append(append([]byte{'"'}, out...), '"'), true
}

// literalToken reads one token from the inside of a valid JSON string literal and returns
// its raw length and decoded bytes. A raw byte decodes to itself, so invalid UTF-8 survives;
// a \u surrogate pair is one token; a lone surrogate decodes to U+FFFD for matching only.
func literalToken(b []byte) (n int, dec []byte) {
	if b[0] != '\\' {
		return 1, b[:1]
	}
	switch b[1] {
	case 'u':
		r := hex4(b[2:6])
		if utf16.IsSurrogate(r) && len(b) >= 12 && b[6] == '\\' && b[7] == 'u' {
			if pair := utf16.DecodeRune(r, hex4(b[8:12])); pair != utf8.RuneError {
				return 12, utf8.AppendRune(nil, pair)
			}
		}
		return 6, utf8.AppendRune(nil, r)
	case 'b':
		return 2, []byte{'\b'}
	case 'f':
		return 2, []byte{'\f'}
	case 'n':
		return 2, []byte{'\n'}
	case 'r':
		return 2, []byte{'\r'}
	case 't':
		return 2, []byte{'\t'}
	default: // " \\ /
		return 2, b[1:2]
	}
}

// hex4 parses four hex digits; json.Valid has already checked them.
func hex4(b []byte) rune {
	var r rune
	for _, c := range b {
		r <<= 4
		switch {
		case c >= '0' && c <= '9':
			r |= rune(c - '0')
		case c >= 'a' && c <= 'f':
			r |= rune(c - 'a' + 10)
		default:
			r |= rune(c - 'A' + 10)
		}
	}
	return r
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
