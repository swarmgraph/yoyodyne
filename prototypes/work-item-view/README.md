# Work item view prototype

The page the operator accepted as the look of the view of every work item: a
row for each item with its state, step, how long it has been there and what
moves it next, a filter, a search, and the state diagram behind "What the
states mean". It is a design reference for
[every work item and its state](../../docs/designs/every-work-item-and-its-state.md).
The page the dashboard serves is built from that design, and where the two
differ the design is right.

Everything in it is **example data**. `sample.js` holds twenty invented work
items of a library that does not exist; no real work item belongs in this
folder.

Open [index.html](index.html) in a browser, straight from this folder. It needs
no server, no build and no network. The filter you choose is kept in the
browser's own storage. [states.svg](states.svg) is the state diagram on its own.

`prototype_test.go` holds the folder to this, and runs under `make test`:

```sh
go test -trimpath ./prototypes/work-item-view
```
