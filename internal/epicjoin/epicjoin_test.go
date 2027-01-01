package epicjoin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	product = "yoyodyne"
	epic    = "yoyodyne-ep"
	member  = "yoyodyne-ep.1"
	piece   = "yoyodyne-ep.1.1"
)

var namedAt = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

// bench is one named epic with two members, a tracker, and a reviewer that answers
// as it is told to.
type bench struct {
	t        *testing.T
	root     string
	items    []beads.WorkItem
	answer   string
	failed   *backend.RunResult
	err      error
	paused   bool
	unread   error
	requests []Request
	now      time.Time
}

func newBench(t *testing.T) *bench {
	t.Helper()
	b := &bench{t: t, root: t.TempDir(), now: namedAt.Add(2 * time.Hour)}
	b.says("inside")
	_, err := b.operator().Start(epicscope.Naming{Epic: epic, From: "terminal", Description: "as it read when named", Members: []string{member, "yoyodyne-ep.2"}}, namedAt)
	b.must(err)
	return b
}

func (b *bench) must(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) operator() *epicscope.Operator {
	b.t.Helper()
	operator, err := epicscope.ForOperator(b.root, product)
	b.must(err)
	return operator.Knowing(epicprogress.Holding(b.root, product))
}

func (b *bench) says(answer string) {
	b.answer = `{"answer":"` + answer + `","why":"because of the text"}`
}

// judged records what a reviewer session of an earlier build judged of an item the
// development manager split, and lets it join where that was inside.
func (b *bench) judged(id string, answer epicprogress.Answer) {
	b.t.Helper()
	store, err := b.store()
	b.must(err)
	naming := epicprogress.Of(b.recordEpic())
	if _, asked := b.entry().Asked(id); !asked {
		from, _ := chat.SplitByDevelopmentManager(b.read(id).Notes)
		b.must(store.Ask(naming, epicprogress.Piece{WorkItemID: id, From: from, Judgment: "judge-" + id, Digest: epicprogress.TextDigest(b.read(id)), WithSource: true}))
	}
	b.must(store.Judged(naming, id, epicprogress.Outcome{Answer: answer, Why: "because of the text", Session: "session-" + id}))
}

// keeps rewrites what the record on disk holds of a piece, for what only an
// earlier build wrote.
func (b *bench) keeps(id string, change func(*epicprogress.Piece)) {
	b.t.Helper()
	path := filepath.Join(home.ProductDirectory(b.root, product), "epic-progress.json")
	encoded, err := os.ReadFile(path)
	b.must(err)
	var progress epicprogress.Progress
	b.must(json.Unmarshal(encoded, &progress))
	pieces := progress.Entries[0].Pieces
	at := slices.IndexFunc(pieces, func(piece epicprogress.Piece) bool { return piece.WorkItemID == id })
	if at < 0 {
		b.t.Fatalf("nothing is kept of %s", id)
	}
	change(&pieces[at])
	encoded, err = json.Marshal(progress)
	b.must(err)
	b.must(os.WriteFile(path, encoded, 0o600))
}

// split is an item the development manager made by splitting another.
func (b *bench) split(id, from string) {
	b.item(id, "Created under "+from+", decomposing it by the development manager in conversation chat-0a1b, after turn 7.\n\nReason: too large.")
}

func (b *bench) item(id, notes string) {
	b.items = append(b.items, beads.WorkItem{ID: id, Title: "Title " + id, Description: "Text of " + id, Status: "open", Notes: notes, CreatedAt: namedAt.Add(time.Hour)})
}

// store is the progress store stamping its writes from the bench's clock, so no
// result depends on the date a test runs.
func (b *bench) store() (*epicprogress.Store, error) {
	store, err := epicprogress.Open(b.root, product)
	if err != nil {
		return nil, err
	}
	return store.WithClock(func() time.Time { return b.now }), nil
}

// joiner is a process of the harness that has just started.
func (b *bench) joiner() Joiner {
	b.t.Helper()
	store, err := b.store()
	b.must(err)
	log, err := runstate.NewBranchReviewStore(b.root, product)
	b.must(err)
	return Joiner{StateRoot: b.root, Product: product, Progress: store, Log: log, NewID: runstate.NewBranchReviewID, Evidence: Evidence{Reports: b.reports(), RepositoryID: "yoyodyne"},
		SplitFrom: chat.SplitByDevelopmentManager, Now: func() time.Time { return b.now }, MayStart: func(start maystart.Start) maystart.Decision { return maystart.Decide(b.root, product, start) },
		Paused: func() (bool, error) { return b.paused, b.unread },
		Items:  func(context.Context) ([]beads.WorkItem, error) { return b.items, nil },
		Judge: func(_ context.Context, request Request) (backend.RunResult, error) {
			b.requests = append(b.requests, request)
			// What a provider's own session writes to the same log changes nothing.
			event, err := execution.NewEvent(request.ID, request.LastSequence+1, b.now, execution.EventReviewCompleted, "claude", nil)
			b.must(errors.Join(err, request.Sink(event)))
			if b.failed != nil {
				return *b.failed, b.err
			}
			return backend.RunResult{FinalText: b.answer, SessionID: fmt.Sprintf("session-%d", len(b.requests))}, nil
		}}
}

func (b *bench) entry() epicprogress.Entry {
	b.t.Helper()
	record, err := epicscope.Read(b.root, product)
	b.must(err)
	view, err := epicprogress.Read(b.root, product, record)
	b.must(err)
	named, _ := record.Named(epic)
	entry, _ := view.Entry(epicprogress.Of(named))
	return entry
}

func (b *bench) starts(item string) bool {
	return maystart.Decide(b.root, product, maystart.Run(maystart.ReadyWork, item)).MayStart()
}

func (b *bench) wants(item string, answer epicprogress.Answer, starts bool) epicprogress.Piece {
	b.t.Helper()
	asked, found := b.entry().Asked(item)
	if !found || asked.Outcome == nil || asked.Outcome.Answer != answer || b.starts(item) != starts || b.entry().Has(item) != starts {
		b.t.Fatalf("%s is kept as %+v with outcome %+v, starts: %t; want %q, starts: %t", item, asked, asked.Outcome, b.starts(item), answer, starts)
	}
	return asked
}

func TestAnItemNotMadeByASplitOfAMemberIsNeverAPieceOfTheEpic(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.split("yoyodyne-attached", epic)
	b.split("yoyodyne-other", "yoyodyne-outside")
	b.item("yoyodyne-admitted", "Admitted to the backlog by the Lead Product Manager in conversation chat-0a1b, after turn 7.")
	b.item("yoyodyne-architect", "Created under "+member+", decomposing it by the architect in conversation chat-0a1b, after turn 7.")
	// A role's later note cannot say it, because it only follows what opens them.
	b.item("yoyodyne-noted", "Admitted to the backlog.\n\nCreated under "+member+", decomposing it by the development manager in conversation chat-0a1b, after turn 7.")
	b.split("yoyodyne-before", member)
	b.items[len(b.items)-1].CreatedAt = namedAt.Add(-time.Hour)
	for _, id := range []string{"yoyodyne-moved", "yoyodyne-prerequisite"} {
		b.item(id, "Admitted to the backlog.")
	}
	b.items[len(b.items)-2].Parent = member
	b.items = append(b.items, beads.WorkItem{ID: member, Status: "open", Dependencies: []beads.Dependency{{IssueID: member, ID: "yoyodyne-prerequisite", Type: "blocks"}}})
	b.rounds()
	for _, item := range b.items {
		if item.ID != member && b.starts(item.ID) {
			t.Errorf("%s starts", item.ID)
		}
	}
	if len(b.requests) != 0 || len(b.entry().Pieces) != 0 {
		t.Errorf("%d calls were made and %+v is kept", len(b.requests), b.entry().Pieces)
	}
}
