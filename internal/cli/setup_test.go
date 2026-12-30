package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A broken nvidia-smi stops `setup --yes` from choosing a model, but not when the config already names one.
func TestSetupYesWithBrokenNvidiaSMIKeepsTheConfiguredModel(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	t.Chdir(t.TempDir())
	if err := os.WriteFile(filepath.Join(bin, "nvidia-smi"), []byte("#!/bin/sh\necho 'Failed to initialize NVML'\nexit 18\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(home, ".odin"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Nothing listens on port 1, so setup cannot pull anything.
	global := "[runtime]\nbase_url = \"http://127.0.0.1:1\"\n[model]\ndefault = \"earlier:1b\"\n"
	if err := os.WriteFile(filepath.Join(home, ".odin", "config.toml"), []byte(global), 0o644); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	cmd := NewRootCmd()
	cmd.SetArgs([]string{"setup", "--yes"})
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("setup --yes: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "odin model pull earlier:1b") || strings.Contains(out.String(), "would save") {
		t.Fatalf("setup should keep the configured model:\n%s", out.String())
	}
}
