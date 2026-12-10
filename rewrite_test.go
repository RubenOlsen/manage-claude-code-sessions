// ABOUTME: Tests for the boundary-aware project path rewrite inside JSONL lines.
// ABOUTME: Covers prefix-sharing paths, escaped slashes and byte-for-byte preservation.
package main

import (
	"encoding/json"
	"testing"
)

const (
	oldP = "/Users/alice/src"
	newP = "/Users/alice/dst"
)

func TestRewriteLineMatchesOnlyWholePaths(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/Users/alice/src", "/Users/alice/dst"},
		{"/Users/alice/src/a.go", "/Users/alice/dst/a.go"},
		{"/Users/alice/src-old/a.go", "/Users/alice/src-old/a.go"},
		{"see /Users/alice/src/a and /Users/alice/src", "see /Users/alice/dst/a and /Users/alice/dst"},
		{"/Users/alice/srcfoo", "/Users/alice/srcfoo"},
		{"cd /Users/alice/src && ls", "cd /Users/alice/src && ls"},
		{"", ""},
	}
	for _, c := range cases {
		out, ok, err := rewriteLine([]byte(`{"a":"`+c.in+`"}`), oldP, newP)
		if want := `{"a":"` + c.want + `"}`; !ok || err != nil || string(out) != want {
			t.Errorf("%q: got %s %v %v, want %s", c.in, out, ok, err, want)
		}
	}
}

func TestIndexPath(t *testing.T) {
	if indexPath("x /Users/alice/src/f", oldP) != 2 || indexPath("/Users/alice/src", oldP) != 0 {
		t.Fatal("expected match")
	}
	if indexPath("/Users/alice/src-old", oldP) >= 0 || indexPath("cd /Users/alice/src && ls", oldP) >= 0 {
		t.Fatal("unexpected match")
	}
}

func TestRewriteLineHandlesEscapedSlashes(t *testing.T) {
	line := []byte(`{"cwd":"\/Users\/alice\/src","n":1}`)
	out, ok, err := rewriteLine(line, oldP, newP)
	if !ok || err != nil {
		t.Fatal("not ok")
	}
	var v struct {
		Cwd string `json:"cwd"`
		N   int    `json:"n"`
	}
	if err := json.Unmarshal(out, &v); err != nil || v.Cwd != newP || v.N != 1 {
		t.Fatalf("%s %+v %v", out, v, err)
	}
}

func TestRewriteLineKeepsOtherBytes(t *testing.T) {
	line := []byte(`{"z":1, "a":"<b>&é","cwd":"/Users/alice/src/x"}`)
	want := `{"z":1, "a":"<b>&é","cwd":"/Users/alice/dst/x"}`
	out, ok, err := rewriteLine(line, oldP, newP)
	if !ok || err != nil || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestRewriteLineEncodesChangedStringWithoutHTMLEscapes(t *testing.T) {
	line := []byte(`{"m":"<a> /Users/alice/src/x & \"q\""}`)
	want := `{"m":"<a> /Users/alice/dst/x & \"q\""}`
	out, ok, err := rewriteLine(line, oldP, newP)
	if !ok || err != nil || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestRewriteLineInvalidJSONReturnsInputAndFalse(t *testing.T) {
	line := []byte(`{"cwd":"/Users/alice/src"`)
	out, ok, err := rewriteLine(line, oldP, newP)
	if ok || err != nil || string(out) != string(line) {
		t.Fatalf("%v %s", ok, out)
	}
}

func TestRewriteLineReplacesInNestedArraysAndKeys(t *testing.T) {
	line := []byte(`{"a":[{"/Users/alice/src/k":["/Users/alice/src"]}]}`)
	want := `{"a":[{"/Users/alice/dst/k":["/Users/alice/dst"]}]}`
	out, ok, err := rewriteLine(line, oldP, newP)
	if !ok || err != nil || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestRewriteLineIntoSubfolderOfOldPath(t *testing.T) {
	sub := oldP + "/cmd"
	line := []byte(`{"a":"` + oldP + `/x","b":"` + oldP + `"}`)
	want := `{"a":"` + sub + `/x","b":"` + sub + `"}`
	out, ok, err := rewriteLine(line, oldP, sub)
	if !ok || err != nil || string(out) != want {
		t.Fatalf("%s %v", out, err)
	}
}

func TestRewriteLiteralReportsMatchNotOnRawTokenBoundary(t *testing.T) {
	// \ud800 decodes to the three bytes of U+FFFD for matching, so a path that starts
	// inside it cannot be spliced over the raw bytes and must be reported.
	_, _, skipped := rewriteLiteral([]byte(`"\ud800/x"`), "\xbd/x", "/y")
	if skipped != 1 {
		t.Fatalf("skipped=%d", skipped)
	}
}

func TestRewriteLineEscapedBackslashBeforeQuote(t *testing.T) {
	line := []byte(`{"a":"x\\","b":"/Users/alice/src/f","c":"q\\\"/Users/alice/src"}`)
	want := `{"a":"x\\","b":"/Users/alice/dst/f","c":"q\\\"/Users/alice/dst"}`
	out, ok, err := rewriteLine(line, oldP, newP)
	if !ok || err != nil || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestRewriteLineKeepsLoneSurrogateAndOtherEscapesInChangedLiteral(t *testing.T) {
	line := []byte(`{"m":"\ud800 é \/Users\/alice\/src\/x \n"}`)
	want := `{"m":"\ud800 é /Users/alice/dst\/x \n"}`
	out, ok, err := rewriteLine(line, oldP, newP)
	if !ok || err != nil || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestRewriteLineKeepsInvalidUTF8InChangedLiteral(t *testing.T) {
	line := []byte("{\"m\":\"\xff /Users/alice/src/x\"}")
	want := "{\"m\":\"\xff /Users/alice/dst/x\"}"
	out, ok, err := rewriteLine(line, oldP, newP)
	if !ok || err != nil || string(out) != want {
		t.Fatalf("%q", out)
	}
}

func TestRewriteLineNonASCIIPath(t *testing.T) {
	line := []byte(`{"cwd":"/Users/åse/src/x","b":"/Users/åse/src"}`)
	want := `{"cwd":"/Users/alice/dst/x","b":"/Users/alice/dst"}`
	out, ok, err := rewriteLine(line, "/Users/åse/src", newP)
	if !ok || err != nil || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestIndexPathNeedsBoundaryBefore(t *testing.T) {
	for _, s := range []string{"/private/Users/alice/src/x", "a/Users/alice/src", "~/Users/alice/src", "é/Users/alice/src"} {
		if i := indexPath(s, oldP); i >= 0 {
			t.Errorf("%q matched at %d", s, i)
		}
	}
	for _, s := range []string{"x /Users/alice/src", "'/Users/alice/src/f'", "“/Users/alice/src", "file:///Users/alice/src/f", "=/Users/alice/src"} {
		if indexPath(s, oldP) < 0 {
			t.Errorf("%q did not match", s)
		}
	}
}
