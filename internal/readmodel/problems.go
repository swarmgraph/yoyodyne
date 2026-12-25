package readmodel

// What is broken, stalled, blocked, or degraded, as one list, with the
// leftovers of finished work listed apart from them.
//
// The dashboard design (docs/designs/dashboard-design.md, "Factory problems"
// under "The read model") asks for one list of
// everything the line is not doing that the goals say it should, where nothing
// in the ordinary flow fixes it by itself. This is that list, derived from
// entries the standing has already built and from nothing a role writes:
// every entry on the needs-a-human line, every factory problem, and every run
// and conversation held on the provider's capacity. Each entry keeps the
// attention entry it came from, so its owner is the ownership registry's
// answer carried on that entry and is decided nowhere here.
//
// The needs-a-human line is the slice of this list whose owner is the
// operator. The list is built from that line, so everything the line shows is
// here; and the standing puts any entry here whose owner is the operator and
// which the line does not carry onto the line (Standing.reconcileOperatorSlice),
// so the two can never show the operator different things.

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ProblemKind is which kind of problem an entry is, from a closed set: the
// four kinds of problem, and the leftovers of finished work. It is owned here
// so no surface redeclares it.
type ProblemKind string

const (
	// ProblemBroken is the harness failing at its own doing: a pass refused or
	// failing over and over, a part the supervisor left down, a record that
	// will not read, the tracker or the forge not answering.
	ProblemBroken ProblemKind = "broken"
	// ProblemStalled is nothing moving that should: a queue nothing pulls, the
	// factory completing nothing, a run that ended owing a step, a merge whose
	// checks cannot be read — on an open item, or a run still going. The same
	// entry on a closed item is a ProblemLeftover.
	ProblemStalled ProblemKind = "stalled"
	// ProblemBlocked is a decision somebody owes that is unmade: stopped runs
	// waiting on the development manager, proposed changes waiting on their
	// owner, reports nobody has handled, a step only a person can take.
	ProblemBlocked ProblemKind = "blocked"
	// ProblemDegraded is running but worse: a provider usage limit past its
	// threshold or holding work, the provider answering nobody, low disk space,
	// a test that keeps passing only when it is run again.
	ProblemDegraded ProblemKind = "degraded"
	// ProblemLeftover is left over from finished work rather than work that is
	// not moving: an ended run's owed step or unsettled publication whose item
	// is closed, and a run whose clean-up the maintenance pass handed to the
	// development manager after it failed the same way three passes in a row
	// (docs/designs/clearing-leftovers-of-finished-work.md, section 3). It is
	// never counted as stalled.
	ProblemLeftover ProblemKind = "leftover"
)

// ProblemKinds is the closed set, in the order the section lists them: broken
// first, and the leftovers of finished work last.
func ProblemKinds() []ProblemKind {
	return []ProblemKind{ProblemBroken, ProblemStalled, ProblemBlocked, ProblemDegraded, ProblemLeftover}
}

// Valid reports whether a token is one of the kinds.
func (k ProblemKind) Valid() bool { return slices.Contains(ProblemKinds(), k) }

// MoneyNotRecorded is what a problem's money figure says while no record ties
// what was spent to the problem. It is said rather than shown as zero.
const MoneyNotRecorded = "not recorded"

// ProblemCost is what one problem has cost so far, as far as the records hold
// it. Runs and Waiting are counts the entry's own record carries, zero where it
// counts none; StoodSeconds is how long the problem has stood, absent where
// nothing recorded when it began; and Money is MoneyNotRecorded until a record
// prices problems.
type ProblemCost struct {
	Runs         int    `json:"runs"`
	Waiting      int    `json:"waiting"`
	StoodSeconds *int64 `json:"stood_seconds,omitempty"`
	Money        string `json:"money"`
}

// Problem is one entry of the list: its kind, the identity every occurrence of
// it folds onto, the attention entry it came from (whose owner, reason, and
// remedy are the ownership registry's), since when and the latest occurrence
// where the record says, how many it covers, what it has cost, and the open
// work item that cites its source record as the one fixing it, if any.
type Problem struct {
	Kind     ProblemKind `json:"kind"`
	Identity string      `json:"identity"`
	Entry    Attention   `json:"entry"`
	Since    *time.Time  `json:"since,omitempty"`
	Latest   *time.Time  `json:"latest,omitempty"`
	// Count is how many occurrences or items the entry covers: the failures in
	// a row of a failing pass, the items in a group of held work, the refused
	// turns of a conversation, and one where the record counts nothing.
	Count int         `json:"count"`
	Cost  ProblemCost `json:"cost"`
	// FixedBy is the admitted, unfinished work item whose own text cites this
	// problem's source record, or the item the registry names as closing a gap
	// in the harness, and empty where none is admitted yet. FixedBySays is that
	// item as a person reads it, with its priority, labels, and title.
	FixedBy     string `json:"fixed_by,omitempty"`
	FixedBySays string `json:"fixed_by_says,omitempty"`
	// Sources is the identifiers of the records the problem was derived from.
	Sources []string `json:"sources"`
	// Leftover says why a ProblemLeftover is left over from finished work, and
	// for a clean-up that was handed on, whose it is and when it is next tried.
	// It is empty on every other kind.
	Leftover string `json:"leftover,omitempty"`
	// NextTry is when the harness next tries a clean-up that was handed on, if
	// nothing it depends on changes first; the earliest where a run has more
	// than one. It is absent on every other problem.
	NextTry *time.Time `json:"next_try,omitempty"`
	// NoStep says why a ProblemBroken is one: its entry names the operator and
	// offers him no step he can take (Attention.NamesYouWithoutStep). The same
	// entry stays on the Blocked list too, in its group for faults in the
	// harness. It is empty on every other problem.
	NoStep string `json:"no_step,omitempty"`
	// NotWoken says why a ProblemBroken is one: while epic mode is on, its
	// entry is work inside an open epic that its owner names a role for, and
	// nothing will start that role's pass for it (NotWokenSays). The same entry
	// stays on the Blocked list too, in its group for faults in the harness,
	// with the same sentence. It is empty on every other problem.
	NotWoken string `json:"not_woken,omitempty"`
}

// OperatorsMove reports a problem whose owner is the operator.
func (p Problem) OperatorsMove() bool { return p.Entry.Mover.IsOperator() }

// problemKindOf is the kind of problem an attention entry is.
func problemKindOf(a Attention) ProblemKind {
	switch a.Kind {
	case AttentionDegradedService, AttentionFailingTask, AttentionConfigMismatch, AttentionServiceCopies,
		AttentionTrackerUnanswered, AttentionForgeCertificate, AttentionUnrunCheck, AttentionUnreadableRun,
		AttentionUntracedPass, AttentionTurnTooLarge:
		return ProblemBroken
	case AttentionStall, AttentionFactoryStall, AttentionOwedStep, AttentionPublication, AttentionKeptHeavyCheck, AttentionMergeQueueOverdue,
		AttentionEpicStepNotTaken, AttentionUnpublishedTag:
		return ProblemStalled
	case AttentionOutage, AttentionCapacityDegraded, AttentionCapacityBlocked, AttentionLowDiskSpace, AttentionRerunPassedTest:
		return ProblemDegraded
	case AttentionHold:
		if a.CapacityHold != nil || a.ProviderHold != nil {
			return ProblemDegraded
		}
	case AttentionHeldWork:
		if a.parkedStall() != nil {
			return ProblemStalled
		}
	}
	return ProblemBlocked
}

// greenQueuedMerge reports a merge the forge has queued whose checks read and
// are not failing: the design names it as no problem, so it is left off the
// list unless the operator is its owner, which keeps the operator's slice whole.
func greenQueuedMerge(a Attention) bool {
	var pr *runstate.PullRequest
	switch {
	case a.Kind == AttentionPublication && a.Publication != nil:
		if a.Publication.MergeDrop != nil {
			return false
		}
		pr = a.Publication.PullRequest
	case a.Kind == AttentionOwedStep:
		pr = a.OwedStep.queuedMerge()
	}
	if pr == nil || !pr.MergeQueued || a.Mover.IsOperator() {
		return false
	}
	return pr.Checks == nil || (pr.Checks.ReadError == "" && !pr.Checks.Red())
}

// problemFacts is what an entry's own record says of when the problem began,
// its latest occurrence, how many it covers, the runs spent on it, and what
// waits behind it. A record that says none of these leaves them zero.
func problemFacts(a Attention) (since, latest time.Time, count, runs, waiting int) {
	switch {
	case a.FailingTask != nil:
		return a.FailingTask.FirstAt, a.FailingTask.LatestAt, a.FailingTask.Failures, a.FailingTask.Failures, 0
	case a.UnrunCheck != nil:
		return a.UnrunCheck.Since, a.UnrunCheck.LatestAt, a.UnrunCheck.Changes, a.UnrunCheck.Changes, 0
	case a.RerunPassedTest != nil:
		return a.RerunPassedTest.spellStart(), a.RerunPassedTest.LastAt, a.RerunPassedTest.Spell, a.RerunPassedTest.Spell, 0
	case a.TrackerListings != nil:
		return a.TrackerListings.FailingSince, a.TrackerListings.LatestAt, a.TrackerListings.Failures, 0, 0
	case a.ForgeCertificate != nil:
		return a.ForgeCertificate.Since, a.ForgeCertificate.LatestAt, a.ForgeCertificate.Checks, 0, 0
	case a.Outage != nil:
		return a.Outage.Since, a.Outage.LastSeen, a.Outage.Refusals, 0, 0
	case a.OperatorHold != nil:
		return a.OperatorHold.HeldAt, time.Time{}, 0, 0, 0
	case a.IntakeHold != nil:
		return a.IntakeHold.HeldAt, time.Time{}, 0, 0, 0
	case a.CapacityHold != nil:
		return a.CapacityHold.Since, time.Time{}, a.CapacityHold.Refusals, a.CapacityHold.ParkedRuns, 0
	case a.ProviderHold != nil:
		return a.ProviderHold.Since, a.ProviderHold.LastSeen, a.ProviderHold.Refusals, 0, 0
	case a.OperatorAction != nil:
		return a.OperatorAction.Since, time.Time{}, 0, 0, 0
	case a.Directive != nil:
		return a.Directive.ReceivedAt, time.Time{}, 0, 0, 0
	case a.Amendment != nil:
		return a.Amendment.RaisedAt, time.Time{}, 0, 0, 0
	case a.AmendmentQueue != nil:
		return a.AmendmentQueue.Oldest, time.Time{}, a.AmendmentQueue.Undecided, 0, a.AmendmentQueue.Undecided
	case a.Reports != nil:
		return a.Reports.Oldest, time.Time{}, a.Reports.Unhandled, 0, a.Reports.Unhandled
	case a.Report != nil:
		return a.Report.RecordedAt, time.Time{}, 0, 0, 0
	case a.Stall != nil:
		return a.Stall.Since, time.Time{}, 0, 0, 0
	case a.FactoryStall != nil:
		return a.FactoryStall.Since, a.FactoryStall.At, len(a.FactoryStall.Failures), 0, 0
	case a.HeldWork != nil:
		var since time.Time
		if a.HeldWork.Since != nil {
			since = *a.HeldWork.Since
		}
		return since, time.Time{}, a.HeldWork.Count, 0, a.HeldWork.Count
	case a.Service != nil:
		return a.Service.DiedAt, time.Time{}, a.Service.Failures, 0, 0
	case a.ServiceCopies != nil:
		return time.Time{}, time.Time{}, a.ServiceCopies.Count(), 0, 0
	case a.UntracedPass != nil:
		return a.UntracedPass.StartedAt, time.Time{}, 0, 0, 0
	case a.DocumentApproval != nil:
		return a.DocumentApproval.waitedSince(), time.Time{}, 0, 0, 0
	case a.LaneHumanBlock != nil:
		return a.LaneHumanBlock.Entry.Since, time.Time{}, 0, 0, 0
	case a.KeptHeavyCheck != nil:
		return a.KeptHeavyCheck.Since(), time.Time{}, 0, 1, 0
	case a.QueueOverdue != nil:
		return a.QueueOverdue.Since, time.Time{}, 0, 0, 0
	case a.EpicStep != nil:
		return a.EpicStep.Since, a.EpicStep.Raised, 0, 0, 0
	case a.TurnTooLarge != nil:
		return a.TurnTooLarge.Refused.FirstAt, a.TurnTooLarge.Refused.At, a.TurnTooLarge.Refused.Refusals, 0, 0
	case a.OwedStep != nil:
		return a.OwedStep.EndedAt, time.Time{}, 0, 1, 0
	case a.Publication != nil:
		return a.Publication.EndedAt, time.Time{}, 0, 1, 0
	case a.CapacityBlocked != nil && a.CapacityBlocked.Run != nil:
		return a.CapacityBlocked.Run.Since, time.Time{}, 0, 1, 0
	case a.CapacityBlocked != nil && a.CapacityBlocked.Conversation != nil:
		return a.CapacityBlocked.Conversation.Since, time.Time{}, a.CapacityBlocked.Conversation.Refusals, 0, 0
	}
	return time.Time{}, time.Time{}, 0, 0, 0
}

// problemSources is the identifiers of the records an entry was derived from,
// each once, in a fixed order.
func problemSources(a Attention) []string {
	sources := []string{a.ID, a.WorkItemID}
	if action := a.OperatorAction; action != nil {
		sources = append(sources, action.ReportID, action.RunID)
	}
	if a.OldestProposal != nil {
		sources = append(sources, a.OldestProposal.ID)
	}
	var kept []string
	for _, source := range sources {
		if source = strings.TrimSpace(source); source != "" && !slices.Contains(kept, source) {
			kept = append(kept, source)
		}
	}
	if kept == nil {
		kept = []string{}
	}
	return kept
}

// attentionIdentity is what makes two attention entries the same entry: its
// kind and the record it is about.
func attentionIdentity(a Attention) string {
	return string(a.Kind) + ":" + a.ID + ":" + a.WorkItemID
}

// citableSource reports a source identifier specific enough that an item's text
// naming it is a citation of that record and not a coincidence: a run's,
// report's, amendment's, or conversation's identifier carries a digit and runs
// to some length, where a pass's name or a hold's switch does not.
func citableSource(source string) bool {
	return len(source) >= 8 && strings.ContainsAny(source, "0123456789") && !strings.ContainsAny(source, " \t\n")
}

// fixingItem is the open work item that fixes a problem: the item the
// registry names as closing the gap where the harness cannot carry out a
// role's decision, and otherwise the admitted, unfinished item whose own text
// cites one of the problem's source records, the most urgent first. It never
// names the item the problem is about, which cites itself.
func fixingItem(p Problem, items []beads.WorkItem) string {
	if hand := p.Entry.Ownership.Hand; hand != nil && hand.ClosedBy != "" {
		return hand.ClosedBy
	}
	var cited []string
	for _, source := range p.Sources {
		if citableSource(source) && source != p.Entry.WorkItemID {
			cited = append(cited, source)
		}
	}
	if len(cited) == 0 {
		return ""
	}
	var found *beads.WorkItem
	for index := range items {
		item := &items[index]
		if item.Status == "closed" || item.ID == p.Entry.WorkItemID || slices.Contains(cited, item.ID) {
			continue
		}
		whole := item.WithText()
		text := strings.Join([]string{whole.Title, whole.Description, whole.Design, whole.AcceptanceCriteria, whole.Notes}, "\n")
		names := false
		for _, source := range cited {
			names = names || strings.Contains(text, source)
		}
		if !names {
			continue
		}
		if found == nil || item.Priority < found.Priority || (item.Priority == found.Priority && item.ID < found.ID) {
			found = item
		}
	}
	if found == nil {
		return ""
	}
	return found.ID
}

// DeriveProblems is the problems list for a standing that has built its
// needs-a-human line, its factory problems, and its capacity-blocked state.
// Items is the tracker listing the standing read, used only to find the item
// fixing each problem; nil finds none.
func DeriveProblems(s Standing, items []beads.WorkItem) []Problem {
	entries := slices.Clone(s.NeedsHuman)
	entries = append(entries, s.FactoryProblems...)
	entries = append(entries, s.CapacityBlocked.Attention()...)
	problems := []Problem{}
	at := map[string]int{}
	leftovers := newLeftoverReading(s.HandedOnTasks, items)
	// An entry that names the operator and offers him no step is a fault in
	// the harness as well as a wait, so it is listed a second time, as broken
	// (docs/designs/dashboard-design.md, under "The Blocked list in groups").
	type placing struct {
		entry  Attention
		broken bool
	}
	var placings []placing
	for _, entry := range entries {
		placings = append(placings, placing{entry: entry})
		if entry.NamesYouWithoutStep() {
			placings = append(placings, placing{entry: entry, broken: true})
		}
	}
	for _, placed := range placings {
		entry := placed.entry
		if greenQueuedMerge(entry) {
			continue
		}
		kind := problemKindOf(entry)
		noStep := ""
		if placed.broken {
			kind, noStep = ProblemBroken, BlockedNoStepSays
		}
		if leftovers.stoppedRun(entry) {
			// The development manager stopped every clean-up of this run that was
			// handed to her, so its entry clears: nothing is left to move.
			continue
		}
		entry = leftovers.handedTo(entry)
		leftover, nextTry := leftovers.of(entry)
		if leftover != "" {
			kind = ProblemLeftover
		}
		identity := string(kind) + ":" + attentionIdentity(entry)
		since, latest, count, runs, waiting := problemFacts(entry)
		if count < 1 {
			count = 1
		}
		if index, seen := at[identity]; seen {
			// The same entry reached from two lines is one problem said once.
			// Only an occurrence the record counts apart adds to its count.
			folded := &problems[index]
			if !sameRecordFacts(folded.Entry, entry) {
				folded.Count += count
				folded.Cost.Runs += runs
				folded.Cost.Waiting += waiting
				folded.Since = earlier(folded.Since, since)
				folded.Latest = later(folded.Latest, latest)
			}
			continue
		}
		problem := Problem{
			Kind:     kind,
			Identity: identity,
			Entry:    entry,
			Since:    problemMoment(since),
			Latest:   problemMoment(latest),
			Count:    count,
			Cost:     ProblemCost{Runs: runs, Waiting: waiting, Money: MoneyNotRecorded},
			Sources:  problemSources(entry),
			Leftover: leftover,
			NextTry:  nextTry,
			NoStep:   noStep,
		}
		at[identity] = len(problems)
		problems = append(problems, problem)
	}
	for index := range problems {
		problem := &problems[index]
		if problem.Since != nil && !s.ObservedAt.IsZero() && s.ObservedAt.After(*problem.Since) {
			stood := int64(s.ObservedAt.Sub(*problem.Since) / time.Second)
			problem.Cost.StoodSeconds = &stood
		}
		if problem.FixedBy = fixingItem(*problem, items); problem.FixedBy != "" {
			problem.FixedBySays = s.Titles.Name(problem.FixedBy)
		}
	}
	sortProblems(problems)
	return problems
}

// sortProblems puts the problems in the list's order: by kind, broken first,
// then the longest standing first.
func sortProblems(problems []Problem) {
	order := map[ProblemKind]int{}
	for index, kind := range ProblemKinds() {
		order[kind] = index
	}
	sort.SliceStable(problems, func(i, j int) bool {
		a, b := problems[i], problems[j]
		if order[a.Kind] != order[b.Kind] {
			return order[a.Kind] < order[b.Kind]
		}
		switch {
		case a.Since != nil && b.Since != nil && !a.Since.Equal(*b.Since):
			return a.Since.Before(*b.Since)
		case (a.Since == nil) != (b.Since == nil):
			return a.Since != nil
		}
		return a.Identity < b.Identity
	})
}

// sameRecordFacts reports two entries that say the same thing of the same
// record, which is the one entry reached from two lines rather than two
// occurrences.
func sameRecordFacts(a, b Attention) bool { return a.What() == b.What() }

func problemMoment(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	at = at.UTC()
	return &at
}

func earlier(current *time.Time, other time.Time) *time.Time {
	if other.IsZero() || (current != nil && !other.Before(*current)) {
		return current
	}
	return problemMoment(other)
}

func later(current *time.Time, other time.Time) *time.Time {
	if other.IsZero() || (current != nil && !other.After(*current)) {
		return current
	}
	return problemMoment(other)
}

// OperatorsProblems is the problems whose owner is the operator: the slice the
// needs-a-human line shows.
func OperatorsProblems(problems []Problem) []Problem {
	var mine []Problem
	for _, problem := range problems {
		if problem.OperatorsMove() {
			mine = append(mine, problem)
		}
	}
	return mine
}

// SetProblems derives the standing's problems from the entries it already
// carries, names every source the list could not read whole, and puts on the
// needs-a-human line any problem of the operator's it does not carry yet.
// Items is the tracker listing the standing read, or nil.
func (s *Standing) SetProblems(items []beads.WorkItem) {
	// An ended run whose clean-up was handed to the development manager is hers
	// on the line too, so the line and the problems name one owner for it.
	leftovers := newLeftoverReading(s.HandedOnTasks, items)
	for index := range s.NeedsHuman {
		s.NeedsHuman[index] = leftovers.handedTo(s.NeedsHuman[index])
	}
	s.Problems = DeriveProblems(*s, items)
	s.ProblemsProblem = joinProblems(joinProblems(s.NeedsHumanProblem, s.FactoryProblemsProblem),
		joinProblems(s.CapacityBlocked.RunsProblem, s.CapacityBlocked.ConversationsProblem))
	s.reconcileOperatorSlice()
	// Without the epic records in hand the list is grouped as with epic mode
	// off; ReadStanding groups it again under the epics it read.
	s.GroupUnderEpics(EpicScope{})
}

// GroupUnderEpics groups the Blocked list and the list of reports not yet
// handled under the epic scope, marks the needs-a-human line's entries outside
// the open epics, and lists as a broken problem every Blocked entry that work
// inside an open epic waits on a role nothing will start a pass of
// (docs/designs/dashboard-design.md, under "The Blocked list in groups"). Those
// broken problems are worked out from this grouping alone: any an earlier
// grouping listed are dropped first, so a problem leaves the list on the first
// reading after its entry leaves the group for faults in the harness.
func (s *Standing) GroupUnderEpics(scope EpicScope) {
	kept := s.Problems[:0:0]
	for _, problem := range s.Problems {
		if problem.NotWoken == "" {
			kept = append(kept, problem)
		}
	}
	s.Problems = kept
	s.BlockedGroups = GroupBlocked(s.Problems, scope)
	s.ReportGroups = GroupReports(s.Problems, scope)
	s.MarkOutsideEpics()
	s.Problems = append(s.Problems, notWokenProblems(s.Problems, s.BlockedGroups)...)
	sortProblems(s.Problems)
}

// notWokenProblems is one broken problem for each entry the Blocked list's
// group for faults in the harness holds because nothing will start its role's
// pass for it, carrying the sentence that entry shows. Each keeps everything
// its blocked problem says of when it began, what it has cost, and the item
// fixing it, because it is the same wait seen as the harness's fault.
func notWokenProblems(problems []Problem, groups []BlockedGroup) []Problem {
	byIdentity := map[string]Problem{}
	for _, problem := range problems {
		byIdentity[problem.Identity] = problem
	}
	var broken []Problem
	for _, group := range groups {
		if group.Key != BlockedHarnessFault {
			continue
		}
		for _, entry := range group.Entries {
			blocked, found := byIdentity[entry.Identity]
			if entry.NotWoken == "" || !found {
				continue
			}
			problem := blocked
			problem.Kind = ProblemBroken
			problem.Identity = string(ProblemBroken) + ":" + attentionIdentity(blocked.Entry)
			problem.NotWoken = entry.NotWoken
			problem.Sources = slices.Clone(blocked.Sources)
			broken = append(broken, problem)
		}
	}
	return broken
}

// reconcileOperatorSlice puts on the needs-a-human line every problem whose
// owner is the operator and which the line does not already carry, so the
// line and the problems' operator slice are one set. Every problem's entry
// came from the line or from a list beside it, so this adds only an entry a
// list beside the line resolved to the operator.
func (s *Standing) reconcileOperatorSlice() {
	carried := map[string]bool{}
	for _, entry := range s.NeedsHuman {
		carried[attentionIdentity(entry)] = true
	}
	for _, problem := range s.Problems {
		if identity := attentionIdentity(problem.Entry); problem.OperatorsMove() && !carried[identity] {
			s.NeedsHuman = append(s.NeedsHuman, problem.Entry)
			carried[identity] = true
		}
	}
}

// leftoverReading is what tells a leftover of finished work from work that is
// not moving: which items the tracker listing holds as closed, and which runs
// have a clean-up handed to the development manager.
type leftoverReading struct {
	closed map[string]bool
	handed map[string][]runstate.MaintenanceTask
}

func newLeftoverReading(handed []runstate.MaintenanceTask, items []beads.WorkItem) leftoverReading {
	reading := leftoverReading{closed: map[string]bool{}, handed: map[string][]runstate.MaintenanceTask{}}
	for _, item := range items {
		if strings.TrimSpace(item.Status) == "closed" {
			reading.closed[strings.TrimSpace(item.ID)] = true
		}
	}
	for _, task := range handed {
		reading.handed[task.RunID] = append(reading.handed[task.RunID], task)
	}
	return reading
}

// of says why an entry is left over from finished work, and is empty where it
// is not. Only an ended run's owed step or unsettled publication can be one: an
// entry on anything still going is work that should be moving. An item the
// listing does not hold, or a standing read with no listing, is not known to be
// closed, and its entry stays among the problems.
func (l leftoverReading) of(entry Attention) (string, *time.Time) {
	if entry.Kind != AttentionOwedStep && entry.Kind != AttentionPublication {
		return "", nil
	}
	if tasks := l.handed[entry.ID]; len(tasks) > 0 {
		says := make([]string, 0, len(tasks))
		var next time.Time
		for _, task := range tasks {
			says = append(says, task.Says())
			// Neither a stopped clean-up nor one she asked to have tried at the
			// next pass waits for a day's try, so neither sets the time.
			if task.Stopped() || task.RetryAsked() {
				continue
			}
			if next.IsZero() || task.NextTry().Before(next) {
				next = task.NextTry()
			}
		}
		return "Left over: " + strings.Join(says, "; ") + ".", problemMoment(next)
	}
	if l.closed[entry.WorkItemID] {
		return fmt.Sprintf("Left over from finished work: %s is closed and this run has ended, so nothing here is work that should be moving; who clears it is said beside it.", entry.WorkItemID), nil
	}
	return "", nil
}

// stoppedRun reports an ended run's entry whose every clean-up handed to the
// development manager she has stopped. An entry the operator owns is never
// dropped, so his line and his slice of the problems stay one set.
func (l leftoverReading) stoppedRun(entry Attention) bool {
	if entry.Kind != AttentionOwedStep && entry.Kind != AttentionPublication || entry.Mover.IsOperator() {
		return false
	}
	tasks := l.handed[entry.ID]
	if len(tasks) == 0 {
		return false
	}
	for _, task := range tasks {
		if !task.Stopped() {
			return false
		}
	}
	return true
}

// handedTo is an ended run's entry with the fact that a clean-up of the run was
// handed to the development manager, and not stopped by her, written on its
// record and the owner asked of the ownership registry again, which gives it
// to her (docs/designs/clearing-leftovers-of-finished-work.md, section 3). Any
// other entry is returned as it was.
func (l leftoverReading) handedTo(entry Attention) Attention {
	if !slices.ContainsFunc(l.handed[entry.ID], func(task runstate.MaintenanceTask) bool { return !task.Stopped() }) {
		return entry
	}
	switch {
	case entry.Kind == AttentionOwedStep && entry.OwedStep != nil:
		step := *entry.OwedStep
		step.CleanupHandedOn = true
		entry.OwedStep = &step
	case entry.Kind == AttentionPublication && entry.Publication != nil:
		publication := *entry.Publication
		publication.CleanupHandedOn = true
		entry.Publication = &publication
	default:
		return entry
	}
	return resolved(entry)
}
