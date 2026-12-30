package doccheck

// Making the week's header landing again without the next daily pass. The
// watch that makes the daily pass also looks, every HeaderLookEvery, at the
// week's last landing: one still open, or handed back only because it no
// longer merges with its next try due, is taken up through the weekly step
// alone (UpkeepPass.LandHeadersAgain). The look runs beside a pass under way,
// which may take hours, and never holds one up: whichever reaches the weekly
// step first makes it, and the other goes on without it.

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// HeaderLookEvery is how often the watch looks for a landing to make again,
// short enough that one is started within ten minutes of its hand-back.
const HeaderLookEvery = 5 * time.Minute

// weeklyHeaders is landHeaders for the daily pass, and nothing where the look
// between passes is at the weekly step.
func (p UpkeepPass) weeklyHeaders(ctx context.Context, week time.Time, head string, documents []doccoverage.Document, latest map[string]doccoverage.CheckResult) (HeaderResult, error) {
	if p.headerStep != nil {
		if !p.headerStep.TryLock() {
			return HeaderResult{}, nil
		}
		defer p.headerStep.Unlock()
	}
	return p.landHeaders(ctx, week, head, p.headerDocuments(documents), documents, latest, false)
}

// lookAtHeaders looks for a landing to take up, beside the supervisor's loop,
// where HeaderLookEvery has gone by since the last look. The caller holds w.mu.
func (w *PassWatch) lookAtHeaders(ctx context.Context, now time.Time) {
	if w.Runs == nil || w.Record == nil || !w.headersAt.IsZero() && now.Sub(w.headersAt) < HeaderLookEvery {
		return
	}
	w.headersAt = now
	go func() {
		if w.Moving != nil {
			if _, underway, err := w.Moving.Underway(); err != nil || underway {
				return
			}
		}
		owed, err := w.headersOwed(now)
		if err != nil || !owed {
			w.sayOfHeaders(err)
			return
		}
		// Taken only once this week is known to have a landing to take up, so a
		// look never keeps the daily pass from making the week's first.
		if !w.headerStep.TryLock() {
			return
		}
		defer w.headerStep.Unlock()
		pass, err := w.Pass()
		if err != nil {
			w.sayOfHeaders(err)
			return
		}
		result, err := pass.LandHeadersAgain(ctx)
		if ctx.Err() != nil {
			// The supervisor is stopping, which says nothing about the landing.
			return
		}
		w.sayOfHeaders(err)
		w.logHeaders(result)
	}()
}

// headersOwed reports the week's last landing having anything to take up: its
// run is open or waits in a merge queue, or its next try is due.
func (w *PassWatch) headersOwed(now time.Time) (bool, error) {
	lines, err := w.Record.Headers()
	if err != nil {
		return false, err
	}
	var week time.Time
	for _, line := range lines {
		if line.Week.After(week) {
			week = line.Week
		}
	}
	if week.IsZero() || !now.Before(week.AddDate(0, 0, 7)) {
		return false, nil
	}
	made, err := runstate.ReadHeaderWeek(week, w.Runs)
	if err != nil {
		return false, err
	}
	last, tried := made.Last()
	if tried && (!last.Status.Terminal() || last.MergeQueueSays() != "") {
		return true, nil
	}
	next, due := made.NextTry()
	return due && !now.Before(next), nil
}

// sayOfHeaders logs why a look came to nothing, once for each reason in a row.
func (w *PassWatch) sayOfHeaders(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	said := ""
	if err != nil {
		said = err.Error()
	}
	if said != "" && said != w.headersSaid {
		w.log("the weekly header landing could not be made again, and is looked at again every %s: %s", HeaderLookEvery, said)
	}
	w.headersSaid = said
}

// logHeaders says what the weekly step did.
func (w *PassWatch) logHeaders(result HeaderResult) {
	for _, retired := range result.Retired {
		w.log("%s", retired)
	}
	if result.Started {
		w.log("the weekly header landing brings %d document header(s) up to date", len(result.Moves))
	}
	for _, settled := range result.Settled {
		w.log("the weekly header landing of run %s %s", settled.RunID, settled.Outcome)
	}
}
