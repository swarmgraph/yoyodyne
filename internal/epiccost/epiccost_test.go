package epiccost_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epiccost"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/spend"
)

const (
	product            = domain.ProductID("yoyodyne")
	epicID, otherEpic  = "yoyodyne-9k1y", "yoyodyne-5def"
	member, removed    = "yoyodyne-9k1y.2", "yoyodyne-9k1y.3"
	otherMember, piece = "yoyodyne-5def.1", "yoyodyne-9k1y.4"
)

var at = time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)

// bench is a state root with two open epics and the run records under it.
type bench struct {
	t        *testing.T
	root     string
	runs     *runstate.Store
	progress *epicprogress.Store
}

func newBench(t *testing.T) *bench {
	t.Helper()
	root := t.TempDir()
	operator, err := epicscope.ForOperator(root, product)
	if err != nil {
		t.Fatal(err)
	}
	for epic, items := range map[string][]string{epicID: {member, removed}, otherEpic: {otherMember}} {
		if _, err := operator.Start(epicscope.Naming{Epic: epic, From: "terminal", Members: items}, at); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := runstate.NewStore(root, product)
	if err != nil {
		t.Fatal(err)
	}
	progress, err := epicprogress.Open(root, product)
	if err != nil {
		t.Fatal(err)
	}
	return &bench{t: t, root: root, runs: runs, progress: progress}
}

// ran records a run of an item whose start was reserved for its epics, whose
// developer and reviewer each cost what is given. A negative cost is an
// invocation whose log is gone.
func (b *bench) ran(item string, costs ...float64) string {
	b.t.Helper()
	runID, err := runstate.NewRunID()
	if err != nil {
		b.t.Fatal(err)
	}
	if _, err := b.progress.ReserveRun(runID, []string{item}); err != nil {
		b.t.Fatal(err)
	}
	b.record(runID, item, costs...)
	return runID
}

func (b *bench) record(runID, item string, costs ...float64) {
	b.t.Helper()
	completed := at
	state := runstate.State{SchemaVersion: runstate.StateSchemaVersion, RunID: runID, ProductID: product, RepositoryID: "yoyodyne", WorkItemID: item,
		Backend: domain.BackendClaudeCode, Status: runstate.StatusSucceeded, StartedAt: at, UpdatedAt: at, CompletedAt: &completed,
		ProviderSessionID: "session-developer", ReviewSessionID: "session-reviewer"}
	if err := b.runs.Create(state); err != nil {
		b.t.Fatal(err)
	}
	roles := []domain.AgentRole{domain.RoleDeveloper, domain.RoleReviewer}
	for index, cost := range costs {
		if cost < 0 {
			continue
		}
		role := roles[index%len(roles)]
		event, err := execution.NewEvent(runID, uint64(index+1), at, execution.EventRunCompleted, "claude-code",
			map[string]any{"role": string(role), "session_id": "session-" + string(role), "total_cost_usd": cost})
		if err != nil {
			b.t.Fatal(err)
		}
		if err := b.runs.AppendEvent(event); err != nil {
			b.t.Fatal(err)
		}
	}
}

func (b *bench) read(epic string) epiccost.Standing {
	b.t.Helper()
	record, err := epicscope.Read(b.root, product)
	if err != nil {
		b.t.Fatal(err)
	}
	view, err := epicprogress.Read(b.root, product, record)
	if err != nil {
		b.t.Fatal(err)
	}
	named, _ := record.Named(epic)
	standing, err := epiccost.Read(b.root, product, view, named)
	if err != nil {
		b.t.Fatal(err)
	}
	return standing
}

func (b *bench) setBudget(epic string, limit float64) {
	b.t.Helper()
	operator, err := epicscope.ForOperator(b.root, product)
	if err != nil {
		b.t.Fatal(err)
	}
	if _, err := operator.SetBudget(epic, limit, at); err != nil {
		b.t.Fatal(err)
	}
}

func near(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }

// A member's runs are counted with their reviews, each run once, and another
// epic's run is not counted at all.
func TestAnEpicCostsWhatTheRunsMadeForItCost(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.ran(member, 6, 1.5)
	b.ran(member, 2)
	b.ran(otherMember, 100)
	got := b.read(epicID)
	if !near(got.KnownUSD, 9.5) || got.Runs != 2 || got.UnknownRuns != 0 {
		t.Fatalf("the epic's cost is %+v, want $9.50 over 2 runs, the reviewer's $1.50 included and the other epic's run left out", got.Spend)
	}
	if other := b.read(otherEpic); !near(other.KnownUSD, 100) || other.Runs != 1 {
		t.Fatalf("the other epic's cost is %+v, want $100 over 1 run", other.Spend)
	}
}

// A run that cannot be priced is counted and shown as unknown, never as nothing,
// and is not in the figure a limit is measured against.
func TestARunWhoseCostIsUnknownIsCountedApartAndNotTowardTheLimit(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.ran(member, 4)
	b.ran(member, -1)
	// A start reserved whose run record cannot be read.
	lost, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.progress.ReserveRun(lost, []string{member}); err != nil {
		t.Fatal(err)
	}
	b.setBudget(epicID, 4.5)
	got := b.read(epicID)
	if !near(got.KnownUSD, 4) || got.Runs != 3 || got.UnknownRuns != 2 {
		t.Fatalf("the cost is %+v, want $4 known over 3 runs with 2 unknown", got.Spend)
	}
	if got.Refuses() {
		t.Fatal("unknown cost was counted toward the limit")
	}
	says := got.Says(epicID)
	for _, want := range []string{"$4.00 in provider reported cost", "2 runs whose cost is unknown", "not counted toward a limit"} {
		if !strings.Contains(says, want) {
			t.Errorf("%q does not say %q", says, want)
		}
	}
}

// A run reserved for two epics is shared between them, so the two add up to
// what it cost once.
func TestARunForTwoEpicsIsNotCountedTwice(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.progress.ReserveRun(runID, []string{member, otherMember}); err != nil {
		t.Fatal(err)
	}
	b.record(runID, member, 10)
	first, second := b.read(epicID), b.read(otherEpic)
	if !near(first.KnownUSD, 5) || !near(second.KnownUSD, 5) {
		t.Fatalf("the two epics cost %v and %v, want $5 each and $10 between them", first.KnownUSD, second.KnownUSD)
	}
	// Reserving it again adds nothing.
	if _, err := b.progress.ReserveRun(runID, []string{member}); err != nil {
		t.Fatal(err)
	}
	if again := b.read(epicID); !near(again.KnownUSD, 5) || again.Runs != 1 {
		t.Fatalf("a run reserved again is counted as %+v", again.Spend)
	}
}

// What an item cost before the operator took it out stays counted.
func TestARemovedItemsEarlierCostStaysCounted(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.ran(removed, 3)
	b.ran(member, 1)
	operator, err := epicscope.ForOperator(b.root, product)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operator.Remove(epicID, removed, "not needed", at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := b.read(epicID); !near(got.KnownUSD, 4) || got.Runs != 2 {
		t.Fatalf("after the removal the cost is %+v, want $4 over 2 runs", got.Spend)
	}
}

// A paid call reserved for the epic that is not a run is counted as unknown.
func TestAnotherPaidCallIsCountedAsUnknown(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	naming := epicprogress.Naming{WorkItemID: epicID, NamedAt: at}
	if _, err := b.progress.CallWhileOpen(naming, "judgment:1", "judging a piece", nil, func() (string, error) { return "inside", nil }); err != nil {
		t.Fatal(err)
	}
	got := b.read(epicID)
	if got.UnpricedCalls != 1 || got.KnownUSD != 0 {
		t.Fatalf("the cost is %+v, want one paid call counted as unknown and nothing known", got.Spend)
	}
	if says := got.Says(epicID); !strings.Contains(says, "1 other paid call whose cost is unknown") {
		t.Errorf("%q does not count the call", says)
	}
}

// The limit: none unless set, the notice at four fifths, reaching it, and the
// amount above it.
func TestWhereAnEpicStandsAgainstItsLimit(t *testing.T) {
	t.Parallel()
	limit := &epicscope.Budget{LimitUSD: 10, SetAt: at}
	for name, test := range map[string]struct {
		standing      epiccost.Standing
		refuses, near bool
		above         float64
		says          []string
	}{
		"no limit":        {epiccost.Standing{Spend: epiccost.Spend{KnownUSD: 50, Runs: 2}}, false, false, 0, []string{"no budget is set", "To set the limit: yoyo epic budget " + epicID}},
		"below":           {epiccost.Standing{Spend: epiccost.Spend{KnownUSD: 7.99, Runs: 1}, Budget: limit}, false, false, 0, []string{"of a limit of $10.00", "To change the limit"}},
		"four fifths":     {epiccost.Standing{Spend: epiccost.Spend{KnownUSD: 8, Runs: 1}, Budget: limit}, false, true, 0, []string{"four fifths or more of its limit of $10.00"}},
		"at the limit":    {epiccost.Standing{Spend: epiccost.Spend{KnownUSD: 10, Runs: 1}, Budget: limit}, true, false, 0, []string{"has reached its limit of $10.00", "what is under way finishes"}},
		"above the limit": {epiccost.Standing{Spend: epiccost.Spend{KnownUSD: 12.5, Runs: 3}, Budget: limit}, true, false, 2.5, []string{"$2.50 above its limit of $10.00", "nothing new starts in it"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := test.standing
			if got.Refuses() != test.refuses || got.Near() != test.near || !near(got.Above(), test.above) {
				t.Fatalf("refuses %v, near %v, above %v; want %v, %v, %v", got.Refuses(), got.Near(), got.Above(), test.refuses, test.near, test.above)
			}
			if (got.Why() != "") != test.refuses {
				t.Errorf("why = %q", got.Why())
			}
			says := got.Says(epicID)
			for _, want := range append(test.says, "in provider reported cost") {
				if !strings.Contains(says, want) {
					t.Errorf("%q does not say %q", says, want)
				}
			}
		})
	}
}

// pricedCalls prices the calls it is given and leaves the rest unknown.
type pricedCalls struct {
	*runstate.Store
	usd map[string]float64
}

func (p pricedCalls) PriceCall(id string) (float64, bool, error) {
	usd, known := p.usd[id]
	return usd, known, nil
}

// A joining judgment and a check of the whole epic are priced from what was
// recorded under their identifiers and added to the figure, one that cannot be
// priced is counted as unknown, and a run of the declared checks is counted.
func TestJudgmentsAndChecksOfTheWholeEpicAreInItsCost(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.ran(member, 1)
	naming := epicprogress.Naming{WorkItemID: epicID, NamedAt: at}
	for _, id := range []string{"review-judgment", "review-check", "review-unpriced", epicprogress.ChecksRun("review-check", "abc")} {
		if _, err := b.progress.CallWhileOpen(naming, id, "a call", nil, func() (string, error) { return "{}", nil }); err != nil {
			t.Fatal(err)
		}
	}
	record, err := epicscope.Read(b.root, product)
	if err != nil {
		t.Fatal(err)
	}
	view, err := epicprogress.Read(b.root, product, record)
	if err != nil {
		t.Fatal(err)
	}
	epic, _ := record.Named(epicID)
	got := epiccost.Of(view, epic, pricedCalls{b.runs, map[string]float64{"review-judgment": 0.25, "review-check": 0.5}})
	if !near(got.KnownUSD, 1.75) || got.Calls != 3 || got.UnpricedCalls != 1 || got.CheckRuns != 1 {
		t.Fatalf("the cost is %+v, want $1.75 known, 3 calls of which 1 unpriced, and 1 run of the checks", got)
	}
	says := epiccost.Standing{Spend: got}.Says(epicID)
	for _, want := range []string{"$1.75", "1 other paid call whose cost is unknown in whole or in part", "ran the project's checks once for the check of the whole epic"} {
		if !strings.Contains(says, want) {
			t.Errorf("%q does not say %q", says, want)
		}
	}
	// Prices that cannot price a call leave every call unpriced.
	if plain := epiccost.Of(view, epic, b.runs); plain.UnpricedCalls != 3 || !near(plain.KnownUSD, 1) {
		t.Fatalf("without call prices the cost is %+v", plain)
	}
}

// judgingProvider answers a judgment, at the cost given where the provider
// reports one.
type judgingProvider struct {
	usd      float64
	reported bool
}

func (p judgingProvider) Run(_ context.Context, request backend.RunRequest) (backend.RunResult, error) {
	return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "session-" + request.RunID, FinalText: `{"answer":"inside"}`,
		CostUSD: p.usd, CostReported: p.reported}, nil
}

// A joining judgment's cost is written to the cost log under its own identifier,
// as the harness writes it (internal/cli, epicJoins.judge), and read back into
// the epic's cost: a judgment the provider priced is in the figure and counts
// toward the limit, and one it did not price, or that wrote no line at all, is
// said beside the figure as unknown and never as nothing.
func TestJoiningJudgmentsAreInTheEpicsCostAsTheCostLogRecordsThem(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.ran(member, 1)
	log, err := runstate.NewSpendStore(b.root, product)
	if err != nil {
		t.Fatal(err)
	}
	naming := epicprogress.Naming{WorkItemID: epicID, NamedAt: at}
	for _, provider := range []*judgingProvider{{usd: 0.4, reported: true}, {reported: false}, nil} {
		id, err := runstate.NewBranchReviewID()
		if err != nil {
			t.Fatal(err)
		}
		_, err = b.progress.CallWhileOpen(naming, id, epicprogress.JudgmentFor+"whether "+piece+" joins", nil, func() (string, error) {
			if provider == nil {
				return `{"answer":"inside"}`, nil // the session ended before any cost was written
			}
			metered := spend.Metered{Provider: *provider, Log: log, Attribution: spend.Attribution{
				ProductID: product, Agent: "reviewer", Phase: runstate.SpendPhaseReview, AccountAlias: "default",
				ConfigRevision: "cfg-0123456789ab", Backend: domain.BackendClaudeCode, BranchReviewID: id,
			}}
			result, err := metered.Run(context.Background(), backend.RunRequest{RunID: id, Role: domain.RoleReviewer, Model: "a-model"})
			return result.FinalText, err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	b.setBudget(epicID, 1.3)
	standing := b.read(epicID)
	if !near(standing.KnownUSD, 1.4) || standing.Judgments != 3 || standing.UnpricedJudgments != 2 || standing.Calls != 3 || standing.UnpricedCalls != 2 {
		t.Fatalf("the cost is %+v, want $1.40 known over 1 run and 3 judgments, 2 of them unpriced", standing.Spend)
	}
	if !standing.Refuses() {
		t.Fatalf("the priced judgment is not counted toward the limit: %+v", standing)
	}
	says := standing.Says(epicID)
	for _, want := range []string{
		"Cost: $1.40 in provider reported cost, over 1 run and 3 judgments of what joins it",
		"Not in that figure, and not counted toward a limit: 2 judgments of what joins it whose cost is unknown in whole or in part",
	} {
		if !strings.Contains(says, want) {
			t.Errorf("%q does not say %q", says, want)
		}
	}
	if strings.Contains(says, "other paid call") {
		t.Errorf("%q counts a judgment as another paid call", says)
	}
}

// The passes an event of the epic woke are in its cost, a shared one in equal
// part, and one not priced is said beside the figure.
func TestThePassesAnEpicWokeAreInItsCost(t *testing.T) {
	t.Parallel()
	naming := epicprogress.Naming{WorkItemID: "yoyodyne-ep", NamedAt: time.Date(2026, 11, 28, 17, 0, 0, 0, time.UTC)}
	other := epicprogress.Naming{WorkItemID: "yoyodyne-other", NamedAt: naming.NamedAt}
	wakes := epicwake.Record{Passes: []epicwake.Pass{
		{ID: "shared", Namings: []epicprogress.Naming{naming, other}, At: naming.NamedAt, Ended: &epicwake.Ended{CostUSD: 4, Known: true}},
		{ID: "unpriced", Namings: []epicprogress.Naming{naming}, At: naming.NamedAt},
		{ID: "elsewhere", Namings: []epicprogress.Naming{other}, At: naming.NamedAt, Ended: &epicwake.Ended{CostUSD: 9, Known: true}},
	}}
	spend := epiccost.Spend{KnownUSD: 1, Runs: 1}.WithPasses(wakes, naming)
	if spend.KnownUSD != 3 || spend.Passes != 2 || spend.UnpricedPasses != 1 {
		t.Fatalf("spend = %+v, want $3.00 over two passes, one not priced", spend)
	}
	says := epiccost.Standing{Spend: spend}.Says("yoyodyne-ep")
	for _, want := range []string{"$3.00 in provider reported cost, over 1 run and 2 role passes it woke", "1 role pass whose cost is unknown"} {
		if !strings.Contains(says, want) {
			t.Fatalf("%q does not say %q", says, want)
		}
	}
}

// A line of the cost log that could not be read is said beside an epic's cost
// where the epic has paid calls priced from that log, since it may be one of
// theirs, and like any cost nobody knows it is never counted toward the limit.
// Every line that could be read is still in the figure. An epic whose cost is
// all runs, priced from their own records, says nothing about the log.
func TestACostLogLineThatCannotBeReadIsSaidBesideTheEpicsCost(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.ran(member, 1)
	log, err := runstate.NewSpendStore(b.root, product)
	if err != nil {
		t.Fatal(err)
	}
	b.ran(otherMember, 1)
	naming := epicprogress.Naming{WorkItemID: epicID, NamedAt: at}
	id, err := runstate.NewBranchReviewID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.progress.CallWhileOpen(naming, id, epicprogress.JudgmentFor+"whether "+piece+" joins", nil, func() (string, error) {
		metered := spend.Metered{Provider: judgingProvider{usd: 0.4, reported: true}, Log: log, Attribution: spend.Attribution{
			ProductID: product, Agent: "reviewer", Phase: runstate.SpendPhaseReview, AccountAlias: "default",
			ConfigRevision: "cfg-0123456789ab", Backend: domain.BackendClaudeCode, BranchReviewID: id,
		}}
		result, err := metered.Run(context.Background(), backend.RunRequest{RunID: id, Role: domain.RoleReviewer, Model: "a-model"})
		return result.FinalText, err
	}); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(log.Path(), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("{\"schema_version\":1,\"phase\":\"document-check\"\n"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	b.setBudget(epicID, 1.4)
	standing := b.read(epicID)
	if !near(standing.KnownUSD, 1.4) || standing.Calls != 1 || standing.UnpricedCalls != 0 || standing.SkippedLines != 1 {
		t.Fatalf("the standing is %+v, want $1.40 known over 1 run and 1 priced judgment, and 1 line skipped", standing)
	}
	if !standing.Refuses() {
		t.Fatalf("the readable judgment is not counted toward the limit: %+v", standing)
	}
	want := "Not in that figure, and not counted toward a limit: 1 line of the cost log could not be read and is not counted, and may belong to its paid calls"
	if says := standing.Says(epicID); !strings.Contains(says, want) {
		t.Fatalf("%q does not say %q", says, want)
	}
	runsOnly := b.read(otherEpic)
	if runsOnly.Runs != 1 || runsOnly.SkippedLines != 0 || strings.Contains(runsOnly.Says(epicID), "cost log") {
		t.Fatalf("an epic with no paid calls speaks of the cost log: %+v", runsOnly)
	}
}
