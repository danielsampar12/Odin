package setupplan

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/danielsampar12/odin/internal/companions"
	"github.com/danielsampar12/odin/internal/config"
	"github.com/danielsampar12/odin/internal/doctor"
	"github.com/danielsampar12/odin/internal/models"
	ollamaplugin "github.com/danielsampar12/odin/internal/plugins/ollama"
	opencodeplugin "github.com/danielsampar12/odin/internal/plugins/opencode"
	"github.com/danielsampar12/odin/internal/system"
)

type StepStatus string
type StepID string

const (
	StatusDone    StepStatus = "done"
	StatusNeeded  StepStatus = "needed"
	StatusSkipped StepStatus = "skipped"
	StatusManual  StepStatus = "manual"
)

const (
	StepCheckSystem      StepID = "check_system"
	StepGlobalConfig     StepID = "global_config"
	StepInstallOllama    StepID = "install_ollama"
	StepVerifyOllama     StepID = "verify_ollama"
	StepInstallOpenCode  StepID = "install_opencode"
	StepInstallMemPalace StepID = "install_mempalace"
	StepPullModel        StepID = "pull_model"
	StepShellIntegration StepID = "shell_integration"
	StepProjectInit      StepID = "project_init"
)

type Recommendation struct {
	Profile        string
	Model          string
	FallbackModel  string
	Agent          string
	Memory         string
	CompanionKey   string
	CompanionName  string
	ShellProvider  string
	ShellEnabled   bool
	RuntimeBaseURL string
	Reason         string
}

type Step struct {
	ID                   StepID
	Name                 string
	Status               StepStatus
	Reason               string
	Method               string
	Command              string
	Notes                string
	Automatic            bool
	RequiresConfirmation bool
}

type InstallMethod struct {
	Name      string
	Command   string
	Notes     string
	Automatic bool
}

type Environment struct {
	Curl      system.CommandStatus
	Systemctl system.CommandStatus
	NPM       system.CommandStatus
	Brew      system.CommandStatus
	Python3   system.CommandStatus
	Pip       system.CommandStatus
	Pip3      system.CommandStatus
	UV        system.CommandStatus
	Pipx      system.CommandStatus

	PythonExternallyManaged bool
}

type Plan struct {
	Result                 doctor.Result
	Environment            Environment
	Recommendation         Recommendation
	Model                  string // what `odin start` will run: an existing config wins over the recommendation
	Steps                  []Step
	OllamaInstallMethod    InstallMethod
	OllamaStartupMethod    InstallMethod
	OpenCodeInstallMethod  InstallMethod
	MemPalaceInstallMethod InstallMethod
}

func Build(ctx context.Context, cwd string) (Plan, error) {
	result, err := doctor.Collect(ctx, cwd)
	if err != nil {
		return Plan{}, err
	}

	global, err := config.Load(config.GlobalConfigPath())
	if err != nil {
		return Plan{}, err
	}

	environment := detectEnvironment(ctx)
	recommendation := buildRecommendation(result)
	model := recommendation.Model
	if result.GlobalConfig.Exists {
		model = opencodeplugin.ConfiguredModel(global)
	}
	ollamaInstall := planOllamaInstall(result, environment)
	ollamaStartup := planOllamaStartup(result, environment)
	openCodeInstall := planOpenCodeInstall(environment)
	memPalaceInstall := planMemPalaceInstall(result, environment)

	return Plan{
		Result:                 result,
		Environment:            environment,
		Recommendation:         recommendation,
		Model:                  model,
		Steps:                  buildSteps(result, recommendation, model, ollamaInstall, ollamaStartup, openCodeInstall, memPalaceInstall),
		OllamaInstallMethod:    ollamaInstall,
		OllamaStartupMethod:    ollamaStartup,
		OpenCodeInstallMethod:  openCodeInstall,
		MemPalaceInstallMethod: memPalaceInstall,
	}, nil
}

func buildRecommendation(result doctor.Result) Recommendation {
	profile := detectProfile(result.CurrentDir, result.InGitRepo)
	companion := companions.Default()
	modelRecommendation := models.RecommendCodingModel(result.RAMGB, result.GPU)
	shellProvider, shellEnabled := recommendShellProvider(result)

	return Recommendation{
		Profile:        profile,
		Model:          modelRecommendation.Recommended,
		FallbackModel:  modelRecommendation.Fallback,
		Agent:          "OpenCode",
		Memory:         "none (MemPalace is optional)",
		CompanionKey:   companion.Key,
		CompanionName:  companion.Name,
		ShellProvider:  shellProvider,
		ShellEnabled:   shellEnabled,
		RuntimeBaseURL: result.Ollama.BaseURL,
		Reason:         modelRecommendation.Reason,
	}
}

func detectEnvironment(ctx context.Context) Environment {
	return Environment{
		Curl:      system.DetectCommand("curl"),
		Systemctl: system.DetectCommand("systemctl"),
		NPM:       system.DetectCommand("npm"),
		Brew:      system.DetectCommand("brew"),
		Python3:   system.DetectCommand("python3"),
		Pip:       system.DetectCommand("pip"),
		Pip3:      system.DetectCommand("pip3"),
		UV:        system.DetectCommand("uv"),
		Pipx:      system.DetectCommand("pipx"),

		PythonExternallyManaged: pythonExternallyManaged(ctx),
	}
}

// pythonExternallyManaged reports whether pip installs into python3 are refused under PEP 668:
// an EXTERNALLY-MANAGED marker in the stdlib directory, outside a virtualenv.
// shortcut: probes python3, not the pip binary on PATH; switch to `pip --version` or `python3 -m pip` if they diverge in practice.
func pythonExternallyManaged(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	output, err := system.RunCommand(ctx, "", "python3", "-c",
		"import os, sys, sysconfig; print(sys.prefix == sys.base_prefix and os.path.exists(os.path.join(sysconfig.get_path('stdlib'), 'EXTERNALLY-MANAGED')))")
	return err == nil && output == "True"
}

func buildSteps(result doctor.Result, recommendation Recommendation, model string, ollamaInstall, ollamaStartup, openCodeInstall, memPalaceInstall InstallMethod) []Step {
	steps := []Step{
		{
			ID:        StepCheckSystem,
			Name:      "Check system",
			Status:    StatusDone,
			Reason:    "Read-only machine diagnostics completed successfully.",
			Automatic: true,
		},
		globalConfigStep(result, recommendation, model),
		ollamaInstallStep(result, ollamaInstall),
		ollamaStartupStep(result, ollamaStartup),
		openCodeInstallStep(result, openCodeInstall),
		memPalaceInstallStep(result, memPalaceInstall),
		modelPlanStep(result, model),
		{
			ID:        StepShellIntegration,
			Name:      "Shell integration",
			Status:    StatusSkipped,
			Reason:    "Powerlevel10k and Starship integration are planned later and are not changed by setup yet.",
			Automatic: false,
		},
	}

	if result.InGitRepo {
		steps = append(steps, Step{
			ID:        StepProjectInit,
			Name:      "Project initialization",
			Status:    StatusSkipped,
			Reason:    "This directory is inside a Git repository. Odin will offer `odin init` after global setup is confirmed.",
			Command:   "odin init",
			Automatic: false,
		})
	}

	return steps
}

func globalConfigStep(result doctor.Result, recommendation Recommendation, model string) Step {
	if result.GlobalConfig.Exists {
		reason := "Global Odin config already exists."
		// With nvidia-smi broken, the recommendation is for the CPU and says nothing about this machine's GPU.
		if model != recommendation.Model && result.GPU.Problem == "" {
			reason = fmt.Sprintf("Global Odin config already exists and keeps model %s. Odin recommends %s for this machine; to switch, set `default = %q` under [model] in ~/.odin/config.toml, then run `odin setup` again.", model, recommendation.Model, recommendation.Model)
		}
		return Step{
			ID:        StepGlobalConfig,
			Name:      "Create ~/.odin/config.toml",
			Status:    StatusDone,
			Reason:    reason,
			Automatic: true,
		}
	}

	return Step{
		ID:                   StepGlobalConfig,
		Name:                 "Create ~/.odin/config.toml",
		Status:               StatusNeeded,
		Reason:               fmt.Sprintf("Odin global config is missing. Setup would create it with the recommended %s profile, %s model, and %s companion.", recommendation.Profile, recommendation.Model, recommendation.CompanionName),
		Method:               "Write Odin-managed global config",
		Automatic:            true,
		RequiresConfirmation: false,
	}
}

func ollamaInstallStep(result doctor.Result, method InstallMethod) Step {
	tool := result.Tool("ollama")
	if tool.Installed {
		return Step{
			ID:        StepInstallOllama,
			Name:      "Install Ollama",
			Status:    StatusDone,
			Reason:    fmt.Sprintf("Ollama is already installed at %s.", tool.Path),
			Automatic: false,
		}
	}

	status := StatusManual
	if method.Automatic {
		status = StatusNeeded
	}

	return Step{
		ID:                   StepInstallOllama,
		Name:                 "Install Ollama",
		Status:               status,
		Reason:               "Ollama is missing.",
		Method:               method.Name,
		Command:              method.Command,
		Notes:                method.Notes,
		Automatic:            method.Automatic,
		RequiresConfirmation: true,
	}
}

func ollamaStartupStep(result doctor.Result, method InstallMethod) Step {
	if result.Ollama.APIAvailable {
		return Step{
			ID:        StepVerifyOllama,
			Name:      "Start or verify Ollama service/API",
			Status:    StatusDone,
			Reason:    fmt.Sprintf("Ollama API is already responding at %s.", result.Ollama.BaseURL),
			Automatic: false,
		}
	}

	if !result.Tool("ollama").Installed {
		return Step{
			ID:        StepVerifyOllama,
			Name:      "Start or verify Ollama service/API",
			Status:    StatusSkipped,
			Reason:    "Install Ollama first, then verify that its local API is responding.",
			Method:    method.Name,
			Command:   method.Command,
			Notes:     method.Notes,
			Automatic: false,
		}
	}

	status := StatusManual
	if method.Automatic {
		status = StatusNeeded
	}

	return Step{
		ID:                   StepVerifyOllama,
		Name:                 "Start or verify Ollama service/API",
		Status:               status,
		Reason:               fmt.Sprintf("Ollama is installed but the local API at %s is not responding.", result.Ollama.BaseURL),
		Method:               method.Name,
		Command:              method.Command,
		Notes:                method.Notes,
		Automatic:            method.Automatic,
		RequiresConfirmation: true,
	}
}

func openCodeInstallStep(result doctor.Result, method InstallMethod) Step {
	tool := result.Tool("opencode")
	if tool.Installed {
		if !opencodeplugin.Working(tool) {
			return Step{
				ID:                   StepInstallOpenCode,
				Name:                 "Install OpenCode",
				Status:               StatusManual,
				Reason:               fmt.Sprintf("OpenCode at %s cannot be used: %s", tool.Path, tool.Details),
				Automatic:            false,
				RequiresConfirmation: true,
			}
		}

		return Step{
			ID:        StepInstallOpenCode,
			Name:      "Install OpenCode",
			Status:    StatusDone,
			Reason:    fmt.Sprintf("OpenCode is already installed at %s (%s).", tool.Path, tool.Details),
			Automatic: false,
		}
	}

	status := StatusManual
	if method.Automatic {
		status = StatusNeeded
	}

	return Step{
		ID:                   StepInstallOpenCode,
		Name:                 "Install OpenCode",
		Status:               status,
		Reason:               "OpenCode is missing.",
		Method:               method.Name,
		Command:              method.Command,
		Notes:                method.Notes,
		Automatic:            method.Automatic,
		RequiresConfirmation: true,
	}
}

func memPalaceInstallStep(result doctor.Result, method InstallMethod) Step {
	tool := result.Tool("mempalace")
	if tool.Installed {
		if strings.HasPrefix(tool.Details, "mcp helper check failed:") {
			return Step{
				ID:                   StepInstallMemPalace,
				Name:                 "Install MemPalace",
				Status:               StatusManual,
				Reason:               fmt.Sprintf("MemPalace was found at %s, but the documented `mempalace mcp` helper did not complete cleanly.", tool.Path),
				Notes:                tool.Details,
				Automatic:            false,
				RequiresConfirmation: true,
			}
		}
		message := fmt.Sprintf("MemPalace is already installed at %s.", tool.Path)
		if tool.Details != "" {
			message = fmt.Sprintf("%s %s.", strings.TrimSuffix(message, "."), tool.Details)
		}
		return Step{
			ID:        StepInstallMemPalace,
			Name:      "Install MemPalace",
			Status:    StatusDone,
			Reason:    message,
			Automatic: false,
		}
	}

	return Step{
		ID:      StepInstallMemPalace,
		Name:    "Install MemPalace",
		Status:  StatusSkipped,
		Reason:  "MemPalace is optional and memory is off by default; install it only if you opt in.",
		Method:  method.Name,
		Command: method.Command,
		Notes:   method.Notes,
	}
}

func modelPlanStep(result doctor.Result, model string) Step {
	if modelInstalled(result.Ollama.Models, model) {
		return Step{
			ID:        StepPullModel,
			Name:      "Pull model",
			Status:    StatusDone,
			Reason:    fmt.Sprintf("Model %q is already installed in Ollama.", model),
			Automatic: false,
		}
	}

	if result.Ollama.APIAvailable {
		return Step{
			ID:                   StepPullModel,
			Name:                 "Pull model",
			Status:               StatusNeeded,
			Reason:               fmt.Sprintf("Model %q is not installed locally.", model),
			Method:               "Use Odin model pull flow",
			Command:              fmt.Sprintf("odin model pull %s", model),
			Automatic:            true,
			RequiresConfirmation: true,
		}
	}

	return Step{
		ID:        StepPullModel,
		Name:      "Pull model",
		Status:    StatusSkipped,
		Reason:    fmt.Sprintf("Wait until Ollama is installed and its API is responding at %s, then pull %q.", result.Ollama.BaseURL, model),
		Command:   fmt.Sprintf("odin model pull %s", model),
		Automatic: false,
	}
}

func planOllamaInstall(result doctor.Result, environment Environment) InstallMethod {
	if result.OS.Name != "linux" {
		return InstallMethod{
			Name:    "Official download",
			Command: "Download Ollama from https://ollama.com/download",
		}
	}

	if environment.Curl.Installed {
		return InstallMethod{
			Name:      "Official Linux install script",
			Command:   "curl -fsSL https://ollama.com/install.sh | sh",
			Notes:     "Official docs also describe a manual tarball install and recommend a systemd service on Linux. Odin does not execute curl-pipe-shell installers automatically yet.",
			Automatic: false,
		}
	}

	return InstallMethod{
		Name:      "Manual Linux install",
		Command:   "Install curl, then run: curl -fsSL https://ollama.com/install.sh | sh",
		Notes:     "Ollama's Linux docs assume curl for the install script.",
		Automatic: false,
	}
}

func planOllamaStartup(result doctor.Result, environment Environment) InstallMethod {
	if result.OS.Name != "linux" {
		return InstallMethod{
			Name:    "Manual startup",
			Command: "Open the Ollama app, or run: ollama serve",
		}
	}

	if environment.Systemctl.Installed {
		return InstallMethod{
			Name:      "Recommended Linux systemd service",
			Command:   "sudo systemctl start ollama",
			Notes:     "Without systemd, or if you installed Ollama without its service, run `ollama serve` in another terminal instead.",
			Automatic: false,
		}
	}

	return InstallMethod{
		Name:      "Manual local serve",
		Command:   "ollama serve",
		Notes:     "Use this when systemd is unavailable or you prefer a foreground process.",
		Automatic: false,
	}
}

// planOpenCodeInstall only suggests a command: Odin never installs OpenCode itself, so the user stays in
// control of what gets added to their machine.
func planOpenCodeInstall(environment Environment) InstallMethod {
	method := InstallMethod{
		Name:    "npm global install",
		Command: "npm install -g opencode-ai",
		Notes:   "Odin needs OpenCode 1.x. The commands on opencode.ai now install 2.x.",
	}
	switch {
	case environment.NPM.Installed:
	case environment.Brew.Installed:
		method.Name, method.Command = "Homebrew install", "brew install anomalyco/tap/opencode"
	default:
		method.Command = "Install Node.js, then run: " + method.Command
	}
	return method
}

func planMemPalaceInstall(result doctor.Result, environment Environment) InstallMethod {
	if environment.PythonExternallyManaged {
		return InstallMethod{
			Name:      "Manual installation outside the system Python",
			Command:   "pipx install mempalace",
			Notes:     "This Python is externally managed (PEP 668), so `pip install mempalace` would be refused. MemPalace docs only show pip, so Odin keeps this manual; pipx, `uv tool install mempalace`, or a virtualenv work around it.",
			Automatic: false,
		}
	}

	if result.OS.Name != "linux" {
		return InstallMethod{
			Name:      "Manual installation",
			Command:   "pip install mempalace",
			Notes:     "MemPalace docs install from PyPI with pip.",
			Automatic: false,
		}
	}

	if environment.Python3.Installed && environment.Pip.Installed {
		return InstallMethod{
			Name:      "PyPI install with pip",
			Command:   "pip install mempalace",
			Notes:     "Official MemPalace docs list pip as the primary install path and require Python 3.9+.",
			Automatic: true,
		}
	}

	notes := []string{"Official MemPalace docs currently show `pip install mempalace`."}
	switch {
	case !environment.Python3.Installed:
		notes = append(notes, "Python 3.9+ is not currently available on PATH.")
	case environment.Pip3.Installed:
		notes = append(notes, "pip3 is available, but Odin is keeping installation manual because the docs currently show pip specifically.")
	case environment.UV.Installed || environment.Pipx.Installed:
		notes = append(notes, "uv/pipx were detected, but Odin is not planning them automatically because the current MemPalace docs do not document those install paths.")
	default:
		notes = append(notes, "pip is not currently available on PATH.")
	}

	return InstallMethod{
		Name:      "Manual Python setup",
		Command:   "Install Python 3.9+ with pip, then run: pip install mempalace",
		Notes:     strings.Join(notes, " "),
		Automatic: false,
	}
}

func recommendShellProvider(result doctor.Result) (string, bool) {
	if result.Powerlevel10kConfigured {
		return "p10k", true
	}
	if result.Tool("starship").Installed {
		return "starship", true
	}
	return "p10k", false
}

func detectProfile(cwd string, inGitRepo bool) string {
	if inGitRepo || hasProjectMarkers(cwd) {
		return "developer"
	}
	return "beginner"
}

func hasProjectMarkers(dir string) bool {
	markers := []string{
		"go.mod",
		"package.json",
		"pyproject.toml",
		"Cargo.toml",
		".git",
		"Makefile",
	}

	for _, marker := range markers {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return true
		}
	}

	return false
}

func modelInstalled(installed []ollamaplugin.Model, name string) bool {
	for _, model := range installed {
		if model.Name == name {
			return true
		}
	}

	return false
}
