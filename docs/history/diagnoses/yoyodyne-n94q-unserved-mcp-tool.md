# yoyodyne-n94q: the "yoyodyne" MCP tool the architect asked for was never served

Twice the architect's conversation (chat-a06587022b9caf04cbbb20d8f6fe8c13) asked
for a tool named `mcp__yoyodyne__noop`, and each time the harness filed a
critical report saying an MCP server had reached a session launched with none
and that somebody had to find how it got there: at 20:46 PST on December 5,
2026 (session c95e4fd6-6746-470f-9c01-b3c3438be2a4) and at 22:34 PST on
December 22, 2026 (session 8312dd85-e0e8-4ec8-aa95-ccacdf929302). The work to
find where the server came from and stop it (yoyodyne-n94q) found that no such
server existed. The model asked for a tool by a name it made up. All times are
PST.

## The records it rests on

- Claude Code's own transcripts of both sessions, under
  `~/.claude/projects/-Users-mbryant-Library-Application-Support-Yoyodyne-state-worktrees-yoyodyne-yoyodyne-architect-main/`,
  named by session.
- The conversation's event log in the harness's state directory,
  `products/yoyodyne/conversations/chat-a06587022b9caf04cbbb20d8f6fe8c13.events.jsonl`:
  the start record of each turn (event 105394 for the first sighting) and the
  call itself (events 105442 and 168353).
- Every place on this machine a server could have been registered for that
  session: `~/.claude.json` (its top-level servers and each project's),
  `~/.claude/settings.json`, and the architect's checkout
  `worktrees/yoyodyne/yoyodyne/architect-main`.

## What the records show

**Claude Code refused the call as a tool that does not exist.** In both
transcripts the tool's result is `Error: No such tool available:
mcp__yoyodyne__noop`. That is Claude Code's answer to a tool name it was not
given, not a refusal of a tool it held.

**The session started with four tools and no server.** The start record of the
first sighting's turn lists the tools Claude Code reported at start as `Bash`,
`Glob`, `Grep` and `Read`, and says what it loaded: "settings sources: none;
skills: none; plugins: none; connectors: none; instruction files: none". An MCP
tool the session held would have been in that list under its full name.

**No server named yoyodyne is registered anywhere the session could read.**
`~/.claude.json` registers three servers of the operator's own, none of them
called yoyodyne; neither the user settings file nor the architect's checkout
names any server called yoyodyne, and the checkout has no `.mcp.json`.
The launch reads none of those anyway: every role is started with
`--strict-mcp-config` and no `--mcp-config`, connectors off, and no settings
sources (`internal/backend/claudecode/context.go`), and the containment test
(`internal/backend/conformance/mcp_test.go`) holds every role to that.

**Both calls came where the model had just said it would read something.** On
December 5 it had written that it was reading two waiting items; on December 22
that it would next read a tracker item. It has no tool that reads the tracker,
and named one after the product.

## What was wrong, and what changed

The launch was right. The report was wrong: it read every call to a tool named
like an MCP tool as proof that a server had reached the session, whatever the
provider had said about the call. It now compares the call with the tools
Claude Code listed when the session started. A call to an MCP tool that was not
in that list, and that the provider refused, is reported as a warning that says
the session was never given the tool and no server reached it. A call to an MCP
tool the session did list, or one the provider ran, is still the critical report
it was.
