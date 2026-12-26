package doccheck

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

const (
	epicID     = "yoyodyne-e1"
	epicMember = "yoyodyne-e1.1"
)

// epicModeOn names one open epic with one member for a fresh product state,
// and returns the decision on what may start for it, as the harness wires it.
func epicModeOn(t *testing.T) func(maystart.Start) maystart.Decision {
	t.Helper()
	root := t.TempDir()
	operator, err := epicscope.ForOperator(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operator.Start(epicscope.Naming{Epic: epicID, From: "terminal", Members: []string{epicMember}}, at); err != nil {
		t.Fatal(err)
	}
	return func(start maystart.Start) maystart.Decision { return maystart.Decide(root, "yoyodyne", start) }
}

// memberTouches is the open epic as the harness reads it: its member touches
// the queue's code.
func memberTouches(paths ...string) func(context.Context) (maystart.Scope, error) {
	return func(context.Context) (maystart.Scope, error) {
		return maystart.Scope{On: true, Epics: []maystart.ScopeEpic{{ID: epicID, Title: "The epic", Members: []maystart.ScopeMember{{ID: epicMember, Title: "The member", Touches: paths}}}}}, nil
	}
}

// epicModeUnreadable is a product whose record of named epics cannot be read,
// and the decision on what may start for it.
func epicModeUnreadable(t *testing.T) func(maystart.Start) maystart.Decision {
	t.Helper()
	root := t.TempDir()
	directory := home.ProductDirectory(root, "yoyodyne")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "epic-scope.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	return func(start maystart.Start) maystart.Decision { return maystart.Decide(root, "yoyodyne", start) }
}

// The quick check after a landing is made for every document covering code the
// landing changed, whether or not epic mode is on, and inside the open epics or
// outside them (docs/designs/documents-in-epic-mode.md, "Checking every
// document").
func TestEveryDocumentIsCheckedAfterALandingInAndOutOfEpicMode(t *testing.T) {
	t.Parallel()

	for _, mode := range []struct {
		name   string
		decide func(*testing.T) func(maystart.Start) maystart.Decision
	}{
		{"epic mode on", epicModeOn},
		{"epic mode off", func(t *testing.T) func(maystart.Start) maystart.Decision {
			root := t.TempDir()
			return func(start maystart.Start) maystart.Decision { return maystart.Decide(root, "yoyodyne", start) }
		}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			t.Parallel()
			repo := newRepository(t)
			repo.commit(map[string]string{
				"internal/queue/order.go": "one\n", "internal/lease/lease.go": "one\n", "internal/slot/slot.go": "one\n",
				"docs/designs/queue.md": "# The queue\n", "docs/designs/lease.md": "# The lease\n", "docs/designs/slot.md": "# The slot\n",
			})
			landing := repo.commit(map[string]string{"internal/queue/order.go": "two\n", "internal/lease/lease.go": "two\n", "internal/slot/slot.go": "two\n"})
			// The queue covers the member's code, the slot answers the member,
			// and the lease is inside no open epic.
			documents := []doccoverage.Document{
				{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}},
				{ID: "lease", Title: "The lease", Path: "docs/designs/lease.md", Covers: []string{"internal/lease"}},
				{ID: "slot", Title: "The slot", Path: "docs/designs/slot.md", Covers: []string{"internal/slot"}, Answers: []string{epicMember}},
			}
			ask := &asker{reply: `{"answer": "untrue", "why": "It says one."}`}
			c := checker(t, repo, ask, documents)
			c.MayStart = mode.decide(t)

			checks, err := c.CheckLanding(context.Background(), landing)
			if err != nil {
				t.Fatalf("CheckLanding() error = %v", err)
			}
			var checked []string
			for _, check := range checks {
				if check.Commit != landing || check.Answer != doccoverage.AnswerUntrue {
					t.Errorf("check %+v, want it recorded untrue against the landing", check)
				}
				checked = append(checked, check.DocumentID)
			}
			if strings.Join(checked, ",") != "lease,queue,slot" || len(ask.asked) != 3 {
				t.Fatalf("checked %v, asked %d; want every document the landing's code touched, the lease outside the epics among them", checked, len(ask.asked))
			}
		})
	}
}

// Where the record of named epics cannot be read, nothing is checked: a
// skipped check never shows a document as current.
func TestNothingIsCheckedWhenTheRecordOfNamedEpicsCannotBeRead(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": "# The queue\n"})
	landing := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	documents := []doccoverage.Document{{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, Answers: []string{epicMember}}}
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, documents)
	c.MayStart = epicModeUnreadable(t)

	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 0 || len(ask.asked) != 0 {
		t.Fatalf("CheckLanding() = %v, %v, asked %d; want nothing checked", checks, err, len(ask.asked))
	}
}

// While epic mode is on, the scheduled pass checks every document due, inside
// the open epics and outside them, as it does with epic mode off.
func TestInEpicModeTheScheduledPassChecksEveryDocumentDue(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{
		"internal/queue/order.go": "one\n", "internal/lease/lease.go": "one\n",
		"docs/designs/queue.md": "# The queue\n", "docs/designs/lease.md": "# The lease\n",
	})
	repo.commit(map[string]string{"internal/queue/order.go": "two\n", "internal/lease/lease.go": "two\n"})
	documents := []doccoverage.Document{
		{ID: "lease", Title: "The lease", Path: "docs/designs/lease.md", Covers: []string{"internal/lease"}, CheckedAt: base},
		{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base},
	}
	ask := &asker{reply: `{"answer": "still true", "why": "Nothing it says changed."}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	pass.MayStart = epicModeOn(t)
	pass.Scope = memberTouches("internal/queue")

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	var settled []string
	for _, check := range result.Settled {
		settled = append(settled, check.DocumentID)
	}
	if strings.Join(settled, ",") != "lease,queue" || result.Outside != 0 || len(ask.asked) != 2 {
		t.Fatalf("result = %+v, asked %d; want the lease, outside the epics, and the queue both checked", result, len(ask.asked))
	}
}

// The scheduled pass checks a document outside the open epics while epic mode
// is on, and the one it finds untrue gets no writing turn: rewriting it stays
// refused. A document already found untrue, with nothing changed since, gets
// neither a check nor a turn. Each turn the pass does start is handed what
// keeps its document inside. With epic mode off, every document found untrue
// is rewritten.
func TestTheScheduledPassRewritesOnlyDocumentsInsideTheOpenEpicsWhileEpicModeIsOn(t *testing.T) {
	t.Parallel()

	setUp := func(t *testing.T) (UpkeepPass, *asker, *writer) {
		repo := newRepository(t)
		base := repo.commit(map[string]string{
			"internal/queue/order.go": "one\n", "internal/lease/lease.go": "one\n", "internal/slot/slot.go": "one\n", "internal/gate/gate.go": "one\n",
			"docs/designs/queue.md": "# The queue\n", "docs/designs/lease.md": "# The lease\n", "docs/designs/slot.md": "# The slot\n", "docs/designs/gate.md": "# The gate\n",
		})
		head := repo.commit(map[string]string{"internal/queue/order.go": "two\n", "internal/lease/lease.go": "two\n", "internal/slot/slot.go": "two\n", "internal/gate/gate.go": "two\n"})
		documents := []doccoverage.Document{
			{ID: "gate", Title: "The gate", Path: "docs/designs/gate.md", Covers: []string{"internal/gate"}, CheckedAt: base},
			{ID: "lease", Title: "The lease", Path: "docs/designs/lease.md", Covers: []string{"internal/lease"}, CheckedAt: base},
			{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base},
			{ID: "slot", Title: "The slot", Path: "docs/designs/slot.md", Covers: []string{"internal/slot"}, CheckedAt: base, Answers: []string{epicMember}},
		}
		ask := &asker{reply: `{"answer": "untrue", "why": "It says one."}`}
		pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
		write := &writer{free: 8, answer: wroteRevision()}
		pass.Writer = write
		// The lease, the queue and the slot were already found untrue at the
		// head, so each goes straight to a writing turn where one may start. The
		// gate is behind the code and is checked first.
		for _, document := range documents[1:] {
			if err := pass.Record.Append(Check{ID: "document-check-" + document.ID, DocumentID: document.ID, Path: document.Path, Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "it changed"}); err != nil {
				t.Fatal(err)
			}
		}
		return pass, ask, write
	}
	turnsOf := func(write *writer) string {
		var turns []string
		for _, request := range write.asked {
			turns = append(turns, request.Document.ID)
		}
		slices.Sort(turns)
		return strings.Join(turns, ",")
	}

	t.Run("epic mode on", func(t *testing.T) {
		t.Parallel()
		pass, ask, write := setUp(t)
		pass.MayStart = epicModeOn(t)
		pass.Scope = memberTouches("internal/queue/order.go")

		result, err := pass.Run(context.Background())
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if len(ask.asked) != 1 || len(result.Settled) != 1 || result.Settled[0].DocumentID != "gate" || result.Settled[0].Answer != doccoverage.AnswerUntrue {
			t.Fatalf("asked %d, settled %+v; want the gate, outside the epics, checked and found untrue", len(ask.asked), result.Settled)
		}
		if got := turnsOf(write); got != "queue,slot" || len(result.Written) != 2 || result.Outside != 2 {
			t.Fatalf("writing turns for %q, written %d, outside %d; want turns for the queue and the slot only, and the gate and the lease left without one", got, len(result.Written), result.Outside)
		}
		for _, request := range write.asked {
			if request.ForPerson {
				t.Fatalf("the scheduled pass's turn on %s was marked as a person's command", request.Document.ID)
			}
		}
		if queue := write.asked[0]; len(queue.Names()) != 0 || strings.Join(queue.Inside.Covered, ",") != epicMember {
			t.Fatalf("the queue's turn was handed %+v; want it inside through the member's code, with nothing to name", queue.Inside)
		}
		if slot := write.asked[1]; strings.Join(slot.Names(), ",") != epicMember {
			t.Fatalf("the slot's turn has to name %v; want the member it answers", slot.Names())
		}
		for _, check := range mustList(t, pass.Record) {
			if check.DocumentID == "gate" && (check.Writing || check.Answer != doccoverage.AnswerUntrue) {
				t.Fatalf("the gate has %+v recorded; want only its untrue check, with no writing turn", check)
			}
		}
	})

	t.Run("epic mode off", func(t *testing.T) {
		t.Parallel()
		pass, ask, write := setUp(t)
		root := t.TempDir()
		pass.MayStart = func(start maystart.Start) maystart.Decision { return maystart.Decide(root, "yoyodyne", start) }

		result, err := pass.Run(context.Background())
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if got := turnsOf(write); len(ask.asked) != 1 || got != "gate,lease,queue,slot" || result.Outside != 0 {
			t.Fatalf("asked %d, writing turns for %q, outside %d; want the gate checked and every document rewritten", len(ask.asked), got, result.Outside)
		}
	})
}

// A person's check makes the quick check of the one document named against
// the target branch now, and records it as theirs. It checks no other
// document, and epic mode is never asked: a person's command is not something
// the harness starts.
func TestAPersonsCheckChecksOnlyTheDocumentNamed(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{
		"internal/queue/order.go": "one\n", "internal/lease/lease.go": "one\n",
		"docs/designs/queue.md": "# The queue\nIt orders by age.\n", "docs/designs/lease.md": "# The lease\n",
	})
	head := repo.commit(map[string]string{"internal/queue/order.go": "two\n", "internal/lease/lease.go": "two\n"})
	documents := []doccoverage.Document{
		{ID: "lease", Title: "The lease", Path: "docs/designs/lease.md", Covers: []string{"internal/lease"}, CheckedAt: base},
		{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base},
		{ID: "process", Title: "A process", Path: "docs/designs/process.md"},
	}
	ask := &asker{reply: `{"answer": "untrue", "why": "It orders by two now."}`}
	c := checker(t, repo, ask, documents)
	c.MayStart = func(maystart.Start) maystart.Decision {
		t.Error("a person's check asked the decision on what may start")
		return maystart.Decision{Answer: maystart.MayNot}
	}
	c.Budget = func() (Budget, error) { return Budget{Unlimited: true}, nil }

	check, err := c.CheckOne(context.Background(), "queue")
	if err != nil {
		t.Fatalf("CheckOne() error = %v", err)
	}
	if check.DocumentID != "queue" || !check.ByPerson || check.Scheduled || check.Commit != head || check.Answer != doccoverage.AnswerUntrue || !check.Spent || len(ask.asked) != 1 {
		t.Fatalf("check = %+v, asked %d", check, len(ask.asked))
	}
	if prompt := ask.asked[0].Prompt; !strings.Contains(prompt, "It orders by age.") || !strings.Contains(prompt, "+two") {
		t.Fatalf("prompt = %q", prompt)
	}
	checks, err := c.Record.List()
	if err != nil || len(checks) != 1 || checks[0].ID != check.ID {
		t.Fatalf("record = %+v, %v; want the one check", checks, err)
	}
	latest, err := c.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents[:2], head, latest)
	if err != nil {
		t.Fatal(err)
	}
	for _, standing := range standings {
		if standing.Document.ID == "queue" && (standing.State != doccoverage.StateNeedsUpdate || !strings.Contains(standing.Finding, "a person's check")) {
			t.Fatalf("queue stands %s: %s", standing.State, standing.Finding)
		}
	}

	if _, err := c.CheckOne(context.Background(), "nothing"); err == nil || !strings.Contains(err.Error(), "no document in force") {
		t.Fatalf("CheckOne(unknown) error = %v", err)
	}
	if _, err := c.CheckOne(context.Background(), "process"); err == nil || !strings.Contains(err.Error(), "names no code") {
		t.Fatalf("CheckOne(no code) error = %v", err)
	}
	if len(ask.asked) != 1 {
		t.Fatalf("asked %d; a refused check asks nothing", len(ask.asked))
	}
}

// With the week's budget spent, a person's check spends nothing and says so.
func TestAPersonsCheckSpendsNothingOnceTheBudgetIsSpent(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": "# The queue\n"})
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, []doccoverage.Document{{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}}})
	c.Budget = func() (Budget, error) { return Budget{LimitUSD: 1, SpentUSD: 1, NextWeek: at}, nil }

	_, err := c.CheckOne(context.Background(), "queue")
	if !errors.Is(err, ErrBudgetSpent) || len(ask.asked) != 0 {
		t.Fatalf("CheckOne() error = %v, asked %d; want the budget named and nothing asked", err, len(ask.asked))
	}
	if checks, _ := c.Record.List(); len(checks) != 0 {
		t.Fatalf("record = %+v; want nothing recorded", checks)
	}
}

// A revision epic mode still refuses, of a document the pass chose as inside,
// is a fault in how the pass chose it: the architect is told once, naming the
// document, the member it was chosen for and the refusal's words, and the
// document stays due with no second turn that day. An accepted revision tells
// nobody anything.
func TestARevisionEpicModeStillRefusesIsReportedToTheArchitectOnce(t *testing.T) {
	t.Parallel()

	const refusal = "Epic mode is on, and queue names no open epic or member of one in \"answers\"."
	for _, test := range []struct {
		name   string
		answer Written
		want   int
	}{
		{name: "refused", answer: Written{ConversationID: "chat-upkeep", Reason: "# Document submission refused", EpicRefusal: refusal, CostKnown: true}, want: 1},
		{name: "accepted", answer: wroteRevision(), want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			repo, _, head, documents := untrueQueue(t)
			pass := upkeepPass(t, repo, &asker{reply: `{"answer": "untrue", "why": "unused"}`}, documents, Budget{Unlimited: true})
			write := &writer{free: 8, answer: test.answer}
			pass.Writer = write
			pass.MayStart = epicModeOn(t)
			pass.Scope = memberTouches("internal/queue/order.go")
			var reported []RefusedWrite
			pass.ReportRefused = func(refused RefusedWrite) error {
				reported = append(reported, refused)
				return nil
			}
			if err := pass.Record.Append(Check{ID: "document-check-queue", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "it changed"}); err != nil {
				t.Fatal(err)
			}

			result, err := pass.Run(context.Background())
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if len(write.asked) != 1 || len(reported) != test.want || len(result.Refused) != test.want {
				t.Fatalf("wrote %d, reported %+v, result %+v; want one turn and %d report(s)", len(write.asked), reported, result, test.want)
			}
			if test.want == 0 {
				return
			}
			refused := reported[0]
			if refused.Document.ID != "queue" || strings.Join(refused.ChosenFor, ",") != epicMember || refused.Refusal != refusal {
				t.Fatalf("reported %+v; want the queue, chosen for %s, with the refusal's words", refused, epicMember)
			}
			written := result.Written[0]
			if written.Answer != doccoverage.AnswerUntrue || !written.Writing || written.Written != "" || !strings.Contains(written.Reason, "stays due and the architect is told: "+refusal) {
				t.Fatalf("the turn was recorded as %+v; want the document left due with the refusal as what was found", written)
			}
			standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, head, Latest(mustList(t, pass.Record)))
			if err != nil || len(standings) != 1 || standings[0].State != doccoverage.StateNeedsUpdate {
				t.Fatalf("standings = %+v, %v; want the queue still due", standings, err)
			}

			again, err := pass.Run(context.Background())
			if err != nil || len(write.asked) != 1 || len(reported) != 1 || len(again.Written) != 0 {
				t.Fatalf("second pass = %+v, %v; wrote %d, reported %d; want no second turn and no second report", again, err, len(write.asked), len(reported))
			}
		})
	}
}

func mustList(t *testing.T, record *Record) []Check {
	t.Helper()
	checks, err := record.List()
	if err != nil {
		t.Fatal(err)
	}
	return checks
}

// While epic mode is on, a document outside the open epics found to contradict
// another gets no writing turn, which is all a contradiction would get. Where
// its code has also changed since its last check, it is still checked against
// that code; where it has not, nothing is spent on it.
func TestInEpicModeAContradictedDocumentOutsideIsCheckedAgainstItsCodeAndNotRewritten(t *testing.T) {
	t.Parallel()

	for _, behind := range []bool{true, false} {
		name := "its code unchanged"
		if behind {
			name = "its code changed"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := newRepository(t)
			repo.commit(map[string]string{"README.md": "start\n"})
			checked := repo.commit(map[string]string{"internal/lease/lease.go": "one\n", "docs/designs/lease.md": "# The lease\nNo lease.\n"})
			head := checked
			if behind {
				head = repo.commit(map[string]string{"internal/lease/lease.go": "two\n"})
			}
			documents := []doccoverage.Document{{ID: "lease", Title: "The lease", Path: "docs/designs/lease.md", Covers: []string{"internal/lease"}, CheckedAt: checked, Parent: "overview"}}
			ask := &asker{reply: `{"answer": "untrue", "why": "It says one."}`}
			pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
			write := &writer{free: 8, answer: wroteRevision()}
			pass.Writer = write
			pass.MayStart = epicModeOn(t)
			pass.Scope = memberTouches("internal/queue")
			found := doccoverage.Contradiction{Lower: "lease", Upper: "overview", LowerPassage: "No lease.", UpperPassage: "Every run holds a lease.", Commit: head, At: at.Add(-time.Minute)}
			if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "overview", Commit: head, At: found.At, Answer: doccoverage.AnswerUntrue,
				Contradiction: &ContradictionQuestion{Asked: []string{"lease"}, Found: []doccoverage.Contradiction{found}}}); err != nil {
				t.Fatal(err)
			}

			result, err := pass.Run(context.Background())
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if len(write.asked) != 0 || result.Outside != 1 {
				t.Fatalf("wrote %d, result %+v; want no writing turn and the lease left outside", len(write.asked), result)
			}
			want := 0
			if behind {
				want = 1
			}
			if len(ask.asked) != want || len(result.Settled) != want {
				t.Fatalf("asked %d, settled %d; want %d checks against the code", len(ask.asked), len(result.Settled), want)
			}
		})
	}
}
