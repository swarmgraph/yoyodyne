package readmodel

// A stretch of developer idleness, as the unmet-goal review counts it
// (docs/designs/unmet-goal-review.md, section 1): from the first moment at
// least one developer slot is free and the scheduler has nothing it may start
// for it, until a developer run starts.
//
// It is worked out from the scheduler's own accounts of its empty slots on the
// watch log (runstate.EmptySlots), as the stall and the empty-slot line are, so
// nothing new is recorded for it. An account that leaves a slot empty, for any
// cause but a slot still counted taken, and a cleared account that found no
// ready work for a free slot, are both idle: the slot is free and the scheduler
// may start nothing into it, whether the queue is empty or every ready item in
// it is held. A cleared account that filled the free slots or counted every
// slot taken ends the stretch, and so does a bare cleared account, which says
// no slot stands empty without saying why.
//
// The scheduler writes an account only when it changes, so a run started into
// one slot while another stays free with nothing ready can leave the log
// unchanged. The caller therefore also asks the run index when a developer run
// last started, and a start at or after the stretch's beginning starts the
// stretch again from that moment (IdleStretch.After).

import (
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// IdleStretch is the stretch of developer idleness standing at a reading.
type IdleStretch struct {
	// Since is when the stretch began.
	Since time.Time
	// SessionID is the watch session whose latest account it rests on.
	SessionID string
}

// After is the stretch as it stands once a developer run that started at
// started is taken into account: a run that started at or after the stretch
// began ends it, and the slot it left free is idle again only from then.
func (s IdleStretch) After(started time.Time) IdleStretch {
	if !started.IsZero() && !started.Before(s.Since) {
		s.Since = started
	}
	return s
}

// idleAccount reports whether one account says a slot stands free with
// nothing the scheduler may start into it.
func idleAccount(account runstate.EmptySlots) bool {
	if account.Cleared {
		return account.Ended == runstate.EmptySlotsNoReadyWork
	}
	return account.Cause != ownership.EmptySlotStillCounted && !account.ForTheMove()
}

// CurrentIdleStretch is the stretch of idleness the watch log says stands now,
// and false where none does: no session is watching, the newest session
// watching has not yet written an account of its own, or its latest account is
// not idle. The stretch is counted across sessions, so a scheduler restarted
// onto a new build over idle slots does not start it again, and only from the
// accounts in the order they were written.
func CurrentIdleStretch(sessions []runstate.WatchTransition) (IdleStretch, bool) {
	newest := newestSession(sessions)
	if newest == "" {
		return IdleStretch{}, false
	}
	type written struct {
		session string
		account runstate.EmptySlots
	}
	var accounts []written
	for _, transition := range sessions {
		if transition.EmptySlots != nil {
			accounts = append(accounts, written{session: transition.SessionID, account: *transition.EmptySlots})
		}
	}
	sort.SliceStable(accounts, func(first, second int) bool { return accounts[first].account.At.Before(accounts[second].account.At) })
	if len(accounts) == 0 || accounts[len(accounts)-1].session != newest {
		return IdleStretch{}, false
	}
	var since time.Time
	for _, recorded := range accounts {
		switch {
		case !idleAccount(recorded.account):
			since = time.Time{}
		case since.IsZero():
			since = recorded.account.At
		}
	}
	if since.IsZero() {
		return IdleStretch{}, false
	}
	return IdleStretch{Since: since, SessionID: newest}, true
}
