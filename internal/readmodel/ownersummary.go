package readmodel

// The owner summary: where things stand, in five answers a person can read
// without knowing how the harness works.
//
// The four lines, the throughput, and the spend each answer part of what the
// owner asks, in the harness's own terms: run records, stop causes, and the
// entries of the attention line. Reading them to find out where things stand
// meant reading the failure chains behind them. This puts five answers ahead of
// all of it, on the dashboard and as the opening of `yoyo status`:
//
//  1. what landed since a chosen time, code changes apart from documents
//     published;
//  2. what is in progress, each with the newest result about its change, and
//     each approved change waiting to land in a merge queue, with its place;
//  3. what is blocked, each with whose move it is and what happens next, and
//     the runs that ended without landing, one line per cause;
//  4. what needs the owner's own decision, and only steps only a person can
//     take;
//  5. what it cost.
//
// It derives nothing the three readings do not already say. Who owns an entry
// is the ownership registry's answer the attention line carries, what landed is
// the throughput's landed runs, and the cost is the spend reading's figure, so
// the summary and the sections under it cannot disagree. A stop cause is said
// in the words runstate.StopSays owns for it, as every surface says one. What it adds is
// wording and grouping: an entry that recurs — the same kind of thing, owned by
// the same mover, ended by the same step, and for a step only the owner can
// take also asking the same act on the same item for the same reason
// (groupAttention) — is one line with its count and its latest time, and a run
// identifier, a stop cause's code, or a configuration
// key is never in a line. Those are kept on each entry as its detail, which the
// dashboard opens on a click and `yoyo status --detail` prints.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// SummaryPeriod is the time the summary counts what landed and what it cost
// from: today since local midnight, or the last seven local days with today
// the first of them. They are the throughput's and the spend's own windows of
// local days, so a figure in the summary is a figure the sections under it
// show.
type SummaryPeriod string

const (
	SummaryToday SummaryPeriod = "today"
	SummaryWeek  SummaryPeriod = "week"
)

// SummaryPeriods is every period the summary can be asked for, in the order a
// surface offers them.
func SummaryPeriods() []SummaryPeriod { return []SummaryPeriod{SummaryToday, SummaryWeek} }

// ParseSummaryPeriod reads a period as a person types it. Empty is today.
func ParseSummaryPeriod(text string) (SummaryPeriod, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", "today":
		return SummaryToday, nil
	case "week", "7d", "7 days", "last 7 days":
		return SummaryWeek, nil
	}
	return "", fmt.Errorf("%q is not a time the summary counts from; say today or week", text)
}

// days is how many local days the period covers, today counting as the first.
func (p SummaryPeriod) days() int {
	if p == SummaryWeek {
		return 7
	}
	return 1
}

// OwnerSummary is the five answers. Every answer is present: one with nothing
// in it says so in words, and one whose source could not be read says that
// rather than nothing.
type OwnerSummary struct {
	ObservedAt time.Time     `json:"observed_at"`
	Period     SummaryPeriod `json:"period"`
	// Since is the first moment the period covers, and SinceSays the period as
	// the summary's heading says it, in the operator's local zone with the zone
	// named.
	Since     time.Time `json:"since"`
	SinceSays string    `json:"since_says"`

	// StartsStopped is the condition that refuses every new run start, while
	// one stands, as one line: what cannot happen and why, since when, what
	// clears it, and who can. It is said ahead of the five answers, because
	// nothing in them moves until it clears, and it is nil once it has.
	StartsStopped *SummaryEntry `json:"starts_stopped,omitempty"`

	// Landed is the code changes that reached the target branch in the period,
	// and Published the confirmed documents that did. They are apart because a
	// document published is the owning role's words landing, and a code change
	// is the product changing.
	Landed    SummaryAnswer `json:"landed"`
	Published SummaryAnswer `json:"published"`
	// Moving is each run in progress with the newest result about its change,
	// and each approved change waiting to land in a merge queue with its place
	// there (summarizeQueued).
	Moving SummaryAnswer `json:"moving"`
	// Blocked is what waits on somebody other than the owner, each with whose
	// move it is and the next step, and Failures the runs that stopped in the
	// period without landing, one line per cause with its count and latest time.
	// A run whose approved change waits in a merge queue has not stopped and is
	// never among them (Window.StopsByCause).
	Blocked  SummaryAnswer `json:"blocked"`
	Failures SummaryAnswer `json:"failures"`
	// Decisions is what only the owner can do: the entries the ownership
	// registry gives him for a reason on its closed list, and the decisions a
	// role made that need his hand to carry out.
	Decisions SummaryAnswer `json:"decisions"`
	// Cost is what the period cost, as the spend reading prices it.
	Cost SummaryAnswer `json:"cost"`
	// Quiet says, in one sentence, that every answer is nothing: nothing
	// landed, moving, blocked, or ended without landing, nothing needs the
	// owner, and nothing was spent. It is empty whenever any answer has
	// something in it or could not be read, and a surface with room for one
	// sentence shows it in place of the five.
	Quiet string `json:"quiet,omitempty"`
}

// SummaryAnswer is one answer: its heading, the answer in one sentence, and the
// lines under it.
type SummaryAnswer struct {
	Heading string         `json:"heading"`
	Says    string         `json:"says"`
	Entries []SummaryEntry `json:"entries"`
	// Unread says the answer's source could not be read, and Detail why, in the
	// source's own words.
	Unread bool     `json:"unread,omitempty"`
	Detail []string `json:"detail,omitempty"`
}

// SummaryEntry is one line of an answer. Says is the line in ordinary words;
// WaitingOn and Next are who has to act and what happens next where the answer
// carries them; Count is how many occurrences the line stands for, and Latest
// the newest of them. Detail is everything technical behind the line — run
// identifiers, stop causes, commands — which a surface shows only when asked.
type SummaryEntry struct {
	// Line is the whole line as every surface prints it: Says, the time, the
	// next step, and who it waits on, worded once here.
	Line       string    `json:"line"`
	Says       string    `json:"says"`
	WorkItemID string    `json:"work_item_id,omitempty"`
	WaitingOn  string    `json:"waiting_on,omitempty"`
	Next       string    `json:"next,omitempty"`
	Count      int       `json:"count"`
	Latest     time.Time `json:"latest,omitzero"`
	LatestSays string    `json:"latest_says,omitempty"`
	Detail     []string  `json:"detail,omitempty"`
	// Account is what a decision of the owner's changes, why, what approving
	// and declining each lead to, and why it is his (DecisionAccount). Every
	// surface prints it under the line, not behind Detail, because it is what
	// he decides from. Decision is how the dashboard opens the decision whole,
	// its OperatorDecision.Key, where the dashboard puts it to him.
	Account  *DecisionAccount `json:"account,omitempty"`
	Decision string           `json:"decision,omitempty"`
}

// SummaryInputs are the three readings the summary is made from, each with
// what stopped it being read where it could not be. A nil reading with no
// problem is one nothing was wired to read.
type SummaryInputs struct {
	Standing          *Standing
	StandingProblem   string
	Throughput        *Throughput
	ThroughputProblem string
	Spend             *Spend
	SpendProblem      string
	// StandingHealth, ThroughputHealth and SpendHealth say when each reading was
	// taken and why no newer one replaced it, where its latest failed. The
	// answers made from it then say so.
	StandingHealth   SectionHealth
	ThroughputHealth SectionHealth
	SpendHealth      SectionHealth
	Period           SummaryPeriod
	// Now anchors the period; it defaults to the standing's observation time,
	// and to the wall clock where there is none.
	Now time.Time
}

// Summarize makes the five answers from the three readings. It reads nothing
// itself and never fails: an answer whose reading is missing says so.
func Summarize(in SummaryInputs) OwnerSummary {
	now := in.Now
	if now.IsZero() && in.Standing != nil {
		now = in.Standing.ObservedAt
	}
	if now.IsZero() {
		now = time.Now()
	}
	period := in.Period
	if period != SummaryWeek {
		period = SummaryToday
	}
	since := startOfLocalDay(now, period.days())
	summary := OwnerSummary{
		ObservedAt: now,
		Period:     period,
		Since:      since,
		SinceSays:  periodSays(period, since),
	}
	names := summaryNames{standing: in.Standing, throughput: in.Throughput}

	summary.Landed, summary.Published, summary.Failures = summarizeEndings(in, period, now, names)
	summary.Moving = summarizeMoving(in, now, names)
	summary.Blocked, summary.Decisions = summarizeWaiting(in, now, names)
	summary.Cost = summarizeCost(in, period, now)
	summary.StartsStopped = summarizeStartsStopped(in, now)
	if summary.StartsStopped != nil {
		summary.StartsStopped.Line = summary.StartsStopped.line()
		summary.Decisions = withStartsStopped(summary.Decisions, *summary.StartsStopped, in.Standing)
	}
	if !summary.sayOutOfDate(in, now) && summary.nothing() {
		summary.Quiet = "Nothing landed, nothing is in progress or blocked, no run ended without landing, nothing needs you, and nothing was spent, " + summary.SinceSays + "."
	}
	for _, answer := range summary.answers() {
		for index := range answer.Entries {
			answer.Entries[index].Line = answer.Entries[index].line()
		}
	}
	return summary
}

// sayOutOfDate says on each answer made from an earlier reading when that was
// read and why, and reports whether any was.
func (s *OwnerSummary) sayOutOfDate(in SummaryInputs, now time.Time) bool {
	var running, waiting []SectionHealth
	if in.Standing != nil {
		running = in.Standing.outOfDate(sectionRunning, sectionMergeQueues)
		waiting = in.Standing.outOfDate(sectionNotStartable)
	}
	any := false
	for _, made := range []struct {
		from    []SectionHealth
		answers []*SummaryAnswer
	}{
		{[]SectionHealth{in.ThroughputHealth}, []*SummaryAnswer{&s.Landed, &s.Published, &s.Failures}},
		{append(running, in.StandingHealth), []*SummaryAnswer{&s.Moving}},
		{append(waiting, in.StandingHealth), []*SummaryAnswer{&s.Blocked, &s.Decisions}},
		{[]SectionHealth{in.SpendHealth}, []*SummaryAnswer{&s.Cost}},
	} {
		for _, health := range made.from {
			if !health.OutOfDate() {
				continue
			}
			any = true
			for _, answer := range made.answers {
				if !answer.Unread {
					answer.Says += "; out of date, read at " + summaryMoment(health.TakenAt, now)
					answer.Detail = append(answer.Detail, health.says(now))
				}
			}
		}
	}
	return any
}

// nothing reports every answer read and empty, and nothing spent.
func (s *OwnerSummary) nothing() bool {
	if s.StartsStopped != nil {
		return false
	}
	for _, answer := range s.answers() {
		if answer.Unread || len(answer.Entries) > 0 {
			return false
		}
	}
	return s.Cost.Says == "$0.00 across "+count(0, "provider call")
}

// answers is every answer in the order the summary prints them.
func (s *OwnerSummary) answers() []*SummaryAnswer {
	return []*SummaryAnswer{&s.Landed, &s.Published, &s.Moving, &s.Blocked, &s.Failures, &s.Decisions, &s.Cost}
}

// periodSays is the period as the heading says it.
func periodSays(period SummaryPeriod, since time.Time) string {
	if period == SummaryWeek {
		return "over the last 7 days, since " + since.Format("Monday January 2") + " at " + since.Format("15:04 MST")
	}
	return "today, since " + since.Format("15:04 MST") + " on " + since.Format("Monday January 2")
}

// summaryMoment is a moment as a summary line says it: the minute where it is
// today, and the day as well where it is not, always in the operator's local
// zone with the zone named.
func summaryMoment(moment, now time.Time) string {
	if moment.IsZero() {
		return ""
	}
	local, today := moment.Local(), now.Local()
	if local.Year() == today.Year() && local.YearDay() == today.YearDay() {
		return local.Format("15:04 MST")
	}
	return local.Format("Mon Jan 2 15:04 MST")
}

// summaryNames names a work item as the readings name it: the standing's one
// tracker listing first, the throughput's names next, and the title a run
// recorded at its claim where neither holds it.
type summaryNames struct {
	standing   *Standing
	throughput *Throughput
}

func (n summaryNames) name(id, recorded string) string {
	id = strings.TrimSpace(id)
	if n.standing != nil && n.standing.Titles != nil {
		if _, known := n.standing.Titles.Title(id); known && n.standing.Titles.Readable() {
			return n.standing.Titles.Name(id)
		}
	}
	if n.throughput != nil {
		if named, ok := n.throughput.WorkItemNames[id]; ok && named != "" {
			return named
		}
	}
	if n.standing != nil {
		if named, ok := n.standing.WorkItemNames[id]; ok && named != "" {
			return named
		}
	}
	if title := strings.TrimSpace(recorded); title != "" {
		return title + " (" + id + ")"
	}
	// Nothing holds a title: the reading's tracker listing still says why,
	// beside the id — not in the tracker, or the tracker unreadable — as every
	// list the harness builds does.
	if n.standing != nil && n.standing.Titles != nil {
		return n.standing.Titles.Name(id)
	}
	return id
}

// unreadAnswer is an answer whose reading could not be made.
func unreadAnswer(heading, problem string) SummaryAnswer {
	if strings.TrimSpace(problem) == "" {
		problem = "nothing was wired to read it"
	}
	return SummaryAnswer{Heading: heading, Says: "could not be read just now", Entries: []SummaryEntry{}, Unread: true, Detail: []string{problem}}
}

// windowFor is the throughput's window covering the period.
func windowFor(throughput *Throughput, period SummaryPeriod) (Window, bool) {
	for _, window := range throughput.Windows {
		if window.Days == period.days() {
			return window, true
		}
	}
	return Window{}, false
}

// summarizeEndings is the landed code changes, the documents published, and
// the runs that ended without landing, from the throughput's window for the
// period.
func summarizeEndings(in SummaryInputs, period SummaryPeriod, now time.Time, names summaryNames) (SummaryAnswer, SummaryAnswer, SummaryAnswer) {
	const (
		landedHeading    = "Landed"
		publishedHeading = "Documents published"
		failuresHeading  = "Ended without landing"
	)
	problem := in.ThroughputProblem
	if problem == "" && in.Throughput != nil {
		problem = in.Throughput.RunsProblem
	}
	if in.Throughput == nil || problem != "" {
		return unreadAnswer(landedHeading, problem), unreadAnswer(publishedHeading, problem), unreadAnswer(failuresHeading, problem)
	}
	window, ok := windowFor(in.Throughput, period)
	if !ok {
		missing := fmt.Sprintf("the throughput carries no window of %d days", period.days())
		return unreadAnswer(landedHeading, missing), unreadAnswer(publishedHeading, missing), unreadAnswer(failuresHeading, missing)
	}
	landed := SummaryAnswer{Heading: landedHeading, Entries: []SummaryEntry{}}
	published := SummaryAnswer{Heading: publishedHeading, Entries: []SummaryEntry{}}
	for _, run := range window.LandedItems {
		entry := SummaryEntry{Count: 1, Latest: run.LandedAt, LatestSays: summaryMoment(run.LandedAt, now), Detail: []string{"run " + run.RunID}}
		if run.Document != "" {
			entry.Says = run.Document
			published.Entries = append(published.Entries, entry)
			continue
		}
		entry.WorkItemID = run.WorkItemID
		entry.Says = names.name(run.WorkItemID, run.Title)
		landed.Entries = append(landed.Entries, entry)
	}
	landed.Says = count(len(landed.Entries), "code change")
	published.Says = count(len(published.Entries), "document")

	failures := SummaryAnswer{Heading: failuresHeading, Entries: []SummaryEntry{}}
	grouped := map[string]*SummaryEntry{}
	var order []string
	for class, number := range window.StopsByCause {
		if number == 0 {
			continue
		}
		cause := runstate.StopSays(class)
		entry, seen := grouped[cause]
		if !seen {
			entry = &SummaryEntry{}
			grouped[cause] = entry
			order = append(order, cause)
		}
		entry.Count += number
		if latest := window.LatestStopByCause[class]; latest.After(entry.Latest) {
			entry.Latest = latest
		}
		entry.Detail = append(entry.Detail, fmt.Sprintf("recorded stop cause %s: %d", class, number))
	}
	total := 0
	for _, cause := range order {
		entry := grouped[cause]
		sort.Strings(entry.Detail)
		entry.Says = count(entry.Count, "run") + ": " + cause
		entry.LatestSays = summaryMoment(entry.Latest, now)
		total += entry.Count
		failures.Entries = append(failures.Entries, *entry)
	}
	sortEntries(failures.Entries)
	failures.Says = count(total, "run")
	return landed, published, failures
}

// sortEntries puts the most occurrences first, then the newest, then the
// line's words, so two readings of one state list it in one order.
func sortEntries(entries []SummaryEntry) {
	sort.SliceStable(entries, func(first, second int) bool {
		a, b := entries[first], entries[second]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if !a.Latest.Equal(b.Latest) {
			return a.Latest.After(b.Latest)
		}
		return a.Says < b.Says
	})
}

// summarizeMoving is each run in progress with the newest result about its
// change.
func summarizeMoving(in SummaryInputs, now time.Time, names summaryNames) SummaryAnswer {
	const heading = "In progress"
	if in.Standing == nil || in.StandingProblem != "" {
		return unreadAnswer(heading, in.StandingProblem)
	}
	if in.Standing.RunningProblem != "" {
		return unreadAnswer(heading, in.Standing.RunningProblem)
	}
	moving := SummaryAnswer{Heading: heading, Entries: []SummaryEntry{}}
	for _, run := range in.Standing.Running {
		entry := SummaryEntry{Says: names.name(run.WorkItemID, run.Title) + " — " + stageSays(run), WorkItemID: run.WorkItemID, Count: 1, Detail: runDetail(run)}
		switch {
		case run.Unrecorded != "":
			// Its phase is what the last process wrote; nothing is working on it.
			entry.Says = names.name(run.WorkItemID, run.Title) + fmt.Sprintf(" — not being worked on: the harness's tries to carry it on keep ending without taking it up, and after %d it stops the run for the development manager", runstate.MaxUnrecordedContinuations)
			entry.Detail = append(entry.Detail, run.Unrecorded)
			if run.NoProcess != "" {
				entry.Detail = append(entry.Detail, run.NoProcess)
			}
			if run.NoProcessRemedy != "" {
				entry.Detail = append(entry.Detail, run.NoProcessRemedy)
			}
		case run.NoProcess != "":
			entry.Says += "; nothing is running it any more"
			entry.Detail = append(entry.Detail, run.NoProcess)
			if run.NoProcessRemedy != "" {
				entry.Detail = append(entry.Detail, run.NoProcessRemedy)
			}
		case run.Evidence != "":
			entry.Says += "; latest: " + run.Evidence
			entry.Latest = run.EvidenceAt
			entry.LatestSays = summaryMoment(run.EvidenceAt, now)
		default:
			entry.Says += "; no check or review result yet"
		}
		moving.Entries = append(moving.Entries, entry)
	}
	for _, run := range in.Standing.PausedRuns {
		entry := SummaryEntry{Says: names.name(run.WorkItemID, run.Title) + " — paused until the work it waits on lands", WorkItemID: run.WorkItemID, Count: 1, Detail: runDetail(run)}
		if run.WaitingForCI {
			entry.Says = names.name(run.WorkItemID, run.Title) + " — waiting on GitHub's checks, no developer working"
		}
		if run.WaitingOn != "" {
			entry.Detail = append(entry.Detail, "waiting on "+run.WaitingOn)
		}
		moving.Entries = append(moving.Entries, entry)
	}
	runs := len(moving.Entries)
	queued := summarizeQueued(in.Standing, names)
	moving.Entries = append(moving.Entries, queued...)
	moving.Says = count(runs, "run")
	if len(queued) > 0 {
		moving.Says += ", and " + count(len(queued), "approved change") + " waiting to land"
	}
	if problem := in.Standing.MergeQueuesProblem; problem != "" {
		moving.Says += "; not every merge queue could be read"
		moving.Detail = append(moving.Detail, problem)
	}
	return moving
}

// summarizeQueued is each approved change waiting to land in a merge queue,
// with its place in that queue. Its run ended succeeded when the queue took
// the change, so it is in progress rather than among the runs that ended
// without landing (Window.Queued). The place is the entry's position among
// the changes the queue has not finished with, in the order the queue works
// them, which is the order `yoyo status` lists the queue in. A change handed
// back is left out: its run, or the development manager, has it now, and the
// lines that follow that run say so.
func summarizeQueued(standing *Standing, names summaryNames) []SummaryEntry {
	var entries []SummaryEntry
	for _, queue := range standing.MergeQueues {
		open := queue.Entries[:min(queue.Open, len(queue.Entries))]
		for index, queued := range open {
			if queued.State == QueueEntryHandedBack {
				continue
			}
			says := fmt.Sprintf("waiting to land: number %d of %d in the merge queue for %s", index+1, len(open), queue.TargetBranch)
			switch queued.State {
			case QueueEntryWaiting:
			case QueueEntryRecording:
				says = "landed through the merge queue for " + queue.TargetBranch + "; recording the landing is not finished"
			default:
				says += " (" + queued.Label + ")"
			}
			detail := []string{"run " + queued.RunID, fmt.Sprintf("merge queue entry %d", queued.Order)}
			if queued.Why != "" {
				detail = append(detail, queued.Why)
			}
			entries = append(entries, SummaryEntry{
				Says:       names.name(queued.WorkItemID, queued.Title) + " — " + says,
				WorkItemID: queued.WorkItemID,
				Count:      1,
				Detail:     detail,
			})
		}
	}
	return entries
}

// stageSays is where a run is, in words.
func stageSays(run RunningRun) string {
	if run.documentLanding {
		return "publishing a document"
	}
	switch run.Stage {
	case StageStarting:
		return "starting"
	case StageChecking:
		return "in its checks"
	case StageReviewing:
		return "in review"
	case StageIntegrating:
		return "landing"
	case StageUnknown:
		return "at a step this build does not know"
	}
	if run.Checks != "" {
		return "in its checks"
	}
	return "being developed"
}

// runDetail is what the summary keeps behind a run's line.
func runDetail(run RunningRun) []string {
	detail := []string{"run " + run.RunID}
	if run.Stage == StageUnknown {
		// Already said as a phase this build does not know (RunningRun.Phase).
		detail = append(detail, string(run.Phase))
	} else if run.Phase != "" {
		detail = append(detail, "phase "+string(run.Phase))
	}
	if run.Checks != "" {
		detail = append(detail, run.Checks)
	}
	if run.Model != "" {
		detail = append(detail, "model "+run.Model)
	}
	return detail
}

// evidenceOf is the newest result a run's record holds about its current
// change. The review is read first because it comes after the checks; the
// checks' three answers — passed, failed, a protected file refused — clear one
// another, so at most one of them is about the current attempt.
func evidenceOf(state runstate.State) (string, time.Time) {
	switch state.ReviewDecision {
	case runstate.ReviewApprove:
		return "the review approved the change", time.Time{}
	case runstate.ReviewRepair:
		return fmt.Sprintf("the review returned %s, and the developer is answering them", count(max(state.ReviewFindings, len(state.ReviewFindingDetails)), "finding")), time.Time{}
	case runstate.ReviewEscalate:
		return "the review said the work cannot be met as written", time.Time{}
	}
	switch {
	case state.PathRefusal != nil:
		return "the change touched a file it may not, and the developer is undoing that", time.Time{}
	case state.ReviewBoundRefusal != nil:
		return "the change was too large for the reviewer's copy, and the developer is making it fit", time.Time{}
	case state.CheckFailure != nil:
		return "a check failed, and the developer is repairing it", time.Time{}
	case state.ChecksPassed != nil:
		return "the checks passed", state.ChecksPassed.At
	}
	return "", time.Time{}
}

// keptWaiting is what waits on somebody as an earlier reading had it, where
// its record could not be read since: the owner's own and everybody else's,
// each on a line saying when it was read.
func keptWaiting(standing *Standing, now time.Time) (mine, theirs []SummaryEntry) {
	for _, kept := range standing.KeptProblems {
		if kept.Kind != ProblemBlocked || kept.Group == BlockedOutside {
			continue
		}
		entry := SummaryEntry{
			Says:      fmt.Sprintf("%s (last read at %s, and may be settled since)", kept.Entry.CitedWhat(), summaryMoment(kept.LastReadAt, now)),
			WaitingOn: waitingOn(kept.Entry.Mover),
			Next:      "check it once its record can be read again",
			Count:     1,
		}
		if kept.Group == BlockedYours {
			mine = append(mine, entry)
		} else {
			theirs = append(theirs, entry)
		}
	}
	return mine, theirs
}

// summarizeWaiting is what waits on somebody: the owner's own decisions, and
// everything else as blocked, each with whose move it is and the next step.
func summarizeWaiting(in SummaryInputs, now time.Time, names summaryNames) (SummaryAnswer, SummaryAnswer) {
	const (
		blockedHeading   = "Blocked"
		decisionsHeading = "Needs your decision"
	)
	if in.Standing == nil || in.StandingProblem != "" {
		return unreadAnswer(blockedHeading, in.StandingProblem), unreadAnswer(decisionsHeading, in.StandingProblem)
	}
	standing := in.Standing
	blocked := SummaryAnswer{Heading: blockedHeading, Entries: []SummaryEntry{}}
	decisions := SummaryAnswer{Heading: decisionsHeading, Entries: []SummaryEntry{}}

	// The held work the attention line counts is the same items the groups
	// below name with their next step, so it is said once, by the groups,
	// wherever the groups could be read.
	groupsRead := standing.NotStartableProblem == ""
	// Work outside every open epic is waiting by design while epic mode is on,
	// so it is not said to be blocked here (docs/designs/dashboard-design.md,
	// under "The Blocked list in groups").
	outside := outsideIdentities(standing.BlockedGroups)
	// A report not yet handled is not blocked work, in epic mode or out of it:
	// it is in the list of reports not yet handled, never said here.
	for identity := range listedIdentities(standing.ReportGroups) {
		outside[identity] = true
	}
	var mine, theirs, noStep []Attention
	for _, waiting := range standing.NeedsHuman {
		switch {
		case waiting.Kind == AttentionHeldWork && groupsRead && waiting.parkedStall() == nil:
			continue
		case waiting.NamesYouWithoutStep():
			// It offers him nothing he can do, so it is a fault in the
			// harness and blocked on that, never put to him.
			noStep = append(noStep, waiting)
		case outside[string(ProblemBlocked)+":"+attentionIdentity(waiting)]:
			continue
		case waiting.Mover.IsOperator(), waiting.Ownership.NeedsHand():
			mine = append(mine, waiting)
		default:
			theirs = append(theirs, waiting)
		}
	}
	// A decision of his — a document, a proposed change, a concern — is a line
	// of its own with its account under it, never folded into a count: he
	// decides each one from what it says. A document he has to put in place is a
	// line of its own too, because the line has to say where it goes.
	var grouped []Attention
	for _, waiting := range mine {
		if document := waiting.DocumentApproval; document != nil && document.Placement != nil {
			decisions.Entries = append(decisions.Entries, placementEntry(waiting, *document, now, names))
			continue
		}
		account, ok := waiting.Account()
		if !ok {
			grouped = append(grouped, waiting)
			continue
		}
		decisions.Entries = append(decisions.Entries, decisionEntry(waiting, account, now))
	}
	decisions.Entries = append(decisions.Entries, groupAttention(grouped, now, names, true)...)
	blocked.Entries = append(blocked.Entries, groupAttention(theirs, now, names, false)...)
	if len(noStep) > 0 {
		says := "1 thing names you but offers no step you can take"
		if len(noStep) > 1 {
			says = fmt.Sprintf("%d things name you but offer no step you can take", len(noStep))
		}
		entry := SummaryEntry{
			Says:      says,
			WaitingOn: "a fault in the harness",
			Next:      "the harness has to be fixed",
			Count:     len(noStep),
		}
		for _, waiting := range noStep {
			entry.Detail = append(entry.Detail, waiting.CitedWhat())
		}
		blocked.Entries = append(blocked.Entries, entry)
	}
	if groupsRead {
		for _, group := range standing.NotStartableGroups {
			if group.Kind == backlog.HeldOutsideEpics {
				// Epic mode keeping work out while nothing in the named epics is
				// ready waits on nobody, and is not blocked (settleNotStarted).
				continue
			}
			entry := SummaryEntry{
				Says:      group.counted(),
				WaitingOn: waitingOn(group.Mover),
				Next:      group.Next,
				Count:     group.Count,
			}
			for _, item := range group.Items {
				entry.Detail = append(entry.Detail, names.name(item.WorkItemID, item.Title))
			}
			if group.Mover.IsOperator() {
				decisions.Entries = append(decisions.Entries, entry)
				continue
			}
			blocked.Entries = append(blocked.Entries, entry)
		}
	}
	keptMine, keptTheirs := keptWaiting(standing, now)
	decisions.Entries = append(decisions.Entries, keptMine...)
	blocked.Entries = append(blocked.Entries, keptTheirs...)
	sortEntries(blocked.Entries)
	sortEntries(decisions.Entries)

	blocked.Says = "nothing"
	if len(blocked.Entries) > 0 {
		blocked.Says = count(len(blocked.Entries), "thing") + " waiting on somebody other than you"
	}
	decisions.Says = "nothing"
	if len(decisions.Entries) > 0 {
		decisions.Says = count(len(decisions.Entries), "thing") + " only you can do"
	}
	for _, answer := range []*SummaryAnswer{&blocked, &decisions} {
		if standing.NeedsHumanProblem != "" {
			answer.Detail = append(answer.Detail, standing.NeedsHumanProblem)
		}
		if standing.NotStartableProblem != "" {
			answer.Detail = append(answer.Detail, standing.NotStartableProblem)
		}
		if len(answer.Detail) > 0 {
			answer.Says += "; not everything could be read"
		}
	}
	return blocked, decisions
}

// summarizeStartsStopped is the condition that refuses every new run start as
// the line the summary opens with, worded from the standing's own reading of
// it, and nil where nothing refuses every start or the standing could not be
// read. Who can clear it is the ownership registry's answer the standing
// carries, said as every other line in the summary says whose move it is.
func summarizeStartsStopped(in SummaryInputs, now time.Time) *SummaryEntry {
	if in.Standing == nil || in.StandingProblem != "" || in.Standing.StartsStopped == nil {
		return nil
	}
	stop := in.Standing.StartsStopped
	stall := stop.Stall
	cause := strings.TrimSpace(strings.TrimPrefix(stall.Says, "runs cannot start: "))
	if cause == "" {
		cause = "the harness gave no cause"
	}
	if len(cause) > 1 && cause[0] >= 'A' && cause[0] <= 'Z' && cause[1] >= 'a' && cause[1] <= 'z' {
		cause = strings.ToLower(cause[:1]) + cause[1:]
	}
	entry := &SummaryEntry{
		Says:      "No new run can start: " + cause,
		WaitingOn: waitingOn(stop.Ownership.Owner),
		Next:      stallNext(stall),
		Count:     1,
		Latest:    stall.Since,
		Detail:    []string{"stop reason " + string(stall.Reason)},
	}
	if !stall.Since.IsZero() {
		entry.LatestSays = "since " + summaryMoment(stall.Since, now)
	}
	if because := stop.Ownership.ReasonSays(); because != "" {
		entry.WaitingOn += ", because it is " + because
	}
	if remedy := stop.Ownership.Remedy; remedy != "" && remedy != entry.Next {
		entry.Detail = append(entry.Detail, "what clears it: "+remedy)
	}
	if capability := stop.Ownership.Capability; capability != "" {
		entry.Detail = append(entry.Detail, "needs "+capability)
	}
	return entry
}

// withStartsStopped lists a stop of every new run start among the owner's
// decisions where only he can clear it, unless the attention line already put
// it there in its own right: the operator's hold on everything and a provider
// login only he can renew are each on that line as themselves, and the same
// thing said twice in one answer is one more line to read past.
func withStartsStopped(decisions SummaryAnswer, stop SummaryEntry, standing *Standing) SummaryAnswer {
	if decisions.Unread || standing == nil || standing.StartsStopped == nil || !standing.StartsStopped.Ownership.Owner.IsOperator() {
		return decisions
	}
	for _, waiting := range standing.NeedsHuman {
		if !waiting.Mover.IsOperator() {
			continue
		}
		switch {
		case waiting.Kind == AttentionHold && standing.StartsStopped.Stall.Reason == ReasonOperatorHold,
			waiting.Kind == AttentionOutage && standing.StartsStopped.Stall.Reason == ReasonProviderAway:
			return decisions
		}
	}
	decisions.Entries = append([]SummaryEntry{stop}, decisions.Entries...)
	decisions.Says = count(len(decisions.Entries), "thing") + " only you can do"
	return decisions
}

// groupAttention folds the entries that are the same thing — one kind, one
// mover, one next step — into one line with how many there are and the newest
// of them, and keeps each entry's own sentence as the line's detail, since that
// sentence names runs and records the line does not.
//
// A step only the owner can take (own) is folded more narrowly: only with one
// that asks the same act, for the same reason, on the same item. The kind, the
// mover, and the registry's remedy are the same for every finding that needs
// his hand ("do what the finding asks"), so folding on those alone put an epic
// add he owed under his own hold on one line with a credential step on another
// item, said in the credential's reason. Each such line names its item and, as
// its next step, the act its record asks for (ownStepAct).
func groupAttention(entries []Attention, now time.Time, names summaryNames, own bool) []SummaryEntry {
	type key struct {
		label  string
		mover  Mover
		next   string
		reason string
		item   string
	}
	grouped := map[key]*SummaryEntry{}
	subjects := map[key]string{}
	var order []key
	for _, waiting := range entries {
		next := waiting.Ownership.Remedy
		k := key{label: waiting.Label(), mover: waiting.Mover}
		if own {
			if act := ownStepAct(waiting); act != "" {
				next = act
			} else {
				// Nothing on the record says the act in words of its own, so the
				// entry's own sentence tells two of them apart.
				k.item = waiting.What()
			}
			k.reason = string(waiting.Ownership.Reason) + "\x00" + waiting.Ownership.ReasonDetail
			k.item = ownStepItem(waiting) + "\x00" + k.item
		}
		k.next = next
		entry, seen := grouped[k]
		if !seen {
			entry = &SummaryEntry{WaitingOn: waitingOn(waiting.Mover), Next: next}
			if waiting.Ownership.NeedsHand() {
				entry.WaitingOn = "you, to carry out " + waiting.Mover.Possessive() + " decision"
			}
			if because := waiting.Ownership.ReasonSays(); because != "" {
				entry.WaitingOn += ", because it is " + because
			}
			grouped[k] = entry
			order = append(order, k)
			if own && waiting.OperatorAction != nil && waiting.OperatorAction.ReportID != "" {
				subjects[k] = "report " + waiting.OperatorAction.ReportID
			}
		}
		entry.Count++
		if since := waiting.Since(); since.After(entry.Latest) {
			entry.Latest = since
		}
		if entry.Count == 1 {
			entry.WorkItemID = waiting.WorkItemID
		} else if entry.WorkItemID != waiting.WorkItemID {
			entry.WorkItemID = ""
		}
		detail := waiting.CitedWhat() + " — " + waiting.CitedWhose()
		if waiting.ID != "" {
			detail = waiting.ID + ": " + detail
		}
		if hand := waiting.CitedHand(); hand != "" {
			detail += " — " + hand
		}
		if capability := waiting.Ownership.Capability; capability != "" {
			detail += " (needs " + capability + ")"
		}
		entry.Detail = append(entry.Detail, detail)
	}
	lines := make([]SummaryEntry, 0, len(order))
	for _, k := range order {
		entry := grouped[k]
		says := capitalized(k.label)
		switch {
		case own && entry.WorkItemID == "" && subjects[k] != "" && entry.Count > 1:
			says += ", " + count(entry.Count, "time") + ", on " + subjects[k]
		case own && entry.WorkItemID == "" && subjects[k] != "":
			says += ": " + subjects[k]
		case entry.Count > 1 && entry.WorkItemID != "":
			says += ", " + count(entry.Count, "time") + ", on " + names.name(entry.WorkItemID, "")
		case entry.Count > 1:
			says += ", " + count(entry.Count, "time")
		case entry.WorkItemID != "":
			says += ": " + names.name(entry.WorkItemID, "")
		}
		entry.Says = says
		entry.LatestSays = summaryMoment(entry.Latest, now)
		lines = append(lines, *entry)
	}
	return lines
}

// ownStepItem is what a step only the owner can take is about, for telling two
// such steps apart: its work item, and the record's own identifier where it
// names no item.
func ownStepItem(waiting Attention) string {
	if waiting.WorkItemID != "" {
		return waiting.WorkItemID
	}
	return waiting.ID
}

// ownStepAct is the act a step only the owner can take asks of him, in the
// words its record holds — a finding's handling or escalation, a program
// manager's entry, the step an item reserves for a person — and empty on a kind
// whose record says no act of its own beyond the registry's remedy.
func ownStepAct(waiting Attention) string {
	switch {
	case waiting.Kind == AttentionOperatorAction && waiting.OperatorAction != nil:
		return singleLine(waiting.OperatorAction.Asks(), maxRefusalBytes)
	case waiting.Kind == AttentionLaneHumanBlock && waiting.LaneHumanBlock != nil:
		return singleLine(waiting.LaneHumanBlock.Entry.What, maxRefusalBytes)
	case waiting.Kind == AttentionHumanGate && waiting.HumanGate != nil && waiting.HumanGate.Unreadable == "" && waiting.HumanGate.Gate != "":
		act := "record it with `" + GateRecordCommand(waiting.HumanGate.Gate, waiting.WorkItemID) + "`"
		if statement := singleLine(waiting.HumanGate.Statement, maxRefusalBytes); statement != "" {
			act = statement + "; then " + act
		}
		return act
	}
	return ""
}

// placementEntry is one finished document waiting for a person to put it in
// place, as the summary lists it: which document, where it goes, and how long it
// has waited, on the line itself, since the summary prints detail only when asked.
func placementEntry(waiting Attention, document DocumentApproval, now time.Time, names summaryNames) SummaryEntry {
	entry := groupAttention([]Attention{waiting}, now, names, true)[0]
	entry.Says = fmt.Sprintf("%s: %s, to go to %s in %s, waiting %s", capitalized(waiting.Label()), waiting.decisionSubject(),
		document.Placement.Path, document.Placement.Repository, spanSaid(document.Waited))
	entry.WaitingOn = "you, to put " + waiting.Mover.Possessive() + " finished document in place"
	return entry
}

// decisionEntry is one decision of the owner's as the summary lists it: what
// it is about, since when, the next step and whose it is, and the account.
func decisionEntry(waiting Attention, account DecisionAccount, now time.Time) SummaryEntry {
	entry := SummaryEntry{
		Says:       capitalized(waiting.Label()) + ": " + waiting.decisionSubject(),
		WorkItemID: waiting.WorkItemID,
		WaitingOn:  waitingOn(waiting.Mover),
		Next:       waiting.Ownership.Remedy,
		Count:      1,
		Latest:     waiting.Since(),
		Account:    &account,
		Decision:   waiting.decisionKey(),
	}
	if waiting.Ownership.NeedsHand() {
		entry.WaitingOn = "you, to carry out " + waiting.Mover.Possessive() + " decision"
	}
	if because := waiting.Ownership.ReasonSays(); because != "" {
		entry.WaitingOn += ", because it is " + because
	}
	entry.LatestSays = summaryMoment(entry.Latest, now)
	detail := waiting.CitedWhat() + " — " + waiting.CitedWhose()
	if waiting.ID != "" {
		detail = waiting.ID + ": " + detail
	}
	entry.Detail = []string{detail}
	return entry
}

// waitingOn is who an entry waits on, as the summary says it to the operator:
// "you" where it is his, and the mover the fourth line names otherwise.
func waitingOn(mover Mover) string {
	if mover.IsOperator() {
		return "you"
	}
	return strings.TrimPrefix(mover.WaitingOn(), "Waiting on ")
}

// capitalized opens a line with a capital letter.
func capitalized(text string) string {
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

// summarizeCost is what the period cost, by the spend reading's own figures:
// today's line of the month for today, and the week's window for the week.
func summarizeCost(in SummaryInputs, period SummaryPeriod, now time.Time) SummaryAnswer {
	const heading = "Cost"
	problem := in.SpendProblem
	if problem == "" && in.Spend != nil {
		problem = in.Spend.Problem
	}
	if in.Spend == nil || problem != "" {
		return unreadAnswer(heading, problem)
	}
	spend := in.Spend
	var (
		cost     float64
		tokens   runstate.TokenUsage
		calls    int
		kinds    []KindSpend
		costText string
		floor    = spend.Floor
	)
	if period == SummaryWeek {
		found := false
		for _, window := range spend.Windows {
			if !window.Rolling && window.Days == 7 {
				cost, tokens, calls, kinds, costText, floor, found = window.CostUSD, window.Tokens, window.Invocations, window.Kinds, window.CostText, window.Floor, true
			}
		}
		if !found {
			return unreadAnswer(heading, "the spend carries no window of 7 days")
		}
	} else {
		// Today's line of the month. A day no priced record reaches carries no
		// figures, and as far as the records go nothing was spent on it.
		today := firstLocalDay(now, 1)
		for _, day := range spend.Days {
			if day.Day == today && day.Reached {
				cost, tokens, calls, kinds, costText = day.CostUSD, day.Tokens, day.Invocations, day.Kinds, day.CostText
			}
		}
	}
	says := fmt.Sprintf("$%.2f", cost)
	if tokens.NoCost > 0 {
		says += fmt.Sprintf(" reported, and %s whose cost the provider did not report", count(tokens.NoCost, "call"))
	}
	says += " across " + count(calls, "provider call")
	if floor {
		says = "at least " + says + ", because " + spendShortfall(spend) + " could not be read in full"
	}
	answer := SummaryAnswer{Heading: heading, Says: says, Entries: []SummaryEntry{}}
	if floor {
		// Which records, by identifier, is kept behind the line, as every run
		// the summary counts is.
		answer.Detail = append(answer.Detail, spend.NotRead...)
	}
	for _, kind := range kinds {
		text := kind.CostText
		if text == "" {
			text = fmt.Sprintf("$%.2f", kind.CostUSD)
		}
		answer.Detail = append(answer.Detail, fmt.Sprintf("%s: %s over %s", kind.Kind, text, count(kind.Invocations, "call")))
	}
	if costText != "" && tokens.NoCost > 0 {
		answer.Detail = append(answer.Detail, "as priced: "+costText)
	}
	return answer
}

// spendShortfall says what kinds of record a floor on the cost is for, and
// how many of each, in words the summary line can carry.
func spendShortfall(spend *Spend) string {
	var parts []string
	if spend.IncompleteLogs > 0 {
		parts = append(parts, count(spend.IncompleteLogs, "event log"))
	}
	if spend.Unpriced > 0 {
		parts = append(parts, count(spend.Unpriced, "exchange record"))
	}
	if len(parts) == 0 {
		return "some records"
	}
	return strings.Join(parts, " and ")
}

// Render is the summary as `yoyo status` opens with it: a stop of every new
// run start where one stands, then a heading, then each answer with its lines
// under it. With detail, each line is followed by what it keeps behind it. It
// is deterministic, so the same summary always prints the same text.
func (s OwnerSummary) Render(detail bool) string {
	var rendered strings.Builder
	if s.StartsStopped != nil {
		rendered.WriteString(s.StartsStopped.Line + "\n")
		if detail {
			for _, line := range s.StartsStopped.Detail {
				fmt.Fprintf(&rendered, "  detail: %s\n", line)
			}
		}
	}
	fmt.Fprintf(&rendered, "Summary, %s (read at %s):\n", s.SinceSays, summaryMoment(s.ObservedAt, s.ObservedAt))
	for _, answer := range s.answers() {
		fmt.Fprintf(&rendered, "  %s: %s\n", answer.Heading, answer.Says)
		if detail {
			for _, line := range answer.Detail {
				fmt.Fprintf(&rendered, "      detail: %s\n", line)
			}
		}
		listed := 0
		for _, entry := range answer.Entries {
			if listed == maxListed {
				fmt.Fprintf(&rendered, "    - and %d more\n", len(answer.Entries)-listed)
				break
			}
			listed++
			rendered.WriteString("    - " + entry.Line + "\n")
			if entry.Account != nil {
				for _, line := range entry.Account.Lines() {
					rendered.WriteString("      " + line + "\n")
				}
			}
			if detail {
				for _, line := range entry.Detail {
					fmt.Fprintf(&rendered, "      detail: %s\n", line)
				}
			}
		}
	}
	return rendered.String()
}

// line is one entry as the summary prints it.
func (e SummaryEntry) line() string {
	line := e.Says
	if e.LatestSays != "" {
		if e.Count > 1 {
			line += " (latest " + e.LatestSays + ")"
		} else {
			line += " (" + e.LatestSays + ")"
		}
	}
	if e.Next != "" {
		line += " — next: " + e.Next
	}
	if e.WaitingOn != "" {
		line += "; waiting on " + e.WaitingOn
	}
	return line
}
