package runstate

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// publicationRun is a run whose approved change was published to the forge, with
// a record in the same state root as the docket, so the docket's one listing
// function can work its publication out from it.
type publicationRun struct {
	runs   *Store
	docket *DocketStore
	state  State
}

// publishedAge is the stuck-merge age the store lists against, where a test
// gives it one.
const publishedAge = 6 * time.Hour

const (
	publishedNumber  = 92
	publishedTitle   = "Publications are listed from their run records"
	publishedFailure = "the forge dropped the queued merge of pull request 92: a required check did not pass"
)

// newPublishedRun records a run whose approved change was promoted and
// published as pull request 92, ended at a moment. adjust shapes the record it
// ends with: the publication left unfinished, or a merge whose record and target
// branch disagree.
func newPublishedRun(t *testing.T, ended time.Time, adjust func(*State)) *publicationRun {
	t.Helper()
	root := t.TempDir()
	runs, err := NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	running := testState(t, StatusRunning)
	running.WorkItemTitle = publishedTitle
	running.Phase = PhaseIntegrating
	running.Branch = "yoyodyne/task/published"
	running.WorktreePath = "/state/worktrees/published"
	running.BaseCommit = strings.Repeat("a", 40)
	if err := runs.Create(running); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	ended = ended.UTC()
	published := reload(t, runs, running.RunID)
	published.UpdatedAt, published.CompletedAt = ended, &ended
	published.ProviderSessionID, published.ProviderModel = "session-developer", "opus"
	published.ReviewSessionID, published.ReviewModel = "session-reviewer", "opus"
	published.ReviewDecision = ReviewApprove
	published.ReviewSummary = "the change does what the item asks"
	published.Integration = &Integration{
		TargetBranch:         "main",
		SourceCommit:         strings.Repeat("b", 40),
		TargetCommit:         strings.Repeat("b", 40),
		PreviousTargetCommit: strings.Repeat("a", 40),
	}
	published.PullRequest = &PullRequest{
		Remote:      "origin",
		Branch:      running.Branch,
		Number:      publishedNumber,
		URL:         "https://forge.invalid/pull/92",
		HeadCommit:  strings.Repeat("b", 40),
		State:       "OPEN",
		MergeMethod: "squash",
	}
	adjust(&published)
	if err := runs.Save(published); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	return &publicationRun{runs: runs, docket: newTestDocketStore(t, root), state: reload(t, runs, running.RunID)}
}

// stuck leaves the publication unfinished: the forge dropped its merge, and the
// run ended on a blocker saying so.
func stuck(state *State) {
	state.Status = StatusFailed
	state.StopClass = StopPublish
	state.PublishFailure = publishedFailure
	state.Blocker = "Yoyodyne stopped this item: " + publishedFailure
}

// waiting leaves the publication waiting on the forge with its merge queued
// and nothing recorded as gone wrong: stuck only once it has waited the
// configured age.
func waiting(state *State) {
	state.Status = StatusSucceeded
	state.PullRequest.MergeQueued = true
}

// disagreeing records the run as merged through its pull request while a read
// of the target branch did not find its change there.
func disagreeing(found time.Time) func(*State) {
	return func(state *State) {
		state.Status = StatusSucceeded
		state.Integration.ThroughPullRequest = true
		state.PullRequest.Merged = true
		state.PullRequest.State = "MERGED"
		state.PullRequest.MergeCommit = strings.Repeat("c", 40)
		state.MergeDisagreement = &MergeDisagreement{
			FoundAt:      found.UTC(),
			TargetBranch: "main",
			Commit:       strings.Repeat("b", 40),
			TargetTip:    strings.Repeat("d", 40),
			PullRequest:  publishedNumber,
			MergeCommit:  strings.Repeat("c", 40),
			ForgeState:   "MERGED",
			Cause:        MergeCauseUncertain,
			Detail:       "main on the remote is at dddd, and its history carries neither the run's commit nor the pull request's merge commit",
		}
	}
}

// name writes a stopped-run line for the run, which is how the listing finds
// which runs to read until it can find them without the lines.
func (r *publicationRun) name(t *testing.T, at time.Time) {
	t.Helper()
	line := testDocketEntry(r.state.RunID, r.state.WorkItemID)
	line.WorkItemTitle = publishedTitle
	line.RecordedAt = at.UTC()
	if _, err := r.docket.RecordOnce(line); err != nil {
		t.Fatalf("RecordOnce() of the stopped-run line error = %v", err)
	}
}

// line writes a publication line for the run as the docket's build wrote them,
// with an account the record has since moved past, at a moment.
func (r *publicationRun) line(t *testing.T, key string, at time.Time, disagreement bool) triage.Entry {
	t.Helper()
	entry := PublicationEntry(r.state, at)
	entry.Key = key
	entry.Publication.State = "OPEN as the build read it"
	entry.Publication.Message = "what the build wrote when it listed the publication"
	if disagreement {
		entry = DisagreementEntry(r.state, at)
		entry.RecordedAt = at.UTC()
		entry.Publication.Message = "what the sweep wrote when it found the disagreement"
	}
	entry.Counters = triage.Counters{ReviewRounds: 1, ReviewRoundsCap: 4, RepairGrantsCap: 1}
	found := triage.Found{At: at.UTC(), Branch: r.state.Branch, BranchThere: true}
	entry.Artifacts.Found = &found
	if _, err := r.docket.RecordOnce(entry); err != nil {
		t.Fatalf("RecordOnce() of the publication line error = %v", err)
	}
	return entry
}

func (r *publicationRun) decide(t *testing.T, key, decision string, at time.Time) {
	t.Helper()
	closure := triage.Closure{SchemaVersion: triage.ClosureSchemaVersion, Key: key, ProductID: "yoyodyne",
		RunID: r.state.RunID, WorkItemID: r.state.WorkItemID, Decision: decision,
		Reason: "the merge is worth asking for again", DecidedBy: "the development manager in conversation chat-0123456789abcdef",
		ClosedAt: at.UTC()}
	if _, err := r.docket.Decide(closure); err != nil {
		t.Fatalf("Decide(%s) error = %v", decision, err)
	}
}

func (r *publicationRun) publications(t *testing.T, now time.Time) []triage.Entry {
	t.Helper()
	return r.publicationsAged(t, now, 0)
}

// publicationsAged lists the docket as a store given the configured stuck-merge
// age lists it, or as one opened without it where the age is zero.
func (r *publicationRun) publicationsAged(t *testing.T, now time.Time, age time.Duration) []triage.Entry {
	t.Helper()
	listed, err := r.docket.WithClock(func() time.Time { return now }).WithStuckMergeAge(age).List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	var publications []triage.Entry
	for _, entry := range listed {
		if entry.Class == triage.ClassPublication && entry.RunID == r.state.RunID {
			publications = append(publications, entry)
		}
	}
	return publications
}

// A stuck publication is listed from its run's record alone: the docket holds
// no line for it, and the entry says what the record says, the request, what
// went wrong and the reviewer's summary, dated when the run ended, which is
// when its wait began, with the item's counters marked as not yet read.
func TestAStuckPublicationIsListedFromItsRunRecordAlone(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)
	run := newPublishedRun(t, ended, stuck)
	run.name(t, ended.Add(time.Minute))

	listed := run.publications(t, ended.Add(time.Hour))
	if len(listed) != 1 {
		t.Fatalf("publication entries = %+v, want the one the record makes", listed)
	}
	entry := listed[0]
	if entry.Key != triage.PublicationKey(run.state.RunID, publishedNumber) || !entry.RecordedAt.Equal(ended) {
		t.Fatalf("entry keyed %s at %s, want the run's publication at the moment the run ended", entry.Key, entry.RecordedAt)
	}
	publication := entry.Publication
	if publication == nil || publication.Number != publishedNumber || publication.Message != publishedFailure ||
		publication.Disagreement != nil || !publication.ApprovedAt.Equal(ended) {
		t.Fatalf("publication = %+v, want pull request %d with the record's own account", publication, publishedNumber)
	}
	if entry.WorkItemTitle != publishedTitle || entry.Summary == "" || entry.Artifacts.Branch != run.state.Branch {
		t.Fatalf("entry = %+v, want the item, the reviewer's summary and the branch from the record", entry)
	}
	if entry.CountersProblem == "" || entry.Closed != nil {
		t.Fatalf("entry counters problem %q, decision %+v, want unread counters and no decision", entry.CountersProblem, entry.Closed)
	}
	if err := entry.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}

// A merge whose run record and target branch disagree is listed from the run's
// record alone, under its own key, dated when the disagreement was found, with
// what was read of the target branch.
func TestAMergeDisagreementIsListedFromItsRunRecordAlone(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)
	found := ended.Add(2 * time.Hour)
	run := newPublishedRun(t, ended, disagreeing(found))
	run.name(t, ended.Add(time.Minute))

	listed := run.publications(t, found.Add(time.Hour))
	if len(listed) != 1 {
		t.Fatalf("publication entries = %+v, want the disagreement alone", listed)
	}
	entry := listed[0]
	if entry.Key != triage.DisagreementKey(run.state.RunID, publishedNumber) || !entry.RecordedAt.Equal(found) {
		t.Fatalf("entry keyed %s at %s, want the disagreement at the moment it was found", entry.Key, entry.RecordedAt)
	}
	disagreement := entry.Publication.Disagreement
	if disagreement == nil || disagreement.TargetTip != strings.Repeat("d", 40) || disagreement.Cause != triage.MergeDisagreementCause ||
		entry.Publication.State != "MERGED" || entry.Publication.Message != run.state.MergeDisagreement.Detail {
		t.Fatalf("publication = %+v, want what the record says was read of the target branch", entry.Publication)
	}
	if err := entry.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}

// Each kind is listed once where an older line on the docket is about the same
// publication: with the record's account of it, and with the line's date, the
// counters it read, and what it found of the change.
func TestAPublicationWithAnOlderLineIsListedOnceFromItsRecord(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)
	found := ended.Add(2 * time.Hour)
	cases := map[string]struct {
		adjust       func(*State)
		key          func(runID string) string
		disagreement bool
		message      func(State) string
	}{
		"a stuck publication": {
			adjust:  stuck,
			key:     func(runID string) string { return triage.PublicationKey(runID, publishedNumber) },
			message: func(State) string { return publishedFailure },
		},
		"a stuck publication lined before its request was recorded": {
			adjust:  stuck,
			key:     func(runID string) string { return triage.Key(triage.ClassPublication, runID) },
			message: func(State) string { return publishedFailure },
		},
		"a merge disagreement": {
			adjust:       disagreeing(found),
			key:          func(runID string) string { return triage.DisagreementKey(runID, publishedNumber) },
			disagreement: true,
			message:      func(state State) string { return state.MergeDisagreement.Detail },
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := newPublishedRun(t, ended, tc.adjust)
			lined := found.Add(10 * time.Minute)
			line := run.line(t, tc.key(run.state.RunID), lined, tc.disagreement)

			listed := run.publications(t, lined.Add(time.Hour))
			if len(listed) != 1 {
				t.Fatalf("publication entries = %+v, want the publication once", listed)
			}
			entry := listed[0]
			if entry.Key != line.Key || !entry.RecordedAt.Equal(line.RecordedAt) {
				t.Fatalf("entry keyed %s at %s, want the line's key %s and date %s", entry.Key, entry.RecordedAt, line.Key, line.RecordedAt)
			}
			if entry.Publication.Message != tc.message(run.state) {
				t.Fatalf("message = %q, want the record's account %q", entry.Publication.Message, tc.message(run.state))
			}
			if !tc.disagreement && entry.Publication.State != "OPEN" {
				t.Fatalf("forge state = %q, want the record's", entry.Publication.State)
			}
			if entry.Counters != line.Counters || entry.CountersProblem != "" || entry.Artifacts.Found == nil {
				t.Fatalf("entry counters %+v (%q), found %+v, want the line's", entry.Counters, entry.CountersProblem, entry.Artifacts.Found)
			}
		})
	}
}

// A decision carried out on a publication the record makes is never shown as
// waiting, on the read after it or on any read later, whether the publication
// was listed from its record alone or for an older line.
func TestADecisionOnAPublicationIsNeverShownAsWaiting(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)
	found := ended.Add(2 * time.Hour)
	cases := map[string]struct {
		adjust       func(*State)
		key          func(runID string) string
		decision     string
		lined        bool
		disagreement bool
	}{
		"a stuck publication from its record alone": {
			adjust: stuck, decision: TriageDecisionRearm,
			key: func(runID string) string { return triage.PublicationKey(runID, publishedNumber) },
		},
		"a stuck publication with a line": {
			adjust: stuck, decision: TriageDecisionRearm, lined: true,
			key: func(runID string) string { return triage.PublicationKey(runID, publishedNumber) },
		},
		"a merge disagreement from its record alone": {
			adjust: disagreeing(found), decision: TriageDecisionRerun,
			key: func(runID string) string { return triage.DisagreementKey(runID, publishedNumber) },
		},
		"a merge disagreement with a line": {
			adjust: disagreeing(found), decision: TriageDecisionRerun, lined: true, disagreement: true,
			key: func(runID string) string { return triage.DisagreementKey(runID, publishedNumber) },
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := newPublishedRun(t, ended, tc.adjust)
			run.name(t, ended.Add(time.Minute))
			key := tc.key(run.state.RunID)
			listedAt := found.Add(10 * time.Minute)
			if tc.lined {
				run.line(t, key, listedAt, tc.disagreement)
			}
			decided := listedAt.Add(time.Hour)
			run.decide(t, key, tc.decision, decided)

			for _, now := range []time.Time{decided.Add(time.Minute), decided.Add(30 * 24 * time.Hour)} {
				listed := run.publications(t, now)
				if len(listed) != 1 {
					t.Fatalf("publication entries at %s = %+v, want the one publication", now, listed)
				}
				entry := listed[0]
				if entry.Closed == nil || entry.Closed.Decision != tc.decision {
					t.Fatalf("decision at %s = %+v, want the %s decided", now, entry.Closed, tc.decision)
				}
				if entry.Undecided(now) || entry.WaitStands(now) {
					t.Fatalf("at %s the entry reads undecided %t, waiting %t; a decision carried out is neither",
						now, entry.Undecided(now), entry.WaitStands(now))
				}
				if live := triage.Live(listed, nil, now); len(live.Stoppages) != 0 || live.Settled != 1 {
					t.Fatalf("at %s the window shows %+v, want the publication settled", now, live)
				}
			}
		})
	}
}

// A run whose record no longer shows its publication unfinished keeps the line
// written for it as it was, and the record makes no entry of its own: the
// stuck publication's merge went through after it was listed.
func TestAPublicationLineIsReadAsItIsWhereTheRecordNoLongerCarriesIt(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)
	run := newPublishedRun(t, ended, stuck)
	line := run.line(t, triage.PublicationKey(run.state.RunID, publishedNumber), ended.Add(time.Hour), false)
	merged := run.state
	merged.Status = StatusSucceeded
	merged.StopClass, merged.Blocker, merged.PublishFailure = "", "", ""
	merged.PullRequest.Merged, merged.PullRequest.State = true, "MERGED"
	if err := run.runs.Save(merged); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	listed := run.publications(t, ended.Add(2*time.Hour))
	if len(listed) != 1 || listed[0].Publication.Message != line.Publication.Message || listed[0].Publication.Merged {
		t.Fatalf("publication entries = %+v, want the line as it was written", listed)
	}
}

// A publication stuck only because it has waited on the forge past the
// configured age is worked out from its run's record alone once that age has
// passed, and not before: a store given the age lists it from the record with
// no line, and one opened without the age lists it from the record wherever a
// line was already written for it. Either way it is listed once, and a
// decision on it is never shown as waiting.
func TestAPublicationStuckOnItsAgeIsListedFromItsRunRecord(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)
	key := func(run *publicationRun) string { return triage.PublicationKey(run.state.RunID, publishedNumber) }

	t.Run("from its record alone", func(t *testing.T) {
		t.Parallel()
		run := newPublishedRun(t, ended, waiting)
		run.name(t, ended.Add(time.Minute))
		if early := run.publicationsAged(t, ended.Add(publishedAge-time.Minute), publishedAge); len(early) != 0 {
			t.Fatalf("before the age the listing shows %+v, want nothing", early)
		}
		listed := run.publicationsAged(t, ended.Add(publishedAge+time.Minute), publishedAge)
		if len(listed) != 1 || listed[0].Key != key(run) || !listed[0].RecordedAt.Equal(ended) ||
			!listed[0].Publication.MergeQueued || listed[0].CountersProblem == "" {
			t.Fatalf("past the age the listing shows %+v, want the publication from the record, dated when the run ended", listed)
		}
	})

	t.Run("with an older line, by a store without the age", func(t *testing.T) {
		t.Parallel()
		run := newPublishedRun(t, ended, waiting)
		lined := ended.Add(publishedAge + time.Hour)
		line := run.line(t, key(run), lined, false)
		listed := run.publications(t, lined.Add(time.Hour))
		if len(listed) != 1 {
			t.Fatalf("publication entries = %+v, want the publication once", listed)
		}
		entry := listed[0]
		if !entry.RecordedAt.Equal(line.RecordedAt) || entry.Publication.State != "OPEN" || entry.Publication.Message == line.Publication.Message ||
			entry.Counters != line.Counters {
			t.Fatalf("entry = %+v, want the record's account with the line's date and counters", entry)
		}
	})

	t.Run("a decision on it is never shown as waiting", func(t *testing.T) {
		t.Parallel()
		run := newPublishedRun(t, ended, waiting)
		run.name(t, ended.Add(time.Minute))
		decided := ended.Add(publishedAge + time.Hour)
		if listed := run.publicationsAged(t, decided, publishedAge); len(listed) != 1 {
			t.Fatalf("publication entries = %+v, want the publication listed before it is decided", listed)
		}
		run.docket = run.docket.WithStuckMergeAge(publishedAge)
		run.decide(t, key(run), TriageDecisionRearm, decided)
		for _, now := range []time.Time{decided.Add(time.Minute), decided.Add(30 * 24 * time.Hour)} {
			listed := run.publicationsAged(t, now, publishedAge)
			if len(listed) != 1 || listed[0].Closed == nil || listed[0].Undecided(now) || listed[0].WaitStands(now) {
				t.Fatalf("at %s the listing shows %+v, want the publication decided and not waiting", now, listed)
			}
		}
	})
}
