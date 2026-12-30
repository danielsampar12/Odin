package opencode

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/danielsampar12/odin/internal/plugins"
	"github.com/danielsampar12/odin/internal/system"
)

const (
	checkFailed = "version check failed:"

	// install1x names the package routes that still give OpenCode 1.x; the install script and the commands on
	// opencode.ai now give 2.x.
	install1x = "`npm install -g opencode-ai` or `brew install anomalyco/tap/opencode`"
)

func Detect() plugins.Status {
	status := system.DetectCommand("opencode")
	result := plugins.Status{
		Name:      "OpenCode",
		Command:   "opencode",
		Installed: status.Installed,
		Path:      status.Path,
	}

	if !status.Installed {
		return result
	}

	// Usually under a second, but a cold start of the 200 MB binary on a busy machine has taken over two.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	output, err := system.RunCommand(ctx, "", "opencode", "--version")
	if ctx.Err() != nil {
		err = errors.New("no answer within 10 seconds")
	}
	result.Details = versionDetails(output, err)
	return result
}

// versionDetails is the output of `opencode --version`, or checkFailed and what to do about it. Only 1.x
// passes: 2.x starts sessions in a background service that does not read Odin's OPENCODE_CONFIG (seen in its
// 2.7.0 source), so it would use a hosted model instead of the local one.
func versionDetails(output string, err error) string {
	if err != nil {
		if output == "" {
			output = err.Error()
		}
		return fmt.Sprintf("%s %s. Run `opencode --version`: if it works, run this command again; if not, reinstall OpenCode 1.x with %s.", checkFailed, output, install1x)
	}

	version := "" // the last word, because a name can come first
	if words := strings.Fields(output); len(words) > 0 {
		version = strings.TrimPrefix(words[len(words)-1], "v")
	}
	if !strings.HasPrefix(version, "1.") {
		return fmt.Sprintf("%s it reports version %q, but Odin needs OpenCode 1.x. Uninstall this one first, because both use the `opencode` command, then run %s.", checkFailed, version, install1x)
	}
	return output
}

// Working reports whether OpenCode is installed and Odin can launch it.
func Working(status plugins.Status) bool {
	return status.Installed && !strings.HasPrefix(status.Details, checkFailed)
}
