---
id: sample-goals
kind: goals
title: Sample goals
parent: brief
passages:
    - id: p1.1
      at: goals/1
      words: '[lend-tools] A neighbour can borrow a tool for'
      changed: 3
    - id: p2.1
      at: goals/2
      words: '[fair-queue] When two neighbours ask for the same'
      changed: 2
evidence:
    - name: loan length
      passage: p1.1
      kind: check
      names: make lending-check
      test: TestALoanIsAWeek
    - name: due notice
      passage: p1.1
      kind: check
      names: make notice-check
    - name: notice sent
      passage: p1.1
      kind: check
      names: notice-sent
    - name: reads clearly
      passage: p1.1
      kind: judgment
      names: Whether the notice reads clearly
    - name: queue order
      passage: p2.1
      kind: check
      names: make queue-check
status: active
revision: 3
changed:
    action: amended
    by: product-manager
    at: 2026-12-20T10:00:00Z
    reason: sample text for the browser tests
    outcomes:
        - passage: p1.1
          outcome: open
          names: architect
    impact:
        passages:
            - passage: p1.1
              answers:
                - document: sample-goals
                  passage: p2.1
                  why: The one who asked first is still offered it first.
        follows:
            - Neighbours are told when a tool is due.
open_edits:
    - revision: 3
      passage: p1.1
      next: architect
      opened: 2026-12-20T10:00:00Z
---
# Sample goals

Part of: brief

These goals are sample text for the dashboard's browser tests. They describe a made-up service that lends tools to neighbours.

## Goals

- [lend-tools] A neighbour can borrow a tool for a week and is told when it is due back.
  *Supports: neighbours share what they own.*
- [fair-queue] When two neighbours ask for the same tool, the one who asked first is offered it first.
  *Supports: neighbours share what they own.*

## How the goals were chosen

The goals came from three conversations with people who already lend tools to each other, and from the questions they asked most often.

They are kept short so that every one of them can be checked against what the service does.

## Standing goals

Every goal above is read in plain words, and nothing here is a term only the people who wrote it know.
