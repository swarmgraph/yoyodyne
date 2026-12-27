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
    - internal/dashboard/machine.go
checked_at: 4d43618e392d3d4db5309109ca00ee3207beebe4
parent: overview
status: active
revision: 8
changed:
    action: amended
    by: architect
    at: 2026-12-23T08:20:47.588879Z
    reason: 'Approved proposal amendment-747f2318 from the developer of yoyodyne-45pnm: rule 11 now says how readiness is confirmed under each serve setting, as section 5 of the one dashboard design rules, with the secret kept rather than published. Rules 11 and 12 are shortened so the part stays under its size limit. Held until that item closes so the part describes only what main builds.'
approved:
    policy: approvals.designs
    revision: 8
    by: harness
    at: 2026-12-23T08:20:47.588879Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6714, for document-6714.1 under the automatic approval policy
---
# Dashboard

Part of: overview

This description was written on December 3, 2026 from six code files in the dashboard folder at main 63886c302fce: the server, the readings it keeps, the operator's acts, the access token, readiness, and the code that shares a port with the dashboard being replaced. On December 22, 2026 the code that serves the one dashboard (`machine.go`) was read at main 0212cfaed, with the `yoyo dashboard address` command and the dashboard's serve setting. The other code files in that folder (the chart library check, the node code, the listening code for platforms that cannot share a port, and the platform port option numbers), its tests, and the page's own script and style were not read, and nothing here describes them.

## What the part does

The dashboard is a web server on this machine that shows the harness's read model to a browser on this machine or the one dashboard. It serves five pages: the main page, a backlog page, a delivery page, a Design Documents page, which draws the document tree, and a page for one document at `/documents/<id>`, which each name on that tree links to. Each page is static text compiled into the binary, filled in by the page's own script from answers the server gives as JSON. Each page works out its own root from the address it was served from, so the same pages and readings work at the dashboard's own root and under `/factories/<name>/` in the one dashboard.

It reads, and takes exactly three acts besides: approve, decline, and ask about one thing waiting on the operator's decision. Every act is carried out by the same code the command line runs for the same decision, and recorded the same way. The dashboard owns no workflow, conversation, provider, or configuration state. What it holds, in memory for as long as the process runs, is its tokens, the latest copy of each reading, and what it has read for the standing between builds: the run records, the sweep log, the cost log's lines charged to a branch review call, the report pile, the watch log, the docket, and each epic run's price. A run in progress is held whole, an ended one as its file's stamp and its record less the text the standing never reads, so this grows with the work in flight, not run history. Hourly at most, its log says how many records are held each way. Restarting it loses nothing, because each of these is read again from the durable records on disk.

The readings it serves are: the standing (what is running and waiting), the owner summary for today or the last seven days, the throughput, the spend, the delivery measures, what the spend accomplished, every document in the document tree and where each that covers code stands against the target branch, one document's header and text as the target branch holds them at the commit that reading names, read from Git rather than the checkout, with its parent and every document in the tree by its path, every work item the tracker holds for the backlog page, one work item whole for the card the page opens, and one program manager instance's lane report.

The setting `services.dashboard.serve` says whom it serves: `own`, its own port only; `machine`, the one dashboard only; `both`, the two at once. Unstated, it is `machine` while the director runs the one dashboard, else `own`.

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
11. A dashboard the supervisor starts serves only its health answer until the supervisor's readiness request is accepted, carrying the shared token under `own` and `both`, and under `machine`, which publishes none, the one dashboard's secret on that port. A token that cannot be published safely, or a secret that cannot be kept safely, is the file owner's to settle and is not retried: the dashboard never becomes ready and never says either anywhere else.
12. Where it serves the one dashboard, it listens on a second port on 127.0.0.1 that the operating system chooses, and answers there only a request whose bearer token is the secret this process made at its start. A restart makes a new secret. That port holds Host to its own address and refuses any request carrying an Origin header.
13. On that port the secret resolves to nobody. A person is named only by the `X-Yoyodyne-Person` header, which is believed only beside the secret and ignored on the dashboard's own port. The name is checked against this factory's own operators settings and grants; a name it does not know, or no name, acts on nothing. An act through the one dashboard is recorded on this factory's own records, naming the person, the namespace they were known by, and that it came through the one dashboard.

## What it connects to

- **The designs under this part.** [The dashboard design](../designs/dashboard-design.md) is the design the dashboard is built from: one read model that every surface shows, a local page that shows it and takes only the operator's own decisions, the page's sections and their order, the Blocked list in groups, and how the page's layout is checked in a real browser and who runs those checks. [The work item references design](../designs/work-item-references.md) says how a work item named in a role's text is kept, found, and shown with its title on the page and the other surfaces. [The one dashboard design](../designs/one-dashboard.md) says how one process of the director's serves every factory on the machine at one address and passes each factory's pages and acts to that factory's own dashboard.
- **The guides under this part.** [Running the dashboard](../guides/running-the-dashboard.md): starting it, its token, and each JSON answer it serves. [Reading the dashboard page](../guides/reading-the-dashboard-page.md): the main page's sections. [Reading a document's page](../guides/reading-a-document-page.md): one document's page.
- **The read model.** The server is handed the read model through a small interface with one method per reading, which is what lets tests drive the security rules without a state directory. The dashboard never reads the tracker itself; work items and the backlog come from the read model.
- **The page design.** The main page's sections and their order, how lists fold and how many rows they show, its labels, and its one way of writing a time and a duration are set by [the dashboard design's section on the main page](../designs/dashboard-design.md#the-main-page). The server files this description covers change only where one of those rules adds or moves an answer the page asks for.
- **The Blocked list.** Its groups, their order and their counts are worked out once, in the read model's code for blocked groups, as [the dashboard design's section on the Blocked list in groups](../designs/dashboard-design.md#the-blocked-list-in-groups) sets them; neither the server nor the page's script groups or counts an entry. Reports not yet handled come apart, in `report_groups`, and the page draws them in their own section.
- **The configuration.** It reads the bind address, the allowed hosts, whether to hide the owner summary, where the shared token is stored, whom it serves, and each person's own token and grants under the operators settings.
- **The command line.** The process that starts the dashboard re-reads who it accepts every ten seconds (the people with their own tokens, the stored shared token, the allowed hosts, and the operators a forwarded name may resolve to) and replaces each set whole, so a change takes effect from the next request. The address and port are fixed for the dashboard's life. That process also supplies what carries out the acts; a dashboard started with nothing to carry them out reads only, and says so. `yoyo dashboard address --json` answers the one dashboard's port, its secret, the build and when it started, or that it is not serving the one dashboard and why; it is refused to every process the harness launched for a role.
- **Token stores.** A supplied token is read from one of two files in the harness's services folder, which no session the harness starts can read; `keychain` names the one beside the Slack tokens, which earlier builds kept in the login keychain. Under the default, the token is generated at each start and printed once. A refusal to read a stored token names the command that stores one, and the doctor check prints the same remedy. The secret for the one dashboard is published in the dashboard's folder under the same services folder.
- **The supervisor.** A supervised dashboard listens on a second loopback port the system chooses, answering only health and readiness; under serve: machine it opens none, publishes no shared token, and is confirmed on its one-dashboard port with that secret. A new build's dashboard starts while the old one holds the configured port; both share it by a system option only sockets asking for it get, and the second port reaches only the new one, so the supervisor confirms it before stopping the old.

## Where its code is

The dashboard folder under the code folder. The server file holds the request checks, the routes, and the page shells; the readings file holds the background building of each polled reading; the acts file holds persons, grants and the three acts; the token file holds where a supplied token is stored and how it is read; the readiness file holds the health answer, the readiness request and the second port; the machine file holds the port for the one dashboard, its secret, and the forwarded person. Each polled reading is rebuilt on its own clock, waiting from the end of one build to the start of the next: the standing every ten seconds; the throughput, spend, delivery measures and documents every minute; what the spend accomplished every fifteen minutes. Every build has a deadline: two minutes for the standing, which the read model sets, five for a reading taken every minute, and ten for what the spend accomplished. A build still running at its deadline is recorded as failed then, naming the step it was on, and its context is cancelled; the next build still waits for it to end. What it returns once stopped, a half-built reading or the stop as its error, is set aside, so the failure stays beside the last whole reading until the next build on schedule takes one. Each reading names its steps as it goes through the read model's record of build steps (`buildsteps.go` in the read model folder): the standing at about twenty, the others at their main stages, such as pricing the event logs for the spend. Between builds of the standing the dashboard keeps what it read of the run records, the sweep log, the cost log, the report pile, the watch log, the docket, and each named epic's run prices (`keptstanding.go` in the read model folder, and `keptreading.go` and `keptlogs.go` in the run state folder). A build reads again only a record or log whose file changed, or just the lines appended to an append-only log, and a run's price only once a file it was priced from changed, so each build still reads what is on disk when it reads.

## How to test it

Run the Go tests for the dashboard folder. The folder holds tests covering access, acts, the backlog, delivery, documents, the page, problems, readiness, the server, the readings, a run that cannot be read, work without a recorded trace, pages under the address they were served from, and serving the one dashboard, and a test server folder; none of them was read for this description. The read model interface and a waiting function that tests can replace are there so the security rules and the reading clocks can be tested without a state directory or real waiting.

The page's layout is checked in a real browser by the tests under the browser folder, which [working on yoyo itself](../guides/developing-yoyo/running-the-checks.md#running-the-dashboards-browser-tests) says how to run. Inside a developer run's sandbox, `make dashboard-browser-one-process` runs them with Chromium as one process, as the developer's own evidence; the harness's `make dashboard-browser`, outside the sandbox, is the run that decides a change.

## Known traps

- A reading nobody has asked for in five minutes stops being built. The next request is served the last reading with its age and starts the building again.
- Until the first build of a reading ends, a request waits at most four seconds and is then refused, saying how long the first build has been under way; the page asks again. Only the standing starts building as soon as the dashboard starts.
- A reading is marked stale only when it is older than twice the sum of its interval and its latest build time, so a reading that is slow to build is old without being stale. A build that ran past its deadline counts only up to the deadline, so it never stretches how old a reading may be before it is stale.
- A build that ignores its cancelled context, as one reading a file from disk does, goes on using a processor until it ends. The deadline makes the page say the reading failed; it does not stop the work.
- The backlog and a single work item's card are not kept between requests: each request reads afresh, and a work item card costs a tracker command.
- An ended run's record as the standing keeps it lacks its document text and summaries; code needing them reads the run store.
- The readiness port is always on 127.0.0.1, whatever loopback address the dashboard binds.
- Where the stored shared token cannot be read, the server accepts no shared token at all until it can be read again: a token taken out of its store stops working at once.
- A person refused binding (too short a token, the shared token, or a token another person holds) is left unbound, and the reason is returned by name to the process that bound them.
- A secret read from before the dashboard's last restart opens nothing; the one dashboard has to ask `yoyo dashboard address` again.
