package runtime

import (
	"strings"
	"testing"
)

func TestSatisfiesDSH(t *testing.T) {
	cases := []struct {
		maj, min, pat int
		ok            bool
	}{
		{20, 12, 2, false},
		{22, 18, 0, false},
		{22, 19, 0, true},
		{22, 20, 1, true},
		{23, 0, 0, false},
		{24, 0, 0, true},
		{24, 10, 0, true},
	}
	for _, c := range cases {
		got := SatisfiesDSH(c.maj, c.min, c.pat)
		if got != c.ok {
			t.Errorf("SatisfiesDSH(%d.%d.%d)=%v want %v", c.maj, c.min, c.pat, got, c.ok)
		}
	}
}

func TestVersionHint(t *testing.T) {
	if got := VersionHint(Info{}); got != "未检测到 Node.js" {
		t.Fatalf("empty: %q", got)
	}
	got := VersionHint(Info{
		Node:      Binary{Found: true, Version: "v22.19.0"},
		Satisfies: true,
	})
	if got == "" || !strings.Contains(got, "npm") {
		t.Fatalf("broken npm hint: %q", got)
	}
}

func TestParseNodeVersion(t *testing.T) {
	maj, min, pat, ok := ParseNodeVersion("v22.19.0")
	if !ok || maj != 22 || min != 19 || pat != 0 {
		t.Fatalf("parse v22.19.0: %d.%d.%d ok=%v", maj, min, pat, ok)
	}
	maj, min, pat, ok = ParseNodeVersion("v24.10.0")
	if !ok || maj != 24 || min != 10 {
		t.Fatalf("parse v24.10.0: %d.%d.%d ok=%v", maj, min, pat, ok)
	}
}
