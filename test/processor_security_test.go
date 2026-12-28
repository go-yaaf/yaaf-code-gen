package test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-yaaf/yaaf-code-gen/processor"
)

// TestSanitizeName verifies that annotation-derived names cannot introduce
// path separators, null bytes, or parent-directory references into an output file name.
func TestSanitizeName(t *testing.T) {
	cases := map[string]string{
		"UserService":            "UserService",
		"../../../etc/passwd":    "passwd",
		"..":                     "",
		".":                      "",
		"a/b/c":                  "c",
		`..\..\windows\system32`: "system32",
		"  Padded  ":             "Padded",
		"bad\x00name":            "badname",
		"\x00":                   "",
		"":                       "",
	}
	for in, want := range cases {
		got := processor.SanitizeName(in)
		if got != want {
			t.Errorf("SanitizeName(%q) = %q, want %q", in, got, want)
		}
		if strings.ContainsAny(got, "/\\\x00") {
			t.Errorf("SanitizeName(%q) leaked a separator or null byte: %q", in, got)
		}
	}
}

// TestConfinedJoin verifies that empty segments, ".", and paths escaping the target folder are rejected.
func TestConfinedJoin(t *testing.T) {
	base := t.TempDir()

	if got, err := processor.ConfinedJoin(base, "model.ts"); err != nil {
		t.Errorf("ConfinedJoin rejected a valid name: %v", err)
	} else if !strings.HasPrefix(got, base) {
		t.Errorf("ConfinedJoin(%q, %q) = %q, expected inside base", base, "model.ts", got)
	}

	rejected := []string{
		"",
		".",
		"..",
		filepath.Join("..", "..", "escape.ts"),
	}
	for _, seg := range rejected {
		if _, err := processor.ConfinedJoin(base, seg); err == nil {
			t.Errorf("ConfinedJoin accepted unsafe segment %q", seg)
		}
	}
}
