// ABOUTME: Tests for the cms command dispatcher: version, usage and unknown commands.
// ABOUTME: Calls run() directly with in-memory streams.
package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunVersionPrintsCmsAndVersion(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{"--version"}, nil, &out, &errb)
	if code != 0 || !strings.HasPrefix(out.String(), "cms ") {
		t.Fatalf("code=%d out=%q", code, out.String())
	}
}

func TestRunNoArgsPrintsUsageAndExits2(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run(nil, nil, &out, &errb); code != 2 || !strings.Contains(errb.String(), "usage: cms") {
		t.Fatalf("code=%d err=%q", code, errb.String())
	}
}

func TestRunUnknownCommandExits2(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"frobnicate"}, nil, &out, &errb); code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestRunHelpExits0(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"help"}, nil, &out, &errb); code != 0 || !strings.Contains(errb.String(), "usage: cms") {
		t.Fatalf("code=%d err=%q", code, errb.String())
	}
}
