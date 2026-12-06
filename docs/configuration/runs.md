<!--
Landed by yoyodyne-ifd.117.3, tranche 3 of the configuration.md split, with
docs/configuration.md left intact. The links below into ../configuration.md
resolve today, and each points at a section this tranche did not move:

  #recurring-tasks                    -> no row in docs/docs-map.md; it stays
                                         in configuration.md until the map
                                         gives it a home
  #a-developer-slot-that-prefers-a-label
                                      -> this guide's own section, linked back
                                         deliberately (117.4): the replay test
                                         const configurationGuide in
                                         internal/orchestrator/scheduleslots_test.go
                                         reads the developer-slot yaml out of
                                         configuration.md, which still carries
                                         the section, so the sentence under
                                         that heading names that copy rather
                                         than this one. The tranche that
                                         reduces configuration.md to an index
                                         takes the block with it and must
                                         repoint the test at this file, or the
                                         test fails on a heading that is gone.

117.3 retargeted setup.md's #what-init-proposes-for-checks to this guide when
it landed.

"The configuration index ... lists the other guides" below is a forward claim:
configuration.md becomes the index in 117.4.

Scope against docs/docs-map.md: both sections the map's disposition table
assigns this guide — Checks and Scheduling ready work — with their children.
Four of those children have no row of their own, because the table was last
reconciled on 2026-08-24 and the file has grown since: What a developer has to
have run, What a check leaves running, The environment a check runs in, and A
developer slot that prefers a label each sit under a section that has a row, so
each goes where its parent goes, and the map already names the third among the
nine headings it has never seen. Running a work item against the workflow
definition, which follows Scheduling ready work in configuration.md, has no row
and is nobody's child, so it stays there.

Extracted from the docs/configuration.md beside this file, section for section.
Most edits are to links: a relative path out of docs/configuration/ gains a ../
prefix, and a link into a section the split has moved into a guide — one of
this tranche's siblings or an earlier tranche's — is retargeted at that guide. One sentence of prose differs, and it is the
replay-test sentence under A developer slot that prefers a label: in
configuration.md it says the test reads the block "out of this document", which
is true there and false here, so this copy names docs/configuration.md as the
file the test actually reads. Diffing this guide's body against lines 1834-2527
of that file shows those link lines, that sentence, and nothing else.

Size: 758 lines against the map's 343-line budget; the sections themselves
grew after the map's counts were taken.
-->
# Configuring checks, scheduling, and what a run may spend

The gate every run passes before it reaches review or integration, the
environment those commands are given and what they may leave behind, and how
ready work is picked up and how much of it runs at once.

[The configuration index](../configuration.md) lists the other guides.

## Checks

Each entry runs through `/bin/sh -c` in the run's worktree, so shell syntax is
available. A check must be non-interactive and must exit non-zero on failure: a
failing check ends the run before any reviewer is asked and before anything can
be integrated. A check that could not run at all says so instead, and is not
counted as a failure; see [A check that could not run](#a-check-that-could-not-run).
Checks are the project's own — the bundle supplies none — and the
list is replaced wholesale rather than merged.

```yaml
# Go
checks:
  - go test ./...
  - go vet ./...
  - gofmt -l . | (! grep .)

# TypeScript / Node
checks:
  - npm ci
  - npx tsc --noEmit
  - npm test -- --run
  - npx eslint .

# Python
checks:
  - python -m pytest -q
  - python -m ruff check .
  - python -m mypy .

# Java (Maven)
checks:
  - mvn --batch-mode --quiet verify

# Java (Gradle)
checks:
  - ./gradlew --no-daemon check
```

Note the shape of the Go formatting check. `gofmt -l` exits 0 even when it
lists unformatted files, so `gofmt -l .` on its own is not a gate: it reports a
problem and then passes. A check has to turn that output into a non-zero exit,
as above or in a Makefile target. This repository learned it the ordinary way,
by integrating an unformatted file through a green check run.

Prefer the non-interactive, non-daemon, pinned-install form of each tool. A
check that prompts, starts a watcher, or resolves dependencies differently
between runs makes the integration gate nondeterministic.

### What a developer has to have run

The checks above are what the harness runs. What a developer has to have run
itself is decided from them, and it is asked for rather than assumed: every
developer's reply records the commands it executed, and the harness refuses a
change that records none before it spends a suite on it.

Two things are asked, and only the first is universal.

- **The probe.** One execution of a declared check, or of the build step
  underneath it, made in the worktree before anything is changed. Every run is
  asked for it whatever the work turns out to be, and what it answers is whether
  commands run here rather than whether they pass. A probe the developer records
  as `refused` — the command never started — ends the run naming what refused,
  because nothing a developer does to its change fixes an environment that
  cannot spawn a process. A probe recorded as `failed` is the opposite finding:
  the environment works and something else is red, usually the commit the run
  was cut from, so the run carries on and the configured checks report the
  failure with the repair loop behind them.
- **The check run.** The developer's own record of running a check against the
  change it is handing over. This is asked only of a change the declared checks
  would actually read: a change to content nothing here checks submits on the
  probe alone. Demanding a suite run for a change the suite never reads teaches
  padding rather than verification, which is why the line is drawn rather than
  the bar raised.

What belongs in the `detail` of anything but a pass is the message the command
itself printed, rather than a paraphrase of it, because a tool that refuses
often says how to stop refusing and that sentence is the whole value of the
record. The Go build cache defaults under the user's home, which a run's sandbox
does not grant. The harness points `GOCACHE` at `.git/yoyodyne/go-build` and
explicitly admits that path for Codex developers — the developer's own probe
included, as
[the environment a check runs in](#the-environment-a-check-runs-in) describes.
An environment the harness did not make is the project's own to warn about, and
this repository's `make` targets refuse with the redirect named; a developer
copying that refusal into the `detail` puts the fix in the run's record rather
than leaving the next reader to rediscover it.

Which files the checks read is a mechanical question rather than a developer's
judgement, and the answer comes from the checks themselves. This repository
keeps a ledger of what it is made of — every content class, and for each one
either the declared checks that exercise it or why nothing does — and the bar is
read off that, so a class that gains or loses coverage moves what is asked of a
developer without anything else being edited. The ledger is consulted only for a
project that declares the checks it was written against; a project with checks
of its own is asked for the record on every change, which is the stricter of the
two answers and the one that costs nothing to be wrong about.

### What a check leaves running

Every command the harness runs is the leader of a process group of its own, and
that group is killed when the command ends — whether it succeeded, failed, timed
out, or was cancelled. So a check that backgrounds something and exits leaves
nothing behind: the background work dies with the check that started it, and a
cleanup step the check only reaches on its happy path is not what the machine
depends on.

That is the point rather than an inconvenience. A check is a question about the
change, asked and answered inside the run; anything still running afterwards is
spending the operator's machine on a run that is over, and every run working
beside it pays for that. A daemon a check genuinely needs is started by the
check and stopped by it, inside the one command.

The reap reaches the group and nothing further. Work that puts itself in a
session of its own — `setsid`, a launchd job, a tool that deliberately detaches
what it starts — is outside the group by the time the command ends. Every
process the harness starts for a run carries the run's identifier in its
environment as `YOYODYNE_RUN_ID`, and passes it on to whatever it starts, so
once each developer or reviewer session ends, and as the run ends, the harness
stops every process that started with that identifier, wherever its group
went. A process that cleared its environment, or whose starting environment
macOS will not show, as it may not for a system program such as `/bin/sleep`,
is stopped too if a process it descends from is still running and carries the
identifier, or if it still holds the file the harness handed its launch to tell
whether anything from it lives; one that shows none of these and is working
inside the run's worktree or scratch folder is named on the run and on
`yoyo status` instead, never stopped, as is
any process the harness could not stop, with its number and the ports it
listens on. A process of the run that something still alive is connected to,
over TCP between loopback addresses or over a socket file, is left running too:
another run's process while that run has something going, a person's process,
the harness's own, or an end the harness cannot find or read keeps it, while a
port with nothing connected, or a connection only to another process the same
stop is stopping, does not. The connections are read again before every
signal, the run and `yoyo status` name the process at the other end, and the
first maintenance pass that finds nothing of that kind connected stops it; it
is never reported, because being in use is not a fault. A harness that stopped between a session's end and that stop is
covered too: as a `yoyo work` session starts, and on every maintenance pass,
the harness looks for every process carrying a run's identifier and stops
those of each run nothing holds, so no session or check of it is going. Every
pass tries again for each process a run's record names, and the line goes once
the process is gone; one still running after three passes is reported to the
development manager once. So background load a check
spawns should still stop on its own however the check ends.

### The environment a check runs in

A check does not inherit the harness's environment. It is given one the harness
builds from an allowlist — the same one every provider invocation is built from
— so nothing the shell that started the harness happened to export reaches the
project's own commands. What a check sees is:

- what a program needs to run at all: `PATH`, `HOME`, `USER`, `LOGNAME`,
  `SHELL`, `TMPDIR`, `TERM`, `TZ`, `LANG`, `LANGUAGE`, and `LC_*`
- `SSH_AUTH_SOCK`, so a Git command over an SSH remote — a private module the
  checks fetch — can still ask the agent that holds the keys
- the proxy and certificate settings: `HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY`,
  `ALL_PROXY` and their lowercase forms, `SSL_CERT_FILE`, `SSL_CERT_DIR`, and
  `NODE_EXTRA_CA_CERTS`
- what the toolchains read: everything beginning `GO`, `XDG_*`, and Git's
  environment configuration (`GIT_CONFIG_*`), which is also where the
  maintenance fence every harness-launched process carries lives
- the harness's own `YOYODYNE_*`
- `GOCACHE`, pointed at `.git/yoyodyne/go-build` inside the repository being
  checked, replacing whatever the harness's own environment said. Every run the
  harness makes is given the same redirect, so a developer's own execution of
  the checks and the harness's run of them afterwards share one cache.

And whatever that list admits, a name that reads as a credential — anything
`yoyo` would redact from a process's output: `*TOKEN*`, `*PASSWORD*`,
`*API_KEY*`, `*_SECRET`, and the rest — is dropped. The list exists so that no
run's subprocess tree ever holds a Slack token, which
[`docs/slack/setup.md`](../slack/setup.md#where-the-tokens-go-and-what-the-harness-guarantees-about-where-they-do-not)
states as the guarantee it is; a check is a process the harness launches for a
run, so it is held to the same rule. A check whose tooling reads a variable not
on the list does not see it, and the place to set one is the command itself —
`FOO=bar make test` — where it is versioned with the project and visible to
every reviewer rather than a fact about one operator's shell.

The build cache is there because the Go toolchain's default cache is under the
user's home, which a developer run's sandbox does not grant: without the
redirect the first Go command in a run fails at setup with `operation not
permitted`, which reads as a broken toolchain. A project whose checks are not Go
is unaffected by a variable its tools never read.

The harness also holds that folder to a size, `execution.build_cache_limit_gib`
(40 GiB by default; 5 to 1000). At least once an hour, where the folder is over
the limit, the files in it are removed oldest last change first until it is at
80% of it. A file changed in the last two hours is never removed, folders and
the files standing directly in the cache folder are left, and a link is removed
as a link. [The maintenance pass](../operations.md#the-supervisors-maintenance-pass) says what each trim came to.

On the network, a developer's sandbox permits this much and no more:

- **Claude Code.** Commands may bind a local port, accept connections on it,
  and connect to localhost, so a test that starts a server on `127.0.0.1` runs
  in the developer's own checks. The harness passes
  `sandbox.network.allowLocalBinding: true` in the settings it gives every
  developer invocation, first and resumed; nothing in the repository's
  `.claude/settings.json` is needed for it. Every other outbound connection
  still goes through the CLI's filtering proxy, as before. The bind is allowed
  on any local address rather than loopback alone, so a test should bind
  `127.0.0.1` rather than every interface, or a machine on the same network can
  connect to it while the test runs. No other role is given it.
- **Codex.** Commands may not bind a port or reach any host: the developer's
  permission profile below switches its network off. Codex allows local
  binding only through its own network proxy, which needs the profile's
  network switched on, and the sandbox rules it uses then also let commands
  send to port 53 on any host. That was read from codex-cli 0.162.0-alpha.17.2
  without a provider call; the supported version is the one named below. So a
  test that starts a server fails with `bind: operation not permitted` in a
  Codex developer's own checks, and is judged by the harness's run of the
  checks afterwards, which no developer sandbox confines.

A Claude Code developer is offered only the tools it may use: `Bash`, `Read`,
`Edit`, `Write`, `Glob` and `Grep`, passed as `--tools` beside the rules that
allow them, and the sub-agent tool as well where the run's sub-agent setting is
on. It is offered no tool that reads a web page or searches the web, and none
that schedules, sends, or starts work outside its own turn. Without that list
the CLI offered every tool it has and then refused each one no rule allowed,
because nobody is there to approve it; a developer that handed a page to the
agent the CLI has built in for reading web pages found every read refused. What a page holds
reaches a developer the same way any other host does: through its shell and
the filtering proxy above, which this changes nothing about.

No session the harness starts for a role reaches a service the harness runs for itself
([the ruling](../decisions/developer-runs-and-local-services.md)). Every socket
file such a service listens on, and every password or token one checks, is kept
in one folder, `services/` in the harness's state directory, which the harness
makes with access for its owner only. Every session is refused it, whatever its
role, on a first launch and a resume alike:

- **Claude Code.** For a developer and a reviewer, the folder is in `sandbox.filesystem.denyRead`, which covers
  commands, and in `Read` deny rules under `permissions`, which cover the file
  tools the sandbox does not confine. Commands may connect to no socket file at
  all: none is allowed, and `sandbox.network.allowAllUnixSockets` is passed as
  false. The repository's settings cannot open the folder: a worktree whose
  `.claude/settings.json` sets `sandbox.filesystem.allowRead`,
  `sandbox.filesystem.disabled`, `sandbox.network.allowUnixSockets`, or
  `sandbox.excludedCommands` is refused before the CLI starts, and the check
  made before a developer is dispatched refuses any other source of settings
  that changes the sandbox. A reviewer reads no settings file. Every other
  session (a management conversation, a recurring pass, a helper, a developer a
  role definition holds read-only) has no tools, and has the `Read` deny rules
  alone. It needs them because Claude Code reads a file its prompt names with an
  `@` in front, wherever the file is, and sends it to the model whether or not
  the session has tools. The rules refuse that for `services/`; they leave every
  other file as it was.
- **Codex.** The folder has the access `deny` in both permission profiles, so
  every role is refused it. The profile's network is off, which refuses connecting to a socket file
  too.

A developer's folder is found from the run's own scratch folder, beside which it
sits. A session with no run folder, such as a review or a conversation, has it
found from the state directory the harness itself works in. A session whose
folder cannot be found either way is refused, and so is one whose state
directory's path holds a quote, a backslash, or one of `*?[]{}()`, which
sandbox rules give a meaning to, and one whose `services/` is a link or can be
opened by anyone but its owner (`chmod 700` puts that right).

Local binding changes nothing a developer may write: the Claude Code setting
names no path, and the Codex profile grants none.

`PATH` is the harness's own with the provider CLIs left off it: `claude`,
`codex`, and the executable every entry under `providers` names in their place.
A directory on the path that holds one of them is replaced, for the length of
the check stage, by a directory in the temporary directory holding a link to
everything the original holds except those executables, so the toolchain
installed beside a provider CLI is still found. The checks run where a provider
CLI usually is not installed as well — the forge's continuous integration, a
collaborator's machine — and a test that passed only because one is installed
here would fail there, after a review has been spent on it. Under this rule it
fails in the check stage instead. A test that genuinely needs a provider CLI
skips itself, saying why, where none is found. The one exception is a path
check that sets `needs_provider_clis: true`: it runs with the provider CLIs on
its search path, because what it vouches for is how the harness drives a real
one, and every other check in the same stage still has them hidden.

For a Codex developer, redirecting the environment alone does not grant a write.
The supported Codex CLI is **0.160.0**. The adapter runs every Codex role under
a Codex permission profile it defines itself on the command line, as
configuration overrides (`default_permissions` and `permissions.<name>`), and
never passes `--sandbox`: 0.160.0 lets `--sandbox` replace a selected profile
without saying so, so a run given both would run under the option rather than
its profile. The profiles extend none of the CLI's built-in ones, so what a
role may do does not move with a CLI release. These are existing Codex
settings, not new keys in Yoyodyne's configuration schema.

Each profile's name is the one in the table below followed by a random ending
drawn when the invocation starts, such as
`yoyodyne-developer-3f9c…`. That ending is what keeps configuration files out.
0.160.0 adds the entries of a `[permissions.<name>]` table in the account's
`config.toml`, or in the worktree's own `.codex/config.toml` where the account
trusts the worktree, to a profile of the same name given on the command line:
a file naming `yoyodyne-developer` made a directory outside the worktree
writable. No file written before an invocation can name its profile, so nothing
is added to it. What those files say about `sandbox_mode` or
`default_permissions` gives way to the profile the command line selects.

| | `yoyodyne-developer` | `yoyodyne-read-only` |
| --- | --- | --- |
| Read | every file on the machine but the harness's `services/` folder | the same |
| Write | the worktree, the shared cache, this run's own scratch folder in the harness's state directory, and the system and user temporary directories | nothing |
| Kept read-only inside each writable directory | `.git`, `.agents`, `.codex`, `.aws` | — |
| Network | off | off |
| Approvals | never asked; anything the profile refuses stays refused | never asked |

That is what the CLI's `workspace-write` and `read-only` sandboxes granted
before the move, entry for entry, with `services/` refused since: asked without a provider call, 0.160.0
resolves each profile to the same policy on files as those sandboxes resolved
to. The temporary directories stay writable because a project's tests write to
them, as they did under `workspace-write`. A read-only role is additionally
launched from an empty directory outside the repository, with user
configuration, execution rules, and external integrations switched off
([provider plugins](../provider-plugins.md#capability-validation)).

The adapter resolves the cache path against the harness's checkout, refuses
escaping worktree pointers and a redirected cache path, creates the cache
through the confined writer with a pinned directory handle, and sets `GOCACHE`
to the same resolved cache path. The run's scratch folder is
`scratch/<run id>/` in the harness's state directory, outside the repository
and its `.git` directory, cut by the harness before the run starts and removed
with the run's worktree; the adapter grants it only after confirming it is that
one folder, reached through no link, and refuses to start the run otherwise
([the ruling](../decisions/developer-run-scratch-outside-git.md)). It does not
grant the whole Git directory, anything else in the state directory, another
run's scratch, or an inherited cache path. A Claude Code developer is given the
same folder as its sandbox's one added write path,
`sandbox.filesystem.allowWrite`, and nothing else in the state directory.

On macOS, `mktemp` with no template or with `-t`, and a Java program's default
temporary folder (`java.io.tmpdir`), use the per-user folder under
`/var/folders` whatever `TMPDIR` says, and a Claude Code developer's sandbox
does not grant that folder. So a Claude Code developer on macOS is launched
with a temporary folder of its own, `tmp/` inside its scratch folder: a small
`mktemp` program in the scratch folder's `bin/`, first on the session's `PATH`,
adds `-p` with that folder when the caller names neither a template nor a
folder, and `JAVA_TOOL_OPTIONS` sets `java.io.tmpdir` to it, ahead of any
option the project adds itself. Java prints a line saying it picked those
options up. No write path is added; the folder goes when the scratch folder
does. Everything that reads `TMPDIR` is left to the one Claude Code sets.

`exec resume` takes neither `--cd` nor `--sandbox`, so the profile and `--cd`
are given to `exec`, ahead of `resume`, on every invocation. Asked without a
provider call, 0.160.0 runs a resumed session under the profile given then, in
either direction between the two profiles, rather than the one the session was
saved with. A test asks the installed CLI to resolve each profile from the
adapter's own arguments and compares the result entry for entry
(`TestTheInstalledCLIResolvesEachProfileAsDeclared`), once with no
configuration files and once with an account `config.toml` and a trusted
worktree `.codex/config.toml` that set `sandbox_mode = "danger-full-access"`,
select an unrestricted profile, and add a writable outside directory and the
network to each profile's name. Against the same files it checks that a name
without the random ending is widened, so the check cannot pass on files the CLI
never read. It skips where Codex is not installed.

A path containing a double quote is quoted correctly in the profile, but the
CLI's own macOS sandbox has failed to compile such a path into its Seatbelt
profile (`sandbox-exec: unbound variable`). The adapter does not rename such a
path, grant a broader parent, or disable the sandbox; the native regression
below uses paths with spaces and no double quotes.

The following regression launches the real CLI with a local scripted Responses
server, saves a native session, resumes it with different cache, scratch, and
worktree paths, and resumes that same session under reviewer restrictions.
Every turn also has to be refused a file in `services/` and to read one in its
worktree.
It requires successful Go compilation and scratch log writes, denied writes to
unrelated and previously granted paths, and read-only restrictions after
restoring a writable session. It checks the CLI's command event or unified shell
tool result for a zero exit and a distinct proof message for each turn, and
checks the retained files. Its denied directories are temporary ones, so it
removes the developer profile's grants of the temporary directories for its own runs and
fails rather than run if the profile stops carrying them in the form it
expects. The scripted provider's final reply and a replayed
command from an earlier turn cannot satisfy it. A unified shell command that
yields is polled until it reports completion, without a limit on the number of
polls. Only an explicit refusal before its execution environment is ready is
retried. Native invocation and legacy shell APIs receive the ten-minute
subprocess budget used by the Git and tracker conformance tests; local HTTP
requests and completion polling have no separate deadline. Other refusals
retain the CLI's tool result in the failure. It uses no provider credentials or
paid model calls:

```sh
go test ./internal/backend/codex -run TestNativeResumeReplacesSavedDirectoryGrants -count=1
```

The regression runs by default when Codex is installed; an absent CLI skips
it. Refusal to start the local server or execute the native sandbox fails the
check. A host must permit loopback listening and native sandbox execution.
An outer sandbox that refuses `sandbox-exec` with
`sandbox_apply: Operation not permitted` cannot exercise the native policy.

A developer run is such an outer sandbox on macOS, so there, and only there,
the regression skips instead of failing: where the process is marked as a
developer's (`YOYODYNE_AGENT_ROLE=developer`, below) and either Codex reported
`sandbox_apply: Operation not permitted` or the run's sandbox refused the local
listening port. The skip says which in plain words. Anywhere else — a person's
terminal, continuous integration, the harness's own checks, a reviewer — the
same refusal fails the test as it always did.

The harness's checks hide the provider CLIs, so `make test` there skips the
regression for want of Codex. `make codex-resume` is the check that runs it
with the real Codex present, outside any developer run's sandbox, and records
whether it passed. A skip never reads as a pass: where the test skips — Codex
not installed, or a developer run — the target says the check
[could not run](#a-check-that-could-not-run), giving the test's own reason, so
it spends no repair attempt and the change goes on. Only a test that ran and
failed fails the check. Signing in to Codex and its usage limits cannot stop
it, because the test talks only to a stand-in model server it starts on the
same machine. It is a path check for a change touching what
[`scripts/codex-resume.paths`](../../scripts/codex-resume.paths) lists — the
Codex adapter, its test, and what it runs in — and on every other change the
run's record names it as not run because the change touches nothing that list
covers. This repository's `.yoyodyne/config.yaml` names it with the provider
CLIs left on its search path; a project adding the same entry restarts every
running part of the product onto a build that reads `needs_provider_clis`
first, because a part that cannot read a key goes on without it, or on a build
from before parts could do that, refuses the whole file
([a setting a running build does not know](../configuration.md#a-setting-a-running-build-does-not-know)):

```yaml
path_checks:
  - command: make codex-resume
    paths: scripts/codex-resume.paths
    needs_provider_clis: true
```

An accepted CLI launch or saved thread does not prove permitted cache writes,
scratch log writes, or confinement after resume. Successful native execution
evidence is required before claiming those conditions are met; unrestricted
filesystem access does not substitute for it.

A provider invocation is given the same list with one thing more:
`YOYODYNE_AGENT_ROLE`, naming the role the process was launched for —
`developer`, `reviewer`, and so on. It is under the harness's own prefix so the
allowlist carries it into everything the agent starts, and it is what
[the verbs that record a person's decision](../operations.md#pausing-everything-and-resuming-it)
— `yoyo pause`, `yoyo resume`, `yoyo release`, `yoyo artifact approve` — read
to refuse a shell an agent opened. A check the harness runs itself does not
carry it: a check is the project's command, launched by the harness rather
than by an agent.

### What `init` proposes for `checks`

A project does not start from the empty list unless it has to. `yoyo init` reads
what the repository already announces about its own toolchain and writes the
commands that follow into `checks`, each under a comment naming the artifact it
was derived from:

| What is there | What is proposed |
| --- | --- |
| a Makefile with a `check` target, or with `test` and no `check` | `make check` / `make test` |
| `go.mod` | `go test ./...`, `go vet ./...` |
| `package.json` with a test script and exactly one lockfile | the lockfile's install, `npm`/`yarn`/`pnpm test`, and `tsc --noEmit` where there is a `tsconfig.json` |
| `pyproject.toml`, `pytest.ini`, `setup.cfg`, or `tox.ini` naming pytest | `python3 -m pytest -q` |
| `pom.xml` | `mvn --batch-mode --quiet verify` |
| a `gradlew` wrapper | `./gradlew --no-daemon check` |

**Nothing is executed.** Detection is by artifact presence and by reading those
artifacts, because running a stranger's build to discover what it is is not a
first impression worth making, and because a command that has to run to be
proposed is one that runs before anybody has reviewed it. This is a convenience
default derived from the project's own files rather than an understanding of
toolchains in the harness: what runs is still only the shell commands this list
declares, judged by their exit codes.

**Whatever is not written into `checks` is written beside it, commented out,
under a heading that says what it wants from you.** There are three, and only the
first asks for anything:

| Heading | What it means | What you owe |
| --- | --- | --- |
| `YOU MUST CHOOSE` | detection could not tell which command is the gate, and `checks` is empty | a choice: a run is refused until there is one |
| `ALSO FOUND, AND NOT DECIDED` | the same, except `checks` was written from something else and works | nothing; the question is open, not blocking |
| `ALSO FOUND, AND NOT NEEDED` | commands detection read and decided against, because what it wrote covers them | nothing |

The distinction is the point. A demand to choose is worth reading only where a
run cannot happen until somebody does; putting it over an already-runnable file
teaches an operator to scroll past it.

Taking any of them is the same gesture: delete the leading `#` and nothing else,
and open the list above with `checks:` if it is still `checks: []`. Each carries
the reason it is where it is.

**A Makefile supersedes the language-native commands**, which is the ordinary way
into the third heading. A project with a `check` target and a `go.mod` gets
`make check`, and `go test ./...` and `go vet ./...` appear under
`ALSO FOUND, AND NOT NEEDED` rather than being added, because two gates running
the same suite is the suite run twice. Nothing about that is undecided, so
nothing about it demands a decision.

**What cannot be settled is not settled**, which is the first two headings. The
cases that reach them today are:

- Python tests with no runner named anywhere. unittest discovery over
  pytest-style tests collects nothing and exits 0, which is a gate that passes
  everything, so neither runner is written.
- A `package.json` with no lockfile beside it, or with more than one, which
  leaves how the project installs unsettled.
- A `package.json` that declares no `test` script at all, or whose only one is
  npm's `exit 1` placeholder: nothing there says how the project is tested.
- A Gradle build script with no `gradlew` wrapper to pin the version a check
  would run under.

Which of the two headings they land under depends only on whether anything else
in the project produced a `checks` list to stand on.

A repository that announces none of this keeps `checks: []` and the commented
per-language examples above, which is what it always did.

### How long a check may take

Each check gets a time limit, and a check that reaches it is stopped:

```yaml
execution:
  check_timeout: 30m   # the default; per check, not for the list
```

It is the *total* time a check may run rather than the time it may stay quiet: a
suite printing a result every second is spending it just as fast as one that has
gone silent. The `30m` default is deliberately generous, because a check stopped
at this bound is not a check that judged the change — the work may have been
passing the whole way, and killing it costs a run that had nothing wrong with it.

**Concurrency multiplies what a suite takes, so this has to scale with it.**
`max_concurrent_developers: 2` does not give each run its own machine: two suites
contend for the same cores, and each one's wall clock grows accordingly — about
twofold for this repository's own suite, and further under whatever else the
machine is doing, including the provider processes the runs themselves keep busy.
The budget is spent in wall clock, so N concurrent runs need a budget set against
what the suite takes with N of them running, not against what it takes alone.
Either raise `check_timeout` to match, or lower `max_concurrent_developers` so
the suites serialize; leaving both at values chosen independently is how a
passing suite gets killed. This is the failure that produced the setting: a flat
ten minutes, a suite past forty packages with real Git integration tests, and two
concurrent runs — the tests were passing package by package when the bound
stopped them.

Every check reports what it spent against what it was allowed, whether it passed
or not. The completion event carries `elapsed` and `timeout`, and the run's notes
on the work item carry the same pair per check, so a suite growing toward its
ceiling is visible run after run rather than only in the run the ceiling finally
stops. When one does time out, the failure names both numbers and the two
settings that move them.

A budget of `0` is refused rather than read as "unbounded": nothing else bounds a
check, so one that never returns would hold a worktree, a claim, and a run open
indefinitely.

**The limit scales with the machine's load by the rule the stage's bound
uses** ([the stage's bound](../configuration.md#what-a-whole-check-stage-may-cost)): `check_timeout` is the
figure for an idle machine, multiplied by how far the one-minute load average
is above the number of cores, up to ten times, and never above the stage's own
scaled bound. A check's limit is worked out as the check begins, and the run's
record and notes carry the configured figure, the limit in force, and the load
that scaled it.

**A check that runs out of time says how long it ran and which limit stopped it.**
Three limits can stop a check: its own, what the stage's bound had left when
it started, and the deadline of the work that started the run. Whichever
stopped it, the message gives the time the check ran, measured from when it
started, and names that limit, such as `make race ran for 2m20s from when it
started` beside `the check stage reached its 30m0s
execution.check_stage_timeout bound`. A limit is named only where the time
measured against it reached it, so a check the stage stopped after two minutes
is never said to have reached its own thirty-minute limit. This holds for every
check the harness runs: a developer run's or a document run's checks, a
landing's, and the merge queue's.

**A check stopped at its own limit is unfinished, not failed.** It neither
passed nor failed, so it earns the change nothing at the gate and hands the
developer nothing to repair; the run stops for a cause outside the work,
`check-time-limit`, keeping its branch, worktree, and developer session. The
harness then runs the checks again from the start on the same change, but load
cannot prove the change did not make the check hang, so the reruns are bounded:
on one candidate (one attempt at one commit), at most two reruns, within three
times the check's limit as it stood when it first stopped. Both bounds are
shared with the stage's own continuations and with a repair the development
manager decides, are written on the run before each rerun, and survive a
restart. A longer limit under load adds no reruns. Once either bound is spent
the run stays stopped with everything kept, the record says the check did not
finish and why is unresolved, and the stoppage is the development manager's. A
check that exits with a failure is never run again by any of this.

### Installing a project's dependencies

A project whose checks need packages a fresh worktree does not have — npm's
`node_modules`, a Python virtual environment, anything a package manager
fetches — declares the step that installs them under `install`:

```yaml
install:
  - name: npm packages
    run: npm ci --cache "$YOYODYNE_INSTALL_CACHE" --prefer-offline
    inputs: [package.json, package-lock.json]
    outputs: [node_modules]
    time_limit: 10m
```

`install` is a list, empty by default, and an empty list changes nothing. Each
entry takes these fields and no others:

| Field | Required | What it is |
| --- | --- | --- |
| `name` | yes | what the step is called wherever it is shown, such as on the status line when it fails |
| `run` | yes | the command, run through `/bin/sh -c` in the root of the checkout, as a check is |
| `inputs` | yes, at least one | the files, relative to the repository root, whose content decides what the step installs; each must be tracked by Git |
| `outputs` | yes, at least one | the folders, relative to the repository root, the step produces; each must be ignored by Git, so nothing it installs can reach a commit |
| `time_limit` | no | how long one attempt may run, written like `10m` or `1h`; 10 minutes where left out |

The configuration is refused when it is read, and the refusal names the step
and the path it is about (or, for the last two below, the line of the file),
if:

- a step has no `name`, or two steps have the same one;
- a step's `run` is empty;
- a step names no `inputs`, or no `outputs`;
- a path is empty, is absolute, or lies outside the repository root (`..`, or
  `.` for the root itself);
- an input is not tracked by Git; add it with `git add`, or name one that is;
- an output is not ignored by Git; add it to `.gitignore`;
- an output holds a file Git tracks; take it out of the index with
  `git rm --cached`;
- an output that already exists is a link to somewhere outside the repository;
- two steps name the same output;
- `time_limit` is negative;
- the repository the configuration names cannot be read by Git, so none of the
  checks above could be made; every step is refused rather than passed
  unchecked;
- `time_limit` is not a duration such as `10m`;
- an entry carries a field the table above does not list.

`yoyo doctor` shows each step and says whether this machine can start its
command.

A Python project that keeps its packages in a virtual environment declares the
same thing with its own tools, and points its checks at the environment's
Python:

```yaml
install:
  - name: Python packages
    run: python3 -m venv .venv && .venv/bin/pip install --cache-dir "$YOYODYNE_INSTALL_CACHE" -r requirements.txt
    inputs: [requirements.txt]
    outputs: [.venv]

checks:
  - .venv/bin/python -m pytest -q
```

Either example needs its output in the project's `.gitignore` (`node_modules/`,
`.venv/`) before the configuration loads. The harness adds nothing to the
command: whether npm runs the scripts a package carries when it is installed
(`--ignore-scripts`), or pip uses a lock file with hashes, is the project's to
say in `run`, because the harness knows no package manager.

A step is run the way a check is: as the harness's own user, with the
environment a check gets ([above](#the-environment-a-check-runs-in)), in a
process group ended with it, and behind a place among the machine's heavy
checks where `execution.heavy_checks` names its command. Like a check, it is
run by the harness rather than by an agent, so it reaches the network; no
developer or reviewer session is given network access by it. It alone is told
the project's package cache folder, in `YOYODYNE_INSTALL_CACHE`.

The package cache folder is kept for each project among its records in the
harness's state directory, at `projects/<id>/state/install-cache`, and created
by the harness. No developer, reviewer, or other agent session is given write
access to it or network access by any of this.

Each step runs in a run's worktree after the worktree is made and before the
developer's first turn, so the developer's first check finds what it installed.
Each run of a step is recorded on the run with the step's name, a digest of its
inputs, when it started and how long it took, how it ended, and the last 200
lines of what it printed (at most 16 KiB), with secrets removed.

After that, a step runs again in a checkout before anything else runs the
project's code there — every developer turn (each repair round, and an attempt
a continued run makes), every check stage (the merge candidate's included), the
landing checks, and the merge queue's checks of a candidate and of its base —
wherever no successful run of it is recorded in that checkout, the digest of
its inputs differs from the one its last successful run there recorded, or one
of its outputs is missing. Where none of those holds, it does not run. A
developer on a project that declares a step is told that a dependency file it
changes is installed before the checks that judge the change and before its
next repair round, not within the same turn. A change that touches a step's
input is a change to every check after the step: the checks are told the whole
module rather than the packages the change touches, and every path check runs.

A step that does not pass in a run's worktree is sorted by whose failure it
is, from the digest of its inputs:

- **The dependency files are the ones the run started from, and the same step
  has installed them on this machine before.** The cause is outside the work,
  almost always the network or the package registry. The harness waits five
  minutes and tries again, up to three times; while it waits, the status line
  and the dashboard say which step failed and the local time of the next try.
  If a try passes, the run carries on. If every try fails, the item is blocked
  for the development manager with the step's output, the branch and worktree
  are kept, and no repair attempt is spent.
- **The dependency files are the ones the run started from, and no run on this
  machine has ever installed them.** The step as the project declares it, or
  the machine, is what is wrong. The item is blocked for the development
  manager at once, with the step's output, and no repair attempt is spent.
  Before the developer starts, this is before any developer turn.
- **The run changed the dependency files.** The failure is the change's to
  repair. Before a check stage it goes back to the developer as a failed check,
  with the step's output, and spends one repair round, as any failed check
  does. Before a developer turn the turn goes ahead, because it is the change's
  chance to repair it, and the checks after it hand the failure back if it
  still stands.

The landing checks and the merge queue run a step once and do not sort its
failure. A landing whose step fails is recorded as never having run rather than
as red, and a merge queue stage whose step fails earns nothing and is run again
on a later pass.

What has installed on this machine is kept for each project beside the package
cache, at `projects/<id>/state/install-installed.jsonl`: one line for each step
name and input digest that has passed. A project whose steps passed only before
this record existed starts with an empty one, so its first failure on unchanged
files is held for the development manager rather than tried again.

`install` is the operator's to write and never a role's, because a command that
fetches from the network and runs what it fetched decides what reaches the
machine. A role may recommend a step; you write it once, when you set the
project up, beside the checks `yoyo init` proposed, and a role's attempt to
write it is refused with that reason.
[Installing a project's dependencies before a developer run](../designs/project-dependencies-in-runs.md)
is the design the rest follows.

### Declaring the environments a work item's criteria need

A project whose work items need something a checkout alone does not give, such
as a test client on one platform or a browser, declares it under
`environments`:

```yaml
environments:
  - name: android client
    needs: [client library]
    check: scripts/ready-android.sh
    test: scripts/integration-android.sh
  - name: web ui
    machine: true
    how_to_install: "npx playwright install chromium"
    where: harness
    check: scripts/ready-browser.sh
    test: scripts/integration-web.sh
    time_limit: 15m
```

`environments` is a list, empty by default, and an empty list changes nothing
about any run. Each entry takes these fields and no others:

| Field | Required | What it is |
| --- | --- | --- |
| `name` | yes | how a work item's `Environments:` line refers to the environment |
| `needs` | no | the names of [install steps](#installing-a-projects-dependencies) that must have succeeded in the checkout before the check runs; this is the only way the harness fetches anything for an environment |
| `machine` | no | `true` where the environment needs something installed for the whole machine rather than in the checkout, such as a browser in the user's caches or a phone simulator; false where left out |
| `how_to_install` | no, and only with `machine: true` | the plain instruction a person follows to install that machine prerequisite; the harness shows it as written and never runs it |
| `where` | no | `developer` (the default) or `harness`: where the check and the test run, [below](#where-a-check-and-a-test-run) |
| `check` | yes | a short command that exits zero when the environment is usable. It must run the tool, not only find it: a browser check opens a page, a simulator check boots a device and runs one command on it |
| `test` | yes | the integration test that judges the criteria the environment serves |
| `time_limit` | no | how long one run of `check` or `test` may take, written like `15m`; 15 minutes where left out |

The configuration is refused when it is read, naming the entry, where:

- an entry has no `name`, or two entries share one;
- `needs` names an install step the project does not declare;
- `how_to_install` is set without `machine: true`;
- `where` is neither `developer` nor `harness`;
- `check` or `test` is empty;
- `time_limit` is negative.

`yoyo doctor` lists each entry with its fields. Like `install`, it is the
operator's to write and never a role's, because its check and its test are
commands that run on this machine; a role may recommend one in a report.

#### Where a check and a test run

An environment's `check` and its `test` always run in the same place, and
`where` chooses it.

- **`where: developer`**, the default, runs them under the restrictions the
  run's developer's own commands run under. Claude Code has no way to run one
  command under its own sandbox, so for a Claude Code developer the harness
  runs the command on macOS with `sandbox-exec` under its own copy of Claude
  Code's sandbox rules. Like Claude Code's, the copy refuses everything and
  allows only what it names: no network but localhost, no socket file, writes
  only to the worktree, the repository's Git directory and the run's scratch
  folder (which is also its `TMPDIR`), the harness's `services/` folder
  unreadable, only the system settings and the short list of macOS system
  services Claude Code's sandbox allows (so most of the processor's feature
  flags are unreadable, as they are to a developer's own commands), and the rest of its rules as Claude
  Code 2.1.332 builds them. The rule on system services is why `xcrun simctl`
  fails there: the simulator service is not on the list, so in a developer's
  own commands simctl says "CoreSimulatorService connection became invalid".
  A project whose developers need such a service names it in its own
  `.claude/settings.json` under `sandbox.network.allowMachLookup` (a trailing
  `*` matches every name that begins with what comes before it, such as
  `com.apple.CoreSimulator.*`), which Claude Code adds for its developers and
  the check adds too; one named only in a person's own settings, or a lone
  `*`, is not taken, so the check refuses it. It is never given an install
  step's network or package cache, because then a passing check would say the
  environment exists on the machine rather than that the run can use it.
  Where the developer's restrictions cannot be applied, the command is not run
  and the check is recorded as failed, saying the harness could not confirm
  the helper works for the developer and that declaring the environment
  `where: harness` is the other way to have it checked. That is so off macOS,
  with the harness itself running inside a sandbox, and for a developer on any
  provider but Claude Code, Codex included, whose sandbox the harness has no
  copy of.
- **`where: harness`** runs them exactly as a declared check runs, with no
  sandbox: with the network, writing anywhere the harness's user can, and able
  to use socket files. It is given no more than the declared checks already
  have.

Both run through the declared checks' runner and its limits on how many heavy
checks run at once.

Choose `developer` wherever the tool works inside the developer's sandbox: a
test client built from the checkout, a library an install step fetched, a
server the test starts on `127.0.0.1`. The developer can then run the same test
itself before it submits, and is judged on a result it has already seen.

Choose `harness` only for a tool that sandbox refuses: headless Chrome, which
stops when it cannot make the socket file it creates on start, a phone
simulator, which talks to the system's simulator service, or the Android
emulator, which stops when it cannot read the processor's features. The developer cannot
run such a test. It is told the environment exists and which criteria it
serves, and is given each result only after it submits. Nothing about the
developer's sandbox is widened for it.

#### A prerequisite installed for the whole machine

A browser downloaded into the user's caches, the iOS simulator, an Android
system image: none of these can come from an install step, whose outputs are
ignored folders inside the checkout. Mark such an environment `machine: true`
and write in `how_to_install` what a person types to install it. The harness
never installs it and never runs that text, because an unattended run changing
software for the whole machine would reach outside every boundary the harness
keeps for its own writes. A person installs it, once, on the machine the
harness runs on.

The `check` is what finds out whether it is there, by running it. When a
`machine` environment's check fails, the development manager's notice and the
note on the item quote `how_to_install` and say that a person has to run it on
this machine. When a run leaves such an environment still to be checked and
parks its item, whether its change landed as the work or as evidence, the
parking reason `yoyo status` shows for the item says that step first, right
after the run that parked it, saying
it is one only a person can take, naming the environment and its criteria, and
quoting `how_to_install`. Once somebody has installed it, the next run's check
passes.

#### Complete examples

A browser test, for a web project whose criteria are judged in a real browser
driven by Playwright. The npm packages come from an install step; the browser
itself installs into the user's caches, so it is a machine prerequisite, and it
needs a socket file, so it runs where the harness runs:

```yaml
install:
  - name: npm packages
    run: npm ci --cache "$YOYODYNE_INSTALL_CACHE" --prefer-offline
    inputs: [package.json, package-lock.json]
    outputs: [node_modules]

environments:
  - name: web ui
    needs: [npm packages]
    machine: true
    how_to_install: "In the project folder, run: npx playwright install chromium"
    where: harness
    check: npx playwright test tests/ready.spec.ts --reporter=line
    test: npx playwright test tests/integration --reporter=line
    time_limit: 15m
```

`tests/ready.spec.ts` opens one page from a server it starts and checks the
page's title; if Chromium is missing, Playwright says so and exits non-zero. An
item's line reads `Environments: web ui (criteria 2, 3)`.

A phone simulator, for an iOS app whose criteria are judged on a booted
simulator. Xcode and its simulator runtime install for the whole machine, and
the simulator service is outside the developer's sandbox:

```yaml
environments:
  - name: ios simulator
    machine: true
    how_to_install: "Install Xcode from the App Store, open it once to accept the licence, then run: xcodebuild -downloadPlatform iOS"
    where: harness
    check: scripts/ready-ios.sh
    test: scripts/integration-ios.sh
    time_limit: 20m
```

```sh
#!/bin/sh
# scripts/ready-ios.sh: boot a throwaway device, run one command on it, delete it.
set -eu
simctl() { xcrun simctl --set "$YOYODYNE_TEST_SCRATCH" "$@"; }
device=$(simctl create "yoyo-ready" "iPhone 16")
trap 'simctl shutdown "$device" 2>/dev/null; simctl delete "$device"' EXIT
simctl boot "$device"
simctl bootstatus "$device" -b
simctl spawn "$device" launchctl print system >/dev/null
```

The device is kept in the run's own throwaway folder (`--set`), so nothing is
added to the machine's own list of simulators. `scripts/integration-ios.sh`
creates and boots a device of its own, runs the app's tests on it, and deletes
the device when it exits, whether the tests passed or not.

An Android emulator, for an Android app whose criteria are judged on a running
device. The emulator, its system image and the device it starts install for
the whole machine, from the Android command line tools:

```yaml
environments:
  - name: android emulator
    machine: true
    how_to_install: "Install the Android command line tools and a Java runtime, then run: sdkmanager 'emulator' 'platform-tools' 'system-images;android-35;google_apis;arm64-v8a' and then: avdmanager create avd -n yoyo-ready -k 'system-images;android-35;google_apis;arm64-v8a'"
    where: harness
    check: scripts/ready-android.sh
    test: scripts/integration-android.sh
    time_limit: 20m
```

```sh
#!/bin/sh
# scripts/ready-android.sh: start the emulator with no window, install one app,
# launch it, and stop the emulator.
set -eu
sdk=${ANDROID_HOME:-$HOME/Library/Android/sdk}
# adb's keys and the emulator's own settings go in the throwaway folder; the
# device a person made is read from where avdmanager put it and, started
# read-only, is never changed.
export ANDROID_AVD_HOME="$HOME/.android/avd"
export ANDROID_USER_HOME="$YOYODYNE_TEST_SCRATCH/android"
export ANDROID_ADB_SERVER_PORT=5137
port=5600
adb() { "$sdk/platform-tools/adb" -s "emulator-$port" "$@"; }
"$sdk/emulator/emulator" -avd yoyo-ready -read-only -no-snapshot -no-window -no-audio -no-boot-anim -port "$port" \
  > "$YOYODYNE_TEST_SCRATCH/emulator.log" 2>&1 &
emulator=$!
trap 'adb emu kill 2>/dev/null; kill "$emulator" 2>/dev/null; "$sdk/platform-tools/adb" kill-server' EXIT
until [ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ]; do
  kill -0 "$emulator" 2>/dev/null || { cat "$YOYODYNE_TEST_SCRATCH/emulator.log"; exit 1; }
  sleep 2
done
adb install -r -t scripts/android/ready.apk
adb shell am start -W -n com.example.ready/.MainActivity | grep 'Status: ok'
```

`scripts/android/ready.apk` is any small app the project keeps for this check;
the check passes only once the emulator has started, the app is installed and
its first screen has opened. The emulator's own ports and its adb server's port
are fixed in the script, so two runs checking it at once on one machine need
different ones. `scripts/integration-android.sh` starts the emulator the same
way, installs the app built from the checkout, runs its tests, and stops the
emulator when it exits.

It runs `where: harness` because it cannot run under the developer session's
restrictions: they refuse reading most of the processor's feature flags, and
the emulator reads one before it starts, says `Incompatible processor. This Qt
build requires the following features: neon`, and stops with exit status 132.
The harness's copy of those restrictions refuses the same flags, so an emulator
declared `where: developer` fails its check the same way, and the run's record,
`yoyo status` and the hold on the item say in plain words that the
restrictions refused it and that a person has to change the environment to
`where: harness`. `adb` itself runs under those restrictions, since it talks to
its server and the device on localhost.

The harness starts no simulator, emulator, browser or server for any of these
examples: each script starts what it needs and stops it, working in the
folder named in `YOYODYNE_TEST_SCRATCH`, [below](#what-a-check-or-a-test-may-change).

#### The Environments: line on a work item

A work item names the environments its criteria need on one line of its
description, such as
`Environments: android client (criteria 1, 2); ios client (criterion 3)`.
Each entry is an environment's name, optionally followed by the criteria it
serves in brackets, and entries are separated by semicolons. The Lead Product
Manager writes the line when she admits the item, and the development manager
when she splits one. An item whose line names an environment the project does
not declare, or that has more than one such line, is refused where it is
created, rewritten, or proposed, with the line quoted. An item with no such
line needs no environment, and its run is unchanged.

#### What happens to a run

After the worktree is made and its due install steps have run, and before the
developer's first turn, the harness runs the `check` of each environment the
item's line names, in the place its `where` gives, each bound by its
`time_limit`. What follows depends on how many of them pass, and one passing
never hides another that did not.

Each environment's result is recorded on the run under `environments`, apart
from the others: its name, `passed`, `failed` or `timed_out`, where it ran, the
criteria it serves, and the last 200 lines of its output, at most 16 KiB, with
secrets removed.

- **Every named environment passes.** The run goes on as before.
- **None passes.** The run ends before any developer turn, with no developer
  or repair attempt spent, and stops as `environments-missing`
  ([what stops a run](../run-stops.md)). The item is held for the development
  manager, naming each environment, the criteria it blocks and the end of its
  check's output. For a `machine` environment the hold quotes `how_to_install`
  and says a person has to run it on this machine; the harness never runs it.
- **Some pass.** The run goes on. Each environment that did not pass is
  recorded as still to be checked, with its criteria, and said so on the run's
  line in `yoyo status`, on its dashboard card, and in a note on the item.

A resumed or continued run checks the environments again before its next
developer turn, because the machine may have changed; an environment that now
passes stops being recorded as still to be checked. A repair round inside the
same run does not check them again.

The developer is told, before each turn, which environments the item names and
which criteria each serves. For a `harness` environment it is told that only
the harness can run its test, and that it is given the result only after it
submits; a `developer` environment's test it can run itself.

#### The test, after the developer submits

After the developer submits and its configured checks pass, and before review,
the harness runs the `test` of each environment whose check passed, at the
commit it made of the submitted change, in the same place and under the same
limits as that environment's check. Where the developer changed no file, the
harness makes no commit, and the tests run at, and are recorded on, the commit
the run started from, which is then the commit under review. So a work item
whose whole work is a check, such as a browser suite passing on main, is
reviewed with that check's result. Each result is recorded on the run under
`environment_tests`, with the same fields as a check's and the commit it ran
on, and each round replaces the last. A test that fails, or does not finish
within its `time_limit`, goes back to the developer as a failed check with the
test's output, and spends one repair round, as any failed check does. The
reviewer is given each test's result recorded on the commit under review, with
that commit and where the test ran, and the list of environments still to be
checked; a result recorded on any other commit is never shown to it. The merge
candidate's checks do not run the tests again.

#### What a check or a test may change

Each run of a `check` or a `test` is given an empty folder of its own, named in
`YOYODYNE_TEST_SCRATCH`, under the run's scratch folder at
`scratch/<run id>/environment-runs/`, and the folder is removed when the command
ends, pass or fail. A test that changes state, such as starting a disposable
server, booting a simulator device or making a browser profile, does it there
and stops what it started itself; the harness starts none of them.

#### A change that lands with environments still to be checked

A change that lands while any environment its item names is still to be
checked does not close the item, even where the developer and the reviewer
both say it is the work: the criteria those environments serve were never
judged. The item goes back open and parked by the run, with a note naming each
such environment, the criteria it serves and the commit the change landed at,
and the run is put on the development manager's list (`yoyo triage`).

Once she judges those environments available, for example after a person has
installed a `machine` prerequisite, she may decide a re-run of that run. The
re-run starts from the target branch, not from the landed run's branch, and
before any developer turn it checks only the environments still to be checked,
runs the configured checks, and runs those environments' tests at the target
branch's head, recording each result under `environment_tests` against that
commit. Where all of them pass, the item closes with no developer turn, no
review and nothing integrated, because there is no change. Where any does not,
the run goes on as an ordinary run to repair it from that head, and the
developer is told, before its first turn, what failed there.

[Checking a run's environment before implementation starts](../designs/checking-a-run-environment.md)
is the design all of this follows.

### How many of a heavy check may run at once

`execution.heavy_checks` names the checks only so many of may run at once on
this machine, across every run of every project it hosts, and a run whose check
has no free place waits for one, keeping its developer slot, with the check's
time starting only when it launches.
[How many of a heavy check may run at once](../configuration.md#how-many-of-a-heavy-check-may-run-at-once)
is the whole of it: how a command is matched to a name, the order waiting
checks start in, what a restart does to a place, and how
`yoyo heavy-checks measurements` proposes each check's number from what its
launches cost.

### A check that could not run

A check can end a third way besides passing and failing: it could not run at
all. The tool it drives is not installed where the harness runs its checks, or
the service it talks to cannot be reached from there. Such a check has judged
nothing about the change, and a developer cannot repair a missing tool, so
treating it as a failure would spend repair attempts on a cause no change can
fix.

A check says it could not run by printing a line that begins
`yoyo check could not run:`, followed by the reason, on either stream, and
exiting non-zero:

```sh
command -v codex >/dev/null || {
  echo "yoyo check could not run: codex is not installed on this machine" >&2
  exit 1
}
```

It is a line rather than a reserved exit status because a check is usually a
make target, and `make` replaces whatever status its recipe exited with by its
own; the line reaches the harness through any wrapper. A check that exits zero
passed whatever it printed, a check stopped at its time budget was stopped on
time, and the prefix with no reason after it is not recognized, so each of
those is judged as it always was.

A check the machine refused to start could not run either, without printing
anything itself. On macOS, while the Xcode licence is unaccepted or Apple's
developer tools are missing, `make` and the tools beside it exit
before doing anything (`make` with status 69) and print the same line for every
target. A check that exits non-zero with one of those lines is recorded as could
not run, with the reason `the machine refused to start it:` followed by the
line. Only those few known lines count; any other message is judged as the
failure it looks like.

A check that could not run:

- spends no repair attempt and does not stop the change: the checks after it
  still run, and if they pass the change goes on to review and can land;
- is said on the run as could not run, naming why: in the reviewer's evidence,
  in the run's notes on the work item, under the run in the list of recent runs
  `yoyo status` prints, and in the run's record as `check_stage.could_not_run` and
  `checks_passed.could_not_run`;
- makes no landing red: a landing check that could not run is named in the
  landing's line and the rest decide whether it is green.

A check that could not run lets a change go on only beside a check that ran
and passed. When every configured check could not run, nothing verified the
change, so it is not reviewed or integrated. Instead the run stops with the
cause `no-check-ran`: the item is blocked with a note saying no check verified
the change and naming each check and why it could not run, the branch and
worktree are kept, and the stopped run is put on the development manager's list.
No repair attempt and no review round is spent on it, and it counts toward no
hold on new work. A project with a single check meets this whenever that check
cannot run.

What stops every check is usually the machine, so every other ready item would
stop the same way. The session that started the run therefore says so once and
starts no new work.

Where the harness recognises the cause, the hold waits on a follow-up
(see [the follow-ups design](../designs/follow-ups.md)). The causes it recognises
are an Xcode license nobody has accepted and a tool missing from the search
path. The follow-up carries a check the harness runs itself:
`xcodebuild -license check` passing, or the tool being found on the search path.
The watch session runs open follow-ups' checks at the top of its polls: an
environment check every 10 minutes, any other check every 5 minutes, one at a
time. Each check's result is recorded on its follow-up only when it changes, and
a check that cannot be run counts as not passed and says why. Once the check
passes, the harness closes the follow-up with the time, releases the hold,
starts work again, and says so. The message goes on the watch log `yoyo status`
prints and in the channel. The development manager, who waits on the follow-up,
is told by a report addressed to her, which is put in front of her next pass.
Nothing else re-checks the cause: no run is started to find out. The two
intervals are fixed for now. The settings the design names for them,
`follow_ups.check_interval` and `follow_ups.command_check_interval`, do not
exist yet; they come with the follow-ups' deadlines.

A provider whose login has lapsed is handled the same way. The outage waits on
a follow-up whose check asks the provider whether it is logged in, and is
cleared when that check passes. If the follow-up cannot be written, the outage
stands and the session says why; it does not ask the provider itself.

A cause the harness does not recognise gets no follow-up. For that cause the
session keeps the old behaviour: it starts no new work for the interval
`execution.usage_limit_unknown_reset_pause` gives (30 minutes by default). After
that it starts one run, however many developer places are free, to find out
whether the checks can run again, and starts nothing else until that run ends.
If the checks ran, work goes on as normal; if not, it holds again for the same
interval. The operator's own pause is never released by a follow-up.

A real failure is still a failure: a check that ran and exited non-zero without
that line is handed back to the developer exactly as before, whatever another
check said. So is a check that printed the line and whose output also names a
failing test or package (a `--- FAIL:` line, a `FAIL` package line, and the
like): one step of it could not run and another ran and failed, or the code
under test printed the line itself, and a failure wins over the line.

Every change that goes on without a check is a change nothing checked that
way, and each run says so only on itself. So once the same check has been
unable to run on several changes in a row, `yoyo status` says so on its fourth
line, under the development manager, naming the check, how many changes, and
since when. A change the check runs on clears it, and so does changing the
check's command or taking it out of `checks` and `path_checks`, because a check
is known by its command:

```yaml
execution:
  could_not_run_before_status: 3   # the default
```

A run whose checks stopped before reaching the check neither counts toward the
number nor clears it.

Claude Code reports how much of each account's usage limits is used on nearly
every invocation, and the harness records the latest reading of each limit;
the Spend section of the dashboard and `yoyo status` show it as information. A limit
past this share used is also shown as degraded capacity among the dashboard's
factory problems, until a reading below it arrives or the limit resets. It
changes what is shown and nothing the harness does — the provider's own refusal
is still what stops work:

```yaml
execution:
  usage_window_degraded_percent: 90   # the default
```

## Scheduling ready work

`yoyo run <id>` is you naming an item. `yoyo work` is the harness choosing:

```yaml
execution:
  max_concurrent_developers: 1   # the default
```

Both are asked whether the item is in an epic you named, where you have named
any. While the factory works only on those epics, these starts are refused for any
other item: the scheduler leaves it in the queue, a fresh run or repair the
development manager decided keeps its decision and spends nothing, a repair
asked for on a pull request is left for the next check, a run decided on to
resolve a conflict with the team's branch waits with its round unspent, a pinned
outside file is passed over, a change queued to merge or waiting for a person's merge is
not brought up to date, a run stopped because GitHub refused the harness's login
stays stopped, the attempt to repair a change the merge queue handed back stays
owed, a run already begun waits before its next call to a provider with
its slot given back, and a run you name is refused with the command that
adds the item to an open epic. Adding the item, its [joining the
epic](../operations.md#what-joins-a-named-epic), or turning epic mode off, lets
the same start go ahead. Being in a named epic lifts
no other check: a member held for its design still waits for it. [Which epics the
factory works on](../operations.md#which-epics-the-factory-works-on) has every
start that asks.

`yoyo work` reads the admitted work in the order you set — highest priority first — takes
the items the tracker itself reports as ready to pull, and starts as many of them
at once as this leaves free. Each run gets a worktree and a branch of its own,
and the command returns once every run it started has ended. `--limit <n>` stops
it after that many runs; without one it drains what is ready, and
[`--watch`](#watching-instead-of-draining) keeps it open instead.

Nothing about running several at once relaxes anything. Capacity is enforced at
the reservation rather than by the scheduler, so two schedulers, or a scheduler
and a `yoyo run` beside it, share one limit rather than getting one each — a run
that loses the race for the last slot is reported as declined, not as a failure.
Integration stays serial: at most one promotion into a given target branch
happens at a time, and a change whose target moved while it was being reviewed is
replayed onto where the target went and promoted by fast-forward — or, on a
target the forge protects, replayed the same way and then landed through its
pull request rather than by a local fast-forward
([a protected target lands through its pull request](publishing.md#a-protected-target-lands-through-its-pull-request)).
A replay that conflicts is handed back to a developer to reconcile on top of
the target, and the result is checked and reviewed again. Each of the first
three conflicts is one of the run's reconciliation attempts, made in a new
session and spending no repair attempt; the fourth stops the run for the
development manager, whatever repair attempts are left. Nothing is ever forced.

Thirteen things keep an item out of a pass, reported at two different grains. The
first ten are named against the item, because nothing else would report that
this item was passed over; the last three are facts about the pass rather than
about any one item.
[How work flows](../work.md#letting-the-harness-choose-the-work) lists the same
thirteen in the same order, and a test fails when the two lists differ:

<!-- selection-rules: the same names, in the same order, as docs/work.md and docs/configuration.md; internal/doclink/selectionrules_test.go holds them together -->
1. **An unresolved directive** withholds the item until a person resolves the
   directive, and is named in the directive's own words.
2. **Unfinished children that carry its execution** withhold a container while
   any child it was broken into is queued, blocked, or claimed, and release it
   once the last of them leaves the backlog.
3. **A race with work in flight** withholds an item that shares an epic
   decomposition or files with a run in flight, and releases it at the first
   pull after that run ends. Files alone never hold a priority-0 item behind a
   run over less urgent work.
4. **A conversation executor** withholds an item whose `executor` names a
   persona conversation from every developer run; nothing clears it, and what
   moves the item is somebody opening the conversation it names.
5. **Parking** withholds an item the Lead Product Manager parked however far the
   queue drains, and only her `unpark` releases it.
6. **The needs-design label** withholds an item labelled `needs-design` from
   every start the harness chooses until a document in docs/designs naming the
   item lands and the label comes off, which the development manager does by
   hand for now; a run already going on the item carries on, and one you name is not held.
7. **A hold** withholds an item whose stopped run left its change on a branch,
   or whose publication did not finish, until the development manager's
   decision is carried out, the escalation is answered, or `yoyo reconcile`
   settles the publication.
8. **A step only a person can take** withholds an item that declares a
   `human-gate:` nobody has recorded taking, and only a person's
   `yoyo gate record <name> --for <item>` releases it; closing an item never does.
9. **A prerequisite the tree does not meet** withholds an item that pinpoints
   code the repository no longer has, or says in its own words that something
   must land first; a pinpoint releases it when the code lands, and a sentence
   when the item is amended or the dependency recorded.
10. **A label another slot prefers** withholds an item every free developer slot
    walked past for its preferred label, and the next slot with no preference to
    come free — or the preferring slot, once its label's work is exhausted —
    releases it. A priority-0 item is never walked past for a label, except by
    a slot marked dedicated to its label, which leaves it to the other slots.
11. **The tracker not calling it ready** withholds an item with unfinished
    dependencies or a status that is not open, and the tracker's own readiness
    releases it.
12. **A run already in flight for it** withholds the item while that run lasts,
    and the run ending releases it.
13. **No free developer slot** withholds everything once the slots are taken,
    and any run ending releases one.
<!-- /selection-rules -->

Parking is the one to know about if you watch the queue: it is how deferred
work stays admitted without being pulled, and it exists because on 2026-08-27 a
draining queue reached work a scope decision had put off, started it, and spent
$34.38 on a run nobody wanted. A priority cannot do that job — the bottom of the
order is the last thing pulled, not the thing never pulled. The conversation
executor is the same kind of marker for work a role does in conversation rather
than in a developer run.

The children rule is there because a decomposed epic and the child doing its
work are both reported as ready, and starting both buys the same change twice —
two developers over one file, the second of them guaranteed a conflict at
integration. A race is sequenced behind the run it would have raced rather than
started beside it, named with that run and what the two share — the epic one of
them was broken out of and the other is, or overlapping files. Two items merely
filed under one epic are not racing:
an epic is as often a heading as it is one piece of work broken into several,
nothing tells the two apart from the outside, and holding every child of a
heading behind whichever started first serializes the queue rather than
declining a race. That one
is a wait rather than a refusal: the conflicts are re-read at every pull from
what is actually in flight, so the item is pulled at the first pull where the run
it would have raced has ended, and the slot the hold freed is spent on the next
item down the order that races nothing. A priority-0 item is not held behind a
run over less urgent work for sharing files with it: it is started, and the
less urgent change is the one likely to replay. It still waits behind a run
over the epic it was broken out of. An item says which files it will change
by naming them after `conflict-surface:` on a line of its own, in its title,
description, design guidance, or acceptance criteria; an item that declares
nothing has those same fields read for the files it plainly names, and that
inference takes only a path with a separator and an extension on the end, because
a surface invented out of prose would hold unrelated work back. An item the tree
is not ready for — one that pinpoints a `file:line` or a package-qualified
symbol the repository no longer has, or that says in its own authored words that
something must land before it starts — is named with the unmet prerequisite and
routed to the [triage docket](recovery.md#triage-thresholds) rather than
to a run; [how work flows](../work.md#letting-the-harness-choose-the-work) says what
the two readings are, and what the executor, parking, and hold rules each
record. An item every free
[developer slot](#a-developer-slot-that-prefers-a-label) walked past for its
preferred label is named as left for another slot, with the slot and what it
pulled ahead of the item: it waits on nothing about itself. An item that
declares a step only a person can take — named after `human-gate:` on a line of
its own, in those same authored fields — is passed over with that step and what
records it both named, until somebody has recorded taking it with `yoyo gate
record <name> --for <item>`. That one is neither a wait nor something any run
clears: closing a work item does not pass it, which is the whole reason it
exists. The act is recorded against the item that declared the gate and passes it
there and nowhere else, so a name a later item declares again is a step somebody
still has to take. See
[a step only a person can take](../work.md#letting-the-harness-choose-the-work) for
what it replaced. The last three
rules are reported as facts about the pass — the
stop reason names which of them ended the choosing, and a pass that got as far as
reading the queue prints how many items were admitted, how many the tracker
called ready to pull, and how many slots were taken. Those are counts rather than
a list on purpose: naming every unready item would print a line per backlog entry
on every pass and bury the deferrals worth reading. A pass that stopped before
reading the queue at all — held intake, or every slot already taken — says
nothing about the backlog rather than reporting zeroes it never looked up.

A decided repair or re-run is fired by the same pass. One that builds on a
change a run already wrote and kept — a repair of a stopped run whose branch or
worktree is still there, or a re-run of a run whose branch is still there,
whatever stopped it, which starts from that change,
like the harness's own continuations and a finished merge — takes a freed
developer slot ahead of fresh work of any priority, whatever label the slot
prefers, the highest priority first among several, and its reason names the
ready work of higher priority it went ahead of. Every other decision goes ahead
of ready work at its item's priority or below and behind ready work of a higher
priority, oldest decision first. A confirmed document waiting to land takes no
developer slot at all: it is counted against `execution.document_landings`
rather than `max_concurrent_developers`, and starts as soon as a document
landing frees, whatever the developer slots hold; nothing already running is
stopped for it.
[How work flows](../work.md#letting-the-harness-choose-the-work) has the whole
rule; it changes no gate and nothing a decision costs.

A fourteenth thing deliberately keeps nothing out: an item whose goal was amended
after it was admitted is pulled exactly as it would have been, and what changed
goes into the run's recorded reason instead. See
[what a change upstream leaves stale](goals.md#what-a-change-upstream-leaves-stale) for
why staleness reports rather than decides.

`max_concurrent_developers` cannot exceed the number of developer `instances` you
configured, and the default of `1` is deliberate: raising it is a decision about
your machine, and [how long a check may take](#how-long-a-check-may-take) is the
setting that has to move with it.

### A developer slot that prefers a label

Each unit of `max_concurrent_developers` is a **developer slot**: the capacity
one developer run takes. By default every slot pulls in the order you set. A
slot can instead prefer a **label** — the tracker's own labels, which the
Lead Product Manager and the development manager put on work items — and then it
pulls the ready work carrying that label first, wherever that sits in the
order below priority 0, and the rest of the backlog only when none of its
label's work is ready.
On 2026-09-19 the operator directed that one of Yoyodyne's own developer
[seats](../terms.md#the-register) — one running developer, as against the slot,
which is the capacity it fills — be dedicated to the `reliability` label, and
this is the block that does it, by giving the slot that seat fills a preference
for the label. The block is the operator's to paste into the project's
configuration by hand, because `.yoyodyne/` is a
[protected path](artifacts.md#protected-paths-in-a-developers-change) no run may write, so
a project whose file does not yet carry it has a reliability seat that is
directed and not yet configured:

```yaml
execution:
  max_concurrent_developers: 3
  developer_slots:
    - prefer: [reliability]   # developer slot 1 pulls reliability-labelled work first
    # slots 2 and 3 are not named, so they prefer nothing
```

The reliability label means, in the operator's words, bugs, anything that
keeps the system from stalling, and anything that keeps the system from making
mistakes. The admission practice that goes with it, from the same day: every
item admitted under the reliability directive, every bug, and every stall or
mistake fix carries the `reliability` label from admission, put on by the
Lead Product Manager's `labels` field in the same write that admits the item, so the
item never exists unlabelled. The [conversation guide](../conversation.md#backlog-state-that-has-stopped-being-true)
states the same practice where it describes the `labels` and `label` actions,
in the section on an item's tracker state.

`developer_slots` is one entry per slot, in slot order, and it may be shorter
than the capacity — the slots it does not name prefer nothing — and never
longer, because a preference for a slot the capacity does not have is one
nothing would ever act on, so a longer list is refused when the file loads. An
entry names the labels it prefers under `prefer`, any one of which on an item is
enough; an entry written as `{}` or with `prefer: []` is a slot with no
preference, which is how the first slot is left alone and the second given one.
A slot may prefer more than one label, and more than one slot may prefer the
same label. Each label is held to the rule the tracker's actions hold a label to
— one word of letters, digits, dots, underscores, and hyphens, up to 64 bytes —
and compared exactly, so `Dashboard` and `dashboard` are two labels. A list in a
later layer replaces an inherited one whole, as `checks` does.

**What a preference changes is which item a slot pulls first, and nothing
else.** The item a preferring slot starts is claimed, developed, checked,
reviewed, and promoted exactly as it would be from any slot, under the same
contract and the same authority table. Configuration selects what a slot pulls
and never widens what it may do.

Three things follow from a preference, in the order a pull applies them:

- **A preferring slot pulls its label's ready work first.** With the example
  above and a reliability-labelled bug at priority 2 under an unlabelled item
  at priority 1, slot 1 pulls the bug ahead of the unlabelled one; the run's
  recorded reason says it was pulled into developer slot 1, which prefers the
  reliability label the item carries. This holds against priority 0 too: a
  preferring slot takes its label's ready work ahead of priority 0 work that
  carries none of its labels, whether or not it is marked `dedicated`, and no
  setting, timer or wait changes that. A priority 0 item that no slot's labels
  cover is taken by a slot with no preference, in the order, or by a preferring
  slot once none of its own label's work is ready. While every free slot has
  its own labelled work instead, the pass reports the item as waiting for a
  developer slot with none of its own labelled work ready, naming it and what
  the slot took, and [`yoyo status`](../operations.md#where-the-harness-stands-the-four-lines)
  says how long it has waited.
- **A slot with no preference leaves labelled work to a preferring slot that is
  free to take it.** With slots 1 and 2 both free, the reliability item goes to
  slot 1 and slot 2 takes the next unlabelled item down the order. Where no
  preferring slot is free — the seat in slot 1 is working on one reliability
  item and another is ready — the label is only a preference, and slot 2 takes the
  reliability item in the order like any other. A label dedicates capacity to
  its work; it never withholds the rest of the machine from it.
- **A preferring slot never idles on an empty label.** Once none of its label's
  work is ready, slot 1 pulls from the rest of the backlog in the order like a
  slot with no preference, and its recorded reason says it fell back. The next
  reliability item admitted is pulled the next time slot 1 is free.

A replay test in `internal/orchestrator` reads that block, loads it as a
configuration, and drives the scheduler over it, so the example is held to doing
what these three points say rather than described as doing it. The copy it reads
is the one in
[`docs/configuration.md`](../configuration.md#a-developer-slot-that-prefers-a-label)
and not the one above, because the split has not reduced that document to an
index yet and both still carry the section; the two blocks are identical, and
the tranche that makes it an index points the test here.

A run's record can name the slot it occupies. Where it does, that is the run's
slot and no other: a change of labels, a different start order, a restart, or a
lowered `max_concurrent_developers` never moves it, and a run whose recorded
slot lies beyond the capacity is reported beyond the slots, keeping its number.
The one move is a run taken up again — a repair, a continuation, or a run picked
up by a new worker after a restart — while another run holds its recorded slot:
it goes on in the lowest free slot instead of waiting, records that slot, the
one it moved from, when, and why, says so in its history and on its status line,
and reads its sub-agent setting from the new slot. A run that keeps its slot's
endpoint pair moves the same way and is switched to the new slot's own
endpoints — that slot's pair, or the developer's own endpoint where the slot has
none — so no slot runs another slot's pair; the earlier and the new endpoints
and the configuration revision of each are recorded with the move, its
unfinished developer operation is kept as it stood, and its next developer
attempt starts a new session on the new endpoints rather than resuming the old
one. Every path that takes a run up again hands the store the slots'
endpoints: the pipeline's own, a decided repair, a continuation after a silent
provider stream or at the checks, a resumed merge, the merge queue's attempt to
bring a change up to date, and the reconciling sweep's. While no slot is free
the run waits for any slot to free, not for its own, and its record and its
work item say every developer slot is occupied.
A run the scheduler pulled into a slot records that slot in every project, or
the first free one, in the order below, where that was taken by the time the run recorded it, and
then its selection reason names the slot it runs in. The recorded slot is also
where the run's sub-agent setting is read from
([developer sub-agents](../configuration.md#developer-sub-agents-on-a-cheaper-model)). A run started with no slot named — a re-run or
fresh run a development manager's decision started, or a run started by name —
records the first free slot in the order the slots' preferences place it: a
slot preferring one of its labels, then a slot preferring nothing, then any
other. A run taken up again whose record names no slot records the first free one,
in the same order, as it is taken up. So the health check's list of what holds each slot and
the running line of `yoyo status` name the slot the record names. For a run
recorded before slots were, or one that found no number free, which slot a run is in is read off what is in flight against what the slots prefer, the same way every
time, by the scheduler and by `yoyo status` alike. A run over labelled work is in a slot that prefers its
label while one is unassigned, and everything else is in a slot with no
preference first and in a preferring slot only once those are full — which is
that slot having fallen back. Labels are read from what each run recorded at
its claim, so a run started by `yoyo run` counts against the slots exactly as a
scheduled one does. Where any slot prefers a label, the running line of
[`yoyo status`](../operations.md#where-the-harness-stands-the-four-lines) says which slot each run is in and what that slot
prefers, and names each free slot with its preference under the runs; where
none does, the line reads as it always did. [The dashboard's Running now
section](../operations.md#watching-from-a-browser-the-dashboard) names every slot whatever it prefers: each run's
slot with its preferred labels, a slot with none said to prefer no label, and
each idle slot listed under the runs. An item the only free slots walked
past for their label — an unlabelled item ranked above the reliability item
slot 1 pulled, with no other slot free — is reported by the pass as **left for
another developer slot** rather than as deferred, naming the slot and what it
pulled ahead of the item: the item waits on nothing about itself, and what
takes it is the next slot with no preference to come free, or slot 1 once its
label's work is exhausted.

#### A slot dedicated to its label

A slot that prefers a label may also be marked `dedicated: true`. It is
ordered exactly as any slot that prefers a label: its label's ready work ahead
of priority 0 work that does not carry it, as above. What the mark still
changes is how the slot is named: the recorded reason and the running line of
`yoyo status` say it is kept for its label rather than that it prefers it.
Preferring a label is how a slot is given to one kind of work whose items sit
below priority 0 — how teams share one repository, say — without raising those
items to priority 0, which would pull them into every slot:

```yaml
execution:
  max_concurrent_developers: 3
  developer_slots:
    - prefer: [reliability]
    - {}
    - prefer: [team-development]
      dedicated: true   # slot 3 is said to be kept for team-development work
```

The order a freed slot that prefers a label, dedicated or not, takes work in
is:

1. work on a change a run has already written and kept, carrying its label;
2. such work carrying any other label, or none;
3. fresh ready work carrying its label, in the Lead Product Manager's order —
   highest priority first, then, within one priority, the items she placed
   first (earliest placement first), then oldest admitted;
4. the ordinary order every other slot uses.

The first two are the operating rule that work on a change a run already wrote
goes first on every slot; a slot that prefers a label only puts the work on
its own label first among it, and then takes the rest by priority and then by
longest wait. The last is why such a slot never sits idle: with none of its
label's work ready it takes the ordinary order, and its run's recorded reason
says it found none of that work ready.

Where some slot is dedicated, the running line of `yoyo status` says what the
slot is doing in plain words: a run in it is either working on work carrying
its label, or working outside its label because none of its work was ready,
and a free dedicated slot is said as kept for its label. A ready priority 0
item that no slot's labels cover, walked past by a slot taking its own label's
work with no other slot free to take it, is reported by the pass as waiting for
a developer slot with none of its own labelled work ready, naming the item and
what the slot took instead, each by its title with its identifier after it;
status adds how long it has waited, and sets no limit on the wait.

Two configurations are refused when the file is read, naming the slot and
why: a slot marked dedicated that names no label under `prefer`, and every
developer slot dedicated. A list shorter than `max_concurrent_developers` always leaves a slot
undedicated. `dedicated` is a new key, so every running part of the product
has to be moved onto a build that reads it before a project's file carries it.

The same slot entries may also carry a `routing` endpoint pair and an optional
`number` confirming their position. [Developer slot endpoints](../configuration.md#developer-slot-endpoints)
states precedence, defaults, validation and reviewer selection. A developer run pulled into a slot with a pair starts on its
primary and moves to its alternate once per operation on a usage limit, as that
section describes. Label preferences keep their existing behavior. An entry may
also carry `subagents`, which turns the developer's sub-agents on or off for
that slot and names their model
([developer sub-agents](../configuration.md#developer-sub-agents-on-a-cheaper-model)).

### Watching instead of draining

`yoyo work` returns when nothing more is ready. `yoyo work --watch` does not: it
waits out an interval and reads the queue again, until you stop it.

```yaml
execution:
  work_poll: 60s                       # the default
  blocked_runs_before_intake_hold: 3   # the default
  brake_cooldown: 30m                  # the default
  brake_escalation_cycles: 4           # the default: two hours at that cooldown
  brake_probe_overdue_after: 45m       # the default
```

Nothing else about the pass changes, and nothing needed to. Every pull re-reads
the configuration and the intake hold, takes the queue in the order you set, and
records why it chose what it chose — so work you admit is picked up at the next
poll, a reprioritization at the next pull, and an item whose dependency landed
becomes pullable because the tracker says so. There is no change detection in it:
nothing between the readings is cached, and a run already in flight is never
preempted by any of it.

An idle session costs one local tracker read per `work_poll` and asks no provider
anything, so a queue that is empty overnight spends nothing — unless it has a
stopped run to [deliver](../work.md#letting-the-harness-choose-the-work), or a
[recurring task](../configuration.md#recurring-tasks) that has come due. Each of those is a turn and
is charged as one, so a project with an hourly task and an empty queue spends a
turn an hour rather than nothing.

**The intake hold is the remote brake.** It does not stop a watching session; it
brakes it in place — the session keeps polling, chooses nothing, and resumes
where it was when you release it. `yoyo pause`, the wider switch, parks the runs
too, and lifting it resumes them from their own records.

**Holding intake does not stop the spend above, and that is the distinction to
have in mind.** The hold stops the session *choosing work*, and the two things
that spend without choosing any are read before it: a stopped run reaches the
development manager and a due recurring task fires under a held intake exactly as
they do under a clear one. That is deliberate — a held queue is usually waiting on
one of those judgements, and withholding them would be the hold answering a
question nobody asked it — but it means an operator who holds intake to stop
spending is still charged a turn per cadence. `yoyo pause` is the switch that
stops those too.

**Four guards, because the loop no longer ends.**

**A watching session does not start the same item twice unless the item has
changed.** The case that forces this is a run that fails *before it starts* —
unreadable acceptance criteria, a context bundle that will not assemble. Nothing
is claimed and nothing is recorded, so the item is left exactly as ready as it
was: a drain tries it once and returns, and a watch with no memory would retry it
every interval forever. A provider that is not authenticated used to be one of
these and is not any more: that dispatch is
[a wait](../operations.md#waiting-out-a-provider-nobody-can-reach) the session
holds the item through rather than an attempt it remembers, so the item is
started when the login is renewed.

The rule covers every item the session has started, not only the ones that failed
that way, because the other cases that leave an item pullable with nothing
recorded — a run the intake hold or your `yoyo pause` stopped before it claimed
anything — would spin the same way. What lifts it is the item changing: what the
work says, what it is for, its priority, its status, what it depends on, and its
notes. The notes make the ordinary recovery work: a run that stops on a blocker
takes the item out of the ready queue and writes the blocker into its notes, so
when you release that item without editing anything else, the session sees an
item it has not tried and pulls it. Nothing the harness writes can clear the
cooldown of an item that stayed pullable, because it only appends to the notes of
an item it has claimed, blocked, or closed.

An item this session has already run and nothing has touched since is left alone
for the life of the session. Restarting the session, or touching the item, asks
for another attempt — and the restart it makes for itself when you deploy counts,
which is usually what you want, since a build you just installed is the likeliest
reason the attempt would go differently.

A start the environment refuses before reserving a run is eligible again after
one poll interval, without any change to the item. Uncommitted changes in the
primary checkout, a lost race for capacity, and failures to read repository
readiness, durable state, or architectural invariants leave no memory that the
work was tried and count nothing toward `blocked_runs_before_intake_hold`.
The refusing step records that the cause is outside the work. A sandbox that
will not spawn a shell is covered when that step marks its refusal that way.
A readiness read also covers an unmarked failed start while the checkout is
still refusing work.

The primary checkout's readiness is read at every pull before new work is chosen.
A watching session waits and reads again; a drain stops on the refusal. The watch
log, `yoyo status`, and the Slack heartbeat carry the cause, including
`runs cannot start: uncommitted changes in the primary checkout (<file>); commit or stash to release`.
Once you commit or stash, the next poll can start the queued work without a
session restart or an edit to the item. Other refusals carry the condition and
the beginning of the cause separately, so bounding a long cause does not spend
the detail limit repeating the condition.

`blocked_runs_before_intake_hold` is the failure-storm brake, a different thing
from that cooldown: it is aimed at a broken machine rather than a broken item.
That many runs blocking one after another, with nothing landing between them,
holds intake — the same hold you would place — and the same poll summons the
development manager's [sweep](../configuration.md#recurring-tasks) out of its cadence, with the
runs that blocked and the reason each blocked in the message that wakes her.
Any run that lands clears the count, and `0` turns the brake off, leaving you as
the only thing that holds intake. Only verdicts and check failures on a change
that was present count: a stop the environment made — a dirty checkout, a
tracker or a forge that did not answer, a sandbox that would not spawn, a
target branch that has
[diverged from the forge](../operations.md#unwedging-a-target-branch-that-diverged-from-the-forge)
so the harness will not catch it up — is a verdict on nothing and counts
toward nothing, and neither does a dispatch or a run the provider turned away
because nobody is logged into it or nobody can reach it, nor any run whose
record names a stop cause outside the work — a move to a new build, a login the
provider refused, the provider ending a session after its retries, the forge's
retries running out, a merge the merge queue held for a reason not about the
change — or a stop you or the development manager asked for. Those are the only
stops it leaves out. A run the harness's own step failed around, such as a state
it could not save, still counts; so does a run whose process died, though the
runs one claim audit finds dead together, such as every run a machine restart
ended, count as one; so do a cancellation that records nobody as having asked
for it, any other failure to publish to the forge, and a stop cause the running
build does not recognise, which the session's log also names each time it meets
one. A paused run never
counts, even when the note saying so on its work item could not be written:
the session says the note failed instead. That is
[a wait](../operations.md#waiting-out-a-provider-nobody-can-reach) no run can end,
and a brake tripped on it prescribes a decision about a change nobody judged —
which is what happened on 2026-09-17 over an expired login, again on
2026-09-19 when two of the three stops that tripped it came from outside the
work, and
again on 2026-09-21 when all three were one diverged target.

**The brake's hold does not wait on you while the harness is still working
it.** She decides what happens to it — to
release it, to keep it and probe the line, or to escalate it to the Lead
Product Manager, which you are told of — and the
watching session acts on the decision at its next poll. `brake_cooldown` is how
long the brake waits for that decision before it decides on evidence instead:
once it has passed with nothing recorded, the session starts one probe run under
the hold, and the probe landing reopens intake while the probe blocking keeps it
held, restarts the cooldown, and summons her again with the probe's own
stoppage beside the three. Where she has decided a repair of the run the last
probe ran, or a re-run of its item, the hold's next start goes to that
recovery, ahead of every other decision and every ready item, and the recovery
counts as the probe: its landing reopens intake and its blocking keeps the
hold. Every other decided recovery waits for the hold to lift, as fresh work
does. A probe stopped from outside the work is neither a
landing nor a blocking: it spends no cycle and summons nobody, and the next
probe still waits the cooldown, as it does when the session that started a
probe went away holding it — so probes never start back to back, however often
such a stop recurs. So a
broken machine is probed once per cooldown and
put to her each time, and a machine that was fine is choosing again within a
cooldown of the trip whether or not anybody answered. Thirty minutes is the
default: a summoned turn is minutes, so that is several answers' worth of
slack, and a summons the provider refused costs the line half an hour rather
than the two hours the 2026-09-19 trip cost it. Zero waits for her summoned
turn and no longer.

**And the loop that makes has a bound.** On a machine that stays broken, each
blocked probe summons her again and restarts the cooldown, so the brake goes
round — one of her turns and one probe run per cooldown — and before the bound
nothing about it got louder unless she escalated it. `brake_escalation_cycles`
is how many of those summons-and-probe cycles the harness goes round before it
escalates the hold to the Lead Product Manager itself: the cycle that reaches
it is not put to her again, no further probe starts, and you are sent
[one direct message](../reporting.md#a-brake-hold-the-harness-escalates), tagged
by member id, naming the cycles spent and what stopped the last probe. It is a
count of cycles rather than a length of time because the loop is what it
bounds; what it comes to in hours is the cooldown times it, and the default of
four is two hours at the default cooldown — the same bar the heartbeat raises a
stopped line to critical at. Every summons names which cycle it is and at what
cycle the harness stops asking, so she can escalate sooner herself. A hold the
harness escalated is still hers to release if the line turns out to be fine; a
probe decision on it is refused, because the bound ended the loop. Zero never
escalates on its own, which is the loop as it stood before the bound existed.

**And she is put the hold on every pass while it stands.** Every pass of the
development manager's, scheduled or summoned, carries the hold beside her
docket as a decision to make again: how long it has stood, how many developer
slots are idle under it, how long any probe run has been out, and what she
decided last, which never takes it off a later pass. She releases it or says
in her account what keeps it held. `brake_probe_overdue_after` is how long a
probe run may be out before it is put back on her list of stopped runs, naming
the run and how long it has been out, because a probe that neither lands nor
blocks leaves the line held with nobody asked about it. The default is 45
minutes; zero never puts a probe back.

So a brake hold never waits on you. Once it is escalated, by her or by the
harness at that bound, it is the Lead Product Manager's to decide — the
ownership registry's rule for the hold, under the operating rule that the brake
summons the development manager and never the operator — and you are told once,
directly, and may release it; the hourly line that carries it afterwards stays
in the channel. `yoyo release` and the conversation's `/release` still lift any
of them sooner.

The hold records which of you placed it, and everything that reports one says
so: "the harness's own brake placed it after 3 run(s) blocked in a row with
nothing landing between them, which is the configured brake at 3" rather than a
hold attributed to you — and, for the brake's, what is deciding it and when the
probe starts if nobody does. It matters because what you do about a stopped
line depends entirely on which of the two stopped it, and a brake that trips
over a hold you already placed leaves yours standing, still yours, and summons
nobody over it.

And the session says what it is doing, because an idle session and a dead one are
otherwise the same silence. Each transition — watching, idle, braked, blocked, resumed,
stopped — is recorded once, where `yoyo status` prints it and the Slack sink
posts it. A session idling all night writes one line rather than one a minute. A
stop says whether it is an ending or a restart, so the one below reads as a
session coming back rather than a line waiting for you to start another.

**Beyond the three: a reading of the harness that fails does not end the
session.** The tracker is a database a reconcile and every settling run write to,
so a reading that fails is contention far more often than a store that is broken
— and a session that exited on one left the queue idle until an external job
noticed. A watching session waits and reads again, two seconds doubling to
thirty, and stops only once the readings have gone on failing for five minutes,
saying how long it tried. None of it is configured: the numbers are the harness's
and the same for every product. A drain still stops on the first one, and so does
either kind of pass on a pull that assembles and is unusable — a capacity of
zero, or a `--budget` with nothing to price it — because that is a decision about
the configuration rather than a reading that failed.

**Beyond the three: a watching session takes up a build deployed over it.** When
the `yoyo` it is running is written over — you rebuild it, you install it — the
session stops choosing, waits out every run it already started, and restarts into
what you deployed. A run in flight is never ended for it. It begins its move as
soon as a newer build is installed, together with the other parts of the
product, and moves onto the newest build installed when it restarts, never onto
the ones in between one by one; it must be on that build within 15 minutes of
falling behind, or past the time limit of a merge queue check it waits out
([watching instead of draining](../configuration.md#watching-instead-of-draining)).
The queue is re-read from scratch on the way back in exactly as it is at every
poll.

The bounds cross the restart reduced to what is left of them — `--budget` less
what the session has spent, `--limit` less what it has started — because a bound
carried whole would start again at every restart. A session that has reached
either one stops on the bound instead of restarting: you set that number, and
taking up a build is not you raising it. There is nothing here for a drain, which
is a command you are waiting on the return of.

**`--budget <usd>`** caps what one session spends, and everything it spends
counts against it: the runs it starts, priced from the same recorded run evidence
`yoyo cost` prices items from; the turns it takes delivering stopped work; and
the turns a [recurring task](../configuration.md#recurring-tasks) takes when its cadence comes due.
The last two are turns the session takes rather than runs it started, and they
are counted for exactly that reason — a bound that quietly excluded what a quiet
session spends would be the cap disappearing on the nights it matters most. It is
checked between pulls, never part way: money already spent is spent, and what
stopping would lose is the work it bought.

A budget the harness cannot measure is no budget, so it fails closed at both
ends. A pass given `--budget` with no way to price itself is refused before
anything starts. A session that has started and then meets a run whose recorded
evidence will not price — the event log gone, or a record it cannot read — stops
there and says which run it was, rather than counting it as free and carrying on
inside a bound it can no longer hold. The stop is announced like every other
transition, so you find out while it matters rather than in the morning.

**The default is still the drain**, and `--until-drained` says so explicitly.
That is deliberate: watching is the shape this loop is meant to have, and turning
it on by default is a decision to make once stopped work reliably reaches
somebody, rather than a side effect of the flag existing.

What changes when you watch is what bounds the spend. A drain is bounded by the
queue emptying; a watching session is bounded by what you admit to the queue. The
backlog's order stops being a schedule and becomes the throttle.

### Pull requests waiting for a person to merge

Where your merge setting leaves each pull request for a person to merge, every
approved change the harness publishes waits on that person. A harness that
went on starting new work would only pile up more of them, each built on a
target that has moved further from the rest, so there is a limit:

```yaml
execution:
  max_waiting_pull_requests: 5   # the default; 0 is no limit
```

With that many pull requests waiting, no new developer work is started. What
is already under way carries on: repair rounds the development manager
decided, reviews, runs paused on other work, documents being landed, and the
bringing up to date of the waiting pull requests themselves. The status line,
the dashboard, the channel's hourly message, and the Lead Product Manager's
sweep all open with the same sentence, so the quiet never reads as a stall:

```
Not starting new work because 5 pull requests are waiting for a person to merge (the limit is 5): #41 for (P1) Retry the merge (ex-7); ... New work starts again by itself once one of them is merged or closed.
```

Nothing needs releasing. The count is read again at every pull, so once a
check of the forge finds one of them merged or closed, the next pull starts new
work. Setting the limit is the development manager's decision, like the other
numeric limits here. A drain (`yoyo work` without `--watch`) stops when it
meets the limit, and says so.

### Waiting for the team's branch

```yaml
execution:
  upstream_branch: main   # unset by default
```

`execution.upstream_branch` names the team's branch on the same remote as the
target branch. Unset, which is the default, keeps today's behavior exactly: an
item whose change lands on the target branch is closed. With it set, a landed
item stays open, "waiting for the team to merge it into main", until a fetch of
that branch finds the item's landing commit there. That closes it with the
commit recorded. The item is never pulled again while it waits, and an item
that depends on it and lands on the same target branch may start. The fetch is
made by the forge check, every `execution.forge_check_interval`, which runs
for a project that sets this key even if it publishes nothing. `yoyo status`
and the dashboard list each waiting item with the branch it landed on and the
branch it waits to be merged into. Setting it is the development manager's
decision.

An outside tool that opens its own pull request into the team's branch for a
batch of waiting items tells the harness with
`yoyo pull-request track <number> --item <id>...`, and takes it back with
`yoyo pull-request untrack <number>`. The harness reads the pull request first
and refuses, in plain words, one that goes into another branch, one closed
without being merged, an item that is not waiting for the team's merge on this
target branch, and an item whose landing commit is not among the pull request's
commits, unless `--unverified` is given for a batch built from new commits, such
as a squash. An item is carried by one pull request at a time, so tracking it on
a second moves it. Each forge check reads every tracked pull request. One merged
closes every item it carries with the merge commit recorded, so a squash merge
closes them too. One closed without merging gives each item back to the Lead
Product Manager, parked, with a note naming who closed it and when; the change
stays on the target branch. While one is open, a waiting item whose landing
commit appears among its commits is added to it, with a note. What people say
on an open tracked pull request is read the way feedback on the harness's own
pull requests is, leaving out what this product's harness wrote, but it never
starts a run by itself: a review that requests changes, or a comment on a line,
goes on the development manager's list naming the items whose landed changes
touched that file (every item, for a review that names no file); an ordinary
comment goes on her list naming no item; and an approval is noted on each item as
information only. Where the feedback calls for a change, the development
manager records a repair of one item from that entry, naming the pull request,
the feedback and the item. It is refused, with its reason, once the item has
closed, when the entry already has a decision, when the item is not waiting for
the team's merge on that pull request, and when the item has no attempts left.
Otherwise it spends one of the item's attempts, and the next forge check starts
a new run of the item from the target branch, with the feedback given to the
developer as evidence on the item's notes. The run goes through the configured
checks and an independent review and lands on the target branch; the earlier
run stays recorded as integrated, the item stays waiting for the team's merge,
and the tracked pull request picks up the new landing commit. The team's merge
of the earlier change does not close the item while the repair's landing is
still waiting. A repair of an item waiting on a pull request the harness opened
is not built yet.
`yoyo status` and the dashboard say which pull request carries each waiting
item, or that none does yet.

The target branch is also brought up to date with the team's branch. On each
forge check the harness reads the team's branch and, where the target does not
carry its tip, builds a merge of the team's branch into the target in a checkout
of its own, runs the configured checks on exactly that commit, has an
independent reviewer read it, and lands it the way the project lands any
change: it moves the local target under its promotion turn, or, where the
project publishes, opens a pull request and has the forge merge it with a merge
commit. Where integration needs a person (`approvals.integration: human`), the
pull request waits for them, and a project that does not publish leaves the
checked and reviewed merge for a person to land, since it has no pull request to
carry their approval. Immediately before it lands, under the promotion turn, it
builds the merge again and lands only a commit whose whole content is what that
merge gives, and it lands nothing while the operator's pause or a landing hold
an outside tool placed on the target stands; the merge is kept, with its checks
and review, until the hold ends. It never rebases or forces the target, because
pull requests and other contributors point at its commits. The harness
does not resolve a conflict itself: the development manager is told once which
files conflict, which items on the target touched them, and what she can
decide, work keeps landing, and the update is tried again when either branch
moves. Checks that fail, or a reviewer who does not approve, are handled the
same way. The update belongs to no work item, so no item's repair budget is
charged.

**Deciding a conflict.** The development manager can record a decision on a
waiting conflict that names one item waiting for the team's merge on the
target, with her reason (the `team_conflict` action in her conversation). The
decision is recorded on the update itself and counted as a round; the harness
starts a run of that item at the next forge check, in a worktree cut from the
target's current head with the merge of the team's tip already begun and Git's
conflict markers in the files that conflict. That run's developer settles the
conflict and the harness commits the merge, with the target as its first parent
and the team's tip as its second. The run ends there and promotes nothing: the
update takes its merge and puts it through the same configured checks, the
same independent review, the same check on protected paths and the same
compare and swap as a merge it built itself. A merge carrying a run's
resolution is not compared with the tree the harness builds again, which
could never match a conflict; the paths that differ from both the target and the
team's tip, which are the ones the run wrote, are put through the ordinary check
on protected paths under the grants of the item the run was for, and a refusal
reaches the development manager's list naming them. A file that holds what the
team's tip holds is the team's own and is not refused. The independent reviewer
and the pull request are told that a developer resolved the conflicts, by which
run and in which files, and are asked to judge those resolutions closely. The
run records the development manager as the one who chose it, with her reason, the
conversation and the round, and it starts nothing while the operator's hold on
the work the harness chooses stands; the round is not spent in that case.

**Three rounds, kept beside the update.** The runs decided on for one update are
limited to three (the update's own record counts the rounds, and `yoyo status`
says which round a decided run is). They are counted against that limit only, and are
never charged to the item's repair attempts or its other budgets, because
another contributor's work caused the conflict. A round is counted when the
decision is recorded and given back if the conflict goes away before its run
starts; a round whose run started stays spent, whether or not it made a merge.
The count starts again from none once an update has landed. A fourth round is
refused, in words that say the three are spent; the conflict then stays on the
development manager's list for a person to settle, and the target branch keeps
taking new work. A conflict is decided once, an item that is not waiting for the
team's merge on the target is refused, and a target that moves before the merge
lands drops the merge and builds it again, which meets the conflict afresh and
needs a new decision. A project with no configured checks never
lands an update, because a merge no check ran on has earned nothing. `yoyo status`
and the dashboard show when the target was last brought up to date and
any update that is waiting.

The reasoning is in
[integrating to a local branch](../designs/integrating-to-a-local-branch.md).

### The batch pull request

```yaml
execution:
  upstream_branch: main
  batch_pull_request:
    enabled: true          # off by default; with it off, or upstream_branch unset, nothing of this runs
    min_items: 5           # 1 to 100
    max_wait: 24h          # 15m to 336h (14 days)
    review_window:         # unset means any time
      time_zone: America/Los_Angeles
      days: [mon, tue, wed, thu, fri]
      from: "09:00"
      to: "17:00"
    automated_reviewer: reviewbot[bot]
    review_request:
      command: ["/usr/local/bin/tell-reviewers", "--channel", "reviews"]
      format: json
    merge_method: merge    # merge or squash
```

A complete example to copy is [`examples/batch-pull-request.yaml`](../examples/batch-pull-request.yaml); a test loads it through the ordinary configuration loading, so it stays valid.

This is the harness's own batch pull request: it gathers the work landed on the target branch into one pull request into the team's branch, and the batching rules are these settings. It runs only when `execution.upstream_branch` is set and `enabled` is true; with either off nothing of it runs. Turning it on is the development manager's decision. Each value is checked against its bounds when the configuration loads, and one outside them refuses the configuration, naming the setting and the bound.

| Setting | What it says | Bounds | Default |
| --- | --- | --- | --- |
| `min_items` | how many unpublished items open or grow a batch | 1 to 100 | 5 |
| `max_wait` | how long the oldest unpublished item waits before a batch opens or grows with fewer | 15 minutes to 14 days | 24 hours |
| `review_window` | the days and hours, in a named time zone, when a batch may open or grow and a review request may go out. `days` are `mon` to `sun`; `from` and `to` are 24-hour times on the same day, `from` earlier than `to` | open at least one hour a week; unset means any time | unset |
| `automated_reviewer` | the forge account of a review tool whose review is waited for, and whose findings go to the Lead Product Manager | one account, or unset for none | unset |
| `review_request` | a `command` (run without a shell) or an https `url`, not both, told when a batch is ready for a person, with a `format` of `json` or `text` (`json` if left out) | one of the two | unset: none is sent |
| `merge_method` | how the forge merges the batch | `merge` or `squash` | `merge` |

The harness keeps one record of the batch for each target branch in its state directory, written after each step. It holds the pull request, its head commit, its items, the approval seen, the automated reviewer's state, the review requests sent, and the tries at the description. Opening, growing and merging the batch are later steps of the same design.

With the route on, `yoyo status`, the dashboard and each item's notes say where an item waiting for the team's merge stands: **unpublished** (on the target branch, in no open batch), **in the open batch**, **approved** (a person has approved the batch's head commit), or **merged**. An item's notes get a new line when its state changes, and none otherwise. The status line also says what the open batch is waiting on: the review window, the threshold (`min_items` items, or the oldest having waited `max_wait`), the automated reviewer, a person's approval, or the forge reporting the pull request mergeable.

Adding this section's key to a file means every part of the product still running a build from before it goes on without it until it moves onto a newer build, so restart the product after setting it; `yoyo config validate` and `yoyo doctor` name any part that cannot read it.

The reasoning is in
[integrating to a local branch](../designs/integrating-to-a-local-branch.md#5-the-harnesss-own-batch-pull-request).

### When a configuration change takes effect

**At the next selection.** `yoyo work` re-reads the configuration before every
pull, not once when it starts, so a capacity you raise or a priority you reorder
while it is running is picked up the next time it chooses something. That is the
same answer every other command gives — each one loads the configuration fresh —
and it is what makes reordering the backlog steer the work rather than steering
the work after a restart.

A run already in flight keeps the configuration its own pull read. Its capacity,
its check budget, and its repair budget were fixed when it was reserved, and
changing them under a running developer would mean a run judged by rules it was
never started under.

A watching session is the same answer said again: `work_poll`,
`blocked_runs_before_intake_hold`, `max_waiting_pull_requests`, `brake_cooldown`, and
`brake_escalation_cycles` are re-read at every pull too, so an interval you
shorten or a brake you loosen takes effect at the next wait rather than at the
next restart, and a bound you tighten under a standing loop is heard at the
next probe.

### Why each run says why it was there

Every run `yoyo work` starts records, in durable state, why that item was chosen:
where it sat in the order, how much of the queue was pullable, how much of the
machine was free, and anything upstream of it that had changed since it was
admitted. `yoyo status` and a conversation's survey both read it back.

This is not bookkeeping. Work the harness chose and cannot account for looks
exactly like work happening behind your back, and holding intake — which stops
`yoyo work` choosing anything more while what is running finishes — is worth
having only if the thing that chooses actually consults it. Both halves are
enforced rather than conventional: an item you name yourself is exempt from the
hold, because naming it is you deciding it is the exception.
