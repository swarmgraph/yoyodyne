---
id: work-item-references
kind: design
title: 'Work item references: how a work item named in a role''s text is kept, found, and shown'
supports:
    - v1-goals
covers:
    - internal/workref
    - internal/readmodel/titles.go
checked_at: 38a46fb4d533997f8e1c64d82817069d6b00d8b8
built: built
parent: dashboard
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-12T13:00:21.774037Z
    reason: 'Placing documents under the overview (yoyodyne-huoe), for the documents epic (yoyodyne-lssw): decision 11 of the documents pass design says this design moves to the dashboard part before the last placement can land, because as it stands it sits under another design and covers internal/workref, which that design does not. Under the narrowed rule, a design directly under a part may cover code outside it. This revision changes the parent to the dashboard part and adds one sentence saying where the design sits; the rules are unchanged and the code list is restated whole. Checked against main at 38a46fb4.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-12T13:00:21.774037Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5888, for document-5888.1 under the automatic approval policy
---
# Work item references

Part of: overview > dashboard

This design moved here on December 7, 2026, word for word, from the section of the same name in [the observability and dashboard design](observability-and-dashboard.md), which had grown past the size limit for one design. Nothing in the rules changed in the move. The matcher it describes is the work item references package (`internal/workref`), and the rendering is the read model's titles file (`internal/readmodel/titles.go`); both were found on main at 9b420e3d when this was moved, and the code comments there still name the old section, which keeps a pointer to this design under its heading.

## What this is for

Work-item display formatting (yoyodyne-ifd.432.28) asks that a work item named to a person be shown with its current priority, labels, and title from the tracker. Roles name items by id inside their own prose. A surface that finds those ids again by searching text it has already rendered can pick the wrong id, such as one inside a title it added, and can delete the words around it; the first attempt at that item did both. This design fixes how a reference is kept, found, and shown, so every surface shows the same thing and nothing around a reference changes.

This design sits under [the dashboard part](../parts/dashboard.md), beside the observability and dashboard design it moved out of. The rules apply to every surface the read model feeds, not only the dashboard, and the code it covers is the work item references package and the read model's titles file.

## What is stored

When the harness records text a role wrote — a note, a report, a reply, a pass account, a lane report, a digest — it keeps the text exactly as written and, beside it, a `references` list. Each entry is the item's full id and the start and end byte of the id in the stored text, covering the id and nothing else. The list never holds a title, a priority, or labels: those are read from the tracker each time the text is shown. Nothing a role wrote is changed to make a reference.

## How a reference is found

One matcher, the same when text is recorded and when older text is read:

- **A full id** is the project's tracker prefix and a hyphen, where the character before it is not a letter, digit, hyphen, or dot. It runs to the first character that is not a letter, digit, hyphen, or dot, and a dot it ends with is not part of it, so a sentence's full stop, a comma, a semicolon, a colon, or a closing parenthesis after it never is. A match never stops early at a shorter id: `ex-7.2s` is the id `ex-7.2s`, never `ex-7.2`. A full id is a reference whether or not the tracker holds it, except as the next point says; the tracker decides only how it is shown.
- **A full id with no digit.** A full id whose part after the prefix's hyphen holds no digit and no dot, such as `ex-style`, may be an ordinary hyphenated word rather than an item. It is a reference only when the tracker holds an item with exactly that id, in the tracker read the matcher runs against, or when the harness itself recorded it in a field that holds a work item id, such as the item a run was started for. Otherwise it is ordinary text: left as written, never shown as not in the tracker, and not counted in `unresolved`. An item whose id has no digit, such as `ex-gvm`, is still a reference wherever the tracker holds it.
- **A short id**, written without the prefix, such as `432.28` or `ifd.432.28`, is a reference only if it contains a digit, stands between the same boundaries, and exactly one item the tracker holds has an id that ends in it just after the prefix's hyphen or a dot. This is decided when the text is recorded, against the tracker read then, and the stored entry holds the full id. A short id with no digit is never matched, so an ordinary word is never taken for an item. A short id that matches no item, or more than one, is left as written and counted in the answer's `unresolved` figure.
- **Where no reference is looked for.** Four kinds of text are passed over whole, because a person reads or types them exactly as written. The first is text set in backticks, whether one pair or a fenced block. The second is the target of a link: the part of a Markdown link in parentheses, or a bare web address; the link's visible text is searched as any other text is. The third is a path: a run of characters with no space in it that holds a slash, such as a branch name or a folder name. The fourth is a name joined by underscores: the character just before or just after the id is an underscore. An id inside any of these is not a reference, is left as written, and is not counted in `unresolved`. A role that wants an item shown with its title names it outside these.
- **Text read from the tracker is never searched.** An id inside an item's title is part of the title, never a reference.

## How it is shown

The read model renders each text from the stored text and its references, and never from an earlier rendering. In text a role wrote, each reference's bytes are replaced with the full id, followed by the item's current priority, labels, and title in parentheses: `ex-7 (P1, reliability: Retry the merge)`, or `ex-7.2 (P2: Name the stop)` for an item with no labels. Every other byte of the text is kept as it was, including a title the role wrote in its own words beside the id. A list the harness builds itself from tracker items, with no text of a role's in it, shows each item in the parent item's form: `(P1, reliability) Retry the merge (ex-7)`.

In both forms a title is cut to its first 200 bytes, at the end of a whole character, and ends with `…` where it was cut. The tracker's own title is not changed, and a surface that makes the id a link leads to the whole title.

A rendering depends on nothing but the stored text, its references, and one tracker answer. Rendering twice with the same tracker answer gives the same bytes; a later rendering with a newer answer changes only the parentheses after each reference.

## Older text

Text recorded before references were kept has no list. The read model runs the part of the matcher that finds full ids on it each time it reads it, with the same places passed over and the same rule for a full id with no digit, stores the result nowhere, and never rewrites the note, report, or reply it came from: notes are never rewritten. A reference found this way is shown exactly as one found when its text was recorded, and the answer marks it `found_when_read` so a reviewer can tell the two apart. A short id in older text is never resolved, because whether it named exactly one item when it was written cannot be known now: it is left as written and counted in `unresolved`.

## Freshness, missing items, and an unreadable tracker

Every answer renders against one tracker read, the one whose time and health the answer already carries, and no surface renders with a title kept from an earlier read. An id the tracker does not hold renders as `ex-9 (not in the tracker)`. When the tracker could not be read, every reference in the answer renders as `ex-7 (tracker unreadable at 09:40 PDT)`, the time being the answer's observation time in the operator's local zone with the zone named, and the tracker is shown as an unhealthy source as any other is. In neither case is a reference dropped or the text around it removed.

## Every surface takes the rendered text

The dashboard, `yoyo status`, every conversation's context, the digests and lane reports shown to a person, and the Slack sink show the read model's rendered text and search no text of their own. A surface may make the id a link using the `references` list, and changes no words in doing so. The Slack sink posts the rendered text as it stands when the message is posted, and has no formatter of its own; a posted message is not edited when the tracker later changes, and a later message is rendered afresh.

## Examples

For a project whose tracker prefix is `ex`, where the tracker holds `ex-7` (P1, labelled reliability, titled Retry the merge), `ex-7.2` (P2, no labels, titled Name the stop), `ex-12` (P0, labelled bug, titled Fix ex-7's timeout), and `ex-gvm` (P2, no labels, titled Name the slot), and holds no `ex-9`, `ex-7.2s`, or `ex-style`:

| Case | Stored text | Shown |
|---|---|---|
| Semicolon and full stop | `Blocked by ex-7; see ex-7.2.` | `Blocked by ex-7 (P1, reliability: Retry the merge); see ex-7.2 (P2: Name the stop).` |
| Lowercase letters running on | `ex-7.2s are done, then ex-7 lands` | `ex-7.2s (not in the tracker) are done, then ex-7 (P1, reliability: Retry the merge) lands` |
| An id inside a title | `Waiting on ex-12.` | `Waiting on ex-12 (P0, bug: Fix ex-7's timeout).` The `ex-7` in the title is not a reference, and no later rendering finds it. |
| Several references, and a role's own title | `Retry the merge (ex-7), then ex-7.2 and ex-12.` | `Retry the merge (ex-7 (P1, reliability: Retry the merge)), then ex-7.2 (P2: Name the stop) and ex-12 (P0, bug: Fix ex-7's timeout).` |
| A renamed item | `Retrying ex-7 now.` | Before: `Retrying ex-7 (P1, reliability: Retry the merge) now.` After `ex-7` is retitled Retry the merge after a refusal and labelled bug as well: `Retrying ex-7 (P1, bug, reliability: Retry the merge after a refusal) now.` |
| Not in the tracker | `See ex-9.` | `See ex-9 (not in the tracker).` |
| Tracker unreadable | `Blocked by ex-7.` | `Blocked by ex-7 (tracker unreadable at 09:40 PDT).` |
| Older text with a short id | `Waiting on 7.2.` recorded before references were kept | `Waiting on 7.2.`, unchanged, and counted in `unresolved` |
| Rendering again | The fourth row's stored text, rendered twice with the same tracker answer | The fourth row's output both times, byte for byte; the second rendering starts from the stored text, so it never adds a second set of parentheses. |
| A branch name | `Kept on branch work/ex-7/c4bed934.` | Unchanged: the id is part of a path. Counted nowhere. |
| A command to type | Run `yoyo run ex-7` again. | Unchanged: the id is inside backticks. Counted nowhere. |
| A name joined by underscores | `Set ex-7_timeout lower.` | Unchanged. Counted nowhere. |
| A hyphenated word, and an id with no digit | `An ex-style check before ex-gvm.` | `An ex-style check before ex-gvm (P2: Name the slot).` `ex-style` has no digit and the tracker does not hold it, so it is ordinary text. |

An item whose title runs past 200 bytes is shown with its first 200 bytes, ending at a whole character, followed by `…`.

## The parent item's wording

On 21 October the Lead Product Manager narrowed the parent item to every work item reference the harness can resolve, with a short id in text recorded before references were kept left as written and counted. This design meets that wording for every full id, and for every short id in text recorded since references were kept. The places passed over above, and a full id with no digit that the tracker does not hold, are not references at all, so leaving them as written meets it too.

## Alternatives rejected

Writing the title into the stored text when it is recorded, which goes stale and would need notes rewritten to correct. Searching the rendered text again when it is shown later, which is how the first attempt picked an id inside a title and removed prose. Marking references inside the text with brackets or other characters, which changes what the role wrote and shows those characters on every surface that does not interpret them. Resolving short ids in older text against today's tracker, which can name an item that did not exist when the text was written. Treating every prefixed run of characters as a reference whatever surrounds it, which shows branch names, commands meant to be typed, and ordinary hyphenated words as items not in the tracker, against the plain-language goal. Leaving titles uncut, which lets one long title push the rest of a line off a narrow screen or a Slack message.

## What a reviewer can check

Each example above gives the output shown. No byte outside a reference differs between the stored text and its rendering. Nothing renders from an earlier rendering. No note, report, or reply is rewritten. A missing item and an unreadable tracker render as shown above, never as a blank or a removed reference. An id in backticks, in a path, in a link's target, or joined by underscores is shown unchanged and counted nowhere. A full id with no digit that the tracker does not hold is shown unchanged and counted nowhere. No title shown runs past 200 bytes plus the `…` that marks the cut. The Slack sink holds no formatter of its own.
