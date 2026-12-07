package staleness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// placedRepository is a repository holding a brief, a goals document, a design
// serving the goals and a part description supporting the design, each in the
// long header form, every one written after the one upstream of it last
// changed, so nothing in it is out of date.
func placedRepository(t *testing.T) artifact.Store {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"docs/product/brief.md": `---
id: brief
kind: brief
title: Product brief
status: active
revisions:
    - action: created
      by: product-manager
      at: 2026-08-01T00:00:00Z
      reason: recorded
---
# Product brief

Intent in, software out.
`,
		"docs/product/goals/v1-goals.md": `---
id: v1-goals
kind: goals
title: V1 goals
supports:
    - brief
status: active
revisions:
    - action: created
      by: product-manager
      at: 2026-08-02T00:00:00Z
      reason: recorded
    - action: amended
      by: product-manager
      at: 2026-08-04T00:00:00Z
      reason: the traceability goal now names verification
approvals:
    - revision: 1
      by: operator
      at: 2026-08-04T01:00:00Z
      reason: approved by the operator
---
# V1 goals

## Goals

- Maintain a traceable chain.
  *Supports: intent in, software out.*
`,
		"docs/designs/queue.md": `---
id: queue
kind: design
title: The queue
supports:
    - v1-goals
status: active
revisions:
    - action: created
      by: architect
      at: 2026-08-05T00:00:00Z
      reason: recorded
---
# The queue

How the queue works.
`,
		"docs/parts/queue-part.md": `---
id: queue-part
kind: part
title: The queue part
supports:
    - queue
status: active
revisions:
    - action: created
      by: architect
      at: 2026-08-06T00:00:00Z
      reason: recorded
---
# The queue part

## What the part does

Queues.

## Rules that must hold

None.

## What it connects to

Nothing.

## Where its code is

Nowhere.

## How to test it

Run the tests.

## Known traps

None.
`,
	}
	for relative, content := range files {
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return artifact.Store{RepositoryRoot: root, Homes: []string{"docs/product", "docs/designs", "docs/parts"}}
}

func surveyed(t *testing.T, store artifact.Store, items []beads.WorkItem) Report {
	t.Helper()
	set, err := store.Load()
	if err != nil || len(set.Problems) != 0 {
		t.Fatalf("Load() = %#v, %v", set.Problems, err)
	}
	return Survey(set, statedGoals("Maintain a traceable chain."), items)
}

// Placing a design under its part, and the goals document under the brief,
// says nothing new: the part description supporting the design, and a work
// item admitted under the goals before either placement, are not out of date.
// The same design revised in what it says afterwards is.
func TestAPlacedDocumentLeavesWhatIsDownstreamOfItCurrent(t *testing.T) {
	t.Parallel()

	store := placedRepository(t)
	items := []beads.WorkItem{admitted("ifd.1", "Work under the goals", "2026-08-05T00:00:00Z", "Maintain a traceable chain.")}
	if report := surveyed(t, store, items); report.Anything() || report.Judged != 1 {
		t.Fatalf("before any placement: %#v", report)
	}

	placedAt := moment("2026-12-06T12:00:00Z")
	design, err := store.Amend(domain.RoleArchitect, "queue", artifact.Amendment{Parent: ptr("queue-part"), Built: ptr(artifact.BuiltBuilt), Reason: "placed under its part"}, placedAt)
	if err != nil {
		t.Fatalf("placing the design: %v", err)
	}
	goals, err := store.Amend(domain.RoleProductManager, "v1-goals", artifact.Amendment{Parent: ptr("brief"), Reason: "yoyodyne-q75i - placed under the brief"}, placedAt)
	if err != nil {
		t.Fatalf("placing the goals: %v", err)
	}
	for _, placed := range []artifact.Artifact{design, goals} {
		if placed.RevisionNumber() < 1 || placed.Base == nil || placed.Base.Changed.At.Equal(placedAt) {
			t.Fatalf("%s was not recorded as a placement: %#v", placed.ID, placed.Base)
		}
	}
	if goals.ApprovalState() != artifact.ApprovalApproved {
		t.Fatalf("the placed goals read %q", goals.ApprovalState())
	}

	report := surveyed(t, store, items)
	if report.Anything() {
		t.Fatalf("a placement was reported as a change upstream: documents %#v, work %#v", report.Documents, report.WorkItems)
	}

	// The test would fail on an amendment: revising what the design says
	// makes the part description supporting it out of date.
	text := "# The queue\n\nHow the queue works now."
	if _, err := store.Amend(domain.RoleArchitect, "queue", artifact.Amendment{Body: &text, Reason: "the queue changed"}, placedAt.Add(1)); err != nil {
		t.Fatal(err)
	}
	stale := documentsByID(surveyed(t, store, items))
	part, reported := stale["queue-part"]
	if !reported || len(part.Changes) != 1 || part.Changes[0].Reason != "the queue changed" || !strings.HasPrefix(part.Changes[0].History, "git log -p ") {
		t.Fatalf("after an amendment: %#v", stale)
	}
}

// An owner who reads what changed upstream and finds nothing in their own
// document to change sends it again unchanged. That moves neither parent nor
// built, so it is recorded as an ordinary revision, not a placement: it
// replaces the changed line, and the document leaves the stale report.
func TestADocumentSentAgainUnchangedLeavesTheStaleReport(t *testing.T) {
	t.Parallel()

	store := placedRepository(t)
	at := moment("2026-12-06T12:00:00Z")
	text := "# The queue\n\nHow the queue works now."
	if _, err := store.Amend(domain.RoleArchitect, "queue", artifact.Amendment{Body: &text, Reason: "the queue changed"}, at); err != nil {
		t.Fatal(err)
	}
	if _, reported := documentsByID(surveyed(t, store, nil))["queue-part"]; !reported {
		t.Fatal("the part description supporting the amended design is not reported out of date")
	}

	unchanged := strings.SplitN(readPart(t, store), "\n---\n", 2)[1]
	resent, err := store.Amend(domain.RoleArchitect, "queue-part", artifact.Amendment{Body: &unchanged, Reason: "read the queue's change; nothing here to change"}, at.Add(1))
	if err != nil {
		t.Fatalf("sending the part again: %v", err)
	}
	if changed, _ := resent.ChangedRevision(); changed.Action != artifact.ActionAmended || !changed.At.Equal(at.Add(1)) {
		t.Fatalf("the unchanged revision did not replace the changed line: %#v", changed)
	}
	if report := surveyed(t, store, nil); report.Anything() {
		t.Fatalf("still reported after it was sent again: %#v", report.Documents)
	}
}

func readPart(t *testing.T, store artifact.Store) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(store.RepositoryRoot, "docs/parts/queue-part.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func ptr[T any](value T) *T { return &value }
