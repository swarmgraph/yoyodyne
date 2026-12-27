---
id: passage-identity
kind: design
title: 'Passage identity: which passages are agreed, how each keeps its identity through rewording, and the order it ships in'
supports:
    - v1-goals
built: proposed
parent: document-tree-as-the-specification
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-27T15:45:42.958206Z
    reason: 'Section 9 of the owner document page design says pieces 5 to 10 each need a child design before they are admitted (yoyodyne-fx0ry). This is piece 5''s: one rule for agreed passages in Go shared with the page, identities in the header written at confirmation, a certain match by heading and shared words with anything uncertain refused to the owning role in the same message, and the piece split in two so no older running build meets a header field it refuses. Pieces 6 to 10 follow, one per pass. Resent with two compound words reworded after the word check refused them.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-27T15:45:42.958206Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7339, for document-7339.1 under the automatic approval policy
---
# Passage identity

Part of: overview > dashboard > document-tree-as-the-specification

This is the child design for piece 5 of [the owner document page design](document-tree-as-the-specification.md), which section 9 of that design says needs a design of its own before it is admitted. It serves the v1 goal that the approved document tree is the product's specification, in its words "see each passage's dependencies, and the epics and work implementing a change to it, and follow them back", and the goal of a traceable chain from the brief to verification. Those links are only as good as the passage they point at: a link that points at a heading and a position points somewhere else as soon as the text above it is reworded. This design gives each agreed passage an identity that survives rewording, under section 2 of the main design, which settled what the identity is and who answers when a match is not certain. It is held to the standing goals of plain language and near autonomy.

Read at main aa778db3: the header reader (`frontmatter` and `parse` in `internal/artifact/store.go`), the header writer (`render` in the same file), confirmation (`prepareCandidate` and `renderCandidate` in `internal/artifact/publication.go`), and the page's passages (`agreedSections`, `agreedHeading` and `markPassages` in `internal/dashboard/assets/document.js`).

## 1. What is a passage, and which are agreed

A passage is a paragraph or a list entry in a document's text, as the page already counts them. Its address is the anchor of the nearest heading above it and its place under that heading, counting from 1, such as `rules-that-must-hold/3`; text above every heading is under `top`. This is the address the page uses today, unchanged.

A passage is agreed when it sits under one of these headings, matched after a leading section number is removed and ignoring case: `Goals` in a goals document, `Non-goals` in a non-goals document, `Rules` in a rules document, `Rules that must hold` in a part, `Decision` or `The ruling` in a design or a decision record. This is the list the page holds today in `agreedSections`. A passage is also agreed where its owning role marked it so in a revision (section 4), which is section 2's fifth place.

An invariant is not an artifact and keeps its own form, so it carries no identities under this design; its `Must hold` passage keeps its heading address.

**The decision: one rule, in Go.** The list of agreed headings and the counting of passages move into one Go function in `internal/artifact` (a new file, `passages.go`), which splits a document's text into passages with their addresses and says which are agreed. The document reading at `/api/documents/<id>` returns that list, and the page marks Agreed from it instead of from its own heading list, which is removed.

**Rejected:** keeping the rule in the page and copying it into Go. Two copies of what is agreed would drift, and the harness and the page would disagree about what an owner may rely on.

**What must hold, checked by a test:** for every fixture document the page's browser tests use, the passages the page draws, by address and in order, are the passages the Go function returns. A fenced code block, a table and a nested list are among the fixtures, because those are where a Markdown library and a simple splitter part ways. Where they disagree the test fails rather than either side winning quietly.

## 2. What the header holds

Each agreed passage of a document has one entry in the document's header, under `passages`, with:

- `id`: the identity, chosen by the harness and never reused. It is `p`, the number of the revision that first wrote the passage, a dot, and its order among the passages first written in that revision, such as `p12.3`. A revision number is never reused, so neither is an identity, and no counter has to be kept.
- `at`: the passage's address in this revision.
- `words`: the passage's first eight words as written in this revision.
- `changed`: the number of the revision that last changed the passage's words.

The owner never writes this field and no role writes it either; the harness writes it at confirmation, as it writes the revision number and the approval. The header stays short: about 80 bytes for each agreed passage, so a goals document of fourteen goals gains about 1.1 KiB. It counts against the document's size limit like the rest of the header.

## 3. Matching through a revision

When a revision of a document is confirmed, the harness compares the agreed passages of the new text with the header's entries from the revision before:

1. **Certain matches.** A new passage continues an old one when they sit under the same heading anchor and at least half their words are shared, counting words without case or punctuation and dividing by the longer passage's count, and each is the other's only such candidate. It keeps the old identity, takes its new address and first words, and its `changed` becomes this revision's number where its words differ.
2. **What is left.** If no old entry and no new passage are left unmatched, the revision is certain. If only new passages are left, each is new and gets an identity from this revision. If only old entries are left, each is removed.
3. **Not certain.** If both old entries and new passages are left, the harness cannot tell a rewording from a replacement, a move, a split or a join, which is what section 2 of the main design calls an uncertain match. The revision is refused back to the role that wrote it in the same message, naming each left passage in words: its document, its heading and its first words, old and new.

**Where the refusal happens.** The match is run when the write is checked, beside the checks of words and links the body already passes, so the role revises in the same message rather than after a review run. It is run again at confirmation on the text actually confirmed, and a difference there refuses the confirmation, so a section revision spliced into a document that moved meanwhile cannot slip through.

**Rejected:** a looser match that guesses moves by identical text across headings. Section 2 of the main design names a move as uncertain, and a wrong guess is worse than a question to the role, because the owner would follow a link to the wrong promise and nothing would say so.

## 4. What the role says

A document write takes a new optional field, `passages`, a list in which each entry is one of:

- `{"at":"rules-that-must-hold/3","continues":"p12.3"}`: the new passage at that address continues the old one;
- `{"at":"rules-that-must-hold/4","new":true}`: it is new;
- `{"at":"some-heading/2","agreed":true}`: mark a passage agreed where no agreed heading covers it, the fifth place of section 2 of the main design. Such a passage keeps an entry in the header with `marked: true`, and is matched through revisions like any other.

Every new passage left unmatched has to be named, as continuing or as new. An old entry left unmatched that no entry names is removed. An entry that contradicts a certain match, names an address with no passage, or names an identity the header does not hold refuses the write, naming it. The field is described in the write instructions every role is given, so a role that is refused learns the fix from the refusal and those instructions alone.

This is the role's judgment about its own document, as section 2 of the main design rules. The owner sees the result on the page and is asked nothing.

## 5. What the page does with identities

- The document reading returns, for each passage, its address, whether it is agreed and why (by heading or marked), and, where it has one, its identity and the revision that last changed it.
- A copied link to a passage with an identity is `/documents/<id>#p12.3`, and opening it finds the passage by identity whatever its address is now. A link by address still opens. The note beside a copied link that it may point elsewhere once the text is reworded is shown only for a passage with no identity.
- A passage whose words changed in the revision being read says so in words beside it, such as "Reworded in revision 14".
- A thread beside a passage (piece 3) carries the passage's identity as well as its address and revision, and reopens on the passage by identity. A thread opened before the document had identities reopens by its address at the revision it names, and says it may now point elsewhere.
- A link to a removed passage opens the document at its top and says the passage was removed, naming the revision that removed it where the header before that revision is readable from Git, and otherwise saying it could not be found.

## 6. Documents written before this

No document is rewritten to give it identities. A document gets them the first time its owner writes a revision of it after piece 5b lands: every agreed passage is then new, which is certain, and the revision is confirmed as usual. Until then it is read as today, by address.

**Rejected:** writing identities into every document at once. It would put every document through its own review and the merge queue together, for bookkeeping the owner never asked for, at a cost in checks and queue time the factory cannot spare while the epic's work is running.

## 7. Build pieces, and the order they ship in

The header reader refuses a field it does not know (`decoder.KnownFields(true)` in `parse`). A document whose header carries `passages` would therefore be refused by any copy of the harness still running a build from before this design, for as long as the move onto the new build is held, which the decision on records several builds share records as hours at a time. The field is one an older build can do without: ignoring it lets that build do nothing its own rules forbid. So the reader that keeps the field ships first, and the writer only once it is everywhere.

1. **Piece 5a: one rule for passages, and a header that keeps them.** The passage function in `internal/artifact/passages.go` with its tests; the `passages` field read, kept on `Artifact`, and written back unchanged by `render`, by every revision and retire, and when the header is folded into its short form without running the match; the document reading returning the passages and the page marking Agreed from them, with `agreedSections` removed from the page; the browser test of section 1. No document gains the field in this piece. About 250 changed lines.
2. **Piece 5b: identities written, matched and used.** The match of section 3 at the write check and at confirmation; the write's `passages` field and its description in the write instructions; marked passages; the page's links, the line saying a passage was reworded, threads, and the message for a passage that was removed, all as section 5 says; and the main design's caveat on copied links limited to passages with no identity. About 300 changed lines. It is admitted only after piece 5a has landed and a health observation shows every supervised service running a build that contains it, which the development manager reads before admitting it.

Both are inside the project's range and each is checked by its own tests. Neither waits on any other piece of the owner document page.

## 8. What must be true when it is done

- Rewording an agreed passage under its own heading keeps its identity, and a link copied before the rewording opens the reworded passage.
- A revision whose passages cannot be matched with certainty is refused back to its role in the same message, naming each passage in words, and is confirmed once the role says which continues which.
- No document's header changes except through a revision its owner wrote.
- A copy of the harness from before piece 5a never meets a header with `passages`, because piece 5b is not admitted until none is running.
- The page and the harness agree on every passage's address and on which passages are agreed, and a test fails if they do not.

## Restarts and ownership

Identities live in the documents' own headers in Git, written once at confirmation by the harness on the owning role's write, so a restart loses none and a repeated confirmation of the same text writes the same header. The role that owns a document owns the answer to an uncertain match. Nothing is kept anywhere else.

## What was considered and not chosen

- **A separate file of identities beside each document.** Section 2 of the main design rejected it: a second record of the document that can drift from it.
- **Identities written into the text, such as a marker after each passage.** It puts the factory's bookkeeping in front of the owner on every line, and the plain-language goal asks for the opposite.
- **One piece of about 550 lines.** It would write a header field that older running copies refuse, for the hours a build move can be held, and stop their work on every document so written.
