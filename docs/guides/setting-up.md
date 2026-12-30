---
id: setting-up
kind: guide
title: Setting up, and checking the installation
covers:
    - internal/cli/setup.go
    - internal/cli/doctor.go
    - internal/cli/home.go
    - internal/cli/stateroot.go
    - internal/doctor
    - internal/dolttool
    - internal/home
    - internal/beads/trackerserver.go
    - internal/supervise/trackerserver.go
    - internal/runstate/homemigrate.go
checked_at: 2639bbe3f810bb99ab6c78db0215b2a2fc866f23
built: built
parent: supervisor
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-30T05:25:31.346063Z
    reason: 'Document upkeep at 779c822a: the guide said a dashboard with a keychain or file token missing from its store is a warning, but where the dashboard serves the one dashboard alone (services.dashboard.serve: machine, stated or by default) yoyo doctor reports it OK and says no token is needed. States that exception and the service:dashboard:serve line; nothing else in the section changes.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-30T05:25:31.346063Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 154, for document-154.1 under the automatic approval policy
---
# Setting up, and checking the installation

Part of: overview > supervisor

This guide is for someone installing the product, or finding out why it cannot run work. It answers what `yoyo setup` does and that running it again is safe; what `yoyo doctor` looks at, how to read its findings, and which of them stop work; where the harness's own dolt and the tracker's server come from; which provider login the harness accepts; and where the harness keeps its state, how to move it, and how to move it into the machine home.

## Setting up with `yoyo setup`

`yoyo setup` walks a project to an installation that can run work, as
questions: the tracker, the configuration, the checks read from what the
repository already declares, the tracker's sync remote, the index at the door of
each artifact home, the starting overview at the top of the document tree
(`docs/overview.md`, written only where no file is there, and never into a
repository a configuration kept outside it describes unless the project keeps
its intent in a companion intent repository), the optional offer of
[reporting into Slack](reporting/reporting-into-slack.md#reporting-into-slack), and, on macOS,
[keeping the factory's folders out of Time Machine](#keeping-the-factorys-folders-out-of-time-machine) and the
[launch agent](starting-and-stopping.md) that starts the product
with the machine, ending with `yoyo doctor`. Everything it does is something you could have typed, and it
asks before each step.

It changes nothing that is already there — a configuration that does not load is
handed back rather than regenerated, a sync remote the tracker already holds
keeps pointing where it points, and a Slack token already stored is left alone —
and it keeps no record of its own, which is what makes running it again safe:
every step looks at the installation first, says what was already true, and
resumes an interrupted setup where it actually got to rather than where a record
claims. `--yes` answers every question with the answer it proposes; the one
prompt it cannot answer for you is each Slack token, which waits for you to paste
it, does not show it, and writes it to a file in the services folder that only
you can read. Setup writes nothing to the login keychain. `--json` on its own asks nothing and changes nothing: it
reports the same steps machine-readably, saying what is already true and what
would still have to be done. `yoyo setup --yes --json` carries a walk out with
nobody at the terminal, and leaves the Slack token step, and only that step, to a
walk somebody is watching.

This sets up one factory: one harness working on one product. To run several
factories on one Mac as a set, set each one up this way first, then follow
[setting up the director](setting-up-the-director.md), which takes a new Mac
from nothing installed to every factory on one page, and says how to check it
and how to turn it off.

## Checking the installation

`yoyo doctor` answers one question — can work actually run here — and answers it
before anything is spent rather than at the point a run discovers it cannot:

```sh
yoyo doctor            # everything it looked at, healthy or not
yoyo doctor --quiet    # only what is wrong
yoyo doctor --json     # the same findings, for something automating the repair
```

It looks at the `yoyo` on your `PATH` and whether it is the build you think it
is, Git and whether this project is a repository with something to branch from,
the tracker and whether it answers *here*, the configuration — and whether the
repository's own `.gitignore` keeps it from every clone and worktree (see
[when the repository ignores the configuration](configuration/setup.md#when-the-repository-ignores-the-configuration)) — the deterministic
checks and whether this machine can run the programs they name, Node where the
product ships the dashboard — whose page only Node can draw, so a machine
without it fails the page's render check rather than passing quietly — each provider
your agents name — installed always, and authenticated where the harness has an
adapter that can ask, which today is Claude Code — whether a provider key is
exported in this shell, which is an authentication the harness no longer
carries, whether every agent runs on
one model with nothing to fail over to, forge access when the project publishes,
when reporting is on, this project's own Slack secrets and the sink that is
supposed to be using them, whether the document tree has its overview
(`overview`) and whether a document landing runs `yoyo artifact check`
(`document-checks`, naming the line to add to `document_checks`) — both
warnings, since neither stops a run — and each part the [`services`](configuration/configuration-services.md#services)
section declares — off, on with what it needs stored, or on with it missing.

**Every finding that is not healthy carries a remedy, and a remedy is a
command.** That is the whole difference between this and a status listing: what
it prints under a problem is what to run. `--json` carries the same findings with
the same remedies, which is what [the setup and repair
prompt](../../skills/yoyo-setup/SKILL.md) has your own agent session act on rather
than parsing any of this.

```text
yoyodyne cannot run work: 2 problems, and 1 warning worth knowing about

problem  tracker                bd is installed and this project has no tracker store yet
                                fix: bd init
ok       checks                 4 checks configured, and every command resolves here
problem  provider:claude-code   claude is installed but not authenticated, so every agent invocation would be refused
                                fix: claude auth login
warning  slack-sink             no sink is running for this product, so nothing is being reported
                                fix: SLACK_BOT_TOKEN="$(cat …/services/secrets/yoyo-slack-bot.yoyodyne)" …
```

Findings come in the order you would fix them in — the tools, then the project,
then what the project turns on — rather than worst first, because the first
problem in the list is usually why the ones under it are problems too. `--quiet`
drops the healthy ones and changes nothing else.

The configuration finding is one of two the same way. A project with no
configuration is told to run `yoyo init`. A configuration that is there and does
not load is somebody's edit, which `yoyo init` refuses to write over and
`yoyo init --force` would delete, so its remedy opens that file in your editor
instead, and the detail says why it does not load. Where `YOYODYNE_CONFIG` names
a file that is not there, the remedy is to unset it.

The tracker finding above is for a project with no tracker store yet. Doctor
asks `bd stats` through the harness's own tracker client, so it reaches the
store exactly as the scheduler does, through the tracker's server with its
settings in bd's environment where the supervisor runs one. Where a store is
there and still does not answer, the finding says so, with bd's own words and
how the store is reached, and its remedy is `bd doctor`: it never offers
`bd init` over a store that exists, and `yoyo setup` never runs it there.

A machine with no
`bd` on it at all gets the other, and its remedy is the tracker's own installer,
fetched from [the one home Beads has](https://github.com/gastownhall/beads):

```text
problem  tracker                bd is not installed, and every role reads and writes the tracker
                                fix: curl -fsSL https://raw.githubusercontent.com/gastownhall/beads/main/scripts/install.sh | bash
```

That is the same repository the README, the install script, and the getting-started
walkthrough send you to, and it is deliberately not a `go install` line: the
tracker moved to that home from `steveyegge/beads` and its released modules
still declare the old path, so `go install` of a path under the new home fails
on the mismatch, and a bare `go install` of the old one takes a build its own
documentation calls unsupported — which is what turned every pull request here
red once. [The diagnosis](../history/diagnoses/yoyodyne-ifd-125-6-beads-home.md)
has the evidence. `yoyo setup` hands you the same command, since setup does not
install `bd`.

### The harness's own dolt

The tracker's server mode needs a `dolt` program, and the harness uses only a
copy its own setup installed: `yoyo setup` offers to download dolt 2.7.6 and put
it at `tools/dolt` in the state directory, beside a record of what it installed.
It refuses, and writes nothing, where the download does not have the checksum
this build holds for the platform. Builds hold checksums for darwin and linux, on
amd64 and arm64. On any other platform nothing is downloaded, and `yoyo setup`
and `yoyo doctor` say dolt cannot be installed and print the command that lists
the published checksums.

`yoyo doctor` reports under `dolt`, as a warning, a copy that is missing, at
another version, or not the file setup installed, naming the version wanted. It
does not start `dolt` and does not look at one on your `PATH`. Until the copy is
installed the tracker's store is opened directly, as it always was, and no run
stops.

### The bd script in front of bd's hooks

This repository's Git hooks, in `.beads/hooks`, each run `bd hooks run` with
the hook's name, so every commit, `git worktree add` and merge here would run bd
outside the harness's turn at the tracker. The supervisor writes a small script
named `bd` at `tools/path/bd` in the state directory as it starts, before any
part of the product, and looks again every five minutes, writing it again if it
differs. The script holds where the real bd is and the repository's shared Git
folder. Run by one of bd's hooks in this repository it does nothing; any other
call, and a hook in any other repository, goes to the real bd unchanged. Every
process the harness launches has `tools/path` first on its `PATH`, and the
harness's own calls to bd step past the script, including a `yoyo` started
inside a hook such as `yoyo tracker export`.

`yoyo doctor` reports under `bd-script`, as a warning, a script that is
missing or that says something other than what the supervisor would write, with
`yoyo start` as the remedy. Until it is there, bd's hooks run as they always
did, and no run stops. A bd you run yourself in a shell is not affected: your
shell's `PATH` does not have the folder.

### Keeping the factory's folders out of Time Machine

The factory writes and deletes many gigabytes an hour, and each of Time
Machine's hourly local snapshots keeps every file deleted after it was taken for
about a day. So on a Mac that has `tmutil`, `yoyo setup` offers to exclude from
Time Machine the four folders that churn: the run checkouts folder, the scratch
folder and the shared build cache folder (`scratch` and `cache` in the state
directory), and the harness's own `yoyodyne` folder in the system temporary
folder, where its checks get their temporary folders. It uses
`tmutil addexclusion`, which needs no administrator password. A folder no run
has made yet is left for the next `yoyo setup`, and a folder `tmutil` refuses is
said, with the command to run yourself, and setup goes on.

`yoyo doctor` reports under `time-machine`, as a warning, each of those folders
that is not excluded, with the `tmutil addexclusion` command as the remedy, and
says in the detail how many local snapshots the disk holding the state directory
has and the date of the oldest. `tmutil` reports no size for them, so neither
does doctor. The mark is kept on the folder itself, so a folder that is removed
and made again is reported until setup marks it again. When the disk with least
free space is under `execution.disk_low_free_gib`, the low disk space problem
`yoyo status` prints also ends with how many local snapshots that disk holds and
the date of the oldest, read the same way. On a machine without `tmutil`, none
of these commands says anything about Time Machine.

### The tracker's server

bd opens the tracker's store afresh for every command. The supervisor can
instead run one server that keeps the store open (`dolt sql-server`, from the
harness's own dolt), and every tracker command the harness makes is then answered
through it. dolt always opens a network port on this machine, so the server is
reached with a password, kept in a folder every session the harness starts is
refused ([the environment a check runs in](configuration/check-environment.md#the-environment-a-check-runs-in)). That a real dolt 2.7.6 refuses a
connection without the password and leaves no secret under the store is
recorded in [the check against a real dolt](../history/diagnoses/yoyodyne-real-dolt-check.md).
No configuration key turns the server off; until the harness's own dolt is
installed, the supervisor starts none and records why.

- The supervisor starts the server, starts it again if it dies, and moves it onto
  each new build. `yoyo stop` stops it after every other part. It is started and
  stopped only once the harness's own tracker commands in progress have finished.
- It listens on 127.0.0.1 only, on a port picked each time it starts, and refuses
  a connection without its password. Everything that lets a program in is in
  `services/tracker-server-<product>` under the state directory, made again at
  each start; the server's log is there too.
- Its process number, port, and start time are in
  `yoyodyne-writes/tracker-server.json` in the checkout's `.beads` folder, beside the harness's locks, where
  every harness process that reaches the store reads them. A server is recorded
  as stopped only once its process has ended, and the record keeps that process's
  number so each command checks it. One that will not end is left recorded, and
  no other is started beside it.
- The harness opens the store directly only when that record says the server is
  stopped and its process is gone. Where it cannot tell, a command waits for the
  server up to its own limit and then counts as unanswered. `yoyo stop` settles a
  record left by a supervisor that is not coming back.
- Every tracker command the harness runs, `yoyo doctor` and `yoyo setup`
  included, is given the server's settings in bd's environment, so none of them
  depends on any file bd reads. The supervisor also writes the same lines in
  `.env` in the checkout's `.beads` folder, which Git ignores, for any other `bd`
  on this machine; bd 1.3.4 refuses server and credential settings from that
  file, so on that version a `bd` you run yourself is not sent through the
  server. The server is not started where Git does not ignore that file, or where
  it already says how to reach a server. The lines are taken out when the server
  stops.
- The maintenance rebuild of the store stops the server once it has checked for
  outside processes, and starts it again before letting other commands in.
- Whether the server holds the store, and whether another server nobody
  recorded holds it, is asked of `lsof`, given five seconds on an idle machine
  and more as the machine gets busier, up to ten times. A server just started
  that takes connections on its port is kept, and recorded running, even where
  `lsof` never answered within the thirty seconds it is given to become ready;
  the supervisor says so in its log. Before a stop, a lookup that does not
  answer is asked again, for up to four lookups' time, and the stop is refused
  only if none answers.

`yoyo status` (the `Tracker:` line) and the dashboard's header say how the store is
reached: through its server and since when, opened directly and why, or waiting
for the server. `yoyo doctor` reports under `tracker-store`, as a warning, any
process outside the harness that has the store's files open directly.

A healthy installation says so in as many words, because an empty list of
complaints and a check that never ran read the same. It exits 1 when something
would stop work running and 0 otherwise.

**A warning is not a small problem — it is something about an installation that
works.** The `yoyo` on your `PATH` having drifted from the one you are running is
one. **Every agent on one model, and none naming an alternate** is another, under
`failover`:

```text
warning  failover               every agent runs on one model, opus on claude-code, and none names an alternate
                                a capacity window closing on that model stops every role at once until it lifts, and nothing fails over; set failover.enabled: true and failover.model on each agent …
                                fix: ${EDITOR:-vi} .yoyodyne/config.yaml
```

Nothing about it stops a run today. What it costs is paid the day that model's
window closes: once, the seven-day limit on the one model all five
agents ran on closed with a reset five days off, no agent named an alternate,
and the harness waited the whole window out. [Failover](configuration/recovery.md#serving-a-turn-from-a-permitted-alternate-model)
had shipped, off by default so that each agent's alternate is a choice somebody
made, and this project had never turned it on — a condition that was in the
configuration the whole time and is one line to state. The finding is healthy
once any agent names an alternate, or the agents run on more than one model,
and the healthy line says how far the cover goes.

**Every reporting finding is a warning too**, and deliberately so: reporting is an
observation and never a check work waits on, so a sink you never started, a workspace that is
down, and a token nobody stored all leave an installation that runs work exactly
as it would have. They are still named, in full, with the command that ends each
one — what the exit status refuses to do is fail a machine that works.

**So is every service finding.** Each part the configuration's
[`services`](configuration/configuration-services.md#services) section declares gets a line of its
own — `service:slack`, `service:dashboard`, `service:scheduler`,
`service:maintenance` — saying it is off, or on with what it needs in place, or
on with what it needs missing: the Slack service without this project's two
tokens stored, the dashboard with a `keychain` or `file` token that is not in
the store its entry names. The remedy is the command that stores it, and a
part that cannot start reports nothing or serves nothing rather than stopping a
run, which is why none of these is a problem.

A dashboard that serves the one dashboard alone is the exception on the token.
Where `services.dashboard.serve` is `machine` — stated in the configuration, or
taken by default because the director runs the one dashboard for this machine
home — the dashboard the supervisor starts neither reads nor needs a shared
token, so `service:dashboard` is `ok` whether or not one is stored, and says so.
A dashboard you start by hand serves its own page and still reads the
configured token. Where the dashboard service is on, a second line,
`service:dashboard:serve`, says whom the dashboard serves and why.

**A secret left in the login keychain is a warning too**, under
`keychain-secrets`, on macOS. The harness keeps every secret it holds — the Slack
tokens, the dashboard's stored tokens, each MCP server's credential — as a file
in `services/secrets/` under the state directory, readable by you alone, which
every session the harness starts is refused. Earlier builds kept them in the
login keychain, where any process running as you, a session included, can most
likely read them. The finding names each entry still there; the remedy is
`yoyo start`, because the supervisor's start moves each one into its file, reads
the file back, deletes the entry only then, and says in its log what it moved.
A file anybody else can read is refused and counted as not stored, with the
reason.

**Slack tokens left in `~/.config/yoyo/<product id>/slack.env` are a warning
too**, under `slack-env-file`. Earlier guides offered that file, which is under
your home, where a session can likely read it. The supervisor's start moves both tokens into
`services/secrets/` the same way. Where a file there already holds a different
token, nothing is moved, and the finding names both files and gives the command
that stores the one you want
([storing the two tokens](slack/slack-setup.md#5-store-the-two-tokens-under-this-projects-names)).

**A launchd job outside the product that manages its parts is a warning too**,
under `maintenance-job`, on macOS: the operator's old
`com.yoyodyne.maintenance` job, loaded or installed to load at the next login,
named with its property list and each part it duplicates, read from the script
it runs:

```text
warning  maintenance-job        the launchd job com.yoyodyne.maintenance is loaded, a second manager of the product's parts beside the supervisor
                                it starts, kills, and restarts the scheduler (`yoyo work --watch`), which the supervisor's scheduler child does; …
                                fix: yoyo start
```

The remedy is the verb because the verb is what retires it
([starting the product](starting-and-stopping.md)); the doctor
itself only asks `launchctl` and reads the files.

**A running part whose build cannot read the configuration is named, under
`config-readers`.** The configuration finding says the build making the
diagnosis reads the file; a part of the product started days ago runs the build
it was started from, and a key a landing has added since is one that build
refuses — the whole file, on every read. On one day the effort lines reached
the main checkout at about 11:10 AM Pacific while the dashboard ran a build
from 4:36 PM two days earlier, and the dashboard showed nothing but `field
effort not found in type config.agentDocument` until it was restarted at 1:28
PM; the watch and the installed binary had been checked, and the dashboard had
not. So each long-running part — the supervisor, the Slack sink, the scheduler
(`yoyo work --watch`), and the dashboard — records as it starts which build it
is, which file it reads, every configuration key its build reads, and the
search path it was started with, under
`projects/<product>/state/config-readers/` in the state root, with one record per
process and start time. For the same service and process id, only the latest
startup record is compared: the watch and supervisor keep their process ids
when they restart into a deployed build, and the new account supersedes the
previous build's record. Starting another dashboard keeps the first dashboard
in the comparison while both processes remain running. An instance is live
only while its process is: one that has exited and not been collected, or a
later process given the same number, is not the part
([the copy a deploy replaces](starting-and-stopping.md) says
why), and the supervisor removes the records of instances that are gone. The
doctor reads the
records of every live instance, reads the file each one reads as it stands
now, and names every key in it that part's build would
refuse, with the part, its build, and its process:

```text
warning  config-readers:dashboard  the dashboard service, running build 0364141b2c3d as pid 4242 since 2026-09-26 16:36 PDT, cannot read agents.developer.effort in …/.yoyodyne/config.yaml, so every read it makes of the configuration fails
                                the supervisor replaces the dashboard it runs with one started from the deployed build, ready before the old one stops, once the binary on disk is one that reads every key; a dashboard started by hand is stopped and started again with `yoyo dashboard`, and `yoyo stop` and `yoyo start` restart the product's now
                                fix: kill 4242 && yoyo dashboard
```

The comparison needs nothing of the older build but the list it recorded, so a
newer doctor answers it for a part whose types it no longer has. A key it
cannot read is named once, as the key the decoder stops on, and nothing under
it is looked at. A part whose build leaves out settings it does not know
([a setting a running build does not know](configuration/scheduling.md#a-setting-a-running-build-does-not-know))
is said to go on without them rather than to fail every read. A mismatch on
the scheduler whose build refuses the whole file is a problem, because a watch
that cannot read the configuration chooses nothing; on a scheduler that goes on
without the settings, and on any other part, it is a warning, for the reason
every service finding is. The remedy restarts the part
now; the watch restarts itself into a deployed build between runs, the
supervisor restarts the sink between its passes, replaces the dashboard it
runs, and takes up the deployed build itself after its maintenance pass is
recorded, so on those parts the command is for not waiting. The `kill … &&
yoyo dashboard` remedy above is for a dashboard started by hand; for the one
the supervisor started, the remedy is `yoyo stop && yoyo start`. With nothing mismatched the finding is healthy and names
each running part and its build. A part started from a build older than the
record writes none, and the comparison says nothing about it rather than
calling it current. `yoyo config validate` says the same on its standard error
and under `unreadable_by_running` in `--json`, without moving its exit code,
and `yoyo status` carries each one on its [fourth line](what-waits-on-you.md#the-fourth-line-needs-a-human), as the
harness's move. A landing makes the same comparison against the configuration
as the integrated commit holds it, read from Git rather than from the primary
checkout, which can still be behind the forge's merge. Each running part that
cannot read it is named on the landed item, in a note that opens
`Running parts that cannot read the configuration this landing left:`, and
under `config_mismatches` in the run's
outcome or the sweep's result, so a landing that adds a key names the parts it
leaves behind when the harness records the landing, rather than when somebody
next opens the dashboard. A part that reads a file outside the repository is
compared against that file as it stands, since no landing changed it. The
landing also compares
the shipped templates at the previous and integrated commits. Keys newly
introduced there are compared against every running part's recorded schema,
even when its active configuration has not adopted them. Incompatible parts
are named separately, with their builds and the new keys, in a note opening
`Running parts that cannot read new keys in shipped templates:` and in the
outcome or sweep's result under `template_config_mismatches`. This warns that
adopting the keys would make those builds fail to read the configuration; it
does not say the file they read now is broken. Changing a value or repeating an
existing key on another agent introduces no key. Both comparisons include keys supplied
by YAML merges, with explicit values and earlier merge sources taking precedence.
When the forge queues a merge, both comparisons wait for confirmation that it
landed. Reconciliation then makes them before settling the item, using the
run's recorded previous revision and the confirmed merge commit, even if
another change has since advanced the target branch. Every comparison is
saved on the run before attempting to record its finding on the item, including
any failure reading the configuration or template. If that write fails, the
saved comparison remains an outstanding delivery for the next sweep, even if
an immediate landing has already settled its item and removed its worktree.
`yoyo status` names that delivery under **Waiting on the harness**, with the
recording failure; `yoyo reconcile` retries the saved account without replacing
it with a comparison of services or files that changed afterwards. A queued
merge keeps its item settlement outstanding until delivery succeeds. A merge
whose confirmation failed is compared when a later sweep confirms its
publication.

It changes nothing. Nothing here installs, authenticates, restarts, or edits a
configuration, and no credential is ever printed. Whether a secret is stored is
asked by looking at its file and its folders, held to the checks the part that
uses it makes, without opening the file; the keychain is asked only whether an
entry is there. The one exception is `~/.config/yoyo/<product id>/slack.env`: it
is read to see whether it still assigns a Slack token, and where it assigns both,
the two Slack token files in `services/secrets/` are read to compare them with it.

The two checks worth calling out are the ones that catch an installation that
was working and stopped. **A long-running sink is started from a binary that
keeps moving underneath it**, so the build that is reporting and the build that
is installed drift apart with no event between them — nothing fails, nothing is
logged, and the milestones added since it started are simply never posted, which
in a channel reads as a quiet week. The version is asked first, because that is
what you installed by; the revision behind it is asked second, because on a
harness developing itself the version cannot answer at all. Every unreleased
binary reports the same version, so a sink started last week and the binary
diagnosing it compare as identical — a clean report over exactly the drift being
looked for. Two revisions are two places in one history, so where the versions
agree and the revisions do not, the revisions settle it; and where there is no
pair of revisions to compare, the finding says the comparison was not made rather
than reporting the versions agreeing as if it had been. And **on a machine running more than one
harness, "a Slack token exists" is true for all of them and right for at most
one**, so what is checked is this project's own pair under names that carry the
product, and whether the sink that is running was launched with them. See
[Reporting into Slack](reporting/reporting-into-slack.md#reporting-into-slack).

A stopped sink is the one finding here you need not act on by hand.
`yoyo slack ensure` starts one if nothing is reporting for this product, from
this product's own token files, and does nothing when a sink is already
running. With the Slack service enabled in the
[`services`](configuration/configuration-services.md#services) section, that is what
[`yoyo start`](starting-and-stopping.md)'s supervisor does for the
sink — the same lease-checked start, made again whenever the sink dies, within
the supervisor's bounds — so on a product that has been started the finding
clears itself. The drift above clears itself the same way there: the supervisor
[moves the sink onto each build deployed over it](starting-and-stopping.md). The verb is still there for a product nobody has started, and
for a pass of your own. `yoyo doctor` only diagnoses — it changes nothing, and
starting the sink is the other command's job.

### Which provider authentication is supported

**A provider authenticates by its own login, held in its provider home.** That
is the one authentication an invocation the harness makes receives: `claude auth
login`, `codex login`, or — for a pooled account, which has a home of its own —
the same login with that home named, which is the command the `account:` finding
hands you.

**A key exported in a shell is not it.** `ANTHROPIC_API_KEY`,
`CLAUDE_CODE_OAUTH_TOKEN`, and `OPENAI_API_KEY` each read as a credential, and
every process the harness launches is given an environment built from an
allowlist with credentials dropped from it — so none of the three reaches a
provider invocation, a check, or a Git command. It used to: before
the allowlist, an invocation inherited the harness's whole environment, so a
key in a shell profile authenticated every one of them. An installation relying
on that does not degrade when it stops working; the provider refuses its next
run.

So the state is named before that run happens, under `provider-authentication`:

```text
warning  provider-authentication  ANTHROPIC_API_KEY is exported here and reaches no invocation the harness makes
                                  every invocation is built from an allowlist and a name that reads as a credential is dropped from it, so an installation authenticating a provider this way is refused by that provider rather than degrading; provider authentication is the provider's own login, held in its provider home
                                  fix: claude auth login
```

It is a **warning** rather than a problem, by the question this command separates
the two with. A key exported beside a provider that is signed in stops nothing —
the login is what authenticates and the key is dead weight. A key exported
*instead* of one stops everything, and that is already the `provider:` finding's
problem; naming it twice would count one broken installation twice. Read the pair
together: `provider:claude-code` saying the provider is not authenticated, with
this beside it, is the whole story — you can run `claude` in your own shell, and
the harness cannot.

Two other surfaces say the same thing, so it is not only found by somebody who
thought to run a diagnosis. `yoyo config validate` says it beside the validity
answer, on standard error, without changing the exit code, and carries the
variable names under `provider_keys` in its `--json`. And `yoyo slack` says it
once when the sink starts — the shell that starts a sink is usually the shell the
harness was started from, and that process is the one an operator leaves running.
All three name the variables and never their values.
[The environment a check runs in](configuration/check-environment.md#the-environment-a-check-runs-in)
is where the allowlist itself is stated.

### Where the state is, and moving it

Everything the harness records — runs, conversations, worktrees, reports, the
pause below — lives under one directory outside the repository, the state root.
It is `YOYODYNE_STATE_HOME` where a shell exports it, otherwise the
`state_root` in this machine's `~/.yoyodyne/machine.yaml`, otherwise
`$XDG_STATE_HOME/yoyodyne`, otherwise the machine home, `~/.yoyodyne`. Where
`~/.yoyodyne` does not exist, or holds only `machine.yaml`, and the earlier
builds' default does (`~/Library/Application Support/Yoyodyne/state` on macOS),
the earlier one is kept, because that is where the state is; nothing moves it on
its own, and [`yoyo home migrate`](#moving-into-the-machine-home) is what does.
A `machine.yaml` left in `~/.config/yoyodyne`, where earlier builds read it, is
read while `~/.yoyodyne/machine.yaml` does not exist, so the home it names is
not lost before the migration moves the file.

Inside it, each project has a directory of its own, `projects/<product id>/`,
holding `repository.json` — which repository the id is bound to — and the
project's `state/` and `worktrees/`, with the configuration and its personas
beside them where the repository does not carry its own. The operator's pause
and the provider accounts are at the top, because they serve every project.
`yoyo project list` names every project directory, what it is bound to, and
whether that repository is still there; a start from a second clone, from
another product using the same id, or against a bound repository that has gone
refuses and names `yoyo project bind` or `yoyo project rename`, which
[the configuration guide](configuration/finding-the-configuration.md#a-product-id-names-one-repository-on-the-machine)
describes. Every part of the
product resolves it the same way, and it is never set in the project's own
configuration; [`state_root`](configuration/finding-the-configuration.md#where-the-harness-keeps-its-state-state_root)
is the whole of the setting. `yoyo doctor` says which directory it is and which
of those four put it there, under `state`:

```text
ok       state                  the durable records live in /Users/you/.yoyodyne, from default; the marker in /Users/you/src/example/.git/yoyodyne/state-root agrees
```

The first process that opens the root for a product records it in
`yoyodyne/state-root` in the `.git` folder of the product's checkout, and from then on a
process that resolved a different root refuses to start rather than keeping a
second, divergent copy of the product's state. The refusal names both roots,
the layer the new one came from, and the marker. The usual cause is a shell
or a launch job carrying a `YOYODYNE_STATE_HOME` the rest of the product does
not have. Unset it, or correct the setting, and the refused command runs.
`yoyo doctor` reports the same disagreement as a problem before anything
refuses. The refusal and the finding both say which process recorded the
marker and when — its process id, its command line, and the moment, kept
beside the marker in `yoyodyne/state-root.writer` in the same `.git` folder — so a marker you did
not expect can be traced to what wrote it. A marker recorded before that was
kept says it names no writer, and gives the marker file's own time.

**A marker naming a root that no longer exists is stale, and one command
clears it.** It happens when whatever recorded the marker was working on a
temporary state root that has since been deleted, or when the state was moved
and the marker left behind. There is no state at the root it names, so nothing
is split, but every command from the checkout still refuses to start until the
marker is replaced. The refusal says the root is gone and names the command,
and `yoyo doctor` gives it as the remedy under `state`:

```text
problem  state                  this checkout's state-root marker names /private/var/folders/…/deleted-root, which no longer exists, so every command from here refuses to start
                                fix: yoyo state-root rebind
```

`yoyo state-root rebind`, run from the product's checkout, records the root
this shell resolves in the marker's place, and says what it replaced and who
had recorded it. It replaces only a marker whose root is gone: a marker naming
a root that is still on disk is the product's state, and rebind refuses it with
the same refusal as every other command, because moving off state that is there
is the deliberate move below. A marker that already agrees is left as it is.

No test writes a marker into a real checkout. Inside a test binary the harness
refuses to record one anywhere outside the temporary directory, so a test that
ran a command against this repository's own configuration fails instead of
leaving the primary checkout's `.git`, which every worktree of it shares,
holding a marker that names a deleted temporary directory.

Moving the state on purpose is four steps, in this order:

```sh
yoyo stop                                   # nothing may be writing while it moves
mv "$HOME/.yoyodyne" /Volumes/work/yoyodyne-state
mkdir -p ~/.yoyodyne && printf 'state_root: /Volumes/work/yoyodyne-state\n' > ~/.yoyodyne/machine.yaml
yoyo state-root rebind                      # in the product's checkout: the old root is gone now
yoyo start
```

Another product on this machine shares the root unless it is moved too. Each
product keeps its records under `projects/<product id>/state/` (under
`products/<product id>/` in a root the earlier builds laid out, which is read
that way until it is moved), each product's checkout has its own marker, and the pause is kept at the root, so on a shared
root one pause stops every product on it. Moving one product's state gives it
a pause of its own. Moving every product's state together keeps one pause, and
that means following the steps above in each product's checkout.

### Moving into the machine home

A build that finds the state in the earlier builds' home
(`~/Library/Application Support/Yoyodyne/state` on macOS) and none in
`~/.yoyodyne` moves nothing on its own: it keeps using the earlier home, says so
once on every command that opens it and on `yoyo doctor`, and names the command
that moves it. A run a deployed build's restart preserved is still where it was,
so the session that comes back re-adopts it. `yoyo home migrate` moves it:

```sh
yoyo home migrate        # from the product's checkout, so its binding is written from it
```

It moves nothing while any run, conversation turn, or recurring pass is in
flight, and says in one sentence which ones and in which product — a run a live
process holds, a turn a live process is taking, the watch session and the passes
it has claimed, the supervisor, the Slack sink. It also moves nothing while the supervisor's
own move of the state is under way — `moving.json` in the earlier home saying
so, or another process carrying out a move — and says which. A `moving.json` from
an attempt that has ended stops nothing; one that cannot be read stops the
migration, with the reason. A run a redeploy preserved, or
one stopped for a restart when its process was asked to stop, has no process
behind it, is not in flight, and moves with everything else. So let the runs
finish, or stop the product with `yoyo stop`, knowing that stopping the watch
session stops the runs it is hosting for a restart — each keeps its claim,
branch, worktree and developer session, and the next `yoyo start` continues
it — and run it again. Once nothing is in flight it moves, in order, each
product's records — runs, the triage docket, collected reports, conversations
and memory, sweep and pass records — from `products/<id>/` into
`projects/<id>/state/`; each external configuration from
`~/.config/yoyodyne/projects/<hash>/`, with whatever was kept beside it, into
`projects/<id>/` for the id the file names; each worktree into
`projects/<id>/worktrees/`, telling Git where it now is with
`git worktree repair` and rewriting the worktree path on the run record that
names it, with the old path kept beside it on the record; the operator's hold,
the provider accounts, the logs, and the record of heavy check places, which is
one record for the whole machine, to the top; and
`~/.config/yoyodyne/machine.yaml` to `~/.yoyodyne/machine.yaml` where it exists.
It writes each project's binding from the checkout it was run from, from a moved
worktree, or from the repository an external configuration names, and any it
cannot is written by that project's next start. It then prints what it moved and
what it left behind, naming each, and leaves a file in the emptied home naming
`~/.yoyodyne`. It points the [state-root marker](#where-the-state-is-and-moving-it)
of every repository bound into `~/.yoyodyne` at the new home before it ends, so
a build from before the machine home, which still resolves the emptied home, is
refused naming `~/.yoyodyne` rather than started there; a checkout whose marker
it could not reach follows the state to its new place on its next command.
The supervisor's move runs these same steps through the same code. Each step
is one or more renames that are made or not, and each first looks for what is
left for it to do, so carrying one out again changes nothing that is done.
`home-move.json` at the top of `~/.yoyodyne` lists the seven steps and marks
each done as soon as it is; while it is there every other command, in either
home, refuses to start and names the step not done, so a migration that stops
part way is finished by running it again, which says it is finishing it. A step
that fails is tried again after one, five and fifteen minutes, saying when on
standard error; what it could not move is marked `NOT MOVED`. If it fails a
fourth time, every step already done is taken back, latest first, each as a
rename: worktrees go back to their old paths and are repaired there, and each
rewritten run record gains a second note restoring its old path. Then
`home-move.json` is removed, `moving.json` is left as it is, because it keeps
the supervisor's earlier attempts to move, the state is where it was, the
command exits 1, and one warning report goes to the development manager naming
the step, its error, and both homes. If taking the move back fails too,
`home-move.json` stays, so nothing starts in either home; one critical report
goes to the development manager naming the step, both homes, and what each
holds, and once the cause is mended `yoyo home migrate` finishes the move. No
step deletes anything: what the earlier home held is in one of the two homes
however the move ends. A home `state_root` or `XDG_STATE_HOME` names is laid out the new way where
it stands, and `YOYODYNE_STATE_HOME` set in the shell keeps the migration
deferred: the command refuses rather than move a home that shell chose.

**Stop a dashboard you started by hand before migrating.** `yoyo home migrate`
cannot see a dashboard started with `yoyo dashboard`, because it holds nothing
the in-flight check reads, and one left running goes on reading the earlier home
after its records have moved. The command says so before it moves anything.
The product's own dashboard is a part of the product: the supervisor is in
flight while it runs, so `yoyo stop` stops both before the migration moves
anything. A dashboard you started by hand is yours to stop; start it again
afterwards and it reads the machine home.

**Do not create `~/.yoyodyne` by hand before migrating.** The harness uses the
earlier home only while `~/.yoyodyne` does not exist, or holds nothing but
`machine.yaml`, so creating it for any other reason points the next start at an
empty home, and every product starts as if it had no history. If that has
happened, move whatever was put there aside, so that it holds at most
`machine.yaml`, and the next start is back on the earlier home; then run the
migration.
