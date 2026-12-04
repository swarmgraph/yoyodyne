---
id: new-waiting-records-need-a-ruling
title: A change that adds a record of waiting work, or a new way of checking or deciding about it, carries the architect's ruling first
status: active
established_by:
    - fewer-lifecycle-states
    - yoyodyne-8qkv
revisions:
    - action: created
      by: architect
      at: 2026-12-04T16:29:51.373072Z
      reason: 'Reviewer report 044d34b0 on the wake for landed designs (yoyodyne-8qkv): new records of waiting work keep arriving without the ruling the design for fewer lifecycle states requires, and are caught only at repair. The design''s test needs no list of exceptions, so it can bind every change now; the fuller rule still waits for that design''s inventory.'
---

## Must hold

A new failure or wait is handled through one of the four lists named in [the design for fewer lifecycle states](../../designs/fewer-lifecycle-states.md#the-test-for-any-future-fix): the recoverable failures of a boundary, the stop causes of stopped run recovery, the closed list of checks in follow-ups, and the reasons a pull records for ready work it did not start. A change that adds an entry to one of those lists, in the design that owns the list, meets this rule.

A change that adds any of the following carries an architect ruling, recorded on its work item or in a design before the change is built, that names why none of the four lists fits: a file or other record that outlives the process that wrote it and holds work, a run, an item or intake back, or remembers what is still owed; a queue; a list on a surface; a schedule that checks something again; an overdue setting; or a new decision. A field added to an existing record, written only through that record's existing way of saving, is not a new record. A second writer to any record is, and needs the same ruling.

A developer who finds the work needs one of these and has no ruling stops and reports it to the architect rather than building it. A reviewer refuses a change that adds one without the ruling.

## Why

The design for fewer lifecycle states asked for this ruling from October 24, but a rule stated only in that design reaches only work that names it. Between October 24 and November 22 many new waits were added without one, and on December 4 the wake for landed designs (yoyodyne-8qkv) added a file with two writers that a reviewer found only at repair time, which cost a second run. Each such record is one more place work can wait unseen and one more thing the follow-ups must later fold in. Stating the test here delivers it to every change, so the question is asked before the work is built rather than after it is reviewed. The fuller rule, that nothing waits outside the follow-up store, stays in that design until its inventory has listed every existing wait, because its exceptions cannot be named before then.
