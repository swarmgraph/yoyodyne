---
id: setting-up-the-director
kind: guide
title: Setting up the director on a new Mac, from nothing installed to every factory on one page
covers:
    - internal/cli/directorwatch.go
    - internal/cli/onedashboard.go
    - internal/cli/directordashboard.go
    - internal/machinedash/people.go
checked_at: ea9c7629ad3f0ce6950589e7bc9cb5778e578593
built: built
parent: director-and-watch
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-23T19:56:32.180882Z
    reason: 'The Lead Product Manager named the director setup guide (yoyodyne-0h8pb) first for this pass: step 5 said its three keys were the only ones, but the build on main at commit 37953b94 also takes model (internal/director/director.go, Config), defaulting to claude-opus-5-5 (internal/director/ai.go, DefaultModel), read afresh at every AI director turn (internal/cli/directorchat.go, directorTurn), with no setting for effort. Checking the same code showed two more mistakes in the section, corrected here: the watch reads the file at every reading rather than only as it starts (internal/director/watch.go, Pass), and a refused file does not stop the watch from starting but makes every reading fail and tell nothing (internal/cli/directorwatch.go). Only dashboard.people waits for a restart (internal/cli/directordashboard.go). The folder list gains the AI director''s records. Steps 1 to 4, 6 and 7 are unchanged.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-23T19:56:32.180882Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6821, for document-6821.1 under the automatic approval policy
---
# Setting up the director on a new Mac, from nothing installed to every factory on one page

Part of: overview > director-and-watch

This guide is for someone who wants to run several factories on one Mac as a set: each factory is a Yoyodyne harness working on its own product, and the director reads all of them, tells you when one stops, lists the decisions waiting on you across them, and serves one dashboard page for all of them. It starts from a Mac with nothing installed and ends with the director running, and it says how to check it and how to turn it off. What each director command shows once it runs is in [reading every factory on this machine](reading-every-factory.md); setting up one factory on its own is in [setting up](setting-up.md).

Follow the steps in order. Each one ends with a command that tells you whether it worked.

## 1. Get a build that has the director

v0.9.0 is the first release that carries the director ([its notes](../releases/v0.9.0.md)). Once its release page is published, the install script in the [readme](../../README.md#install) gives v0.9.0 or newer: install with it, check with the two commands at the end of this step, and go on to step 2. A release before v0.9.0 has no director, so until v0.9.0's page is published, or if `yoyo director help` prints no director commands, build `yoyo` from source as below.

What a new Mac needs first:

- Git and `make`, which come with Apple's command line tools: `xcode-select --install`.
- Go 1.25 or newer, from [go.dev/dl](https://go.dev/dl/).
- [Beads](https://github.com/gastownhall/beads) (`bd`), the tracker every factory uses.
- [Claude Code](https://code.claude.com/docs), installed and signed in, which every factory's roles run on.

Then build and install one copy of `yoyo` at a fixed place, and use that copy for every factory and for the director:

```sh
git clone https://github.com/swarmgraph/yoyodyne
cd yoyodyne
make build                                   # writes ./bin/yoyo
mkdir -p ~/.local/bin
install -m 0755 bin/yoyo ~/.local/bin/yoyo   # or /usr/local/bin if you can write there
```

Put that directory on your `PATH` if it is not already, and open a new terminal. Check it:

```sh
yoyo version
yoyo director help    # prints the director's commands; a build without the director does not
```

One fixed copy matters because each factory's launch agent, and the director's own, name the binary they were started from. To take up a newer build later, build again and install over the same file; `yoyo director update` then asks every factory to move onto it.

## 2. Set up each factory

Set up every product as a factory of its own, exactly as for a single one. In each product's repository:

```sh
cd path/to/product
bd init        # only where the repository has no tracker yet
yoyo setup     # asks before each step; accept the launch agent, so the factory starts with the machine
yoyo status
```

If `yoyo status` says the factory is not running, start it with `yoyo start`. Each factory needs its own product id; a second repository under an id already bound is refused by `yoyo setup` and `yoyo start`, which name `yoyo project rename`.

When every factory is set up, check that the machine knows all of them:

```sh
yoyo project list
```

It names every project on the machine, the repository each is bound to, and whether that repository is still there. The director covers every project this list names, less any its configuration leaves out (step 5). A factory missing from the list is one the director will not see; go back and set it up. A project shown as kept in the earlier home is moved with `yoyo home migrate`, run from its checkout, as [setting up](setting-up.md#moving-into-the-machine-home) describes.

## 3. Start the director

From any directory:

```sh
yoyo director start
```

On macOS this changes three things.

- **The watch's launch agent.** It installs `~/Library/LaunchAgents/com.yoyodyne.director.plist`, which runs the director's watch now and again each time you log in, and starts it again if it crashes. The watch reads each factory five minutes after its last reading ended, and one minute after a reading that first finds it Not readable, Stopped, Paused or Stuck after Working or Idle, and tells you when one stops, pauses, gets stuck or cannot be read. It needs no AI provider, so you are still told when every factory's provider login has lapsed.
- **The one dashboard's launch agent.** It then installs `~/Library/LaunchAgents/com.yoyodyne.director.dashboard.plist` from the same binary, which serves one page for every factory at `http://127.0.0.1:8760/`, on this machine only.
- **Each factory's own page gives way to the one dashboard.** Every factory whose configuration does not state `services.dashboard.serve` stops serving a page of its own address, and serves its pages only through the one dashboard, under `/factories/<name>/`. Its supervisor makes that move by itself when the one dashboard starts, and moves back when `yoyo director stop` removes it. A factory that should keep its own page states `serve: own` under `services.dashboard` in its configuration. `yoyo doctor`, run in a factory, says which it does and why.

Run `yoyo director start` again whenever you install a newer build: it moves the watch, and then the one dashboard, onto the binary you ran it from, rather than starting a second watch.

## 4. Sign in to the one dashboard

The page asks for a token once, and keeps it in that browser for that address.

**The shared token reads everything and acts on nothing.** Print it with:

```sh
yoyo director dashboard token
```

and paste it into the page. The one dashboard makes a new shared token every time it starts: after a machine restart, after `yoyo director start` moves it onto a new build, and after a crash. When the page asks again, print the token again. With the shared token you can read every factory, but every approve, decline, answer or question you send from the page is refused, because the shared token stands for nobody.

**Your own token lets you act.** For now only the operator may be bound to one, and the name you bind must be the same name every factory lists you under in its own `operators` settings, holding the grants the act needs, such as `own-intent` ([the operators setting](configuration/agents.md#operators)). Each factory checks that name against its own settings before it acts, so a factory that does not list you refuses what you send it. From start to finish:

1. Make sure `yoyo director start` has run on this build (step 3). An older watch refuses a configuration with keys it does not know, and would stop telling you about factories.
2. Make a token of at least 64 characters and store it, in either place.
   - For `token: keychain`, in the file `services/secrets/yoyo-director-dashboard.<name>` under the machine home, readable by you alone, with your name in place of `mason`. Earlier builds kept it in the macOS login keychain, where any session the harness starts can likely read it; the one dashboard moves an entry it finds there into this file as it starts, and says so. The second command waits for the token: paste it from the first line, press Return, then Control-D:
     ```sh
     openssl rand -hex 32
     (umask 077 && mkdir -p ~/.yoyodyne/services/secrets && cat > ~/.yoyodyne/services/secrets/yoyo-director-dashboard.mason)
     ```
   - Or in a file only you can read, under the machine home (`~/.yoyodyne` by default; `yoyo project list --json` names it as `home`):
     ```sh
     (umask 077 && mkdir -p ~/.yoyodyne/services/director-dashboard && openssl rand -hex 32 > ~/.yoyodyne/services/director-dashboard/person.mason.token)
     ```
3. Bind it by name in the director's configuration (step 5), naming which store holds it and never the token itself:
   ```yaml
   dashboard:
     people:
       mason:
         token: keychain   # or: file
   ```
4. Wait up to ten seconds: the one dashboard reads `dashboard.people` again every ten seconds while it runs, so the binding and the stored token take effect without a restart, in whichever order you write them. Running `yoyo director start` also restarts it and says whose own token it now accepts, such as `the one dashboard accepts mason's own token`, or, on standard error, why it does not.
5. On the page, choose to use a different token and paste your own. The page then says who you are signed in as.

A token that is too short, is the shared token, or cannot be read binds nobody, and the one dashboard says why in `director/dashboard.log` in the machine home, with the command that stores a missing one. Your own token does not change when the one dashboard restarts.

## 5. The director's configuration: `director/config.yaml`

The director's configuration is one file, `director/config.yaml` in the machine home, which is `~/.yoyodyne/director/config.yaml` by default. It is optional: with no file, the director covers every project `yoyo project list` names, tells you by desktop notification only, binds nobody to a token of their own, and runs the AI director on `claude-opus-5-5`. Create the folder and the file yourself; nothing writes it for you.

The whole file, with every key this build takes:

```yaml
# Projects the director leaves out, by product id. Every other project
# `yoyo project list` names is covered.
leave_out:
  - scratch

# A Slack incoming webhook; every message the watch shows as a desktop
# notification is also posted here. It is your credential: it is kept only
# in this file and never shown or logged.
slack_webhook: https://hooks.slack.com/services/T000/B000/XXXXXXXX

# The model the AI director runs on, the one that coordinates a change
# spanning several products. Left out, it is claude-opus-5-5. It chooses a
# model and nothing else: no key here changes what the AI director may do.
model: claude-opus-5-5

# The person bound to a token of their own for the one dashboard (step 4).
# For now at most one entry, the operator's.
dashboard:
  people:
    mason:
      token: keychain   # or: file
```

`leave_out`, `slack_webhook`, `model` and `dashboard.people` are the only keys this build takes; a later build may take more, and its own copy of this guide lists them. There is no setting for how hard the AI director thinks, and none for its tools. A key the build does not know makes the whole file refused. The watch goes on running, but every reading then fails and nothing is told to you, and `watch.log` says why each minute, so check the file after every change with `yoyo director status`, which reads it too and shows the error. Because the file holds the webhook, keep it readable only by you: `chmod 600 ~/.yoyodyne/director/config.yaml`.

When a change takes effect depends on the key. The watch reads `leave_out` and `slack_webhook` afresh each time it wakes, at least once a minute, even when no factory is due to be read. The AI director reads `model` afresh at every turn it takes. The one dashboard reads `dashboard.people` again every ten seconds while it runs, so a change to it needs no restart.

The folder also holds what the director keeps for itself, none of which you edit: `alerts.json` (what the watch last told you about each factory), `watch.lease`, `watch.log` and `dashboard.log`, `changes/` for changes that span products, and the AI director's own records, `conversation.jsonl`, `turns.jsonl` and `calls.jsonl`.

## 6. Check that it all works, and turn it off

**Check it:**

```sh
yoyo director status     # the first line says whether the watch is running; then each factory's state
yoyo director waiting    # the decisions waiting on you, factory by factory
```

Every factory should show as Working or Idle. One shown as Not readable gives the reason: most often its launch agent names a binary that is not there, which `yoyo setup --launch-agent` in that factory writes again. Then open `http://127.0.0.1:8760/` and sign in (step 4): the All factories page should show one block per factory, and each factory's page should open under it. A factory whose page says it does not serve the one dashboard is either set to `serve: own` or on a build without it; `yoyo doctor` in that factory says which. If something does not start, read `watch.log` and `dashboard.log` in the director's folder.

**Turn it off:**

```sh
yoyo director stop
```

This stops the one dashboard and removes its launch agent, so every factory goes back to its own page, and then stops the watch and removes its launch agent, `~/Library/LaunchAgents/com.yoyodyne.director.plist`, too. It says what it stopped, and that nothing starts the watch or the one dashboard again, at login or otherwise, until you run `yoyo director start`, which puts both launch agents back. Running `yoyo director stop` again when the director is already stopped does no harm and says the same.

It does not stop a factory. Each goes on running under its own launch agent, and `yoyo stop` in its repository stops it.

## 7. Away from macOS

The director runs elsewhere too, but nothing keeps it running, and it can only tell you through Slack.

- `yoyo director start` starts the watch in the background with no launch agent, so nothing starts it again if it ends or the machine restarts. Start it again yourself, or run `yoyo director start --foreground` under whatever keeps programs running on that machine.
- Nothing starts the one dashboard. Run `yoyo director dashboard` yourself, in a terminal of its own; it prints its shared token as it starts, and `yoyo director help` gives its options. While it runs, a factory that does not state `services.dashboard.serve` still serves its own page, because the move onto the one dashboard follows its launch agent, which exists only on macOS.
- There are no desktop notifications: a factory stopping is told only to the Slack webhook in `slack_webhook`, so set one, or nothing tells you.
- `yoyo director stop` stops the watch; stop a one dashboard you started by hand yourself.
