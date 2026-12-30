---
id: dashboard
kind: part
title: 'Dashboard: the local web page that shows what the harness is doing and takes the operator''s own decisions'
covers:
    - internal/dashboard
    - internal/machinedash/assets
checked_at: 49cda25b0e194652fde5b6ccddbb6ebf82447d51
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
      changed: 16
    - id: p12.10
      at: rules-that-must-hold/10
      words: An act arrives as one JSON object of
      changed: 12
    - id: p12.11
      at: rules-that-must-hold/11
      words: The rules on readiness, the one dashboard's port
      changed: 12
status: active
revision: 16
changed:
    action: amended
    by: architect
    at: 2026-12-30T02:52:30.84342Z
    reason: Carries the approved change amendment-0e800d9abb2883cb63b4a82d3d258cb0. A document's page takes a fourth act once yoyodyne-zgev7 lands, the owner's judgment of an agreed passage, and the code refuses it to a person without the grant to own intent. Rule 9 named the grants only for deciding and asking. No other rule changes.
    outcomes:
        - passage: p12.9
          outcome: existing-work
          names: yoyodyne-zgev7
    impact:
        passages:
            - passage: p12.9
              answers:
                - item: yoyodyne-zgev7
                  why: That work builds the judgment act and already holds it to the grant to own intent, so the rule states what it does and asks nothing more of it.
                - item: yoyodyne-5hiji
                  why: 'The owner document page gains no new requirement: the rule records the grant its judgment act already checks.'
                - item: yoyodyne-8a8zs.2
                  why: It builds the diagram of work item states and its page, which takes no act and needs no grant.
                - item: yoyodyne-s1x5e
                  why: It changes the reasons shown for ready work that has not started. It adds no act, so who may judge a passage does not touch it.
                - item: yoyodyne-vxx2w
                  why: It lists more kinds of conflict and corrects how outcomes and edits are shown. It relies on judgments being recorded, not on changing who may give one, and the grant for sending an edit is unchanged.
        follows:
            - 'Nothing further has to be built: the change that adds the judgment act already checks this grant.'
            - 'Nothing further to build: the change for yoyodyne-zgev7 already holds judging to this grant, and the rule would describe it.'
approved:
    policy: approvals.designs
    revision: 16
    by: harness
    at: 2026-12-30T02:52:30.84342Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 194, for document-194.1 under the automatic approval policy
---
# Dashboard

Part of: overview

This description was written on December 3, 2026 from six code files in the dashboard folder at main 63886c302fce: the server, the readings it keeps, the operator's acts, the access token, readiness, and the code that shares a port with the dashboard being replaced. On December 22, 2026 the code that serves the one dashboard (`machine.go`) was read at main 0212cfaed. The other code files in that folder (the chart library check, the node code, the listening code for platforms that cannot share a port, and the platform port option numbers), its tests, and the page's own script and style were not read, and nothing here describes them.

Since December 27, 2026 the code for the tokens, readiness, sharing the port between builds, and the one dashboard is described in its own part under this one, [Dashboard tokens, readiness, and serving the one dashboard](dashboard-tokens-and-the-one-dashboard.md), which took this part's last three rules, its connections on token stores and the supervisor, its paragraph on whom it serves, and four of its traps, word for word. Since December 28, 2026 how the readings are built and kept is described in [Dashboard readings](dashboard-readings.md), which took this part's text on when each is built and the traps about them.

## What the part does

The dashboard is a web server on this machine that shows the harness's read model to a browser on this machine or the one dashboard. It serves six pages: the main page, a work items page, a backlog page, a delivery page, a Design Documents page, which draws the document tree, and a page for one document at `/documents/<id>`, which each name on that tree links to. Each page is static text compiled into the binary, filled in by the page's own script from answers the server gives as JSON. Each page works out its own root from the address it was served from, so the same pages and readings work at the dashboard's own root and under `/factories/<name>/` in the one dashboard.

It reads, and takes exactly four acts besides: judge, which records whether an agreed passage of a document holds where its evidence is a judgment; and approve, decline, and ask, about one thing waiting on the operator's decision or, from a document's page, about one passage or with an edit to it, sent to the Lead Product Manager as his own message, or for news of an open edit, sent to the role that moves it next. Every act is carried out by the same code the command line runs for the same decision, and recorded the same way. The dashboard owns no workflow, conversation, provider, or configuration state. It keeps on disk each message sent from a document's page until the conversation holds it. In memory it holds its tokens, the latest copy of each reading, and what it has read for the standing between builds: the run records, the sweep log, the cost log's lines charged to a branch review call, the report pile, the watch log, the docket, and each epic run's price. A run in progress is held whole, an ended one as its file's stamp and its record less the text the standing never reads, so this grows with the work in flight, not run history. Hourly at most, its log says how many records are held each way. Restarting it loses nothing: all of these are read again from disk.

The readings it serves are: the standing (what is running and waiting), the owner summary for today or the last seven days, the throughput, the spend, the delivery measures, what the spend accomplished, every document in the document tree and where each that covers code stands against the target branch, one document's header, text and stage from Git at that reading's commit on the target branch, with its parent, its passages, which are agreed or have a thread and each one's identity (`artifact.Passages`, `artifact.WithIdentities`), and every document in the tree by its path, a search of every document's title and text, what one passage connects to (`readmodel.ReadPassageLinks`), what a change to it would affect (`readmodel.ReadPassageImpact`), what changed in one document (`readmodel.ReadDocumentChanges`), what became of each edit to one passage (`readmodel.ReadPassageOutcomes`), whether it has been checked and why not (`readmodel.ReadPassageVerification`), which of a document's agreed passages the product breaks and which are not checked (`readmodel.ReadDocumentStandings`), the work that carries out one passage (`readmodel.ReadPassageDelivery`), every work item for the backlog page and with its state for the work items page, one work item whole for its card, one program manager instance's lane report, and the thread beside one passage, read from the Lead Product Manager's conversation (`readmodel.ReadPassageThread`) through a saved reading of each of her logs that keeps what the thread shows and reads what was added since (`runstate.ConversationStore.TurnsAsked`).

Whom it serves, its own port, the one dashboard, or both, is set by `services.dashboard.serve`, as [the part on tokens, readiness and the one dashboard](dashboard-tokens-and-the-one-dashboard.md) says.

This part covers the whole dashboard folder. Where a part under it names a file by itself, that entry is the more specific one and decides. [Dashboard readings](dashboard-readings.md) lists `snapshot.go`. The token, readiness, port sharing and one dashboard files are described in [the part on tokens, readiness and the one dashboard](dashboard-tokens-and-the-one-dashboard.md) once it lists them.

## Rules that must hold

1. It listens only on a loopback address. A configured bind address that is not loopback is refused with words naming the default to use instead, by the dashboard, the supervisor, and the status output alike.
2. Every request for anything that reads state carries a bearer token in the Authorization header. The token is never accepted from a web address or a cookie: a web address reaches browser history and logs, and a cookie on 127.0.0.1 is sent to every other port on the machine. The page keeps it in the browser's local storage for this origin. Tokens are compared in constant time.
3. The Host header must name the bound address, localhost beside a loopback address, or a host the configuration allows, on the bound port. An Origin header, where present, must name the same. Anything else is refused and nothing from the request is echoed back.
4. Every response, refusals included, carries a content security policy that allows only this origin's own script and style and no inline script, and forbids framing, sniffing, referrers and caching.
5. Every value that reaches HTML goes through Go's HTML template escaping; everything else reaches the page as JSON and is written by the script as text.
6. Every failure refuses the whole answer. A missing or wrong token, a foreign Host or Origin, a reading no build has ever produced, and an item that cannot be read each give a refusal with its reason and no part of the read model. A reading whose later build failed is served whole as the last good one, with the failure beside its age.
7. Only GET and HEAD are served, plus POST to the two act addresses; any other method or POST address is refused.
8. An act is taken by a person, never by a token. The shared token reads everything and resolves to nobody, so it is refused every act with words telling the person to use their own token. A person's own token must be at least 64 characters, must not be the shared token, and must not be one another person also holds; a token two people hold resolves to neither.
9. A person may decide only where they hold the grant the decision needs: the grant to own intent for a document, proposed work, or a concern; the grant to decide amendments for a proposed change, with the grant to own intent beside it where the document belongs to the Lead Product Manager. Asking is held to the same grant as deciding. Judging, from a document's page, whether an agreed passage holds needs the grant to own intent.
10. An act arrives as one JSON object of at most 16 KiB with no unknown fields. The decision is read fresh from the durable records before anything is done; one decided since the page last read is refused, and nothing is done.

The rules on readiness, the one dashboard's port and its secret, and the person a forwarded request names are in [the part on tokens, readiness and the one dashboard](dashboard-tokens-and-the-one-dashboard.md#rules-that-must-hold).

## What it connects to

- **The parts under this one.** [Dashboard tokens, readiness, and serving the one dashboard](dashboard-tokens-and-the-one-dashboard.md) says where the dashboard's tokens are kept, how the supervisor confirms a new dashboard is ready before stopping the old one, and how it serves the one dashboard. [Dashboard readings](dashboard-readings.md) says how often each reading is built, how long a build may take, what is kept between builds, and what a page is told while a reading is late. [Dashboard styles](dashboard-styles.md) holds the rules, colours and sizes every page is built from, and [the document under it](dashboard-state-words-and-parts.md) lists the state words, card edges and parts; a change to a page file is held to both. This part names the one dashboard's own page files, `internal/machinedash/assets`, only because the styles are for them too, and describes nothing else of them.
- **The designs under this part.** [The dashboard design](../designs/dashboard-design.md) is the design the dashboard is built from: one read model that every surface shows, a local page that takes only the operator's own decisions, the page's sections and their order, the Blocked list in groups, and how the page's layout is checked in a real browser and who runs those checks. [The work item references design](../designs/work-item-references.md) says how a work item named in a role's text is kept, found, and shown with its title. [The one dashboard design](../designs/one-dashboard.md) says how one process of the director's serves every factory on the machine at one address and passes each factory's pages and acts to that factory's own dashboard. [The document tree as the specification design](../designs/document-tree-as-the-specification.md) says how an owner works from the document tree on a document's page: the agreed passages, discussing and editing one, what it depends on and what a change to it affects, and its outcomes and verification.
- **The decisions under this part.** [Saved readings of conversation logs are limited by age and size](../decisions/kept-log-readings-are-bounded.md) in every process. [What the dashboard keeps of run records and logs](../decisions/kept-run-records-are-bounded-by-work-in-flight.md) is limited by the runs still in progress, not by age or size.
- **The guides under this part.** [Running the dashboard](../guides/running-the-dashboard.md): starting it, its token, and each JSON answer it serves. [Reading the dashboard page](../guides/reading-the-dashboard-page.md): the main page's sections. [Deciding from the dashboard page](../guides/deciding-from-the-dashboard-page.md): approving, declining and asking there, a token of your own, and what the page refuses. [Reading a document's page](../guides/reading-a-document-page.md): one document's page.
- **The read model.** The server is handed it through a small interface with one method per reading, so tests drive the security rules without a state directory. The dashboard never reads the tracker itself.
- **The page design.** [The dashboard design](../designs/dashboard-design.md#the-main-page) sets the main page's sections and their order. The server files change only where one of its rules adds or moves an answer the page asks for.
- **The Blocked list.** The read model works out its groups, order and counts once, as [the dashboard design](../designs/dashboard-design.md#the-blocked-list-in-groups) sets them; neither the server nor the page's script does. Reports not yet handled come apart, in `report_groups`.
- **The configuration.** It reads the bind address, the allowed hosts, whether to hide the owner summary, where the shared token is stored, whom it serves, and each person's own token and grants under the operators settings.
- **The command line.** The process that starts the dashboard re-reads who it accepts every ten seconds (the people with their own tokens, the stored shared token, the allowed hosts, and the operators a forwarded name may resolve to) and replaces each set whole, so a change takes effect from the next request. The address and port are fixed for the dashboard's life. That process also supplies what carries out the acts; a dashboard started without it reads only, and says so. `yoyo dashboard address --json` answers the one dashboard's port, its secret, the build and when it started, or that it is not serving the one dashboard and why; it is refused to every process the harness launched for a role.

## Where its code is

The dashboard folder under the code folder. The server file holds the request checks, the routes, and the page shells; the acts file holds persons, grants and the four acts. The file that builds the readings in the background is described in [Dashboard readings](dashboard-readings.md#where-its-code-is). The files for the tokens, readiness, sharing the port between builds, and the one dashboard are described in [the part on tokens, readiness and the one dashboard](dashboard-tokens-and-the-one-dashboard.md#where-its-code-is).

## How to test it

Run the Go tests for the dashboard folder. The folder holds tests covering access, acts, the backlog, delivery, documents, the page, problems, readiness, the server, the readings, a run that cannot be read, work without a recorded trace, pages under the address they were served from, and serving the one dashboard, and a test server folder; none of them was read for this description. Tests can replace the waiting function, so the reading clocks are tested without real waiting.

The page's layout is checked in a real browser by the tests under the browser folder. [Running the dashboard's browser tests](../guides/running-the-dashboards-browser-tests.md) says how to run them and what each test file checks. Inside a developer run's sandbox, `make dashboard-browser-one-process` runs them with Chromium as one process, as the developer's own evidence; the harness's `make dashboard-browser`, outside the sandbox, is the run that decides a change.

## Known traps

- The traps on a reading that stops being built, is not ready yet, is old or runs too long, and on what the standing leaves out of an ended run's record, are in [Dashboard readings](dashboard-readings.md#known-traps).
- The traps on the readiness port, a shared token taken out of its store, a person refused binding, and a secret from before a restart are in [the part on tokens, readiness and the one dashboard](dashboard-tokens-and-the-one-dashboard.md#known-traps).
