package doccheck

// One round of checks at the newest commit of the target branch
// (docs/designs/document-checks-that-keep-up.md, points 1, 2, 3 and 5). The
// watch (watch.go) makes a round when the branch moves, once an hour while
// nothing lands, and at its first look after the harness starts, one round at
// a time. A round checks every document behind the code at its commit, longest
// behind first, each against the change to its covered paths since its last
// check, so a document a round passed over is checked by a later one against
// everything that changed since, and several landings close together cost one
// check of each document rather than one for each landing.

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

const (
	// MaxChecksPerRound bounds the calls one round makes for checks against
	// the code. Documents past it stay behind the code and are taken first by
	// the next round.
	MaxChecksPerRound = 48
	// MaxContradictionsPerLanding bounds the questions about contradictions
	// asked for one landing (contradiction.go). They are counted apart from the
	// checks against the code, so neither takes the other's calls.
	MaxContradictionsPerLanding = 12
	// RoundReserveShare is the part of the week's budget a round leaves for the
	// daily pass, whose writing turns are what fix a document found untrue: a
	// round makes no call once less than this much of the limit is left.
	RoundReserveShare = 0.25
)

// CheckRound makes one round at head. It first asks, for each of landings
// (the landings since the last round, oldest first, which may be none), the
// questions about contradictions for the documents that landing changed,
// within MaxContradictionsPerLanding calls each. Then it checks the documents
// behind the code at head (behindAt) in order, within MaxChecksPerRound calls,
// and returns every line it recorded. A round that finishes adds one more line
// saying what it checked and left over (roundline.go); one that fails or is
// ended by ctx adds none, and the next round takes its documents.
func (c Checker) CheckRound(ctx context.Context, head string, landings []string) ([]Check, error) {
	documents, _, err := c.Documents()
	if err != nil {
		return nil, err
	}
	may := mayCheck(c.MayStart)
	var week *Budget
	if c.Budget != nil {
		read, err := c.Budget()
		if err != nil {
			return nil, fmt.Errorf("read the week's budget for document upkeep, so nothing is checked: %w", err)
		}
		week = &read
	}
	var recorded []Check
	changed := map[string]bool{}
	for _, landing := range landings {
		files, err := c.Git.ChangedFiles(ctx, landing)
		if err != nil {
			return recorded, fmt.Errorf("read what %s changed: %w", short(landing), err)
		}
		for _, file := range files {
			changed[file] = true
		}
		asked, err := c.askContradictions(ctx, landing, files, documents, may, week)
		recorded = append(recorded, asked...)
		if err != nil {
			return recorded, err
		}
	}
	behind, err := c.behindAt(ctx, head, landings, documents, changed)
	if err != nil {
		return recorded, err
	}
	calls := 0
	round := RoundRecord{Commit: head}
	left := map[LeftReason]int{}
	for _, each := range behind {
		if !may(each.Document) {
			continue
		}
		round.Behind++
		if calls >= MaxChecksPerRound {
			left[LeftRoundLimit]++
			continue
		}
		if week != nil && week.Reserved() {
			if week.Spent() {
				left[LeftBudget]++
			} else {
				left[LeftReserve]++
			}
			continue
		}
		permit := func(more int) (budget.Permission, bool) {
			decision := budget.Decide(budget.Spent{Turns: calls + more}, budget.Limits{Turns: MaxChecksPerRound})
			return decision.Permission, decision.Permission.Granted()
		}
		check, made, noRoom, err := c.check(ctx, permit, head, each.From, each.Document)
		if err != nil {
			return recorded, err
		}
		if noRoom {
			// A document checked in parts is not begun where the round cannot
			// finish it; one after it that needs fewer calls may still fit.
			left[LeftRoundLimit]++
			continue
		}
		if made > 0 {
			calls += made
			if week != nil {
				week.Add(check.CostUSD, check.CostKnown)
			}
		}
		if err := c.Record.Append(check); err != nil {
			return recorded, err
		}
		recorded = append(recorded, check)
		if check.TooLarge {
			left[LeftTooLarge]++
		} else {
			round.Checked++
		}
	}
	if ctx.Err() != nil {
		return recorded, ctx.Err()
	}
	for _, reason := range LeftReasons() {
		if left[reason] > 0 {
			round.LeftOver = append(round.LeftOver, LeftOver{Reason: reason, Documents: left[reason]})
		}
	}
	round.At = c.now()
	if err := c.Record.AppendRound(round); err != nil {
		return recorded, fmt.Errorf("record the round of checks at %s: %w", short(head), err)
	}
	return recorded, nil
}

// behindDocument is one document a round may check: the commit the change it
// is handed starts from, and when it fell behind the code.
type behindDocument struct {
	Document doccoverage.Document
	From     string
	Since    time.Time
}

// behindAt is the documents behind the code at head, in the order a round
// checks them (roundOrder). A document is behind where a commit after its last
// check, the later of its header's checked_at and its latest recorded check,
// changed code it covers. Left out are a document whose own file one of
// landings changed, because its revision was written from that code; and one
// whose latest answer is untrue, which the daily pass takes straight to a
// writing turn. A document never checked has no last check to start from: it
// is taken where one of landings changed code it covers, handed the change
// since the first of them, and is otherwise left to the daily pass, which
// hands it its covered files whole.
func (c Checker) behindAt(ctx context.Context, head string, landings []string, documents []doccoverage.Document, changed map[string]bool) ([]behindDocument, error) {
	latest, err := c.Record.Latest()
	if err != nil {
		return nil, err
	}
	standings, err := doccoverage.Stand(ctx, c.Git, documents, head, latest)
	if err != nil {
		return nil, fmt.Errorf("work out which documents are behind the code at %s: %w", short(head), err)
	}
	base := ""
	if len(landings) > 0 {
		base = landings[0] + "^1"
	}
	var behind []behindDocument
	for _, standing := range standings {
		document := standing.Document
		if !document.DescribesCode() || changed[document.Path] {
			continue
		}
		if standing.Behind() {
			check, found := latest[document.ID]
			if found && check.Answer == doccoverage.AnswerUntrue && check.Commit == standing.CheckedAt {
				continue
			}
			if found && check.SentNothing && check.TooLarge {
				// Too large when last tried, and behind from where that try would
				// have started: tried again only once the code it covers changes
				// after it, so a round does not record the same answer again.
				since, err := c.Git.ChangesSince(ctx, check.Commit, head, document.Covers)
				if err != nil || len(since) == 0 {
					continue
				}
			}
			behind = append(behind, behindDocument{Document: document, From: standing.CheckedAt, Since: standing.BehindSince})
			continue
		}
		if standing.CheckedAt != "" || base == "" {
			continue
		}
		// A landing with no parent, which only a new repository has, gives no
		// change to start from, so the document is left to the daily pass.
		changes, err := c.Git.ChangesSince(ctx, base, head, document.Covers)
		if err != nil || len(changes) == 0 {
			continue
		}
		behind = append(behind, behindDocument{Document: document, From: base, Since: changes[len(changes)-1].At})
	}
	roundOrder(behind)
	return behind, nil
}

// roundOrder puts the documents behind the code in the order a round checks
// them: longest behind first, so a document passed over in one round is
// nearer the front of the next; then, among documents that fell behind
// together, part descriptions, then designs and specifications, then decisions
// and guides, then anything else; then by path, so the order repeats.
func roundOrder(behind []behindDocument) {
	sort.SliceStable(behind, func(i, j int) bool {
		a, b := behind[i], behind[j]
		if !a.Since.Equal(b.Since) {
			return a.Since.Before(b.Since)
		}
		if ra, rb := kindRank(a.Document.Kind), kindRank(b.Document.Kind); ra != rb {
			return ra < rb
		}
		return a.Document.Path < b.Document.Path
	})
}

// kindRank is where a document's kind comes among documents that fell behind
// at the same commit. Part descriptions come first because every run and every
// reviewer is handed them.
func kindRank(kind string) int {
	switch artifact.Kind(kind) {
	case artifact.KindPart:
		return 0
	case artifact.KindDesign, artifact.KindSpecification:
		return 1
	case artifact.KindDecision, artifact.KindGuide:
		return 2
	}
	return 3
}
