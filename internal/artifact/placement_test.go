package artifact

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// longGoals is a goals document in the long header form: created, amended,
// approved as amended, then amended again without approval.
const longGoals = `---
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
      reason: restated
approvals:
    - revision: 1
      by: operator
      at: 2026-08-04T01:00:00Z
      reason: approved by the operator
---
# V1 goals

## Goals

- [traceable-chain] Maintain a traceable chain.
  *Supports: intent in, software out.*
`

const plainBrief = `---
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
`

// A revision that names a parent, leaves the text below the header as it was
// and changes nothing else in the header is recorded as a placement: it raises
// the revision number, keeps the changed line and the approval state, and is
// written as the short header with the history it replaced folded in.
func TestARevisionThatOnlyPlacesADocumentIsRecordedAsAPlacement(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	write(t, store, productHome+"/brief.md", plainBrief)
	write(t, store, productHome+"/goals/v1-goals.md", longGoals)

	placed, err := store.Amend(domain.RoleProductManager, "v1-goals", Amendment{Parent: ptr("brief"), Reason: "yoyodyne-q75i - placed under the brief"}, moment())
	if err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	if placed.RevisionNumber() != 2 || placed.Parent != "brief" {
		t.Fatalf("placed: revision %d, parent %q", placed.RevisionNumber(), placed.Parent)
	}
	changed, _ := placed.ChangedRevision()
	if changed.Action != ActionAmended || changed.Reason != "restated" {
		t.Fatalf("a placement replaced the changed line: %#v", changed)
	}
	if placed.ApprovalState() != ApprovalApproved || placed.RevisionsSinceApproval() != 0 {
		t.Fatalf("state %q, %d since", placed.ApprovalState(), placed.RevisionsSinceApproval())
	}
	header := headerOf(t, readFile(t, store, placed.Path))
	for _, want := range []string{"revision: 2\n", "reason: restated", "parent: brief\n"} {
		if !strings.Contains(header, want) {
			t.Fatalf("header lacks %q:\n%s", want, header)
		}
	}
	if strings.Contains(header, "revisions:") || strings.Contains(header, "placed") {
		t.Fatalf("header after the placement:\n%s", header)
	}
	if body := documentBody(t, store, placed.Path); !strings.Contains(body, "\nPart of: brief\n") {
		t.Fatalf("body = %q", body)
	}
	set, err := store.Load()
	if err != nil || len(set.Problems) != 0 {
		t.Fatalf("Load() = %#v, %v", set.Problems, err)
	}
}

// A placement carries the amendment and the count since approval through the
// move from a long header to the short form, so a document amended since its
// approval still reads as amended, and its amendment is still on its header.
func TestAPlacementKeepsTheAmendedAndSinceLinesItReplaces(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	store.KindHomes = map[Kind]string{KindDesign: designsHome}
	if _, err := store.Create(domain.RoleArchitect, Draft{ID: "part", Kind: KindDesign, Title: "Part", Directory: designsHome, Body: "# Part\n\nText.", Reason: "r"}, moment()); err != nil {
		t.Fatal(err)
	}
	write(t, store, designsHome+"/queue.md", `---
id: queue
kind: design
title: The queue
status: active
revisions:
    - action: created
      by: architect
      at: 2026-08-02T00:00:00Z
      reason: recorded
    - action: amended
      by: architect
      at: 2026-08-04T00:00:00Z
      reason: the order changed
approvals:
    - revision: 0
      by: operator
      at: 2026-08-03T00:00:00Z
      reason: approved by the operator
---
# The queue

Part of: somewhere > stale

Words.
`)
	placed, err := store.Amend(domain.RoleArchitect, "queue", Amendment{Parent: ptr("part"), Built: ptr(BuiltBuilt), Reason: "placed under its part"}, moment())
	if err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	if placed.RevisionNumber() != 2 || placed.Built != BuiltBuilt {
		t.Fatalf("placed: revision %d, built %q", placed.RevisionNumber(), placed.Built)
	}
	if amended, ok := placed.AmendedRevision(); !ok || amended.Reason != "the order changed" {
		t.Fatalf("amended = %#v, %v", amended, ok)
	}
	if placed.ApprovalState() != ApprovalAmended || placed.RevisionsSinceApproval() != 1 {
		t.Fatalf("state %q, %d since", placed.ApprovalState(), placed.RevisionsSinceApproval())
	}
	header := headerOf(t, readFile(t, store, placed.Path))
	if !strings.Contains(header, "\nsince: 1") || !strings.Contains(header, "reason: the order changed") {
		t.Fatalf("header:\n%s", header)
	}
	if body := documentBody(t, store, placed.Path); body != "# The queue\n\nPart of: part\n\nWords.\n" {
		t.Fatalf("body = %q", body)
	}
}

// A revision is a placement only where parent or built moves, the text below
// the header is what it was apart from the Part of line, and the header
// differs in nothing else but its form. Anything else is recorded as the
// amendment it is, whatever else the revision also does, and so is a revision
// that changes nothing at all.
func TestOnlyARevisionThatChangesNothingButItsPlaceIsAPlacement(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	store.KindHomes = map[Kind]string{KindDesign: designsHome}
	for _, id := range []string{"top", "queue"} {
		if _, err := store.Create(domain.RoleArchitect, Draft{ID: id, Kind: KindDesign, Title: id, Supports: []string{"x-goals"}, Directory: designsHome, Body: "# " + id + "\n\nWords.", Reason: "r"}, moment()); err != nil {
			t.Fatal(err)
		}
	}
	at := moment()
	same := "# queue\n\nPart of: something else\n\nWords."
	changedText := "# queue\n\nOther words."
	title := "Queue"
	cases := []struct {
		name      string
		amendment Amendment
		want      Action
	}{
		{"a parent and the same text with another Part of line", Amendment{Parent: ptr("top"), Body: &same}, ActionPlaced},
		{"built alone", Amendment{Built: ptr(BuiltProposed)}, ActionPlaced},
		{"a parent and changed text", Amendment{Parent: ptr(""), Body: &changedText}, ActionAmended},
		{"a parent and a new title", Amendment{Parent: ptr("top"), Title: &title}, ActionAmended},
		{"a parent and other upstream documents", Amendment{Parent: ptr(""), Supports: &[]string{"y-goals"}}, ActionAmended},
		{"a parent, with built given as it stands", Amendment{Parent: ptr("top"), Built: ptr(BuiltProposed)}, ActionPlaced},
		// Sent again with nothing changed: neither parent nor built moves, so
		// it is the ordinary revision that clears the stale report.
		{"the same parent and built sent again", Amendment{Parent: ptr("top"), Built: ptr(BuiltProposed)}, ActionAmended},
		{"the same text sent again", Amendment{Body: &changedText}, ActionAmended},
	}
	for _, tc := range cases {
		at = at.Add(time.Hour)
		tc.amendment.Reason = "r"
		existing, _, err := store.loadOne("queue")
		if err != nil {
			t.Fatal(err)
		}
		recorded, _, err := store.prepareAmend(domain.RoleArchitect, "queue", tc.amendment, at)
		if err != nil {
			t.Fatalf("%s: prepareAmend() error = %v", tc.name, err)
		}
		latest, _ := recorded.RevisionAt(recorded.RevisionNumber())
		if latest.Action != tc.want {
			t.Fatalf("%s: recorded as %q, want %q", tc.name, latest.Action, tc.want)
		}
		if recorded.RevisionNumber() != existing.RevisionNumber()+1 {
			t.Fatalf("%s: revision %d after %d", tc.name, recorded.RevisionNumber(), existing.RevisionNumber())
		}
		before, _ := existing.ChangedRevision()
		after, _ := recorded.ChangedRevision()
		if (tc.want == ActionPlaced) != reflect.DeepEqual(before, after) {
			t.Fatalf("%s: changed line %#v became %#v", tc.name, before, after)
		}
		// Write it, so the next case starts from what this one recorded.
		if _, err := store.Amend(domain.RoleArchitect, "queue", tc.amendment, at); err != nil {
			t.Fatalf("%s: Amend() error = %v", tc.name, err)
		}
	}
}

// The Lead Product Manager places a goals document under the brief from her
// conversation, marked consistent with intent. The placement is approved as
// hers, as the same write was when it read as an amendment, and the document
// it lands as still reads approved, with no problem reported on load.
func TestALeadProductManagerPlacementIsApprovedAsHers(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	write(t, store, productHome+"/brief.md", plainBrief)
	write(t, store, productHome+"/goals/v1-goals.md", longGoals)
	_, body, err := store.loadOne("v1-goals")
	if err != nil {
		t.Fatal(err)
	}
	candidate, approved, err := store.PrepareConfirmation(domain.RoleProductManager, Write{
		Action: WriteRevise, ID: "v1-goals", Parent: "brief", Body: body, Intent: IntentConsistent,
		Reason: "yoyodyne-q75i: placed under the brief; the text is unchanged",
	}, Policy{Goals: domain.ApprovalAutomatic}, "confirmed under policy", moment())
	if err != nil || !approved {
		t.Fatalf("PrepareConfirmation() = %v, %v", approved, err)
	}
	if approval, _ := candidate.Artifact.LatestApproval(); !candidate.ProductManagerApproved() || approval.Revision != 2 || !strings.Contains(approval.Reason, "recorded this placement") {
		t.Fatalf("candidate approval = %#v", approval)
	}
	landed, err := parse(candidate.Content)
	if err != nil {
		t.Fatalf("the landed file does not read: %v\n%s", err, candidate.Content)
	}
	if landed.RevisionNumber() != 2 || landed.ApprovalState() != ApprovalApproved {
		t.Fatalf("landed: revision %d, state %q", landed.RevisionNumber(), landed.ApprovalState())
	}
	if changed, _ := landed.ChangedRevision(); changed.Reason != "restated" {
		t.Fatalf("changed = %#v", changed)
	}
}
