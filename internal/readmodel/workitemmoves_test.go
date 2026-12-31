package readmodel

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestEveryMoveIsListedOnceWithItsWords(t *testing.T) {
	t.Parallel()
	seen := map[WorkItemMoveKey]bool{}
	for _, move := range WorkItemMoves() {
		if seen[move.Key] {
			t.Errorf("%s is listed twice", move.Key)
		}
		seen[move.Key] = true
		if move.From == "" || move.To == "" || !strings.HasSuffix(move.Says, ".") {
			t.Errorf("%s has not all its words: %+v", move.Key, move)
		}
		for _, place := range append(slices.Clone(move.from), move.to...) {
			if place.name() == string(place.State) {
				t.Errorf("%s has an end the list of states does not have: %+v", move.Key, place)
			}
		}
	}
}

// A new way for a run to end, decision on a stop, landing outcome, hand-back or
// kind of hold fails here until workItemLeads says which state or move it leads
// to, and that state or move is in the list.
func TestEveryKindThatMovesAnItemSaysWhereItLeads(t *testing.T) {
	t.Parallel()
	details, moves := map[WorkItemDetailKey]bool{}, map[WorkItemMoveKey]bool{}
	for _, state := range WorkItemStates() {
		for _, detail := range state.Details {
			details[detail.Key] = true
		}
	}
	for _, move := range WorkItemMoves() {
		moves[move.Key] = true
	}
	check := func(what string, kinds []string, leads map[string]itemLead) {
		for _, kind := range kinds {
			if _, told := leads[kind]; !told {
				t.Errorf("%s %q does not say which state or move it leads to; add it to workItemLeads", what, kind)
			}
		}
		for kind, lead := range leads {
			if !slices.Contains(kinds, kind) {
				t.Errorf("workItemLeads has the %s %q, which the code no longer has", what, kind)
			}
			if len(lead.details)+len(lead.moves) == 0 {
				t.Errorf("%s %q leads nowhere", what, kind)
			}
			for _, detail := range lead.details {
				if !details[detail] {
					t.Errorf("%s %q leads to %q, which is not in the list of states", what, kind, detail)
				}
			}
			for _, move := range lead.moves {
				if !moves[move] {
					t.Errorf("%s %q makes the move %q, which is not in the list of moves", what, kind, move)
				}
			}
		}
	}
	check("phase", plain(runstate.Phases()), plainKeys(workItemLeads.phases))
	check("way to stop", plain(runstate.StopClasses()), plainKeys(workItemLeads.stops))
	check("decision", runstate.TriageDecisionVocabulary(), workItemLeads.decisions)
	check("landing outcome", runstate.LandingOutcomes(), workItemLeads.landings)
	check("hand-back", plain(runstate.MergeQueueContinuations()), plainKeys(workItemLeads.handBacks))
	check("kind of hold", plain(backlog.HoldKinds()), plainKeys(workItemLeads.holds))
	check("reason to pass over", plain(runstate.PassedOverClasses()), plainKeys(workItemLeads.passedOver))
}

func plain[K ~string](kinds []K) []string {
	said := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		said = append(said, string(kind))
	}
	return said
}

func plainKeys[K ~string](leads map[K]itemLead) map[string]itemLead {
	said := map[string]itemLead{}
	for kind, lead := range leads {
		said[string(kind)] = lead
	}
	return said
}

// The lists the test above reads hold every constant of their kind, so one added
// to the code and not to its list is found too.
func TestTheListsOfKindsHoldEveryConstant(t *testing.T) {
	t.Parallel()
	inRunstate, inBacklog := constantsIn(t, "../runstate"), constantsIn(t, "../backlog")
	for _, kind := range []struct {
		name      string
		constants map[string]string
		is        func(name, typed string) bool
		listed    []string
	}{
		{"Phase", inRunstate, typedAs("Phase"), plain(runstate.Phases())},
		{"StopClass", inRunstate, typedAs("StopClass"), plain(runstate.StopClasses())},
		{"EnvironmentalCause", inRunstate, typedAs("EnvironmentalCause"), plain(runstate.EnvironmentalCauses())},
		{"MergeQueueContinuation", inRunstate, typedAs("MergeQueueContinuation"), plain(runstate.MergeQueueContinuations())},
		{"PassedOverClass", inRunstate, typedAs("PassedOverClass"), plain(runstate.PassedOverClasses())},
		{"HoldKind", inBacklog, typedAs("HoldKind"), plain(backlog.HoldKinds())},
		{"triage decision", inRunstate, namedAs(`^TriageDecision[A-Z]`), runstate.TriageDecisionVocabulary()},
		{"landing outcome", inRunstate, namedAs(`^Landing[A-Z]`), runstate.LandingOutcomes()},
	} {
		found := 0
		for _, name := range slices.Sorted(maps.Keys(kind.constants)) {
			typed, value, _ := strings.Cut(kind.constants[name], " ")
			if !kind.is(name, typed) {
				continue
			}
			found++
			if !slices.Contains(kind.listed, value) {
				t.Errorf("%s %s (%q) is not in the list of its kind", kind.name, name, value)
			}
		}
		if found < 3 {
			t.Errorf("only %d constants of the kind %s were found, so this test no longer reads them", found, kind.name)
		}
	}
}

func typedAs(want string) func(string, string) bool {
	return func(_, typed string) bool { return typed == want }
}

func namedAs(pattern string) func(string, string) bool {
	matches := regexp.MustCompile(pattern)
	return func(name, typed string) bool { return typed == "" && matches.MatchString(name) }
}

// constantsIn is each exported string constant of a package, as "type value". One
// not exported is an earlier spelling the package reads as a listed kind.
func constantsIn(t *testing.T, directory string) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(directory, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	constants := map[string]string{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range file.Decls {
			group, ok := declaration.(*ast.GenDecl)
			if !ok || group.Tok != token.CONST {
				continue
			}
			for _, spec := range group.Specs {
				one := spec.(*ast.ValueSpec)
				typed := ""
				if named, ok := one.Type.(*ast.Ident); ok {
					typed = named.Name
				}
				for index, value := range one.Values {
					if literal, ok := value.(*ast.BasicLit); ok && literal.Kind == token.STRING && one.Names[index].IsExported() {
						if said, err := strconv.Unquote(literal.Value); err == nil {
							constants[one.Names[index].Name] = typed + " " + said
						}
					}
				}
			}
		}
	}
	return constants
}

// keptAt is what a pass kept an hour before these tests' reading.
func keptAt(items ...runstate.WorkItemStateWas) runstate.WorkItemStatesRead {
	return runstate.WorkItemStatesRead{ReadAt: moment.Add(-time.Hour), Items: items}
}

func was(id string, state WorkItemStateKey, detail WorkItemDetailKey) runstate.WorkItemStateWas {
	return runstate.WorkItemStateWas{ID: id, State: string(state), Detail: string(detail)}
}

func unlistedIn(t *testing.T, sources Sources, before runstate.WorkItemStatesRead) []UnlistedMove {
	t.Helper()
	list, _ := placedRows(t, sources)
	unlisted, err := UnlistedMoves(before, *list, sources.Runs.(runOutlines))
	if err != nil {
		t.Fatal(err)
	}
	return unlisted
}

// Parking an item marked as taken by hand moves it to held back, and unparking
// it moves it back, and neither is reported.
func TestAnItemTakenByHandIsParkedAndReleasedByListedMoves(t *testing.T) {
	t.Parallel()
	item := beads.WorkItem{ID: "a", Title: "A", CreatedAt: moment.Add(-48 * time.Hour)}
	parked := item
	parked.Parking, parked.ParkedAt = domain.WorkItemParking("until the new year"), moment.Add(-30*time.Minute)
	before := keptAt(was("a", WorkItemWorkedOn, DetailByHand))
	for _, reading := range []struct {
		item   beads.WorkItem
		state  WorkItemStateKey
		detail WorkItemDetailKey
	}{{parked, WorkItemHeldBack, DetailParked}, {item, WorkItemWorkedOn, DetailByHand}} {
		sources := placingSources(map[string][]beads.WorkItem{"in_progress": {reading.item}})
		list, rows := placedRows(t, sources)
		if row := rows["a"]; row.State != reading.state || row.Detail != reading.detail {
			t.Fatalf("the item is %s/%s, want %s/%s", row.State, row.Detail, reading.state, reading.detail)
		}
		if unlisted := unlistedIn(t, sources, before); len(unlisted) != 0 {
			t.Errorf("going to %s is reported: %+v", reading.state, unlisted)
		}
		before = keptAt(list.StatesRead()...)
	}
}

// What an item passed through between two readings is read from its runs'
// records, so several listed moves in a row are not taken for one unlisted one.
func TestAnItemThatPassedThroughListedStatesIsNotReported(t *testing.T) {
	t.Parallel()
	began, ended := moment.Add(-50*time.Minute), moment.Add(-10*time.Minute)
	stopped := placedRun(1, "a", runstate.StatusFailed, runstate.PhaseChecking)
	stopped.StartedAt, stopped.CompletedAt = began, &ended
	queued := approvedRun(placedRun(2, "a", runstate.StatusSucceeded, runstate.PhaseIntegrating))
	queued.StartedAt = began
	queued.MergeQueue = &runstate.MergeQueueAdmissionRecord{EntryID: "mqe-1", AdmittedAt: ended}
	again := placedRun(3, "a", runstate.StatusRunning, runstate.PhaseDeveloping)
	again.StartedAt = moment.Add(-5 * time.Minute)

	for name, test := range map[string]struct {
		status string
		runs   []runstate.State
		want   WorkItemStateKey
	}{
		"ready, worked on, stopped":                  {"blocked", []runstate.State{stopped}, WorkItemStopped},
		"ready, worked on, approved":                 {"in_progress", []runstate.State{queued}, WorkItemApproved},
		"ready, worked on, stopped, worked on again": {"in_progress", []runstate.State{stopped, again}, WorkItemWorkedOn},
	} {
		sources := placingSources(map[string][]beads.WorkItem{test.status: {{ID: "a", Title: "A", CreatedAt: moment.Add(-48 * time.Hour)}}}, test.runs...)
		if _, rows := placedRows(t, sources); rows["a"].State != test.want {
			t.Errorf("%s: the item is %s, want %s", name, rows["a"].State, test.want)
		}
		if unlisted := unlistedIn(t, sources, keptAt(was("a", WorkItemReady, DetailNoSlot))); len(unlisted) != 0 {
			t.Errorf("%s: reported %+v", name, unlisted)
		}
	}

	// The same end with no run to say how it got there is a move not listed.
	list := WorkItemList{ObservedAt: moment, Items: []WorkItemRow{{ID: "a", Title: "A", State: WorkItemApproved, Detail: DetailLanding}}}
	unlisted, err := UnlistedMoves(keptAt(was("a", WorkItemReady, DetailNoSlot)), list, placingSources(nil).Runs.(runOutlines))
	if err != nil || len(unlisted) != 1 {
		t.Fatalf("unlisted = %+v, %v, want the one move", unlisted, err)
	}
	if got := unlisted[0]; got.Pair != "ready-to-approved" || got.From != "ready (2)" || got.To != "approved (5)" || got.Item != "a" || !got.At.Equal(moment) {
		t.Errorf("the move = %+v", got)
	}
}

// An item opened again while its stopped run or its approved change still holds
// it is stopped or approved at once.
func TestAnItemOpenedAgainMayStillBeHeldByItsRun(t *testing.T) {
	t.Parallel()
	queued := approvedRun(placedRun(2, "b", runstate.StatusSucceeded, runstate.PhaseIntegrating))
	queued.MergeQueue = &runstate.MergeQueueAdmissionRecord{EntryID: "mqe-1", AdmittedAt: moment.Add(-2 * time.Hour)}
	old := moment.Add(-48 * time.Hour)
	sources := placingSources(map[string][]beads.WorkItem{"blocked": {{ID: "a", Title: "A", CreatedAt: old}}, "in_progress": {{ID: "b", Title: "B", CreatedAt: old}}},
		placedRun(1, "a", runstate.StatusFailed, runstate.PhaseChecking), queued)
	_, rows := placedRows(t, sources)
	if rows["a"].State != WorkItemStopped || rows["b"].State != WorkItemApproved {
		t.Fatalf("opened again, the items are %s and %s", rows["a"].State, rows["b"].State)
	}
	// Neither was among the unfinished items an hour ago, so both were closed.
	if unlisted := unlistedIn(t, sources, keptAt()); len(unlisted) != 0 {
		t.Errorf("reported %+v", unlisted)
	}
}

// Going into and out of cannot be read is listed, and an item whose run cannot
// be read has no known way, so nothing is said of it.
func TestAnItemThatCannotBeReadIsNotReported(t *testing.T) {
	t.Parallel()
	run := placedRun(1, "a", runstate.StatusFailed, runstate.PhaseChecking)
	sources := placingSources(map[string][]beads.WorkItem{"blocked": {{ID: "a", Title: "A"}}}, run)
	if unlisted := unlistedIn(t, sources, keptAt(was("a", WorkItemHeldBack, DetailUnreadable))); len(unlisted) != 0 {
		t.Errorf("read again, reported %+v", unlisted)
	}
	sources.Runs.(*outlinedRuns).unreadable = map[string]string{run.RunID: "unexpected EOF"}
	list := ReadStanding(context.Background(), sources).WorkItems
	if len(list.Items) != 1 || list.Items[0].Detail != DetailUnreadable {
		t.Fatalf("the item is %+v", list.Items)
	}
	if unlisted := unlistedIn(t, sources, keptAt(was("a", WorkItemStopped, DetailNeedsDecision))); len(unlisted) != 0 {
		t.Errorf("reported %+v", unlisted)
	}
}
