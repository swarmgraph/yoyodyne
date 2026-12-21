package orchestrator

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/readiness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// Four kinds of entry are not stops of a run, so the listing has no run record
// to work them out from, and each goes on being written to docket.jsonl as it
// happens, with its decision or wait written to docket-closed.jsonl
// (docs/designs/stopped-runs-list.md): a dispatch declined as not ready, an
// attempt that never became a run, the Lead Product Manager's decision about a
// run in progress, and a merge queue run set aside.
func TestTheFourKindsThatKeepTheirLinesAreWrittenToTheDocketLogs(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		class  triage.Class
		record func(*testing.T, *storeDocket) (bool, error)
	}{
		{
			name:  "a dispatch declined as not ready",
			class: triage.ClassUnreadyItem,
			record: func(t *testing.T, docket *storeDocket) (bool, error) {
				docketer := docketerDeciding(nil, docket, &recordedDecisions{}, &recordedDecisions{})
				docketer.ProductID = "yoyodyne"
				return docketer.RecordUnreadyItem(beads.WorkItem{ID: "yoyodyne-ifd.100.1", Title: "Commit and publish an approved artifact write"},
					[]readiness.Unmet{{
						Kind:     readiness.KindForbiddenByRuling,
						Missing:  `it says of itself: "Blocked until the architect's answer exists"`,
						Evidence: "the sentence is in the item's own statement",
						Decides:  "the product manager, or the development manager who records the dependency",
					}})
			},
		},
		{
			name:  "an attempt that never became a run",
			class: triage.ClassUnstartedAttempt,
			record: func(t *testing.T, docket *storeDocket) (bool, error) {
				docketer := docketerDeciding(nil, docket, &recordedDecisions{}, &recordedDecisions{})
				docketer.ProductID = "yoyodyne"
				return docketer.RecordUnstartedAttempt(refusedAttempt("yoyodyne-ifd.501"))
			},
		},
		{
			name:  "the Lead Product Manager's decision about a run in progress",
			class: triage.ClassProductDecision,
			record: func(t *testing.T, docket *storeDocket) (bool, error) {
				running := inFlightState()
				docket.Record(running)
				return ProductDecisionDocketer{Docket: docket, Clock: docketClock{}}.RecordProductDecision(running, supersession())
			},
		},
		{
			name:  "a merge queue run set aside",
			class: triage.ClassStoppedRun,
			record: func(t *testing.T, docket *storeDocket) (bool, error) {
				admitted := queuedState()
				queued := runstate.MergeQueueEntry{
					EntryID: admitted.MergeQueue.EntryID, Order: admitted.MergeQueue.Order, TargetBranch: "main",
					RunID: admitted.RunID, WorkItemID: admitted.WorkItemID, ApprovedHead: admitted.MergeQueue.ApprovedHead,
				}
				setAt := docketedNow
				handback := runstate.MergeQueueHandback{
					SetAside: "its run's record refuses every hand-back", SetAsideAt: &setAt,
					SetAsideBy: "the development manager in conversation chat-set-aside", ApprovedHead: queued.ApprovedHead,
				}
				return docketerOver([]runstate.State{admitted}, docket).RecordSetAsideRun(admitted, queued, handback)
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			docket := newStoreDocket(t)
			if created, err := test.record(t, docket); err != nil || !created {
				t.Fatalf("recording it = %t, %v; want its line written", created, err)
			}
			var lines []triage.Entry
			for _, line := range docketLogLines(t, docket.Store().Path()) {
				var entry triage.Entry
				if err := json.Unmarshal(line, &entry); err != nil {
					t.Fatalf("decode a docket.jsonl line: %v", err)
				}
				lines = append(lines, entry)
			}
			if len(lines) != 1 || lines[0].Class != test.class {
				t.Fatalf("docket.jsonl = %#v, want the one %s line", lines, test.class)
			}
			key := lines[0].Key
			if test.class == triage.ClassStoppedRun && lines[0].SetAside == nil {
				t.Fatalf("docket.jsonl line = %#v, want it marked as a set-aside", lines[0])
			}

			// A decision about it, and then a wait in its place, are each a line of
			// the decision log naming its key.
			decided := docketedNow.Add(time.Minute)
			docket.Settle(key, runstate.TriageDecisionEscalate, decided)
			docket.WaitOn(key, decided.Add(time.Minute), decided.Add(time.Hour))
			var closures []triage.Closure
			for _, line := range docketLogLines(t, docket.Store().ClosurePath()) {
				var closure triage.Closure
				if err := json.Unmarshal(line, &closure); err != nil {
					t.Fatalf("decode a docket-closed.jsonl line: %v", err)
				}
				closures = append(closures, closure)
			}
			if len(closures) != 2 || closures[0].Key != key || closures[0].Decision != runstate.TriageDecisionEscalate ||
				closures[1].Key != key || closures[1].Decision != "wait" || !closures[1].RevisitAfter.Equal(decided.Add(time.Hour)) {
				t.Fatalf("docket-closed.jsonl = %#v, want the decision and then the wait, each keyed %s", closures, key)
			}
			if listed, found := docket.Entry(key); !found || listed.Closed == nil || listed.Closed.Decision != "wait" {
				t.Fatalf("listed entry = %#v (found %t), want it listed with the wait standing over it", listed, found)
			}
		})
	}
}

// queuedState is a run whose approved change waits in the merge queue: it
// succeeded, with no blocker and no stop of its own.
func queuedState() runstate.State {
	state := publishedState(time.Hour)
	state.PullRequest = nil
	state.MergeQueue = &runstate.MergeQueueAdmissionRecord{
		EntryID: "mqe-" + strings.Repeat("a", 32), Order: 7, TargetBranch: "main", Repository: "/repo",
		Mode: runstate.MergeQueueHarness, ApprovedHead: strings.Repeat("d", 40), AdmittedAt: *state.CompletedAt,
	}
	return state
}

// docketLogLines is every line of one of the docket's two logs, as written.
func docketLogLines(t *testing.T, path string) [][]byte {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer file.Close()
	var lines [][]byte
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 8*1024), 256<<10)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			lines = append(lines, []byte(line))
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return lines
}
