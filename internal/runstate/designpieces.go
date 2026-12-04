package runstate

// Which landed architect's documents name build pieces the Lead Product Manager
// has not been woken for.
//
// A design or ruling that names pieces to build reaches the backlog only when
// she admits them, so a landing that names some wakes her
// (internal/orchestrator, designlandingwake.go). What it waits on is read from
// the document run's own record, which already holds the document and its
// landing, rather than from a record of its own: the run index flags each such
// run (runIndexEntry.DesignPieces) so the wake reads no record until one
// waits, and a completed pass marks the run woken with the narrow update
// DesignPiecesWokenRecorded.

import (
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/buildpieces"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// DesignPieces is the build pieces this run's landed document names that the
// revision it replaced did not, each in the document's own words, and none
// where the run is not an architect's document that landed.
func (s State) DesignPieces() []string {
	d := s.Document
	if d == nil || d.Owner != domain.RoleArchitect || s.Status != StatusSucceeded || s.Integration == nil {
		return nil
	}
	return buildpieces.New(d.Candidate.Content, d.Candidate.Before)
}

// DesignPiecesWaiting reports a run whose landed document names build pieces
// no completed pass of the Lead Product Manager's has been woken for.
func (s State) DesignPiecesWaiting() bool {
	return s.DesignPiecesWoken == nil && len(s.DesignPieces()) > 0
}

// DesignPiecesWaitingSince is every run whose landed document names build
// pieces the Lead Product Manager has not been woken for, started at or after
// a moment, chosen by the run index. The moment keeps landings from before the
// wake existed out of it. A record that will not read is left out rather than
// refusing the listing: a landing missed is one her scheduled pass still reads.
func (s *Store) DesignPiecesWaitingSince(since time.Time) ([]State, error) {
	return s.indexed("naming build pieces not yet put to the Lead Product Manager since "+since.UTC().Format(time.RFC3339),
		func(entry runIndexEntry) bool { return entry.DesignPieces && !entry.StartedAt.Before(since) },
		func(unreadableRun) bool { return false },
		func(state State) bool { return state.DesignPiecesWaiting() && !state.StartedAt.Before(since) })
}

// DesignPiecesWokenRecorded marks a run's landed document as put to the Lead
// Product Manager by a pass that completed. A run already marked keeps its
// first moment.
type DesignPiecesWokenRecorded struct {
	At time.Time
}

func (u DesignPiecesWokenRecorded) apply(state *State) (bool, error) {
	if state.DesignPiecesWoken != nil {
		return false, nil
	}
	if len(state.DesignPieces()) == 0 {
		return false, fmt.Errorf("run %s landed no architect's document naming build pieces, so none is put to the Lead Product Manager", state.RunID)
	}
	at := u.At.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	state.DesignPiecesWoken = &at
	return true, nil
}
