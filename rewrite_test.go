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

func TestReplacePath(t *testing.T) {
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
		if got := replacePath(c.in, oldP, newP); got != c.want {
			t.Errorf("replacePath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestContainsPath(t *testing.T) {
	if !containsPath("x /Users/alice/src/f", oldP) || !containsPath("/Users/alice/src", oldP) {
		t.Fatal("expected match")
	}
	if containsPath("/Users/alice/src-old", oldP) || containsPath("cd /Users/alice/src && ls", oldP) {
		t.Fatal("unexpected match")
	}
}

func TestRewriteLineHandlesEscapedSlashes(t *testing.T) {
	line := []byte(`{"cwd":"\/Users\/alice\/src","n":1}`)
	out, ok := rewriteLine(line, oldP, newP)
	if !ok {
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
	out, ok := rewriteLine(line, oldP, newP)
	if !ok || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestRewriteLineEncodesChangedStringWithoutHTMLEscapes(t *testing.T) {
	line := []byte(`{"m":"<a> /Users/alice/src/x & \"q\""}`)
	want := `{"m":"<a> /Users/alice/dst/x & \"q\""}`
	out, ok := rewriteLine(line, oldP, newP)
	if !ok || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestRewriteLineInvalidJSONReturnsInputAndFalse(t *testing.T) {
	line := []byte(`{"cwd":"/Users/alice/src"`)
	out, ok := rewriteLine(line, oldP, newP)
	if ok || string(out) != string(line) {
		t.Fatalf("%v %s", ok, out)
	}
}

func TestRewriteLineReplacesInNestedArraysAndKeys(t *testing.T) {
	line := []byte(`{"a":[{"/Users/alice/src/k":["/Users/alice/src"]}]}`)
	want := `{"a":[{"/Users/alice/dst/k":["/Users/alice/dst"]}]}`
	out, ok := rewriteLine(line, oldP, newP)
	if !ok || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestLineHasStalePathBoundaryAndEscapes(t *testing.T) {
	if !lineHasStalePath([]byte(`{"a":"\/Users\/alice\/src\/x"}`), oldP, newP) {
		t.Fatal("expected match on escaped slashes")
	}
	if lineHasStalePath([]byte(`{"a":"/Users/alice/src-old"}`), oldP, newP) {
		t.Fatal("unexpected match on prefix-sharing path")
	}
}

func TestLineHasStalePathIgnoresNewPathContainingOld(t *testing.T) {
	sub := oldP + "/cmd"
	if lineHasStalePath([]byte(`{"a":"`+sub+`/x","b":"`+sub+`"}`), oldP, sub) {
		t.Fatal("new path counted as stale")
	}
	if !lineHasStalePath([]byte(`{"a":"`+sub+`","b":"`+oldP+`/y"}`), oldP, sub) {
		t.Fatal("real stale path missed")
	}
}

func TestRewriteLineEscapedBackslashBeforeQuote(t *testing.T) {
	line := []byte(`{"a":"x\\","b":"/Users/alice/src/f","c":"q\\\"/Users/alice/src"}`)
	want := `{"a":"x\\","b":"/Users/alice/dst/f","c":"q\\\"/Users/alice/dst"}`
	out, ok := rewriteLine(line, oldP, newP)
	if !ok || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestRewriteLineKeepsLoneSurrogateAndOtherEscapesInChangedLiteral(t *testing.T) {
	line := []byte(`{"m":"\ud800 é \/Users\/alice\/src\/x \n"}`)
	want := `{"m":"\ud800 é /Users/alice/dst\/x \n"}`
	out, ok := rewriteLine(line, oldP, newP)
	if !ok || string(out) != want {
		t.Fatalf("%s", out)
	}
}

func TestRewriteLineKeepsInvalidUTF8InChangedLiteral(t *testing.T) {
	line := []byte("{\"m\":\"\xff /Users/alice/src/x\"}")
	want := "{\"m\":\"\xff /Users/alice/dst/x\"}"
	out, ok := rewriteLine(line, oldP, newP)
	if !ok || string(out) != want {
		t.Fatalf("%q", out)
	}
}

func TestRewriteLineNonASCIIPath(t *testing.T) {
	line := []byte(`{"cwd":"/Users/åse/src/x","b":"/Users/åse/src"}`)
	want := `{"cwd":"/Users/alice/dst/x","b":"/Users/alice/dst"}`
	out, ok := rewriteLine(line, "/Users/åse/src", newP)
	if !ok || string(out) != want {
		t.Fatalf("%s", out)
	}
}
