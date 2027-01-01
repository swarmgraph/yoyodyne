package readmodel

// The merge queues, as every surface shows them: each queue by its target
// branch, each entry in the order it is worked, named by its work item's title
// and identifier, with the mode it was admitted in, where it stands, and why.
// The order is the one the queue's rules last chose in, as its worker's last
// pass recorded it, with the rule that put the first entry first; a queue whose
// last pass recorded no choice shows its entries in admission order.
//
// Where an entry stands is read off the queue's own records and nothing else:
// its generations, its landing record, and its handback. A change is never
// shown as landed because it was approved, or because its candidate passed its
// gate — only a landing the queue confirmed on the target is "landed" — and a
// merge asked of the forge whose outcome nothing has established is shown as
// uncertain rather than as either.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MergeQueues is the queue records the read model projects. It is satisfied
// by *runstate.MergeQueueStore.
type MergeQueues interface {
	Keys() ([]runstate.MergeQueueKey, error)
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
	Generations(key runstate.MergeQueueKey, entryID string) ([]runstate.MergeQueueGeneration, error)
	Landing(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error)
	Refusal(key runstate.MergeQueueKey) (runstate.MergeQueueRefusal, bool, error)
	LastPass(key runstate.MergeQueueKey) (runstate.MergeQueuePass, bool, error)
	// ForgeReading is the latest reading of what GitHub said the entry's merge
	// was waiting on (runstate's mergequeueforgereading.go).
	ForgeReading(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueForgeReading, bool, error)
	// PassHistory is the queue's recent passes, oldest first, which is what
	// says that its worker stopped the same way pass after pass.
	PassHistory(key runstate.MergeQueueKey) ([]runstate.MergeQueuePass, error)
}

// QueueEntryState is where one queued change stands, from a closed vocabulary
// a surface can count by.
type QueueEntryState string

const (
	// QueueEntryWaiting is a change with no candidate under verification:
	// waiting its turn, or about to be built afresh.
	QueueEntryWaiting QueueEntryState = "waiting"
	// QueueEntryVerifying is a candidate whose checks or review have not ended.
	QueueEntryVerifying QueueEntryState = "verifying"
	// QueueEntryFailed is a candidate that did not earn its gate, not yet
	// read for whose failure it is.
	QueueEntryFailed QueueEntryState = "failed"
	// QueueEntryTargetRed is a candidate whose failing check fails on the
	// target at its base too: it waits on the target being made to pass.
	QueueEntryTargetRed QueueEntryState = "waiting-on-target"
	// QueueEntryVerified is a candidate that earned its gate and has not begun
	// to land.
	QueueEntryVerified QueueEntryState = "verified"
	// QueueEntryLanding is a promotion under way.
	QueueEntryLanding QueueEntryState = "landing"
	// QueueEntryMerging is a merge asked of the forge that nothing has confirmed
	// yet: the forge has not answered, or it took the request and the pull
	// request has not been read as merged with the target holding it.
	QueueEntryMerging QueueEntryState = "merging"
	// QueueEntryForgeHolds is a merge the forge accepted and holds.
	QueueEntryForgeHolds QueueEntryState = "forge-holds"
	// QueueEntryAwaitsForge is a candidate whose pull request is open and whose
	// merge is asked for once GitHub is ready to make it.
	QueueEntryAwaitsForge QueueEntryState = "awaits-forge"
	// QueueEntryUncertain is something asked of the target or the forge whose
	// outcome nothing has established yet.
	QueueEntryUncertain QueueEntryState = "uncertain"
	// QueueEntryLanded is a landing the queue confirmed on the target, with its
	// record on the run and the work item made.
	QueueEntryLanded QueueEntryState = "landed"
	// QueueEntryRecording is a confirmed landing whose record on the run or the
	// work item is still to be made.
	QueueEntryRecording QueueEntryState = "landed-recording"
	// QueueEntryHandedBack is a change handed back: to its run for repair, or
	// to the development manager.
	QueueEntryHandedBack QueueEntryState = "handed-back"
	// QueueEntryReleased is an entry that left the queue after its merge was
	// withdrawn for something other than a defect, such as a move to the other
	// queue mode.
	QueueEntryReleased QueueEntryState = "released"
	// QueueEntrySetAside is an entry somebody set aside by a decision: it left
	// the queue with nothing written to its run's record, and its run is on the
	// development manager's list of stopped runs.
	QueueEntrySetAside QueueEntryState = "set-aside"
)

// Label is the state in ordinary words, as `yoyo status` and the dashboard
// both print it. Only a landing the queue confirmed reads "landed"; an
// approved or verified change that has not landed never does.
func (s QueueEntryState) Label() string {
	switch s {
	case QueueEntryWaiting:
		return "waiting"
	case QueueEntryVerifying:
		return "being verified"
	case QueueEntryFailed:
		return "did not pass"
	case QueueEntryTargetRed:
		return "waiting on the target"
	case QueueEntryVerified:
		return "verified, not landed yet"
	case QueueEntryLanding:
		return "landing, not confirmed yet"
	case QueueEntryMerging:
		return "merging, not landed yet"
	case QueueEntryForgeHolds:
		return "merging, held by GitHub until its requirements are met, not landed yet"
	case QueueEntryAwaitsForge:
		return "waiting for GitHub to be ready to merge it, not landed yet"
	case QueueEntryUncertain:
		return "uncertain whether it landed"
	case QueueEntryLanded:
		return "landed"
	case QueueEntryRecording:
		return "landed, record not finished"
	case QueueEntryHandedBack:
		return "handed back"
	case QueueEntryReleased:
		return "left the queue"
	case QueueEntrySetAside:
		return "set aside"
	}
	return string(s)
}

// stepWords is one step of a landing in ordinary words.
func stepWords(step runstate.MergeQueueMutation, target string, pullRequest int) string {
	switch step {
	case runstate.MergeQueueMoveTarget:
		return "moving " + target + " onto the candidate"
	case runstate.MergeQueuePushCandidate:
		return "pushing the candidate to the forge"
	case runstate.MergeQueueOpenPullRequest:
		return "opening the pull request that carries the candidate"
	case runstate.MergeQueueRequestMerge:
		if pullRequest > 0 {
			return fmt.Sprintf("asking the forge to merge pull request %d", pullRequest)
		}
		return "asking the forge to merge the candidate's pull request"
	case runstate.MergeQueueFollowTarget:
		return "bringing the local " + target + " up to the forge's"
	}
	return "a step this build does not know"
}

// pathWords is how a landing attempt lands, in ordinary words.
func pathWords(path runstate.MergeQueueLandingPath, target string) string {
	switch path {
	case runstate.MergeQueueLandLocally:
		return "moving " + target + " here"
	case runstate.MergeQueueLandLocallyThenPullRequest:
		return "moving " + target + " here and then merging its pull request"
	case runstate.MergeQueueLandThroughPullRequest:
		return "through a pull request the forge merges"
	case runstate.MergeQueueLandThroughForgeQueue:
		return "through the forge's own merge queue"
	}
	return "by a way this build does not know"
}

// handbackWords is why a change came back from the queue, in ordinary words.
// Who has it now is givenWords.
func handbackWords(continuation runstate.MergeQueueContinuation) string {
	switch continuation {
	case runstate.MergeQueueBudgetExhausted:
		return "sent back with its repair attempts used up"
	case runstate.MergeQueueMissingPrerequisite:
		return "sent back, but its run no longer has what a repair starts from"
	case runstate.MergeQueueUnattributed:
		return "sent back, but no single change can be named as the cause"
	}
	return "sent back"
}

// givenWords is who the queue gave a sent-back change to and when, or that
// nobody has it and why.
func givenWords(handback runstate.MergeQueueHandback) string {
	if given := handback.GivenAt(); given != nil {
		return givenTo(handback, " at "+localMoment(*given))
	}
	return givenTo(handback, "")
}

// givenTo is givenWords with the moment already in words, or empty where the
// reader is shown it beside. It reads the queue's record of what became of the
// change and never who was expected to move next: until the queue's step has
// finished, nobody has been given the change. A record from before that was
// kept still says where the change was put on the development manager's list.
func givenTo(handback runstate.MergeQueueHandback, at string) string {
	became := handback.Became
	switch {
	case handback.GivenAt() == nil:
		return "not given to anybody yet"
	case became == nil && handback.AwaitsDevelopmentManager():
		return "given to the development manager" + at
	case became == nil:
		return "who was given it is not recorded"
	}
	switch became.Answer {
	case runstate.HandbackToDeveloper:
		return "given to the developer" + at + " to bring it up to date"
	case runstate.HandbackToDevelopmentManager:
		return "given to the development manager" + at
	case runstate.HandbackToDocumentOwner:
		return fmt.Sprintf("given to the %s, who owns the document,%s to revise it", became.Owner.Title(), at)
	case runstate.HandbackBackInQueue:
		return "put back in the queue" + at + " because it merges again as it is"
	case runstate.HandbackTakenUpByHarness:
		return "taken up again by the harness" + at
	case runstate.HandbackItemClosed:
		return "given to nobody, because its work item was already closed"
	}
	return "given to somebody this build does not know" + at
}

// modeWords is a queue mode in ordinary words.
func modeWords(mode runstate.MergeQueueMode) string {
	switch mode {
	case runstate.MergeQueueHarness:
		return "the harness's own queue"
	case runstate.MergeQueueForge:
		return "the forge's merge queue"
	}
	return "a queue this build does not know"
}

// passLabel is what a pass came to as every surface labels it: a pass waiting
// because a step could not reach GitHub says so, and when the queue next tries
// is in what the pass says (runstate.MergeQueueGitHubWait.Says). A stopped
// pass names who has to act on it from its first stop, by the ownership
// registry's answer for a queue entry that is not moving, the same answer the
// attention line gives once the stop repeats (markRepeatedStops); what the
// stop is stays in what the pass says.
func passLabel(pass runstate.MergeQueuePass) string {
	if pass.Outcome == runstate.MergeQueuePassWaiting && pass.GitHubWait != nil {
		return "waiting for GitHub to be reachable again"
	}
	if pass.Outcome == runstate.MergeQueuePassStopped {
		answer := ownership.Resolve(ownership.KindMergeQueueOverdue, ownership.Record{Reason: ownership.OperatorReason(pass.PersonOnly)})
		label := "stopped, and " + answer.Owner.Possessive() + " to act on"
		if reason := answer.ReasonSays(); reason != "" {
			label += ": only a person can, for " + reason
		}
		return label
	}
	return passWords(pass.Outcome)
}

// passWords is what a pass of the queue's worker came to, in ordinary words.
func passWords(outcome runstate.MergeQueuePassOutcome) string {
	switch outcome {
	case runstate.MergeQueuePassIdle:
		return "found nothing waiting"
	case runstate.MergeQueuePassWaiting:
		return "waiting"
	case runstate.MergeQueuePassLanded:
		return "landed a change"
	case runstate.MergeQueuePassHandedBack:
		return "handed a change back"
	case runstate.MergeQueuePassStopped:
		return "stopped on something somebody has to look at"
	}
	return "an outcome this build does not know"
}

// QueueEntryStanding is one queued change.
type QueueEntryStanding struct {
	EntryID    string                  `json:"entry_id"`
	Order      uint64                  `json:"order"`
	Place      uint64                  `json:"place"`
	WorkItemID string                  `json:"work_item_id"`
	Title      string                  `json:"title"`
	RunID      string                  `json:"run_id"`
	Mode       runstate.MergeQueueMode `json:"mode"`
	// ModeLabel is Mode in the words every surface prints for it.
	ModeLabel string `json:"mode_label"`
	// ModeWhy is why the entry is in its mode, as recorded when it was admitted.
	ModeWhy string          `json:"mode_why,omitempty"`
	State   QueueEntryState `json:"state"`
	// Label is State in the words every surface prints for it.
	Label string `json:"label"`
	// Why says where the change stands, in ordinary words.
	Why string `json:"why"`
	// Generation is the candidate the entry stands on, where it has one.
	Generation uint64 `json:"generation,omitempty"`
	// Landed is the commit a confirmed landing put on the target.
	Landed     string `json:"landed,omitempty"`
	Supersedes string `json:"supersedes,omitempty"`
	// SetAsideBy and SetAsideWhy are who set the entry aside and why, for an
	// entry somebody set aside by a decision.
	SetAsideBy  string `json:"set_aside_by,omitempty"`
	SetAsideWhy string `json:"set_aside_why,omitempty"`
	// Step is what the queue is doing with the entry now, in ordinary words,
	// and StepSince when that step began; both are empty for an entry the
	// queue is done with, and StepSince where no record says when it began
	// (mergequeuesteps.go).
	Step      string     `json:"step,omitempty"`
	StepSince *time.Time `json:"step_since,omitempty"`
	// Overdue is set where the entry is a problem: its step has run past the
	// bound, or GitHub will not make its merge by itself.
	Overdue *QueueEntryOverdue `json:"overdue,omitempty"`
	// InOrder is the entry's place in the order the queue's rules last took the
	// waiting entries in, and what put it there, where that choice ranked it.
	InOrder *QueueOrderPlace `json:"in_order,omitempty"`
	// Carries is every change the entry's candidate carries, in the order it
	// applied them, where that candidate carries several; and CarriedIn says,
	// for an entry carried in another entry's candidate, which one
	// (mergequeuecandidates.go).
	Carries   []QueueCandidateEntry `json:"carries,omitempty"`
	CarriedIn string                `json:"carried_in,omitempty"`
	// CarriesSays is Carries in one line, as every surface prints it, and
	// empty where the candidate carries one change.
	CarriesSays string `json:"carries_says,omitempty"`
	// Split is the split of a failed candidate the entry is in a part of,
	// where it is in one (mergequeuesplits.go).
	Split *QueueSplitStanding `json:"split,omitempty"`
	// GitHubChecks is GitHub's required checks on the entry's newest
	// candidate, with the wait for GitHub to start them apart from the time
	// they ran, where the candidate was pushed for them and nothing has begun
	// to land it (mergequeueforgechecks.go).
	GitHubChecks *QueueForgeChecks `json:"github_checks,omitempty"`
	// admitted is when the entry joined the queue, which is when its change's
	// approval was recorded.
	admitted time.Time
	// returned says the entry's change was handed back for a conflict and not
	// yet given to its run, whose record may say what it waits for.
	returned bool

	// What the steps around this entry are read from, and never shown: when
	// it left the queue, when its newest candidate was built, and the rule that
	// chose that candidate; and why GitHub will not make its merge, where it
	// will not.
	left           time.Time
	built          time.Time
	selection      *runstate.MergeQueueSelection
	forgeWontMerge string
	// repeatedStop is the queue's worker stopping on this entry the same way
	// on its latest passes, where it has (mergequeuesteps.go).
	repeatedStop *queueRepeatedStop
	// splitMark is the mark on the entry's landing record naming the split it
	// is in a part of; landedHere says its landing record holds a landed
	// candidate, and landedWith how many other entries that candidate landed.
	splitMark  *runstate.MergeQueueSplitMark
	landedHere bool
	landedWith int
}

// QueueOrderPlace is one waiting entry's place in the queue's order: the
// place, the rule that puts it there, whether the Lead Product Manager's
// placement of its work item put it ahead, its priority, and how long it has
// waited, with all of it said in one line.
type QueueOrderPlace struct {
	Place            int    `json:"place"`
	Rule             string `json:"rule"`
	PlacedFirst      bool   `json:"placed_first,omitempty"`
	Priority         *int   `json:"priority,omitempty"`
	PriorityLastRead bool   `json:"priority_last_read,omitempty"`
	WaitsOnItem      bool   `json:"waits_on_item,omitempty"`
	// Waited is how long the entry has waited since it joined the queue, and
	// zero where no time was given to measure it against.
	Waited time.Duration `json:"waited,omitempty"`
	// Says is all of the above in ordinary words, as every surface prints it.
	Says string `json:"says"`
}

// orderPlaces gives each open entry its place in the queue's last recorded
// order, where that order ranked it. open is already in that order.
func orderPlaces(open []QueueEntryStanding, places []runstate.MergeQueueOrderPlace, now time.Time) {
	byEntry := make(map[string]runstate.MergeQueueOrderPlace, len(places))
	for _, place := range places {
		if _, seen := byEntry[place.EntryID]; !seen {
			byEntry[place.EntryID] = place
		}
	}
	number := 0
	for i := range open {
		recorded, ranked := byEntry[open[i].EntryID]
		if !ranked {
			continue
		}
		number++
		place := QueueOrderPlace{Place: number, Rule: recorded.Rule, PlacedFirst: recorded.PlacedFirst,
			Priority: recorded.Priority, PriorityLastRead: recorded.PriorityLastRead, WaitsOnItem: recorded.WaitsOnItem}
		if !now.IsZero() && !open[i].admitted.IsZero() && now.After(open[i].admitted) {
			place.Waited = now.Sub(open[i].admitted)
		}
		place.Says = place.says()
		open[i].InOrder = &place
	}
}

// says is the place in one line: "place 2 in the queue's order, by the rule
// code, by priority; priority 1; its work item was placed first, which put it
// ahead of entries approved earlier; waiting 5 hours 10 minutes".
func (p QueueOrderPlace) says() string {
	parts := []string{fmt.Sprintf("place %d in the queue's order, by the rule %s", p.Place, p.Rule)}
	if p.Priority != nil {
		priority := fmt.Sprintf("priority %d", *p.Priority)
		if p.PriorityLastRead {
			priority += ", as last read, because the tracker could not be read"
		}
		parts = append(parts, priority)
	}
	if p.PlacedFirst {
		parts = append(parts, "its work item was placed first, which put it ahead of entries approved earlier")
	}
	if p.WaitsOnItem {
		parts = append(parts, "its work item depends on another waiting entry's item, so it waits for that one to land")
	}
	if p.Waited > 0 {
		parts = append(parts, "waiting "+waitedWords(p.Waited))
	}
	return strings.Join(parts, "; ")
}

// waitedWords is a wait in hours and minutes, in words.
func waitedWords(waited time.Duration) string {
	minutes := int(waited / time.Minute)
	hours, minutes := minutes/60, minutes%60
	unit := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	switch {
	case hours == 0:
		return unit(minutes, "minute")
	case minutes == 0:
		return unit(hours, "hour")
	}
	return unit(hours, "hour") + " " + unit(minutes, "minute")
}

// StepSays is the entry's step and since when, as every surface prints it,
// and empty for an entry with no step.
func (e QueueEntryStanding) StepSays() string {
	switch {
	case e.Step == "":
		return ""
	case e.StepSince == nil:
		return e.Step + ", since a moment no record keeps"
	}
	return e.Step + ", since " + localMoment(*e.StepSince)
}

// Finished reports an entry the queue is done with, for showing: one that
// landed, was released, or was set aside, and one handed back to its run or to
// the development manager. A change handed back is no longer waiting to land;
// its run, or the decision on it, is where it is shown, and it rejoins the
// queue as a new entry if it is approved again
// (docs/designs/dashboard-design.md, under "Rules for the page"). The queue's
// own record keeps it; only what the read model counts as finished changes.
func (e QueueEntryStanding) Finished() bool {
	switch e.State {
	case QueueEntryLanded, QueueEntryReleased, QueueEntrySetAside, QueueEntryHandedBack:
		return true
	}
	return false
}

// MergeQueueStanding is one queue: a repository's target branch.
type MergeQueueStanding struct {
	Repository   string `json:"repository"`
	TargetBranch string `json:"target_branch"`
	// Entries are the entries the queue has not finished with, in the order
	// they are worked, and after them the few that most recently left it,
	// newest first, each with how it left.
	Entries []QueueEntryStanding `json:"entries"`
	// landedRuns is every run whose change the queue records as landed, with
	// when, whether or not its entry is still among those above.
	landedRuns map[string]time.Time
	// unread says the queue's entries could not be read, so that none is listed
	// says nothing of whether it has any.
	unread bool
	// Open counts the entries the queue has not finished with, which are
	// waiting to land, and Finished every entry that left it, shown or not.
	Open     int `json:"open"`
	Finished int `json:"finished"`
	// CountsSays is the two counts in the words every surface heads the queue
	// with (Heading).
	CountsSays string `json:"counts_says"`
	// Refusal is the queue's last refusal to admit a change, where it has one
	// standing: the switch is on and the queue is not in use.
	Refusal *runstate.MergeQueueRefusal `json:"refusal,omitempty"`
	// LastPass is what the queue's worker last found.
	LastPass *runstate.MergeQueuePass `json:"last_pass,omitempty"`
	// LastPassLabel is the last pass's outcome in the words every surface
	// prints for it.
	LastPassLabel string `json:"last_pass_label,omitempty"`
	// FirstRule and FirstWhy are the rule that put the first waiting entry
	// first, and why in ordinary words, as the queue's last choice recorded
	// them; FirstEntry is that entry. All are empty where no choice is recorded.
	FirstEntry string `json:"first_entry,omitempty"`
	FirstRule  string `json:"first_rule,omitempty"`
	FirstWhy   string `json:"first_why,omitempty"`
	// Figures is what the queue did in the last day, where the read was made
	// at a known time (mergequeuesplits.go).
	Figures *QueueFigures `json:"figures,omitempty"`
}

// recentlyFinishedShown bounds the entries that left the queue it shows.
const recentlyFinishedShown = 3

// ReadMergeQueues is every queue the product has, and what could not be read,
// with no entry judged against the bound on its step.
func ReadMergeQueues(queues MergeQueues) ([]MergeQueueStanding, string) {
	return ReadMergeQueuesAt(queues, time.Time{}, 0)
}

// ReadMergeQueuesAt is every queue the product has as of now, with each entry
// whose step has run past overdueAfter, or whose merge GitHub will not make by
// itself, marked as a problem. A zero overdueAfter takes
// DefaultMergeQueueStepOverdueAfter, and a zero now marks nothing.
func ReadMergeQueuesAt(queues MergeQueues, now time.Time, overdueAfter time.Duration) ([]MergeQueueStanding, string) {
	if queues == nil {
		return nil, ""
	}
	// A queue whose record cannot be read is named in the error beside every
	// queue that could be, and is said rather than left out.
	keys, err := queues.Keys()
	var standings []MergeQueueStanding
	var problems []string
	if err != nil {
		problems = append(problems, fmt.Sprintf("the merge queues could not all be listed: %v", err))
	}
	for _, key := range keys {
		standing, problem := readMergeQueue(queues, key, now, overdueAfter)
		standings = append(standings, standing)
		if problem != "" {
			problems = append(problems, problem)
		}
	}
	return standings, strings.Join(problems, "; ")
}

func readMergeQueue(queues MergeQueues, key runstate.MergeQueueKey, now time.Time, overdueAfter time.Duration) (MergeQueueStanding, string) {
	standing := MergeQueueStanding{Repository: key.Repository, TargetBranch: key.TargetBranch}
	var problems []string
	if refusal, found, err := queues.Refusal(key); err != nil {
		problems = append(problems, fmt.Sprintf("why the queue for %s refused admission could not be read: %v", key.TargetBranch, err))
	} else if found {
		standing.Refusal = &refusal
	}
	if pass, found, err := queues.LastPass(key); err != nil {
		problems = append(problems, fmt.Sprintf("the last pass of the queue for %s could not be read: %v", key.TargetBranch, err))
	} else if found {
		standing.LastPass, standing.LastPassLabel = &pass, passLabel(pass)
	}
	var repeated *queueRepeatedStop
	if history, err := queues.PassHistory(key); err != nil {
		problems = append(problems, fmt.Sprintf("the recent passes of the queue for %s could not be read: %v", key.TargetBranch, err))
	} else {
		repeated = repeatedStopOf(history, standing.LastPass)
	}
	entries, err := queues.Entries(key)
	if err != nil {
		problems = append(problems, fmt.Sprintf("the queue for %s could not be read: %v", key.TargetBranch, err))
		standing.unread = true
		return standing, strings.Join(problems, "; ")
	}
	queues, done := landingsOnce(queues, key)
	defer done()
	var open, finished, all []QueueEntryStanding
	var left time.Time
	for _, entry := range runstate.MergeQueueWorkOrder(entries) {
		read, problem := readQueueEntry(queues, key, entry)
		all = append(all, read)
		if read.State == QueueEntryLanded {
			if standing.landedRuns == nil {
				standing.landedRuns = map[string]time.Time{}
			}
			standing.landedRuns[read.RunID] = read.left
		}
		read.Label, read.ModeLabel = read.State.Label(), modeWords(read.Mode)
		if problem != "" {
			problems = append(problems, problem)
		}
		if read.left.After(left) {
			left = read.left
		}
		// The worker stopping on an entry the same way pass after pass is a
		// problem whether or not the entry has left the queue.
		if repeated != nil && repeated.entryID == read.EntryID {
			read.repeatedStop = repeated
		}
		if read.Finished() {
			finished = append(finished, read)
			continue
		}
		open = append(open, read)
	}
	if pass := standing.LastPass; pass != nil && pass.Order != nil {
		open = inChosenOrder(open, pass.Order.Entries)
		sayHeld(open, pass.Order.Held)
		if len(open) > 0 && len(pass.Order.Entries) > 0 && open[0].EntryID == pass.Order.Entries[0] {
			standing.FirstEntry, standing.FirstRule, standing.FirstWhy = open[0].EntryID, pass.Order.Rule, pass.Order.Why
		}
		orderPlaces(open, pass.Order.Places, now)
	}
	sayCarried(open)
	problems = append(problems, saySplits(queues, key, open)...)
	for index := range open {
		open[index].CarriesSays = carriesSays(open[index].Carries)
	}
	standing.Figures = queueFigures(queues, key, all, now)
	placeTheHead(open, left, standing)
	overdueSteps(&standing, open, now, overdueAfter)
	markRepeatedStops(&standing, finished)
	standing.Open, standing.Finished = len(open), len(finished)
	standing.CountsSays = standing.Heading()
	standing.Entries = append(open, recentlyLeft(finished)...)
	return standing, strings.Join(problems, "; ")
}

// QueueLandingsOpener is a queue store that can open one queue for reading
// every entry's landing record at once. It is satisfied by
// *runstate.MergeQueueStore.
type QueueLandingsOpener interface {
	OpenLandings(key runstate.MergeQueueKey) (*runstate.MergeQueueLandings, error)
}

// landingsOnce is queues with each landing record of the queue key read
// through one opening of the queue (runstate.MergeQueueLandings), where the
// store can open one: a queue keeps every entry it ever held, and opening the
// queue again for each was most of what reading the queues cost. Where it
// cannot be opened, each record is read as before.
func landingsOnce(queues MergeQueues, key runstate.MergeQueueKey) (MergeQueues, func()) {
	opener, ok := queues.(QueueLandingsOpener)
	if !ok {
		return queues, func() {}
	}
	landings, err := opener.OpenLandings(key)
	if err != nil {
		return queues, func() {}
	}
	return openedLandings{MergeQueues: queues, key: key, landings: landings}, func() { landings.Close() }
}

type openedLandings struct {
	MergeQueues
	key      runstate.MergeQueueKey
	landings *runstate.MergeQueueLandings
}

func (q openedLandings) Landing(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error) {
	if key != q.key {
		return q.MergeQueues.Landing(key, entryID)
	}
	return q.landings.Landing(entryID)
}

// recentlyLeft is the entries that most recently left the queue, newest first,
// at most recentlyFinishedShown of them, and after them any older one the
// queue's worker keeps stopping on, so that problem is never left unshown. An
// entry with no record of when it left counts as leaving before every one
// that has one, and entries that left together keep the order they are
// worked in.
func recentlyLeft(finished []QueueEntryStanding) []QueueEntryStanding {
	newest := append([]QueueEntryStanding(nil), finished...)
	sort.SliceStable(newest, func(i, j int) bool { return newest[i].left.After(newest[j].left) })
	shown := newest[:min(len(newest), recentlyFinishedShown):min(len(newest), recentlyFinishedShown)]
	for _, entry := range newest[len(shown):] {
		if entry.Overdue != nil {
			shown = append(shown, entry)
		}
	}
	return shown
}

// sayHeld adds to each waiting entry the queue's last choice held for a change
// handed back for a conflict that change, the files they share, and the latest
// the hold ends.
func sayHeld(open []QueueEntryStanding, held []runstate.MergeQueueHeldEntry) {
	for _, hold := range held {
		for i := range open {
			if open[i].EntryID == hold.EntryID {
				open[i].Why += "; " + hold.Says()
			}
		}
	}
}

// sayReturnedWaits adds to each change handed back for a conflict, and to each
// that rejoined the queue since, what it holds or waits to hold and what its
// run records it waiting for before it is brought up to date.
func sayReturnedWaits(queues []MergeQueueStanding, runs Runs) {
	records, ok := runs.(interface {
		Read(runID string) (runstate.State, error)
	})
	if !ok {
		return
	}
	for q := range queues {
		for e := range queues[q].Entries {
			entry := &queues[q].Entries[e]
			// A change handed back has left the queue, and what its run waits for
			// is still said beside it.
			if !entry.returned && entry.Finished() && entry.State != QueueEntryHandedBack {
				continue
			}
			if run, err := records.Read(entry.RunID); err == nil {
				entry.Why += returnedWaitSays(run, entry.EntryID)
			}
		}
	}
}

// returnedWaitSays is what a run's returned change waits for, as a clause to
// add to a sentence, and empty where it waits for nothing.
func returnedWaitSays(run runstate.State, entryID string) string {
	wait, recorded := run.ConflictWaitFor(entryID)
	// A change that rejoined, through its own attempt or without one, keeps the
	// record of the hand-back it rejoined after.
	if !recorded && run.ConflictWait != nil && (run.ConflictWait.Rejoined == entryID || (run.MergeQueue != nil && run.MergeQueue.EntryID == entryID)) {
		wait, recorded = *run.ConflictWait, true
	}
	if !recorded || wait.Says() == "" {
		return ""
	}
	return "; " + wait.Says()
}

// inChosenOrder is the open entries in the order the queue's rules last chose,
// and after them, in the order they are worked, any the choice did not rank,
// such as one that joined since.
func inChosenOrder(open []QueueEntryStanding, order []string) []QueueEntryStanding {
	place := make(map[string]int, len(order))
	for index, id := range order {
		if _, seen := place[id]; !seen {
			place[id] = index
		}
	}
	ordered := append([]QueueEntryStanding(nil), open...)
	sort.SliceStable(ordered, func(i, j int) bool {
		pi, iRanked := place[ordered[i].EntryID]
		pj, jRanked := place[ordered[j].EntryID]
		switch {
		case iRanked && jRanked:
			return pi < pj
		default:
			return iRanked && !jRanked
		}
	})
	return ordered
}

func readQueueEntry(queues MergeQueues, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry) (QueueEntryStanding, string) {
	read := QueueEntryStanding{
		EntryID: entry.EntryID, Order: entry.Order, Place: entry.WorkPlace(), WorkItemID: entry.WorkItemID,
		Title: entry.WorkItemTitle, RunID: entry.RunID, Mode: entry.Mode, ModeWhy: entry.ModeEvidence.Explanation,
		Supersedes: entry.Supersedes, State: QueueEntryWaiting, admitted: entry.AdmittedAt,
	}
	landing, landed, err := queues.Landing(key, entry.EntryID)
	if err != nil {
		read.State, read.Why = QueueEntryUncertain, "its landing record could not be read, so nothing is said about whether it landed"
		return read, fmt.Sprintf("the landing record of %s could not be read: %v", entry.EntryID, err)
	}
	if landed {
		if mark := landing.Split; mark != nil {
			copied := *mark
			read.splitMark = &copied
		}
		if completion := landing.Completion; completion != nil {
			read.landedHere, read.landedWith = true, len(completion.With)
		}
	}
	if landed && placedByLanding(&read, landing) {
		carriesOnLanding(queues, key, &read, landing)
		if read.State != QueueEntryForgeHolds && read.State != QueueEntryAwaitsForge {
			setStep(&read, entry, landing, nil, nil)
			return read, ""
		}
		// What GitHub last said the merge is waiting on, whether it holds it or is
		// not ready for it to be asked for, or that it
		// could not be asked, is said beside it.
		reading, found, err := queues.ForgeReading(key, entry.EntryID)
		if err != nil {
			setStep(&read, entry, landing, nil, nil)
			return read, fmt.Sprintf("what GitHub last said about %s could not be read: %v", entry.EntryID, err)
		}
		if attempt, _ := landing.Current(); found && reading.PullRequest == attempt.PullRequest {
			read.Why += "; " + reading.Says()
			setStep(&read, entry, landing, nil, &reading)
			return read, ""
		}
		setStep(&read, entry, landing, nil, nil)
		return read, ""
	}
	generations, err := queues.Generations(key, entry.EntryID)
	if err != nil {
		read.State, read.Why = QueueEntryUncertain, "its candidate's record could not be read"
		return read, fmt.Sprintf("the candidates of %s could not be read: %v", entry.EntryID, err)
	}
	placeByCandidate(&read, generations)
	if len(generations) > 0 && generations[len(generations)-1].Invalidated == nil {
		read.GitHubChecks = forgeChecksOf(generations[len(generations)-1])
	}
	setStep(&read, entry, landing, generations, nil)
	return read, ""
}

// placedByLanding places an entry from its landing record, and reports false
// where the record says nothing that places it.
func placedByLanding(read *QueueEntryStanding, landing runstate.MergeQueueLanding) bool {
	// The development manager's record passing the entry over ends its turn
	// whatever else the record says, so it is what places the entry.
	if passed := landing.PassedOver; passed != nil {
		if passed.Landed != "" {
			read.Landed = passed.Landed
			read.State, read.Why = QueueEntryLanded, fmt.Sprintf("recorded as landed on %s as %s by %s: %s; the queue does nothing more for it, and its run and work item are left for the development manager",
				landing.TargetBranch, shortened(passed.Landed), passed.By, passed.Reason)
			return true
		}
		read.State, read.SetAsideBy, read.SetAsideWhy = QueueEntrySetAside, passed.By, passed.Reason
		read.Why = fmt.Sprintf("set aside by %s: %s; the queue does nothing more for it, and its run and work item are left for the development manager", passed.By, passed.Reason)
		return true
	}
	if completion := landing.Completion; completion != nil {
		read.Landed, read.Generation = completion.Landed, completion.Generation
		if completion.Whole() {
			read.State, read.Why = QueueEntryLanded, fmt.Sprintf("landed on %s as %s, confirmed on the target", landing.TargetBranch, shortened(completion.Landed))
		} else {
			read.State, read.Why = QueueEntryRecording, fmt.Sprintf("landed on %s as %s; recording the landing on the run and the work item is not finished", landing.TargetBranch, shortened(completion.Landed))
		}
		if n := len(completion.With); n > 0 {
			with := make([]string, 0, n)
			for _, other := range completion.With {
				with = append(with, fmt.Sprintf("entry %d (%s)", other.EntryOrder, other.WorkItemID))
			}
			noun := "changes"
			if n == 1 {
				noun = "change"
			}
			read.Why += fmt.Sprintf(", with %d other %s in the same candidate: %s", n, noun, strings.Join(with, ", "))
		}
		return true
	}
	// An entry carried in another entry's candidate landed with it; that
	// entry's completion records its run and work item.
	if with := landing.LandedWith; with != nil {
		read.Landed, read.Generation = with.Landed, with.Generation
		read.State, read.Why = QueueEntryLanded, fmt.Sprintf("landed on %s as %s in candidate %d of entry %d, with the other changes that candidate carried", landing.TargetBranch, shortened(with.Landed), with.Generation, with.EntryOrder)
		return true
	}
	if handback := landing.Handback; handback != nil {
		read.Generation = handback.Generation
		if handback.Continuation == runstate.MergeQueueLandedOutside {
			read.Landed = handback.TargetBase
			read.State, read.Why = QueueEntryLanded, handback.Reason
			if handback.HandedBackAt == nil {
				read.State, read.Why = QueueEntryRecording, handback.Reason+"; recording the landing on the run and the work item is not finished"
			}
			return true
		}
		if handback.DecidedSetAside() {
			read.State, read.SetAsideBy, read.SetAsideWhy = QueueEntrySetAside, handback.SetAsideBy, handback.SetAside
			given := givenWords(*handback)
			if handback.DocketedAt == nil {
				given += "; the queue's next pass puts it on the development manager's list"
			}
			read.Why = fmt.Sprintf("set aside by %s: %s; nothing was written to run %s, which keeps its approved commit %s and its approval; %s",
				handback.SetAsideBy, handback.SetAside, read.RunID, shortened(handback.ApprovedHead), given)
			return true
		}
		defer func() {
			if handback.IsSetAside() {
				read.Why = fmt.Sprintf("%s; set aside: %s", read.Why, handback.SetAside)
			}
		}()
		if handback.Continuation == runstate.MergeQueueReleased {
			read.State, read.Why = QueueEntryReleased, givenWords(*handback)+": "+handback.Reason
			if handback.TransferTo != "" {
				read.Why = fmt.Sprintf("moved to %s; %s", modeWords(handback.TransferTo), handback.Reason)
			}
			return true
		}
		read.returned = handback.Conflict != nil && handback.HandedBackAt == nil && !handback.IsSetAside()
		read.State, read.Why = QueueEntryHandedBack, fmt.Sprintf("%s; %s: %s", handbackWords(handback.Continuation), givenWords(*handback), handback.Reason)
		return true
	}
	attempt, attempted := landing.Current()
	if !attempted || attempt.SetAside != nil {
		return false
	}
	read.Generation = attempt.Generation
	if record, unsettled := attempt.Unsettled(); unsettled {
		if record.Mutation == runstate.MergeQueueRequestMerge {
			read.State, read.Why = QueueEntryMerging, fmt.Sprintf("GitHub was asked to merge pull request %d and its answer is not recorded yet; nothing has landed until GitHub reports it merged", attempt.PullRequest)
			return true
		}
		read.State, read.Why = QueueEntryUncertain, fmt.Sprintf("landing attempt %d asked for %s, and nothing has established what became of it yet", attempt.Number, stepWords(record.Mutation, landing.TargetBranch, attempt.PullRequest))
		return true
	}
	if withdrawal := attempt.Withdrawal; withdrawal != nil && withdrawal.Settled == nil {
		read.State, read.Why = QueueEntryUncertain, fmt.Sprintf("taking back the merge of pull request %d is not confirmed, so the forge may still land it", withdrawal.PullRequest)
		return true
	}
	if attempt.Landed != nil {
		read.State, read.Landed, read.Why = QueueEntryRecording, attempt.Landed.Commit, fmt.Sprintf("landed as %s; recording the landing is not finished", shortened(attempt.Landed.Commit))
		return true
	}
	if requested, asked := attempt.Mutation(runstate.MergeQueueRequestMerge); asked && requested.Settled != nil {
		// A withdrawal the forge's merge got to first says the merge was made,
		// whatever the request's own answer was.
		found := attempt.Withdrawal != nil && attempt.Withdrawal.Settled.Result == runstate.MergeQueueWithdrawalLanded
		switch {
		case found || requested.Settled.Result == runstate.MergeQueueMutationDone:
			read.State, read.Why = QueueEntryMerging, fmt.Sprintf("GitHub accepted the merge of pull request %d; it is recorded as landed once GitHub reports it merged and %s holds it", attempt.PullRequest, landing.TargetBranch)
			return true
		case requested.Settled.Result == runstate.MergeQueueMutationQueued:
			read.State, read.Why = QueueEntryForgeHolds, fmt.Sprintf("the forge holds the merge of pull request %d until its own requirements are met; nothing has landed yet", attempt.PullRequest)
			return true
		case requested.Settled.Result == runstate.MergeQueueMutationNotMade:
			read.State, read.Why = QueueEntryLanding, fmt.Sprintf("GitHub did not make the merge of pull request %d that landing attempt %d asked for; nothing has landed", attempt.PullRequest, attempt.Number)
			return true
		}
	}
	if n := len(attempt.Mutations); n > 0 && attempt.Next() == runstate.MergeQueueRequestMerge && attempt.PullRequest > 0 &&
		attempt.Mutations[n-1].Settled != nil && attempt.Mutations[n-1].Settled.Result == runstate.MergeQueueMutationDone {
		read.State, read.Why = QueueEntryAwaitsForge, fmt.Sprintf("pull request %d is open, and its merge is asked for once GitHub is ready to make it and %s is still at the candidate's base; nothing has landed yet", attempt.PullRequest, landing.TargetBranch)
		return true
	}
	read.State, read.Why = QueueEntryLanding, fmt.Sprintf("landing attempt %d is under way, %s", attempt.Number, pathWords(attempt.Path, landing.TargetBranch))
	return true
}

// placeByCandidate places an entry nothing is landing from its newest
// candidate.
func placeByCandidate(read *QueueEntryStanding, generations []runstate.MergeQueueGeneration) {
	if len(generations) == 0 {
		read.Why = "waiting for its turn; no candidate has been built for it yet"
		return
	}
	latest := generations[len(generations)-1]
	read.Generation = latest.Number
	configured := latest.Checks
	if latest.Invalidated == nil {
		read.Carries = candidateEntriesOf(latest)
	}
	switch {
	case latest.Invalidated != nil:
		read.Why = fmt.Sprintf("candidate %d stopped being one that could land (%s); it is built again on the target as it stands", latest.Number, splitInvalidationWords(latest))
	case latest.WaitsOnTarget():
		read.State = QueueEntryTargetRed
		// The check is a local one its base check failed, or else the forge's
		// required check that failed at the base as well.
		if base := latest.BaseCheck; base.Settled() && !base.Passed {
			read.Why = fmt.Sprintf("%s fails on %s at %s as well as on candidate %d, so it waits on the target being made to pass it", base.Command, latest.TargetBranch, shortened(latest.TargetBase), latest.Number)
			if base.RedItem != "" {
				read.Why += " (" + base.RedItem + ")"
			}
			break
		}
		read.Why = fmt.Sprintf("GitHub's required check %s fails on %s at %s as well as on candidate %d, in no test the change touches, so it waits on the target being made to pass it", latest.CIChecks.FailedOnForge()[0], latest.TargetBranch, shortened(latest.TargetBase), latest.Number)
	case latest.Gate(configured) == nil:
		read.State, read.Why = QueueEntryVerified, fmt.Sprintf("candidate %d passed its checks and its independent review and has not begun to land", latest.Number)
		if says := latest.Review.Says(); says != "" {
			read.Why = fmt.Sprintf("candidate %d passed its checks and has not begun to land; for its independent review, %s", latest.Number, says)
		}
	case latest.Paths != nil && len(latest.Paths.Refused) > 0:
		read.State, read.Why = QueueEntryFailed, fmt.Sprintf("candidate %d changes protected paths its work item does not grant (%s)", latest.Number, strings.Join(latest.Paths.Refused, ", "))
	case latest.CheckRun == nil || latest.CheckRun.FinishedAt == nil:
		read.State, read.Why = QueueEntryVerifying, fmt.Sprintf("candidate %d's checks have not finished", latest.Number)
	case latest.CheckRun.Problem == "" && !candidateChecksPassed(latest):
		read.State, read.Why = QueueEntryFailed, fmt.Sprintf("candidate %d did not pass its checks: %s", latest.Number, latest.Gate(configured))
	case latest.Review == nil || latest.Review.FinishedAt == nil:
		read.State, read.Why = QueueEntryVerifying, fmt.Sprintf("candidate %d passed its checks and its review has not finished", latest.Number)
	case latest.Review.Problem == "" && latest.Review.Decision != "approve" && len(latest.Review.RefusedEntries) > 0:
		read.State, read.Why = QueueEntryFailed, fmt.Sprintf("candidate %d's reviewer refused %d of the %d changes it carries by name", latest.Number, len(latest.Review.RefusedEntries), len(latest.Entries))
	case latest.Review.Problem == "" && latest.Review.Decision != "approve":
		read.State, read.Why = QueueEntryFailed, fmt.Sprintf("candidate %d's reviewer decided %q", latest.Number, latest.Review.Decision)
	default:
		read.State, read.Why = QueueEntryVerifying, fmt.Sprintf("candidate %d is being verified again: %s", latest.Number, latest.Gate(configured))
	}
}

func candidateChecksPassed(generation runstate.MergeQueueGeneration) bool {
	run := generation.CheckRun
	if run == nil || len(run.Results) != len(generation.Checks.Commands) {
		return false
	}
	for _, result := range run.Results {
		if !result.Passed || result.CouldNotRun != "" {
			return false
		}
	}
	return true
}

func shortened(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

// Heading is the queue's two counts as every surface heads the queue with
// them: "4 waiting to land; 12 left the queue".
func (q MergeQueueStanding) Heading() string {
	return fmt.Sprintf("%d waiting to land; %d left the queue", q.Open, q.Finished)
}

// RenderMergeQueues is one block per queue, printed under the four lines: the
// queue's last refusal where one stands, what its worker last found, and one
// line per entry naming the work by identifier and title.
func (s Standing) RenderMergeQueues() string {
	if len(s.MergeQueues) == 0 && s.MergeQueuesProblem == "" {
		return ""
	}
	var rendered strings.Builder
	for _, queue := range s.MergeQueues {
		fmt.Fprintf(&rendered, "Merge queue for %s: %s\n", queue.TargetBranch, queue.Heading())
		if refusal := queue.Refusal; refusal != nil {
			fmt.Fprintf(&rendered, "  not in use: %s What would let it be used: %s.\n", refusal.Requirement, refusal.Step)
		}
		if pass := queue.LastPass; pass != nil && pass.Says != "" {
			fmt.Fprintf(&rendered, "  last pass: %s — %s\n", queue.LastPassLabel, pass.Says)
		}
		if queue.FirstRule != "" {
			fmt.Fprintf(&rendered, "  first in the queue's order (%s): %s\n", queue.FirstRule, queue.FirstWhy)
		}
		if figures := queue.Figures; figures != nil && (figures.Candidates > 0 || figures.Splits > 0) {
			fmt.Fprintf(&rendered, "  figures: %s\n", figures.Says)
		}
		for index, entry := range queue.Entries {
			if index == queue.Open {
				rendered.WriteString("  most recently left the queue:\n")
			}
			fmt.Fprintf(&rendered, "  %d. %s %s — %s, in %s — %s\n", entry.Place, entry.WorkItemID, entry.Title, entry.Label, entry.ModeLabel, entry.Why)
			if entry.CarriesSays != "" {
				fmt.Fprintf(&rendered, "     its candidate carries %s\n", entry.CarriesSays)
			}
			if entry.Split != nil {
				fmt.Fprintf(&rendered, "     split: %s\n", entry.Split.Says)
			}
			if entry.InOrder != nil {
				fmt.Fprintf(&rendered, "     in the queue's order: %s\n", entry.InOrder.Says)
			}
			if step := entry.StepSays(); step != "" {
				fmt.Fprintf(&rendered, "     now: %s\n", step)
			}
			if checks := entry.GitHubChecks; checks != nil {
				fmt.Fprintf(&rendered, "     GitHub's checks: %s\n", checks.Says)
			}
			if entry.Overdue != nil {
				fmt.Fprintf(&rendered, "     PROBLEM, %s to move: %s\n", entry.Overdue.Mover.Possessive(), entry.Overdue.Says())
			}
		}
	}
	if s.MergeQueuesProblem != "" {
		rendered.WriteString(partialRead + s.MergeQueuesProblem + "\n")
	}
	return rendered.String()
}
