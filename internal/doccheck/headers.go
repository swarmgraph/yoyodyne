package doccheck

// The weekly header landing (docs/designs/design-document-upkeep.md, section
// 5). A check that finds a document still true is kept in the record of
// document checks rather than written into the document's header, so a quick
// check after a landing never makes a document landing of its own. Once a
// week, the first scheduled pass that has anything to move makes one landing
// that moves checked_at in the header of every document the record found
// still true at a later commit than its header names, writes built into a
// header that has none where the record holds the value an upkeep turn found,
// and rewrites a "Part of" line that no longer matches the chain of parents
// (docs/designs/documents-pass.md, decisions 3 and 4), and nothing else.
//
// The landing itself is the harness's own run (internal/orchestrator,
// headerlanding.go). This decides when it is made and what it moves, and keeps
// what became of it in the record of document checks: the run started, the
// files and the commit each moved to once it landed, or that it was handed
// back, in which case every header stays as it was and the next week's landing
// works its moves out afresh. A landing is never run again within its week, so
// before the next week's is worked out, any earlier week's landing still
// stopped is retired (docs/designs/design-document-upkeep.md, section 5).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// HeaderRecordKind marks a line of the record of document checks that says
// what became of a weekly header landing, rather than a check.
const HeaderRecordKind = "header landing"

// What a line about a weekly header landing says of it.
const (
	// HeaderStarted is a landing whose run was started, with the moves it
	// carries.
	HeaderStarted = "started"
	// HeaderLanded is a landing that reached the target branch, naming each
	// file and the commit its checked_at moved to.
	HeaderLanded = "landed"
	// HeaderHandedBack is a landing that ended without landing: every header
	// stays as it was.
	HeaderHandedBack = "handed back"
	// HeaderNothingToMove is a week whose first pass found no header to move.
	HeaderNothingToMove = "nothing to move"
	// HeaderNotMade is a week in which the project's own settings mean no
	// landing is made. It is no refusal, and leaves the week free for a landing
	// if the settings change.
	HeaderNotMade = "not made"
)

// HeaderRecord is one line of the record of document checks about a weekly
// header landing.
type HeaderRecord struct {
	SchemaVersion int    `json:"schema_version"`
	ProductID     string `json:"product_id"`
	Kind          string `json:"kind"`
	// Week is the Monday the week began, which names the landing.
	Week    time.Time `json:"week"`
	At      time.Time `json:"at"`
	RunID   string    `json:"run_id,omitempty"`
	Outcome string    `json:"outcome"`
	// Reason is why a landing was handed back, or not made.
	Reason string                `json:"reason,omitempty"`
	Moves  []runstate.HeaderMove `json:"moves,omitempty"`
}

// AppendHeader adds one line about a weekly header landing to the record.
func (r *Record) AppendHeader(line HeaderRecord) error {
	line.SchemaVersion, line.ProductID, line.Kind = RecordSchemaVersion, string(r.productID), HeaderRecordKind
	if line.At.IsZero() || line.Week.IsZero() || line.Outcome == "" {
		return fmt.Errorf("a line about a weekly header landing needs a time, a week and what became of it: %+v", line)
	}
	encoded, err := json.Marshal(line)
	if err != nil {
		return err
	}
	if len(encoded) >= maxRecordLineBytes {
		// A landing moving many headers is recorded in parts, each under the
		// line limit, so no move goes unrecorded.
		half := len(line.Moves) / 2
		if half == 0 {
			return fmt.Errorf("the line about the weekly header landing is %d bytes, and a line may be %d", len(encoded), maxRecordLineBytes)
		}
		first, second := line, line
		first.Moves, second.Moves = line.Moves[:half], line.Moves[half:]
		if err := r.AppendHeader(first); err != nil {
			return err
		}
		return r.AppendHeader(second)
	}
	return r.appendLine(line.At, encoded)
}

// Headers returns every line about a weekly header landing, oldest first.
func (r *Record) Headers() ([]HeaderRecord, error) {
	var lines []HeaderRecord
	err := r.eachLine(func(raw []byte) {
		var line HeaderRecord
		if json.Unmarshal(raw, &line) == nil && line.Kind == HeaderRecordKind &&
			line.SchemaVersion == RecordSchemaVersion && line.ProductID == string(r.productID) {
			lines = append(lines, line)
		}
	})
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At.Before(lines[j].At) })
	return lines, err
}

// HeaderLander lands the week's header moves and reads back a landing's run.
// It is satisfied in internal/cli by the pipeline and the run store.
type HeaderLander interface {
	// HeaderLandingNotMade is why this project's settings mean no weekly header
	// landing is made, and empty where one is.
	HeaderLandingNotMade() string
	// LandDocumentHeaders returns the run's record and whether a run was
	// started or found; false with no error is a landing that waits, such as
	// for a free document landing, and is tried again at the next pass.
	LandDocumentHeaders(ctx context.Context, landing runstate.HeaderLanding) (runstate.State, bool, error)
	Load(runID string) (runstate.State, error)
	// RetireHeaderLanding retires an earlier week's stopped landing, as the
	// landing for week is worked out: it closes the run's pull request, removes
	// its branch and checkout, ends the run where it is in flight, and records
	// the retirement on the run's own record. It says what it did.
	RetireHeaderLanding(ctx context.Context, runID string, week time.Time) (string, error)
}

// HeaderResult is what the weekly step of one pass did.
type HeaderResult struct {
	// Moves are the headers this pass's landing carries; Started says its run
	// was started or continued.
	Moves   []runstate.HeaderMove
	Started bool
	// Settled are the lines this pass added about earlier landings that
	// ended.
	Settled []HeaderRecord
	// Retired are the earlier weeks' stopped landings this pass retired, each
	// with what retiring it did.
	Retired []string
	// NotMade is why the project's settings mean no landing is made, and empty
	// where one is.
	NotMade string
	// Refused is why the step was refused or failed, and nil where it was not.
	// The pass goes on to its checks and writing turns all the same.
	Refused error
}

// landHeaders is the weekly step of the scheduled pass: it first records what
// became of any earlier landing that has ended since, then, where this week
// has no landing yet, works out the moves and starts the landing.
func (p UpkeepPass) landHeaders(ctx context.Context, week time.Time, head string, documents, all []doccoverage.Document, latest map[string]doccoverage.CheckResult) (HeaderResult, error) {
	result := HeaderResult{NotMade: p.Headers.HeaderLandingNotMade()}
	lines, err := p.Record.Headers()
	if err != nil {
		return result, err
	}
	fresh := !slices.ContainsFunc(lines, func(line HeaderRecord) bool {
		return line.Week.Equal(week) && line.Outcome != HeaderNotMade
	})
	if fresh {
		// Retired before the earlier landings are settled, so a retired one is
		// recorded as handed back in this same pass.
		if result.Retired, err = p.retireStoppedHeaders(ctx, lines, week); err != nil {
			return result, err
		}
	}
	if result.Settled, err = p.settleHeaders(ctx, lines); err != nil {
		return result, err
	}
	if !fresh {
		return result, nil
	}
	if result.NotMade != "" {
		// Said once a week, and again where the reason changes.
		if slices.ContainsFunc(lines, func(line HeaderRecord) bool {
			return line.Week.Equal(week) && line.Outcome == HeaderNotMade && line.Reason == result.NotMade
		}) {
			return result, nil
		}
		return result, p.Record.AppendHeader(HeaderRecord{Week: week, At: p.now(), Outcome: HeaderNotMade, Reason: result.NotMade})
	}
	moves, err := HeaderMoves(ctx, p.Git, documents, all, head, latest)
	if err != nil {
		return result, err
	}
	if len(moves) == 0 {
		return result, p.Record.AppendHeader(HeaderRecord{Week: week, At: p.now(), Outcome: HeaderNothingToMove})
	}
	if len(moves) > runstate.MaxHeaderMoves {
		moves = moves[:runstate.MaxHeaderMoves]
	}
	result.Moves = moves
	landing := runstate.HeaderLanding{Week: week, TargetCommit: head, Moves: moves}
	state, started, err := p.Headers.LandDocumentHeaders(ctx, landing)
	if !started {
		// Held, or waiting for a free document landing: nothing is recorded, so
		// the next pass this week tries again.
		return result, err
	}
	result.Started = true
	if recordErr := p.Record.AppendHeader(HeaderRecord{Week: week, At: p.now(), RunID: landing.RunID(), Outcome: HeaderStarted, Moves: moves}); recordErr != nil {
		return result, recordErr
	}
	if settled, ok := headerEnding(state, week, landing.RunID(), moves, p.now()); ok {
		if err := p.Record.AppendHeader(settled); err != nil {
			return result, err
		}
		result.Settled = append(result.Settled, settled)
	}
	return result, err
}

// retireStoppedHeaders retires every landing of a week before week whose run
// stopped without landing and was not retired, oldest first, and says what
// each retirement did. A run whose record is gone has nothing left to retire.
func (p UpkeepPass) retireStoppedHeaders(ctx context.Context, lines []HeaderRecord, week time.Time) ([]string, error) {
	var retired []string
	seen := map[string]bool{}
	for _, line := range lines {
		if line.Outcome != HeaderStarted || !line.Week.Before(week) || line.RunID == "" || seen[line.RunID] {
			continue
		}
		seen[line.RunID] = true
		state, err := p.Headers.Load(line.RunID)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return retired, fmt.Errorf("read the weekly header landing's run %s: %w", line.RunID, err)
		}
		if !state.StoppedHeaderLanding() {
			continue
		}
		said, err := p.Headers.RetireHeaderLanding(ctx, line.RunID, week)
		if err != nil {
			return retired, fmt.Errorf("retire the stopped weekly header landing %s before the landing for the week of %s: %w", line.RunID, week.Format("January 2, 2006"), err)
		}
		retired = append(retired, said)
	}
	return retired, nil
}

// settleHeaders records the ending of each landing started and not yet
// settled whose run has since ended. A run left in flight with nothing behind
// it, such as by a restart, is continued first, or ended where its change was
// never committed, so it never holds a document landing for good. Where the
// project's settings now mean no landing is made, it is left as it stands.
func (p UpkeepPass) settleHeaders(ctx context.Context, lines []HeaderRecord) ([]HeaderRecord, error) {
	open := map[string]HeaderRecord{}
	var order []string
	for _, line := range lines {
		switch line.Outcome {
		case HeaderStarted:
			if _, seen := open[line.RunID]; !seen {
				order = append(order, line.RunID)
				open[line.RunID] = line
			} else {
				started := open[line.RunID]
				started.Moves = append(started.Moves, line.Moves...)
				open[line.RunID] = started
			}
		case HeaderLanded, HeaderHandedBack:
			delete(open, line.RunID)
		}
	}
	var settled []HeaderRecord
	for _, runID := range order {
		started, waiting := open[runID]
		if !waiting {
			continue
		}
		state, err := p.Headers.Load(runID)
		if err != nil {
			return settled, fmt.Errorf("read the weekly header landing's run %s: %w", runID, err)
		}
		if !state.Status.Terminal() && state.Headers != nil && p.Headers.HeaderLandingNotMade() == "" {
			if continued, found, err := p.Headers.LandDocumentHeaders(ctx, *state.Headers); err != nil {
				return settled, fmt.Errorf("continue the weekly header landing's run %s: %w", runID, err)
			} else if found {
				state = continued
			}
		}
		line, ok := headerEnding(state, started.Week, runID, started.Moves, p.now())
		if !ok {
			continue
		}
		if err := p.Record.AppendHeader(line); err != nil {
			return settled, err
		}
		settled = append(settled, line)
	}
	return settled, nil
}

// headerEnding is the line recording how a landing's run ended, and false for
// one still going or waiting in a merge queue.
func headerEnding(state runstate.State, week time.Time, runID string, moves []runstate.HeaderMove, now time.Time) (HeaderRecord, bool) {
	if !state.Status.Terminal() || state.MergeQueueSays() != "" {
		return HeaderRecord{}, false
	}
	line := HeaderRecord{Week: week, At: now, RunID: runID}
	if state.Status == runstate.StatusSucceeded && state.Integration != nil {
		line.Outcome, line.Moves = HeaderLanded, moves
		return line, true
	}
	line.Outcome = HeaderHandedBack
	if retired := state.DocumentDecision; retired != nil {
		line.Reason = fmt.Sprintf("retired by %s: %s", retired.DecidedBy, retired.Reason)
		return line, true
	}
	line.Reason = runstate.StopReason(state.RecordedStopClass(), state.Failure)
	if line.Reason == "" {
		line.Reason = "the run ended without landing, and nothing landed it"
	}
	return line, true
}

// HeaderMoves works out the week's moves, in the order of the documents'
// paths, for each document in documents that has anything to move:
//
//   - checked_at, where its header records one and its latest check, made
//     after its last revision at a commit on the target branch later than its
//     header's, found it still true: it moves to the commit that check was made
//     at;
//   - built, where its header records none and that check, found still true
//     after its last revision at a commit on the target branch, recorded the
//     value an upkeep turn gave (docs/designs/documents-pass.md, decision 3);
//   - its "Part of" line, where it no longer matches the chain of parents all
//     gives, all being every document in force (decision 4).
func HeaderMoves(ctx context.Context, git doccoverage.Git, documents, all []doccoverage.Document, head string, latest map[string]doccoverage.CheckResult) ([]runstate.HeaderMove, error) {
	var moves []runstate.HeaderMove
	for _, document := range documents {
		move := runstate.HeaderMove{DocumentID: document.ID, Path: document.Path, From: document.CheckedAt, To: document.CheckedAt}
		check, checked := latest[document.ID]
		trueSince := checked && check.Answer == doccoverage.AnswerStillTrue && !check.At.Before(document.Revised)
		if trueSince && document.DescribesCode() && (check.Commit != document.CheckedAt || document.BuiltMissing() && check.Built != "") {
			onBranch, err := git.OnBranch(ctx, check.Commit, head)
			if err != nil {
				return nil, fmt.Errorf("read where %s was last checked: %w", document.ID, err)
			}
			if onBranch {
				// A still true answer that saw only a change later than the
				// starting point a check that sent nothing left clears nothing
				// (docs/designs/checking-documents-too-large-to-check.md,
				// point 2), so it moves nothing either.
				saw, err := check.Resolve(document.CheckedAt).SawEverything(ctx, git, document.Revised)
				if err != nil {
					return nil, fmt.Errorf("read whether the last check of %s saw everything since its starting point: %w", document.ID, err)
				}
				onBranch = saw
			}
			if onBranch && document.CheckedAt != "" && check.Commit != document.CheckedAt {
				later, err := git.OnBranch(ctx, document.CheckedAt, check.Commit)
				if err != nil {
					return nil, fmt.Errorf("read where %s was last checked: %w", document.ID, err)
				}
				if later {
					move.To = check.Commit
				}
			}
			if onBranch && document.BuiltMissing() && artifact.Built(check.Built).Valid() {
				move.Built = check.Built
			}
		}
		if document.Kind != doccoverage.KindInvariant && document.Path != "" {
			chain := parentChain(all, document)
			// A file that cannot be read here is left as it is; next week's
			// landing reads it again.
			text, err := git.Show(ctx, head, document.Path)
			if err != nil && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if stale, staleErr := doccoverage.PartOfStale(text, chain); err == nil && staleErr == nil && stale {
				move.RewritePartOf, move.PartOf = true, chain
			}
		}
		if move.MovesCheckedAt() || move.Built != "" || move.RewritePartOf {
			moves = append(moves, move)
		}
	}
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].Path < moves[j].Path })
	return moves, nil
}

// maxParentChain bounds how far up a chain is followed, as the write of a
// document bounds it (artifact.ParentChain).
const maxParentChain = 32

// parentChain is the ids above document in the tree, the top first, worked
// out from all as artifact.ParentChain works it out from the artifact set: a
// parent that names no document in force ends the chain there, and so does a
// loop.
func parentChain(all []doccoverage.Document, document doccoverage.Document) []string {
	byID := make(map[string]doccoverage.Document, len(all))
	for _, each := range all {
		byID[each.ID] = each
	}
	var chain []string
	seen := map[string]bool{document.ID: true}
	parent := strings.TrimSpace(document.Parent)
	for parent != "" && !seen[parent] && len(chain) < maxParentChain {
		seen[parent] = true
		chain = append([]string{parent}, chain...)
		above, found := byID[parent]
		if !found {
			break
		}
		parent = strings.TrimSpace(above.Parent)
	}
	return chain
}
