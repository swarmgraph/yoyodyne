# Samples of the harness's own Codex records

Samples taken from the records the harness already keeps of its own Codex
invocations, so the tests in `../../evidence_test.go` can check how Codex
reports usage and usage limits against what it really wrote. There are three
sources:

- **Codex's session record** of a session the harness started, the
  `rollout-…-<session id>.jsonl.zst` file Codex writes under the `sessions`
  folder of the home the invocation ran in. That folder is the account's own,
  linked into the home the harness makes for it.
- **The harness's event log** for the conversation or run that made the
  invocations, under `products/<id>/conversations/` or `products/<id>/runs/` in
  the harness's state folder.
- **The harness's spend log**, `products/<id>/spend.jsonl` in the same folder.

Nothing here was written by hand. Each line is the source's own line reduced to
a fixed list of fields by `sessionEvidence`, `eventEvidence` or `spendEvidence`
in `../../evidence_test.go`. A field that is not on the list never reaches a
sample, so prompts, replies, reasoning, command lines, paths, the account and
user identifiers in Codex's `session_meta`, the account alias, and anything to
do with signing in are all left out. Whole lines of any other kind are dropped.
`TestEachReductionDropsSecretsAndAccountIdentifiers` shows each reduction
dropping a token, an account and user identifier, an email address, a home
path, a prompt and encrypted reasoning. `TestNoSavedCodexRecordingCarriesASecretOrAnAccountIdentifier`
checks every sample here and every recorded stream in `../streams` for the
shapes of those things, and checks that the harness's own redaction would change
nothing in them.

Each directory is named for the `cli_version` the session record names.

To take a sample again, decompress the session record (`zstdcat`) and run the
recording test with the source and what to keep:

```sh
YOYODYNE_CODEX_EVIDENCE_KIND=session \
YOYODYNE_CODEX_EVIDENCE_IN=/path/to/rollout.jsonl \
YOYODYNE_CODEX_EVIDENCE_OUT="$PWD/internal/backend/codex/testdata/sessions/<version>/<name>.session.jsonl" \
go test -trimpath ./internal/backend/codex -run '^TestRecordCodexEvidence$' -count=1
```

`events` and `spend` take `YOYODYNE_CODEX_EVIDENCE_MATCH` as well: the session
ids, or for `spend` the work items, whose lines are kept, separated by commas.

## codex-cli-0.163.0-alpha.10.2: a first turn and two resumed turns

One session of the technical-health program manager, `01a1904f-5501-7100-b3b3-3ab360c57e98`,
on `gpt-6-astra` at high effort, on October 30, 2026 between 21:54 and 21:55
PDT. The harness made it as three `codex exec` processes: a first turn and two
that resumed the same session. Sampled on December 25, 2026 by the developer run
for the harness capturing Codex evidence itself (yoyodyne-ifd.435.30).

- `first-and-resumed-turns.session.jsonl`: Codex's session record. Each
  `token_count` line carries both `total_token_usage`, the session's running
  total, and `last_token_usage`, that turn's own amount, with the model's context
  window. Beside each is the usage-limit reading, `rate_limits`: `limit_id`
  `codex`, a `primary` window of `window_minutes` 10080 (one week) at
  `used_percent` 11, resetting at `resets_at` 1793803253 in Unix seconds
  (November 4, 2026 at 06:40 PST), no `secondary` window, and the plan's type.
  The amount of credit left is not kept. This is the weekly reading that showing
  the Codex weekly usage window (yoyodyne-ifd.435.25) is built from
  (`TestTheSessionRecordKeepsTheWeeklyUsageLimitReading`).
- `first-and-resumed-turns.events.jsonl`: the harness's event log for the same
  three invocations, each `run.started` and `run.completed`, with the usage each
  process's stream ended on (`provider_usage`, as `turn.completed` carried it)
  and the harness's renaming of it (`usage`).
- `first-and-resumed-turns.spend.jsonl`: the three spend-log lines for those
  invocations.

**What they show about a resumed turn.** Every resumed turn's stream ended on
the session's running total, never on the turn's own amount: the second turn's
`turn.completed` reported 183,742 input tokens, which is the session record's
`total_token_usage`, while its `last_token_usage` was 110,042. The total moves by
exactly the turn's own amount each time, and the spend log recorded each turn's
own amount, with cached input and reasoning taken out
(`TestAResumedCodexTurnReportsTheSessionsRunningTotal`).

## codex-cli-0.159.2: the spend sample

The work item yoyodyne-ifd.437.25 was worked by a developer run on each
provider: on Claude Code (`opus`) on September 29, 2026, and on Codex
(`gpt-6.1-sol` at `xhigh` effort) on October 2, 2026 at 19:04 PDT. This is the
sample the Codex spend investigation (yoyodyne-fa8) asked for.

- `spend-sample.session.jsonl`: Codex's session record of the Codex developer
  invocation, session `01a0ff81-8460-7712-baa9-357d8d9426f3`: the CLI version,
  the turn's model and effort, the context window (258,400 tokens), and the
  usage count after each of its nine requests to the provider, both as a running
  total and as that request's own amount. The session record shows no
  compaction.
- `spend-sample.spend.jsonl`: the harness's spend-log lines for both runs, the
  developer and reviewer invocations on each provider. These lines were written
  before the spend log recorded token counts (from October 26, 2026), so they
  carry the model, effort, session and cost only. The Claude Code run's cost is
  the provider's own figure; Codex reported none.

Claude Code's own session log is not sampled here.
