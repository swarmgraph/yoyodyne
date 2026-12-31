package runstate

// The weekly header landing (docs/designs/design-document-upkeep.md, section
// 5): once a week the harness lands one change that moves checked_at, in the
// header of every document its record of document checks says was still true
// at a later commit, to that commit, writes a built value the record holds
// into a header that has none, and rewrites a "Part of" line that no longer
// matches the chain of parents (docs/designs/documents-pass.md, decisions 3
// and 4). The run is the harness's own: no role
// wrote the change, no conversation holds it, nothing is confirmed, and no
// document's revision log gains an entry. It is still checked with the
// document checks and reviewed independently, and it is counted against the
// document landings, never a developer slot.

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// MaxHeaderMoves bounds how many documents one weekly header landing moves,
// and MaxHeaderFieldBytes each document id and path it records.
// MaxHeaderChain bounds the chain of parents one move writes, as the write
// of a document bounds it (artifact.ParentChain).
const (
	MaxHeaderMoves      = 500
	MaxHeaderFieldBytes = 1024
	MaxHeaderChain      = 32
)

// HeaderLanding is what one weekly header landing is for: the week it was
// made in, which of the week's tries it is, the target branch commit it was
// worked out at, and each header it moves.
type HeaderLanding struct {
	// Week is the Monday the week began, as the week's budget for document
	// upkeep counts it, and with Try names the landing: at most one a week
	// merges.
	Week time.Time `json:"week"`
	// Try is how many landings of the week were handed back before this one
	// (headerweek.go), zero for the first.
	Try int `json:"try,omitempty"`
	// TargetCommit is the target branch commit the moves were worked out at.
	TargetCommit string       `json:"target_commit"`
	Moves        []HeaderMove `json:"moves"`
}

// HeaderMove is what the landing changes in one document's header
// (docs/designs/documents-pass.md, decisions 3 and 4): its checked_at moved
// from one commit to a later one, where the record of document checks found it
// still true; built written where the record holds a value the header does not; and the "Part of" line under its title rewritten
// where it no longer matches the chain of parents. From and To are the same,
// or both empty for a header that records no checked_at, where checked_at
// does not move.
type HeaderMove struct {
	DocumentID string `json:"document_id"`
	Path       string `json:"path"`
	From       string `json:"from"`
	To         string `json:"to"`
	// Built is the value written into the header, empty where built is left as
	// it is, and BuiltFrom the value it replaces, empty for a header that
	// records none.
	Built     string `json:"built,omitempty"`
	BuiltFrom string `json:"built_from,omitempty"`
	// RewritePartOf says the "Part of" line is written afresh from PartOf, the
	// chain of parents from the top of the tree down; an empty chain removes it.
	RewritePartOf bool     `json:"rewrite_part_of,omitempty"`
	PartOf        []string `json:"part_of,omitempty"`
}

// MovesCheckedAt reports a move that changes checked_at.
func (m HeaderMove) MovesCheckedAt() bool { return m.From != m.To }

// RunID is the run that makes this try at the week's landing. It follows from
// the week and the try alone, so the week's tries are found without a list of
// them (ReadHeaderWeek).
func (l HeaderLanding) RunID() string {
	named := "document headers\x00" + l.Week.UTC().Format(time.RFC3339)
	if l.Try > 0 {
		named += fmt.Sprintf("\x00try %d", l.Try)
	}
	sum := sha256.Sum256([]byte(named))
	return fmt.Sprintf("run-%x", sum[:16])
}

// WorkItemID is the bookkeeping item the run is recorded under: its own run
// identifier, as a document run's is, which no item the tracker holds can be.
func (l HeaderLanding) WorkItemID() string { return l.RunID() }

// Paths is every file the landing may change, in the order of its moves.
func (l HeaderLanding) Paths() []string {
	paths := make([]string, 0, len(l.Moves))
	for _, move := range l.Moves {
		paths = append(paths, move.Path)
	}
	return paths
}

// Move is the move of the document at file, and false where the landing moves
// none there.
func (l HeaderLanding) Move(file string) (HeaderMove, bool) {
	for _, move := range l.Moves {
		if move.Path == file {
			return move, true
		}
	}
	return HeaderMove{}, false
}

// Validate refuses a landing that names no week, no target commit, no move, a
// move that changes nothing or moves checked_at other than to a different full
// commit, a built value that is not one of the three, or one file twice.
func (l HeaderLanding) Validate() error {
	if l.Week.IsZero() {
		return errors.New("a weekly header landing names the week it was made in")
	}
	if l.Try < 0 || l.Try >= maxHeaderTriesPerWeek {
		return fmt.Errorf("a week's header landing is tried at most %d times, not %d", maxHeaderTriesPerWeek, l.Try+1)
	}
	if !commitPattern.MatchString(l.TargetCommit) {
		return fmt.Errorf("a weekly header landing's target commit must be a full commit hash, not %q", l.TargetCommit)
	}
	if len(l.Moves) == 0 || len(l.Moves) > MaxHeaderMoves {
		return fmt.Errorf("a weekly header landing moves between 1 and %d headers, not %d", MaxHeaderMoves, len(l.Moves))
	}
	var seen []string
	for _, move := range l.Moves {
		clean := path.Clean(move.Path)
		switch {
		case strings.TrimSpace(move.DocumentID) == "":
			return errors.New("each header a weekly header landing moves names its document")
		case len(move.DocumentID) > MaxHeaderFieldBytes || len(move.Path) > MaxHeaderFieldBytes:
			return fmt.Errorf("a weekly header landing records a document id and path of at most %d bytes each", MaxHeaderFieldBytes)
		case move.Path == "" || clean != move.Path || path.IsAbs(clean) || strings.HasPrefix(clean, "../"):
			return fmt.Errorf("the header of %s is moved in a repository path, not %q", move.DocumentID, move.Path)
		case slices.Contains(seen, move.Path):
			return fmt.Errorf("a weekly header landing moves the header of %s once", move.Path)
		case move.MovesCheckedAt() && (!commitPattern.MatchString(move.From) || !commitPattern.MatchString(move.To)):
			return fmt.Errorf("the header of %s is moved between full commit hashes", move.Path)
		case !move.MovesCheckedAt() && move.From != "" && !commitPattern.MatchString(move.From):
			return fmt.Errorf("the header of %s is checked at a full commit hash, not %q", move.Path, move.From)
		case !move.MovesCheckedAt() && move.Built == "" && !move.RewritePartOf:
			return fmt.Errorf("the landing changes nothing in the header of %s", move.Path)
		case move.Built != "" && !artifact.Built(move.Built).Valid():
			return fmt.Errorf("the landing writes built %q into %s, which is not proposed, partly built or built", move.Built, move.Path)
		case move.BuiltFrom != "" && (!artifact.Built(move.BuiltFrom).Valid() || move.Built == "" || move.Built == move.BuiltFrom):
			return fmt.Errorf("the landing replaces built %q with %q in %s, and each has to be one of the three values and not the other", move.BuiltFrom, move.Built, move.Path)
		case len(move.PartOf) > 0 && !move.RewritePartOf:
			return fmt.Errorf("the landing names a chain of parents for %s without rewriting its Part of line", move.Path)
		case len(move.PartOf) > MaxHeaderChain:
			return fmt.Errorf("the chain of parents the landing writes for %s names at most %d documents, not %d", move.Path, MaxHeaderChain, len(move.PartOf))
		}
		for _, parent := range move.PartOf {
			if strings.TrimSpace(parent) == "" || len(parent) > MaxHeaderFieldBytes || strings.ContainsAny(parent, "\r\n") {
				return fmt.Errorf("the chain of parents the landing writes for %s names each document by an id of one line and at most %d bytes", move.Path, MaxHeaderFieldBytes)
			}
		}
		seen = append(seen, move.Path)
	}
	return nil
}

// NamesItselfAsItem reports a run of the harness's own recorded under its own
// run identifier in place of a work item, which no item the tracker holds can
// be, other than a document publication: the weekly header landing. Nothing
// about such a run can be written to the tracker, so a decision about its stop
// is kept on the run's own record alone, and only a wait, an escalation or,
// for a header landing, a retirement answers it (DecisionsAccepted). A document publication is recorded the same
// way and answered by its own two decisions (DocumentDecision).
func (s State) NamesItselfAsItem() bool {
	run := strings.TrimSpace(s.RunID)
	return s.Document == nil && run != "" && strings.TrimSpace(s.WorkItemID) == run
}

// StoppedHeaderLanding reports a weekly header landing that stopped without
// landing and has not been retired: one that ended, or one still in flight
// with a stop on its record. One waiting in the merge queue has not stopped.
// It is what the next landing made, of the same week or a later one, retires
// before it is worked out (headerweek.go).
func (s State) StoppedHeaderLanding() bool {
	if s.Headers == nil || s.DocumentDecision != nil || s.Status == StatusSucceeded || s.MergeQueueSays() != "" {
		return false
	}
	if s.Status.Terminal() {
		return true
	}
	_, stopped := s.LatestStop()
	return stopped
}

// HoldsHeaderLanding reports a weekly header landing in flight. It holds one
// of the document landings (HoldsDocumentLanding), never a developer slot.
func (s State) HoldsHeaderLanding() bool {
	return s.Status.InFlight() && s.Headers != nil
}

// RetiredCheckout is the checkout a retired header landing left, as its
// removal left it: when it was removed and the ref any uncommitted work in it
// was captured to.
type RetiredCheckout struct {
	At            time.Time
	PreservedWork string
}

// HeaderLandingRetired records the retirement of a stopped weekly header
// landing in one write on the run's own record: the decision, the pull
// request as closing it left it, the checkout's removal, and, for a run still
// in flight, its ending, which gives back the document landing it held
// (HoldsDocumentLanding). The retirement spends nothing, and a write that fails
// leaves the record as it was. The same retirement recorded again changes
// nothing; any other decision on a run already retired is refused.
type HeaderLandingRetired struct {
	Decision DocumentDecision
	// PullRequest is the run's pull request as closing it left it, nil where
	// the run had none.
	PullRequest *PullRequest
	// Checkout is set where the run's checkout was removed.
	Checkout *RetiredCheckout
	// BranchRemoved says the run's local branch was deleted.
	BranchRemoved bool
}

func (u HeaderLandingRetired) apply(state *State) (bool, error) {
	decision := u.Decision
	switch {
	case state.Headers == nil:
		return false, fmt.Errorf("run %s is not a weekly header landing, so it is not retired as one", state.RunID)
	case decision.Decision != DocumentDecisionRetire:
		return false, fmt.Errorf("a weekly header landing's run is never run again, so its only decision of this kind is %q, not %q", DocumentDecisionRetire, decision.Decision)
	case state.DocumentDecision != nil && state.DocumentDecision.DecidedAt.Equal(decision.DecidedAt):
		return false, nil
	case state.DocumentDecision != nil:
		return false, fmt.Errorf("run %s was already retired at %s, which stands", state.RunID, state.DocumentDecision.DecidedAt.UTC().Format(time.RFC3339))
	case state.Status == StatusSucceeded:
		return false, fmt.Errorf("run %s succeeded, so there is no stopped landing to retire", state.RunID)
	}
	at := decision.DecidedAt.UTC()
	state.DocumentDecision = &decision
	if u.PullRequest != nil {
		published := *u.PullRequest
		state.PullRequest = &published
	}
	if u.Checkout != nil {
		swept := u.Checkout.At.UTC()
		state.WorktreeRemoved, state.WorktreeSweptAt = true, &swept
		if u.Checkout.PreservedWork != "" {
			state.PreservedWorkRef = u.Checkout.PreservedWork
		}
	}
	if u.BranchRemoved {
		state.BranchRemoved, state.BranchSweptAt = true, &at
	}
	if !state.Status.Terminal() {
		// A run that has ended carries no instruction to take it up again, so
		// every wait it was parked on ends with it, as a retired run's do in
		// the orchestrator (clearRecordedParks).
		state.UsageLimitResetsAt, state.UsageLimitPausedSince, state.UsageLimitResetUnknown = nil, nil, false
		state.PauseCause, state.ProviderStop = "", ""
		state.DirectivePause, state.DependencyPause, state.EpicWait, state.ReadingGuardWait = nil, nil, nil, nil
		state.CIWait, state.TrackerPause, state.OperatorHeldSince, state.RedeployStop = nil, nil, nil, nil
		state.Status, state.CompletedAt, state.Blocker = StatusCancelled, &at, ""
		state.Failure = fmt.Sprintf("retired by %s: %s", decision.DecidedBy, strings.TrimSpace(decision.Reason))
	}
	state.UpdatedAt = at
	return true, nil
}
