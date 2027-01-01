package runstate

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// What became of a change is saved only with when it was given, only as one of
// the answers there are, and is never rewritten.
func TestWhatBecameOfAChangeIsSavedOnceWithWhenItWasGiven(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	entry := admittedEntry(t, store)
	lease := workerLease(t, store, mainQueue)
	at := time.Date(2026, 10, 8, 10, 0, 0, 0, time.UTC)
	save := func(given *time.Time, became *MergeQueueHandbackBecame) error {
		landing := NewMergeQueueLanding(entry)
		landing.Handback = &MergeQueueHandback{
			At: at, Continuation: MergeQueueReleased, Mover: ownership.MoverOf(domain.RoleDevelopmentManager), Reason: "it came back",
			ApprovedHead: entry.ApprovedHead, HandedBackAt: given, Became: became,
		}
		return store.RecordLanding(lease, mainQueue, landing)
	}
	refused := func(what string, err error, says string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want it refused saying %q", what, err, says)
		}
	}
	developer := &MergeQueueHandbackBecame{Answer: HandbackToDeveloper}
	refused("not given yet", save(nil, developer), "only with when it was given back")
	refused("no such answer", save(&at, &MergeQueueHandbackBecame{Answer: "somebody"}), "not one this build knows")
	refused("a document with no owner", save(&at, &MergeQueueHandbackBecame{Answer: HandbackToDocumentOwner}), "names the role that owns it")
	refused("an owner with no document", save(&at, &MergeQueueHandbackBecame{Answer: HandbackToDeveloper, Owner: domain.RoleArchitect}), "names the role that owns it")
	if err := save(nil, nil); err != nil {
		t.Fatalf("sent back and not given = %v", err)
	}
	if err := save(&at, developer); err != nil {
		t.Fatalf("given to the developer = %v", err)
	}
	if err := save(&at, developer); err != nil {
		t.Fatalf("the same answer again = %v", err)
	}
	if err := save(&at, &MergeQueueHandbackBecame{Answer: HandbackBackInQueue}); err == nil {
		t.Error("a second answer was saved over the first")
	}
	landing, _, err := store.Landing(mainQueue, entry.EntryID)
	if err != nil || landing.Handback.Became == nil || *landing.Handback.Became != *developer {
		t.Fatalf("Landing() = %#v, %v; want the first answer kept", landing.Handback, err)
	}
}
