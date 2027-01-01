---
id: agents
kind: guide
title: Configuring the agents, operators, personas, and reporting
covers:
    - internal/config
    - internal/exchange
    - internal/sidestream
    - internal/research
    - internal/outsidefile
    - internal/mcpcall
    - internal/repositoryread
    - internal/slack
    - internal/sweep
checked_at: 5f056351f225388efad12f8312b4e0a53c72fb01
built: built
parent: configuration
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2027-01-01T19:54:12.147514Z
    reason: The guide said the shipped passages this repository's copies leave out are ones rewritten into plain words ahead of the template, which is not the reason the test gives for any entry. It now sends the reader to the reason recorded beside each entry and gives the two kinds of reason there are. Nothing else in the section changes. Found by the reviewer of the change to this project's own role instructions (yoyodyne-ifd.428.256).
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2027-01-01T19:54:12.147514Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 545, for document-545.1 under the automatic approval policy
---
# Configuring the agents, operators, personas, and reporting

Part of: overview > configuration

This guide is for an operator setting up or changing how the agents and the
people of a project are configured in `.yoyodyne/config.yaml`. It answers which
provider accounts the agents run under, which people the project recognizes and
what each may do, what is reported to Slack, and how a persona changes how a
role works.

[The agents' conversations, and what they may read and call](conversations-and-reach.md)
covers how long one role may ask another, side threads, turn time limits,
research sources, pinned outside files, MCP servers, message intake, Slack
review threads, and reading the repository from a conversation.

[The roles' recurring tasks](recurring-tasks.md) covers waking a role on a
schedule, what each pass costs and is handed, and what happens when one is
skipped, fails, or goes unfired.

[A program manager instance's passes](program-manager-passes.md) covers the
triggers that wake an instance and a pass somebody asks for.

[The configuration index](../../configuration.md) lists the other configuration guides.

## Provider accounts

`accounts` is the provider accounts this project runs its agents under, keyed by
the alias each one is known by here. One is the ordinary case:

```yaml
accounts:
  default:
    description: the Claude subscription this machine is signed in to

agents:
  developer:
    role: developer
    backend: claude-code
    model: opus
    account: default
```

The whole mapping is optional. A project that names none runs under the alias
`default`, every agent is assigned to it, and nothing about a single-account
project has to be written down for its runs to say what they ran under.

**An entry names an account and never a credential.** There is deliberately no
key here that holds a secret or a path: authentication is the provider's own and
lives on this machine, and the alias is what everything else refers to. Every run
record and every surface that reports one names the account it ran under — `yoyo
status` says it, and so does the message that opens a run's Slack thread.

**A project with one account authenticates where this machine already is**,
whatever that account is called. Nothing about a single-account project changes
because pooling exists: `claude` reads the home it always read, and the alias is
still only a name for the record.

**Under a pool, where an alias authenticates follows from the alias.** `default`
stays the machine's own home. Every other alias has a provider home of its own,
at `<state root>/accounts/<alias>`, which the harness sets that provider's home
variable to when it invokes under that account — `CLAUDE_CONFIG_DIR` for Claude
Code, `CODEX_HOME` for Codex. That is one rule, and the harness, `yoyo doctor`,
and `bin/yoyo-account` all read it the same way. It is a rule rather than a
setting because this file is versioned with the repository, and a directory
belonging to one machine has no business in it.

**An account names the provider whose authentication its home holds.** A
provider home is one provider's: an invocation pointed at another provider's home
authenticates as nobody and is refused. So an account that is not Claude Code's
says so:

```yaml
accounts:
  default:
    description: the Claude subscription this machine is signed in to
  on-codex:
    description: the ChatGPT subscription
    provider: codex
```

`provider` is optional, and what leaving it out means depends on whether the
account has a home of its own:

- An account that authenticates **where the machine does** — a project's single
  account, and the `default` alias under a pool — serves whichever provider is
  asking, because each provider reads its own home there. This is every project
  that pools nothing, and nothing about provider-scoped accounts reaches one.
- An account with a **home of its own** under the state root is a Claude Code
  home when it says nothing, because that is what every one of them is:
  `bin/yoyo-account` makes them with `CLAUDE_CONFIG_DIR=… claude auth login`, and
  so does the login `yoyo doctor` hands back. A pool of Codex accounts states
  `provider: codex` on them.

Two providers reached by one adapter — Claude Code and a [declared
provider](../providers/provider-plugins.md) whose `adapter` is `claude-code` — authenticate in
the same shape of home, so an account holding either serves both.

**An account that cannot sign an agent's provider in is refused before anything
is claimed.** A run is served by an account that holds its developer's provider,
and a pool that holds none for it refuses at the point the account would have
been chosen — before a work item is claimed and before a worktree is cut — naming
what each account holds. The same project is refused when its configuration is
read, so the ordinary way to meet this is an edit rather than a run. In a mixed
pool the rotation simply skips the accounts of other providers, which is what
lets one pool serve a Claude Code developer and a Codex one.

`yoyo doctor` asks each account about its own provider: a Codex account is asked
by `codex` whether it is signed in, in `CODEX_HOME`, and the login it hands back
is that provider's own.

The consequence worth knowing is at the moment you declare the second account,
not before it. A project whose single account was aliased `work` was
authenticating in this machine's home; adding a second account gives `work` a
home of its own, which nobody has signed in to yet. `yoyo doctor` reports it as
`account:work` with the exact login to run, and `bin/yoyo-account` is the other
way to settle it. Aliasing the account you are already signed in as `default`
avoids the step entirely.

### Pooling work across several accounts

A second entry pools the work:

```yaml
accounts:
  default:
    description: the account this machine was signed in with
  second:
    description: the other subscription
    pool: active
    weekly_budget_usd: 100
  spare:
    pool: reserved
```

- **`provider`** is whose authentication this account's home holds, and defaults
  as [above](#provider-accounts): the machine's own home serves whichever
  provider asks, and a home of its own is Claude Code's unless the entry says
  otherwise. An account of another provider is skipped by the rotation for an
  agent it could not sign in, rather than handed a run that would die
  unauthenticated.
- **`pool`** is `active` or `reserved`, and defaults to `active`. The active
  accounts are round-robined, one account per run; a reserved one is served from
  only when no active account can be. A mapping whose every account is reserved
  is refused, because a pool with an empty active half is one every run falls out
  of.
- **`weekly_budget_usd`** is optional. It stands an account down once **this
  product's** runs that named it have cost that much over the seven days behind
  now, read from what those runs actually cost rather than from a price table.
  The scope is worth knowing: the figure comes from this product's run records,
  so two Yoyodyne products on one machine sharing a subscription each bound it
  separately and the account can be spent to twice the stated figure. Budget for
  the product rather than for the subscription, or state the budget in only one
  of them. Leaving it out is unbudgeted on purpose: spend on that account until
  the provider's own limit stops us.

  Writing `weekly_budget_usd: 0` is not the same as leaving it out, and means
  what it reads as — nothing may be spent on this account — so it is how an
  account is stood down while it stays in the mapping and keeps its login. A
  negative budget is refused, because it says nothing the zero does not say more
  plainly. The pool never chooses such an account, and nothing else can put work
  on it either: every call to a provider asks the budget about the account it
  would be charged to, as its process is about to start, after a developer
  slot's pair, a switch to the slot's alternate, or any fallback has had its
  say. That covers a run's developer and reviewer, the merge queue's and a
  branch's review, conversation turns, questions between roles, side threads,
  the document and epic checks, and the helper that reads the repository for a
  conversation; a call
  that never asked is not started either. A call on an account budgeted at zero
  is not started and says why: `account "spare" is budgeted at $0 a week, which
  stands it down, so nothing new may be charged to it`. A run stops on the
  development manager's list of stopped runs (class `developer-account` for
  the developer, `review-account` for the reviewer), the merge queue stops on
  the candidate with the same reason, and a conversation's turn fails with it.
- **`billing`** is how the account is paid for: `api_key` (per token at the
  provider's API prices), `subscription`, or `credits` (purchased credits), and
  `not_recorded` where it is left out. It is the one place the harness learns
  this, and it is never inferred from a model or a provider. It decides what a
  cost the harness works out for a call the provider did not price is: on an
  `api_key` account it is an estimate of money spent; on a `subscription` or
  `credits` account it is what the same use would cost at API prices, shown as
  a comparison and never as money spent, with credits shown apart where the rate
  data prices them; and on an account that does not say, the cost is shown as
  unknown. A provider's own reported cost is shown as reported whatever this
  says. Any account may carry it, including a single `default` one. See
  [the provider usage and cost design](../../designs/provider-usage-and-cost.md).

**The rotation's cursor is the run records.** Each run already writes down the
account it spent, so the pool takes the first active alias after the one the last
run recorded. Nothing else is kept, which is why the rotation survives a crash, a
second process, and a machine that was off for a week.

The cursor is read when a run starts and written when that run's record is
reserved, and those are one step. A start holds the pool's rotation lease across
both, so runs beginning in the same moment queue for the choosing and are served
by different accounts rather than all by the same one — which is the case pooling
exists for. The lease is a file lock in the run state directory, held for the
choosing alone and dropped the moment the record exists, so a start whose process
dies leaves nothing for anybody to clear. A start that never reaches the front of
that queue within two minutes is refused rather than held forever.

The lease is only taken by a project with more than one account. A project with
one account is not rotating anything and starts exactly as it did before pooling
existed.

**A run is affined to the account it started on.** The account is chosen once,
before the work item is claimed, and recorded on the run. Every invocation that
run goes on to make — each repair attempt, the review of the change, and anything
a later process resumes — reads the alias back off the record. The exceptions
are the ones a project configures: a developer slot whose pair names its own
accounts, a switch to that pair's alternate after a usage limit, and a
reviewer's fallback. Where a run is served on more than one account that way,
each invocation's cost line in the run's event log names the account it was
charged to, and what each account has spent counts only its own invocations,
never the whole run against the last account the run recorded.

**Conversations sit still while runs rotate.** A conversation belongs to its
agent and lasts for weeks, so it is held under the account that agent's entry
names, or under the first active account where it names none. An agent that moved
between accounts each turn would have no provider session left to resume.

**A per-agent `account` governs that agent's own invocations, not the runs it
serves.** Under a pool the split is by what the invocation belongs to rather than
by which role makes it: a conversation, an exchange round, and a branch review
belong to their agent and are made under the account that agent's entry names, or
under the first active account where it names none. A run belongs to the work
item, so it is served by the rotation whichever agent's entry the developer and
reviewer invocations came from.

That is deliberate rather than an omission. `yoyo init` writes `account: default`
onto every agent it generates, so honouring the per-agent entry for runs would
mean that adding a second account to a project the harness scaffolded rotated
nothing at all — pooling would read as configured and do nothing, which is the
one failure that looks exactly like success. Taking an account out of the
rotation is what `pool: reserved` is for, and standing one down is what
`weekly_budget_usd` is for.

**A pool with nothing left to spend refuses before it claims anything.** When
every account is over its weekly budget, the run is refused at the point the
account would have been chosen — before a work item is claimed and before a
worktree is cut — and the refusal names what each account has spent against what
it was budgeted. A pool holding no account for the developer's provider is
refused in the same place and reads as the different fact it is: nothing is
exhausted, and no amount of waiting makes one of those accounts able to sign this
agent in.

**A run record that cannot be read does not stop the choice.** The rotation
reads which account was served last from the run index, and a weekly budget
reads only the runs the index says started in the last seven days, so the
choice does not read every past run. A record that cannot be read, such as
one a newer build wrote, is treated by what can still be read of it. If it
says the run ended, its spend is unknown: that account's weekly total is
marked incomplete and names the run, and the account is still chosen unless
the spend that can be read already reaches its budget. If it does not say the
run ended, the run may still be going, so its account is not given to a new
run until the record can be read again. If the account cannot be read from
it either, no account is chosen. Starting a run is refused in that case
anyway, for the same reason. `yoyo status` names every record it could not
read.

**Setting the second account up** is [the multi-account quick
start](several-claude-accounts.md), and `bin/yoyo-account`
asks the questions and runs the login. `yoyo doctor` then reports each configured
alias by name — `account:second` — saying which provider's authentication it
holds, whether it is authenticated, and which half of the pool it is in.
`bin/yoyo-account` signs an account in with Claude Code; an account on another
provider is signed in with that provider's own login, which the diagnosis prints.

## Operators

`operators` is the humans this project recognizes. Each entry binds one person's
identifier namespaces and says what that person may do:

```yaml
operators:
  mason:
    git_email: mason@example.com
    forge_account: mason-bryant
    slack_member_id: U0123456789
    grants:
      - own-intent
      - direct-work
  jordan:
    git_email: jordan@example.com
    forge_account: jordan-q
    grants:
      - direct-work
```

The whole mapping is optional, and a project that names nobody recognizes
nobody — which is every project until it names somebody, and is closed rather
than open. `yoyo init` writes an example of it commented out, beside the
[`slack`](#reporting-to-slack) block, so a generated file shows what an entry
looks like without recognizing anybody.

It is **top level rather than under any one surface**, because a human is known
by more than one. An act carries an identifier and never a person: a commit
carries an address, a push carries a forge account, a thread reply carries a
member id. Binding all three to one entry is what lets an authority check
resolve whichever namespace the act arrived through to the same person and then
ask what that person may do. Filing the whole thing under `slack` would have
made the Slack id the identity and the other two an afterthought.

**No new identity machinery, deliberately.** Git and Dolt authorship are the
assertion — the address on a commit is what the author says about themselves —
and the forge's push authentication is the proof, at the one boundary that is
shared. This mapping adds the join between namespaces that otherwise have
nothing to do with each other; it does not add a login.

Each key is a short name for a person, in the same shape as an agent name
(`mason`, `jordan-q`). Every field under it is optional except that at least one
namespace has to be bound: a human bound to nothing is authority attached to
nobody, since no act can arrive carrying an identifier that reaches them.

- `git_email` — the address their commits and tracker writes are authored with.
- `forge_account` — their account on the remote the project publishes to.
- `slack_member_id` — their member id in the reporting workspace, from their
  profile → "Copy member ID". It is identity rather than a secret, which is why
  it is checked in here with the rest.
- `dashboard_token` — where their own dashboard token is kept, `keychain` (the
  file `<state root>/services/secrets/yoyo-dashboard.<product id>.<name>`,
  readable by them alone, where earlier builds used the login keychain) or `file`
  (`<state root>/services/dashboard-<product id>/dashboard.<name>.token`, in
  the harness's services folder, which no session the harness starts can
  read, and which the
  dashboard creates with a fresh token, readable by the user the harness runs
  as alone, where it is not there, and never replaces where it is). It names
  a store and never holds the token. A dashboard tab signed in with that token
  is this person, which is what lets [the page take their own approve and
  decline](../reading-the-dashboard-page.md#deciding-from-the-page); the dashboard's shared token resolves to nobody. A running
  dashboard reads the operators and their tokens again every ten seconds, so a
  person bound, or a token stored, changed, or removed, is applied without
  restarting it. For now only the
  operator — the one human holding `own-intent` — may bind one; a
  `dashboard_token` on anybody else's entry is refused when the configuration
  loads.

Addresses and forge accounts are matched without regard to case, because they
are case-insensitive where they live; a member id is matched exactly, because it
is an opaque id the workspace issued rather than something a person types. One
identifier may be bound by one human: an identifier that resolves to two people
resolves to neither, so it is refused when the configuration loads.

`grants` is what the human may do, whichever namespace they arrive through, and
it defaults to empty. Recognizing somebody and authorizing them are two
decisions, so an entry with no grants records who a person is without giving
them anything — which is also how you take authority back without forgetting the
person.

| grant | what it is |
| --- | --- |
| `own-intent` | stating and approving what the product is for: the brief, the goals, and the non-goals. **At most one human may hold it** — several people amending goals concurrently is conflict machinery nobody has designed. |
| `direct-work` | steering work already in flight: the directives that reach a run, the thread replies the Slack sink acts on, and the decisions it asks for directly when the line has stopped. |
| `decide-amendments` | deciding a change proposed to a document from the dashboard. A change to a document the Lead Product Manager owns needs `own-intent` beside it. `yoyo amendment` at a terminal carries no identifier to check it against. |

**Grants are checked in two places, and it is worth being exact about which.**
The Slack sink's allow-list is derived from the `direct-work` holders who bound a
member id, so a thread reply is acted on or refused by asking this mapping who
sent it. And the dashboard resolves a tab to the person whose own
`dashboard_token` it presents, and approves, declines, or answers from the page
only for a person holding `own-intent` — for a document, proposed work, or a
role's question — or `decide-amendments`, with `own-intent` beside it for a
change to a document the Lead Product Manager owns. Those are the two acts that carry something the
harness can resolve to a person: a member id the workspace put on the message,
and a token the person stored.

**At a terminal `own-intent` is checked by nothing, and `by: operator` proves
only that a command was run.** A terminal carries no identifier at all, so `yoyo artifact
approve` records `by: operator` on the strength of whoever ran it, and so do
`yoyo amendment approve`, `yoyo directive record`, and the `--by` on `yoyo triage
override`, which is a string somebody types. Nothing in any of those records
distinguishes the operator from anything else with a shell. Read an `own-intent`
grant as this project's record of who owns intent — which is what refuses a
second holder when the configuration loads, and what a person auditing the
mapping reads — rather than as a check an act has to pass.

**What keeps an agent out of the goals is two enforcements that do not depend on
the signature.** (The one item the harness admits on its own account — the bug
a [red landing](where-checks-run.md#where-the-whole-suite-runs) files — is the harness's act and
not an agent's, and it reaches the queue and never the goals.) A conversation
runs under adapter-enforced read-only access: Claude Code refuses tools, and
Codex permits inspection while denying writes, tool network access, and external
integrations. A run's change is compared
against the [protected paths](protected-paths-and-proposals.md#protected-paths-in-a-developers-change) before any
check runs and before any reviewer sees it, so an approval a developer wrote is
refused with the rest of the diff and never reaches the repository the goals are
read from. [What reaches the queue](goals.md#what-reaches-the-queue) rests on those two
rather than on who an approval says gave it, which is what
`internal/chat/admission.go` says in its own words. If either is ever loosened,
this is what was resting on them.

At a terminal, making an approval name the resolved human, and refusing one
from anybody who does not hold `own-intent`, was proposed and is not built. The
dashboard refuses a person without the grant, and records what it decides as
the operator's, exactly as the terminal's verb does. The proposal was in an
early team-mode draft that was never adopted;
[the design that replaced it](../../designs/working-alongside-other-contributors.md#the-five-gaps-team-mode-named)
takes the forge account as a person's identity and establishes no proof of who
an operator is beyond it.

## Reporting to Slack

`yoyo slack` reports what the harness is doing into a Slack channel: one thread
per work item, one message per milestone, and every report an agent filed at the
severity it was filed under. The project says where to report and what each
speaker looks like; nothing else about reporting is configurable here.

```yaml
slack:
  enabled: true
  channel: C0123456789   # a channel id, or a #name
```

The whole block is optional, and a project that omits it reports nothing — which
is every project until it opts in. `channel` takes a channel id or a name;
an id is worth preferring because renaming the channel does not break it.

**`yoyo init` writes it commented out**, together with the
[`operators`](#operators) example beside it, so the generated file shows the
shape and says the capability exists rather than leaving both to be found in
[`docs/guides/slack/slack-setup.md`](../slack/slack-setup.md). Deleting the leading `# ` from each
line is the whole of turning it on; `yoyo setup` does the same edit for you, and
replaces the commented example rather than writing a second block under it.

### Avatars

Each speaker posts under its own name and picture, and the picture is the
project's to choose:

```yaml
slack:
  enabled: true
  channel: C0123456789
  avatars:
    harness: ":gear:"
    developer: ":ship-it:"                              # a custom emoji works
    reviewer: https://example.com/faces/reviewer.png
```

Keys are roles — `product-manager`, `architect`, `development-manager`,
`developer`, `reviewer`, `program-manager` — or `harness` for what no persona did. A value is
either an **emoji shortcode**, including a custom emoji this workspace added
itself, or the **https URL of an image** Slack fetches. Both shapes need the
`chat:write.customize` scope the [app manifest](../../slack/manifest.yaml) already
declares, so neither costs a reinstall.

The mapping is optional and so is every entry in it. A speaker with no entry
keeps the avatar the harness ships, so naming one persona's picture does not
blank the rest. An avatar that is neither shape is refused when the
configuration loads, whether or not reporting is switched on — Slack accepts an
unknown shortcode or an unreachable image without complaint and quietly shows
the app's own icon, so nothing downstream would ever say so.

Entries **merge across layers** rather than replacing each other, the way agents
do: a project that extends a bundle and changes the developer's picture keeps
every other one it inherited.

**Only the picture is configurable.** The name a message appears under, and
whose account it is, are not here and are not meant to be — who speaks is a
claim about who did the work, and a project that could rewrite it could
attribute a promotion to a developer. The avatar carries none of that:
everything it distinguishes is already distinguished by the name beside it and
the voice below it, so a reader whose client renders no picture loses nothing.

**Every name says which product it speaks for**, from
[`product.id`](setup.md#layout): `Development Manager (yoyodyne)`,
`Yoyodyne (yoyodyne)`, and a project that configured a second agent for a role
reads `Developer (opus) (yoyodyne)` — the product is last on every name, in the
same shape, for every speaker including the harness. It is applied by the voice
layer from the id the configuration already carries, never authored per message
and not configurable beside the avatars, because it is a fact about which
harness is talking rather than a claim about who did the work. An operator with
two products in development is running two harnesses, and where both are read in
one channel this is the only thing a message carries that tells them apart.

**Who may steer the harness from a thread is not configured here.** The
allow-list is derived from [`operators`](#operators): the humans granted
`direct-work` who have bound a `slack_member_id`, and nobody else. It is a
derivation rather than a second list because a list maintained beside those
grants is a list that disagrees with them — silently, and about authority. A
human granted `direct-work` who has bound no member id simply is not on it: they
hold the authority, and Slack is not a boundary they can reach it through.

An instruction from somebody on that list is recorded as a directive against the
item whose thread it was said in, and reaches the work exactly as one typed at a
terminal does; a question from them is answered by the Lead Product Manager in the
same thread and recorded as nothing. The same list is who the sink asks, each in
a direct message, when the line has stopped over ready work, and whose reply in
that thread is recorded as the decision — see
[deciding a stopped line from a direct message](../slack/slack-steering.md#deciding-a-stopped-line-from-a-direct-message). A reply from a human this mapping names who is not on it is
answered in the thread saying it was not acted on, naming the grant they are
missing — visibly, because a channel that silently ignores some people looks
broken rather than closed. What a reply may say is in
[`docs/guides/slack/slack-steering.md`](../slack/slack-steering.md#steering-the-work-from-a-thread).

**Somebody the mapping does not name at all gets a different answer**, and gets
it once: *I don't know you. Please reach out to … if you need something*, with
the humans this mapping names filling in the gap — by the names it files them
under, rather than as Slack mentions, so telling one stranger who to ask does not
notify everybody. It is said at most once per thread — in a thread this sink
opened, or under the message that @-mentioned the app — and everything the same
person says after it in that thread is written to the sink's log and answered
with nothing, so an unknown user cannot make the app talk by repeating
themselves. A project whose mapping names nobody has drawn no boundary and has
nobody to name as a contact, so it says this to nobody.

An earlier shape put this list under `slack` as `slack.operators`. It is gone,
and a file that still carries it is refused when the configuration loads, with a
message naming the entry to write instead.

**The credentials are not here and must never be.** The sink reads
`SLACK_BOT_TOKEN` and `SLACK_APP_TOKEN` from its own process environment and
from nowhere else: never from this file, never from a work item, never from a
prompt. That is what keeps the boundary structural rather than behavioral — one
separate process posts, and the harness builds every run's environment from an
allowlist rather than handing down its own, so no run process, and therefore no
agent's subprocess tree, has a Slack token in its environment at all, even on a
machine where the pair is exported in a shell profile. The Git commands the
harness runs itself are held to the same rule, and for a reason of their own —
a Git hook is a program the repository supplies and the harness executes; see
[the environment the harness's own Git and forge commands run
in](check-environment.md#the-environment-the-harnesss-own-git-and-forge-commands-run-in). What such an export does
still cost is the harness's own process and the sink: they are read from a
store only the sink's own launch looks at, under names that carry the product —
`yoyo-slack-bot.<product id>` and `yoyo-slack-app.<product id>`. The product is
in the name because a machine running more than one harness has more than one
pair, and a sink launched from a shell holding the wrong one connects,
authenticates, and posts this project's work into another project's channel.
`yoyo doctor` asks whether this project's pair is stored, and whether the sink
that is running was launched with it; [`docs/guides/slack/slack-setup.md`](../slack/slack-setup.md#5-store-the-two-tokens-under-this-projects-names)
has the launcher.

Reporting is an observation and never something a run has to pass: a workspace that is down, slow, or
misconfigured changes nothing about any run. [`docs/guides/slack/slack-setup.md`](../slack/slack-setup.md)
takes a workspace from nothing to live reporting, and the app manifest it asks
for is checked in beside it.

## Personas

A persona is a Markdown file describing how an agent works. Personas specialize
behavior; they never grant it. The harness invariants — agent authority,
worktree sandboxing, the protected paths a developer's change may not touch, the
review verdict contract, integration preconditions, and cleanup — are enforced in
Go and are not configurable, so a persona cannot weaken them:

- the developer prompt starts with the harness contract verbatim, and the
  persona follows it as subordinate guidance;
- the reviewer's system prompt starts with the immutable review contract, and
  the persona follows it; the decision vocabulary and the JSON response format
  are not negotiable, and a persona cannot authorize approving a change the
  reviewer cannot see;
- untrusted developer output is never treated as configuration, and configured
  text never replaces harness policy.

Persona rules:

- `version` is a free-form revision label recorded in the effective
  configuration, so a change of guidance is visible in diagnostics.
- `path` is relative to the directory the configuration file is in, and must name
  a Markdown file inside it. Absolute paths, `..` traversal, and symlinks that
  escape the directory are rejected. For the ordinary project that is the
  `.yoyodyne` directory, and for a configuration
  [kept outside the repository](finding-the-configuration.md#keeping-the-configuration-outside-the-repository)
  it is the directory `init --external` wrote, which is what lets that directory
  be moved as one. A `.yoyodyne.yaml` uses the `.yoyodyne` directory beside it,
  which is where migrating it would put the personas; and a `config.yaml` placed
  by hand somewhere of its own falls back to a `.yoyodyne` directory beside it
  when the persona is not there, so an arrangement that predates this goes on
  loading.
- A persona is limited to 32 KiB. It is role guidance, not a document to paste
  into every prompt.

The template ships six personas, one per role: `product-manager.md`,
`architect.md`, `development-manager.md`, `developer.md`, `reviewer.md`, and
`program-manager.md`. A test holds it to exactly one per role the harness knows,
so a role added without its persona fails there rather than in a project. `init`
copies all six, although it configures only five agents: the program manager's
persona is there for the project that later
[configures an instance](configuration-roles.md#a-program-manager-instance), which binds
`personas/program-manager.md` rather than writing its own. Like the rest of the
persona, it says how the role works and grants nothing — the role's contract and
the lane decide what an instance may do.

Every shipped persona and role contract carries the rule that the role
applies the standing goals to everything it writes and every decision it
makes, whichever goal the work item or its lane serves. The standing set is
read from the goals documents' `Standing goals` section under the configured
`product.specifications` home, delivered as authoritative product intent;
in Yoyodyne it is [the plain-language and autonomy goals](../../product/goals/v1-goals.md#standing-goals).
An output or decision that breaks one is a defect to report, naming the goal
and where it was broken. The pass prompts `init` writes carry the same rule,
and a program manager applies it to its lane report and post-mortems too.
Every program manager remit this repository's instances read, under
`.yoyodyne/remits`, carries the rule as well, naming the lane report and,
for the factory-flow remit, the post-mortems on stopped runs; no remit is
shipped in the template, and a test fails if any of them lacks it.

Every shipped persona, every role contract, the pass prompts `init` writes,
and this repository's factory-flow remit also carry the rule for writing for a
person: anything a person reads uses the ordinary word for a thing, says what
happened rather than the harness's name for its own mechanism, coins no terms,
and gives every time in the operator's local time with the zone named. Its
model is a plain account of a stopped run: *the AI session running the
developer produced no output for five minutes, so the harness ended the run;
the cause was outside the work, so no repair attempt was spent and the change
was kept.* The shipped personas and this repository's copies under
`.yoyodyne/personas` carry the same section word for word, and a test holds
them to it.

In a project `init` wrote, every persona is already a file in
`.yoyodyne/personas/`: change how the reviewer works by editing
`personas/reviewer.md`, and bump the `version` label beside it in the
configuration so the change is visible in diagnostics.

```yaml
agents:
  reviewer:
    persona:
      version: house-1            # bumped from v1 after editing the file
      path: personas/reviewer.md
```

In a project that uses `extends`, the same block is how one inherited persona is
replaced without changing anything else.

**A persona change is done when the live copy carries it.** The copy a role
reads is the file its agent binds — under `.yoyodyne/personas/` — and never the
template the executable ships, which only `init` reads. Yoyodyne's own
repository is where the two sit side by side: `internal/config/builtin/v1/personas/`
is what a new project is given, `.yoyodyne/personas/` is what this repository's
roles read, and a change made to the first alone reaches no role here. Once,
two rules — that no role routes an approval to the operator, and that
a work item is named by what it is — landed in the template alone and closed as
done while every role ran without them. So the developer contract says a run
whose deliverable is a persona or contract change is done only when the copy
the roles read carries it, and otherwise lands as evidence naming the gap
`yoyo config drift` reports, or the files where it reports none; the reviewer's
contract refuses a persona change that lands in the template alone without
saying so; and a test holds every passage of the shipped personas to being in
this repository's copies, which may say more than the template but never less.
A template passage this repository's copies deliberately do not carry is
declared in that test, `internal/config/livepersona_repository_test.go`, with
its own reason beside it. That list is where to look for why a copy differs: a
passage may be there because this repository's copy also names a document of its
own that a new project does not have, or because changing the copy is a work item
of its own that has not landed yet. A declaration that stops matching a missing
passage fails the test, so it is removed once the two agree. A role contract is
compiled into the harness, so it reaches the roles with the build they run.
