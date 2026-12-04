# Recorded answers to the launch-settings check

What Claude Code said when the check in `../../settingscheck.go` asked it, over
the control protocol of `--input-format stream-json`, which settings it applied
(`get_settings`), which hooks it will run (`get_hooks_listing`), and whether its
sandbox is running (`get_sandbox_dialog`). Each file is the CLI's standard
output, unedited, one answer per line. Neither was written by hand.

- `claude-2.1.286-accepted.jsonl` is the answer to the developer's settings as
  the adapter passes them: the sandbox, the `yoyo goals guard` hook,
  `autoMemoryEnabled`, `disableClaudeAiConnectors`, and one `claudeMdExcludes`
  pattern. The tests replace the merged settings in the first answer with the
  settings they launched with, because the excluded patterns depend on the
  directory a test runs in.
- `claude-2.1.286-dropped.jsonl` is the answer to the same settings with
  `autoMemoryEnabled` given as the string `"no"`. The CLI rejected that one key,
  ignored the whole payload, and started anyway: no merged settings, no hooks,
  and the sandbox off with a fallback to running commands unconfined.

- `claude-2.1.286-subagents.jsonl` is the answer to the launch a developer run
  with sub-agents makes, as `../../subagentcheck.go` asks it: `initialize`,
  `get_settings` and `get_hooks_listing`, with the run's sub-agent defined on
  `sonnet` under `--agents` and the sub-agent environment set. It was recorded
  on 2026-10-22 by the developer run for yoyodyne-23o from the same build, in the
  same way, with the sub-agent hook's command given as `exit 0`; the tests put
  the real hook command in its place. It is trimmed to what the check reads: the
  `initialize` answer keeps only its list of loaded sub-agents (the rest named
  the machine's account and session), the settings answer keeps only its
  rejected files, which were none, because the tests supply the merged settings
  as the other recordings' tests do, and the hooks answer drops the catalogue of
  every hook event.

- `claude-2.1.332-reading-guard.jsonl` is the answer to the check
  `../../readingcheck.go` makes before a reviewer or an architect reading its
  checkout starts: `initialize` and `get_hooks_listing`, asked with a reading
  session's flags and its `yoyo reads guard` hook. The CLI lists the hook as one
  it will run. `claude-2.1.332-reading-guard-safe-mode.jsonl` is the same with
  `--safe-mode` added: the hook is still listed, marked `"disabled":true`. Both
  were recorded on 2026-12-03 by the developer run for yoyodyne-fg96 from
  `2.1.332 (Claude Code)` at `~/.local/bin/claude`, with a fresh, empty
  `CLAUDE_CONFIG_DIR`, no network, and the hook's command given as
  `yoyo reads guard /checkout || exit 2`; the tests put the real hook command in
  its place. They are trimmed to what the check reads: the `initialize` answer
  keeps only `claude_code_version`, and the hooks answer drops the catalogue of
  every hook event.

**Where the 2.1.286 files came from.** `2.1.286 (Claude Code)` (`claude --version`), the
Homebrew cask build at `/opt/homebrew/Caskroom/claude-code@latest/2.1.286/claude`,
recorded on 2026-10-09 by the developer run for yoyodyne-ifd.435.24. The CLI ran
with a fresh, empty `CLAUDE_CONFIG_DIR` and no login, in an empty directory, with
`--no-session-persistence`; no prompt was sent and no provider call was made.

**Replacing them.** Launch the CLI the way `settingsCheckArgs` does, write the
three control requests to its standard input and close it, and overwrite the
files with what it prints; then update the version, path, and date above.
