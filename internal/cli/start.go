package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/danielsampar12/odin/internal/companions"
	"github.com/danielsampar12/odin/internal/doctor"
	"github.com/danielsampar12/odin/internal/models"
	mempalaceplugin "github.com/danielsampar12/odin/internal/plugins/mempalace"
	ollamaplugin "github.com/danielsampar12/odin/internal/plugins/ollama"
	opencodeplugin "github.com/danielsampar12/odin/internal/plugins/opencode"
	"github.com/spf13/cobra"
)

func newStartCmd() *cobra.Command {
	var execRequested bool

	cmd := &cobra.Command{
		Use:   "start",
		Short: "Check the stack for the current project, and launch it with --exec",
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := projectDir()
			if err != nil {
				return err
			}

			result, err := doctor.Collect(cmd.Context(), cwd)
			if err != nil {
				return err
			}

			scaffold, err := opencodeplugin.ResolveProjectScaffold(cwd)
			if err != nil {
				return err
			}

			opencodeTool := result.Tool("opencode")
			numCtx := models.ContextFor(scaffold.Model, result.RAMGB, result.GPU)
			contextModel := scaffold.ContextModel(numCtx)
			contextModelLabel := "will be created on launch"
			if ollamaModelInstalled(result.Ollama.Models, contextModel) {
				contextModelLabel = "present"
			}
			out := cmd.OutOrStdout()
			fmt.Fprintln(out, "Odin start")
			fmt.Fprintln(out)
			printWarnings(out, scaffold.Warnings)
			printModelOverrides(out, opencodeplugin.Sources(cwd))
			fmt.Fprintln(out, "Planned actions:")
			fmt.Fprintf(out, "- Load global config: %s\n", fileStatusLabel(result.GlobalConfig.Path, result.GlobalConfig.Exists))
			fmt.Fprintf(out, "- Load project config: %s\n", fileStatusLabel(result.ProjectConfig.Path, result.ProjectConfig.Exists))
			fmt.Fprintf(out, "- Check Ollama API: %s\n", ollamaAPIStatusLine(result.Ollama))
			if scaffold.SupportsMemory() {
				fmt.Fprintf(out, "- Check MemPalace: %s\n", installedLabel(result.Tool("mempalace").Installed))
			}
			fmt.Fprintf(out, "- Check OpenCode: %s\n", installedLabel(opencodeTool.Installed))
			fmt.Fprintf(out, "- Check generated OpenCode config: %s\n", fileStatusLabel(result.OpenCodeGeneratedConfig.Path, result.OpenCodeGeneratedConfig.Exists))
			fmt.Fprintf(out, "- Context model: %s (num_ctx %d, %s)\n", contextModel, numCtx, contextModelLabel)
			fmt.Fprintf(out, "- Planned launch command: %s\n", opencodeplugin.LaunchCommand(opencodeTool.Path))
			fmt.Fprintln(out)
			printStartSummary(out, cwd, scaffold)
			fmt.Fprintln(out)

			if !result.GlobalConfig.Exists {
				fmt.Fprintf(out, "Note: there is no ~/.odin/config.toml, so Odin uses its default model %s. Run `odin setup` to pick one for this machine.\n", scaffold.Model)
			}
			if scaffold.SupportsMemory() && !result.Tool("mempalace").Installed {
				fmt.Fprintln(out, "Note: MemPalace is configured as the memory provider but is not installed.")
			}
			if warning := result.GPU.Warning(); warning != "" {
				fmt.Fprintf(out, "Warning: %s\n", warning)
			}

			memoryStatus, err := mempalaceplugin.ResolveProjectStatus(cwd)
			if err != nil {
				return err
			}
			state, err := opencodeplugin.GeneratedConfigState(cwd, opencodeplugin.GenerateOptions{Context: numCtx, WithMemory: memoryStatus.OpenCodeMCPConfigured})
			if err != nil {
				return err
			}
			providerModel := scaffold.ProviderModel(numCtx)
			problems := startProblems(result, scaffold, state, opencodeplugin.GeneratedConfigUses(cwd, providerModel), providerModel)
			if len(problems) > 0 {
				fmt.Fprintln(out, "Problems to fix, in order:")
				for _, problem := range problems {
					fmt.Fprintf(out, "- %s\n", problem)
				}
				return errors.New("cannot launch OpenCode: fix the problems listed above")
			}
			if state == opencodeplugin.ConfigEdited {
				fmt.Fprintf(out, "Warning: %s was edited by hand; Odin launches it as it is.\n", displayPath(scaffold.ConfigPath))
			}

			if !execRequested {
				fmt.Fprintln(out, "Everything is ready. Run `odin start --exec` to launch OpenCode.")
				return nil
			}

			// Recreated on every launch so its parameters follow the catalog; no weights are copied.
			verb := "Updating"
			if !ollamaModelInstalled(result.Ollama.Models, contextModel) {
				verb = "Creating"
			}
			sampling := models.SamplingFor(scaffold.Model)
			fmt.Fprintf(out, "%s Ollama model %s (%s with num_ctx %d%s).\n", verb, contextModel, scaffold.Model, numCtx, samplingLabel(sampling))
			if err := ollamaplugin.CreateContextModel(cmd.Context(), result.Ollama.BaseURL, scaffold.Model, numCtx, sampling.OllamaParameters()); err != nil {
				return fmt.Errorf("create Ollama model %s: %w", contextModel, err)
			}

			fmt.Fprintln(out)
			fmt.Fprintln(out, "Launching OpenCode now.")
			return opencodeplugin.Launch(cmd.Context(), opencodeplugin.LaunchOptions{
				BinaryPath: opencodeTool.Path,
				WorkingDir: cwd,
				ConfigPath: opencodeplugin.RelativeConfigPath(),
				Stdin:      os.Stdin,
				Stdout:     os.Stdout,
				Stderr:     os.Stderr,
			})
		},
	}

	cmd.Flags().BoolVar(&execRequested, "exec", false, "Launch OpenCode after validation")
	cmd.Flags().BoolVar(&execRequested, "run", false, "Alias for --exec")
	return cmd
}

// startProblems lists what stops OpenCode from launching, in the order to fix it. usesModel says whether
// the generated config still points at providerModel, which decides if a hand-edited one can launch.
func startProblems(result doctor.Result, scaffold opencodeplugin.ProjectScaffold, state opencodeplugin.ConfigState, usesModel bool, providerModel string) []string {
	var problems []string
	if !result.ProjectConfig.Exists {
		problems = append(problems, "Project config is missing. Run `odin init` in this repository.")
	}
	if !result.Ollama.APIAvailable {
		problems = append(problems, fmt.Sprintf("Ollama is not responding at %s. Start it with `ollama serve` or your service manager; `odin setup --dry-run` shows how to install it.", result.Ollama.BaseURL))
	} else if !ollamaModelInstalled(result.Ollama.Models, scaffold.Model) {
		problems = append(problems, fmt.Sprintf("Model %s is not installed. Run `odin model pull %s`.", scaffold.Model, scaffold.Model))
	}
	opencodeTool := result.Tool("opencode")
	if !opencodeTool.Installed {
		problems = append(problems, "OpenCode is not installed. `odin setup --dry-run` shows how to install it.")
	} else if !opencodeplugin.Working(opencodeTool) {
		problems = append(problems, fmt.Sprintf("OpenCode at %s cannot be used: %s", opencodeTool.Path, opencodeTool.Details))
	}
	switch {
	case state == opencodeplugin.ConfigEdited && usesModel, state == opencodeplugin.ConfigUpToDate:
	case state == opencodeplugin.ConfigEdited:
		problems = append(problems, fmt.Sprintf("%s was edited by hand and no longer uses %s. Fix it, or run `odin opencode generate --force`.", displayPath(scaffold.ConfigPath), providerModel))
	default:
		problems = append(problems, configStateHint(state))
	}
	return problems
}

func printStartSummary(writer io.Writer, cwd string, scaffold opencodeplugin.ProjectScaffold) {
	projectName := filepath.Base(cwd)
	fmt.Fprintf(writer, "Project: %s\n", projectName)
	fmt.Fprintf(writer, "Companion: %s\n", companions.DisplayName(scaffold.Companion))
	fmt.Fprintf(writer, "OpenCode agents: %s\n", agentSummary(scaffold.Companion))
	fmt.Fprintf(writer, "Model: %s\n", scaffold.Model)
	fmt.Fprintf(writer, "Runtime: %s\n", displayRuntimeName(scaffold.RuntimeProvider))
	fmt.Fprintf(writer, "OpenCode config: %s\n", displayPath(scaffold.ConfigPath))
}

func samplingLabel(sampling *models.Sampling) string {
	if sampling == nil {
		return ""
	}
	return fmt.Sprintf(", temperature %g, top_p %g, top_k %d, presence_penalty %g", sampling.Temperature, sampling.TopP, sampling.TopK, sampling.PresencePenalty)
}

func ollamaModelInstalled(models []ollamaplugin.Model, name string) bool {
	for _, model := range models {
		// Ollama lists untagged names with an explicit :latest tag.
		if model.Name == name || model.Name == name+":latest" {
			return true
		}
	}

	return false
}

func displayRuntimeName(provider string) string {
	if provider == "" {
		return "unknown"
	}

	return strings.ToUpper(provider[:1]) + provider[1:]
}
