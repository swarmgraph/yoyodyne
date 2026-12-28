package chat

import (
	"context"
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

// approvedLendingProposal is the id of an approved change to the lending design
// that carries an account of what it affects.
func approvedLendingProposal(t *testing.T, store *runstate.AmendmentStore, account *artifact.Impact) string {
	t.Helper()
	proposal := amendment.Proposal{
		SchemaVersion: amendment.SchemaVersion, ID: carriedApproved, Role: domain.RoleDeveloper, Agent: "developer", RunID: "run-0123456789abcdef0123456789abcdef",
		ProductID: "yoyodyne", RepositoryID: "yoyodyne", Artifact: "lending", Kind: artifact.KindDesign,
		Owner: domain.RoleArchitect, Change: "lend for ten days", Why: "a fortnight is long", Impact: account, RaisedAt: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC),
	}
	if err := store.Append(proposal); err != nil {
		t.Fatal(err)
	}
	decision, err := proposal.Decide(amendment.VerdictApproved, amendment.DeciderOperator, "", time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Decide(decision); err != nil {
		t.Fatal(err)
	}
	return proposal.ID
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

// The revision and run are recorded against the change it carries only once
// the run has started: a confirmed revision whose run has not opened leaves no
// record. A started run is recorded once however often it is looked at, a later
// attempt's run is recorded beside it, and the run that lands it records the
// commit, which takes the change off its owner's list.
func TestACarriedChangeIsRecordedWithItsStartedRunsAndLandedCommit(t *testing.T) {
	t.Parallel()

	record := confirmedRecord(t, "rules", "document-1.1", "# Rules", "")
	record.pending.Write.Carries = []string{carriedApproved}
	session, publisher := standingSession(t, map[string]runstate.DocumentStanding{}, record)
	store := carriageStore(t)
	session.options.Amendments = store
	carriages := func() []amendment.Carriage {
		t.Helper()
		records, err := store.List()
		if err != nil {
			t.Fatal(err)
		}
		return amendment.CarriagesOn(records, carriedApproved)
	}

	// Offered, and its run has not opened: nothing is recorded.
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(publisher.offered) != 1 {
		t.Fatalf("offered = %v, want the confirmed revision offered", publisher.offered)
	}
	if got := carriages(); len(got) != 0 {
		t.Fatalf("CarriagesOn() before any run started = %#v, want none", got)
	}

	// Its run starts, and is looked at twice: recorded once.
	firstRun := record.pending.Publication.RunID()
	publisher.standings["document-1.1"] = running(firstRun)
	for range 2 {
		if err := session.PublishDocuments(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	got := carriages()
	if len(got) != 1 || got[0].Run != firstRun || got[0].Artifact != "rules" || got[0].Write != "document-1.1" {
		t.Fatalf("CarriagesOn() once the run started = %#v, want that run, once", got)
	}
	if got[0].Revision != record.pending.Publication.Candidate.Artifact.RevisionNumber() {
		t.Fatalf("carried revision = %d, want the confirmed revision %d", got[0].Revision, record.pending.Publication.Candidate.Artifact.RevisionNumber())
	}
	records, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if owed := amendment.UnlandedFor(records, domain.RoleProductManager); len(owed) != 1 {
		t.Fatalf("UnlandedFor() while the run goes = %#v, want the change still owed until it lands", owed)
	}

	// A later attempt of the same revision lands it.
	landed := runstate.DocumentDelivery{RunID: "run-second-attempt", Settled: true, Landed: true, Passed: true, Commit: "9f8e7d6c5b4a", Detail: "landed\n"}
	publisher.standings["document-1.1"] = runstate.DocumentStanding{RunID: "run-second-attempt", Started: true, Delivery: landed}
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := carriages(); len(got) != 2 || got[0].Run != firstRun || got[1].Run != "run-second-attempt" {
		t.Fatalf("CarriagesOn() after landing = %#v, want both runs, once each", got)
	}
	records, err = store.List()
	if err != nil {
		t.Fatal(err)
	}
	landing, isLanded := amendment.LandingOn(records, carriedApproved)
	if !isLanded || landing.Commit != "9f8e7d6c5b4a" || landing.Run != "run-second-attempt" || landing.Artifact != "rules" {
		t.Fatalf("LandingOn() = %#v, %v, want the run and commit that landed it", landing, isLanded)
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
