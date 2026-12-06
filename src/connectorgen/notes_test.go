package main

import (
	"strings"
	"testing"
)

func TestLoadNotes(t *testing.T) {
	for _, name := range []string{"postgres", "kafka", "s3", "mysql"} {
		n, err := loadNotes(name)
		if err != nil {
			t.Fatalf("loadNotes(%q): %v", name, err)
		}
		if !strings.HasPrefix(n, ":::note") || !strings.HasSuffix(n, ":::\n") {
			t.Errorf("loadNotes(%q) is not a note admonition: %q", name, n)
		}
	}
	if n, err := loadNotes("no-such-connector"); err != nil || n != "" {
		t.Errorf("missing notes file: got %q, %v; want empty, nil", n, err)
	}
}
