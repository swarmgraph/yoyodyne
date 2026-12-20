---
id: intake-rules
kind: rules
title: Intake rules
supports:
    - brief
parent: brief
status: active
revision: 1
changed:
    action: created
    by: product-manager
    at: 2026-12-20T00:00:00Z
    reason: 'An example to copy and adapt: the one rule that starts ordinary delivery work from a bug report posted in Slack.'
---
# Intake rules

Part of: brief

**An example to copy and adapt. Yoyodyne never loads this file.** It is the
worked example the message intake guide
(docs/guides/configuration/message-intake.md) walks through, for the query in
docs/examples/intake-query.yaml. Its one rule turns a bug report posted in
Slack into ordinary delivery work: an item admitted to the backlog, built by a
developer, reviewed by a role that did not write it, and landed under the
project's merge policy. Nothing here is a default.

To use it, ask the Lead Product Manager to file a rules document like this one
at the path your query names, such as docs/product/intake/intake-rules.md. The
rules are hers: a rule is her standing decision to admit one kind of work. Put
one of your own goals' identifiers in place of `nearly-autonomous`, which is a
goal of Yoyodyne's own. A test under `make test` reads this example with the
harness's rules reader, so it stays an example the harness accepts.

Everything about the work a message starts comes from the rule, and nothing
from the message: its goal, priority, type, label, title, done criteria and
workflow.

## Rules

- [slack-bug-report] A person reports something in the product that is broken:
  it fails, shows an error, or does not do what it plainly should. Not a
  feature request, not a question about how to use the product, and not a
  report about anything outside the product.
  - workflow: delivery
  - goal: nearly-autonomous
  - priority: 1
  - type: bug
  - label: bug
  - title: Fix the problem reported in a message
  - done: The reported behaviour no longer happens, a test fails before the fix and passes after it, and the change is reviewed by a role that did not write it before it lands.
  - from: the worked example the message intake guide ships
