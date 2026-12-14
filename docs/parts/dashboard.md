---
id: dashboard
kind: part
title: 'Dashboard: the local web page that shows what the harness is doing and takes the operator''s own decisions'
covers:
    - internal/dashboard/server.go
    - internal/dashboard/snapshot.go
    - internal/dashboard/acts.go
    - internal/dashboard/token.go
    - internal/dashboard/readiness.go
    - internal/dashboard/listen_shared.go
checked_at: 38a46fb4d533997f8e1c64d82817069d6b00d8b8
parent: overview
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-12T13:03:14.4419Z
    reason: 'yoyodyne-huoe: the work item references design now names this part as its parent (document-5888.1, in the merge queue as pull request #4588), so this part gains the line linking down to it. Only the first entry of ''What it connects to'' changes; every other line is unchanged and the covered code is restated whole. Checked against main at 38a46fb4.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-12T13:03:14.4419Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5889, for document-5889.1 under the automatic approval policy
---
# Dashboard

Part of: overview

This description was written on December 3, 2026 from six code files in the dashboard folder at main 63886c302fce: the server, the readings it keeps, the operator's acts, the access token, readiness, and the code that shares a port with the dashboard being replaced. The other code files in that folder (the chart library check, the node code, the listening code for platforms that cannot share a port, and the platform port option numbers), its tests, and the page's own script and style were not read, and nothing here describes them.

## What the part does

The dashboard is a web server on this machine that shows the harness's read model to a browser on this machine and to nothing else. It serves five pages: the main page, a backlog page, a delivery page, a Design Documents page, which draws the document tree, and a page for one document at `/documents/<id>`, which each name on that tree links to. Each page is static text compiled into the binary, filled in by the page's own script from answers the server gives as JSON.

It reads, and takes exactly three acts besides: approve, decline, and ask about one thing waiting on the operator's decision. Every act is carried out by the same code the command line runs for the same decision, and recorded the same way. The dashboard owns no workflow, conversation, provider, or configuration state. What it holds, in memory for as long as the process runs, is its tokens, the latest copy of each reading, and what it has read for the standing between builds: the run records, the sweep log, the cost log's lines charged to a branch review call, the report pile, the watch log, the docket, and each epic run's price. A run in progress is held whole, an ended one as its file's stamp and its record less the text the standing never reads, so this grows with the work in flight, not run history. Hourly at most, its log says how many records are held each way. Restarting it loses nothing, because each of these is read again from the durable records on disk.

The readings it serves are: the standing (what is running and waiting), the owner summary for today or the last seven days, the throughput, the spend, the delivery measures, what the spend accomplished, every document in the document tree and where each that covers code stands against the target branch, one document's header and text as the target branch holds them at the commit that reading names, read from Git rather than the checkout, with every document in the tree by its path, every work item the tracker holds for the backlog page, one work item whole for the card the page opens, and one program manager instance's lane report.

## Rules that must hold

1. It listens only on a loopback address. A configured bind address that is not loopback is refused with words naming the default to use instead, by the dashboard, the supervisor, and the status output alike.
2. Every request for anything that reads state carries a bearer token in the Authorization header. The token is never accepted from a web address or a cookie: a web address reaches browser history and logs, and a cookie on 127.0.0.1 is sent to every other port on the machine. The page keeps it in the browser's local storage for this origin. Tokens are compared in constant time.
3. The Host header must name the bound address, localhost beside a loopback address, or a host the configuration allows, on the bound port. An Origin header, where present, must name the same. Anything else is refused and nothing from the request is echoed back.
4. Every response, refusals included, carries a content security policy that allows only this origin's own script and style and no inline script, and forbids framing, sniffing, referrers and caching.
5. Every value that reaches HTML goes through Go's HTML template escaping; everything else reaches the page as JSON and is written by the script as text.
6. Every failure refuses the whole answer. A missing or wrong token, a foreign Host or Origin, a reading no build has ever produced, and an item that cannot be read each give a refusal with its reason and no part of the read model. A reading whose later build failed is served whole as the last good one, with the failure beside its age.
7. Only GET and HEAD are served, plus POST to the two act addresses; any other method or POST address is refused.
8. An act is taken by a person, never by a token. The shared token reads everything and resolves to nobody, so it is refused every act with words telling the person to use their own token. A person's own token must be at least 64 characters, must not be the shared token, and must not be one another person also holds; a token two people hold resolves to neither.
9. A person may decide only where they hold the grant the decision needs: the grant to own intent for a document, proposed work, or a concern; the grant to decide amendments for a proposed change, with the grant to own intent beside it where the document belongs to the Lead Product Manager. Asking is held to the same grant as deciding.
10. An act arrives as one JSON object of at most 16 KiB with no unknown fields. The decision is read fresh from the durable records before anything is done; one decided since the page last read is refused, and nothing is done.
11. A dashboard the supervisor starts serves nothing but its health answer until the supervisor has made one request with its token and had it accepted. A dashboard whose token could not be published never becomes ready and never says the token anywhere else.

## What it connects to

- **The designs under this part.** [The observability read model and dashboard design](../designs/observability-and-dashboard.md) is the design the dashboard was built from: one read model that every surface shows, and a local page that shows it and takes only the operator's own decisions. [The browser tests design](../designs/dashboard-browser-tests.md) says how the page's layout is checked in a real browser and who runs those checks. [The work item references design](../designs/work-item-references.md) says how a work item named in a role's text is kept, found, and shown with its title on the page and the other surfaces. The page design pass and the Blocked list design are linked in the entries below.
- **The guides under this part.** [Running the dashboard](../guides/running-the-dashboard.md) says how to start the dashboard, where its token comes from, and what each JSON answer it serves carries. [Reading the dashboard page](../guides/reading-the-dashboard-page.md) says what each section of the main page shows.
- **The read model.** The server is handed the read model through a small interface with one method per reading, which is what lets tests drive the security rules without a state directory. The dashboard never reads the tracker itself; work items and the backlog come from the read model.
- **The page design.** The main page's sections and their order, the one control that folds a list, how many rows a list shows when the page loads, its labels and its one way of writing a time are set by [the dashboard page design pass](../designs/dashboard-page-design-pass.md). Of the four fixes that design names, the first two are built: handed back merge queue entries leave the waiting list, and every list folds by one button in its heading, shows at most ten rows until "Show all N" is pressed, keeps how the operator left it across the page's rereading, and reads down in one column, with the list behind a figure opened only by "List the N items" and a work item's card naming the fields its record does not hold in one last "Not recorded" line. The third is built too: the page opens on Waiting on you, the Blocked list's group of what the operator can move now with its steps and decision buttons, and the header carries one link to it, "Waiting on you: N"; the band of tiles is gone; Where the work stands no longer counts what is running or what landed; the Blocked list's other groups are their own section, Waiting on a decision; the reports not yet handled, each account's usage reading, and the operator's interventions are in the sections that design places them; and each figure is shown in one section only. The browser tests' record of the order, `sections.json` under the browser folder, follows it. The fourth is built too: the problem kinds read Not working, Stalled, Slowed and Cleanup after finished work; the header says when the page last read the harness and how long ago, and says "this reading is out of date" with why rather than a bare marker; every value the read model stores as a code, such as a run's stage, a problem's kind, or a program manager's status, is shown through one table of words in the page's words script (`page-words.js` in the assets folder), which a Node test holds to the read model's lists; that script also holds the page's one way of writing a moment, "14:05 PST" or "Dec 2, 14:05 PST", and its one way of writing a duration, "2 hours 5 minutes"; and a merge queue line names a work item by its title before its identifier. Those fixes change the page's script and style, and the read model where that design says so; the server files this description covers change only where a fix adds or moves an answer the page asks for.
- **The Blocked list.** The Blocked list's groups, their order and their counts are worked out once, in the read model's code for blocked groups, as [the Blocked list design](../designs/blocked-list-groups.md) sets them, and the page's script only shows them; neither the server nor the script groups or counts an entry. The rules that design added on December 3, 2026 are built the same way: the read model lists an entry under a role only when that role's pass will start for it, and lists reports not yet handled apart, in `report_groups` with their own groups and count, one group holding every program manager's reports. The page's script draws that list in its own section, Reports not yet handled, closed on load, and says each of its entries is a report not yet handled, never blocked; the reports outside the open epics are counted once, in that group's heading, apart from the work outside them.
- **The configuration.** It reads the bind address, the allowed hosts, whether to hide the owner summary, where the shared token is stored, and each person's own token and grants under the operators settings.
- **The command line.** The process that starts the dashboard re-reads who it accepts every ten seconds (the people with their own tokens, the stored shared token, and the allowed hosts) and replaces each set whole, so a change takes effect from the next request. The address and port are fixed for the dashboard's life. That process also supplies what carries out the acts; a dashboard started with nothing to carry them out reads only, and says so.
- **Token stores.** A supplied token is read from the macOS keychain, under the same account the Slack tokens use and an item name carrying the product id, or from a file in the product's state directory. Under the default, the token is generated at each start and printed once. A refusal to read a stored token names the command that stores one, and the doctor check prints the same remedy.
- **The supervisor.** A supervised dashboard listens on a second loopback port the operating system chooses, which answers only the health and readiness requests. Moving onto a new build starts the new dashboard while the old one still holds the configured port; the two share that port through the operating system's option for sharing a port, which only sockets that both ask for it can use, and the second port reaches only the new dashboard, so the supervisor confirms it before stopping the old one.

## Where its code is

The dashboard folder under the code folder. The server file holds the request checks, the routes, and the page shells; the readings file holds the background building of each polled reading; the acts file holds persons, grants and the three acts; the token file holds where a supplied token is stored and how it is read; the readiness file holds the health answer, the readiness request and the second port. Each polled reading is rebuilt on its own clock, waiting from the end of one build to the start of the next: the standing every ten seconds; the throughput, spend, delivery measures and documents every minute; what the spend accomplished every fifteen minutes. Every build has a deadline: two minutes for the standing, which the read model sets, five for a reading taken every minute, and ten for what the spend accomplished. A build still running at its deadline is recorded as failed then, naming the step it was on, and its context is cancelled; the next build still waits for it to end. What it returns once stopped, a half-built reading or the stop as its error, is set aside, so the failure stays beside the last whole reading until the next build on schedule takes one. Each reading names its steps as it goes through the read model's record of build steps (`buildsteps.go` in the read model folder): the standing at about twenty, the others at their main stages, such as pricing the event logs for the spend. Between builds of the standing the dashboard keeps what it read of the run records, the sweep log, the cost log, the report pile, the watch log, the docket, and each named epic's run prices (`keptstanding.go` in the read model folder, and `keptreading.go` and `keptlogs.go` in the run state folder). A build reads again only a record or log whose file changed, or just the lines appended to an append-only log, and a run's price only once a file it was priced from changed, so each build still reads what is on disk when it reads.

## How to test it

Run the Go tests for the dashboard folder. The folder holds tests covering access, acts, the backlog, delivery, documents, the page, problems, readiness, the server, the readings, a run that cannot be read, and work without a recorded trace, and a test server folder; none of them was read for this description. The read model interface and a waiting function that tests can replace are there so the security rules and the reading clocks can be tested without a state directory or real waiting.

The page's layout is checked in a real browser by the tests under the browser folder, which [working on yoyo itself](../guides/developing-yoyo/running-the-checks.md#running-the-dashboards-browser-tests) says how to run. Inside a developer run's sandbox, `make dashboard-browser-one-process` runs them with Chromium as one process, as the developer's own evidence; the harness's `make dashboard-browser`, outside the sandbox, is the run that decides a change.

## Known traps

- A reading nobody has asked for in five minutes stops being built. The next request is served the last reading with its age and starts the building again.
- Until the first build of a reading ends, a request waits at most four seconds and is then refused, saying how long the first build has been under way; the page asks again. Only the standing starts building as soon as the dashboard starts.
- A reading is marked stale only when it is older than twice the sum of its interval and its latest build time, so a reading that is slow to build is old without being stale. A build that ran past its deadline counts only up to the deadline, so it never stretches how old a reading may be before it is stale.
- A build that ignores its cancelled context, as one reading a file from disk does, goes on using a processor until it ends. The deadline makes the page say the reading failed; it does not stop the work.
- The backlog and a single work item's card are not kept between requests: each request reads afresh, and a work item card costs a tracker command.
- An ended run's record as the standing keeps it lacks its document text and summaries; code needing them reads the run store.
- The second port for readiness is always on 127.0.0.1, whatever loopback address the dashboard itself is bound to.
- Where the stored shared token cannot be read, the server accepts no shared token at all until it can be read again: a token taken out of its store stops working at once.
- A person refused binding (too short a token, the shared token, or a token another person holds) is left unbound, and the reason is returned by name to the process that bound them.
