# yoyodyne-ifd.435.112: the Slack reading server never answered because the harness asked for its tools with a null field

The Slack reading server declared in `.yoyodyne/config.yaml` failed twice and
had never answered a call. On December 20, 2026 it did not list its tools within
a minute. On December 21 at 18:16 PST, `slack_get_channel_history` on the intake
channel ended after exactly 60 seconds as not made. The first real intake query,
slack-bugs, reads through this server every hour.

## The cause

The server is the reference Slack server,
`@modelcontextprotocol/server-slack` 2025.4.25, built on the TypeScript MCP
library `@modelcontextprotocol/sdk` 1.0.1, run with Node 22.13.1 from
`~/.local/lib/mcp-server-slack`.

When the harness's client in `internal/mcpcall` asked for the first page of a
server's tools, it sent `"params": null`. `ListTools` held its params in a
variable of type `map[string]any`, left empty for the first page, and passed it
on as a general-purpose value. An empty map held that way is not Go's nil, so
`Session.request` added it to the request, and it was encoded as null.

Version 1.0.1 of the TypeScript library checks every incoming message against
its schema, and its schema allows `params` to be missing or an object, not
null. A message that fails the check is dropped: the server sends no answer and
no error, and it does not print its "Received ListToolsRequest" line. The client
then waited out its 60-second limit. Both failures follow from this. The listing
comes before every call, so the December 21 call was recorded as not made.

The fake server the tests use answered a null `params` as if it were missing,
which is why no test caught it.

## What was ruled out

The operator's assistant had already found, on December 21, that the token is
stored, that a keychain prompt would fail on its own 15-second limit with
different words, that Node starts in well under a second, and that the server
reaches Slack only when a tool is called. Run by hand in a shell, with a fake
token and the same environment the harness gives it (`PATH`, `USER`, `HOME`, and
the token), the server answered the opening exchange and listed its tools at
once when the listing request had no `params`. The same request with
`"params": null` got no answer, and the server printed nothing after
"Slack MCP Server running on stdio".

## The live check

The installed server was run through the harness's own client: a test in
`internal/mcpcall`, kept out of the change, that declares the server exactly as
the configuration does, with its credential in the file store holding a fake
token, opens it, lists its tools, and calls `slack_get_channel_history` with
`{"channel_id":"C0CURF18Y2V","limit":1}`, all under a 20-second limit. It was
run with `go test -trimpath ./internal/mcpcall -run TestZZLiveSlack -v
-count=1`, on December 21 and again at 08:29 PST on December 22, with the same
results both times.

- **Before the fix:** the opening exchange finished in 57 ms, and the listing
  then had no answer until the 20-second limit ended it.
- **After the fix:** the server listed its 8 tools in 60 ms, and
  `slack_get_channel_history` answered in 93 ms. Its answer was
  `{"error":"fetch failed"}`, because the sandbox the check ran in has no
  network and the token was fake. That shows the server answering well within
  its limit. It does not show a read from Slack itself.

The first read from Slack itself will be the next hourly run of the slack-bugs
query, or the next call the development manager makes, on a harness running a
build that carries the fix.

## The fix

`ListTools` now leaves `params` out of the first request and sends it only with
a cursor. The fake server now answers a request with `"params": null` with an
error, so a client that sends one fails its tests at once, and the listing tests
fail without the fix.

The same change makes a call that runs out of time say where it stopped. Its
reason names the step the server was on: reading its credential, starting its
process, the opening exchange, listing its tools, or the call itself. For a
server the harness starts, it also carries the last 300 bytes of what the server
wrote to its error output, with secrets removed. That reason is recorded and
given to the role or intake query that asked. Before this, a timed-out call said
only that the server did not answer within a minute, and the server's error
output was not kept. This server prints a line at each step, so the last line it
printed would have shown that it never received the listing request.
