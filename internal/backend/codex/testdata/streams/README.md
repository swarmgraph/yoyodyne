# Recorded Codex streams

What `codex exec --json` wrote to standard output on real invocations, recorded
so the parser in `../../parser.go` is tested against what the CLI actually says
rather than against anybody's account of it. Each file is one invocation's
standard output, one event per line. None was written by hand, and each is
unedited except where its entry below names a redaction.

Each directory is named for the `codex --version` that wrote the streams in it.

## codex-cli-0.159.2

Recorded on 2026-10-01 by the developer run for yoyodyne-ifd.435.7 from
`/Applications/ChatGPT.app/Contents/Resources/codex-cli/bin/codex` (SHA-256
`50ab38ba21d0d9f8346f32f41848382f15b556190f3c7a07e885a4fb73e379c8`, the same
wrapper `../cli-help` was recorded from), which runs the `aarch64-apple-darwin`
binary at `../CodexCLI.app/Contents/MacOS/codex` (SHA-256
`50ac633af64851511f9bbc71032cdae7f1ba20b3234c189687d61ba846c354c5`).

- `no-provider-reached.jsonl` is
  `echo hi | codex exec --sandbox read-only --json --skip-git-repo-check -`, run
  with `CODEX_HOME` set to an empty directory, inside a sandbox whose network
  proxy refused every connection to `api.openai.com` and `chatgpt.com`. **It never
  reached the provider**, so it carries no reply, no usage, and no terminal: the
  CLI was still waiting for the network when the recording was stopped after
  twelve lines. What it does show is genuine — the CLI writes bare events with
  no `msg` envelope, names them `thread.started`, `turn.started`, and
  `item.completed`, carries the session as `thread_id`, and reports each
  reconnect attempt as a top-level `error` event that does not end the turn.
  Nothing in it was secret: the thread id is the throwaway session this
  invocation started, and no credential was loaded.

- `reply-and-turn-completed.jsonl` is
  `echo "Reply with the single word: ready" | codex exec --sandbox read-only --json --skip-git-repo-check -`,
  run on 2026-10-01 by the operator's assistant outside any sandbox, against the
  same `codex-cli 0.159.2` wrapper, with the operator's own `CODEX_HOME` signed in
  through ChatGPT. **It reached the provider and completed.** It shows the reply
  as an `item.completed` whose item is `{"type":"agent_message","text":"ready"}`,
  and the turn ending in `turn.completed`, which carries no text and carries the
  turn's `usage`: `input_tokens`, `cached_input_tokens`,
  `cache_write_input_tokens`, `output_tokens`, and `reasoning_output_tokens`. Two
  `item.completed` events of item type `error` arrive before `turn.started`, and
  are warnings rather than failures: the CLI was ignoring two settings in the
  operator's `config.toml`, and the turn went on to complete. **One redaction:**
  the warning named the configuration file by its absolute path under the
  operator's home directory, and that home directory is written here as `~`
  (`~/.codex/config.toml`); nothing else was changed. The thread id is the
  throwaway session the invocation started, and no credential appears. The CLI's
  stderr on that run held only MCP transport errors for a local server that was
  not running, and is not recorded.

## codex-cli-0.180.0-alpha.5.1

Recorded on 2026-12-25 by the developer run for the harness capturing Codex
evidence itself (yoyodyne-ifd.435.30), from the same
`/Applications/ChatGPT.app/Contents/Resources/codex-cli/bin/codex` wrapper
(SHA-256 unchanged), which now answers `codex-cli 0.180.0-alpha.5.1`. Both
streams are one session: a first turn and a turn that resumed it.

The model was a stand-in served on 127.0.0.1 by a small program the run wrote
in its own scratch folder, so **no provider was reached and nothing was spent**.
The CLI was given it as its model provider with `--config`, as the native
resume test in `../../native_resume_test.go` does, with `code_mode` turned off,
`CODEX_HOME` set to an empty folder, and `--sandbox danger-full-access` because
the developer run's own sandbox refuses the CLI's sandbox (its commands still
ran inside the run's sandbox). For each turn the stand-in's first response
asked for `ls` through the shell tool the CLI offered, and its second, after the
command's result, replied `done`; every response reported 100 input tokens (40
cached), 10 output tokens and 3 reasoning tokens. What the CLI wrote of the
command, the reply, and the usage is its own.

- `command-and-reply.jsonl` is
  `echo "Run ls in this directory, then reply with the word: done" | codex exec … --json --skip-git-repo-check -m gpt-6.1-sol -`,
  run in a folder holding one file, `notes.txt`. The command is an
  `item.started` of item type `command_execution` with `status`
  `in_progress`, `aggregated_output` empty and `exit_code` null, then an
  `item.completed` under the same item id with the output, `exit_code` 0 and
  `status` `completed`. The command is the shell's own line, `/bin/zsh -lc ls`,
  a string rather than a list. The turn's usage is its two responses added up.
- `resumed-command-and-reply.jsonl` is the same session resumed with
  `codex exec … resume <session> -` and `--config 'approval_policy="never"'`,
  for a second turn of the same two responses. It starts with the same
  `thread.started`, numbers its items from `item_0` again, and its
  `turn.completed` reports 400 input tokens, twice the first turn's: **a resumed
  turn's usage is the session's running total**, which the harness's own
  provider sessions show as well (`../sessions/README.md`).

Nothing in either was redacted: the session is the throwaway one this
recording started, no login was loaded, and no path but the shell's appears.
The CLI's stderr held a warning about approvals on the first turn and the
sandbox's refusals of its own background connections to `chatgpt.com` and
`api.github.com`, and is not recorded.

## What is still missing

- **A failed turn.** The `codex-cli 0.159.2` binary names a `turn.failed` event,
  and the parser reads it as the turn's failed ending with the `message` of its
  `error` object as its prose, which is the shape the provider's exec protocol
  gives it. No stream here shows one, so that shape is not yet evidence; a
  turn refused for a usage limit or a bad model would be.
- **Patch and tool items.** The shell command recorded under
  `codex-cli-0.180.0-alpha.5.1` is the only tool item recorded here. A file edit
  (`file_change`), an MCP call (`mcp_tool_call`), a web search, and a task list
  are read by the names, fields, and statuses the codex-cli 0.164.0 executable
  declares for them (`../../parser.go`), and no recording yet confirms them. An
  item of any other type is named as unrecognized and otherwise recorded and
  carried past, which matters to the turn's outcome only if the stream then
  ends with no terminal, and it is reported as tool use the harness could not
  see (`internal/tooluse`). A command recorded against the real provider, rather
  than a stand-in model, is not here either: the harness keeps only the type of
  each item its Codex invocations' streams carried, never the line, so none of
  its own runs could be saved as a stream.
