---
id: document-tree-as-the-specification
kind: design
title: 'Owners work from the document tree as the product specification: the document page, binding passages, outcomes and verification'
supports:
    - v1-goals
built: proposed
parent: dashboard
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-27T03:27:44.558891Z
    reason: The design review the operator asked for on December 26, 2026 (yoyodyne-rqxj4), for the epic Owners work from the document tree as the product specification (yoyodyne-k6p43). It settles the four rulings agreed with the Lead Product Manager, makes the first three build pieces a complete interactive prototype in the real product, and names nine build pieces in order. Its pass takes effect when the operator approves the drafted goal on the document tree as the product's specification.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-27T03:27:44.558891Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7275, for document-7275.1 under the automatic approval policy
---
Part of: overview > dashboard

## What this is for

A product owner should be able to open a goal and answer three questions quickly: what have we agreed to build, what does the product actually do, and what is the factory doing about the difference. This design is how Yoyodyne lets them, on the document page the dashboard already serves. It answers the design review the operator asked for on December 26, 2026 (yoyodyne-rqxj4), and its build pieces belong to the epic Owners work from the document tree as the product specification (yoyodyne-k6p43).

It serves the goal, drafted for the v1 goals, that the approved document tree is the product's specification, which the Lead Product Manager wrote as document-3079.1 and which waits for the operator's approval of its wording. Until then it serves the goal of a traceable chain from the brief through goals, designs, work, code changes and verification, which the new goal extends. It is held to the standing goals of plain language and near autonomy, and to the goals that no role silently redefines intent and that nothing lands without independent review.

It stays inside the v1 non-goals. The page is the local dashboard, not a hosted control plane. Every act it takes is the operator's own and is recorded as the command line records the same act. Only the operator, through his own token, takes them. It keeps no work state of its own.

## Whether this design passes

This design passes design review. Every condition agreed with the Lead Product Manager on the design item is met here:

- the four rulings are settled (sections 2 to 5);
- beautiful and legible are written as criteria a reviewer can check (section 7);
- the complete interactive experience is built as the first real stages, not thrown away (section 8, pieces 1 to 3);
- passage identity is placed so the first stage does not wait on it (section 2);
- the build pieces are named in order, the first usable stage first, each sized to the project's range (section 9).

One condition is not this design's to meet: the operator's approval of the exact wording of the goal that the document tree is the product's specification. The pass takes effect when he approves it as drafted in document-3079.1. If he approves wording that changes what the goal admits or refuses, this design is revised before the item is closed. The architect closes the design item, saying it passes, once both this design and the approved goal are on the target branch.

## 1. What exists today, and what it gives the first stages

Read at main 72f22efd:

- The dashboard serves a page for each document at `/documents/<id>` and its text at `/api/documents/<id>`, read from Git at the commit the reading names, drawn from Markdown by the library the page already loads (`internal/dashboard/assets/document.js`, `server.go`).
- The Design Documents reading (`readmodel.DesignDocuments`) already carries the whole tree, each document's kind, parent, whether it is built, where it stands against the code (current, needs review, needs update), its finding, and each recorded contradiction with both passages.
- The dashboard's ask act (`/api/acts/ask`, `Actor.Ask` in `acts.go`) already puts a person's question into a role's conversation and decides nothing.
- Document owners, revision logs, approvals, proposed changes, goal links, invariants, document checks, the tracker and the check of a whole epic all exist and keep their own facts.

No part of this design adds a second store for any of those facts. Each new fact it needs is kept by the role that owns it, in the place that role already writes (sections 2, 4 and 6).

## 2. Ruling one: how a passage is binding, and how it keeps its identity

**Binding by place, not by syntax.** A passage is binding when it is in one of these places:

- a goal under a goals document's `Goals` heading;
- a non-goal under a non-goals document's `Non-goals` heading;
- a rule under an operating rules document's `Rules` heading, or a part's `Rules that must hold`;
- a numbered or bulleted decision under a design's or decision record's ruling section, which is the section headed `Decision`, `The ruling`, or `Must hold` in an invariant;
- a passage the owning role marks, in its revision, as a commitment where none of those headings fit.

Everything else is description: how the product works today, or how to use it. A description can be stale; it cannot be violated. This keeps plain Markdown and asks the owner to learn nothing: what is agreed is what is written where agreements are written. A document that mixes the two keeps them apart by heading.

**Rejected:** a marker the owner types, such as a word at the start of a sentence. It is a formal language under another name, an owner would forget it, and the sections above already say what binds.

**A passage is a paragraph or list entry** inside one of those sections, and its address on the page is the heading path and its position, such as `#rules-that-must-hold/3`.

**Identity through rewording.** Each binding passage gets an identity the harness chooses, kept in the document's own header under `passages`: the identity, the heading path and the first words of the passage as last written. The harness writes it at publication, as it writes the rest of the header; the owner never writes it. When a revision changes a binding passage, the harness matches each old passage to the new text by heading path and wording. Where a match is not certain (a move between sections, a split, two passages joined, or more than half the words changed), the revision is refused back to the owning role with the passages named, and the role says in the revision which old passage each new one continues, or that one is new or removed. That is the role's own judgment about its own document, so it belongs with the role, and the owner sees the answer as a sentence on the page.

**Rejected:** a separate identity file beside each document, which would be a second record of the document that can drift from it; and asking the owner to confirm every match, which would spend the owner's attention on the factory's bookkeeping.

**The first stage does not wait on identity.** Until piece 4 lands, a passage's link is its heading path and position, and the page says beside a shared link that it may point elsewhere once the text is reworded.

## 3. Ruling two: which impacts need an explicit answer from the owner

A change needs the owner's answer before work starts when it does one of these:

1. it would change what a goal admits or refuses: the operator's fundamental intent test, unchanged;
2. it weakens or removes a binding passage that another binding passage, or work already admitted, depends on;
3. it changes a number, limit or exception in a binding passage in a way that would change work already running, such as a budget whose exception lets current work finish;
4. it leaves two binding passages contradicting each other.

The Lead Product Manager asks the question, in one message per decision, saying what the answer unblocks, as she asks him anything now. Anything else is decided by the role that owns the document and is reported afterwards with its outcome (section 4). An impact found during development that falls under one of the four comes back to the owner before it is treated as accepted.

This follows the existing rule on what is the operator's: it adds no new kind of approval. The list is closed so that a role cannot route a decision it owns to the owner, which the autonomy goal counts as a defect.

## 4. Every substantive edit reaches an outcome

An edit is substantive when it changes a binding passage in meaning, not only in words. The owning role says which when it writes the revision. Each substantive edit ends with exactly one outcome, recorded in the revision log entry of the revision that made it, by the role that wrote it, with what it names:

- **already true**, naming the evidence (section 5);
- **covered by existing work**, naming the work item;
- **new work**, naming the item admitted for it;
- **replaced**, naming the passage or revision that replaces it;
- **declined**, with the reason;
- **wording only**, which creates no work.

An edit with no outcome yet is open, and stays listed on the page and in the Changes view with the role that moves it next. A revision that splits one passage into several gives each its own outcome. Planning and meeting a promise are kept apart: covered by existing work says what happens next, and the passage stays not checked until evidence says otherwise.

## 5. Ruling three and four: how changed scope is approved, and what counts as verification

**Changed scope.** No new route. An epic the operator named changes membership only by his own `yoyo epic add` and `yoyo epic remove`, as today. A new epic is his to name. Inside an epic's scope, the Lead Product Manager admits and orders work under her existing authority, and a role files a report where it finds work outside scope, which stays visible with its reason. A change of fundamental intent stays the operator's.

**Verification, by kind of promise.**

- **Measurable behaviour**, such as a limit, an order of events, or a refusal: a test or check the project declares, named against the passage, recorded with the passage's identity and revision, the commit it ran at, its result and the run that ran it. A test only counts for the passage it is named against.
- **A judgment**, such as whether a page reads clearly: a review attributed to who made it, the independent reviewer or the owner, with what they looked at.
- **An assumption about a system outside the repository**: a read by a role that has access to it, recorded like a check.
- **A description**: the document check against the code says the description was checked against the code at a commit. That is never shown as verified.

A passage's state is one of: **verified**, **partly met**, **not met**, or **not checked**. Each is shown with its evidence and its age, and says whether the check was of a branch or of the version that is running. A skipped check, a provider that did not answer, a budget that was spent, or a dependency that could not be read is shown as not checked, with the reason. A model's suspicion is shown as a possible conflict until evidence settles it.

## 6. Differences between the documents and the product

A difference is reported as one of five kinds, each with its evidence, what is still unknown, and who moves it next:

| What the evidence shows | What the factory does |
| --- | --- |
| A change that was agreed would make a document untrue | Shows the passages and consequences before work starts; the documents are revised alongside the work. |
| Agreed behaviour shipped and a description was not updated | Links the decision and the change; the correction goes to the document's owner. |
| A binding passage was missed in implementation | Keeps the passage; names what is missing; proposes or links the work to correct it. |
| A change broke another binding passage | Reports it as soon as it is seen, names the change that caused it where the evidence shows it, and asks for a repair with a test. |
| Two documents disagree, or it is unclear which decides | Shows both passages and their histories; the owning roles settle it, and a change of intent goes to the owner. |

A surprise that matters to the owner reaches him through his configured channel and stays on the document until settled; repeats of the same difference are grouped. Routine corrections appear only in the change history.

## 7. The document page

**The page with every panel closed** is a quiet reading page: the title, a one paragraph summary, the current revision, and one line saying what is unsettled in this document, above the text. Technical details, check logs and full history open only on request.

**Criteria a reviewer checks in the browser tests:**

- body text at least 18 CSS pixels, line height between 1.5 and 1.7;
- the text column between 60 and 75 characters wide on a screen 1280 pixels or wider;
- body text contrast at least 7 to 1 against its background, and secondary text at least 4.5 to 1;
- headings in at least three visibly different sizes, the largest at least 1.6 times the body size;
- a binding passage marked by a rule in the left margin and the word Agreed beside it, readable without colour;
- every state written in words, never only by colour or an icon;
- every panel reachable and closable by keyboard alone, with focus returned to the passage it was opened from;
- below 900 pixels wide, a panel replaces the reading pane and returning shows the same passage;
- the graph has a list form with the same links, for keyboards and screen readers;
- nothing is loaded from any address but the dashboard's own, as the page does today.

**What the owner can do on the page:**

- **Read.** A tree that folds, search by title, and a stable link to a passage. Each branch of the tree shows a count of what is unsettled under it. Coming back from another document returns to the same passage.
- **Ask the Lead Product Manager.** Select text and open a thread beside it. The page shows what she will receive: the title, the revision, the passage and any draft. The question goes to her conversation through the dashboard's ask act, carrying the document, revision and passage address, and decides nothing. Her replies are shown in the same thread, read from her conversation, so reopening the page resumes it.
- **Edit.** Edit a passage or the whole document in place, then see the exact change in words, a field for what the owner means by it, and the impact as it is known, before submitting. Submitting sends the draft to the Lead Product Manager's conversation as the owner's own message, as `yoyo chat` would. She writes the revision where the document is hers, or proposes it to the owning role, so the existing proposal and approval path decides it. A draft whose document changed meanwhile is kept, and the owner can compare, reconcile or cancel it.
- **Explore relationships.** A graph centred on the selected passage, with arrows labelled in words: supports, is part of, constrains, implements, is checked by, contradicts. It shows links across branches with why each exists, and lets the owner widen or filter it. A suggested link is labelled as suggested.
- **Follow delivery.** From a changed passage, its epics, open work, landed changes and verification; from an epic, back to the passage and revision that justified it.
- **Changes and Conflicts.** Changes lists what changed since the owner last looked, kept in the browser, and what each change set in motion. Conflicts lists, apart, binding passages the product breaks, documents that disagree, and work based on an older revision. Passages not checked are listed on their own. Every entry opens its passage in place.

## 8. The prototype is the product's first stages

The operator asked that the experience be usable as early as possible at every stage. So the first three build pieces put the whole page in front of the owner in the real product, served by the real dashboard, with every panel present and working:

- reading, asking about a passage, editing through the Lead Product Manager, the graph, Changes and Conflicts work on real records from the first stages;
- the impact, outcome, delivery and verification panels show real records where they already exist (contradictions, document check states, the work items whose notes name a document), and otherwise show worked examples drawn from the daily budget example in the operator's brief, each under the heading Example, not from your records, so nothing simulated reads as fact;
- each later piece replaces one panel's examples with real records, and removes that panel's heading when it does.

No piece waits on the document trees epic's upkeep or on any later backend piece. A check that cannot yet be trusted is shown as not checked, never as current.

## 9. Build pieces, in order

Each is sized to the project's range, is usable by the owner when it lands, and is checked by its own tests, including the browser tests for the page. Pieces 4 to 9 each get a child design under this one before they are admitted, as agreed on the design item.

1. **The reader.** The reading layout and every criterion in section 7, the folding tree with unsettled counts, search by title, passage addresses by heading path and position, return to the same passage, the Agreed mark by place (section 2), and check states written honestly (current against the code at a date, needs review, needs update, never verified). About 550 changed lines.
2. **Asking and editing.** The passage thread through the ask act, extended to carry a document, revision and passage address and to read replies back from the Lead Product Manager's conversation; the editor with its preview and meaning field; submitting a draft as the owner's message to her; keeping a draft whose document moved. About 600 changed lines.
3. **The rest of the experience.** The graph and its list form, from the tree, supports lines, links in the text, what each document covers, and recorded contradictions; the Changes and Conflicts views; and the impact, outcome, delivery and verification panels with their labelled examples. After this piece the whole experience can be tried. About 600 changed lines.
4. **Passage identity.** The `passages` header written at publication, matching through rewording, and refusing an uncertain match back to the owning role (section 2); threads and links move onto the identity. About 450 changed lines.
5. **Outcomes.** The outcome in the revision log (section 4), the list of open edits with who moves each next, and the outcome panel on real records. About 450 changed lines.
6. **Impact before work.** The Lead Product Manager and the architect's account of a change's impact, recorded against the passages before work is admitted; the closed list of impacts that need the owner's answer (section 3); the impact panel on real records. About 550 changed lines.
7. **Delivery in both directions.** Links from a passage to its epics, work items, landed changes, and back; work based on an older revision flagged; the delivery panel on real records. About 450 changed lines.
8. **Verification and differences.** Evidence named against passages (section 5), the four states with age and what was checked, the five kinds of difference reported to the owner (section 6), and the verification panel on real records. About 600 changed lines.
9. **Contradictions across branches.** The contradiction check widened from ancestors and children to every document a document names as supporting it or links to, so a design is compared with the goals it supports. About 400 changed lines.

## Restarts and ownership

The page holds nothing that matters: drafts and the owner's last look are kept in the browser, and every fact is read from its owner's record each time. A draft submitted is a message in the Lead Product Manager's conversation, kept as any message is. Passage identities are in the documents' own headers in Git; outcomes in their revision logs; evidence in the records of the checks that produced it. A restart onto a new build loses none of them, and repeated events produce no duplicate work, because each record is written once by its one owner.

## What was considered and not chosen

- **A throwaway mockup outside the product.** It would show an experience the product does not have, and the operator asked for one he can use as it is built.
- **A page that only reads, first.** The operator's direction is that the whole experience be usable early; a reader alone does not meet it.
- **Editing the document's file directly from the page.** It would bypass the owner of the document and the approval path, which the goal on silent redefinition forbids, and the non-goals let the dashboard take only the operator's own recorded acts.
- **One store for passages, outcomes and evidence.** It would hold facts other records already own, and drift from them.