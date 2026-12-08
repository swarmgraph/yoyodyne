# How work flows once you approve it

*For an operator who has approved work and wants to know what happens
to it. Part of [yoyo's documentation](../README.md#further-reading).*

This guide has moved, whole, into guides of its own under `docs/guides/work`.
This page is only the list of them, in the order an item meets them:

- [Letting the harness choose the work](guides/work/choosing-the-work.md):
  which items `yoyo work` reads as ready, how it claims them, what holds an
  item back, and why each item was chosen.
- [How a run carries an approved item](guides/work/running-an-item.md): the
  claim, the worktree, what the item waits on, the checks a change passes
  before review, repair rounds, and what an item may ask of a run.
- [What the reviewer is shown, and how its verdict is read](guides/work/what-the-reviewer-is-shown.md):
  the evidence beside the patch, how the patch is bounded, branch reviews, and
  measuring one reviewer against another.
- [Landing an approved change](guides/work/landing-a-change.md): integration,
  promotion, publishing through pull requests, and merge queues.
- [How a run ends](guides/work/how-a-run-ends.md): what the developer's landing
  claims and the reviewer's approval approves, parking, saying an item cannot be
  met or needs a design first, a reply that says nothing about the work, and a
  decision about an item whose run is still going.
- [Carrying out decisions and keeping a session watching](guides/work/decisions-and-watching.md):
  what a pass does besides choosing, and how `yoyo work --watch` keeps going.
