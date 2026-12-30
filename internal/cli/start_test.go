package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielsampar12/odin/internal/doctor"
	"github.com/danielsampar12/odin/internal/plugins"
	ollamaplugin "github.com/danielsampar12/odin/internal/plugins/ollama"
	opencodeplugin "github.com/danielsampar12/odin/internal/plugins/opencode"
)

func TestOllamaModelInstalledAcceptsImplicitLatestTag(t *testing.T) {
	models := []ollamaplugin.Model{{Name: "llama3.1:latest"}, {Name: "qwen3.5:9b-q4_K_M"}}
	for _, name := range []string{"llama3.1", "llama3.1:latest", "qwen3.5:9b-q4_K_M"} {
		if !ollamaModelInstalled(models, name) {
			t.Fatalf("ollamaModelInstalled(%q) = false, want true", name)
		}
	}
	if ollamaModelInstalled(models, "qwen3.5:9b") {
		t.Fatalf("ollamaModelInstalled matched a different tag")
	}
}

func TestStartProblems(t *testing.T) {
	const model = "qwen3.5:9b-q4_K_M"
	scaffold := opencodeplugin.ProjectScaffold{Model: model, ConfigPath: ".odin/generated/opencode.jsonc"}
	ready := func() doctor.Result {
		return doctor.Result{
			ProjectConfig: doctor.FileStatus{Exists: true},
			Ollama:        ollamaplugin.APIStatus{APIAvailable: true, Models: []ollamaplugin.Model{{Name: model}}},
			Tools:         map[string]plugins.Status{"opencode": {Installed: true, Path: "/bin/opencode", Details: "1.19.4"}},
		}
	}
	tests := []struct {
		name  string
		setup func(*doctor.Result)
		state opencodeplugin.ConfigState
		uses  bool
		want  []string
	}{
		{"ready", func(*doctor.Result) {}, opencodeplugin.ConfigUpToDate, true, nil},
		{"no project config", func(r *doctor.Result) { r.ProjectConfig.Exists = false }, opencodeplugin.ConfigUpToDate, true, []string{"odin init"}},
		{"ollama down hides the model check", func(r *doctor.Result) { r.Ollama = ollamaplugin.APIStatus{} }, opencodeplugin.ConfigUpToDate, true, []string{"ollama serve"}},
		{"model missing", func(r *doctor.Result) { r.Ollama.Models = nil }, opencodeplugin.ConfigUpToDate, true, []string{"odin model pull " + model}},
		{"opencode missing", func(r *doctor.Result) { r.Tools = nil }, opencodeplugin.ConfigUpToDate, true, []string{"OpenCode is not installed"}},
		{"opencode broken", func(r *doctor.Result) {
			r.Tools["opencode"] = plugins.Status{Installed: true, Path: "/bin/opencode", Details: "version check failed: boom"}
		}, opencodeplugin.ConfigUpToDate, true, []string{"boom"}},
		{"generated config missing", func(*doctor.Result) {}, opencodeplugin.ConfigMissing, false, []string{"odin opencode generate"}},
		{"generated config outdated", func(*doctor.Result) {}, opencodeplugin.ConfigOutdated, true, []string{"out of date"}},
		{"hand edit keeps the model", func(*doctor.Result) {}, opencodeplugin.ConfigEdited, true, nil},
		{"hand edit changes the model", func(*doctor.Result) {}, opencodeplugin.ConfigEdited, false, []string{"--force"}},
		{"several", func(r *doctor.Result) { r.ProjectConfig.Exists = false; r.Tools = nil }, opencodeplugin.ConfigMissing, false, []string{"odin init", "OpenCode is not installed", "odin opencode generate"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := ready()
			tc.setup(&result)
			got := startProblems(result, scaffold, tc.state, tc.uses, "ollama/"+model)
			if len(got) != len(tc.want) {
				t.Fatalf("got %q, want %d problems", got, len(tc.want))
			}
			for i, want := range tc.want {
				if !strings.Contains(got[i], want) {
					t.Fatalf("problem %d = %q, want it to mention %q", i, got[i], want)
				}
			}
		})
	}
}

func TestProjectCommandsRefuseTheHomeDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	for _, args := range [][]string{{"init"}, {"opencode", "generate"}, {"start"}} {
		cmd := NewRootCmd()
		cmd.SetArgs(args)
		cmd.SetOut(io.Discard)
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "home directory") {
			t.Fatalf("odin %s: err = %v, want a home directory refusal", strings.Join(args, " "), err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".odin")); !os.IsNotExist(err) {
		t.Fatalf("a refused command wrote ~/.odin (stat err = %v)", err)
	}
}

func TestHomeDirectoryIsNotReadAsAProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	if err := os.MkdirAll(filepath.Join(home, ".odin"), 0o755); err != nil {
		t.Fatal(err)
	}
	// What `odin setup` writes. Read as a project file, it used to draw advice to delete these lines.
	global := "[runtime]\nbase_url = \"http://127.0.0.1:1\"\n[model]\ndefault = \"m\"\n[memory]\nprovider = \"mempalace\"\n"
	if err := os.WriteFile(filepath.Join(home, ".odin", "config.toml"), []byte(global), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"companion", "list"}, {"memory", "status"}} {
		var out strings.Builder
		cmd := NewRootCmd()
		cmd.SetArgs(args)
		cmd.SetOut(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("odin %s: %v", strings.Join(args, " "), err)
		}
		for _, bad := range []string{"Delete that line", "Project provider: mempalace", "Project config: found"} {
			if strings.Contains(out.String(), bad) {
				t.Fatalf("odin %s in the home directory printed %q:\n%s", strings.Join(args, " "), bad, out.String())
			}
		}
	}
}
