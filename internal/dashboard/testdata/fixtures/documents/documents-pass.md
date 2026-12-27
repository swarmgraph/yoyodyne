---
id: documents-pass
kind: design
title: One pass over the whole document set
parent: dashboard
built: partly built
status: active
revision: 16
---
# One pass over the whole document set

Part of: overview > dashboard > documents-pass

## 17. The tree page

The Design Documents page shows the tree. Every branch opens and closes with a caret.

### What a line shows

- built first
  - its id and its kind
    - each in its own words
- then its state
- then its size

1. The first step
2. The second step

| Column | What it says |
| --- | --- |
| Built | the built value |
| State | needs update |

```sh
yoyo document due
```

It says `needs review` in **bold** words.

<script>window.injected = true;</script>

Links: [the part](../parts/dashboard.md#rules-that-must-hold), [the checks guide](../guides/developing-yoyo/running-the-checks.md), [a file that is no document](../../internal/dashboard/server.go), [a design that is not in the tree](retired-design.md), [a script link](javascript:alert(1)), [the forge](https://github.com/owner/product), and [back to the tree page section](#17-the-tree-page).
