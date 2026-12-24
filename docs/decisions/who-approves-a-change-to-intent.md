---
id: who-approves-a-change-to-intent
kind: decision
title: Fundamental intent is the operator's; everything consistent with it is delegated, on one test
covers:
    - internal/amendment
    - internal/artifact/rewording.go
    - internal/artifact/publication.go
    - internal/artifact/goalchange.go
checked_at: 0dab1434f8b5fb796d3134ada94a2a4393ea37bf
built: built
parent: documents
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-07T11:33:19.744051Z
    reason: 'yoyodyne-okuj: the record said the artifact contract would gain a ''reworded'' revision action. What was built instead marks an ordinary creation or amendment ''intent: consistent'' or ''intent: fundamental'', with four conditions for the operator''s approval to stand (internal/artifact/rewording.go at main 48e797b1). This revision says what was built and that the earlier plan was dropped. The decision and its test are unchanged; the covers list adds the code that holds the rule.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-07T11:33:19.744051Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5348, for document-5348.1 under the automatic approval policy
---
# Fundamental intent is the operator's; everything consistent with it is delegated, on one test

Part of: overview > documents

**The operator's decision, 2026-09-26, in his words:** "If this is about who approves changes to the fundamental goals of the system, those should come from me. Anything else, as long as it remains consistent with those goals, can be delegated to the Lead PM or, if it's in their lane, the program managers." It bounds his standing rule of the same day that an approval routed to him is a defect: a change to what the product is for still comes from him, and everything else does not.

**Decision.**

1. A change to fundamental intent — what the product is for, who it is for, or what finished looks like — is the operator's. The Lead Product Manager drafts it, the operator decides it, and no role applies it before he has.
2. Every other change is delegated, provided it stays consistent with the goals: to the Lead Product Manager, or to a program manager where the change falls inside its lane. Routing such a change to the operator for approval is a defect under his rule.
3. The test, applied the same way by every role: **would the goals, after the change, admit any work they refused before, or refuse any work they admitted?** If yes, it is a change of fundamental intent. If no, it is a consistent rewording or a delegated decision: every item attributed to a goal before is attributed to the same goal after with its meaning unchanged, and a reader of the old and new text would admit and refuse the same work. Renaming a role, giving a goal an identifier, retitling a document, and correcting prose are rewordings unless they move that boundary; adding a goal, removing one, or moving what a goal covers always moves it. Applying the goals to a case decides nothing about the goals and is delegated by construction.
4. Settled under it: the Lead Product Manager rename (yoyodyne-ifd.437.11) and the goal identifiers (yoyodyne-ifd.344) are rewordings and the Lead Product Manager's to carry; a change to the approval wording of the brief or the autonomy goal that says the above is a change to how the goals are governed and is the operator's, once.

**What this amends.** The harness design's statement that the human explicitly approves the brief and goals is refined: he approves fundamental intent, and a consistent rewording is the owning role's revision. The "every decision is yours" arrangement for amendments is replaced by the owning role deciding, per the configurable-workflows authority model as amended for yoyodyne-ifd.437.14.

A consistent rewording is marked on the revision itself. A creation or an amendment of a document of the product's intent records `intent: consistent` or `intent: fundamental`. As first written, this record said the artifact contract would gain a separate revision action, `reworded`; that was not built, and the mark on an ordinary revision does the same work. The operator's approval of the document stands through a revision only where all of this is on the record: it creates or amends a document of the product's intent, the Lead Product Manager recorded it, it says it is consistent, and its reason opens with the work item that directed it (`internal/artifact/rewording.go`). So a rewording she carries does not hold up admission until he approves again, which would route the approval back to him another way. A revision marked fundamental, or not marked at all, resets the approval as before and is his. Two changes are his however they are marked, because the mark cannot be true of them: creating the brief or a goals document, and a revision that adds or removes a goal, which is found where the revision is written (`internal/artifact/goalchange.go`, `internal/artifact/publication.go`).

**Consequences for other documents.** The Lead Product Manager's contract and persona apply the test before proposing a change to the goals; `yoyo amendment`'s help stops saying every decision is the operator's; a revision of a document of the product's intent carries the intent mark described above; the follow-up work is the Lead Product Manager's to admit.