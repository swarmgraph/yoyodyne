package epicprogress

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
)

const (
	lead    = domain.RoleProductManager
	manager = domain.RoleDevelopmentManager
	why     = "the epic's work needs it"
)

// bench is one open epic with pieces of each kind, and a role deciding them.
type bench struct {
	t      *testing.T
	root   string
	naming Naming
	store  *Store
	items  []beads.WorkItem
	landed string
	turn   int
}

func newBench(t *testing.T) *bench {
	t.Helper()
	root, a, _ := twoNamed(t)
	return &bench{t: t, root: root, naming: a, store: storeAt(t, root)}
}

func itemOf(id string) beads.WorkItem {
	return beads.WorkItem{ID: id, Title: "The " + id + " page", Description: "text of " + id, Status: "open", CreatedAt: namedAt.Add(time.Minute), Notes: "split from " + memberA}
}

// judged records a piece and, where answer is set, what a reviewer judged of it.
func (b *bench) judged(piece Piece, answer Answer) {
	b.t.Helper()
	item := piece.WorkItemID
	piece.Judgment, piece.Digest, piece.At, piece.WithSource = "judge-"+item, TextDigest(itemOf(item)), namedAt, true
	must(b.t, b.store.change(b.naming, func(entry *Entry) error { entry.Pieces = append(entry.Pieces, piece); return nil }))
	if answer != "" {
		must(b.t, b.store.Judged(b.naming, item, Outcome{Answer: answer, Why: "a reviewer's reason", Session: "session-1"}))
	}
}

func (b *bench) decide(role domain.AgentRole, in bool, item beads.WorkItem) (Settled, error) {
	b.turn++
	return b.store.DecidePiece(Decision{Item: item, Role: role, In: in, Why: why, Session: "conversation chat-1, turn " + string(rune('0'+b.turn)),
		SplitFrom: func(notes string) (string, bool) { return strings.CutPrefix(notes, "split from ") },
		Items:     func() ([]beads.WorkItem, error) { return append(b.items, item), nil },
		Landed:    func() (string, error) { return b.landed, nil }})
}

func (b *bench) decided(role domain.AgentRole, in bool, item string) Settled {
	b.t.Helper()
	settled, err := b.decide(role, in, itemOf(item))
	must(b.t, err)
	return settled
}

// refused wants a refusal naming the piece by title and identifier that changes
// nothing in the record.
func (b *bench) refused(role domain.AgentRole, in bool, item beads.WorkItem, says string) {
	b.t.Helper()
	before, _ := os.ReadFile(pathOf(b.root, progressName))
	_, err := b.decide(role, in, item)
	wantError(b.t, err, says)
	wantError(b.t, err, item.Title+" ("+item.ID+")")
	if after, _ := os.ReadFile(pathOf(b.root, progressName)); string(after) != string(before) {
		b.t.Errorf("the refusal %v changed the record", err)
	}
}

func (b *bench) inEpic(item string) bool { return len(view(b.t, b.root).Holders(item)) == 1 }

// One piece of each of the five acts: a split, a correction a check owes, one a
// comment owes, a finding, and a build piece.
func (b *bench) oneOfEach() (hers, leads []string) {
	b.t.Helper()
	at := namedAt.Add(time.Hour)
	must(b.t, b.store.change(b.naming, func(entry *Entry) error {
		entry.Checks = []Check{{ID: "check-1", Commit: "abc", Found: FoundNotMet, At: at, Owed: &Correction{Missing: "a page", At: at, Piece: "yoyodyne-checked"}}}
		entry.Comments = []Comment{{ID: "c-1", Became: "owed", At: at, Member: memberA, PullRequest: 7, Owed: &Correction{Missing: "a word", At: at, Piece: "yoyodyne-commented"}}}
		return nil
	}))
	report := "report-0123456789abcdef0123456789abcdef"
	b.judged(Piece{WorkItemID: "yoyodyne-found", From: FromFinding(report), Finding: report}, "")
	b.judged(Piece{WorkItemID: "yoyodyne-built", From: memberA, Build: &BuildPiece{Member: memberA, Document: "design-1", Path: "docs/designs/one.md", Name: "1", Commit: strings.Repeat("a", 40)}}, "")
	return []string{"yoyodyne-split", "yoyodyne-checked", "yoyodyne-commented"}, []string{"yoyodyne-found", "yoyodyne-built"}
}

func TestEachRoleDecidesThePiecesThatAreItsOwn(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	hers, leads := b.oneOfEach()
	for _, role := range domain.Roles() {
		if role != lead && role != manager {
			b.refused(role, true, itemOf("yoyodyne-split"), "only the Lead Product Manager and the development manager decide")
		}
	}
	for _, item := range leads {
		b.refused(manager, true, itemOf(item), "only the Lead Product Manager decides whether it is in epic")
		b.refused(manager, false, itemOf(item), "only the Lead Product Manager decides whether it is in epic")
	}
	for _, item := range hers {
		if b.decided(manager, true, item); !b.inEpic(item) {
			t.Errorf("%s is not in the epic after the development manager let it in", item)
		}
		if b.decided(manager, false, item); b.inEpic(item) {
			t.Errorf("%s is in the epic after the development manager stopped it", item)
		}
	}
	for _, item := range append(hers, leads...) {
		if b.decided(lead, true, item); !b.inEpic(item) {
			t.Errorf("%s is not in the epic after the Lead Product Manager let it in", item)
		}
		if b.decided(lead, false, item); b.inEpic(item) {
			t.Errorf("%s is in the epic after the Lead Product Manager stopped it", item)
		}
	}
}

func TestTheLeadProductManagersStopStandsOverTheDevelopmentManager(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.decided(manager, true, piece)
	b.decided(lead, false, piece)
	b.refused(manager, true, itemOf(piece), "that stands over the development manager's decision")
	// Her own stop beside it changes nothing, so it cannot be used to clear it.
	if settled := b.decided(manager, false, piece); !settled.Unchanged || settled.Standing.Role != lead {
		t.Errorf("settled = %+v, want the Lead Product Manager's stop standing", settled)
	}
	b.refused(manager, true, itemOf(piece), "only the Lead Product Manager can let it in")
	if b.decided(lead, true, piece); !b.inEpic(piece) {
		t.Error("the Lead Product Manager could not let it back in")
	}
	// Stopped first by the development manager, it is still hers to stop for good.
	b.decided(manager, false, piece)
	if settled := b.decided(lead, false, piece); settled.Unchanged {
		t.Error("the Lead Product Manager's stop over the development manager's was not recorded")
	}
	b.refused(manager, true, itemOf(piece), "only the Lead Product Manager can let it in")
}

func TestNobodyButTheOperatorLetsInAPieceHeTookOut(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.decided(manager, true, piece)
	b.decided(lead, false, piece)
	// He can take out a piece a role stopped, and then no role decides it.
	knowing := operatorAt(t, b.root).Knowing(Holding(b.root, product))
	_, err := knowing.Remove(epicA, piece, "not needed", namedAt.Add(2*time.Hour))
	must(t, err)
	for _, role := range []domain.AgentRole{lead, manager} {
		for _, in := range []bool{true, false} {
			b.refused(role, in, itemOf(piece), "only the operator can put it back")
		}
	}
	_, err = knowing.Add(epicA, piece, namedAt.Add(3*time.Hour))
	must(t, err)
	if !b.inEpic(piece) {
		t.Fatal("the operator's add did not put it in")
	}
	b.refused(lead, false, itemOf(piece), "only the operator takes it out")
}

func TestAStoppedPieceIsOutOfTheEpicsWorkAndStillCounts(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for at := range LeastMayJoin {
		b.decided(manager, true, piece+string(rune('a'+at)))
	}
	first := piece + "a"
	b.decided(lead, false, first)
	now := view(t, b.root)
	epic, _ := now.Record.Named(epicA)
	kept, _ := now.Entry(b.naming)
	if got := len(now.Items(epic)); got != LeastMayJoin || len(kept.Joined) != LeastMayJoin || kept.Full(epic) == "" {
		t.Errorf("%d items, %d joined, full %q: want it out of the items and still counted", got, len(kept.Joined), kept.Full(epic))
	}
	// Another is decided in all the same, and waits for room.
	waiting := piece + "z"
	if settled := b.decided(manager, true, waiting); b.inEpic(waiting) || !strings.Contains(settled.Waits, "is the most that may") {
		t.Errorf("settled = %+v, in the epic %t; want it waiting for room", settled, b.inEpic(waiting))
	}
	if settled := b.decided(manager, true, waiting); !settled.Unchanged || settled.Waits == "" {
		t.Errorf("decided again it settles as %+v, want nothing changed", settled)
	}
	// The Lead Product Manager's out stands over the wait.
	b.decided(lead, false, waiting)
	now = view(t, b.root)
	epic, _ = now.Record.Named(epicA)
	if kept, _ := entry(t, b.root, b.naming).Asked(waiting); kept.InsideWithoutRoom() || len(now.NeedRoom(epic, func(id string) (beads.WorkItem, bool) { return itemOf(id), true })) != 0 {
		t.Errorf("left out, it still waits for room: %+v", kept.Outcome)
	}
	// It kept its place, so there is room to let it back in.
	if b.decided(lead, true, first); !b.inEpic(first) || len(entry(t, b.root, b.naming).Joined) != LeastMayJoin {
		t.Error("it did not go back into the place it had")
	}
}

func TestALandedPieceIsNotStopped(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.decided(manager, true, piece)
	for _, landed := range []string{"has landed, in run run-1", "is in the merge queue, from run run-1"} {
		b.landed = landed
		b.refused(lead, false, itemOf(piece), "cannot be stopped, because its change "+landed)
	}
	_, err := b.store.DecidePiece(Decision{Item: itemOf(piece), Role: lead, Why: why, Session: "conversation chat-1, turn 9", Landed: func() (string, error) { return "", errors.New("no records") }})
	wantError(t, err, "could not be read, so it is not stopped")
	if !b.inEpic(piece) {
		t.Error("it was stopped")
	}
}

func TestAPieceIsLetInOnlyWhereTheRulesAllowIt(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	existing := itemOf("yoyodyne-old")
	existing.Notes = ""
	b.refused(lead, true, existing, "joins only where the operator adds it")
	closed := itemOf(piece)
	closed.Status = "closed"
	b.refused(manager, true, closed, "is closed")
	waiting := itemOf(piece)
	waiting.Dependencies = []beads.Dependency{{IssueID: piece, ID: "yoyodyne-far", Type: beads.BlocksDependency}}
	b.items = []beads.WorkItem{{ID: "yoyodyne-far", Title: "Far work", Status: "open"}}
	b.refused(manager, true, waiting, "Far work (yoyodyne-far)")
	b.refused(lead, true, itemOf(memberA), "only the operator takes it out")
	_, err := operatorAt(t, b.root).End(epicA, "done", namedAt.Add(time.Hour))
	must(t, err)
	b.refused(manager, true, itemOf(piece), "was not made as a piece of an open epic")
}

func TestARepeatedDecisionChangesNothingAndSaysSo(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for _, in := range []bool{true, false} {
		first := b.decided(manager, in, piece)
		before := contents(t, b.root, progressName)
		again := b.decided(manager, in, piece)
		if first.Unchanged || !again.Unchanged || again.Standing.Session != first.Standing.Session || contents(t, b.root, progressName) != before {
			t.Errorf("in %t: first %+v, again %+v; want the second to change nothing and name the first", in, first, again)
		}
	}
}

func TestADecisionStandsOverAnyJudgmentAndKeepsWhoAndWhy(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.judged(Piece{WorkItemID: piece, From: memberA}, AnswerOutside)
	question := "report-0123456789abcdef0123456789abcdef"
	_, err := b.store.Questioned(b.naming, piece, "judge-"+piece, question)
	must(t, err)
	b.decided(manager, true, piece)
	kept, _ := entry(t, b.root, b.naming).Asked(piece)
	if o := kept.Outcome; o == nil || o.Role != manager || o.Session != "conversation chat-1, turn 1" || o.Why != why || o.At.IsZero() {
		t.Fatalf("outcome = %+v", kept.Outcome)
	}
	if answer, _ := kept.JudgedAs(TextDigest(itemOf(piece))); answer != AnswerInside || view(t, b.root).TextWait(itemOf(piece)) != "" {
		t.Errorf("the text is %q and waits %q, want the decision to stand over the judgment", answer, view(t, b.root).TextWait(itemOf(piece)))
	}
	if says := view(t, b.root).AnsweredByRereading()[question]; !strings.Contains(says, "decided in by the development manager") {
		t.Errorf("the question is said to be answered as %q", says)
	}
	b.decided(lead, false, piece)
	must(t, b.store.Judged(b.naming, piece, Outcome{Answer: AnswerInside, Why: "late", Session: "session-2"}))
	if kept, _ := entry(t, b.root, b.naming).Asked(piece); kept.Outcome == nil || kept.Outcome.Role != lead || b.inEpic(piece) {
		t.Errorf("a judgment undid the stop: %+v", kept.Outcome)
	}
}

func TestACorrectionLeftOutMayBeWrittenAgain(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.oneOfEach()
	wantError(t, b.store.MayCorrect(epicA, "check-1"), "already been written")
	b.decided(lead, false, "yoyodyne-checked")
	must(t, b.store.MayCorrect(epicA, "check-1"))
	_, err := b.store.Correcting(epicA, "check-1", "yoyodyne-again")
	must(t, err)
	b.refused(lead, true, itemOf("yoyodyne-checked"), "another piece was written in its place")
}

// A build from before a role was kept steps over the field and decides from the
// rest. Every rule this build added asks for the role, so the same record without
// it is decided here as that build decides it.
func TestABuildFromBeforeRolesDecidedStartsNothingItShouldNot(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	stopped, left, in := "yoyodyne-stopped", "yoyodyne-left", "yoyodyne-in"
	for item, answers := range map[string][]bool{stopped: {true, false}, left: {false}, in: {true}} {
		for _, answer := range answers {
			b.decided(manager, answer, item)
		}
	}
	path := pathOf(b.root, progressName)
	encoded := contents(t, b.root, progressName)
	var older olderProgress
	if _, err := progressKind.Load(path, []byte(encoded), &older); err != nil || len(older.Entries) == 0 {
		t.Fatalf("an older build does not read the record: %v", err)
	}
	var record any
	must(t, json.Unmarshal([]byte(encoded), &record))
	without, err := json.Marshal(withoutRoles(record))
	must(t, err)
	if string(without) == encoded || strings.Contains(string(without), `"role"`) {
		t.Fatal("the roles were not taken out")
	}
	must(t, os.WriteFile(path, without, 0o600))

	now := view(t, b.root)
	if wait := now.TextWait(itemOf(stopped)); !strings.Contains(wait, "judged not to be asked for") {
		t.Errorf("an older build would start the stopped piece: %q", wait)
	}
	epic, _ := now.Record.Named(epicA)
	if !entryHolds(now, epic, stopped) {
		t.Error("an older build would deliver the epic without the stopped piece")
	}
	if len(now.Holders(left)) != 0 {
		t.Error("an older build would start the piece left out")
	}
	if len(now.Holders(in)) != 1 || now.TextWait(itemOf(in)) != "" {
		t.Error("an older build does not read the piece let in as one that joined")
	}
}

func entryHolds(v View, epic epicscope.Epic, item string) bool {
	for _, held := range v.Items(epic) {
		if held == item {
			return true
		}
	}
	return false
}

func withoutRoles(value any) any {
	switch value := value.(type) {
	case map[string]any:
		delete(value, "role")
		for key := range value {
			value[key] = withoutRoles(value[key])
		}
	case []any:
		for at := range value {
			value[at] = withoutRoles(value[at])
		}
	}
	return value
}
