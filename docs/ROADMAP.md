# Odin v2 Roadmap

Updated 2026-12-30. Every stage that was not deferred is built; what is left before calling Odin finished is the milestone below, which needs people.

**Next milestone (still open): Odin works for someone who isn't its creator.** Three people on fresh machines (at least one macOS and one Linux) reach a successful, tool-using OpenCode edit through `odin start --exec`, using only the README, within 45 minutes and without help. [TESTING.md](TESTING.md) is the script for a tester.

## Done

- Go CLI with `doctor`, `setup`, `init`, `start`, `model list/recommend/pull`, `opencode status/generate` and `memory status/doctor`.
- **Stage 0, core loop proven** on an RTX 5070 (12 GB): `qwen3.5:9b-q4_K_M` at a 16k–32k context completed the OpenCode test task in 2 of 3 runs. qwen2.5-coder emitted tool calls as plain text (0 of 6), and Ollama's default 4096-token context truncated OpenCode's ~10k-token prompt. Equally tuned, llama.cpp was within ~4% of Ollama, so Odin keeps Ollama.
- Catalog-based model recommendations that fit models to memory at the needed context ([MODEL_CATALOG.md](MODEL_CATALOG.md)).
- OpenCode runs at a 16k, 32k or 64k context through a derived Ollama model; `.odin/rules.md` is loaded; `~/.claude/CLAUDE.md` no longer leaks into sessions.
- `odin start --exec` exits non-zero when it cannot launch.
- `odin setup` shows the OpenCode install command instead of running it.
- Memory is off by default; MemPalace is opt-in.
- `odin doctor` warns about the Odin v1 `odin()` shell function.
- Accurate README with install, upgrade, uninstall and a list of files Odin creates; v1 docs moved to `legacy/README.md`.
- `odin opencode generate` exits non-zero when it refuses to overwrite a file.
- First-run smoke test (`scripts/smoke-test.sh`): the full CLI flow in an empty HOME without Ollama or OpenCode.
- CI (GitHub Actions): gofmt, `go vet`, `go test` and the smoke test on pull requests and on pushes to `main`.
- `v2` merged into `main` (PR #4); `main`'s v1 temperature fix is ported into `legacy/setup.sh`, and legacy is frozen.
- Release workflow: pushing a `v*` tag builds Linux and macOS binaries (amd64, arm64) with checksums and publishes a GitHub release.
- **v0.2.0 released** (2026-10-28): https://github.com/danielsampar12/Odin/releases/tag/v0.2.0
- **v0.3.0 released** (2026-11-04): https://github.com/danielsampar12/Odin/releases/tag/v0.3.0
- **v0.3.1 released** (2026-11-04): `go install` builds report the right version. https://github.com/danielsampar12/Odin/releases/tag/v0.3.1

## Stage 1: reliable foundation (done)

Its items are in the list above.

## First-run fixes (done, unreleased)

Three AI testers in cloud sessions rehearsed the README on 2026-11-04. That cannot count for the milestone: there was no Mac, no GPU and no person. Their network blocked Ollama's servers, so two stopped before installing anything and one stopped at the model download. That one found seven problems, all fixed:

- [x] `odin doctor` points to `odin setup --dry-run`, which prints the install commands; the README says to install Ollama and OpenCode first.
- [x] The README has the checksum command and covers `~/.local/bin` missing from `PATH`.
- [x] Odin mentions `ollama serve` for machines without a systemd service.
- [x] `odin setup` no longer describes its real run as a dry run.
- [x] The home directory is no longer mistaken for a project, whose config would be the global one. `odin companion list` there used to advise deleting the model from the global config.
- [x] `odin model recommend` says that Odin sets the context, and hides a fallback equal to the recommendation.
- [x] `odin start` lists every problem with its fix and exits non-zero, with or without `--exec`.

Found while fixing those:

- [x] When `nvidia-smi` fails (for example after a driver update without a reboot), Odin says so in `doctor`, `setup`, `start` and `model recommend`. A first `odin setup --yes` stops instead of downloading a CPU model onto a GPU machine.
- [x] Model downloads show progress and have no time limit. They used to fail after 30 minutes, too short for a 24 GB model below about 107 Mbit/s.
- [x] `odin setup` exits non-zero when the model download fails.
- [x] CI also runs on macOS.
- [x] **Odin accepts only OpenCode 1.x.** opencode.ai now installs 2.x under the same command name, and Odin used to call that ready. `doctor`, `setup` and `start` now stop on it, and the README and the setup plan give commands that install 1.x.
- [x] No documented command starts OpenCode without Odin's environment. The README suggested plain `opencode run`, which skips Odin's config: a test sent the prompt to a hosted model.
- [x] `odin setup` pulls the model the global config names, not the recommended one, and says how to switch when they differ. Before, re-running it after a GPU fix downloaded a model that `odin start` never used.
- [x] A slow `opencode --version` (over 2 seconds) no longer blocks `odin start`; the limit is 10 seconds.
- [x] The setup plan has install commands for macOS too, and every README block can be pasted into zsh.

## Stage 2: repeatable project workflow (done)

- [x] `odin init` creates `AGENTS.md` only with `--agents-md`.
- [x] Config ownership: `.odin/config.toml` holds shared intent (companion, memory); the model and Ollama URL come only from `~/.odin/config.toml`, and stale project keys are ignored with a warning. `.odin/generated/` is machine-local; Odin prints the `.gitignore` line but never edits the file.
- [x] Drift: the generated config's header holds a content hash; `odin opencode status` reports up to date, out of date or edited by hand, and `generate` refuses to overwrite hand edits without `--force`.
- [x] Provenance: `odin opencode status` lists the OpenCode configs in OpenCode's merge order (global, `OPENCODE_CONFIG`, project `opencode.json[c]`, `.opencode/`, `OPENCODE_CONFIG_CONTENT`; verified with `opencode debug config` on 1.19.4), the instruction files, and warns when a later config overrides the model.
- [x] TOML library (BurntSushi/toml) instead of the hand-written parser; invalid TOML now fails with the file name.
- [x] Launches also set `OPENCODE_DISABLE_EXTERNAL_SKILLS=1`: OpenCode otherwise lists every skill under `~/.claude/skills` and `~/.agents/skills` (~14k characters on the test machine) in each session's prompt.
- [x] `odin model pull` and `odin model list` exit non-zero when Ollama is unreachable or a pull fails; pulling an installed model is a no-op.

## Stage 3: companions as OpenCode agents (done, ahead of the milestone)

The plan put Stage 3 after the three-tester milestone; the maintainer chose to build it first. The milestone stays open.

- [x] Baldur (default) and Tyr (reviewer) are OpenCode primary agents in the generated config, with prompts from `roles/*.md` embedded in the binary; `[companion] default` sets OpenCode's `default_agent`.
- [x] Tyr cannot edit or write files, run shell commands, fetch URLs or start subagents; it reads through OpenCode's read, grep and glob tools. (An allowlist such as `git log*` or `ls*` still lets a shell write files.) No companion may start subagents (no orchestration).
- [x] `odin companion list` and `odin companion show <name>`.
- [x] Hephaestus, Freya, Thor and Loki are dropped from Odin v2 until they have agent definitions; a config that names one falls back to Baldur with a warning.
- [x] `roles/baldur.md` is rewritten for agent work, because an agent prompt replaces OpenCode's built-in prompt. Odin v1 (`legacy/`) reads the same file.

## Benchmark and tuning (done)

- [x] `scripts/bench.sh`: medium Exercism Go exercises, 4 dev and 8 held-out, each in a fresh repo through `odin init`, `odin opencode generate` and one `opencode run`, with telemetry guardrails (`scripts/telemetry.sh`), code-quality checks (`scripts/bench-quality.sh`) and the Tyr no-changes check (`scripts/tyr-check.sh`).
- [x] Held-out pass@1 for qwen3.5:9b went from 17% (v0.2.0, 32k) to 71% and then 62.5% on a rerun, at a median under 2 minutes: Baldur at 64k, Qwen's coding sampling, thinking off (with a `think` variant to turn it back on) and a smaller output limit. Every iteration is in [MODEL_CATALOG.md](MODEL_CATALOG.md).

## Open risks

- Thinking off is the 9b default; the `think` variant is unbenchmarked, and one held-out run claimed passing tests that hung.
- An agent's own runaway `go test` can drain host RAM (seen once: 0.7 GiB free, 15 GiB of swap); OpenCode puts no memory limit on shell commands.
- The benchmark's dev set barely separates configurations, and the shipped config was the best of several held-out results, so its score is optimistic: F2 and F7 both reran at 15/24, and F7's edge over F2 is speed, not score. F7's rounds ran on a newer kernel than the rest.
- qwen3.6:35b-a3b solved every dev task on a 12 GB GPU but spilled to RAM and grew swap by 6 GiB next to a desktop on 32 GB. The CPU-only pick for 32 GB machines, qwen3.5:35b-a3b, is the same size and may swap the same way (unmeasured).
- The GPU driver (595.99.02) crashed once during the benchmark (Xid 62) and needed a reboot; until then Ollama silently ran the model on CPU. Odin now warns when `nvidia-smi` fails, but cannot tell whether Ollama itself fell back to the CPU; `ollama ps` shows it.
- **OpenCode 2.x is what upstream installs now, and Odin refuses it; 1.x only gets triage.** Supporting 2.x is the next thing to build. It runs sessions in a background service that looks for a relative `OPENCODE_CONFIG` in the home directory and, once running, ignores the variable (read in the 2.7.0 source, not run; [upstream issue](https://github.com/anomalyco/opencode/issues/70374)). Odin needs another way to hand over its config, and must prove that a session stays on the local model.
- Model picks for 24 GB GPUs, Apple Silicon and CPU-only machines are unmeasured.
- macOS: only the unit and smoke tests cover it; nobody has run the full flow there.

## Deferred

The plan leaves these out until testers ask for them. Project continuity (memory) also waits for MemPalace to pass a check of its install path, MCP command and recall.

- MemPalace / MCP memory integration beyond the current opt-in.
- Shared team workflows and onboarding.
- Shell prompt integration (Powerlevel10k, Starship).

## Non-goals

- Building an agent loop, a model runtime, a vector database, a RAG stack or a prompt engine.
