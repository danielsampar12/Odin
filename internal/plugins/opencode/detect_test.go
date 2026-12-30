package opencode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectAcceptsOnlyOpenCode1(t *testing.T) {
	tests := []struct {
		name, script string
		working      bool
		mention      string
	}{
		{"1.x", "echo 1.19.4", true, "1.19.4"},
		{"1.x after a name and a v", "echo opencode v1.20.0", true, "1.20.0"},
		{"1.x on a slow machine", "sleep 2.2; echo 1.19.4", true, "1.19.4"},
		{"2.x", "echo 2.7.0", false, `"2.7.0", but Odin needs OpenCode 1.x`},
		{"2.x after a name and a v", "echo opencode v2.7.0", false, "npm install -g opencode-ai"},
		{"10.x is not 1.x", "echo 10.0.0", false, "needs OpenCode 1.x"},
		{"no version number", "echo local", false, "needs OpenCode 1.x"},
		{"no output", "true", false, "needs OpenCode 1.x"},
		{"crash", "echo boom >&2; exit 1", false, "boom"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "opencode"), []byte("#!/bin/sh\n"+tc.script+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+":/usr/bin:/bin")
			status := Detect()
			if Working(status) != tc.working || !strings.Contains(status.Details, tc.mention) {
				t.Fatalf("Working = %t, want %t; Details = %q, want it to mention %q", Working(status), tc.working, status.Details, tc.mention)
			}
		})
	}
}
