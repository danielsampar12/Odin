package config

import (
	"os"
	"path/filepath"
)

func HomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

func GlobalDir() string {
	home := HomeDir()
	if home == "" {
		return ".odin"
	}
	return filepath.Join(home, ".odin")
}

func GlobalConfigPath() string {
	return filepath.Join(GlobalDir(), "config.toml")
}

// IsHome reports whether dir is the home directory, whose .odin holds the global config: a project there
// would read the global config as its own.
func IsHome(dir string) bool {
	home, err := os.Stat(HomeDir())
	if err != nil {
		return false
	}
	info, err := os.Stat(dir)
	return err == nil && os.SameFile(home, info)
}

func ProjectDir(cwd string) string {
	return filepath.Join(cwd, ".odin")
}

func ProjectGeneratedDir(cwd string) string {
	return filepath.Join(ProjectDir(cwd), "generated")
}

func ProjectConfigPath(cwd string) string {
	return filepath.Join(ProjectDir(cwd), "config.toml")
}

func ProjectGeneratedOpenCodeConfigPath(cwd string) string {
	return filepath.Join(ProjectGeneratedDir(cwd), "opencode.jsonc")
}

func ProjectRulesPath(cwd string) string {
	return filepath.Join(ProjectDir(cwd), "rules.md")
}

func ProjectAgentsPath(cwd string) string {
	return filepath.Join(cwd, "AGENTS.md")
}
