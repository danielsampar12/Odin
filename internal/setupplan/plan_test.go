package setupplan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielsampar12/odin/internal/config"
	"github.com/danielsampar12/odin/internal/doctor"
	"github.com/danielsampar12/odin/internal/models"
	"github.com/danielsampar12/odin/internal/plugins"
	ollamaplugin "github.com/danielsampar12/odin/internal/plugins/ollama"
	"github.com/danielsampar12/odin/internal/system"
)

func TestInstallStepsNameACommandOnEveryPlatform(t *testing.T) {
	yes := system.CommandStatus{Installed: true}
	const npm, brew = "npm install -g opencode-ai", "brew install anomalyco/tap/opencode"
	tests := []struct {
		name             string
		os               string
		environment      Environment
		ollama, openCode string
	}{
		{"linux with npm and brew", "linux", Environment{Curl: yes, NPM: yes, Brew: yes}, "https://ollama.com/install.sh", npm},
		{"linux with brew", "linux", Environment{Curl: yes, Brew: yes}, "https://ollama.com/install.sh", brew},
		{"bare linux", "linux", Environment{}, "https://ollama.com/install.sh", npm},
		{"macOS with npm", "darwin", Environment{Curl: yes, NPM: yes}, "https://ollama.com/download", npm},
		{"macOS with brew", "darwin", Environment{Curl: yes, Brew: yes}, "https://ollama.com/download", brew},
		{"bare macOS", "darwin", Environment{Curl: yes}, "https://ollama.com/download", npm},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := doctor.Result{OS: system.OSInfo{Name: tc.os}}
			for want, step := range map[string]Step{
				tc.ollama:   ollamaInstallStep(result, planOllamaInstall(result, tc.environment)),
				tc.openCode: openCodeInstallStep(result, planOpenCodeInstall(tc.environment)),
			} {
				// Odin only suggests these commands, so the user stays in control of what gets installed.
				if step.Status != StatusManual || step.Automatic || !strings.Contains(step.Command, want) {
					t.Fatalf("step = %+v, want a manual step whose command has %q", step, want)
				}
			}
		})
	}
}

func TestOpenCodeStepIsNotDoneForAnUnsupportedVersion(t *testing.T) {
	result := doctor.Result{Tools: map[string]plugins.Status{"opencode": {Installed: true, Path: "/bin/opencode", Details: "version check failed: it is 2.7.0"}}}
	step := openCodeInstallStep(result, InstallMethod{})
	if step.Status != StatusManual || !strings.Contains(manualMessage(step), "it is 2.7.0") {
		t.Fatalf("step = %+v, want a manual step that says why", step)
	}
}

func TestBuildPullsTheModelStartWillUse(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(config.GlobalDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	const runtime = "[runtime]\nbase_url = \"http://127.0.0.1:1\"\n"
	for name, tc := range map[string]struct{ body, model string }{
		"model chosen earlier": {runtime + "[model]\ndefault = \"earlier:1b\"\n", "earlier:1b"},
		"model line missing":   {runtime, models.DefaultAgentModel},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(config.GlobalConfigPath(), []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			plan, err := Build(context.Background(), t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			for _, step := range plan.Steps {
				if step.ID == StepPullModel && step.Command != "odin model pull "+tc.model {
					t.Fatalf("pull command = %q, want the configured model %s", step.Command, tc.model)
				}
			}
		})
	}

	if err := os.WriteFile(config.GlobalConfigPath(), []byte("[model\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(context.Background(), t.TempDir()); err == nil || !strings.Contains(err.Error(), config.GlobalConfigPath()) {
		t.Fatalf("Build with an invalid global config: err = %v, want one naming the file", err)
	}
}

func TestGlobalConfigStepSaysHowToSwitchModels(t *testing.T) {
	result := doctor.Result{GlobalConfig: doctor.FileStatus{Exists: true}}
	recommendation := Recommendation{Model: "better:27b"}

	step := globalConfigStep(result, recommendation, "earlier:1b")
	if step.Status != StatusDone || !strings.Contains(step.Reason, "earlier:1b") || !strings.Contains(step.Reason, `default = "better:27b"`) {
		t.Fatalf("step = %+v, want it to name the model in use and how to switch", step)
	}
	if step = globalConfigStep(result, recommendation, "better:27b"); strings.Contains(step.Reason, "switch") {
		t.Fatalf("reason = %q, want nothing to switch", step.Reason)
	}
	// With nvidia-smi broken the recommendation is only a CPU guess, so it must not replace a GPU model.
	result.GPU.Problem = "driver mismatch"
	if step = globalConfigStep(result, recommendation, "earlier:1b"); strings.Contains(step.Reason, "switch") {
		t.Fatalf("reason = %q, want no advice based on a CPU guess", step.Reason)
	}
}

func TestPlanMemPalaceInstallNeedsDocumentedPip(t *testing.T) {
	method := planMemPalaceInstall(doctor.Result{
		OS: system.OSInfo{Name: "linux"},
	}, Environment{
		Python3: system.CommandStatus{Name: "python3", Installed: true, Path: "/usr/bin/python3"},
		Pip3:    system.CommandStatus{Name: "pip3", Installed: true, Path: "/usr/bin/pip3"},
	})

	if method.Automatic {
		t.Fatalf("Automatic = true, want false when only pip3 is available")
	}
	if method.Command != "Install Python 3.9+ with pip, then run: pip install mempalace" {
		t.Fatalf("unexpected command: %q", method.Command)
	}
}

func TestPlanMemPalaceInstallManualWhenPythonExternallyManaged(t *testing.T) {
	method := planMemPalaceInstall(doctor.Result{
		OS: system.OSInfo{Name: "linux"},
	}, Environment{
		Python3:                 system.CommandStatus{Name: "python3", Installed: true, Path: "/usr/bin/python3"},
		Pip:                     system.CommandStatus{Name: "pip", Installed: true, Path: "/usr/bin/pip"},
		PythonExternallyManaged: true,
	})

	if method.Automatic {
		t.Fatalf("Automatic = true, want false when PEP 668 blocks pip")
	}
	if method.Command != "pipx install mempalace" {
		t.Fatalf("unexpected command: %q", method.Command)
	}
}

func TestBuildStepsModelPullNeededWhenOllamaAPIReady(t *testing.T) {
	result := doctor.Result{
		CurrentDir: "/tmp/project",
		OS:         system.OSInfo{Name: "linux"},
		Ollama: ollamaplugin.APIStatus{
			BaseURL:      ollamaplugin.DefaultBaseURL,
			APIAvailable: true,
			Models: []ollamaplugin.Model{
				{Name: "different-model"},
			},
		},
		Tools: map[string]plugins.Status{
			"ollama": {Name: "Ollama", Installed: true, Path: "/usr/bin/ollama"},
		},
	}

	recommendation := Recommendation{
		Model:          "qwen2.5-coder:7b",
		CompanionName:  "Baldur",
		Profile:        "developer",
		RuntimeBaseURL: ollamaplugin.DefaultBaseURL,
	}

	steps := buildSteps(result, recommendation, recommendation.Model, InstallMethod{}, InstallMethod{}, InstallMethod{}, InstallMethod{})

	found := false
	for _, step := range steps {
		if step.ID != StepPullModel {
			continue
		}
		found = true
		if step.Status != StatusNeeded {
			t.Fatalf("status = %q, want %q", step.Status, StatusNeeded)
		}
		if step.Command != "odin model pull qwen2.5-coder:7b" {
			t.Fatalf("command = %q", step.Command)
		}
	}

	if !found {
		t.Fatal("did not find model pull step")
	}
}

func TestBuildDoesNotCreateGlobalConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cwd := t.TempDir()
	if _, err := Build(context.Background(), cwd); err != nil {
		t.Fatalf("Build error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(home, ".odin")); !os.IsNotExist(err) {
		t.Fatalf("expected Build to stay read-only, stat err = %v", err)
	}
}

func TestMemPalaceInstallStepSkippedWhenMissing(t *testing.T) {
	step := memPalaceInstallStep(doctor.Result{OS: system.OSInfo{Name: "linux"}}, InstallMethod{Name: "PyPI install with pip", Command: "pip install mempalace", Automatic: true})
	if step.Status != StatusSkipped || step.Automatic {
		t.Fatalf("step = %+v, want a skipped, non-automatic step: memory is opt-in", step)
	}
}
