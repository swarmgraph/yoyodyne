---
id: document-tree-as-the-specification
kind: design
title: 'Owners work from the document tree as the product specification: the document page, binding passages, outcomes and verification'
supports:
    - v1-goals
built: proposed
parent: dashboard
status: active
revision: 8
changed:
    action: amended
    by: architect
    at: 2026-12-29T04:22:10.14166Z
    reason: 'Section 7 now agrees with the landed design for a message sent from a document''s page. It names the fourth mark a passage may carry, Answer on its way, has the conversation''s button say so while an answer is coming, adds the check a reviewer makes of that mark, and links to that design. This answers the review that refused the last revision: the two work items that build this are named by what they do, keeping each accepted message (yoyodyne-s59m1) and showing how far each has got (yoyodyne-5qju6), and the section says what the page does not show until the second is built.'
approved:
    policy: approvals.designs
    revision: 8
    by: harness
    at: 2026-12-29T04:22:10.14166Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 15, for document-15.1 under the automatic approval policy
---
Part of: overview > dashboard

## What this is for

A product owner should be able to open a goal and answer three questions quickly: what have we agreed to build, what does the product actually do, and what is the factory doing about the difference. This design is how Yoyodyne lets them, on the document page the dashboard already serves. It answered the design review the operator asked for on December 26, 2026 (yoyodyne-rqxj4). Its build pieces are split by the development manager from the staged build (yoyodyne-5hiji) in the epic Owners work from the document tree as the product specification (yoyodyne-k6p43).

It serves the v1 goal that the approved document tree is the product's specification, which the operator approved and which is on main. It also serves the goal of a traceable chain from the brief through goals, designs, work, code changes and verification. It is held to the standing goals of plain language and near autonomy, and to the goals that no role silently redefines intent and that nothing lands without independent review.

It stays inside the v1 non-goals. The page is the local dashboard, not a hosted control plane. Every act it takes is the operator's own and is recorded as the command line records the same act. Only the operator, through his own token, takes them. It keeps no work state of its own.

## Whether this design passes

**This design passed design review.** The architect decided so on December 26, 2026, after reconciling it flow by flow with the clickable prototype of the whole owner experience (yoyodyne-caoy8) as that prototype passed independent review at commit 4e47a749. The revision saying so landed after the prototype, and the Lead Product Manager closed the design review as passed.

The conditions agreed with the Lead Product Manager on the design item are each met:

- the goal's wording is approved by the operator and on main;
- the four rulings are settled (sections 2 to 5);
- beautiful and legible are written as criteria a reviewer can check (section 7);
- the complete interactive experience is in the product from the first stages, pieces 1 and 2 (section 8);
- passage identity is placed so the first stages do not wait on it (section 2);
- the design is reconciled with the prototype, the three usability findings of December 26 each have a ruling, and the design is amended where the prototype showed it wrong or silent (section 10);
- the build pieces are named in order, the first usable stage first, each sized to the project's range (section 9).

After the pass, on the operator's direction of December 26, 2026 at 21:39 PST, in his words "start with the ui early with mock data for unimplemented parts and update it as we go", the build order was changed to put the whole interface first. That change, agreed with the Lead Product Manager, is the order in sections 8 and 9. It changes no ruling and not the pass.

The development manager splits pieces 1 to 4 from section 9, in that order. Pieces 5 to 10 each need a child design under this one first.

## 1. What exists today, and what it gives the first stages

Read at main dff7c7da:

- The dashboard serves a page for each document at `/documents/<id>` and its text at `/api/documents/<id>`, read from Git at the commit the reading names, drawn from Markdown by the library the page already loads (`internal/dashboard/assets/document.js`, `server.go`).
- The Design Documents reading (`readmodel.DesignDocuments`) already carries the whole tree, each document's kind, parent, whether it is built, where it stands against the code (current, needs review, needs update), its finding, each recorded contradiction with both passages, documents with no parent, and documents held for sending.
- The dashboard's ask act (`/api/acts/ask`, `Actor.Ask` in `acts.go`) already puts a person's question into a role's conversation and decides nothing. Its decide act already approves or declines what waits on the operator.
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

**A passage is a paragraph or list entry** inside one of those sections. Its address is the heading path and its position, such as `#rules-that-must-hold/3`. The address is for links and records; the page never shows it as a passage's name. A passage is named to the owner in words: its document and its first words, or its heading where it has one.

**Identity through rewording.** Each binding passage gets an identity the harness chooses, kept in the document's own header under `passages`: the identity, the heading path and the first words of the passage as last written. The harness writes it at publication, as it writes the rest of the header; the owner never writes it. When a revision changes a binding passage, the harness matches each old passage to the new text by heading path and wording. Where a match is not certain (a move between sections, a split, two passages joined, or more than half the words changed), the revision is refused back to the owning role with the passages named, and the role says in the revision which old passage each new one continues, or that one is new or removed. That is the role's own judgment about its own document, so it belongs with the role, and the owner sees the answer as a sentence on the page.

**Rejected:** a separate identity file beside each document, which would be a second record of the document that can drift from it; and asking the owner to confirm every match, which would spend the owner's attention on the factory's bookkeeping.

**The first stages do not wait on identity.** Until piece 5, passage identity, lands, a passage's link is its heading path and position, and the page says beside a copied link that it may point elsewhere once the text is reworded.

## 3. Ruling two: which impacts need an explicit answer from the owner

A change needs the owner's answer before work starts when it does one of these:

1. it would change what a goal admits or refuses: the operator's fundamental intent test, unchanged;
2. it weakens or removes a binding passage that another binding passage, or work already admitted, depends on;
3. it changes a number, limit or exception in a binding passage in a way that would change work already running, such as a budget whose exception lets current work finish;
4. it leaves two binding passages contradicting each other.

The Lead Product Manager asks the question, in one message per decision, saying what the answer unblocks and offering to discuss it first, as she asks him anything now. Anything else is decided by the role that owns the document and is reported afterwards with its outcome (section 4). An impact found during development that falls under one of the four comes back to the owner before it is treated as accepted.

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

The rules every dashboard page follows are in [Dashboard styles](../parts/dashboard-styles.md#rules-that-must-hold): how a state is shown, how a list folds, how a time is written, how work is named, the four states of a panel, and the colours, sizes, edges and buttons. They hold here and are not repeated. This section says what is settled for this page alone, and why.

**The page with every panel closed** is a quiet reading page: the title once above the text, then one line about the document, then the text. That line always says how many things in this document are unsettled and whether it has been checked against the code. It opens to the rest: a one paragraph summary, the current revision and its stage. The browser remembers whether it was open. Technical details, check logs and full history open only on request. The single title and the line that opens were asked for on December 28, 2026, because the title was shown three times and the text began about 620 pixels down a 900 pixel window. They are built by the document page item (yoyodyne-8a8zs.9); until then the lines about the document stand open above the text.

**Controls appear where the owner is working, not on every paragraph.** An unselected passage shows its text and, where each applies, four marks and nothing else: the word Agreed, the word Thread where the passage has a thread in the Lead Product Manager's conversation, the words Answer on its way while a message about the passage is waiting to reach that conversation or is being answered there, and a changed mark. Selecting a passage, by clicking it, tapping it, or moving to it with the keyboard, adds one small Actions button to it. That button, or a right click on any passage, opens one menu, the same eight actions for every passage: Ask about this, Suggest an edit, What it connects to, What an edit would affect, What became of its edits, Its delivery, How it is checked, and Copy link. Each of the panels the middle five open says in words when it has nothing for that passage. Every passage can be reached with the keyboard, in reading order, and selected with Enter.

**A left click on a passage marked Thread also opens its thread.** On any other passage a left click only selects it. Dragging to highlight words opens nothing, and a click never replaces words the owner has written and not sent. Where some of the Lead Product Manager's conversation could not be read, a line above the text says that some threads may not be marked.

**The two sidebars are the owner's to size and to hide.** The document tree is on the left of the text, and the conversation, which also holds the other panels, is on the right. Each has one button that hides it whole and brings it back as it was. On a window at least 900 pixels wide, the line between each sidebar and the text can be dragged, or moved by keyboard, to change that sidebar's width. The browser remembers each width for every document's page, whether the tree is hidden for every document's page, and whether the conversation is hidden for each document apart. Until the owner opens something on a document, its conversation is hidden. An answer that arrives while the conversation is hidden is said in words on its button until it is shown. While an answer is on its way, that button says so too. The operator asked for the widths, the hiding, the Thread mark and the click on December 27, 2026; the change to the sidebars and the Thread mark (yoyodyne-xe4my) built them.

**Criteria a reviewer checks in the browser tests, at 1366 by 850 and at 390 by 844 pixels,** beside the rules in Dashboard styles:

- body text at least 18 CSS pixels on the wide screen and at least 16 on the narrow one, line height between 1.5 and 1.7;
- the text column between 60 and 75 characters wide on a screen 1280 pixels or wider, as the page opens for an owner who has changed nothing: the tree shown at its usual width and the conversation hidden;
- with the conversation shown, or a sidebar's width changed, the text column may be narrower than 60 characters, but at 1366 by 850 it is never less than 320 pixels wide inside its own margins, even with both sidebars at their widest, and nothing runs off the side of the page;
- each sidebar stops at a narrowest width at which its own contents still fit, and at a widest; on a window at least 900 pixels wide but too small for both chosen widths, the sidebars give up room before the text does, and the chosen widths are kept for a larger window; below 900 pixels wide the widths do not apply;
- the line that changes a sidebar's width is reached and moved by keyboard, and has a name and a value a screen reader reads;
- body text contrast at least 7 to 1 against its background, which is more than the 4.5 to 1 that Dashboard styles asks of all text, because this is the text an owner reads at length;
- headings in at least three visibly different sizes, the largest at least 1.6 times the body size; Dashboard styles names the sizes that meet this;
- a binding passage marked by a rule in the left margin and the word Agreed beside it, readable without colour;
- a passage with a thread marked by the word Thread, told apart from Agreed by its word and its edge, readable without colour;
- a passage with an answer on its way says so in those words, readable without colour, and stops saying it once no message about it is on its way or being answered;
- no passage's address or identity shown as its name, and no actions or button on an unselected passage;
- every panel reachable and closable by keyboard alone; Escape inside a panel closes it and returns focus to the passage it was opened from, and the sidebar's own button keeps the focus when it is pressed;
- below 900 pixels wide, a panel replaces the reading pane, keeps the selected passage quoted at its top, and returning shows the same passage;
- the graph has a list form with the same links, for keyboards and screen readers;
- nothing is loaded from any address but the dashboard's own, as the page does today.

**Rejected:** holding the text to at least 60 characters whatever width the owner drags. On an ordinary laptop screen it would leave the sidebars almost no room to grow, and refuse what he asked for. The page opens at a comfortable measure; a narrower one is his choice, and 320 pixels keeps it readable.

**What the owner can do on the page:**

- **Read.** A tree that folds, search by title and text, and a link to a passage. Each branch of the tree shows, beside its name, how many documents are directly under it and how many things are unsettled there and below. Both counts are short, such as `2 under it, 5 unsettled`, and a screen reader is given the full sentence; the short form is built by the document page item (yoyodyne-8a8zs.9). Coming back to a document returns to the passage last read, and says so with a way back to the top.
- **See the tree's problems.** A document with no parent, and a parent that does not link to a document naming it, are shown on the document and in the tree in words, with who fixes each: the Lead Product Manager places or retires a document with no parent, and the parent's owner adds a missing link. In the tree, once the document page item (yoyodyne-8a8zs.9) is built, each is one short line that opens to the full sentence, by pointer or by keyboard. These come from the tree check the read model already runs.
- **See where a document stands.** Each document's stage in words: draft, waiting for approval, approved and not landed, in the merge queue, or merged. An approved revision not yet landed is said not to be what the main branch says.
- **Ask the Lead Product Manager.** Opening a thread beside a selected passage puts the message box in view with the cursor in it, and keeps the passage on screen beside it on a wide screen, or quoted at the top of the panel on a narrow one. The thread scrolls inside its panel, newest message last, so the start of the panel and the message box are both visible when it opens. The page shows what she will receive: the title, the revision, the passage and any draft. The question goes to her conversation through the dashboard's ask act, carrying the document, revision and passage address, and decides nothing. Her replies are shown in the same thread, read from her conversation, so reopening the page resumes it. What becomes of a message between sending it and its answer, and what the thread says when it fails, is settled in [A message sent from a document's page](messages-sent-from-a-document-page.md). Two work items build it, one after the other. The first keeps each accepted message, so that a refresh or a dashboard restart does not lose it (yoyodyne-s59m1). The second shows how far each message has got, what to do when one fails, and the words Answer on its way on the passage and on the conversation's button (yoyodyne-5qju6). Until the second is built, the page shows neither those words nor what became of a message that failed.
- **Edit, in place.** Suggest an edit turns the selected passage into an editor where it stands. The text above and below stays on the page, and the thread beside the passage can be opened while editing. Below the editor the owner sees the exact change in words, a field for what the owner means by it, and the impact as it is known, before submitting. Who decides is said before submitting: a change to what the goals admit or refuse is the owner's, asked one question per decision with an offer to discuss each first; a rewording is handled by the Lead Product Manager and reported afterwards; a change of meaning in another role's document is that owner's to approve and is reported afterwards. Submitting sends the draft to the Lead Product Manager's conversation as the owner's own message, as `yoyo chat` would. She writes the revision where the document is hers, or proposes it to the owning role, so the existing proposal and approval path decides it. A draft whose document changed meanwhile is kept, and the owner can compare, reconcile or cancel it.
- **See what waits on him.** One list of only what waits on the owner, each with its reason in words: a decision on what the goals admit, or a step only a person can take. It is drawn from the read model's list of what is waiting and on whom, the list the dashboard's main page already shows, narrowed to the entries waiting on the owner; the page does not build a list of its own. A decision on that list, a document, a proposed change or a question, carries the decide act's approve, decline and ask beside it. A step only a person can take carries no button, because nothing on the page takes it: it says, from the same entry, which reason on the owner's closed list makes it his, what ends it, and what that needs. Each entry is linked to the passage it comes from where its record names one, and otherwise to its work item, until delivery is made real (piece 8) and links the work item back to its passage.
- **Explore relationships.** A graph centred on the selected passage, with arrows labelled in words: supports, is part of, constrains, implements, is checked by, contradicts. Each node is named in words, by its document and passage. No label overlaps a node or another label, at either screen size, after moving to any neighbour. The graph may open as its own view, as long as it always offers the way back to the passage it started from. It shows links across branches with why each exists, and lets the owner widen or filter it. A suggested link is labelled as suggested.
- **Follow delivery.** From a changed passage, its epics, open work, landed changes and verification; from an epic, back to the passage and revision that justified it. Like the graph, it may open as its own view with the way back.
- **Changes and Conflicts.** Changes lists what changed since the owner last looked, kept in the browser, and what each change set in motion. Conflicts lists, apart, binding passages the product breaks, documents that disagree, and work based on an older revision, each with its evidence and what is unknown. Passages not checked are listed on their own. Every entry opens its passage in place.

## 8. The prototype and the product's first stages

There are two things, and they do different jobs.

**The clickable prototype** (`prototypes/document-tree-specification`, yoyodyne-caoy8) is a design reference: the whole owner experience on invented example data, opened from its folder, changing nothing in the product. It is kept current as this design changes, as its own README says. It is the picture the build pieces are checked against, never the thing delivered. That is how it squares with this design's rejection of a throwaway mockup: it is not thrown away and it does not stand in for the product.

**The first two build pieces put the whole interface in the product.** On the operator's direction of December 26, 2026 at 21:39 PST, the whole page is in front of the owner after pieces 1 and 2, served by the real dashboard, with every area present and usable:

- reading, the tree and its problems, each document's stage, and the list of what waits on the owner work on real records from the start, because the dashboard already serves them;
- every other area, the thread beside a passage, editing in place, the graph, Changes and Conflicts, and the impact, outcome, delivery and verification panels, is present and usable on labelled example data;
- each later piece makes one area real, replacing its example data with real records.

**Two rules hold for every piece.**

- **Example data is always labelled, and a test enforces it.** Every area drawn from example data carries the heading Example, not from your records, on screen, and its example data comes from one example file served with the page and kept apart from any real reading. A browser test fails if any area drawn from that file shows without the heading. The piece that makes an area real removes that area's example data from the file and its heading in the same change, and a test fails if an area drawn from real records still carries the heading.
- **Actions on example data write nothing real.** An action in an area still on example data, such as sending a message or submitting an edit, is kept in the browser only and says so where it is taken. A test fails if such an action sends any request to the dashboard's act addresses, or to anything but the page's own files.

The example data is invented, like the prototype's, and never shaped to look like this product's own work items or documents. When the last area is made real, the example file is empty and is removed.

Each piece that builds or makes real a flow the prototype shows also brings the prototype's flow into line with this design, so the reference stays current.

No piece waits on the document trees epic's upkeep or on any later backend piece. A check that cannot yet be trusted is shown as not checked, never as current.

## 9. Build pieces, in order

Each piece is sized to the project's range, is usable by the owner when it lands, and is checked by its own tests, including the browser tests for the page at both screen sizes in section 7 and the two rules in section 8. The development manager splits pieces 1 to 4 from this section. Pieces 5 to 10 each have a child design under this one, written on December 27, 2026, which rules its piece in full and splits it where the version that reads a new field has to ship before any write carries it. The development manager splits them from their child designs, not from the summaries here.

**The whole interface first, in two pieces.** It is more than one piece can hold, so it is two, and both come before any piece that makes an area real.

1. **The page, the reader, and the first areas on example data.** The reading layout and every criterion in section 7, on the real documents: controls only on the selected passage, the folding tree with unsettled counts and the tree's problems, each document's stage, search, passage addresses by heading path and position named in words, return to the passage last read, the Agreed mark by place (section 2), and check states written honestly (current against the code at a date, needs review, needs update, never verified). Present and usable on example data: the thread beside a passage, editing in place with its preview, meaning field and who decides, and the graph with its list form. The example file and the two tests in section 8. The prototype's reader and tree flows are brought into line. About 600 changed lines.
2. **The rest of the interface on example data.** Present and usable on example data: the Changes and Conflicts views, and the impact, outcome, delivery and verification panels. The list of what waits on the owner on real records, linked to passages, because the dashboard already serves it. After this piece the whole interface can be tried in the product. About 550 changed lines.

**Then each area made real, one piece at a time.**

3. **Asking and editing made real.** The passage thread through the ask act, extended to carry a document, revision and passage address and to read replies back from the Lead Product Manager's conversation; submitting a draft as the owner's message to her; keeping a draft whose document moved. Its browser tests: the message box is wholly in view and focused when a thread opens, and the passages around an edited one stay on the page while editing. The prototype's chat and editing flows are brought into line. About 600 changed lines.
4. **The graph, Changes and Conflicts made real.** The graph and its list form from the tree, supports lines, links in the text, what each document covers, and recorded contradictions; Changes from the documents' history since the owner last looked; Conflicts from recorded contradictions. Its browser test: no graph label meets a node or another label, after moving to any neighbour. The prototype's graph is brought into line. About 550 changed lines.
5. **Passage identity**, ruled in [passage identity](passage-identity.md): which passages are agreed, how each keeps its identity through rewording, and refusing an uncertain match back to the owning role (section 2). Two parts: 5a, one rule for passages and a header that keeps them, about 250 changed lines; then 5b, identities written, matched and used, about 300 changed lines, admitted only once every running service has a build containing 5a. About 550 changed lines in all.
6. **Outcomes made real**, ruled in [what became of each edit](edit-outcomes.md): the outcome in the revision log (section 4), the list of open edits with who moves each next, and the outcome panel on real records. Three parts: 6a-1, the header reads and keeps the outcome fields, about 200 changed lines, after 5b; 6a-2, recording outcomes, about 300 changed lines, admitted only once every running service has a build containing 6a-1; then 6b, the outcome panel on real records, about 400 changed lines, after 6a-2 and piece 3. About 900 changed lines in all.
7. **Impact before work made real**, ruled in [impact before work](impact-before-work.md): what a change to an agreed passage affects, worked out by the harness; the owning role's judgment of the closed list in section 3, recorded against the passages before work is admitted; at most one question to the owner in a revision; the impact panel on real records. Two parts: 7a, the field kept and the affected list real, about 450 changed lines, after piece 4 and 5a; then 7b, accounts written, checked and asked, about 500 changed lines, after 7a, 5b and 6a-2, admitted only once every running service has a build containing 7a. About 950 changed lines in all.
8. **Delivery made real, in both directions**, ruled in [delivery made real](delivery-made-real.md): a passage line in the work item's notes written at admission or later, the outcome entries on the document's side, epics and goals linked by working them out from what is recorded, admission refused while a question to the owner waits on a change to the passage, work based on an older revision flagged, and the delivery panel on real records. Two parts: 8a, links written and checked, about 450 changed lines, after 5b, 6a-2 and 7b; then 8b, the delivery panel on real records, about 450 changed lines, after 8a and 6b. About 900 changed lines in all.
9. **Verification and differences made real**, ruled in [verification made real](verification-made-real.md): evidence named against passages in the document's header (section 5), the four states worked out on every read, a result older than the wording not counting, the five kinds of difference each found from an existing record (section 6), and the verification panel and Conflicts on real records, after which the example file is removed. Three parts: 9a, evidence kept and states real, about 500 changed lines, after 5a and 8b; 9b, evidence named, judged and observed, about 550 changed lines, after 9a and admitted only once every running service has a build containing it; then 9c, differences reported and Conflicts real, about 450 changed lines, after 9b and piece 4. About 1,500 changed lines in all.
10. **Contradictions across branches**, ruled in [contradictions across branches](contradictions-across-branches.md): a landed document is also compared with the documents it names as supporting it and those it links to, after its tree and within the question's existing size limit, never with the documents that point at it; for a pair outside the tree, the document naming the other as supporting it is marked, else a ranking of kinds decides and on a tie the landed document is marked. One part, about 400 changed lines, waiting only on piece 4 for the page lines it adds.

The estimates for pieces 5 to 9 were raised when their child designs were written, because each needs a reader shipped before its writer, or a panel apart from the records it shows. Together the ten pieces now come to about 7,500 changed lines rather than about 4,800. Every part named here is inside the project's range and is checked by its own tests.

## 10. Reconciliation with the clickable prototype

The architect read the prototype at commit 4e47a749, as it passed independent review, beside the operator's assistant's findings from opening it at 1366 by 850 and 390 by 844 pixels on December 26 (noted on the design item at 20:10 PST). The assistant found these working, and the code agrees: the simulated proposal, a thread kept on reload, moving through the graph, and following delivery back to the exact passage revision.

**Flow by flow.**

| Prototype flow | Against this design | Which is right |
| --- | --- | --- |
| 1. The reader | Agrees on reading, search, links and return to the passage. The prototype shows each passage's address as its name and a row of actions under every paragraph. | The design, now explicit in section 7: names in words, actions only on the selected passage. Piece 1. |
| 2. The document tree, with a document with no parent and a parent missing a link | The design was silent. | The prototype; added to section 7 and piece 1. |
| 3. Where a document stands | The design was silent. | The prototype; added to section 7 and piece 1. |
| 4. Editing a passage | Agrees on preview of change, meaning and impact through the approval path. The prototype opens a separate page. | The design: editing in place (finding 3), on example data in piece 1 and real in piece 3. |
| 5. What became of an edit | Agrees with section 4's outcomes. | Both; on example data in piece 2 and real in piece 6. |
| 6. Which edits are yours | The design said who decides (section 3) but not that the page says so before submitting. | The prototype; added to section 7 and piece 1. |
| 7. Waiting on you | The design was silent on one list. | The prototype; added to section 7 and piece 2. |
| 8. Chat beside a passage | Agrees on what she receives and the thread kept on reopening. It opens out of view. | The design, with the rule in section 7 (finding 2); on example data in piece 1 and real in piece 3. |
| 9. The dependency graph | Agrees on labelled links, the list form and the way back. Labels lie under nodes and nodes are named by address. | The design, with the rule in section 7 (finding 1); on example data in piece 1 and real in piece 4. |
| 10. Changes since you last looked | Agrees. | Both; on example data in piece 2 and real in piece 4. |
| 11. Conflicts | Agrees on three kinds told apart, with unknowns shown as unknown; the design's fifth kind of difference, a description left stale, is shown with the documents. | Both; on example data in piece 2 and real in piece 4. |
| 12. Delivery | Agrees, including back to the exact revision. | Both; on example data in piece 2 and real in piece 8. |
| 13. Plain words | Agrees: local times with the zone named, work items named before their identifiers. | Both, from piece 1. |

The prototype writes "binding" beside a binding passage; this design keeps the plainer word Agreed. Its largest heading is 1.56 times its body text, just under section 7's 1.6; the product meets the criterion.

**The three findings, each checked against the final prototype.**

1. **Graph labels under nodes.** Not resolved in the final prototype: each label is drawn at the middle of its curve, in a 40 pixel gap between 190 pixel nodes, and before the nodes, so the nodes cover any label wider than the gap; nodes are named by passage address. Ruling: labels are drawn after the nodes, with columns spaced so the widest label fits between them, and nodes are named in words. The graph is drawn this way from piece 1, on example data. A browser test, in piece 4 where the graph is made real, at both screen sizes and after moving to each neighbour, fails if any label's box meets a node's box or another label's.
2. **Chat opening out of view.** Not resolved in the final prototype: opening scrolls to the passage, nothing moves to the panel or gives the message box focus, and below 832 pixels wide the panel stacks under the whole document. Ruling: as section 7 says, opening a thread puts the message box in view with the cursor in it and keeps the passage visible or quoted. The thread opens this way from piece 1, on example data. A browser test, in piece 3 where the thread is made real, at both screen sizes, fails if after opening the box is not wholly inside the window or does not have focus.
3. **Editing on a separate page, and controls on every paragraph.** Not resolved in the final prototype: editing replaces the reader with its own page, and every paragraph shows its address, its link and four buttons. Ruling: editing in place, with the surrounding text and the thread kept, and actions only on the selected passage, reachable by keyboard. In piece 1, a browser test fails if an unselected passage shows actions or an address; in piece 3, where editing is made real, a browser test fails if the passages around an edited one leave the page while editing.

The prototype is brought into line on each of these by the piece that makes the same flow real (section 9), so the reference is current by the time the owner can use each area on real records.

## Restarts and ownership

The page holds nothing that matters: drafts, actions on example data, and the owner's last look are kept in the browser, and every fact is read from its owner's record each time. A draft submitted is a message in the Lead Product Manager's conversation, kept as any message is. Passage identities are in the documents' own headers in Git; outcomes in their revision logs; evidence in the records of the checks that produced it. A restart onto a new build loses none of them, and repeated events produce no duplicate work, because each record is written once by its one owner.

## What was considered and not chosen

- **A throwaway mockup in place of the product's first stages.** It would show an experience the product does not have. The clickable prototype is kept current as a reference beside the product, not instead of it (section 8).
- **A page that only reads, first.** The operator's direction is that the whole experience be usable early; a reader alone does not meet it.
- **Making each area real before the next is shown.** The owner would see the interface only area by area. The whole interface on labelled examples first lets him judge the experience at once, and each area then becomes real without the page changing shape.
- **Editing on its own page.** It loses the reading place and the thread beside the passage, which the owner needs while deciding what an edit means.
- **Editing the document's file directly from the page.** It would bypass the owner of the document and the approval path, which the goal on silent redefinition forbids, and the non-goals let the dashboard take only the operator's own recorded acts.
- **One store for passages, outcomes and evidence.** It would hold facts other records already own, and drift from them.