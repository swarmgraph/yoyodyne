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
		return ownSlotsAccount(sessions, reading, waiting, readLatestPull(sources), now), ""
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
	switch {
	case account.Cause == ownership.EmptySlotHold && account.Hold != "":
		record.Hold = account.Hold
	case account.Cause == ownership.EmptySlotHold && reading.held:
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
// empty, beside ready work, before the read model says so itself
// (ownSlotsAccount). It is several polls, so a slot the next poll fills is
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
	// An account kept by the move to the new home leaves nothing waiting: the
	// wait begins at the first pull after the move that leaves a slot empty.
	if latest != nil && latest.ForTheMove() && latest.At.After(started) {
		started = latest.At
	}
	if latest != nil && !latest.Cleared && !latest.ForTheMove() {
		return emptySince(sessions, newest, *latest)
	}
	if pulled.After(started) {
		return pulled
	}
	return started
}

// emptySince is when the session's current stretch of leaving a slot empty
// beside ready work began: its first account that left one empty after the
// last that left none, or that left them for the move to the new home. Other
// reasons that change within the stretch do not restart it, because ready work
// has been waiting throughout. It is the account's own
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
		case recorded.Cleared || recorded.ForTheMove():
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

// ownSlotsAccount is the account the read model makes itself where the
// scheduler's last word is that no slot stands empty, yet this reading finds a
// developer slot free and ready work startable. It names the cause the
// scheduler's own records show, never a guess: a hold on new work where one
// stands; the scheduler's latest pull, where it has been running far longer
// than a pull takes (pull.running), with how long; the runs the scheduler last
// counted against every slot, where some of them have since gone to wait on
// GitHub's checks and so hold no slot; and otherwise a free slot the scheduler
// has not reported, with what it last said. A run that waits on GitHub's checks
// is named only where the scheduler counted it.
//
// Its evidence that a slot came free is a run that went to wait on GitHub's
// checks after the scheduler's last word (freedSince), or a pull running past
// its bound, which is dated from when that pull began. It answers nothing
// before the free slot has stood for forgeWaitStands, or where no word of the
// newest session watching is on record to measure from.
func ownSlotsAccount(sessions []runstate.WatchTransition, reading emptySlotsReading, waiting []RunningRun, pull latestPull, now time.Time) *EmptySlots {
	if reading.free < 1 || reading.startable < 1 {
		return nil
	}
	newest := newestSession(sessions)
	if newest == "" {
		return nil
	}
	var last *runstate.WatchTransition
	for index := range sessions {
		if sessions[index].EmptySlots != nil && (last == nil || !sessions[index].EmptySlots.At.Before(last.EmptySlots.At)) {
			last = &sessions[index]
		}
	}
	// A word from before the newest session started is from before a restart,
	// and the session now choosing has not made its first pull.
	if last != nil && (!last.EmptySlots.Cleared || last.SessionID != newest) {
		return nil
	}
	forge := map[string]bool{}
	var began []time.Time
	for _, run := range waiting {
		if run.WaitingForCI {
			forge[run.WorkItemID] = true
			began = append(began, now.Add(-run.CIWaited))
		}
	}
	running := pull.running(newest, now)
	var since time.Time
	switch {
	case last != nil && len(forge) > 0:
		// What the scheduler last said was that no slot stood empty; the reading
		// finding one free since then is the disagreement. It began no earlier than
		// that word, and no earlier than the first of these runs to stop working
		// after it: the scheduler writes again only when what it says changes, so its
		// word that every slot was taken stands unchanged while the runs it counted
		// go on developing, and is not evidence that a slot stood empty all along.
		since = freedSince(last.EmptySlots.At, began)
	case running:
		since = pull.at
	default:
		return nil
	}
	if running && pull.at.Before(since) {
		since = pull.at
	}
	if now.Sub(since) < forgeWaitStands {
		return nil
	}
	account := runstate.EmptySlots{FreeSlots: reading.free, Ready: reading.startable, Since: since, At: since}
	if last != nil {
		account.At = last.EmptySlots.At
	}
	record := ownership.Record{}
	switch {
	case reading.held:
		account.Cause, account.Reason = ownership.EmptySlotHold, "new work is held, so nothing is started into a free slot: "+reading.intake.Says()
		record = intakeHoldRecord(reading.intake)
	case running:
		account.Cause, account.Reason = ownership.EmptySlotPullRunning, fmt.Sprintf("the scheduler's pull that began at %s has been running for %s, and nothing is started into a free slot until it ends",
			localMoment(pull.at), spanSaid(now.Sub(pull.at)))
	case last != nil && countedNowWaiting(*last.EmptySlots, forge) != nil:
		counted := countedNowWaiting(*last.EmptySlots, forge)
		account.Cause = ownership.EmptySlotStillCounted
		account.CountedFor = counted
		account.Reason = fmt.Sprintf("the scheduler last counted every developer slot taken, at %s, by %s; since then %s gone to wait on GitHub's checks, which holds no developer slot, and the scheduler has not reported a slot free%s",
			localMoment(last.EmptySlots.At), strings.TrimPrefix(last.EmptySlots.Says(), "no developer slot is left empty while ready work waits: every developer slot is counted taken, by "),
			waitedOn(counted), pull.latest(newest))
	default:
		account.Cause = ownership.EmptySlotUnreported
		account.Reason = fmt.Sprintf("no run has been working in %s since %s, and the scheduler has reported none empty since %s, when it said %s%s",
			slotsFree(reading.free), localMoment(since), localMoment(last.EmptySlots.At), last.EmptySlots.Says(), pull.latest(newest))
	}
	account.Reason = singleLine(account.Reason, runstate.MaxWatchReasonBytes)
	record.EmptySlot = account.Cause
	return &EmptySlots{EmptySlots: account, SessionID: newest, Owner: ownership.Resolve(ownership.KindEmptySlot, record)}
}

// countedNowWaiting is the items the scheduler last counted against every
// developer slot that now wait on GitHub's checks, in the order it named them,
// or nil where it counted none of them, or did not count every slot taken.
func countedNowWaiting(word runstate.EmptySlots, forge map[string]bool) []string {
	if word.Ended != runstate.EmptySlotsEveryTaken {
		return nil
	}
	var counted []string
	for _, holder := range word.TakenBy {
		if forge[holder.WorkItemID] {
			counted = append(counted, holder.WorkItemID)
		}
	}
	return counted
}

// waitedOn is the items named as the subject of "gone to wait".
func waitedOn(ids []string) string {
	if len(ids) == 1 {
		return ids[0] + " has"
	}
	return strings.Join(ids[:len(ids)-1], ", ") + " and " + ids[len(ids)-1] + " have"
}

// latestPull is when the session holding the watch began its latest pull, as it
// stamped beside the watch lock (runstate.WatchHolder.PulledAt), and the bound
// past which a pull that has not been followed by another is said to be still
// running. session is the holder's session, and at is zero where no stamp
// could be read.
type latestPull struct {
	session string
	at      time.Time
	bound   time.Duration
}

// readLatestPull reads the pull stamp. The bound is forgeWaitStands, or two of
// the scheduler's poll intervals where that is longer, so a session waiting
// out its poll between pulls is never said to be running a pull.
func readLatestPull(sources Sources) latestPull {
	poll := sources.WorkPoll
	if poll <= 0 {
		poll = defaultWorkPoll
	}
	read := latestPull{bound: max(forgeWaitStands, 2*poll)}
	if sources.WatchPulls == nil {
		return read
	}
	holder, found, err := sources.WatchPulls.Holder()
	if err != nil || !found || holder.PulledAt == nil {
		return read
	}
	read.session, read.at = holder.SessionID, *holder.PulledAt
	return read
}

// defaultWorkPoll is the scheduler's poll interval where the reading was not
// given the configured one: the configuration's own default.
const defaultWorkPoll = time.Minute

// running reports a pull by the newest session watching that began past the
// bound and has not been followed by another. The watch log the reading took
// already reads a session whose process is gone as stopped
// (SessionsAsTheyStand), so a stamp left by a dead session names no session
// that is still watching.
func (p latestPull) running(newest string, now time.Time) bool {
	return !p.at.IsZero() && p.session == newest && now.Sub(p.at) >= p.bound
}

// latest is a clause naming when the scheduler's latest pull began, so a
// reader can see the scheduler is pulling while its word stands unchanged;
// empty where no stamp of the newest session could be read.
func (p latestPull) latest(newest string) string {
	if p.at.IsZero() || p.session != newest {
		return ""
	}
	return "; its latest pull began at " + localMoment(p.at)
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
