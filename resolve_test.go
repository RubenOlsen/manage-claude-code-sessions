// ABOUTME: Tests for mapping a user-given ID to a session: row number, full UUID or suffix.
// ABOUTME: Ambiguous and missing IDs must fail with a clear message.
package main

import (
	"strings"
	"testing"
)

var three = []Session{{ID: idA}, {ID: idB}, {ID: idC}}

func TestResolveByRowNumber(t *testing.T) {
	s, err := resolveSession(three, "2")
	if err != nil || s.ID != idB {
		t.Fatalf("%v %v", s, err)
	}
}

func TestResolveRowNumberOutOfRange(t *testing.T) {
	for _, arg := range []string{"0", "4"} {
		if _, err := resolveSession(three, arg); err == nil || !strings.Contains(err.Error(), "no session") {
			t.Fatalf("%s: %v", arg, err)
		}
	}
}

func TestResolveByFullUUID(t *testing.T) {
	s, err := resolveSession(three, idC)
	if err != nil || s.ID != idC {
		t.Fatalf("%v %v", s, err)
	}
}

func TestResolveBySuffix(t *testing.T) {
	s, err := resolveSession(three, "1d08")
	if err != nil || s.ID != idC {
		t.Fatalf("%v %v", s, err)
	}
}

func TestResolveAmbiguousSuffixListsMatches(t *testing.T) {
	x := "11111111-0000-4000-8000-0000000aaa11"
	y := "22222222-0000-4000-8000-0000000baa11"
	_, err := resolveSession([]Session{{ID: x}, {ID: y}, {ID: idA}}, "aa11")
	if err == nil || !strings.Contains(err.Error(), x) || !strings.Contains(err.Error(), y) {
		t.Fatalf("%v", err)
	}
}

func TestResolveNoMatch(t *testing.T) {
	if _, err := resolveSession(three, "zzzz"); err == nil || !strings.Contains(err.Error(), "no session") {
		t.Fatalf("%v", err)
	}
}

func TestResolveEmptyArgFails(t *testing.T) {
	if _, err := resolveSession(three, ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestResolveOverflowingDigitsIsRowNumberError(t *testing.T) {
	ss := []Session{{ID: "3f9a1c2e-7b4d-4e8a-9c61-123456789012345678901"}}
	if _, err := resolveSession(ss, "123456789012345678901"); err == nil || !strings.Contains(err.Error(), "row number") {
		t.Fatalf("%v", err)
	}
}
