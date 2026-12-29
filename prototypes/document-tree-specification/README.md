# Owner experience prototype: the document tree as the product specification

A clickable prototype of everything an owner does with the document tree that
specifies their product: reading, editing a passage, asking the Lead Product
Manager about it, following what it connects to, and seeing changes,
conflicts and delivery. It is a design reference for the design of owners
working from the document tree as the product specification
(yoyodyne-rqxj4), and it is kept up to date as that design changes rather
than frozen.

Everything in it is **example data**: "Lantern", a library book holding
service, its documents, its people and its work items are all invented. Every
screen says so in the band across the top.

## Opening it

Open [index.html](index.html) in a browser, straight from this folder. It
needs no server, no build and no network. The [list of flows](index.html) it
opens on links to each one.

## What it cannot do

It changes nothing in the product and nothing outside the browser it is open
in:

- It makes no network calls. The page's content security policy refuses every
  connection, form and outside file, and the browser enforces it.
- It reaches no tracker and no conversation. Its scripts read only
  `example-data.js`.
- What you do on it — edits, decisions, chat messages, the place you were
  reading — is kept in the browser's own storage for this page, so a second
  visit remembers the first. "Forget them and start again" on the list of
  flows clears it.
- Nothing in the product imports, embeds or builds this folder. The Go
  package here declares nothing and holds only its tests.

`prototype_test.go` holds the files to each of these, and runs under
`make test`:

```sh
go test -trimpath ./prototypes/document-tree-specification
```

## The flows

| Flow | Where it starts | What to do |
| --- | --- | --- |
| 1. The reader | `#/read/goals` | Read; search from the box at the top; an agreed passage has a rule in its margin and the word Agreed; select a passage by clicking it, or with Tab and Enter, to show its actions, among them its link; leave and come back to `#/read/goals` to be returned to the passage you were reading. Passages are named by their first words, never by their address. |
| 2. The document tree | `#/tree` | Move from the overview to part descriptions, designs and decisions; each branch folds and says how much is unsettled under it. The Overdue fines design has no parent; the Search part's parent does not link to it; each problem says who fixes it. |
| 3. Where a document stands | `#/status` | Every stage, in words: draft, waiting for approval, approved but not landed (the Holding queue design), in the merge queue, merged. |
| 4. Editing a passage | `#/edit/goals/hold-a-book` | Type, or try an example; see the wording change, its meaning and its impact; submit it as a simulated proposal. |
| 5. What became of an edit | `#/edits` | Accepted, refused with a reason, overtaken, merged, and your own, each with a trail back to the passage at its revision. |
| 6. Which edits are yours | `#/edit/goals/email-for-all` | The example change of meaning is your decision, one question per decision, each with an offer to discuss it first; the example rewording is handled and reported, never sent for approval. A change of meaning outside the goals, such as `#/edit/decision-expiry/seven-days`, goes to that document's owner. |
| 7. Waiting on you | `#/waiting` | Only what waits on you, with its reason; answer a decision and it leaves the list. |
| 8. Chat beside a passage | "Ask about this" on any passage | The thread sits beside the passage, shows what the Lead Product Manager receives, gets a scripted reply, and is there again on reopening. |
| 9. The dependency graph | "What it connects to" on any passage | Labelled links across branches, each label in the space between two columns so none meets a node or another label, each node named by its document and first words, a keyboard-usable list of the same links (Tab, or the up and down arrow keys), and a link back to the passage you started from. |
| 10. Changes since you last looked | `#/changes` | Each change highlighted word by word, with what it set in motion; changed passages are also marked in the reader. |
| 11. Conflicts | `#/conflicts` | The software breaking a document, two documents disagreeing, and work based on outdated intent, each with evidence and what is unknown; passages not checked are listed on their own. |
| 12. Delivery | "Its delivery" on a passage, such as `#/delivery/goals/ready-notice` | Epics, open work and what landed, which side recorded each link, work based on an older revision, then back to the exact passage and revision. |
| 13. Plain words | every screen | Times in your local time with the zone named; work items named before their identifiers. |

Status is always written out in words with a symbol beside any colour, and
every screen works on a narrow window.

## Keeping it current

When the design changes, change the prototype with it: the screens are drawn
by `prototype.js`, and everything they show comes from `example-data.js`.
Keep every name in the example data invented, and keep the checks passing.
