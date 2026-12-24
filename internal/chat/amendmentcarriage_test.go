package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	carriedApproved  = "amendment-0123456789abcdef0123456789abcdef"
	carriedUndecided = "amendment-fedcba9876543210fedcba9876543210"
)

// carriageStore is an amendment log holding one approved and one undecided
// change to the operating rules.
func carriageStore(t *testing.T) *runstate.AmendmentStore {
	t.Helper()
	store, err := runstate.NewAmendmentStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{carriedApproved, carriedUndecided} {
		proposal := amendment.Proposal{
			SchemaVersion: amendment.SchemaVersion, ID: id, Role: domain.RoleArchitect, Agent: "architect", RunID: "run-0123456789abcdef0123456789abcdef", WorkItemID: "yoyodyne-ifd.1.5",
			ProductID: "yoyodyne", RepositoryID: "yoyodyne", Artifact: "rules", Kind: artifact.KindRules,
			Owner: domain.RoleProductManager, Change: "say the rule once", Why: "it is said twice",
			RaisedAt: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC),
		}
		if err := store.Append(proposal); err != nil {
			t.Fatalf("Append() error = %v", err)
		}
		if id != carriedApproved {
			continue
		}
		decision, err := proposal.Decide(amendment.VerdictApproved, amendment.DeciderOperator, "", time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Decide(decision); err != nil {
			t.Fatalf("Decide() error = %v", err)
		}
	}
	return store
}

// A document write naming the changes it carries is refused, before anybody is
// asked, unless each is an approved change to that same document.
func TestADocumentWriteMayCarryOnlyAnApprovedChangeToItself(t *testing.T) {
	t.Parallel()

	session := &Session{options: Options{Amendments: carriageStore(t)}}
	revise := func(id string, carries ...string) artifact.Write {
		return artifact.Write{Action: artifact.WriteRevise, ID: id, Body: "# Rules", Reason: "writes the change", Carries: carries}
	}
	if err := session.refuseCarries([]artifact.Write{revise("rules", carriedApproved)}); err != nil {
		t.Fatalf("refuseCarries() of an approved change to the document = %v", err)
	}
	for name, tc := range map[string]struct {
		write artifact.Write
		want  string
	}{
		"undecided":        {revise("rules", carriedUndecided), "not decided yet"},
		"another document": {revise("v1-goals", carriedApproved), "a revision of v1-goals cannot carry it"},
		"a prefix":         {revise("rules", carriedApproved[:20]), "whole id"},
	} {
		if err := session.refuseCarries([]artifact.Write{tc.write}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: refuseCarries() = %v, want %q", name, err, tc.want)
		}
	}

	if err := (&Session{}).refuseCarries([]artifact.Write{revise("rules", carriedApproved)}); err == nil || !strings.Contains(err.Error(), "no amendment log") {
		t.Fatalf("refuseCarries() with no amendment log = %v, want a refusal", err)
	}
}

// When the revision's run is handed it, the revision and run are recorded
// against the change it carries; a later attempt's run is recorded too; and the
// run that lands it records the commit, which takes the change off its owner's
// list.
func TestACarriedChangeIsRecordedWithItsRevisionRunsAndLandedCommit(t *testing.T) {
	t.Parallel()

	record := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
	record.pending.Write.Carries = []string{carriedApproved}
	session, _ := heldSession(t, nil, record)
	store := carriageStore(t)
	session.options.Amendments = store
	firstRun := record.pending.Publication.RunID()

	session.recordCarriages(record, time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC))
	records, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	carried := amendment.CarriagesOn(records, carriedApproved)
	if len(carried) != 1 || carried[0].Run != firstRun || carried[0].Artifact != "rules" || carried[0].Write != "document-1.1" {
		t.Fatalf("CarriagesOn() after the handoff = %#v, want the revision and its run", carried)
	}
	if carried[0].Revision != record.pending.Publication.Candidate.Artifact.RevisionNumber() {
		t.Fatalf("carried revision = %d, want the confirmed revision %d", carried[0].Revision, record.pending.Publication.Candidate.Artifact.RevisionNumber())
	}
	if owed := amendment.UnlandedFor(records, domain.RoleProductManager); len(owed) != 1 {
		t.Fatalf("UnlandedFor() after the handoff = %#v, want the change still owed until it lands", owed)
	}

	delivery := runstate.DocumentDelivery{RunID: "run-second-attempt", Settled: true, Landed: true, Passed: true, Commit: "9f8e7d6c5b4a", Detail: "landed\n"}
	if err := session.settleDelivery(record, delivery); err != nil {
		t.Fatalf("settleDelivery() error = %v", err)
	}
	records, err = store.List()
	if err != nil {
		t.Fatal(err)
	}
	carried = amendment.CarriagesOn(records, carriedApproved)
	if len(carried) != 2 || carried[1].Run != "run-second-attempt" {
		t.Fatalf("CarriagesOn() after landing = %#v, want the landing run recorded after the first", carried)
	}
	landing, landed := amendment.LandingOn(records, carriedApproved)
	if !landed || landing.Commit != "9f8e7d6c5b4a" || landing.Run != "run-second-attempt" || landing.Artifact != "rules" {
		t.Fatalf("LandingOn() = %#v, %v, want the run and commit that landed it", landing, landed)
	}
	if owed := amendment.UnlandedFor(records, domain.RoleProductManager); len(owed) != 0 {
		t.Fatalf("UnlandedFor() after landing = %#v, want nothing owed", owed)
	}
	if len(session.notices) != 0 {
		t.Fatalf("notices = %v, want none", session.notices)
	}
}

// A run that landed the document and named no commit records no landing, and
// the change stays owed; the role is told why.
func TestALandingWithNoCommitIsNotRecorded(t *testing.T) {
	t.Parallel()

	record := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
	record.pending.Write.Carries = []string{carriedApproved}
	session, _ := heldSession(t, nil, record)
	store := carriageStore(t)
	session.options.Amendments = store

	if err := session.settleDelivery(record, runstate.DocumentDelivery{RunID: record.pending.Publication.RunID(), Settled: true, Landed: true, Passed: true, Detail: "landed\n"}); err != nil {
		t.Fatal(err)
	}
	records, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if _, landed := amendment.LandingOn(records, carriedApproved); landed {
		t.Fatal("a landing with no commit was recorded")
	}
	if len(session.notices) != 1 || !strings.Contains(session.notices[0], "named no commit") {
		t.Fatalf("notices = %v, want the missing commit said", session.notices)
	}
}
