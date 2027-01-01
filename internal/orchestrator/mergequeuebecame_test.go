package orchestrator

// What became of each change the merge queue sends back: the queue's own step
// records it in the same save as when it was given, status names whoever has
// the change from that record, and a harness stopped between giving the change
// and saving that answers the same at its next pass and gives the work once.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

// unsavedGiving is the queue's records with a process that stops, while stop is
// set, after a change was given and before that is saved.
type unsavedGiving struct {
	MergeQueueLandingRecords
	stop *bool
}

func (u unsavedGiving) RecordLanding(lease *runstate.Lease, key runstate.MergeQueueKey, landing runstate.MergeQueueLanding) error {
	if *u.stop && landing.Handback != nil && landing.Handback.GivenAt() != nil {
		return errStopped
	}
	return u.MergeQueueLandingRecords.RecordLanding(lease, key, landing)
}

// sentBack is one change the queue is about to send back.
type sentBack struct {
	queue   *runstate.MergeQueueStore
	key     runstate.MergeQueueKey
	entryID string
	// step runs the queue's own step for it, stopped before what became of the
	// change is saved where stop says so.
	step func(stop bool) error
	// given is everything written outside the queue's record of the entry when
	// the change was given: its run, its item and the entries of the queue.
	given func() string
}

func (s sentBack) landing(t *testing.T) runstate.MergeQueueLanding {
	t.Helper()
	landing, _, err := s.queue.Landing(s.key, s.entryID)
	if err != nil || landing.Handback == nil {
		t.Fatalf("landing = %#v, %v; want the change sent back", landing, err)
	}
	return landing
}

// status is what status says of the entry.
func (s sentBack) status(t *testing.T) string {
	t.Helper()
	standings, problem := readmodel.ReadMergeQueues(s.queue)
	if problem != "" {
		t.Fatalf("ReadMergeQueues() = %s", problem)
	}
	for _, standing := range standings {
		for _, entry := range standing.Entries {
			if entry.EntryID == s.entryID {
				return entry.Why
			}
		}
	}
	t.Fatalf("status does not list entry %s", s.entryID)
	return ""
}

// onPromotion is the fixture's entry, sent back through the run hand-back the
// product uses.
func onPromotion(t *testing.T, f *promotionFixture, runs StateStore, step func() error) sentBack {
	t.Helper()
	store := f.run.admittedRun.StateStore.(*runstate.Store)
	docket, err := runstate.NewDocketStore(stateRootOf(store.Root()), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	docketer := &Docketer{Docket: docket, ProductID: "yoyodyne", Runs: latestRun{f.run}, Decisions: store.Triage(), Reruns: store.Reruns()}
	f.promoter.Repair = MergeQueueRunHandback{Store: runs, Tracker: f.tracker, Docket: docketer}
	return sentBack{
		queue: f.queue, key: queueKey, entryID: f.entry.EntryID,
		step: func(stop bool) error {
			f.landings.fail = func(landing runstate.MergeQueueLanding) (bool, error) {
				if stop && landing.Handback != nil && landing.Handback.GivenAt() != nil {
					return false, errStopped
				}
				return true, nil
			}
			return step()
		},
		given: func() string {
			lines, err := docket.Lines()
			if err != nil {
				t.Fatal(err)
			}
			return fmt.Sprintf("%d run saves, %d items blocked or noted, notes %q, %d lines on the list", f.run.saveCount(), len(f.tracker.NoteRecords), f.tracker.Item.Notes, len(lines))
		},
	}
}

func recovering(f *promotionFixture) func() error {
	return func() error { _, err := f.recover(); return err }
}

// onDriver is an entry of a harness-authored run, sent back by a pass of the
// product's driver.
func onDriver(t *testing.T, runs *runstate.Store, queue *runstate.MergeQueueStore, state runstate.State, notes func() string, driver func() MergeQueueDriver) sentBack {
	return sentBack{
		queue: queue, key: state.MergeQueue.Key(), entryID: state.MergeQueue.EntryID,
		step: func(stop bool) error {
			made := driver()
			made.Promoter.Queue = unsavedGiving{MergeQueueLandingRecords: queue, stop: &stop}
			queuePass(t, made, state.MergeQueue.Key())
			return nil
		},
		given: func() string {
			saved := runByID(t, runs, state.RunID)
			return fmt.Sprintf("run %s ended %s, notes %q", saved.Status, saved.CompletedAt, notes())
		},
	}
}

func refuseReviews(provider *orchestratortest.Backend) {
	approve := provider.Respond
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		result, err := approve(request)
		if request.Role == domain.RoleReviewer {
			result.FinalText = repairVerdict
		}
		return result, err
	}
}

func onReturned(r *returnedRun) sentBack {
	return sentBack{
		queue: r.queue, key: r.entry.Key(), entryID: r.entry.EntryID,
		step: func(stop bool) error {
			r.promoter.Queue = unsavedGiving{MergeQueueLandingRecords: r.queue, stop: &stop}
			r.promoter.Repair = r.handback()
			if landing, _, err := r.queue.Landing(r.entry.Key(), r.entry.EntryID); err != nil {
				return err
			} else if landing.Handback != nil {
				_, err := r.promoter.Recover(context.Background(), r.entry.Key())
				return err
			}
			_, err := r.promoter.handBackConflicts(context.Background(), r.entry.Key(), &MergeQueueMergeTests{})
			return err
		},
		given: func() string {
			state := r.state()
			entries, err := r.queue.Entries(r.entry.Key())
			if err != nil {
				r.t.Fatal(err)
			}
			return fmt.Sprintf("run %s, attempts %d, notes %q, %d entries", state.Status, state.RepairAttempts, r.tracker.Record().Notes, len(entries))
		},
	}
}

func TestStatusNamesWhoHasEachChangeTheQueueSentBackAndAStopChangesNothing(t *testing.T) {
	t.Parallel()

	const manager = "given to the development manager at "
	toManager := runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackToDevelopmentManager}
	byHarness := runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackTakenUpByHarness}
	// failed is a developer's change whose candidate failed a check, with its
	// run as a developer's run stands in the queue.
	failed := func(t *testing.T, spent int) *promotionFixture {
		f, _ := failingFixture(t, 2, spent)
		f.passedDeveloperRun()
		return f
	}
	cases := map[string]struct {
		make func(t *testing.T) sentBack
		want runstate.MergeQueueHandbackBecame
		says string
	}{
		"a failure no single change answers for": {want: toManager, says: manager, make: func(t *testing.T) sentBack {
			f := failed(t, 1)
			sent := onPromotion(t, f, validatingRun{recordingRun: f.run}, recovering(f))
			q, release, err := f.promoter.lockedEntry(context.Background(), queueKey, f.entry.EntryID, "the test records the queue's decision")
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			generations := f.generations()
			q.landing.Handback = q.decide(MergeQueueFailure{Class: runstate.MergeQueueCandidateDefect, Generation: generations[len(generations)-1], Reason: "a check failed on the changes together"})
			if err := q.save(); err != nil {
				t.Fatal(err)
			}
			return sent
		}},
		"a run that lacks what a repair needs": {want: toManager, says: manager, make: func(t *testing.T) sentBack {
			f := failed(t, 1)
			f.run.admittedRun.state.ProviderSessionID = ""
			return onPromotion(t, f, validatingRun{recordingRun: f.run}, recovering(f))
		}},
		"set aside by the development manager": {want: toManager, says: manager, make: func(t *testing.T) sentBack {
			f := newPromotionFixture(t, landLocally)
			f.passedDeveloperRun()
			first := true
			return onPromotion(t, f, validatingRun{recordingRun: f.run}, func() error {
				if first {
					first = false
					_, err := f.release(MergeQueueRelease{EntryID: f.entry.EntryID, SetAside: true, Reason: "its record refuses the landing"})
					return err
				}
				_, err := f.recover()
				return err
			})
		}},
		"withdrawn a second time": {want: toManager, says: manager, make: func(t *testing.T) sentBack {
			f, _, _ := queuedMergeFixture(t)
			f.promoter.Repair = &recordingRepair{}
			f.withdrawAndPass(f.entry.EntryID, "the forge held its merge")
			f.admitAgain(f.entry.ApprovedHead)
			f.passedDeveloperRun()
			sent := onPromotion(t, f, validatingRun{recordingRun: f.run}, recovering(f))
			if withdrawn, err := f.promoter.Withdraw(context.Background(), queueKey, f.entry.EntryID, "the forge held its merge"); err != nil || !withdrawn.Withdrawn {
				t.Fatalf("Withdraw() = %#v, %v; want the merge withdrawn", withdrawn, err)
			}
			return sent
		}},
		"a run whose record refuses the write": {want: toManager, says: manager, make: func(t *testing.T) sentBack {
			f := failed(t, 1)
			return onPromotion(t, f, validatingRun{recordingRun: f.run, refuseAll: true}, recovering(f))
		}},
		"stopped for a decision with repair attempts left": {want: toManager, says: "sent back; " + manager, make: func(t *testing.T) sentBack {
			f := failed(t, 1)
			return onPromotion(t, f, validatingRun{recordingRun: f.run}, recovering(f))
		}},
		"stopped for a decision with none left": {want: toManager, says: "sent back with its repair attempts used up; " + manager, make: func(t *testing.T) sentBack {
			f := failed(t, 2)
			return onPromotion(t, f, validatingRun{recordingRun: f.run}, recovering(f))
		}},
		"a change whose work item is closed": {
			want: runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackItemClosed}, says: "given to nobody, because its work item was already closed",
			make: func(t *testing.T) sentBack {
				f := failed(t, 1)
				f.tracker.Item.Status = "closed"
				return onPromotion(t, f, validatingRun{recordingRun: f.run}, recovering(f))
			}},
		"one the harness resumes from its kept commit": {want: byHarness, says: "taken up again by the harness at ", make: func(t *testing.T) sentBack {
			f, _, _ := queuedMergeFixture(t)
			kept := waitingOnQueueState()
			kept.RunID, kept.WorkItemID, kept.HarnessCommit = f.entry.RunID, f.entry.WorkItemID, f.entry.ApprovedHead
			kept.MergeQueue.EntryID, kept.MergeQueue.ApprovedHead = f.entry.EntryID, f.entry.ApprovedHead
			f.run.admittedRun.state = kept
			sent := onPromotion(t, f, validatingRun{recordingRun: f.run}, recovering(f))
			if withdrawn, err := f.promoter.Withdraw(context.Background(), queueKey, f.entry.EntryID, "the forge held its merge"); err != nil || !withdrawn.Withdrawn {
				t.Fatalf("Withdraw() = %#v, %v; want the merge withdrawn", withdrawn, err)
			}
			return sent
		}},
		"brought up to date by its developer": {
			want: runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackToDeveloper}, says: "given to the developer at ",
			make: func(t *testing.T) sentBack { return onReturned(newReturnedRun(t)) },
		},
		"one that merges again": {
			want: runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackBackInQueue}, says: "put back in the queue at ",
			make: func(t *testing.T) sentBack {
				r := newReturnedRun(t)
				occupySlot(t, r.runs, "yoyodyne-holder", 1)
				r.look()
				runPipelineGit(t, r.repository, "rm", "feature.txt")
				runPipelineGit(t, r.repository, "commit", "-m", "the target's feature.txt removed")
				return onReturned(r)
			},
		},
		"a document that was refused": {
			want: runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackToDocumentOwner, Owner: domain.RoleArchitect}, says: "given to the " + domain.RoleArchitect.Title() + ", who owns the document, at ",
			make: func(t *testing.T) sentBack {
				repository, provider, pipeline, runs, queue, driver := queuedDocuments(t)
				state := landDesign(t, pipeline, provider, runs)
				refuseReviews(provider)
				moveTarget(t, repository, "landed-meanwhile.txt")
				return onDriver(t, runs, queue, state, func() string { return "" }, driver)
			},
		},
		"a file from outside the repository, which the harness makes again": {want: byHarness, says: "taken up again by the harness at ", make: func(t *testing.T) sentBack {
			repository, tracker, provider, pipeline, store, _, queue, driver := queuedOutsideFile(t)
			// The item the record is for is the one this tracker keeps notes on.
			tracker.Item.ID = pinnedFor
			landing, _, _ := pipeline.NextOutsideFile(context.Background())
			if _, err := pipeline.BringInOutsideFile(context.Background(), landing); err != nil {
				t.Fatal(err)
			}
			refuseReviews(provider)
			moveTarget(t, repository, "landed-meanwhile.txt")
			return onDriver(t, store, queue, runByID(t, store, landing.RunID()), func() string { return tracker.Notes }, driver)
		}},
		"the weekly headers, no longer merging": {want: byHarness, says: "taken up again by the harness at ", make: func(t *testing.T) sentBack {
			w := queuedWeeklyHeaders(t)
			first := w.admitFirst(t)
			w.revise(t)
			return onDriver(t, w.runs, w.queue, first, func() string { return "" }, w.driver)
		}},
		"the weekly headers, sent back for anything else": {want: toManager, says: manager, make: func(t *testing.T) sentBack {
			w := queuedWeeklyHeaders(t)
			first := w.admitFirst(t)
			moveTarget(t, w.repository, "landed-meanwhile.txt")
			return onDriver(t, w.runs, w.queue, first, func() string { return "" }, func() MergeQueueDriver {
				return driverWithChecks(w.driver, []string{"! grep -q " + w.checked + " docs/designs/queue.md"})
			})
		}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sent := test.make(t)
			if err := sent.step(true); err != nil && !errors.Is(err, errStopped) {
				t.Fatalf("the step stopped before it was saved = %v", err)
			}
			if handback := sent.landing(t).Handback; handback.GivenAt() != nil || handback.Became != nil {
				t.Fatalf("handback = %#v, want nothing saved of who was given it", handback)
			}
			if status := sent.status(t); !strings.Contains(status, "not given to anybody yet") || strings.Contains(status, "given to the") {
				t.Fatalf("status = %q, want it given to nobody until the step has finished", status)
			}
			given := sent.given()
			if err := sent.step(false); err != nil {
				t.Fatalf("the next pass = %v", err)
			}
			handback := sent.landing(t).Handback
			if handback.Became == nil || *handback.Became != test.want || handback.GivenAt() == nil {
				t.Fatalf("became = %#v, given %v; want %#v", handback.Became, handback.GivenAt(), test.want)
			}
			// Who status says was given the change.
			took := crossing.NamedIn(sent.status(t), "given to the ")
			switch handback.Became.Answer {
			case runstate.HandbackToDevelopmentManager:
				crossing.Crossed(t, handoffs.QueueSendsToManager, landingGives, took)
			case runstate.HandbackToDeveloper:
				crossing.Crossed(t, handoffs.QueueSendsToDeveloper, landingGives, took)
			case runstate.HandbackToDocumentOwner:
				crossing.Crossed(t, handoffs.QueueSendsToOwner, landingGives, took, handback.Became.Owner)
			}
			if after := sent.given(); after != given {
				t.Fatalf("the next pass gave the work again:\n%s\nafter\n%s", after, given)
			}
			if status := sent.status(t); !strings.Contains(status, test.says) || strings.Contains(status, "next move") {
				t.Fatalf("status = %q, want it to say %q", status, test.says)
			}
			// With no stop the answer is the same.
			whole := test.make(t)
			if err := whole.step(false); err != nil {
				t.Fatalf("the step = %v", err)
			}
			if became := whole.landing(t).Handback.Became; became == nil || *became != test.want {
				t.Fatalf("became with no stop = %#v, want %#v", became, test.want)
			}
		})
	}
}

// The attempt to bring a change up to date can finish, and its change join the
// queue again, before the queue writes down that the developer was given it.
func TestAnAttemptThatFinishedBeforeItWasRecordedIsStillTheDevelopers(t *testing.T) {
	t.Parallel()

	r := newReturnedRun(t)
	sent := onReturned(r)
	if err := sent.step(true); err != nil || sent.landing(t).Handback.GivenAt() != nil {
		t.Fatalf("the step = %v, want it stopped before it was saved", err)
	}
	state := r.state()
	completed := time.Now().UTC()
	state.Status, state.CompletedAt, state.ReplayConflict = runstate.StatusCancelled, &completed, nil
	if err := r.runs.Save(state); err != nil {
		t.Fatal(err)
	}
	if err := sent.step(false); err != nil {
		t.Fatal(err)
	}
	if became := sent.landing(t).Handback.Became; became == nil || became.Answer != runstate.HandbackToDeveloper {
		t.Fatalf("became = %#v, want the developer's", became)
	}
	if after := r.state(); after.Status != runstate.StatusCancelled {
		t.Fatalf("run = %s, want the finished attempt not started again", after.Status)
	}
}
