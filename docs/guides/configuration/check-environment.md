---
id: check-environment
kind: guide
title: 'The environment a check runs in, the dependencies it needs, and the environments a work item asks for'
covers:
    - internal/checks
    - internal/execution
    - internal/backend
    - internal/config
checked_at: 9dadde116ca1b866162102efee5efa7981e5fd74
built: built
parent: runs
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-08T03:00:00Z
    reason: 'Split out of docs/guides/configuration/runs.md, the first part of bringing that guide under 60 KB (yoyodyne-nsx2). The text is moved, with an opening paragraph added, its headings raised one level, and its links repointed; nothing else in it changes.'
---
# The environment a check runs in, the dependencies it needs, and the environments a work item asks for

Part of: overview > configuration > runs

This guide is for an operator whose checks need something a fresh worktree
does not give them, or who wants to know what a check can see and reach. It
answers what a check may leave running and how it is stopped, which variables,
files and network a check is given on each provider, what the harness's own Git
and forge commands run with, how a project declares the step that installs its
dependencies, and how a work item asks for an environment such as a device or
a browser and what happens to a run that needs one.
[Configuring checks](runs.md) says which checks a run executes and how long
they may take.

## What a check leaves running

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

## The environment a check runs in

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
- `GOCACHE`, pointed at the `cache/go-build/` folder in the harness's state
  directory, replacing whatever the harness's own environment said. Every run
  the harness makes is given the same redirect, so a developer's own execution
  of the checks and the harness's run of them afterwards share one cache. It is
  outside the repository and its `.git` directory, so a git server the project
  declares, which reads all of `.git` before it answers each call, never reads
  it ([the decision](../../decisions/shared-build-cache-outside-git.md)).
- `PATH` with the folder `tools/path` in the harness's state directory put
  first, once the supervisor has written the bd script there. The script is the
  only thing in that folder. When bd's own Git hooks run it in this project's
  repository it does nothing, and every other call it hands to the real bd
  unchanged, so a commit, a `git worktree add` or a merge a check or a developer
  makes here never runs bd outside the harness's turn at the tracker, while a
  test repository with hooks of its own still reaches the real bd
  ([the design](../../designs/bd-inside-the-turn.md), decision 1). Every other
  process the harness launches, and its own Git commands, get the same `PATH`.
- `TMPDIR`, pointed at a new empty folder of the check's own,
  `yoyodyne/<the first 12 characters of the run or check record's id>/` in the
  harness's temporary folder, replacing whatever the harness's own environment
  said. It is made just before the check starts and removed, with everything in
  it, as soon as the check ends, whether it passed, failed or was stopped at its
  time limit; a link left in it is removed as a link. Where that name is already
  taken, the check gets the same name with a random ending, so it is never
  handed a folder another check may be using. It is in the system's temporary
  folder rather than the state directory because a socket file's path on macOS
  may be at most 104 characters, which the state directory's path leaves no
  room for. A check that runs under a developer session's restrictions, such
  as an environment's check with `where: developer`, keeps the folder that
  session may write instead. What a check killed with the harness leaves there
  is removed by the maintenance pass
  ([what a check leaves in its temporary folder](#what-a-check-leaves-in-its-temporary-folder)).

And whatever that list admits, a name that reads as a credential — anything
`yoyo` would redact from a process's output: `*TOKEN*`, `*PASSWORD*`,
`*API_KEY*`, `*_SECRET`, and the rest — is dropped. The list exists so that no
run's subprocess tree ever holds a Slack token, which
[`docs/guides/slack/slack-setup.md`](../slack/slack-setup.md#where-the-tokens-go-and-what-the-harness-guarantees-about-where-they-do-not)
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
as a link. [The maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass) says what each trim came to.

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
([the ruling](../../decisions/developer-runs-and-local-services.md)). Every socket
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
  that changes the sandbox. A reviewer, and the architect's conversation reading
  its clean checkout, read no settings file. Every other session (any other
  management conversation, a recurring pass, a helper, a developer a role
  definition holds read-only) has no tools, and has the `Read` deny rules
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
`default_permissions` gives way to the profile the command line selects. No run
reads the account's own `config.toml` at all, and so none is told to trust a
worktree by it: every Codex invocation runs under a home the harness makes,
with a settings file the harness writes
([what a provider session is held to](../providers/what-a-provider-session-is-held-to.md#codex-skills-plugins-and-instruction-files)).
The random ending stays as the guard for any file a run does read.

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
([what a provider session is held to](../providers/what-a-provider-session-is-held-to.md#capability-validation)).

The adapter finds the cache in the same state directory as the run's scratch
folder, refuses a cache that is a link, creates the cache through the confined
writer with a pinned directory handle, and sets `GOCACHE` to the same resolved
cache path. The run's scratch folder is
`scratch/<run id>/` in the harness's state directory, outside the repository
and its `.git` directory, cut by the harness before the run starts and removed
with the run's worktree; the adapter grants it only after confirming it is that
one folder, reached through no link, and refuses to start the run otherwise
([the ruling](../../decisions/developer-run-scratch-outside-git.md)). It does not
grant the whole Git directory, anything else in the state directory, another
run's scratch, or an inherited cache path. A Claude Code developer is given the
same two folders, the cache and its scratch folder, as its sandbox's added
write paths, `sandbox.filesystem.allowWrite`, and nothing else in the state
directory.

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

Every Codex test that starts the installed CLI — this one, the test that the CLI
takes each option where the adapter passes it
(`TestTheInstalledCLIKeepsTheCommandContract`), the test that a developer's
turn starts no MCP server (`TestTheInstalledCLIStartsNoMCPServerForADeveloper`),
and the native-resume regression below — runs only in `make codex-resume`.
Each skips unless `YOYODYNE_CODEX_INSTALLED_CLI=1`, which only that target sets,
so `make test` never starts a real Codex, wherever it runs and whatever is on
the search path. Even a turn that asks no model opens a session that tries to
reach OpenAI's servers, which a test suite must not do: it can spend money, and
it fails or skips wherever the network is closed. `TestMakeTestStartsNoRealCodexCLI`
puts a Codex that records being started on the search path and checks that none
of them starts it.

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
YOYODYNE_CODEX_INSTALLED_CLI=1 go test ./internal/backend/codex -run TestNativeResumeReplacesSavedDirectoryGrants -count=1
```

With that variable set, the regression runs when Codex is installed; an absent
CLI skips it. Refusal to start the local server or execute the native sandbox fails the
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

`make test` skips the regression without the variable, and the harness's
checks hide the provider CLIs besides. `make codex-resume` is the check that
runs it, with the other three tests above, with the real Codex present, outside
any developer run's sandbox, and records whether it passed. A failure of any of
the four fails the check; only the regression has to have passed. A skip never reads as a pass: where the test skips — Codex
not installed, or a developer run — the target says the check
[could not run](runs.md#a-check-that-could-not-run), giving the test's own reason, so
it spends no repair attempt and the change goes on. Only a test that ran and
failed fails the check. Signing in to Codex and its usage limits cannot stop
it, because the test talks only to a stand-in model server it starts on the
same machine. It is a path check for a change touching what
[`scripts/codex-resume.paths`](../../../scripts/codex-resume.paths) lists — the
Codex adapter, its test, and what it runs in — and on every other change the
run's record names it as not run because the change touches nothing that list
covers. This repository's `.yoyodyne/config.yaml` names it with the provider
CLIs left on its search path; a project adding the same entry restarts every
running part of the product onto a build that reads `needs_provider_clis`
first, because a part that cannot read a key goes on without it, or on a build
from before parts could do that, refuses the whole file
([a setting a running build does not know](scheduling.md#a-setting-a-running-build-does-not-know)):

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
[the verbs that record a person's decision](../choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it)
— `yoyo pause`, `yoyo resume`, `yoyo release`, `yoyo artifact approve` — read
to refuse a shell an agent opened. A check the harness runs itself does not
carry it: a check is the project's command, launched by the harness rather
than by an agent.

### What a check leaves in its temporary folder

[The maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass)
clears what checks killed with the harness left behind, in its
`temporary-folders` step ([the design](../../designs/low-disk-space.md),
section 5). Each check's own folder under `yoyodyne/` is removed once its run
or check is not going: a run's when nothing holds the run's lease, which the
step holds while it removes the folder; a merge queue candidate's when nothing
holds its queue's worker lease; and a check of the main branch's when this
harness's run of main's checks is not under way and nothing in the folder has
changed for the age below, since that name does not say which factory on the
machine ran it. The throwaway folder of the live sandbox checks is removed by
that age alone. A folder whose run or queue entry this harness has no record
of, which may be another factory's, or whose record cannot be read, is left,
with the reason. In the harness's temporary folder and in Claude Code's session
temporary folder (`/tmp/claude-<user id>`), each Go build folder (`go-build`
followed by digits) in which nothing has changed for
`execution.temp_leftover_age_hours`, 24 by default, is removed. A running test
binary changes nothing in its folder for as long as it runs, so the age is what
keeps one in use safe, and which processes have a folder open is not asked. The
step says each folder it removed with its size, the space freed in all, and
each folder it left with why; the supervisor's log keeps the whole list. A link
is removed as a link. A pass a restart cuts short leaves the rest for the next.

## The environment the harness's own Git and forge commands run in

Every Git command the harness runs itself gets that same list, and for a reason
of its own. Git runs hooks, and a hook is a program the repository supplies and
the harness executes: `git worktree add` runs `post-checkout`, a ref update runs
`reference-transaction`, and both of those live in `.git/hooks`, which every
worktree the harness cuts shares. So a Git command that inherited the harness's
environment handed whatever that environment carried to a program the harness
never wrote — the Slack tokens included, by a path the run's own built
environment says nothing about.

The same `PATH` with the bd script first, described above, is what keeps bd's
part of this repository's hooks (in `.beads/hooks`) from running for those
commands. The hooks themselves still run, so the project's own part of each
hook, such as the tracker export before a commit, does what it always did.

**The forge credential is added to the forge commands and to nothing else.**
Those are the `gh` invocations the harness makes and the Git commands that reach
a remote — the push, the fetch, `ls-remote`, and the delete of a merged branch.
They carry, on top of the list above, whichever of `GH_TOKEN`, `GITHUB_TOKEN`,
`GH_ENTERPRISE_TOKEN`, `GITHUB_ENTERPRISE_TOKEN`, `GH_HOST`, `GH_CONFIG_DIR`,
`GIT_ASKPASS`, `SSH_ASKPASS`, `GIT_SSH`, `GIT_SSH_COMMAND`, and
`GIT_TERMINAL_PROMPT` the harness's own environment holds. Every local Git
command — a diff, a ref update, a checkout, a `worktree add` — gets none of
them, so the hooks those run have no forge credential to hand out. Handing every
Git command a token so that the push would have one is exactly the arrangement
this replaces.

`SSH_AUTH_SOCK` is not on that second list and does not need to be: it is on the
standing one above, so **a project whose remote is SSH pushes through the agent
exactly as it always did** — every process the harness starts carries the socket,
and the keys stay with the agent holding them. It is worth saying because the
absence reads like an omission, and the cost of it actually being one would be
every run stopping at integration on every installation with an SSH remote.

## Installing a project's dependencies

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
[Installing a project's dependencies before a developer run](../../designs/project-dependencies-in-runs.md)
is the design the rest follows.

## Declaring the environments a work item's criteria need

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

### Where a check and a test run

An environment's `check` and its `test` always run in the same place, and
`where` chooses it.

- **`where: developer`**, the default, runs them under the restrictions the
  run's developer's own commands run under. Claude Code has no way to run one
  command under its own sandbox, so for a Claude Code developer the harness
  runs the command on macOS with `sandbox-exec` under its own copy of Claude
  Code's sandbox rules. Like Claude Code's, the copy refuses everything and
  allows only what it names: no network but localhost, no socket file, writes
  only to the worktree, the repository's Git directory, the shared build
  cache and the run's scratch folder (which is also its `TMPDIR`), the harness's `services/` folder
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

### A prerequisite installed for the whole machine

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

### Complete examples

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
added to the machine's own list of simulators. The `test` script named above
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

The `ready.apk` the check installs is any small app the project keeps for this check;
the check passes only once the emulator has started, the app is installed and
its first screen has opened. The emulator's own ports and its adb server's port
are fixed in the script, so two runs checking it at once on one machine need
different ones. The `test` script, `integration-android.sh`, starts the emulator the same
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

### The Environments: line on a work item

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

### What happens to a run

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
  ([what stops a run](../run-stops/causes-and-refusals.md)). The item is held for the development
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

### The test, after the developer submits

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
review does not start until every such test has finished and its result is
recorded. The reviewer is given each test's result recorded on the commit under
review, with that commit, the command, where the test ran and the end of what it
printed, then the list of environments still to be checked, then each
environment's check from before the developer's turn with the end of what it
printed, so a check that tries the environment more than once, such as a
browser check loading two pages, shows how each try ended. A test result
recorded on any other commit is never shown to it. The merge candidate's checks
do not run the tests again.

### What a check or a test may change

Each run of a `check` or a `test` is given an empty folder of its own, named in
`YOYODYNE_TEST_SCRATCH`, under the run's scratch folder at
`scratch/<run id>/environment-runs/`, and the folder is removed when the command
ends, pass or fail. A test that changes state, such as starting a disposable
server, booting a simulator device or making a browser profile, does it there
and stops what it started itself; the harness starts none of them.

### A change that lands with environments still to be checked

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

[Checking a run's environment before implementation starts](../../designs/checking-a-run-environment.md)
is the design all of this follows.
