package runstate

import (
	"slices"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// landedDesign is the design as the branch holds it after the given number of
// revisions, each recorded an hour after the one before, starting at start.
func landedDesign(start time.Time, revisions int) artifact.Artifact {
	design := artifact.Artifact{ID: "landed-design", Kind: artifact.KindDesign}
	for i := range revisions {
		action := artifact.ActionAmended
		if i == 0 {
			action = artifact.ActionCreated
		}
		design.Revisions = append(design.Revisions, artifact.Revision{Action: action, By: "architect", At: start.Add(time.Duration(i) * time.Hour), Reason: "revised"})
	}
	return design
}

func writeIDs(writes []PendingWrite) []string {
	ids := make([]string, 0, len(writes))
	for _, write := range writes {
		ids = append(ids, write.ID)
	}
	return ids
}

// A revision listed as unpublished stops being listed once the branch holds it,
// or a revision landed after it: a waiting revision by the number it was
// confirmed to land as, a revision handed back by a revision recorded since it
// was written. A revision not yet confirmed stays listed whatever has landed.
func TestARevisionListedAsUnpublishedIsLeftOutOnceItHasLanded(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	confirmed := PendingWrite{ID: "document-9.1", Artifact: "landed-design", Action: "revise", WrittenAt: start.Add(90 * time.Minute),
		Publication: &DocumentPublication{Candidate: artifact.ConfirmedDocument{Artifact: landedDesign(start, 3)}}}
	unconfirmed := PendingWrite{ID: "document-10.1", Artifact: "landed-design", Action: "revise", WrittenAt: start.Add(30 * time.Minute)}
	back := HandedBackFrom(PendingWrite{ID: "document-8.1", Artifact: "landed-design", Action: "revise", WrittenAt: start.Add(30 * time.Minute)}, "run-1", "returned", start.Add(40*time.Minute))
	other := PendingWrite{ID: "document-11.1", Artifact: "another-design", Action: "create", WrittenAt: start}
	conversations := []Conversation{
		{PendingWrites: []PendingWrite{confirmed, other}, HandedBack: []HandedBackDocument{back}},
		{PendingWrites: []PendingWrite{unconfirmed}},
	}

	for name, test := range map[string]struct {
		landed artifact.Artifact
		want   []string
	}{
		// Two revisions on the branch, the second recorded at 10:00: the confirmed
		// revision, the third, has not landed, and the handed-back one, written at
		// 09:30, has been replaced by the second.
		"before the confirmed revision lands": {landedDesign(start, 2), []string{"document-9.1", "document-11.1", "document-10.1"}},
		// The third revision on the branch: the confirmed revision has landed.
		"after the confirmed revision lands": {landedDesign(start, 3), []string{"document-11.1", "document-10.1"}},
		// One revision, recorded at 09:00, before the handed-back one was written.
		"with only an older revision on the branch": {landedDesign(start, 1), []string{"document-9.1", "document-11.1", "document-10.1", "document-8.1"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := writeIDs(StillUnpublished(conversations, func(id string) (artifact.Artifact, bool) {
				if id == test.landed.ID {
					return test.landed, true
				}
				return artifact.Artifact{}, false
			}))
			if !slices.Equal(got, test.want) {
				t.Fatalf("StillUnpublished() = %v, want %v", got, test.want)
			}
		})
	}

	if got, want := writeIDs(StillUnpublished(conversations, nil)), writeIDs(UnpublishedWrites(conversations)); !slices.Equal(got, want) {
		t.Fatalf("StillUnpublished() with no documents = %v, want every recorded revision %v", got, want)
	}
}

// A revision whose record did not keep when it was written cannot be placed
// against the branch, so it is not taken as replaced.
func TestAHandedBackRevisionWithNoWrittenTimeIsNotReplaced(t *testing.T) {
	t.Parallel()

	back := HandedBackDocument{ID: "document-8.1", Artifact: "landed-design"}
	if back.ReplacedIn(landedDesign(time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC), 3)) {
		t.Fatal("a handed-back revision with no written time was taken as replaced")
	}
}
