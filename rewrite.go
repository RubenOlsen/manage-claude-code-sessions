// ABOUTME: Rewrites a project path inside the JSON string literals of one transcript line.
// ABOUTME: Only the bytes of each matched path change; every other byte is copied as is.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// indexPath finds the first oldPath in s that is followed by "/" or the end of s and is not
// preceded by a character that could be part of a longer path.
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
		start := off + i
		if (end == len(s) || s[end] == '/') && !pathRuneBefore(s[:start]) {
			return start
		}
		off += i + 1
	}
}

// pathRuneBefore reports whether the last rune of s could make a match right after it part
// of a longer path: a letter, digit, mark, '-', '_', '.' or '~'. '/' is not one, so the
// path in "file:///Users/alice" still matches, and neither are quotes or invalid UTF-8.
func pathRuneBefore(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) ||
		r == '-' || r == '_' || r == '.' || r == '~')
}

// rewriteLine replaces oldPath with newPath in every JSON string literal of line
// (keys included) where indexPath finds it.
// Only the bytes of each match change; escapes and bytes around them are kept as written.
// ok is false if line is not valid JSON; then out == line. err is non-nil if a match could
// not be rewritten in place, so the line would keep oldPath.
func rewriteLine(line []byte, oldPath, newPath string) (out []byte, ok bool, err error) {
	if !json.Valid(line) {
		return line, false, nil
	}
	var buf bytes.Buffer
	changed, skipped := false, 0
	eachStringLiteral(line, &buf, func(lit []byte) []byte {
		r, did, n := rewriteLiteral(lit, oldPath, newPath)
		changed = changed || did
		skipped += n
		return r
	})
	if skipped > 0 {
		return line, true, fmt.Errorf("%d match(es) of %s could not be rewritten in place", skipped, oldPath)
	}
	if !changed {
		return line, true, nil
	}
	return buf.Bytes(), true, nil
}

// rewriteLiteral rewrites one raw JSON string literal (quotes included). It finds oldPath in
// the decoded text and splices the encoded newPath over the raw bytes of each match only.
// skipped counts matches that start or end inside an escape and so were left as they were.
func rewriteLiteral(lit []byte, oldPath, newPath string) (out []byte, changed bool, skipped int) {
	inner := lit[1 : len(lit)-1]
	// Without escapes the decoded text is the raw text, so offsets need no mapping.
	escaped := bytes.IndexByte(inner, '\\') >= 0
	decoded, rawAt := inner, []int(nil)
	if escaped {
		decoded = nil
		for i := 0; i < len(inner); {
			n, dec := literalToken(inner[i:])
			decoded = append(decoded, dec...)
			i += n
		}
	}
	if indexPath(string(decoded), oldPath) < 0 {
		return lit, false, 0
	}
	if escaped {
		rawAt = tokenOffsets(inner, len(decoded))
	}
	raw := func(off int) (int, bool) {
		if !escaped {
			return off, true
		}
		return rawAt[off], rawAt[off] >= 0
	}
	enc := encodeString(newPath)
	enc = enc[1 : len(enc)-1]
	var body []byte
	rawPos, off := 0, 0
	for {
		j := indexPath(string(decoded[off:]), oldPath)
		if j < 0 {
			break
		}
		start, end := off+j, off+j+len(oldPath)
		rs, okS := raw(start)
		re, okE := raw(end)
		if !okS || !okE {
			skipped++
			off = start + 1
			continue
		}
		body = append(body, inner[rawPos:rs]...)
		body = append(body, enc...)
		rawPos, off = re, end
	}
	if body == nil {
		return lit, false, skipped
	}
	body = append(body, inner[rawPos:]...)
	return append(append([]byte{'"'}, body...), '"'), true, skipped
}

// tokenOffsets maps each decoded offset of inner to its raw offset, or -1 where the decoded
// offset falls inside one token. decodedLen is the decoded length of inner.
func tokenOffsets(inner []byte, decodedLen int) []int {
	rawAt := make([]int, decodedLen+1)
	for i := range rawAt {
		rawAt[i] = -1
	}
	rawAt[0] = 0
	d := 0
	for i := 0; i < len(inner); {
		n, dec := literalToken(inner[i:])
		i += n
		d += len(dec)
		rawAt[d] = i
	}
	return rawAt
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
	r, _ := strconv.ParseUint(string(b), 16, 32)
	return rune(r)
}

// eachStringLiteral copies a valid JSON line to out, passing each string literal (quotes
// included) through fn and writing what fn returns in its place.
func eachStringLiteral(line []byte, out *bytes.Buffer, fn func(lit []byte) []byte) {
	i := 0
	for i < len(line) {
		if line[i] != '"' {
			start := i
			for i < len(line) && line[i] != '"' {
				i++
			}
			out.Write(line[start:i])
			continue
		}
		end := i + 1
		for end < len(line) && line[end] != '"' {
			if line[end] == '\\' {
				end++
			}
			end++
		}
		out.Write(fn(line[i : end+1]))
		i = end + 1
	}
}

// encodeString returns s as a JSON string literal without HTML escaping.
func encodeString(s string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
