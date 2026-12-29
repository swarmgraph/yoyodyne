---
id: dashboard
kind: part
title: 'Dashboard: the local web page that shows what the harness is doing and takes the operator''s own decisions'
covers:
    - internal/dashboard
    - internal/machinedash/assets
checked_at: c845b15c339fa4cc9b011920663bfabbb21cec72
parent: overview
passages:
    - id: p12.1
      at: rules-that-must-hold/1
      words: It listens only on a loopback address. A
      changed: 12
    - id: p12.2
      at: rules-that-must-hold/2
      words: Every request for anything that reads state carries
      changed: 12
    - id: p12.3
      at: rules-that-must-hold/3
      words: The Host header must name the bound address,
      changed: 12
    - id: p12.4
      at: rules-that-must-hold/4
      words: Every response, refusals included, carries a content security
      changed: 12
    - id: p12.5
      at: rules-that-must-hold/5
      words: Every value that reaches HTML goes through Go's
      changed: 12
    - id: p12.6
      at: rules-that-must-hold/6
      words: Every failure refuses the whole answer. A missing
      changed: 12
    - id: p12.7
      at: rules-that-must-hold/7
      words: Only GET and HEAD are served, plus POST
      changed: 12
    - id: p12.8
      at: rules-that-must-hold/8
      words: An act is taken by a person, never
      changed: 12
    - id: p12.9
      at: rules-that-must-hold/9
      words: A person may decide only where they hold
      changed: 12
    - id: p12.10
      at: rules-that-must-hold/10
      words: An act arrives as one JSON object of
      changed: 12
    - id: p12.11
      at: rules-that-must-hold/11
      words: The rules on readiness, the one dashboard's port
      changed: 12
status: active
revision: 12
changed:
    action: amended
    by: architect
    at: 2026-12-28T18:30:49.326309Z
    reason: 'yoyodyne-8a8zs.6: the dashboard styles part landed on December 28, 2026 naming this part as its parent, and this part did not link to it. This adds the link and says a change to a page file is held to that document. It also adds the page files of the page across factories (internal/machinedash/assets) to the code this part lists, because a part under another may list only code its parent lists and the styles part has to list them. Other lines in the section are shorter, with the same meaning, to stay under the size limit.'
approved:
    policy: approvals.designs
    revision: 12
    by: harness
    at: 2026-12-28T18:30:49.326309Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7540, for document-7540.1 under the automatic approval policy
---
# Dashboard

Part of: overview

This description was written on December 3, 2026 from six code files in the dashboard folder at main 63886c302fce: the server, the readings it keeps, the operator's acts, the access token, readiness, and the code that shares a port with the dashboard being replaced. On December 22, 2026 the code that serves the one dashboard (`machine.go`) was read at main 0212cfaed. The other code files in that folder (the chart library check, the node code, the listening code for platforms that cannot share a port, and the platform port option numbers), its tests, and the page's own script and style were not read, and nothing here describes them.

Since December 27, 2026 the code for the tokens, readiness, sharing the port between builds, and the one dashboard is described in its own part under this one, [Dashboard tokens, readiness, and serving the one dashboard](dashboard-tokens-and-the-one-dashboard.md), which took this part's last three rules, its connections on token stores and the supervisor, its paragraph on whom it serves, and four of its traps, word for word.

## What the part does

The dashboard is a web server on this machine that shows the harness's read model to a browser on this machine or the one dashboard. It serves six pages: the main page, a work items page, a backlog page, a delivery page, a Design Documents page, which draws the document tree, and a page for one document at `/documents/<id>`, which each name on that tree links to. Each page is static text compiled into the binary, filled in by the page's own script from answers the server gives as JSON. Each page works out its own root from the address it was served from, so the same pages and readings work at the dashboard's own root and under `/factories/<name>/` in the one dashboard.

It reads, and takes exactly three acts besides: approve, decline, and ask, about one thing waiting on the operator's decision or, from a document's page, about one passage or with an edit to it, sent to the Lead Product Manager as his own message, or for news of an open edit, sent to the role that moves it next. Every act is carried out by the same code the command line runs for the same decision, and recorded the same way. The dashboard owns no workflow, conversation, provider, or configuration state. It keeps on disk each message sent from a document's page until the conversation holds it. In memory it holds its tokens, the latest copy of each reading, and what it has read for the standing between builds: the run records, the sweep log, the cost log's lines charged to a branch review call, the report pile, the watch log, the docket, and each epic run's price. A run in progress is held whole, an ended one as its file's stamp and its record less the text the standing never reads, so this grows with the work in flight, not run history. Hourly at most, its log says how many records are held each way. Restarting it loses nothing: all of these are read again from disk.

The readings it serves are: the standing (what is running and waiting), the owner summary for today or the last seven days, the throughput, the spend, the delivery measures, what the spend accomplished, every document in the document tree and where each that covers code stands against the target branch, one document's header, text and stage from Git at that reading's commit on the target branch, with its parent, its passages, which are agreed or have a thread and each one's identity (`artifact.Passages`, `artifact.WithIdentities`), and every document in the tree by its path, a search of every document's title and text, what one passage connects to (`readmodel.ReadPassageLinks`), what a change to it would affect (`readmodel.ReadPassageImpact`), what changed in one document (`readmodel.ReadDocumentChanges`), what became of each edit to one passage (`readmodel.ReadPassageOutcomes`), every work item for the backlog page and with its state for the work items page, one work item whole for its card, one program manager instance's lane report, and the thread beside one passage, read from the Lead Product Manager's conversation (`readmodel.ReadPassageThread`) through a saved reading of each of her logs that keeps what the thread shows and reads what was added since (`runstate.ConversationStore.TurnsAsked`).

Whom it serves, its own port, the one dashboard, or both, is set by `services.dashboard.serve`, as [the part on tokens, readiness and the one dashboard](dashboard-tokens-and-the-one-dashboard.md) says.

This part covers the whole dashboard folder. Where [the part on tokens, readiness and the one dashboard](dashboard-tokens-and-the-one-dashboard.md) names a file by itself, that entry is the more specific one and decides, so the token, readiness, port sharing and one dashboard files are described there once it lists them.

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

The rules on readiness, the one dashboard's port and its secret, and the person a forwarded request names are in [the part on tokens, readiness and the one dashboard](dashboard-tokens-and-the-one-dashboard.md#rules-that-must-hold).

## What it connects to

- **The parts under this one.** [Dashboard tokens, readiness, and serving the one dashboard](dashboard-tokens-and-the-one-dashboard.md) says where the dashboard's tokens are kept, how the supervisor confirms a new dashboard is ready before stopping the old one, and how it serves the one dashboard. [Dashboard styles](dashboard-styles.md) holds the rules, colours, sizes, state words and parts every page is built from; a change to a page file is held to it. This part names the one dashboard's own page files, `internal/machinedash/assets`, only because the styles are for them too, and describes nothing else of them.
- **The designs under this part.** [The dashboard design](../designs/dashboard-design.md) is the design the dashboard is built from: one read model that every surface shows, a local page that takes only the operator's own decisions, the page's sections and their order, the Blocked list in groups, and how the page's layout is checked in a real browser and who runs those checks. [The work item references design](../designs/work-item-references.md) says how a work item named in a role's text is kept, found, and shown with its title. [The one dashboard design](../designs/one-dashboard.md) says how one process of the director's serves every factory on the machine at one address and passes each factory's pages and acts to that factory's own dashboard. [The document tree as the specification design](../designs/document-tree-as-the-specification.md) says how an owner works from the document tree on a document's page: the agreed passages, discussing and editing one, what it depends on and what a change to it affects, and its outcomes and verification.
- **The decisions under this part.** [Saved readings of conversation logs are limited by age and size](../decisions/kept-log-readings-are-bounded.md) in every process. [What the dashboard keeps of run records and logs](../decisions/kept-run-records-are-bounded-by-work-in-flight.md) is limited by the runs still in progress, not by age or size.
- **The guides under this part.** [Running the dashboard](../guides/running-the-dashboard.md): starting it, its token, and each JSON answer it serves. [Reading the dashboard page](../guides/reading-the-dashboard-page.md): the main page's sections. [Reading a document's page](../guides/reading-a-document-page.md): one document's page.
- **The read model.** The server is handed it through a small interface with one method per reading, so tests drive the security rules without a state directory. The dashboard never reads the tracker itself.
- **The page design.** [The dashboard design](../designs/dashboard-design.md#the-main-page) sets the main page's sections and their order. The server files change only where one of its rules adds or moves an answer the page asks for.
- **The Blocked list.** The read model works out its groups, order and counts once, as [the dashboard design](../designs/dashboard-design.md#the-blocked-list-in-groups) sets them; neither the server nor the page's script does. Reports not yet handled come apart, in `report_groups`.
- **The configuration.** It reads the bind address, the allowed hosts, whether to hide the owner summary, where the shared token is stored, whom it serves, and each person's own token and grants under the operators settings.
- **The command line.** The process that starts the dashboard re-reads who it accepts every ten seconds (the people with their own tokens, the stored shared token, the allowed hosts, and the operators a forwarded name may resolve to) and replaces each set whole, so a change takes effect from the next request. The address and port are fixed for the dashboard's life. That process also supplies what carries out the acts; a dashboard started without it reads only, and says so. `yoyo dashboard address --json` answers the one dashboard's port, its secret, the build and when it started, or that it is not serving the one dashboard and why; it is refused to every process the harness launched for a role.

## Where its code is

The dashboard folder under the code folder. The server file holds the request checks, the routes, and the page shells; the readings file holds the background building of each polled reading; the acts file holds persons, grants and the three acts. The files for the tokens, readiness, sharing the port between builds, and the one dashboard are described in [the part on tokens, readiness and the one dashboard](dashboard-tokens-and-the-one-dashboard.md#where-its-code-is). Each polled reading is rebuilt on its own clock, waiting from the end of one build to the start of the next: the standing every ten seconds; the throughput, spend, delivery measures and documents every minute; what the spend accomplished every fifteen minutes. Every build has a deadline: two minutes for the standing, which the read model sets, five for a reading taken every minute, and ten for what the spend accomplished. A build still running at its deadline is recorded as failed then, naming the step it was on, and its context is cancelled; the next build still waits for it to end. What it returns once stopped, a half-built reading or the stop as its error, is set aside, so the failure stays beside the last whole reading until the next build on schedule takes one. Each reading names its steps as it goes through the read model's record of build steps (`buildsteps.go` in the read model folder): the standing at about twenty, the others at their main stages, such as pricing the event logs for the spend. Between builds of the standing the dashboard keeps what it read of the run records, the sweep log, the cost log, the report pile, the watch log, the docket, and each named epic's run prices (`keptstanding.go` in the read model folder, and `keptreading.go` and `keptlogs.go` in the run state folder). A build reads again only a record or log whose file changed, or just the lines appended to an append-only log, and a run's price only once a file it was priced from changed, so each build still reads what is on disk when it reads.

## How to test it

Run the Go tests for the dashboard folder. The folder holds tests covering access, acts, the backlog, delivery, documents, the page, problems, readiness, the server, the readings, a run that cannot be read, work without a recorded trace, pages under the address they were served from, and serving the one dashboard, and a test server folder; none of them was read for this description. Tests can replace the waiting function, so the reading clocks are tested without real waiting.

The page's layout is checked in a real browser by the tests under the browser folder, which [working on yoyo itself](../guides/developing-yoyo/running-the-checks.md#running-the-dashboards-browser-tests) says how to run. Inside a developer run's sandbox, `make dashboard-browser-one-process` runs them with Chromium as one process, as the developer's own evidence; the harness's `make dashboard-browser`, outside the sandbox, is the run that decides a change.

## Known traps

- A reading nobody has asked for in five minutes stops being built. The next request is served the last reading with its age and starts the building again.
- Until the first build of a reading ends, a request waits at most four seconds and is then refused, saying how long the first build has been under way. That refusal carries `first_reading_under_way` and a `Retry-After` of three seconds, so the page says the reading is in progress and asks again by itself; a first build that failed is refused without them. Only the standing starts building as soon as the dashboard starts.
- A reading is marked stale only when it is older than twice the sum of its interval and its latest build time, so a reading that is slow to build is old without being stale. A build that ran past its deadline counts only up to the deadline, so it never stretches how old a reading may be before it is stale.
- A build that ignores its cancelled context, as one reading a file from disk does, goes on using a processor until it ends. The deadline makes the page say the reading failed; it does not stop the work.
- The backlog and a single work item's card are not kept between requests: each request reads afresh, and a work item card costs a tracker command.
- An ended run's record as the standing keeps it lacks its document text and summaries; code needing them reads the run store.
- The traps on the readiness port, a shared token taken out of its store, a person refused binding, and a secret from before a restart are in [the part on tokens, readiness and the one dashboard](dashboard-tokens-and-the-one-dashboard.md#known-traps).
