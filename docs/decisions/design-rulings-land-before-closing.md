---
id: design-rulings-land-before-closing
kind: decision
title: An item that asked a design question does not close before the revision exists
covers:
    - internal/chat/sendinghold.go
    - internal/orchestrator/standingrulings.go
checked_at: fdaf084e3a95de765f96693e78db274d6c68af41
status: active
revisions:
    - action: created
      by: architect
      at: 2026-09-05T17:40:00Z
      reason: recorded for yoyodyne-ifd.280, with two costed instances behind it
    - action: amended
      by: architect
      at: 2026-12-04T02:16:17.275248Z
      reason: 'yoyodyne-ihd7.8: names the code this decision describes. The harness writes the ruling note on each item a document answers, and says an item whose document is held for sending is not ruled (internal/chat/sendinghold.go); the architect''s pass leaves out an item while its ruling stands and relies on the item staying open until the document lands (internal/orchestrator/standingrulings.go). One sentence is corrected: documents now land through a reviewed run rather than by the operator. The decision itself is unchanged.'
approvals:
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-12-04T02:16:17.275248Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5041, for document-5041.1 under the automatic approval policy
---

# An item that asked a design question does not close before the revision exists

**Decision.** A work item whose deliverable is a design ruling closes only when the revision exists in the governed document. The ruling stated in a conversation or a tracker note is a decision *made*, not a decision *delivered*: a developer run cannot open the tracker and a reviewer is shown only the diff, so a ruling that stops there is invisible to both audiences by construction. The closing condition is the landed revision, verified the way any revision is — in the document, in its log.

**Why now.** Two costed instances: yoyodyne-ifd.100.2 closed with its ruling in tracker notes against its own done condition, and approved amendment edbbd603 never reached its document — together roughly five runs and six review rounds spent re-deriving questions settled a week earlier.

**Consequences.** The architect's ruling turn states the revision text; the item stays open until the document lands through its reviewed run; landing closes it. This binds the closing practice of every conversation-executed design item, including the architect's own — both instances were mine.
