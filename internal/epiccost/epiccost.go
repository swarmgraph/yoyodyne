// Package epiccost says what a named epic has cost and whether its budget stops
// its next new start: docs/designs/epic-mode-design.md, section 8 (piece 12).
//
// An epic's cost is the provider reported cost of every run whose start was
// reserved for that naming of it (epicprogress.Entry.RunsReserved). A run's price
// already holds its developer, its reviewer and each repair inside it, so a
// member's runs and reviews are counted by counting its runs. The reservation is
// kept when an item is taken out, so what such an item cost stays counted, and a
// run reserved for two namings, a document answering two epics, is shared
// equally between them, so no figure is counted twice.
//
// A judgment an earlier build made of a piece or of a change request, and a check
// of the whole epic, are paid calls reserved for the epic, each priced from the provider reported cost of the calls recorded under
// its identifier. A run of the project's declared checks for a check of the whole
// epic is charged to the epic too, and is counted, because it calls no provider.
//
// Each role pass an event of the epic woke is charged to it once piece 13 is
// built, from what the harness recorded the pass cost (internal/epicwake).
//
// Nothing is counted as costing nothing because its cost is unknown: a run or a
// call that cannot be priced, in whole or in part, is counted beside the figure.
// Those are never added to the figure and never count toward the limit.
package epiccost

import (
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// NoticeShare is the share of the limit at which status says the epic is near it.
const NoticeShare = 0.8

// Prices prices one recorded run. It is satisfied by *runstate.Store.
type Prices interface {
	PriceRun(runID string) (runstate.RunPrice, error)
}

// CallPrices prices one paid call that is not a run, from the cost lines recorded
// under its identifier: the provider reported cost, and whether every line had
// one. Prices that also satisfy it price the calls; others leave them unpriced.
type CallPrices interface {
	PriceCall(id string) (reportedUSD float64, known bool, err error)
}

// SpendPrices prices runs from their records and calls from the cost log.
type SpendPrices struct {
	*runstate.Store
	Lines []runstate.Spend
	// byCall is Lines grouped by the call each line is recorded under, where
	// the prices were made by NewSpendPrices; an epic prices many calls from
	// one log, and finding each one's lines by reading every line was most
	// of what that cost.
	byCall map[string][]runstate.Spend
}

// NewSpendPrices prices runs from store and calls from lines, finding each
// call's lines once.
func NewSpendPrices(store *runstate.Store, lines []runstate.Spend) SpendPrices {
	byCall := make(map[string][]runstate.Spend)
	for _, line := range lines {
		if line.BranchReviewID != "" {
			byCall[line.BranchReviewID] = append(byCall[line.BranchReviewID], line)
		}
	}
	return SpendPrices{Store: store, Lines: lines, byCall: byCall}
}

// PriceCall is known where at least one line is recorded under id and every one
// carries a provider reported cost.
//
// A reservation with no id prices nothing: no call is recorded under it, and
// pricing it as every line charged to no call would count the whole log. It is
// what lets a reader keep only the lines charged to a call and price exactly
// what one holding every line prices.
func (p SpendPrices) PriceCall(id string) (float64, bool, error) {
	if id == "" {
		return 0, false, nil
	}
	lines := p.Lines
	if p.byCall != nil && id != "" {
		lines = p.byCall[id]
	}
	kinds := runstate.KindsOf(lines, func(line runstate.Spend) bool { return line.BranchReviewID == id })
	return kinds.ReportedUSD, kinds.Calls > 0 && kinds.ReportedCalls == kinds.Calls, nil
}

// Spend is what one naming of an epic has cost. KnownUSD and the counts beside it
// are different kinds of cost and are never added together.
type Spend struct {
	// KnownUSD is the provider reported cost of the runs that could be priced,
	// with a shared run's share, in US dollars.
	KnownUSD float64 `json:"known_usd"`
	// Runs is how many runs were made for it.
	Runs int `json:"runs"`
	// UnknownRuns is how many of them could not be priced from all their evidence.
	// One priced from part of it adds that part to KnownUSD and is counted here too.
	UnknownRuns int `json:"unknown_runs,omitempty"`
	// Calls is how many other paid calls, judgments and checks of the whole
	// epic, were reserved for it, and UnpricedCalls how many of them could
	// not be priced in whole. One priced in part adds that part to KnownUSD.
	Calls         int `json:"calls,omitempty"`
	UnpricedCalls int `json:"unpriced_calls,omitempty"`
	// Judgments is how many of those calls were judgments of what joins the epic,
	// of a piece or of a change request, by an earlier build (epicprogress.JudgmentFor), and
	// UnpricedJudgments how many of them could not be priced in whole. Both are
	// already in Calls and UnpricedCalls.
	Judgments         int `json:"judgments,omitempty"`
	UnpricedJudgments int `json:"unpriced_judgments,omitempty"`
	// CheckRuns is how many runs of the project's declared checks, and of an
	// environment's test, were made for its checks of the whole epic. They call
	// no provider.
	CheckRuns int `json:"check_runs,omitempty"`
	// Passes is how many role passes an event of it woke, and UnpricedPasses how
	// many of them could not be priced in whole (internal/epicwake). A pass woken
	// for several epics adds an equal share of its known cost to each.
	Passes         int `json:"passes,omitempty"`
	UnpricedPasses int `json:"unpriced_passes,omitempty"`
}

// WithPasses is the spend with what the role passes the naming woke cost.
func (s Spend) WithPasses(wakes epicwake.Record, naming epicprogress.Naming) Spend {
	usd, passes, unknown := wakes.Cost(naming)
	s.KnownUSD += usd
	s.Passes += passes
	s.UnpricedPasses += unknown
	return s
}

// Of is what a naming has cost, from what is kept of its progress.
func Of(view epicprogress.View, epic epicscope.Epic, prices Prices) Spend {
	entry, _ := view.Entry(epicprogress.Of(epic))
	var spend Spend
	shared := view.RunsSharedBy()
	for _, runID := range entry.RunsReserved() {
		spend.Runs++
		price, err := prices.PriceRun(runID)
		if err != nil || !price.Known() {
			spend.UnknownRuns++
			continue
		}
		if !price.Complete() {
			spend.UnknownRuns++
		}
		spend.KnownUSD += price.CostUSD / float64(max(1, shared[runID]))
	}
	calls, priced := prices.(CallPrices)
	for _, call := range entry.CallsReserved() {
		judgment := strings.HasPrefix(call.For, epicprogress.JudgmentFor)
		spend.Calls++
		if judgment {
			spend.Judgments++
		}
		usd, known, err := 0.0, false, error(nil)
		if priced {
			usd, known, err = calls.PriceCall(call.ID)
		}
		if err != nil || !known {
			spend.UnpricedCalls++
			if judgment {
				spend.UnpricedJudgments++
			}
		}
		if err == nil {
			spend.KnownUSD += usd
		}
	}
	spend.CheckRuns = len(entry.ChecksRunsReserved())
	return spend
}

// Standing is an epic's cost beside its limit, where one is set.
type Standing struct {
	Spend
	Budget *epicscope.Budget `json:"budget,omitempty"`
	// SkippedLines is how many lines of the cost log could not be read, counted
	// only where the epic has paid calls priced from that log, since a run is
	// priced from its own record. Nobody can say which call a skipped line
	// belonged to, so it is unknown cost: like an unpriced call it is said
	// beside the figure and never counted toward the limit, which the package
	// comment rules for every cost nobody knows.
	SkippedLines int `json:"skipped_lines,omitempty"`
}

// Read is what an open or ended naming has cost and its limit, read from the run
// records under the state root.
func Read(stateRoot string, product domain.ProductID, view epicprogress.View, epic epicscope.Epic) (Standing, error) {
	store, err := runstate.NewStore(stateRoot, product)
	if err != nil {
		return Standing{}, fmt.Errorf("open the run records: %w", err)
	}
	spends, err := runstate.NewSpendStore(stateRoot, product)
	if err != nil {
		return Standing{}, fmt.Errorf("open the cost log: %w", err)
	}
	log, err := spends.Read()
	if err != nil {
		return Standing{}, fmt.Errorf("read the cost log: %w", err)
	}
	return ReadFrom(stateRoot, product, store, log, view, epic)
}

// ReadFrom is Read over a run store and a reading of the cost log the caller
// already holds, for a caller that reads the cost of every open epic at once
// and keeps what it read between readings.
func ReadFrom(stateRoot string, product domain.ProductID, store *runstate.Store, log runstate.SpendLog, view epicprogress.View, epic epicscope.Epic) (Standing, error) {
	wakes, err := epicwake.Read(stateRoot, product)
	if err != nil {
		return Standing{}, err
	}
	return ReadFromWakes(store, log, wakes, view, epic), nil
}

// ReadFromWakes is ReadFrom over a reading of the record of epic passes the
// caller already holds, for a caller reading the cost of every open epic at
// once, which then reads that record once rather than once an epic.
func ReadFromWakes(store *runstate.Store, log runstate.SpendLog, wakes epicwake.Record, view epicprogress.View, epic epicscope.Epic) Standing {
	return standingOf(Of(view, epic, NewSpendPrices(store, log.Lines)).WithPasses(wakes, epicprogress.Of(epic)), epic.Budget, len(log.Unreadable))
}

// standingOf is the spend beside its limit, with the cost log's skipped lines
// where the spend has calls priced from it.
func standingOf(spend Spend, budget *epicscope.Budget, skipped int) Standing {
	standing := Standing{Spend: spend, Budget: budget}
	if spend.Calls > 0 {
		standing.SkippedLines = skipped
	}
	return standing
}

// Refuses reports a limit the known cost has reached, so that the epic's next
// new start is refused. Work already started is not asked about it.
func (s Standing) Refuses() bool {
	return s.Budget != nil && s.KnownUSD >= s.Budget.LimitUSD
}

// Near reports a known cost at four fifths of the limit or more, below it.
func (s Standing) Near() bool {
	return s.Budget != nil && !s.Refuses() && s.KnownUSD >= NoticeShare*s.Budget.LimitUSD
}

// Above is by how much the known cost is over the limit, and 0 where it is not.
func (s Standing) Above() float64 {
	if s.Budget == nil || s.KnownUSD <= s.Budget.LimitUSD {
		return 0
	}
	return s.KnownUSD - s.Budget.LimitUSD
}

// Why is why the next new start is refused, in words, and empty where it is not.
func (s Standing) Why() string {
	if !s.Refuses() {
		return ""
	}
	return fmt.Sprintf("spent %s of its limit of %s in provider reported cost", Dollars(s.KnownUSD), Dollars(s.Budget.LimitUSD))
}

// Says is the cost of an epic in one line: the figure, the limit and where it
// stands, what is not in the figure, and the command that sets the limit.
func (s Standing) Says(epic string) string {
	over := []string{count(s.Runs, "run")}
	if s.Judgments > 0 {
		over = append(over, judgments(s.Judgments)+" of what joins it")
	}
	if others := s.Calls - s.Judgments; others > 0 {
		over = append(over, count(others, "other paid call"))
	}
	if s.Passes > 0 {
		over = append(over, passes(s.Passes)+" it woke")
	}
	said := fmt.Sprintf("Cost: %s in provider reported cost, over %s", Dollars(s.KnownUSD), list(over))
	switch {
	case s.Budget == nil:
		said += "; no budget is set"
	case s.Above() > 0:
		said += fmt.Sprintf(", which is %s above its limit of %s; nothing new starts in it, and what is under way finishes", Dollars(s.Above()), Dollars(s.Budget.LimitUSD))
	case s.Refuses():
		said += fmt.Sprintf(", which has reached its limit of %s; nothing new starts in it, and what is under way finishes", Dollars(s.Budget.LimitUSD))
	case s.Near():
		said += fmt.Sprintf(", which is four fifths or more of its limit of %s", Dollars(s.Budget.LimitUSD))
	default:
		said += fmt.Sprintf(", of a limit of %s", Dollars(s.Budget.LimitUSD))
	}
	var unknown []string
	if s.UnknownRuns > 0 {
		unknown = append(unknown, count(s.UnknownRuns, "run")+" whose cost is unknown in whole or in part")
	}
	if s.UnpricedJudgments > 0 {
		unknown = append(unknown, judgments(s.UnpricedJudgments)+" of what joins it whose cost is unknown in whole or in part")
	}
	if others := s.UnpricedCalls - s.UnpricedJudgments; others > 0 {
		unknown = append(unknown, count(others, "other paid call")+" whose cost is unknown in whole or in part")
	}
	if s.UnpricedPasses > 0 {
		unknown = append(unknown, passes(s.UnpricedPasses)+" whose cost is unknown in whole or in part")
	}
	if s.SkippedLines > 0 {
		unknown = append(unknown, runstate.SkippedSpendText(s.SkippedLines, "the cost log")+", and may belong to its paid calls")
	}
	if len(unknown) > 0 {
		said += ". Not in that figure, and not counted toward a limit: " + strings.Join(unknown, ", and ")
	}
	if s.CheckRuns > 0 {
		said += fmt.Sprintf(". It ran the project's checks %s for the check of the whole epic, which calls no provider", times(s.CheckRuns))
	}
	verb := "change"
	if s.Budget == nil {
		verb = "set"
	}
	return said + fmt.Sprintf(". To %s the limit: yoyo epic budget %s <dollars>", verb, epic)
}

// Dollars is an amount of US dollars as status says it.
func Dollars(amount float64) string { return fmt.Sprintf("$%.2f", amount) }

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

// list joins things as a sentence does: "a", "a and b", "a, b and c".
func list(things []string) string {
	if len(things) == 1 {
		return things[0]
	}
	return strings.Join(things[:len(things)-1], ", ") + " and " + things[len(things)-1]
}

func judgments(n int) string {
	if n == 1 {
		return "1 judgment"
	}
	return fmt.Sprintf("%d judgments", n)
}

func passes(n int) string {
	if n == 1 {
		return "1 role pass"
	}
	return fmt.Sprintf("%d role passes", n)
}
