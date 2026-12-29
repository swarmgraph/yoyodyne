---
id: one-dashboard
kind: design
title: One dashboard for every factory on the machine
supports:
    - director-goals
built: partly built
parent: dashboard
status: active
revision: 11
changed:
    action: amended
    by: architect
    at: 2026-12-29T16:23:13.53624Z
    reason: Build piece 9 of the one dashboard is being built in the change that stops an act being sent to a factory twice (yoyodyne-jmj3m). The section described sending any failed request again as what the code does. It now says which change builds the rule, and that the old behaviour is that of a build without that change, so it is true before and after the change lands. It also names the command that shows another role's conversation. The design is marked partly built, because its earlier pieces are on main. No rule changes.
approved:
    policy: approvals.designs
    revision: 11
    by: harness
    at: 2026-12-29T16:23:13.53624Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 104, for document-104.1 under the automatic approval policy
---
# One dashboard for every factory on the machine

Part of: overview > dashboard

The operator asked on December 22, 2026: "Ideally, I'd like to have just one dashboard process running that can serve all of the factories running on a single machine." This design gives him one dashboard to open and sign in to, at one address, showing every factory the [director](director.md) covers. It answers the design item for the one dashboard (yoyodyne-kxhz3) in the director epic (yoyodyne-47vxq), and serves the director goal: the state of every factory in one place, with each factory keeping its own intent, roles, tracker and approvals.

It stays inside what [the v1 non-goals](../product/goals/v1-non-goals.md) allow a dashboard: it is local, not hosted, keeps no work state of its own, and the only acts it carries are the operator's own decisions, recorded by each factory exactly as its command line records them. Every rule of [the dashboard design](dashboard-design.md) under Web security holds for it unchanged.

## What the operator gets, and what runs behind it

One address, one sign in, one menu of factories. Behind it there are two kinds of process:

- **The one dashboard,** a process of the director's own binary, the only one that listens where a browser can reach it. It draws the home page and the document tree page itself, from the director's own readings, and passes every request for a factory's pages to that factory.
- **Each factory's own dashboard,** the code that serves its pages today, still started, stopped and moved onto a new build by that factory's supervisor as [the operating rules](../product/operating-rules.md) require. Where the factory is set to serve the one dashboard, it listens only for the one dashboard, on a loopback port the browser is never told, and answers only requests that carry the secret it made at its start.

One process holding every factory's reading code was rejected. It would read every factory with one build's code, which breaks the operator's decision that the director reaches a factory only through that factory's own commands, and it breaks outright for a factory that runs a binary it built itself, whose records may already differ from the one dashboard's build. One process running a factory command for every reading was rejected too: the spend and delivery readings price every event log each time, and running them as fresh commands for every factory every minute would cost far more than each factory's dashboard keeping its own readings as it does now.

## 1. The pages, and switching between factories

**The menu.** Every page of the one dashboard carries a bar at the top with one menu. Its first entry is All factories, the home page. Below it is one entry per factory the director covers, each its name followed by its state in words as `yoyo director status` judges it, such as "shop: Working" or "blog: Stuck". Choosing a factory opens that factory's own main page. The page the operator is on is marked, in words as well as by emphasis, so it survives a terminal or reader that shows no emphasis.

This keeps the operator's suggestion of a menu at the top of the home page, and makes two changes to it. It is on every page, so he can move from one factory's page to another's without going home. And it shows each factory's state beside its name, so a factory that has stopped or is stuck is seen without opening it.

**The home page, All factories.** One block per factory, in the order `yoyo project list --json` gives: its name, its state in words, its four status lines in brief exactly as the factory prints them, how many decisions wait on the operator there, when it was read, and a link to its main page. It is drawn from the director's own readings, `yoyo director status --json` and `yoyo director waiting --json`. The page asks for them every 30 seconds while it is open, and is answered from the reading the one dashboard holds in memory, which it reads again only as section 7 says.

**The document trees page.** The first page the item asks for. It shows every factory's document tree, drawn from `yoyo director documents --json` (section 13 of the director design), read when a page first needs it and held for five minutes as section 7 says. Each factory's tree is drawn from that factory's own answer; a factory whose tree could not be read shows the reason. Opening one document goes to that factory's own page for it.

**A factory's pages.** Every page a factory's own dashboard serves today, its main page, backlog, delivery, Design Documents and the page for one document, is shown as that factory draws it, under the address `/factories/<name>/`. The one dashboard changes nothing in it.

**How the bar reaches a factory's page.** The factory's own page draws it. A factory's page served under `/factories/<name>/` knows it is (section 2), and its page script then asks the one dashboard, at the root of the same address, for the reading the one dashboard's own pages already use, `/api/view?page=` followed by the page's own address, sending the token it already holds in the Authorization header. That reading already answers for a factory's address, with the menu, each factory's state and which page is marked. The script draws the bar from it at the top of the page, and adds the factory's own build, which it knows itself (section 4). The request goes to the one dashboard and not the factory, because a factory's own readings sit under `/factories/<name>/` and nothing under the root's `/api/` is forwarded. Served on its own port, as under `own`, the page draws no bar. Where the reading fails, the page draws a bar saying in words that the menu could not be read, with the error, and the factory's page itself still works.

This is a change in `internal/dashboard`'s page scripts, taken up by each factory on its next build, and it is built in build piece 5 (yoyodyne-kv61i) beside forwarding. A factory whose build is older than that change shows its pages without the bar; the operator reaches the menu by going back to All factories.

Two other ways were rejected. Changing the forwarded page to put the bar in breaks the rule that the one dashboard never reads or changes the body of a forwarded answer, which keeps it from deciding anything about a factory's page and keeps it out of each factory's markup. Showing the bar only on the one dashboard's own pages loses the reason the bar is on every page: moving from one factory's page to another's without going home, and seeing a stuck factory without opening it. A frame around the factory's page is not possible, because each factory's page forbids being shown in a frame, and that rule stays.

## 2. Reaching a factory's own dashboard

A factory's own dashboard is reached through the factory's own command, as the director reaches every factory:

- **Where it listens.** The factory runs `yoyo dashboard address --json`, a new command in each factory, through the director's one way of reaching a factory. It answers the loopback port its dashboard listens on for the one dashboard, the secret it made when it started, its build, and when it started, or that its dashboard is not serving the one dashboard. The command is refused to every process the harness launched for a role, as `yoyo dashboard token` is. The one dashboard keeps the answer in memory only, and asks again when a request is refused or the port does not answer.
- **Forwarding.** A request for `/factories/<name>/...` is sent to that port with the rest of its address, its body unread and unchanged, and the factory's secret in the Authorization header in place of the browser's token. The one dashboard reads only the status of the answer, never its body, and hands the answer back as it came.
- **Which address is judged.** Every decision the one dashboard makes about a request (which factory it names, whether it is a page or a reading, and so whether it needs a token) is made on the same address the factory will route on. The factory routes on the decoded address, so the one dashboard judges the decoded address too, never the address as the browser wrote it. It refuses, as a bad request and with nothing forwarded, any request whose address could read differently once decoded or cleaned: an encoded slash or backslash (`%2F`, `%5C`) anywhere, a `.` or `..` part, two slashes together, or an address that does not decode cleanly, such as a `%` not followed by two hexadecimal digits. Any other spelling, such as `%61` for `a`, is accepted and judged on its decoded form. What it forwards is the decoded address it judged, encoded again in one standard way, so the factory receives exactly the address that was checked. The factory's dashboard keeps all its own checks, its token rules included. Rejected: judging the raw address and forwarding it raw, which let `/factories/<name>/%61pi/standing` pass as a page and reach the factory as the reading `/api/standing` with no token; asking for the token on every forwarded request, because a browser loads pages and their stylesheets without one, so the pages would stop loading, and the two sides would still disagree about what an address names; and refusing every address not written in the standard encoding (December 23, 2026, from the developer's proposal on piece 5, yoyodyne-kv61i), because the decoded address is what is judged and forwarded, so another spelling of it can no longer reach anything the check did not see, and refusing it would refuse the very request this section's test needs to reach the factory.
- **The address without its last slash.** A request for exactly `/factories/<name>`, with no slash after the name, is never forwarded. The one dashboard answers it itself by sending the browser on to `/factories/<name>/`, with any query kept, using a redirect that keeps the request's method (status 308). Without the slash the browser reads the factory's main page as a file in `/factories/` rather than a folder of its own, so the stylesheet, scripts and links the page names relative to its own address would be looked for one folder too high and not found. A name the director does not cover is answered as not found, with or without the slash, and is never redirected.
- **Where the factory keeps its secret.** In its dashboard's folder under the harness's services folder, beside the token it keeps today, which every session the harness starts is refused. A new secret is made at every start, so a secret read before a restart stops working.

The factory's pages find their own readings under the address they were served from, so a factory's dashboard learns, when it serves the one dashboard, that its pages and readings sit under `/factories/<name>/`. Today the pages ask for `/api/...` from the root, so this is a change in each factory's dashboard code, built once in `internal/dashboard` and taken up by each factory on its next build. The redirect above belongs to forwarding (build piece 5) and is tested there: a request for `/factories/<name>` comes back as a 308 to `/factories/<name>/` with its query, and the page it leads to loads its stylesheet and scripts.

The address rule belongs to forwarding too, and its tests are there: `/factories/<name>/%61pi/standing` without a token is refused, and with the operator's token it reaches the factory as `/api/standing`; each refused form above (an encoded slash, an encoded backslash, a `.` part, a `..` part, two slashes together, an address that does not decode cleanly) is refused with nothing forwarded; and for each reading the factory guards, every encoded spelling of its address is treated as that reading.

## 3. Signing in once, and acts reaching the right factory

The operator signs in to the one dashboard with a token of its own, under the same rules as a factory's: in the Authorization header only, never in a web address or a cookie, compared in constant time.

- **The shared token** is made at each start of the one dashboard, printed to the terminal of a person who started it by hand, and published to `director-dashboard/token` under the machine's services folder, with the same file rules the dashboard design sets for a factory's generated token. `yoyo director dashboard token` prints it and is refused to agents. It reads every page and acts on none, as a factory's shared token does.
- **A person's own token** is bound in `director/config.yaml` under `dashboard.people`, by name, kept in the keychain or the services folder and never in the configuration. For now only the operator may be bound, as in each factory.

**An act goes to the factory it is about, and is checked and recorded there.** When the operator approves, declines or asks from a factory's page, the request is forwarded to that factory's dashboard whole, with the name of the person whose own token the one dashboard accepted, in a header only the forwarding sets. The factory's dashboard trusts that name only on a request carrying its own secret, and then checks it against its own operators settings and grants exactly as it checks a person's own token today: a person not bound in that factory is refused there, a decision already taken is refused there, and the act is carried out by the factory's own code and recorded on the factory's own records, naming the person, the `dashboard` namespace and that it came through the one dashboard. The one dashboard decides nothing, takes no act of its own, and keeps no record of acts.

**The headers forwarding sets.** These are fixed here so the forwarding (build piece 5) and the factory's side of it are built to the same names:

- **The person's name** goes in the header `X-Yoyodyne-Person`. Forwarding removes any header of that name the browser sent before it adds its own, so no browser can set it, and leaves it out entirely on a request made with the shared token. A factory's dashboard reads it only on a request whose Authorization header carries that factory's own secret; on any other request it ignores the header, and a request with the secret but no such header is treated as one with the shared token.
- **Host** is sent as `127.0.0.1:<port>`, the loopback address and port the factory's dashboard listens on for the one dashboard, never the address the browser used. The factory's dashboard keeps its own check that Host names the address it listens on, so the check passes for the one dashboard and still refuses every other name.

The tests for both belong to the forwarding piece: a forwarded request arrives with `X-Yoyodyne-Person` set to the accepted person and Host set to `127.0.0.1:<port>`; a browser's own `X-Yoyodyne-Person` never reaches the factory; and a factory refuses an act whose header names a person on a request without its secret.

A request with the shared token reaches each factory with no person's name, so every act it asks for is refused by the factory, as today.

## 4. A factory stopped, broken, or on another build

What each factory's state looks like is decided by the director's reading, never guessed by the one dashboard.

- **Stopped, or not readable.** Its menu entry and home block say so in the director's words. Its pages show one line saying it is stopped or why it cannot be read, and the command that shows more, `yoyo director status`. What is shown comes from the reading the one dashboard holds (section 7), with the time that reading was taken, and from no earlier reading.
- **Its dashboard is down while the factory runs,** or refuses the secret after a restart: the one dashboard asks for the address once more, and sends the request again only as the rule below allows. If that fails too, the page says the factory's dashboard is not answering, with the error, and the home block still shows the factory's state from its status.
- **Its build cannot serve the one dashboard,** because `yoyo dashboard address` is not a command it knows or it answers that it is not serving the one dashboard: its pages say so in those words and give the command that opens its own dashboard, `yoyo dashboard` run in that factory. Its home block and menu entry still show its state, because those come from its status.
- **A different build from the one dashboard.** Nothing breaks, because each factory's pages are drawn by its own build. The bar on a factory's pages names that factory's build, so the operator can see which build drew what he reads.
- **One factory slow or failing** never holds up another: each forwarded request has a time limit of 30 seconds, and each factory's requests are independent.

### When a request is sent to a factory again

Build piece 9 builds everything under this heading, in the change that stops an act being sent to a factory twice (yoyodyne-jmj3m). A build of the one dashboard without that change does what this paragraph describes: `forward` in `internal/machinedash/forward.go` sends any request a second time whenever the first try fails, whatever the failure was. A factory that took an act and then stopped before answering can so be sent it twice. A question could reach the Lead Product Manager twice, or a decision already recorded could come back as refused. The developer on the steps of a message sent from a document's page (yoyodyne-5qju6) reported it. A build with that change follows this rule:

1. **A reading may be sent again once after any failure.** A reading is a GET or a HEAD, and changes nothing.
2. **An act is sent again only when it is certain the factory did nothing with the first.** An act is every other request the one dashboard forwards, which today is a POST. There are two such cases: the factory refused the secret (status 401), which it does before it looks at anything else, and the connection to its port could not be opened at all, so nothing was sent. In both, the address is asked for again and the act is sent once more.
3. **After any other failure the act is not sent again.** The connection may have broken after the act was sent, or the 30 seconds may have run out. The one dashboard drops the address it held, so the next request asks for it again, and answers that it is not known whether the factory took the act.
4. **The second try is judged the same way.** If its connection could not be opened, or the secret was refused again, nothing was done. After any other failure it is not known.
5. **Nothing below this code sends an act again either.** Go's own web client repeats a POST on a broken connection when the request carries an `Idempotency-Key` or `X-Idempotency-Key` header, so forwarding drops both of those from what the browser sent.

**What the one dashboard answers.** Where nothing was done, the status is 502 and the answer is JSON whose `error` says why. Where it is not known, the status is also 502, and the JSON carries `"not_known": true` beside an `error` that says: "It is not known whether shop took this. Its dashboard stopped answering before it replied.", with the factory's own name and the error after it.

**What a factory's page says.** The three places that send an act are `send` in `dashboard.js`, and `sendAct` and `postAsk` in `document.js`. Each treats an act as refused, with nothing done, only when the answer is JSON with an `error` and without `not_known`. In every other failure it does not know: the answer carries `not_known`, the answer is not JSON or breaks off, or the dashboard could not be reached. It then never says that nothing was done or sent. The one rule for reading an answer this way is written once, in a script all three use.

- **For a decision,** the page says that it is not known whether the decision was recorded, and reads the list of what waits again. A decision that was taken is no longer on it. One that is still there can be taken again, because the factory refuses a decision already taken.
- **For a message about a passage,** the page says what [a message sent from a document's page](messages-sent-from-a-document-page.md) gives for this in its section 4, keeps the words in the box, and reads the thread again.
- **For any other question,** the page says that it is not known whether the question was sent, names the command that shows the conversation it was put to, and keeps the words written. That command is `yoyo chat` for the Lead Product Manager's conversation, and `yoyo agent chat` with the agent's name for another role's.

A factory's page from a build older than this ignores `not_known` and shows the `error` after its own word Refused. The sentence in `error` still tells the operator the truth, and the act is still sent only once, because that is decided by the one dashboard.

**Rejected.** Giving every act an identity that each factory remembers, so that sending it twice is harmless: it would add a kept record to every factory for a rare failure, and an older factory would not have it. Never sending an act again at all: after every restart of a factory's dashboard the first act would fail for a reason the operator can do nothing about, though it is certain that nothing was done.

**What a reviewer can check.** With a factory that reads an act and then closes the connection without answering, and with one that reads it and answers nothing until the time limit, the factory receives the act once and the answer carries `not_known`. A reading in the first case is sent twice. With a stale secret, and with a port where nothing listens, the act reaches the right port once and is answered. With both ports closed, the answer has no `not_known`. An act carrying either header named in point 5 reaches the factory without it. In the browser tests, each of the three places, given an answer with `not_known`, one that is not JSON, and no answer at all, says that it is not known, never that nothing was done, and keeps what was written.

**Build piece 9: an act is never sent to a factory twice (yoyodyne-jmj3m).** Everything under this heading: `internal/machinedash/forward.go` and `factorypages.go`, the three places in `internal/dashboard/assets`, and the tests above. It follows the steps of a message sent from a document's page (yoyodyne-5qju6), which changed the same lines of `document.js`.

## 5. Each factory's own dashboard: kept, then retired as a separate address

A factory's dashboard setting gains one choice, `services.dashboard.serve: own | machine | both`.

- `own` is today's dashboard, on its own port, and stays the default until the one dashboard has been checked on this machine.
- `machine` serves only the one dashboard: no port a browser can reach, no shared token printed or published for the factory.
- `both` serves the two at once, for the change from one to the other.

**How the supervisor knows a factory's dashboard has started.** Today the supervisor confirms a dashboard is ready by reading its published shared token and asking `/api/ready` with it. Under `machine` there is no such token, so the supervisor confirms readiness instead with the secret the factory keeps for the one dashboard (section 2), sent to `/api/ready` on the loopback port the factory listens on for the one dashboard. A request with that secret and no person's name has exactly the rights of the shared token (section 3): it reads and acts on nothing, so the check gains no power it lacked. Under `own` and `both` the supervisor keeps using the shared token as now. A secret that cannot be kept safely is reported the way an unsafe token is today, as the file owner's to settle, and is not retried. This is built in build piece 4, with a test that a factory set to `machine` is confirmed ready and publishes no shared token.

Two other ways were rejected. Publishing the shared token anyway under `machine` would keep on disk a credential nothing uses, which is what this setting exists to remove. Letting `/api/ready` answer without any token would add the one page that answers anyone on the machine.

The last build piece makes `machine` the default for a factory in a machine home whose director runs the one dashboard, and `yoyo doctor` says which a factory uses. The factory's own address is then retired: nothing of the factory is lost, because the same code serves the same pages through the one dashboard. A factory may still choose `own`, for example while its build is older than the one dashboard's change.

The one dashboard is started and kept running by a launch agent of its own, installed and removed with the director's watch by `yoyo director start` and `yoyo director stop`, and moves onto a new build the way the watch does. It does not depend on the watch: the watch keeps telling the operator when a factory stops whether or not the one dashboard runs.

**The order piece 6 moves things in.** `director/config.yaml` gains `dashboard.people` in the forwarding piece (yoyodyne-kv61i), and a director build from before that piece refuses a `config.yaml` carrying it, because its loader refuses keys it does not know. A watch still on such a build would then fail to start, and the operator would stop being told when a factory stops. So piece 6 keeps these in order:

1. `yoyo director start` first moves a watch already running onto the build it is run from, and only then installs the one dashboard's launch agent.
2. The watch and the one dashboard are installed from the same binary, never one without the other, so they always run the same build.
3. The guide's section on the one dashboard says to bind a person under `dashboard.people` only after `yoyo director start` has run on the one dashboard's build, and says what an older watch does with that key.

Piece 6's test: with a watch installed from an older binary, `yoyo director start` from the new one leaves the watch and the one dashboard on the same build, and with `dashboard.people` then set, the watch starts and keeps alerting.

Making older builds accept the key was rejected, because those builds have already shipped and cannot be changed. Having the new loader write `dashboard.people` somewhere else was rejected too: a person's binding belongs in the director's one configuration file, beside the rest of what the director is told.

## 6. What it keeps, and what happens on a restart

On disk it keeps its own token file and nothing else. In memory it holds its latest reading of each kind (section 7) and each factory's address, for as long as the process runs. A restart of the one dashboard makes a new token, holds no reading until the first page asks, and asks each factory for its address again; a restart of a factory's dashboard makes a new secret, which the one dashboard learns at its next refused request. Nothing is mended because nothing is kept on disk, and no record of waiting work is added, so [the waiting records invariant](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks nothing of this design.

## 7. How often each factory is read

An open page asked every 30 seconds, and until this section every ask started a new status reading of every factory. Each reading runs every factory's `yoyo status --json`, which costs that factory's tracker store a few seconds of work. On December 25, 2026, tracker listings ran over their 10-second bound while a page was open (yoyodyne-xsqfu). The director's watch already reads each factory only every five minutes because of that cost (`director.ReadEvery`, section 2 of the director design). This section rules that the one dashboard reads a factory no more often than the watch does.

- **It holds its latest reading.** The one dashboard keeps in memory its latest status reading, the one the home page and the menu are drawn from, and its latest reading of the document trees, each with the time it ended and the time it falls due. Every request for a page is answered from the held reading while it is not due. The page still asks every 30 seconds, so a new reading appears on it within 30 seconds of being taken, and each factory's block shows when it was read, as the reading already records.
- **When a held status reading is due.** Five minutes after it ended (`director.ReadEvery`), as a rule. One minute after it ended (`director.ReadAgainAfter`) only where it first finds a factory out of Working or Idle: a factory the reading held before it found in Working or Idle, or did not list. That is judged by the watch's own rule, `director.FirstSeenOut` in `internal/director/watch.go`, which the watch's own schedule uses too. A factory that stays out of Working or Idle is read every five minutes after that, as the watch reads it. So a stop shows on the page about a minute after it is first seen, as the watch tells the operator, and a factory that stays stopped costs its tracker store no more than the watch does. The times and the rule come from the director, never from a number or rule of the one dashboard's own.
- **A failed status reading.** One minute after it ended, every time it fails: the page shows the error and when it happened, and the factories are not read again on every request. A failed reading holds no factory's state, so the reading after it judges every factory as first seen, and a factory already stopped is read once more a minute after that. Holding a failure for five minutes was rejected: the whole status reading fails only when the director itself cannot read the list of factories or their answers, which is rare, and holding the error longer would keep it on the page after its cause had gone.
- **When held trees are due.** Five minutes after they ended, whatever they found.
- **A due reading.** The first request to find a reading due starts one, and every request that arrives while it runs joins it, as requests join a reading under way today. Nothing is held before the first reading after a start, so the first page waits for it.
- **The whole reading, not each factory.** The director's status reading reads every factory in one call, and every factory in it falls due at the same time, so the hold is on the whole reading. Holding each factory apart would need a reading of one factory in `internal/director` and would gain nothing.

**Changed from the first decision.** The decision first recorded on December 25 also let the operator ask for a new reading, at most once a minute per factory. The page has no such control, and adding one would put a new act on the page. The one-minute re-read of a factory first seen out of Working or Idle gives what it was for, seeing a stop soon after it happens, and `yoyo director status` gives a reading at once.

**Changed on December 26.** This section first said a held status reading was due after one minute whenever any factory in it was out of Working or Idle. On this machine some factory nearly always is, so the one dashboard read every factory every minute, more often than the watch, which broke this section's own rule: in the hour from 21:00 PST on December 25 it took 56 readings and 30% of the tracker store's time. The developer on the slow tracker listings fix (yoyodyne-ifd.428.126.4.44) proposed the rule above, and it is built by that fix (build piece 8).

Two other ways were rejected. Showing the watch's own latest readings: the watch keeps only what it has told the operator (`internal/director/alerts.go`), so it would need a new kept record shared by two processes. Slowing only the page's script: each open page or tab would still start its own reading, so the hold has to be on the one dashboard's side.

## What is enforced in code

- The one dashboard listens only on loopback and holds to every rule under Web security in the dashboard design.
- It reaches a factory only through the director's one way of reaching a factory and that factory's own dashboard; it opens no factory's state directory, tracker or documents folder.
- It never reads or changes the body of a forwarded request or answer, takes no act of its own, and writes nothing but its own token file.
- It starts a status reading no sooner than `director.ReadEvery` after the last one ended, or `director.ReadAgainAfter` where that one failed or first found a factory out of Working or Idle as `director.FirstSeenOut` judges it, and a reading of the trees no sooner than `director.ReadEvery`.
- A factory's dashboard trusts a forwarded person's name only with its own current secret, and checks that person against its own operators settings and grants before any act.
- `yoyo dashboard address` and `yoyo director dashboard token` are refused to every process the harness launched for a role.

## What a reviewer can check

- With two factories serving the one dashboard, the menu names both with their states, the home page shows each one's brief status and waiting count, and each factory's pages open under `/factories/<name>/` drawn by that factory.
- The document trees page shows each factory's tree from `yoyo director documents --json`, and one whose tree cannot be read shows the reason while the other shows.
- With a stopped clock and a reader that counts its calls, twenty page requests within five minutes start one status reading; after five minutes the next request starts a second; a reading that first found a factory Stuck, or that failed, is read again after one minute and not before; a reading that finds the same factory still Stuck is read again only after five minutes; and the trees are read again after five minutes and not before.
- A request without a token, with a foreign Host or Origin, or for a factory not covered is refused with nothing of any factory in it.
- Approving a waiting document from a factory's page with the operator's own token is recorded on that factory's records as his act through the one dashboard; the same request with the shared token, or for a person not bound in that factory, is refused by the factory.
- A request to a factory's own dashboard on its one dashboard port without its secret, or with the secret from before its restart, is refused.
- A stopped factory, a factory whose dashboard is down, and a factory whose build has no `yoyo dashboard address` each show the words section 4 gives, and the others keep working.
- No file but the one dashboard's token is written, and a restart of either kind loses nothing.

## Build pieces, for the Lead Product Manager to admit under the director goal

Each is expected at about 300 to 600 changed lines with its tests, except pieces 7 and 8. New code for the one dashboard goes in a new package, `internal/machinedash`, which calls the director's readings without changing `internal/director`, except for the one rule piece 8 moves there.

1. **The one dashboard with its home page and menu.** `internal/machinedash` and `yoyo director dashboard` in a new file of `internal/cli`, adding only its one line to the director commands' list. The loopback listener and every Web security rule, the shared token and its file, the bar with the menu of factories and their states, and the All factories page, from the director's status and waiting readings. Needs director piece 1 and 3, both on main.
2. **The document trees page.** Drawn from `yoyo director documents --json`, as section 1 says. Needs piece 1 here and director piece 10 (yoyodyne-00q5b).
3. **A factory's pages under an address of their own.** In `internal/dashboard`: every page and every reading it asks for found under the address it was served from, with the root unchanged, so a factory's own dashboard behaves exactly as now. Needs nothing.
4. **A factory's dashboard serving the one dashboard.** In `internal/dashboard` and the factory's dashboard command in `internal/cli`: the `serve` setting, the second loopback listener on a port of its own, the secret made at start and kept in its services folder, `yoyo dashboard address --json`, and trusting a forwarded person's name only with the secret, checked against its own operators settings. Needs piece 3.
5. **Forwarding to each factory.** In `internal/machinedash`: finding each factory's address through the director's one way of reaching a factory, forwarding requests and acts whole, a person's own token from `dashboard.people`, and the words of section 4 for a factory stopped, down or on an older build. Needs pieces 1 and 4, and the reaching code moved out by director piece 10.
6. **Running it, and retiring each factory's own address.** The launch agent installed with the watch by `yoyo director start` and `stop`, the move onto a new build, `machine` as the default under section 5, `yoyo doctor`'s line, and the guide's section on the one dashboard. Needs piece 5.
7. **Holding the readings (yoyodyne-xsqfu).** In `internal/machinedash/server.go`: the reading that is dropped once answered becomes one held reading of each kind with the time it ended, read again only as section 7 says, with its times taken from `director.ReadEvery` and `director.ReadAgainAfter`, and the reviewer's check in section 7's line above as its tests, under a stopped clock. Expected about 200 to 300 changed lines with its tests, all in that one file and its tests, so it is not combined with a neighbour. Needs pieces 1 and 2, both on main.
8. **Reading a stopped factory no more often than the watch (yoyodyne-ifd.428.126.4.44).** The watch's rule for the one reading after which a factory is read again in a minute moves out of its schedule into `director.FirstSeenOut` in `internal/director/watch.go`, with no change to what the watch does. In `internal/machinedash/server.go` the held status reading falls due by that rule, judged against the reading held before it, and the time it falls due is set as it ends. Its tests are the reviewer's check above for a factory that stays Stuck. About 180 changed lines with its tests, under the point where pieces are combined; it is already built, approved and in the merge queue as part of the slow tracker listings fix, and work already in flight is not combined again. Needs piece 7, on main.

**What can be built at the same time.** With three developer slots, three can run at once now: director piece 10 (in `internal/director`), piece 1 here (in `internal/machinedash` and a new command file), and piece 3 here (in `internal/dashboard`). They share no file except the one line piece 1 adds to the director commands' list. After those, piece 2 and piece 4 can run at once, beside the remaining director pieces. Piece 5 comes after 1 and 4, and piece 6 last, because it changes the director's own commands and the factories' default. Piece 7 touches only `internal/machinedash/server.go`, so it can run beside any piece but 5, which changes the same file. The validation with two factories on one machine (director piece 9) covers the checks above as well.

## Alternatives rejected

- **One process holding every factory's reading code,** and **one process running a command for every reading:** section "What the operator gets" says why.
- **Forwarding to each factory's dashboard on its own browser address, with its own token.** It would need every factory's shared token in the one dashboard and every factory's address kept open to the browser, which is what the operator wants to stop managing.
- **Choosing the factory by a cookie or a value kept in the browser,** rather than in the address. A cookie on loopback is sent to every port, and a factory chosen out of sight makes a link to a page say nothing about which factory it shows.
- **Only a menu on the home page,** as first suggested. Moving between two factories' pages would then always pass through the home page, and a stuck factory would not show until the menu is opened.
- **Building it into the director's watch.** The watch's first job is telling the operator when a factory stops, with no provider and as little code as possible; a web server inside it would put that at risk.
- **Reading every factory on every ask, or showing the watch's readings,** and **a control to read again at once:** section 7 says why.
