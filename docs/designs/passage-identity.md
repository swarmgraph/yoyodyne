---
id: passage-identity
kind: design
title: 'Passage identity: which passages are agreed, how each keeps its identity through rewording, and the order it ships in'
supports:
    - v1-goals
built: built
parent: document-tree-as-the-specification
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-29T17:01:31.152942Z
    reason: 'Both build pieces are on main (5a, yoyodyne-71ltq, and 5b, yoyodyne-3zlwu), so the design says built and describes what is there, read at 745ca96b2. Three details are corrected from the code: a passage at the same address with the same words always keeps its identity; a new document gets identities when it is created, and an older one at its next revision; and a link to a removed passage says the passage was removed without naming the revision that removed it. The order the pieces shipped in stays, as the reason later header fields follow the same order. No ruling changes.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-29T17:01:31.152942Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 117, for document-117.1 under the automatic approval policy
---
# Passage identity

Part of: overview > dashboard > document-tree-as-the-specification

This is the child design for piece 5 of [the owner document page design](document-tree-as-the-specification.md), which asked in its section 9 for a design of its own before that piece was admitted. It serves the v1 goal that the approved document tree is the product's specification, in its words "see each passage's dependencies, and the epics and work implementing a change to it, and follow them back", and the goal of a traceable chain from the brief to verification. Those links are only as good as the passage they point at: a link that points at a heading and a position points somewhere else as soon as the text above it is reworded. This design gives each agreed passage an identity that survives rewording, under section 2 of the main design, which settled what the identity is and who answers when a match is not certain. It is held to the standing goals of plain language and near autonomy.

It was written on December 27, 2026 against main at aa778db3. Both of its pieces are built, and what it says of them was read again on main at 745ca96b2 on December 29, 2026: the rule for passages (`internal/artifact/passages.go`), the match (`internal/artifact/passagematch.go`), and the page (`internal/dashboard/assets/document.js`).

## 1. What is a passage, and which are agreed

A passage is a paragraph or a list entry in a document's text, as the page counts them. Its address is the anchor of the nearest heading above it and its place under that heading, counting from 1, such as `rules-that-must-hold/3`; text above every heading is under `top`.

A passage is agreed when it sits under one of these headings, at any level above it, matched after a leading section number is removed and ignoring case: `Goals` in a goals document, `Non-goals` in a non-goals document, `Rules` in a rules document, `Rules that must hold` in a part, `Decision` or `The ruling` in a design or a decision record. A passage is also agreed where its owning role marked it so in a revision (section 4), which is section 2's fifth place.

An invariant is not an artifact and keeps its own form, so it carries no identities under this design; its `Must hold` passage keeps its heading address.

**The decision: one rule, in Go.** The list of agreed headings and the counting of passages are one Go function in `internal/artifact`, which splits a document's text into passages with their addresses and says which are agreed. The document reading at `/api/documents/<id>` returns that list, and the page marks Agreed from it and holds no list of its own.

**Rejected:** keeping the rule in the page and copying it into Go. Two copies of what is agreed would drift, and the harness and the page would disagree about what an owner may rely on.

**What must hold, checked by a test:** for every fixture document the page's browser tests use, the passages the page draws, by address and in order, are the passages the Go function returns. A fenced code block, a table and a nested list are among the fixtures, because those are where a Markdown library and a simple splitter part ways. Where they disagree the test fails rather than either side winning quietly.

## 2. What the header holds

Each agreed passage of a document has one entry in the document's header, under `passages`, with:

- `id`: the identity, chosen by the harness and never reused. It is `p`, the number of the revision that first wrote the passage, a dot, and its order among the passages first written in that revision, such as `p12.3`. A revision number is never reused, so neither is an identity, and no counter has to be kept.
- `at`: the passage's address in this revision.
- `words`: the passage's first eight words as written in this revision.
- `changed`: the number of the revision that last changed the passage's words.
- `marked`: true where the passage is agreed only because its owner marked it (section 4), and otherwise left out.

The owner never writes this field and no role writes it either; the harness writes it at confirmation, as it writes the revision number and the approval. The header stays short: about 80 bytes for each agreed passage, so a goals document of fourteen goals gains about 1.1 KiB. It counts against the document's size limit like the rest of the header.

## 3. Matching through a revision

When a revision of a document is confirmed, the harness compares the agreed passages of the new text with the header's entries from the revision before:

1. **Certain matches.** A passage at the same address with the same words is the same passage, whatever else under its heading resembles it. Of the rest, a new passage continues an old one when they sit under the same heading anchor and at least half their words are shared, counting words without case or punctuation and dividing by the longer passage's count, and each is the other's only such candidate. It keeps the old identity, takes its new address and first words, and its `changed` becomes this revision's number where its words differ.
2. **What is left.** If no old entry and no new passage are left unmatched, the revision is certain. If only new passages are left, each is new and gets an identity from this revision. If only old entries are left, each is removed.
3. **Not certain.** If both old entries and new passages are left, the harness cannot tell a rewording from a replacement, a move, a split or a join, which is what section 2 of the main design calls an uncertain match. The revision is refused back to the role that wrote it in the same message, naming each left passage in words: its document, its heading and its first words, old and new.

**Where the refusal happens.** The match is run when the write is checked, beside the checks of words and links the body already passes, so the role revises in the same message rather than after a review run. It is run again at confirmation on the text actually confirmed, and a difference there refuses the confirmation, so a section revision spliced into a document that moved meanwhile cannot slip through.

**Rejected:** a looser match that guesses moves by identical text across headings. Section 2 of the main design names a move as uncertain, and a wrong guess is worse than a question to the role, because the owner would follow a link to the wrong promise and nothing would say so.

## 4. What the role says

A document write takes an optional field, `passages`, a list in which each entry is one of:

- `{"at":"rules-that-must-hold/3","continues":"p12.3"}`: the new passage at that address continues the old one;
- `{"at":"rules-that-must-hold/4","new":true}`: it is new;
- `{"at":"some-heading/2","agreed":true}`: mark a passage agreed where no agreed heading covers it, the fifth place of section 2 of the main design. Such a passage keeps an entry in the header with `marked: true`, and is matched through revisions like any other.

Where a match is not certain, every new passage left unmatched has to be named, as continuing or as new. An old entry left unmatched that no entry names is removed. An entry that contradicts a certain match, names an address with no passage, or names an identity the header does not hold refuses the write, naming it. The field is described in the write instructions every role is given, so a role that is refused learns the fix from the refusal and those instructions alone.

This is the role's judgment about its own document, as section 2 of the main design rules. The owner sees the result on the page and is asked nothing.

## 5. What the page does with identities

- The document reading returns, for each passage, its address, whether it is agreed and why (by heading or marked), and, where it has one, its identity and the revision that last changed it.
- A copied link to a passage with an identity is `/documents/<id>#p12.3`, and opening it finds the passage by identity whatever its address is now. A link by address still opens. The note beside a copied link that it may point elsewhere once the text is reworded is shown only for a passage with no identity.
- A passage whose words changed in the revision being read says so in words beside it, such as "Reworded in revision 14".
- A thread beside a passage (piece 3) carries the passage's identity as well as its address and revision, and reopens on the passage by identity. A message sent before the passage had an identity is found by its address at the revision it names, and says it may now point elsewhere.
- A link to a removed passage opens the document at its top and says the passage was removed. It does not look for the revision that removed it, and says that this could not be found.

## 6. Documents written before this

No document is rewritten to give it identities. A document written before piece 5b landed gets them the first time its owner revises its text after that: every agreed passage is then new, which is certain, and the revision is confirmed as usual. Until then it is read by address. A document created since gets them when it is created.

**Rejected:** writing identities into every document at once. It would put every document through its own review and the merge queue together, for bookkeeping the owner never asked for, at a cost in checks and queue time the factory could not spare while the epic's work was running.

## 7. Build pieces, and the order they shipped in

The header reader refuses a field it does not know (`decoder.KnownFields(true)` in `parse`). A document whose header carries `passages` would therefore be refused by any copy of the harness still running a build from before this design, for as long as the move onto the new build is held, which the decision on [records several builds share](../decisions/records-shared-across-builds.md) records as hours at a time. The field is one an older build can do without: ignoring it lets that build do nothing its own rules forbid. So the reader that keeps the field shipped first, and the writer only once it was everywhere. The later header fields for outcomes, impact and evidence follow the same order for the same reason.

1. **Piece 5a: one rule for passages, and a header that keeps them. Built** (yoyodyne-71ltq). The passage function with its tests; the `passages` field read, kept on `Artifact`, and written back unchanged by every revision and retire, and when the header is folded into its short form without running the match; the document reading returning the passages and the page marking Agreed from them; the browser test of section 1.
2. **Piece 5b: identities written, matched and used. Built** (yoyodyne-3zlwu). The match of section 3 at the write check and at confirmation; the write's `passages` field and its description in the write instructions; marked passages; the page's links, the line saying a passage was reworded, threads, and the message for a passage that was removed, all as section 5 says. It was to be admitted only after piece 5a had landed and a health observation showed every supervised service running a build that contains it.

## 8. What must stay true

- Rewording an agreed passage under its own heading keeps its identity, and a link copied before the rewording opens the reworded passage.
- A revision whose passages cannot be matched with certainty is refused back to its role in the same message, naming each passage in words, and is confirmed once the role says which continues which.
- No document's header changes except through a revision its owner wrote.
- A build from before piece 5a is not installed again, because it would refuse every document whose header carries `passages`.
- The page and the harness agree on every passage's address and on which passages are agreed, and a test fails if they do not.

## Restarts and ownership

Identities live in the documents' own headers in Git, written once at confirmation by the harness on the owning role's write, so a restart loses none and a repeated confirmation of the same text writes the same header. The role that owns a document owns the answer to an uncertain match. Nothing is kept anywhere else.

## What was considered and not chosen

- **A separate file of identities beside each document.** Section 2 of the main design rejected it: a second record of the document that can drift from it.
- **Identities written into the text, such as a marker after each passage.** It puts the factory's bookkeeping in front of the owner on every line, and the plain-language goal asks for the opposite.
- **One piece of about 550 lines.** It would have written a header field that older running copies refuse, for the hours a build move can be held, and stopped their work on every document so written.
