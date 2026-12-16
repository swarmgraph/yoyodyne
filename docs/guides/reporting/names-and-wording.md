---
id: names-and-wording
kind: guide
title: How work items and wording are shown to you
covers:
    - internal/workref
    - internal/terms
    - internal/readmodel/titles.go
checked_at: 21558e0c04510e962f2f71cd9f675116edb7f481
built: built
parent: status-and-factory-health
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-16T15:16:23.637609Z
    reason: 'Merging the designs into one per subject (yoyodyne-lssw.3): the link to the ''Work item references'' section of the old observability and dashboard design, which is being retired, now points at the work item references design, where that section has lived since it was split out. Nothing else in the section changes.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-16T15:16:23.637609Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6294, for document-6294.1 under the automatic approval policy
---
# How work items and wording are shown to you

Part of: overview > status-and-factory-health

For an operator reading what the harness and its roles put in front of them:
why every work item is shown with its priority, labels and title, how a
reference is found in text a role wrote, and how a word the terms register
replaces is flagged beside the text. The other reporting guides are listed in
[what comes back to you](README.md).

## Every work item with its priority, labels, and title

A work item a person reads is shown with its priority, its labels, and its
title, read from the tracker when the page or message is made, so the priority
is the current one and a role only has to cite the id. Wherever the harness puts
text in front of a person — the four lines of `yoyo status` and the
needs-a-human line among them, the dashboard, a program manager's lane report
and the card the dashboard opens on it, a pass's account in `yoyo sweeps`, the
report pile and what became of each report (`yoyo reports` and `/reports`), and
every message the Slack sink posts — each work item reference in it is shown
this way. How a reference is kept, found, and shown is
[the work item references design](../../designs/work-item-references.md),
and one renderer in the read model (`internal/readmodel/titles.go`) does it for
every surface.

Where the harness lists items itself — a run on the running line, a held item,
an entry of a lane report's opening lists, a card on the dashboard, a work
item's Slack thread — each is named in the operator's form, priority and labels
first, then the title, then the id:

```text
(P1, reliability) A factory stall reaches the operator and a role at once (proj-k2.12.59)
(P2) Say the provider's reset in local time (proj-k2.40.3)
```

An item with no label shows only its priority, and labels are shown in
alphabetical order. In text a role or the harness wrote, each id stays where it
was written and is followed by the item's state, and every other byte is kept
as written, including a title the writer put beside the id:

```text
Blocked by proj-k2.40.9 (P1, reliability: Price a resumed session at what it moved by); see proj-k2.40.3 (P2: Say the provider's reset in local time).
```

A full id — the tracker's prefix, a hyphen, the item's hash, and any dotted
children — is always read as a reference. A short id such as `40.9` or
`k2.40.9` is read as one only when the text is recorded, against the tracker
as it stood then, and only where exactly one item ends in it: a report —
from a conversation, a developer's or reviewer's run, a branch review, or an
exchange that closed unresolved — what became of a report, a lane report, and a
recurring pass's account keep the references found when they were written, as
each id and the bytes that named it, and show the short id as the full id it
named. Text recorded before references were kept, and text recorded while the
tracker could not be listed, is read for full ids only; a short id in it is
left as written, because whether it named exactly one item when it was written
cannot be known now, and `yoyo reports` and `yoyo sweeps` count such ids under
what they show. A report and a lane report record whether their references were
looked for (`references_kept`), so one recorded against a listing is never
counted that way, and the lane report the dashboard's card reads says
`found_when_read` where its references were found by reading it now rather
than kept when it was written. So `Go 1.22` is never
shown as whichever item happens to end in `1.22`. Nothing in a path, a link,
between backticks, or in a fenced code block is read as a reference, because a
state put into the middle would break what somebody is meant to read or type
exactly. A name in the operator's form is never searched again either: an id
inside an item's title is the title's. Words in parentheses after an id are the
writer's own and are kept as written, with the item's state put in before
them; the one thing left alone is a state exactly as this reading would put
it, which is text that already passed through the same renderer, with the same
reading, on its way to the surface.

An id the tracker does not hold is shown as `(not in the tracker)`. When the
tracker cannot be read, every reference is shown as
`(tracker unreadable at 09:40 PDT)`, the time the reading was made in this
machine's zone, and a surface that knows an id is a work item — a run's item,
an entry's item, the item a Slack message is about — marks it whatever its
shape. Nothing is dropped and no page or message fails over it.

The Slack sink renders nothing twice. The lines saying where the harness
stands — in the hourly message, in a message about a stopped line, and in the
answer to an @mention — reach it already rendered by the read model, and are
posted as they are. What it renders itself is only text no rendering has
passed through: a record's own words and the sentences recorded about it in a
notification, before the message is composed; every answer the conversation
gives in a thread, whether the Lead Product Manager's own words or the
harness's account of a decision carried out there, which names the item the
decision created; the answer to a decision asked of a person and a question put
to a person directly; and a work item's thread heading. For those it lists the tracker at
most once a minute rather than once a message, so an item admitted in the last
minute can reach the channel marked as not in the tracker until the next
listing. A posted message is not edited when the tracker changes later.

Closed items are shown too. Most of what a report or a pass names has closed by
the time anybody reads it, and `bd list` given no status leaves closed work out,
so the titles are read from a listing that asks for every status; a test against
`bd` itself holds that a closed item comes back with its title.

The records themselves are not changed. A lane report, a report, and a pass's
account are kept exactly as their author wrote them, with any references beside
the text, and `yoyo reports --json` and `yoyo sweeps --json` carry them that
way. What the read model hands a surface is rendered: a program manager's
blockers and lane entries in `yoyo status --json` and the lane report the
dashboard's card reads, `work_item_names` beside the standing and the
throughput, `named` on a work item's card, and the attention entries, which
carry the rendered sentences beside the derived ones as `said_what` and
`said_whose`.

## The words roles write for a person

What a role writes for a person is held to [the terms register](../../terms.md),
just as the documents and the strings in the code are. A digest and its
handling in `yoyo reports`, a sweep or pass account in `yoyo sweeps`, a
conversation's replies and the reports they file, and every message the Slack
sink posts, including replies and direct messages, are checked as they are
shown. A word the register permits is left alone; a known coined word with no
entry, or one listed as replaced, is flagged beside the text:

```text
The provider's posture changed. [wording: "posture" was replaced; write tool access, meaning the tools a role may use]
```

What the dashboard and `yoyo status` show of where the harness stands carries
no flag: not the attention line, the Blocked list, the summary, the epics, or a
program manager's lane report. There the operator is reading where the harness
stands, and a flag added at the end of a block of lines lands on a heading the
harness wrote. The role is still told: a pass's findings, below, include the
words of its lane reports.

The flag names the word and the wording to write instead, using the register's
replacement where it gives one. It stays readable without colour or emphasis.
The author’s text stays as written: the check adds the flag at render time,
and changes no lane report, collected report, or pass account. The raw accounts
in `yoyo reports --json` and `yoyo sweeps --json` remain the author’s words.

A recurring pass records its language findings beside its account, under
`wording`, including those from the lane reports and digests its turns wrote.
The next pass of that task that takes a turn is told which words to correct.
A firing that takes no turn does not consume that reminder, and a language
finding stops no work and asks no person to approve anything.

The register is read from the product's repository when text is rendered, so
changing a row takes effect on the next reading without rebuilding the harness.
A project with no `docs/terms.md` has no register to apply; a register that exists
but cannot be read is named beside the text as a check that could not be made.
The vocabulary and spelling rules are the document check's: fenced code is
left alone, and words broken by a line wrap or joined by a hyphen are read the
same way. The check catches known words; a word coined this morning still needs
a reviewer to notice it.
