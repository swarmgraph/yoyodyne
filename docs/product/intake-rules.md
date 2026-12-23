---
id: intake-rules
kind: rules
title: 'Intake rules: which outside messages may start work, and as what'
supports:
    - v1-goals
parent: brief
status: active
revision: 0
changed:
    action: created
    by: product-manager
    at: 2026-12-20T14:29:55.891113Z
    reason: 'yoyodyne-ifd.435.57: the first real intake query needs this repository''s rules document, which the scheduled message intake design gives to the Lead Product Manager. It records the operator''s own November 6 request as the design''s worked example rule, naming an existing goal, so the goals admit exactly what they did before.'
    intent: consistent
approved:
    revision: 0
    by: product-manager
    at: 2026-12-20T14:29:55.891113Z
    reason: yoyodyne-ifd.435.57 - approved by the Lead Product Manager, who recorded this creation as consistent with intent; a change consistent with the goals is hers to approve under the operator's ruling of 2026-09-26, so he was not asked
---
# Intake rules

Part of: overview > brief

These rules say which messages from outside the project may start work, and what that work is. A scheduled intake query names this document in its `rules` setting. The message reader, a session with no tools, reads one message against these rules and can only ignore it, start one named rule, or ask. What the work is comes from the rule alone, never from the message, and the work then goes through the same admission, checks, independent review and merge policy as any other work.

Which channel is read, which senders count, and where questions go are set in the intake section of the project configuration, which only the operator changes. These rules say only what a matching message may start.

The Lead Product Manager owns this document. Any other role proposes a change and waits for her decision. A rule must name an active goal, may not set priority 0, and names the delivery workflow.

## Rules

- [slack-bug-report] A person reports something in the product that is broken. Not a feature request, and not a question about how to use it.
  - workflow: delivery
  - goal: nearly-autonomous
  - priority: 1
  - type: bug
  - label: bug
  - title: Fix the problem reported in a message
  - done: The reported behaviour no longer happens, and a test shows it.
  - from: Mason, November 6, 2026: a bug report in Slack becomes a reviewed fix and a pull request waiting for him to merge.
