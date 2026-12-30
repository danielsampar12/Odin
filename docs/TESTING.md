# Testing Odin on a fresh machine

This is the script for the open milestone in [ROADMAP.md](ROADMAP.md): three people who did not build Odin, at least one on macOS (Apple Silicon) and one on Linux, each reach a successful edit through `odin start --exec` within 45 minutes, using only the README.

## The run

1. Start a timer. Follow the [README](../README.md) from Requirements to Quickstart, without help from anyone. Note the time when the model download starts and ends, so a slow connection can be told apart from a slow setup.
2. Use a small Git repository you can throw away, with at least one passing test.
3. In OpenCode, ask for one small change, for example: "Add a function that turns a title into a URL slug, with a test, and run the tests."
4. Stop the timer when OpenCode has edited the files and the tests pass, or at 45 minutes.

It passes if OpenCode changed files itself, the tests pass, you needed nothing beyond the README, and OpenCode showed a local model whose name ends in `-ctx16k`, `-ctx32k` or `-ctx64k`.

## Extra checks on macOS

Odin's CI runs its tests on macOS, but no one has yet run the full flow there with a real model.

- [ ] The release binary runs. If macOS blocked it, did the README's `xattr` line fix it?
- [ ] `odin doctor` shows your RAM and "Apple Silicon GPU detected", including in a terminal running under Rosetta.
- [ ] `odin model recommend` matches the README's table for your memory.
- [ ] `odin setup` creates `~/.odin/config.toml` and pulls the model once Ollama is running.
- [ ] While OpenCode answers, `ollama ps` shows the `-ctx` model at `100% GPU`. If not, copy the line.

## What to report

Open an [issue](https://github.com/danielsampar12/Odin/issues) with the output of `odin version` and `odin doctor` (it includes your username in paths; edit it if you mind), and answer:

1. Did you get a working edit, and how long did it take, with and without the model download?
2. Where did you get stuck or have to guess, and what did the README or Odin say there?
3. Did any command fail without telling you what to do next?
4. Did Odin create anything the README does not list?
5. Would you run `odin start --exec` again, or copy the generated config and drop Odin? Why?

If you use Odin again on another day without being asked to, say so: that is the result that matters most.
