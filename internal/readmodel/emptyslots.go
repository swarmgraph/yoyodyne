package readmodel

// A developer slot the scheduler left empty while ready work waited, read once
// for every surface that says it: the running line `yoyo status` prints, and the
// health check.
//
// The scheduler names why each time it leaves a slot empty and writes it onto
// the watch log when its account changes (runstate.EmptySlots,
// orchestrator/emptyslots.go). This reads the latest account back, keeps it
// only while it still describes the machine — the session that wrote it still
// watching and the newest one watching, a slot still free by this reading, and
// ready work still waiting — and only once ready work has waited beside an
// empty slot past the bound the stall alarm uses, and not while the scheduler
// is moving onto a new build within that move's limit, and asks the ownership
// registry who moves it.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// EmptySlots is the scheduler's standing account of the developer slots it
// left empty while ready work waited, with who moves it.
type EmptySlots struct {
	runstate.EmptySlots
	// SessionID is the watch session that wrote it.
	SessionID string `json:"session_id"`
	// Owner is the ownership registry's answer for it.
	Owner ownership.Answer `json:"owner"`
}

// Whose is who moves it and what they do, in the words a surface prints.
func (e EmptySlots) Whose() string {
	return e.Owner.Owner.Possessive() + " to move: " + e.Owner.Remedy
}

// Problem is the account as the one sentence the running line and the health
// check say, with since when.
func (e EmptySlots) Problem(now time.Time) string {
	return fmt.Sprintf("%s. This has stood since %s (%s), and it is %s",
		e.Says(), localMoment(e.Since), agoSaid(now.Sub(e.Since)), e.Whose())
}

// LatestEmptySlots is the latest account of empty slots on the watch log that
// still stands: not cleared, and written by a session that has not stopped
// since. It answers nothing where no session ever wrote one.
func LatestEmptySlots(sessions []runstate.WatchTransition) (runstate.EmptySlots, string, bool) {
	var latest *runstate.WatchTransition
	stopped := make(map[string]time.Time)
	for index := range sessions {
		transition := &sessions[index]
		if transition.State == runstate.WatchStopped && transition.At.After(stopped[transition.SessionID]) {
			stopped[transition.SessionID] = transition.At
		}
		if transition.EmptySlots == nil {
			continue
		}
		if latest == nil || !transition.EmptySlots.At.Before(latest.EmptySlots.At) {
			latest = transition
		}
	}
	if latest == nil || latest.EmptySlots.Cleared {
		return runstate.EmptySlots{}, "", false
	}
	if end, ended := stopped[latest.SessionID]; ended && !end.Before(latest.EmptySlots.At) {
		return runstate.EmptySlots{}, "", false
	}
	return *latest.EmptySlots, latest.SessionID, true
}

// emptySlotsReading is what the standing reads beside the account to decide
// whether it still describes the machine: how many developer slots this
// reading finds free, or -1 where the runs could not be read, and how many
// items it finds startable, or -1 where the queue could not be read.
type emptySlotsReading struct {
	free      int
	startable int
	intake    runstate.IntakeHold
	held      bool
}

// readEmptySlots is the standing account of empty slots, or nil where none
// stands. An account the reading contradicts — every slot taken now, or no
// startable work where the scheduler could not read the queue — is dropped,
// because the scheduler writes again only once it next polls; a slot still
// counted as taken is kept whatever the count says, because the count is what
// it is about.
func readEmptySlots(sources Sources, reading emptySlotsReading, waiting []RunningRun, now time.Time) (*EmptySlots, string) {
	if sources.Sessions == nil {
		return nil, ""
	}
	sessions, err := sources.Sessions.List()
	if err != nil {
		return nil, fmt.Sprintf("why a developer slot stands empty could not be read: %v", err)
	}
	// A scheduler moving onto a new build leaves its slots empty on purpose,
	// and says so with its drain; within the move's limit that is not a
	// problem, as it is not a stall (ReadBuildMove).
	if move, moving := ReadBuildMove(sessions); moving && move.Standing(now) {
		return nil, ""
	}
	account, session, standing := LatestEmptySlots(sessions)
	if !standing {
		return forgeWaitSlots(sessions, reading, waiting, now), ""
	}
	// An account from a session older than the newest one watching is from
	// before a restart: the session now choosing has not made its first pull,
	// so nothing it could have done is late yet.
	if session != newestSession(sessions) {
		return nil, ""
	}
	// A slot left empty for less than the bound is a gap between polls, not a
	// problem: the stretch is measured from the first account of this session
	// that left a slot empty after the last that left none.
	if now.Sub(emptySince(sessions, session, account)) < EmptySlotsProblemAfter {
		return nil, ""
	}
	if account.Cause != ownership.EmptySlotStillCounted && reading.free == 0 {
		return nil, ""
	}
	if account.ReadyUnread && reading.startable == 0 {
		return nil, ""
	}
	record := ownership.Record{EmptySlot: account.Cause}
	if account.Cause == ownership.EmptySlotHold && reading.held {
		record = intakeHoldRecord(reading.intake)
		record.EmptySlot = account.Cause
	}
	return &EmptySlots{EmptySlots: account, SessionID: session, Owner: ownership.Resolve(ownership.KindEmptySlot, record)}, ""
}

// EmptySlotsProblemAfter is how long ready work waits beside a developer slot
// left empty before that is said as a problem. It is the stall alarm's own
// bound (DefaultStallThreshold), so the empty-slot line and the stall agree on
// when a wait stops being a gap between polls: a slot the next poll or two fill
// is not reported, and neither is one left while a restarted scheduler makes
// its first pulls.
const EmptySlotsProblemAfter = DefaultStallThreshold

// forgeWaitStands is how long the scheduler may go without reporting a free slot
// empty, beside ready work and runs waiting on GitHub's checks, before the read
// model says so itself. It is several polls, so a slot the next poll fills is
// not reported. It is measured from the later of the scheduler's last word that
// no slot stood empty and the moment a slot was first left by a run that went to
// wait on GitHub's checks after that word (freedSince), rather than from how long
// ready work has waited, so it is not EmptySlotsProblemAfter; the
// forward-progress design keeps it at five minutes.
const forgeWaitStands = 5 * time.Minute

// NewestWatchSession is newestSession for a reader outside this package: the
// stall check `yoyo reconcile` takes asks whether the session holding the watch
// is the one the watch log says is running, before trusting its pull stamp.
func NewestWatchSession(sessions []runstate.WatchTransition) string {
	return newestSession(sessions)
}

// newestSession is the watch session that started last among those that have
// not recorded a stop, or empty where none has. A session's start is its
// earliest entry on the log, notes included, since an account of empty slots
// is written as a note.
func newestSession(sessions []runstate.WatchTransition) string {
	started := make(map[string]time.Time)
	stopped := make(map[string]bool)
	for _, transition := range sessions {
		if first, seen := started[transition.SessionID]; !seen || transition.At.Before(first) {
			started[transition.SessionID] = transition.At
		}
		if transition.State == runstate.WatchStopped {
			stopped[transition.SessionID] = true
		}
	}
	newest, at := "", time.Time{}
	for session, begun := range started {
		if stopped[session] {
			continue
		}
		if newest == "" || begun.After(at) || (begun.Equal(at) && session > newest) {
			newest, at = session, begun
		}
	}
	return newest
}

// ReadyWaitingSince is the earliest moment ready work can have been waiting
// with nothing started, as the scheduler's own records on the watch log say,
// and zero where no session is running. A stall is counted from the later of
// it and the last held slot (LastHeld).
//
// Where the newest running session has an account of empty slots standing, it
// is when that stretch of leaving a slot empty beside ready work began
// (emptySince). Where it has none standing, it is when that session started:
// a session that has not left a slot empty beside ready work has not left any
// waiting, and one that has just restarted has not had a poll to start it.
// Where no session runs, nothing here dates the wait and it is zero, so the
// stall is counted from the last held slot alone. It is worked out from the
// watch log rather than recorded anywhere of its own, so every reader of the
// stall comes to the same moment and nothing new is written.
//
// pulled is when the session taking the reading of itself began its previous
// pull, and zero for any other reader. That reading comes before the session's
// next pull, so work that became ready while it slept has not been pulled. A
// pull that left no account of empty slots standing left no ready work
// waiting, so where none stands the wait is dated no earlier than that pull.
func ReadyWaitingSince(sessions []runstate.WatchTransition, pulled time.Time) time.Time {
	newest := newestSession(sessions)
	if newest == "" {
		return time.Time{}
	}
	var started time.Time
	var latest *runstate.EmptySlots
	for index := range sessions {
		transition := &sessions[index]
		if transition.SessionID != newest {
			continue
		}
		if started.IsZero() || transition.At.Before(started) {
			started = transition.At
		}
		if transition.EmptySlots != nil && (latest == nil || !transition.EmptySlots.At.Before(latest.At)) {
			latest = transition.EmptySlots
		}
	}
	if latest != nil && !latest.Cleared {
		return emptySince(sessions, newest, *latest)
	}
	if pulled.After(started) {
		return pulled
	}
	return started
}

// emptySince is when the session's current stretch of leaving a slot empty
// beside ready work began: its first account that left one empty after the
// last that left none. Reasons that change within the stretch do not restart
// it, because ready work has been waiting throughout. It is the account's own
// Since where the log holds nothing earlier.
func emptySince(sessions []runstate.WatchTransition, session string, account runstate.EmptySlots) time.Time {
	ordered := make([]runstate.EmptySlots, 0)
	for _, transition := range sessions {
		if transition.SessionID == session && transition.EmptySlots != nil {
			ordered = append(ordered, *transition.EmptySlots)
		}
	}
	sort.SliceStable(ordered, func(first, second int) bool { return ordered[first].At.Before(ordered[second].At) })
	var since time.Time
	for _, recorded := range ordered {
		switch {
		case recorded.Cleared:
			since = time.Time{}
		case since.IsZero():
			since = recorded.Since
		}
	}
	if since.IsZero() || account.Since.Before(since) {
		return account.Since
	}
	return since
}

// forgeWaitSlots is the account the read model makes itself where the scheduler
// reports no empty slot, yet this reading finds a developer slot free, ready work
// startable, and runs waiting on GitHub's checks. Such a run holds no slot
// (runstate.State.HoldsDeveloperSlot), so the slot is free and ready work should
// have been started into it; the scheduler saying nothing is the contradiction.
// It names the runs waiting so a reader sees what the slot was last used for, and
// dates the free slot from when it was left (freedSince). It answers nothing
// before that has stood for forgeWaitStands, or where no word of the newest
// session watching is on record to measure from.
func forgeWaitSlots(sessions []runstate.WatchTransition, reading emptySlotsReading, waiting []RunningRun, now time.Time) *EmptySlots {
	if reading.free < 1 || reading.startable < 1 || reading.held {
		return nil
	}
	var runs []string
	var began []time.Time
	for _, run := range waiting {
		if run.WaitingForCI {
			runs = append(runs, titled(run.Title, run.WorkItemID))
			began = append(began, now.Add(-run.CIWaited))
		}
	}
	if len(runs) == 0 {
		return nil
	}
	var last *runstate.WatchTransition
	for index := range sessions {
		if sessions[index].EmptySlots != nil && (last == nil || !sessions[index].EmptySlots.At.Before(last.EmptySlots.At)) {
			last = &sessions[index]
		}
	}
	if last == nil || !last.EmptySlots.Cleared {
		return nil
	}
	// A word from before the newest session started is from before a restart,
	// and the session now choosing has not made its first pull.
	if last.SessionID != newestSession(sessions) {
		return nil
	}
	// What the scheduler last said was that no slot stood empty; the reading
	// finding one free since then is the disagreement. It began no earlier than
	// that word, and no earlier than the first of these runs to stop working
	// after it: the scheduler writes again only when what it says changes, so its
	// word that every slot was taken stands unchanged while the runs it counted
	// go on developing, and is not evidence that a slot stood empty all along.
	since := freedSince(last.EmptySlots.At, began)
	if now.Sub(since) < forgeWaitStands {
		return nil
	}
	shown := runs
	if len(shown) > runstate.MaxEmptySlotItems {
		shown = shown[:runstate.MaxEmptySlotItems]
	}
	// What the scheduler last counted, where it said, is the other half of the
	// disagreement: a count of every slot taken names what it counted.
	counted := ""
	if last.EmptySlots.Ended == runstate.EmptySlotsEveryTaken {
		counted = "; the scheduler last counted every developer slot taken"
		if len(last.EmptySlots.TakenBy) > 0 {
			counted = strings.TrimPrefix(last.EmptySlots.Says(), "no developer slot is left empty while ready work waits: ")
			counted = "; the scheduler last said " + counted
		}
	}
	account := runstate.EmptySlots{
		Cause: ownership.EmptySlotWaitingOnForge,
		Reason: singleLine(fmt.Sprintf("no run has been working in %s since %s, and the scheduler has reported none empty since %s%s; the runs waiting on GitHub's checks hold no developer slot: %s",
			slotsFree(reading.free), localMoment(since), localMoment(last.EmptySlots.At), counted, strings.Join(shown, ", ")), runstate.MaxWatchReasonBytes),
		FreeSlots: reading.free,
		Ready:     reading.startable,
		Since:     since,
		At:        last.EmptySlots.At,
	}
	return &EmptySlots{EmptySlots: account, SessionID: last.SessionID, Owner: ownership.Resolve(ownership.KindEmptySlot, ownership.Record{EmptySlot: account.Cause})}
}

// freedSince is when a slot can first have stood free beside the runs waiting
// on GitHub's checks: the earliest moment one of them began waiting, among
// those that began at or after the scheduler's last word (said), or that word
// itself where none did. A run that began waiting before the word was already
// waiting when the scheduler counted every slot taken, so the slot it left had
// been filled again by then and says nothing about the one free now.
func freedSince(said time.Time, began []time.Time) time.Time {
	var since time.Time
	for _, at := range began {
		if at.Before(said) {
			continue
		}
		if since.IsZero() || at.Before(since) {
			since = at
		}
	}
	if since.IsZero() {
		return said
	}
	return since
}

func slotsFree(free int) string {
	if free == 1 {
		return "1 developer slot"
	}
	return fmt.Sprintf("%d developer slots", free)
}

func titled(title, id string) string {
	if strings.TrimSpace(title) == "" {
		return id
	}
	return title + " (" + id + ")"
}

// renderEmptySlots is the lines the running line says the account in: the
// problem itself, and under it each ready item the scheduler passed over and
// why. It opens on "problem:" so the line stands out on a terminal that shows
// no emphasis.
func (s Standing) renderEmptySlots() string {
	var rendered strings.Builder
	if s.EmptySlots != nil {
		fmt.Fprintf(&rendered, "  problem: %s\n", s.EmptySlots.Problem(s.ObservedAt))
		for _, named := range s.EmptySlotsCountedFor() {
			fmt.Fprintf(&rendered, "    the slot is still counted for %s\n", named)
		}
		for _, item := range s.EmptySlots.Passed {
			fmt.Fprintf(&rendered, "    passed over %s: %s\n", s.named(item.WorkItemID, ""), item.Why)
		}
	}
	if s.EmptySlotsProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.EmptySlotsProblem)
	}
	return rendered.String()
}

// EmptySlotsCountedFor is each item a slot still counted as taken is counted
// for, named with its priority, labels, and title as this reading of the
// tracker holds them, so no surface shows the item by its identifier alone.
func (s Standing) EmptySlotsCountedFor() []string {
	if s.EmptySlots == nil {
		return nil
	}
	named := make([]string, 0, len(s.EmptySlots.CountedFor))
	for _, id := range s.EmptySlots.CountedFor {
		named = append(named, s.named(id, ""))
	}
	return named
}
