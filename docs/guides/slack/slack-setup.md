---
id: slack-setup
kind: guide
title: 'Reporting into Slack: setting it up'
covers:
    - internal/cli/slack.go
    - internal/cli/setup.go
    - internal/doctor/slack.go
    - internal/slack/launch.go
    - internal/slack/launch_unix.go
    - internal/slack/launch_other.go
    - internal/slack/envfile.go
    - internal/slack/presence.go
    - internal/slack/socketmode.go
    - internal/slack/supervise.go
checked_at: 779c822a2dc4322b09c93b00471f7f17eb506893
built: built
parent: slack
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T05:26:07.913711Z
    reason: The guide said a stranger's later messages in a thread are 'read after that'; the code (internal/slack/stranger.go refuse) only records them in the sink's log and neither answers nor acts on them, as the slack part says. Only that sentence changes, plus one phrase reworded to plain words so the word check passes.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T05:26:07.913711Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 78, for document-78.1 under the automatic approval policy
---
# Reporting into Slack: setting it up

Part of: overview > slack

This guide is for the person setting up Slack reporting for a project: creating
the app, storing its two tokens, starting the process that posts, and checking
it is actually reporting. It also answers what an error from it means, and where
the tokens may and may not go. What the channel then shows is in
[reading the Slack channel](slack-channel.md), and replying to the app,
answering what it asks and @-mentioning it are in
[talking to the harness from Slack](slack-steering.md).

Work the harness runs on its own is acceptable only while it is visible, and
today "visible" means a terminal somebody is sitting at. This is the same
account of the work, in a Slack workspace: **one thread per work item, one
message per milestone**, and every report an agent files carried through, as the
agent wrote it, at the severity it was filed under. Each thread's opening message
also carries **what its item is doing right now**, as a reaction, so the top of
the channel reads as a status board — see
[the channel as a status board](slack-channel.md#the-channel-as-a-status-board).

Who each message is from is worth being precise about. Each persona speaks under
its own name and face: the developer talks about the change it is making, the
reviewer about the change it is judging, the development manager about the
queue. What no persona did — a promotion, a merge, the operator's own switches —
arrives from **Yoyodyne** itself, because "the harness promoted this" is a real
account of a real act and no agent performs one. What an agent actually wrote —
a report, the argument in a proposal — is carried through word for word under
that agent's name.

Every one of those names says which product it is speaking for, taken from
`product.id`: **Development Manager (yoyodyne)**, **Yoyodyne (yoyodyne)**, and so
on for every speaker. An operator with a second product in development is reading
a second harness, and the name is the only thing a message carries that says
which one is talking.

None of that costs a model call. Every milestone is rendered from the record by
a fixed line per role, so the channel is deterministic and no model sits between
a fact and its reporting.

Nothing it posts is an act of its own. A separate process you start reads the
harness's own durable records and posts from them, so:

- Nothing waits on Slack. A workspace that is down, slow, or misconfigured
  changes nothing about any run — no wait, no failure, no parked work.
- Nothing is lost. The process catches up from its own cursors when it comes
  back, so an outage delays messages rather than dropping them. A process killed
  between posting a message and recording that it posted repeats that one
  message; the durable record is the authority and this is a view of it.
- Catching up does not flood the channel. Messages go at about one a second,
  which is what Slack keeps accepting indefinitely, and a backlog too deep to
  post one message at a time is summarized per thread instead of replayed. See
  [coming back from a long gap](slack-channel.md#coming-back-from-a-long-gap).
- No run and no agent ever holds a Slack token. The tokens live in this one
  process's environment and nowhere else — never in `.yoyodyne`, never in a
  prompt, never in a run — and the harness builds every run's environment from
  an allowlist rather than handing down its own, so a token exported in the
  shell that started it stops at the harness. See *Where the tokens go* at the end of this guide.

Replies go the other way, and only for the people you say. An instruction in a
work item's thread, from somebody this project granted `direct-work`, is recorded
as a directive against that item and reaches the work exactly as one typed at a
terminal does; a question in the same thread is answered by the Lead Product Manager
there and recorded as nothing; anybody else the `operators` mapping names is
answered saying it was not acted on, and anybody it does not name is told once
that this app does not know them and who to reach out to instead. A project that
has named nobody is steered by nobody, which is what every workspace is until you
add yourself. See
[steering the work from a thread](slack-steering.md#steering-the-work-from-a-thread).

Setting this up takes about five minutes and needs a Slack workspace you can
install an app into.

**`yoyo setup` offers to do steps 4 and 5 for you**, which are the two that
happen on your own machine: it asks which channel to report into, writes the
configuration block, and then asks you to paste each token, which the terminal
does not show, and writes it to the files step 5 describes. It will not overwrite a
pair that is already stored. Steps 1 to 3 are on Slack's screens and step 6
starts a process, so those stay here and stay yours; read them either way, since
what setup asks you to confirm is that you have done them.

## 1. Create the app from the checked-in manifest

The app is described by [`manifest.yaml`](../../slack/manifest.yaml), checked in under `docs/slack`.
Creating it from the manifest rather than by hand is what makes two workspaces
set up a month apart the same app, with the same scopes.

1. Go to <https://api.slack.com/apps> and choose **Create New App** → **From an
   app manifest**.
2. Pick the workspace.
3. Paste the contents of `docs/slack/manifest.yaml`, review the summary Slack
   shows you, and create it.

Slack will warn that Socket Mode needs additional setup in App Settings, and
that you can create the app first. That is not a refusal. Socket Mode is how
events reach a machine behind NAT, and it needs an app-level token; there is
no app yet to hang one on. Create it. The token is the next step.

If Create itself is blocked — some workspaces treat the warning as a hard
stop — paste the manifest with `socket_mode_enabled` set to `false` and the
`event_subscriptions` block removed, create the app, then continue from
step 2 and turn Socket Mode on there. Events without a request URL require
Socket Mode, so they cannot go in until it is actually on. Once it is, paste
the original manifest back in under *App Manifest*.

**The one thing the manifest cannot carry is the icon.** Slack takes an app's
image through its own upload and not through a manifest, so this is the single
part of the profile you set by hand: *Basic Information* → *Display Information*
→ **App icon**, and upload [`docs/slack/app-icon-v1.png`](../../slack/app-icon-v1.png),
which is checked in beside the manifest and beside the role faces in
[`avatars/`](../../slack/avatars) at the 1024px Slack asks for. It is the same engraved gear
the harness speaks under in the channel, so the app and its messages read as one
thing. Skipping it costs nothing but the grey placeholder Slack assigns every
app that has not been given a face.

The manifest says what each scope is for. The two that read messages —
`channels:history` and `groups:history` — are what carries a message in the
channel back to your machine: a thread reply, which is how the harness is
steered, and an @-mention of the app, which is answered and — for anything that
is not a question about the standing — taken to the Lead Product Manager. An operator
who would rather not do either from Slack can delete those two scopes and the two
`message.*` events beside them: everything else in this document still works, and
nothing typed in the channel ever arrives.

`im:write` is used for two classes of message and only those two, sent directly
to whoever step 4 grants `direct-work`. The first is **the harness reporting
itself degraded**: the harness having started nothing at all while work was ready,
[the provider holding every role](../reporting/reporting-into-slack.md#the-provider-holding-every-role)
with nothing configured to fail over to,
[a provider nobody is logged into or nobody can reach](../reporting/reporting-into-slack.md#a-provider-nobody-can-reach),
and a line that has stopped over ready work —
which is the one of them that is *asked* rather than reported, with the answers
numbered and your reply in the thread as the decision; see
[deciding a stopped line from a direct message](slack-steering.md#deciding-a-stopped-line-from-a-direct-message). The provider nobody is logged into is sent directly the
moment it is seen — naming the provider, the account, and the exact command
that logs it in again — and tagged to those same members by id in the channel
the first time; it is sent directly again at most once an hour while it
stands, and a short direct note says when the provider answers again. A
provider nobody can reach is not yours to act on, so it is said once in the
channel and sent to nobody directly. The second is **advisory-once** — a
fact said exactly once and never repeated:
[a finding that needs your hand](../reporting/slack-messages-that-need-you.md#a-finding-that-needs-your-hand)
— a report the Lead Product Manager handled as yours, or the architect or the
development manager did where it was addressed to that role, a stopped run the
development manager escalated to you, or the batch
of recommendations an owning role argued on a recurring pass over the changes
proposed to its documents — which is
tagged to you by member id as well, since it is yours to act on. Each finding
is sent once rather than repeated;
[a claim the harness gave back](../reporting/reporting-into-slack.md#an-item-claimed-with-nothing-working-on-it)
and a value the project's template has improved are said in the channel and
sent to nobody directly, because neither waits on anybody;
a session left on an older build is said in the channel and sent to nobody
directly, because the ownership registry gives none of its causes to you
([the reporting guide](../reporting/README.md) says when it is said at all);
the provider holding every role is sent when it is first seen, so you are told,
and its repetitions stay in the channel — critical once it has stood past six
hours — because the ownership registry gives it to the harness rather than to
you; the
stall is sent again with every heartbeat it stands, tagged to those members by
id in the channel as well, because a line that has stopped for reasons nobody
can name is the one state that gets louder rather than quieter; and the stopped
line is asked once per state per person. A brake hold is never tagged to you
or sent to you hourly: once it is escalated — by the development manager, or by
the harness once its summons-and-probe loop has gone round its configured number
of times — it is the Lead Product Manager's to decide, and its hourly line stays
in the channel; the brake's trip is sent directly the once, the moment it is recorded, naming
the runs it counted and `yoyo release`; and either escalation — hers or the
harness's — is also sent directly the once, the moment it is recorded, so you
are told and may release it. Removing the scope costs those direct
messages and nothing else: the stale-build message, the hold, the stopped
line, the provider nobody is logged into or nobody can reach, and each finding
are in the channel either way, the
stall and the brake hold are still tagged there, and the stall is in the durable
record `yoyo status` reads back.

`im:history` and the `message.im` event beside it are what carry what you say in
a direct message with the app back: your reply to an ask, and a message there
that @-mentions the app, which is answered exactly as one in the channel is.
Remove them and you are still asked; what you answer never arrives, and nothing
is recorded. The message events are scoped to conversations this app is in, so
what it can read is the channel it was invited to and the direct messages it
has with people — never anybody else's.

## 2. Install it and take the two tokens

1. *Basic Information* → **App-Level Tokens** → **Generate Token and Scopes**.
   Give it any name, add the `connections:write` scope, and generate it. It
   starts `xapp-`. This is the token that opens the Socket Mode connection;
   without it the app has no way to reach your machine. If *Socket Mode* in
   the left nav is still off after this, turn it on — that is the additional
   setup Slack asked for when you created the app.
2. **Install to workspace** on the app's *Basic Information* page, and approve
   the scopes.
3. *OAuth & Permissions* → copy the **Bot User OAuth Token**. It starts `xoxb-`.

Keep both somewhere your shell can read them and nothing else can. They are
credentials for posting into your workspace.

## 3. Invite the app to the channel

Create or pick the channel the threads should be opened in, and invite the app
to it:

```
/invite @yoyodyne
```

An app that has not been invited is refused by Slack with `not_in_channel`. The
sink says that once and then waits it out quietly, retrying every few minutes
without repeating itself: what clears it is you inviting the app, and a log line
every fifteen seconds until you do would not make it clear any sooner. Nothing is
lost while it stands — the cursors do not advance past a message that was never
posted — and the sink says so again when the workspace starts accepting messages.

Take the channel's id while you are there: **channel name → About → the id at
the bottom**, which looks like `C0123456789`. A name works too, but an id
survives somebody renaming the channel.

## 4. Tell the project where to report

In your project's `.yoyodyne/config.yaml`:

```yaml
slack:
  enabled: true
  channel: C0123456789
```

**It is already in the file, commented out.** `yoyo init` scaffolds this block,
and an `operators` example beside it, under a paragraph pointing back at this
document — so the work here is deleting the leading `# ` from each line and
putting your own channel id in. A configuration written before that existed has
no such block; adding one is the same three lines.

A project that enables reporting without naming a channel is refused when the
configuration loads, before any work is claimed. A project that says nothing
about Slack reports nothing, which is every project until it opts in.

Each speaker has a face as well as a name, and the face is yours to change —
including to a custom emoji this workspace already has:

```yaml
slack:
  enabled: true
  channel: C0123456789
  avatars:
    developer: ":ship-it:"
    harness: https://example.com/faces/yoyodyne.png
```

Keys are roles, or `harness` for what no persona did; values are an emoji
shortcode or the https URL of an image. Leave a speaker out to keep the picture
the harness ships. Both shapes work with the scopes the manifest already asked
for, so neither costs a reinstall. **The names are not configurable** — only the
picture is: who speaks is a claim about who did the work, and that stays the
harness's to make. The product each name carries is not a choice either; it is
read from `product.id`.
[Configuring the agents](../configuration/agents.md#avatars) has the whole of it.

Who may steer the harness from a thread is not part of this block. It comes from
the top-level `operators` mapping, which is where the project says which humans
it recognizes — and a human is bound there by all of their identifiers rather
than by their Slack one:

```yaml
operators:
  your-name:
    git_email: you@example.com
    slack_member_id: U01234567   # your profile → "Copy member ID"
    grants:
      - direct-work
```

The allow-list is then derived: the humans granted `direct-work` who have bound
a member id, and nobody else. Until somebody is on it, every reply is answered
saying it was not acted on, which is what a workspace gets by default. The member
id lives in the configuration rather than in the environment because it is
identity rather than a secret.

The mapping is also who this app *knows*, which is the wider list: everybody with
an entry here, whatever you granted them. Somebody with no entry at all is told
once per thread that this app does not know them, and the names in this mapping
are who they are told to reach out to — so an entry with no grants is worth
writing for a colleague who should be recognized without being able to steer
anything. A mapping that names nobody says this to nobody.
[The agents configuration guide](../configuration/agents.md#operators) has the rest of the
mapping, including the other grant and the namespaces you can bind.

> **Moved:** this used to be `operators` *inside* the `slack` block. It is not
> accepted there any more, and a configuration that still has it is refused when
> it loads, with a message naming the entry to write instead.

## 5. Store the two tokens under this project's names

They go in the sink process's environment and nowhere else, and they are read
into it from two files in the harness's services folder, `services/secrets/`
under the state directory. Each is readable by you alone, and every session the
harness starts — a developer run, a reviewer, a management role — is refused
that folder, so none of them can read a token. On every platform:

```sh
# once, with <state> as the state directory `yoyo doctor` names under `state`,
# and <product id> as the `product.id` in .yoyodyne/config.yaml; paste the
# token, press Return, then Control-D:
(umask 077 && mkdir -p <state>/services/secrets && cat > <state>/services/secrets/yoyo-slack-bot.<product id>)
(umask 077 && mkdir -p <state>/services/secrets && cat > <state>/services/secrets/yoyo-slack-app.<product id>)
```

The token is pasted rather than written on the command line, so it never
reaches your shell history. A file anybody else can read, a folder anybody else
can open, a link, or a file another user owns is refused rather than used, and
`yoyo doctor` says which and why; it is not repaired, because a token others
could read may already have been read.

Earlier builds kept the pair in the macOS login keychain. An entry made there
with no list of allowed programs can be read by any process running as you,
which includes a session the harness starts. The product's next start moves each
entry into its file, reads the file back, and only then deletes the entry from
the keychain, saying in the supervisor's log what it moved; an entry it could
not move is left where it was and tried again at the next start. `yoyo doctor`
names any entry still in the keychain under `keychain-secrets`. Setup no longer
writes to the keychain.

Earlier versions of this guide also offered `~/.config/yoyo/<product id>/slack.env`
as a place to keep the pair. It is under your home, where a session the harness
starts can likely read it, so it is no longer used. If yours assigns both tokens, the product's
next start writes each to its file above, reads both back, and only then takes
the two lines out of `slack.env`, keeping every other line and the file's mode,
or removes the file where nothing is left in it but comments, blank lines and
`YOYO_SLACK_SECRET_NAMESPACE`. The supervisor's log says what moved. A move that
fails leaves `slack.env` as it was and is tried again at the next start. Where a
file above already holds a different token, nothing is moved: `yoyo doctor`
names both files under `slack-env-file` and gives the command that stores the
one you want. It also names there a `slack.env` the start will not move, such as
one that assigns only one token, and says why.

**The names carry the product deliberately.** A generic pair is
indistinguishable between projects, and indistinguishable is how a sink ends up
posting one project's work into another project's channel: running more than one
harness on a machine is the ordinary case, not the exotic one, and under a shared
name every check of the form "a Slack token exists" passes for all of them while
at most one of them is right. Under these names, `yoyo doctor` can ask whether
*this project's* secrets are stored.

## 6. Start the sink

The harness does this for you:

```sh
yoyo slack ensure
```

It starts a sink only if nothing is reporting for this product, reads this
project's own token files into that one process, and returns either way — so
it is what an unattended pass can run every few minutes as well as what you type
once. It prints what it did, in one of four ways: a sink already running, a sink
it started and the pid it started as, the stored items it could not read, or
reporting turned off for this project so there is no sink to run. Nothing it
prints is a token. It fails only on the third, which is the one outcome somebody
has to do something about; a project reporting nowhere is healthy and says so.

**The product's supervisor makes this start for you.** Enable the Slack service
in the configuration's [`services`](../configuration/configuration-services.md#services) section and
[`yoyo start`](../starting-and-stopping.md) starts
the sink with the rest of the product — the same lease-checked start as above,
from the same token files — and starts it again whenever it dies, within the
supervisor's bounds; a sink that cannot start because the tokens are not stored
is shown as degraded by `yoyo status`, with this step's own words for what is
missing. Typing `yoyo slack ensure` yourself is still right for a product you
have not started, and a pass of your own may still call it: with a sink already
running it does nothing.

Whether a sink is running is asked of **this product's lease**, which is the
same lease the sink itself takes and one per product. That is what makes it
right on a machine running more than one harness: a `pgrep` for `yoyo slack`
matches the sibling project's sink, so a pass built on one would decide this
product's sink is running when it is the other product's, and this project would
report nothing indefinitely. The tokens come from this product's names for the
same reason. Run it in each product; the products do not see each other.

The sink it starts is in a session of its own, so it stays up when the pass, the
terminal, or the job that started it goes away, and it says what it is doing in
`sink.log` beside that product's own sink state. `--json` is the same account
for something that reads it rather than somebody.

Underneath, that is exactly the launcher below, which is what to write where you
want the sink in front of you rather than behind you.

The launcher reads this project's pair into exactly one process:

```sh
#!/bin/sh
# ~/bin/yoyo-slack-<product id> — the assignments are on the exec line, so the
# tokens exist only in the sink's environment and never in your shell's.
SLACK_BOT_TOKEN="$(cat <state>/services/secrets/yoyo-slack-bot.<product id>)" \
SLACK_APP_TOKEN="$(cat <state>/services/secrets/yoyo-slack-app.<product id>)" \
YOYO_SLACK_SECRET_NAMESPACE=<product id> \
exec yoyo slack "$@"
```

`YOYO_SLACK_SECRET_NAMESPACE` is not a credential and is not read as one. It is
how the sink records whose secrets it was launched with, so something other than
the sink can tell one that is merely running from one that is running for this
project. Leave it out and reporting works exactly as before; what is lost is
anything being able to notice when it is wrong.

It prints the workspace and channel it connected to, and then stays open until
you stop it with Ctrl-C. Leave it running in a terminal, a `tmux` window, or
whatever you use to keep a long-running process around.

To check the setup without leaving anything running, ask for a single pass:

```sh
yoyo slack --once
```

That posts whatever is due and exits.

**It reports what happens from the first time you ever start it.** A product
with two hundred runs behind it does not get two hundred threads on the day
somebody turns reporting on: work that was already over is left in the records,
where `yoyo status` and `yoyo reports` read it. Work still in flight is caught up
on in full, and the first pass prints the moment it is reporting from.

That moment is written down once, on that first pass, and every later start
reads the same one back rather than taking a new one. It matters more than it
sounds: a sink that started its history at each launch would treat everything
that happened while it was stopped as work from before it cared, and the
`critical` filed overnight is exactly the message that would go missing. Because
the moment is fixed, downtime is a gap the sink reads across — a report filed
while it was stopped, and a run that began and ended while it was stopped, are
both posted when it comes back.

If you do want to start the history over — a channel you have wiped, a product
you are re-pointing at a new workspace — stop the sink and delete
`projects/<product id>/state/slack/cursors.json` under your state root. That is
`$YOYODYNE_STATE_HOME` if you set it, the `state_root` in your `machine.yaml` if
you set that, `$XDG_STATE_HOME/yoyodyne` if you set that, and otherwise `~/.yoyodyne` — or
the earlier builds' default, `~/Library/Application Support/Yoyodyne/state` on
macOS or `~/.local/state/yoyodyne` elsewhere, while your state is still there. The sink takes a new moment on its next pass
and says which one. Leave `threads.json` beside it alone unless you also want new
threads, and `steers.json` — which is what it remembers about replies that
steered the work — alone either way: a directive settled before the new moment is
read past on its age, so starting the cursors over does not answer you again for
everything you ever steered. `refusals.json` beside them is the threads it has
already told somebody it does not know them in; deleting it says that sentence
once more in each of those threads, which is the whole of what it costs.

**Do not run two.** One sink per product: two of them hold separate thread maps,
so the second opens its own threads and posts everything twice. The second to
start is refused with a message saying so, and the refusal clears by itself when
the first one exits.

## 7. Ask whether it is actually reporting

```sh
yoyo doctor
```

A sink fails quietly — a channel that says nothing and a harness with nothing to
report look identical — so this is the verb that asks the questions the channel
cannot answer: are this project's secrets stored under the names above, is a sink
actually holding this product's lease or is there only the record of one that
died, is the sink that is running **this build**, and was it launched with **this
project's** secrets. Every finding it makes carries the command that fixes it.

The build question is the one that catches an installation that was working and
stopped. The sink is a long-lived process started from a binary that keeps moving
underneath it, so the build that is reporting and the build that is installed
drift apart with no event between them: nothing fails, nothing is logged, and the
milestones added since it started are simply never posted. In the channel that
reads as a quiet week.

Everything doctor says about reporting comes back as a **warning**, and it still
exits 0. That is the same rule as everywhere else here: reporting is an
observation and never holds anything up, so a sink you never started, a workspace that is
down, and a token nobody stored all leave a machine that runs work exactly as it
was. Do not wire `yoyo doctor`'s exit status up as a check on whether reporting
is healthy — read the findings, which name every one of these in full and carry
the command that ends it.

## When it does not work

| What you see | What it means |
| --- | --- |
| `SLACK_BOT_TOKEN is not set` | The tokens are read from this process's environment only, and the launcher in step 6 is what puts them there. Check that the store in step 5 has this product's pair. |
| `slack refused chat.postMessage: not_in_channel` | The app was never invited to the channel. `/invite @yoyodyne` in it. |
| `slack refused chat.postMessage: channel_not_found` | The channel id or name in `.yoyodyne/config.yaml` is not one this app can see. Check it against the channel's About panel. |
| `slack refused chat.postMessage: missing_scope` | The app was installed before the manifest's scopes were complete. Reinstall it from *OAuth & Permissions*. |
| `a reply could not be marked as <mark>` | The same missing scope, on a reply rather than on a thread's opener: the answer in the thread said what happened and the reaction saying where the directive stands could not go on. Reinstall from *OAuth & Permissions*. A mark that is missed is not set later — what carries the account is the thread. |
| `the reply that asked for this could not be marked as settled` | The outcome was said in the thread and tagged to whoever asked; only the mark on their own message could not be moved. Same remedy, same reason it costs nothing else. |
| `a direct conversation with <member> could not be opened` | Usually `conversations.open: missing_scope` on an app installed before the manifest asked for `im:write`, or a member id that is not in this workspace. The messages this affects are the ones that report the harness itself degraded — a stale session build, the harness having started nothing at all, the provider holding every role, the brake having held intake, a brake hold escalated to the Lead Product Manager by the development manager or by the harness at the bound on its summons-and-probe loop, which you are told of once, and a provider nobody is logged into or nobody can reach, with its hourly repeats and its note that the provider answers again — and the findings that need the operator's hand; all of them are recorded either way; reinstall from *OAuth & Permissions* and the next one reaches them. |
| `the stopped line could not be put to <member>` | The same refusal on the ask: usually `conversations.open: missing_scope` on an app installed before the manifest asked for `im:write`. Reinstall from *OAuth & Permissions* and the next heartbeat asks. Reporting into the channel is unaffected, and until it is fixed the stopped line is said there and nobody is asked. |
| A decision reply that is never answered | The app can open the direct message but cannot read the reply: `im:history` and the `message.im` event are what carry it back. Reinstall from the current manifest. Nothing was recorded, so answer again once it is. |
| `the watch session's build <sha> is not a revision this product's repository holds` | Said once per build, and not a fault. How old a `yoyo work --watch` session is is measured by counting what has landed in the repository since its binary was built, and that only means anything where the product this sink reports on is Yoyodyne's own source. For any other product the comparison is not this sink's to make, so it says so once and stays quiet. |
| `the status mark on <item> could not be set` | Usually `reactions.add: missing_scope` — an app installed before the manifest asked for `reactions:write`. Reinstall it from *OAuth & Permissions* and the marks appear on the next pass, without the items having to move again. The messages are unaffected either way, and this is said once rather than every pass. |
| `Your manifest has Socket Mode enabled, which requires additional setup` | Slack cannot mint the app-level token until the app exists. Create the app, then generate that token under *Basic Information* and turn Socket Mode on if it is still off. |
| `slack refused apps.connections.open: invalid_auth` | The app-level token is missing, wrong, or lacks `connections:write`. Generate a new one on *Basic Information*. |
| `Slack will keep refusing this until somebody changes something in the workspace` | One of the four above. It is said once and then retried quietly, so fix it and watch for the line that says messages are being accepted again. |
| `another Slack sink is already running for this product` | You started a second one. The first is still reporting; nothing was lost. |
| Slack says it is `not displaying some messages sent by this application` | Slack suppressed messages for volume, and suppressed ones are hidden rather than delayed. The sink paces itself below that threshold, so seeing this means something else is posting as the same app into the same channel — a second sink, or another integration sharing the app. What was suppressed is still in the durable records. |
| `slack reporting is not enabled` | The project has not opted in. Set `slack.enabled` and `slack.channel`. |
| `replies in these threads are acknowledged and not acted on` | Said once when the sink starts: nobody in this project holds `direct-work` with a bound `slack_member_id`, so no reply steers anything. Step 4 is where that is written. |
| `no human in this project holds direct-work with a bound Slack member id, so nobody may talk to the Lead Product Manager from here` | The other half of the same line, said once at startup: where things stand is all this channel will answer until somebody holds that grant. Step 4 again. |
| A reply is answered `the reply is from somebody this project has not granted direct-work` | Your member id is not bound to a human with that grant, or is bound to a different one. Your profile → *Copy member ID*, and check it against `operators` in `.yoyodyne/config.yaml`. |
| A message is answered `I don't know you` | Your member id is bound to nobody in the `operators` mapping. An entry with a `slack_member_id` and no grants is enough to be recognized; `direct-work` is the separate grant that lets you steer. |
| A reply is answered `Heard as a question rather than an instruction` | You ended it with a question mark, so nothing was recorded and it went to the Lead Product Manager; the answer follows in the same thread. If you meant it as an instruction, say it as one. |
| A reply is answered `that reads as either a question or an instruction` | It opened like a question and ended with no mark, or asked something and went on. Nothing was recorded and nothing was asked. End it with a question mark to ask the Lead Product Manager, or say it as an instruction to record it. |
| A reply is answered `that reads as a question, and` … | It was a question and nobody could answer it from here — this sink was started without the Lead Product Manager's conversation. Nothing was recorded. `yoyo chat` is where to ask it. |
| A reply gets no answer at all | It was not in a thread this sink opened, or it was not a reply — a message at the top of the channel addresses no work item. Reply inside the item's thread. It is also what a second message gets from somebody this project does not know: they are told once per thread, and what they write after that is not acted on or answered, only noted in the sink's log. In a direct message it is a thread the sink never asked in, or an ask old enough to have been forgotten; `yoyo directive record` at the terminal records the direction either way. |
| A message to the app is answered `Where things stand is what I can tell you` | You are recognized and do not hold `direct-work`, which is what talking to the Lead Product Manager takes. Asking where things stand still works. Step 4 is where the grant is written. |
| A message to the app is answered `The Lead Product Manager is in the middle of another turn` … `queued` | Another turn held the conversation at that moment — this app answering something else, a `yoyo chat` answering at a terminal, or the harness delivering something. Nothing needs doing: the message is passed on once that turn ends, the thread says so, and the answer follows. A `yoyo chat` waiting at its prompt holds nothing, so closing one changes nothing. |
| A message to the app is answered `Your queued message could not be passed to the Lead Product Manager` | The conversation refused it three times for a reason other than being busy, and the reason follows the colon. It is off the queue and was never said; say it again once the reason has passed, or carry on at `yoyo chat`. |
| A message to the app is answered `your message could not be queued` | The sink could not write its queue in its state directory, and the reason follows the colon. Nothing was said; say it again once that turn ends. |
| A message to the app is answered `I waited 10m0s for the Lead Product Manager` | The turn did not finish inside the channel's bound. A turn waiting for a provider's usage limit to reset releases the conversation during each wait, so other messages can reach the Lead Product Manager; `yoyo status` names the wait and its cause. While a provider is actively answering, the turn holds the conversation. `yoyo chat` queues behind that active turn, says so, and continues from where it lands. `yoyo agent list` says whether the Lead Product Manager is mid-turn without waiting on it. |
| A message to the app is answered `The Lead Product Manager could not answer:` | The provider's own reason follows the colon. An exhausted usage limit says so there, and also reaches this channel as a warning through the ordinary reporting. |
| A message to the app is answered `That decision could not be carried out, and the Lead Product Manager was not asked:` | You approved or declined a proposal from here and the harness could not carry it out whole — the tracker refused the item, or the proposal was already decided or no longer held. The harness's own reason follows the colon, and it says whether any part landed; what did land is posted just above it. No turn was spent. |
| A message to the app is answered `That is a command` | You typed one of the `/` commands at the app. They are your own authority rather than the Lead Product Manager's, and `yoyo chat` or `yoyo` at the terminal is where they are carried out. Nothing was said and no turn was spent. |
| Nothing is posted at all | Nothing has happened since reporting on this product began that it had not already said. Run something; work that finished before that moment is deliberately not replayed, and the first pass prints which moment it is. |

Every row above is something you saw. What a stopped, stale, or misdirected sink
gives you is silence, so those are asked for rather than watched for:

```sh
yoyo doctor
```

| What it says | What it means |
| --- | --- |
| `this project's Slack secrets are not stored` | No readable pair under this product's names in `services/secrets/`. The remedy is the two `(umask 077 && mkdir -p … && cat > …)` commands that store them, filled in for you; a file others can read is refused and counted as not stored. A generic pair, or a sibling project's, does not count and deliberately does not pass. |
| `…/slack.env still assigns SLACK_BOT_TOKEN and SLACK_APP_TOKEN, to be moved into the services folder at the next start` | The pair is still in the file earlier guides offered, where a session can likely read it. `yoyo start` moves it (step 5). |
| `…/slack.env and … disagree: they hold different Slack tokens` | Nothing is moved until you say which is right. Store the one you want with the command given, then delete the token lines from `slack.env`. |
| `no sink is running for this product, so nothing is being reported` | Nobody holds this product's lease. If a sink recorded itself here before, the line names which build it was and when it started, because a sink that died and a quiet week are otherwise the same silence. |
| `the running sink is an older build than the installed one` | The binary moved and the process did not. It is still posting what its own build knew how to post and dropping everything added since. The remedy stops it by the pid it recorded and starts the right one. |
| `the running sink holds <other>'s secrets, not <this>'s` | It was launched from a shell carrying another project's pair, and is posting this project's work through that project's Slack app. The workspace it actually authenticated into is named beside it. |
| `the running sink was started from a shell rather than from this project's launcher` | It may well be right; nothing recorded whose tokens it holds, so nothing can say. Restart it through the launcher in step 6. |

## Where the tokens go, and what the harness guarantees about where they do not

The sink is a separate process so that the credential boundary is structural,
and the harness holds the other half of that boundary itself: **no agent, no
check, and nothing either of them starts is ever given a Slack token, whatever
the shell that launched the harness happened to carry.** Every process the
harness launches for a run or a conversation — the provider's own binary, and
the project's checks — receives an environment the harness builds from an
allowlist rather than one it inherits: what a program needs to run at all
(`PATH`, `HOME`, `USER`, `TMPDIR`, the locale, the proxy and certificate
settings), the provider's own variables (`CLAUDE_*` and `ANTHROPIC_*` for Claude
Code, `CODEX_*` and `OPENAI_*` for Codex), what the toolchains a check runs read
(`GO*`, `XDG_*`, Git's environment configuration), the harness's own
`YOYODYNE_*`, and the two things the harness sets for itself — the build cache
and the Git maintenance fence. Everything else stays with the harness, and
whatever the allowlist admits, a name that reads as a credential — anything
`yoyo` would redact from a process's output: `*TOKEN*`, `*PASSWORD*`,
`*API_KEY*`, `*_SECRET`, and the rest — is dropped as well. So
`SLACK_BOT_TOKEN` and `SLACK_APP_TOKEN` are kept out twice over, and a test
launches a child with both exported and holds it to not seeing them.

The same rule reaches a provider's own key: `ANTHROPIC_API_KEY` or
`OPENAI_API_KEY` exported in the shell does not reach an invocation either. The
provider authenticates from its own login, held in its provider home, which is
what an [account](../configuration/agents.md#provider-accounts) names — a key in the
environment was never the supported way in, and now it is not a way in at all.

What the harness cannot do is keep a token out of *its own* environment: a
harness started from a shell that exported the pair holds the pair, and so does
any other process that shell starts. That is why the tokens still go where steps
5 and 6 put them rather than in `.yoyodyne/config.yaml`, in a work item, in a
prompt, or in a shell profile: a store only the sink's own launch reads, under
names that carry the product. The launcher form matters as much as the store —
the assignments are on the `exec` line, so the tokens exist in the sink's
environment and never in the shell you started it from. Your shells stay clean and exactly one process
ever sees the credentials.

The plain `export SLACK_BOT_TOKEN=…` form works and is the wrong thing to leave
running, for a reason the allowlist does not remove: everything started from
that shell inherits the pair, so the second harness on the same machine gets
whichever project's tokens that shell happened to have, and posts one project's
work into another project's channel while looking entirely healthy. Its agents
still see nothing; its sink is the one that is wrong.

Nothing else on your machine ever reads these secrets. `yoyo doctor` asks whether
they are *stored*, in the form that answers without producing the value — each
file is looked at and held to the checks the sink makes, and never opened. The
one exception is a `slack.env` that still assigns both tokens: the files are then
read to compare them, and no value is printed. A diagnostic that helpfully
printed a token would put it in a terminal, a scrollback, and whatever collects
them.
