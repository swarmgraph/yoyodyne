package readmodel

// The four lines, as they are printed.
//
// This is the one place the ratified format is written down. It is here rather
// than in the CLI because the format is the contract: the same four lines are
// printed in a terminal and said in a channel, and two renderings of one
// standing is exactly the disagreement an operator would then have to
// adjudicate.
//
// Three rules hold every line, and each of them exists because its opposite
// happened. Every line is always printed, so silence never has to be
// interpreted. A line with nothing in it says "nothing" in words, because a
// blank reads as a bug in the printing rather than as an empty state. A line
// whose source could not be read says so instead of saying "nothing", because a
// confident emptiness assembled from a file nobody could open is the worst
// answer this could give.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/developerslot"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxListed bounds how many entries one line names before it counts the rest.
// The counts stay exact either way: what a status owes a reader is what is
// happening, not an export of the queue.
const maxListed = 10

// partialRead opens the line a count carries when its source answered in part.
// It is a constant because two things read it: the renderers that write it, and
// the brief rendering that keeps it while dropping every other indented line.
const partialRead = "  not fully read: "

// tally opens a line that counts part of a line rather than naming one entry of
// it: the not-startable line's ready work waiting for a slot, its groups by what
// they wait on, and whether any of it is the operator's. The brief rendering
// keeps these with the head, because a count by who moves it is exactly what the
// hourly message has to carry and what one figure over all of it hid.
const tally = "  - "

// Render is the four lines. It is deterministic, so the same standing always
// prints the same text, and it always returns exactly four labelled lines with
// whatever they carry indented under them.
//
// One thing can come above them, and only one: the harness being paused on the
// provider, or, where it is not, new work held back because as many pull
// requests as the limit allows are waiting for a person to merge. It is a
// banner rather than a fifth line — the four are unchanged and are still all
// printed every time — and it is there because the operator asked that the
// cause be the first words of any message that reaches him when the system is
// paused on a window, and a line that starts nothing new for want of a merge
// must not read as an unexplained stall either. Nothing else is ever put above
// them: a state that will not render into the four is a bug in the state.
func (s Standing) Render() string {
	return s.RenderBanner() + s.RenderLines()
}

// RenderBanner is the banner alone, with its line ending, and empty where
// nothing is said there (Standing.Paused). It is for `yoyo
// status`, which opens with the owner summary: the banner goes above the
// summary there, so the pause is still the first words, and the four lines
// follow the summary without it.
func (s Standing) RenderBanner() string {
	if s.Paused == "" {
		return ""
	}
	return s.Titles.Cite(s.Paused) + "\n"
}

// RenderLines is the four lines without the banner, for the one caller that has
// already said what the banner says: the channel's own message about the
// provider's usage window, which opens with that sentence and then shows where
// the harness stands underneath it. Saying it twice in one message is repetition
// rather than emphasis, and every other caller wants Render.
func (s Standing) RenderLines() string {
	return s.RenderLinesWithQuestions(nil)
}

// RenderLinesWithQuestions is RenderLines with questions about intake messages
// that a query reserved for the operator (questions: person) counted on the
// needs-a-human line and listed under "Yours to decide", after his other
// entries. It is for `yoyo status` at his own terminal where Slack is not in
// use, which is the second of the two ways section 7 of the scheduled message
// intake design lets a question's source link and the AI reader's line reach
// him; the first is the direct message (internal/slack/intakequestion.go).
//
// Each question is one entry the caller has already rendered, in the shape
// renderWaiting gives an entry. The standing never holds them, so nothing that
// reads a standing — a channel message, a role's briefing, the dashboard —
// can carry them, and they are printed exactly as given: they never pass
// through Cite, which would put a work item's state inside a link a sender
// chose. With no question this is RenderLines, character for character.
func (s Standing) RenderLinesWithQuestions(questions []string) string {
	var rendered strings.Builder
	rendered.WriteString(s.renderRunning())
	rendered.WriteString(s.renderLeftProcesses())
	rendered.WriteString(s.renderPaused())
	rendered.WriteString(s.renderClaimedNoRun())
	rendered.WriteString(s.renderWaitingForTeamMerge())
	rendered.WriteString(s.renderBatchPullRequest())
	rendered.WriteString(s.renderRecordsNotShared())
	rendered.WriteString(s.renderTeamBranchUpdates())
	rendered.WriteString(s.renderWorking())
	rendered.WriteString(s.renderNotStartable())
	head, rest := s.needsHumanParts(len(questions))
	rendered.WriteString(head)
	if len(questions) == 0 {
		rendered.WriteString(rest)
		return s.Titles.Cite(rendered.String())
	}
	return s.Titles.Cite(rendered.String()) + indent(strings.Join(questions, "")) + s.Titles.Cite(rest)
}

// RenderBrief is the same four lines with the queues counted and not listed, and
// it is what a message nobody asked for carries.
//
// It exists because pushing and answering are different acts. A person at a
// terminal typed `yoyo status`, and what they want is every run with its phase,
// its age and what it has spent — the whole point of having asked. A message
// that arrives on its own hour after hour is read by somebody who did not ask
// anything, and the operator's standard for those is an exec's: brief, and about
// what needs a decision. Under it an enumerated queue is a screen of detail
// nobody requested, repeated every hour, in front of the one sentence that says
// the line has stopped.
//
// It is not a second rendering of the standing. The labels, the words, the
// counts and the stated absences are the ones above and come from the same
// derivation; what it drops is the entries under a line and nothing else, so the
// two can differ in how much they say and never in what they say. The banner is
// carried for the reason Render carries it: the operator asked that a pause name
// its cause in the first words of any message that reaches him.
func (s Standing) RenderBrief() string {
	if s.Paused == "" {
		return s.RenderBriefLines()
	}
	return s.Titles.Cite(s.Paused) + "\n" + s.RenderBriefLines()
}

// RenderBriefLines is the brief four lines without the banner, for the caller
// that has already said what the banner says. It stands to RenderBrief exactly as
// RenderLines stands to Render, and for the same one caller: the channel's
// message about the provider's usage window opens with that sentence.
func (s Standing) RenderBriefLines() string {
	var rendered strings.Builder
	rendered.WriteString(brief(s.renderRunning()))
	if paused := s.renderPaused(); paused != "" {
		rendered.WriteString(brief(paused))
	}
	rendered.WriteString(brief(s.renderWorking()))
	rendered.WriteString(brief(s.renderNotStartable()))
	rendered.WriteString(brief(s.renderNeedsHuman()))
	return s.Titles.Cite(rendered.String())
}

// brief is one rendered line with the entries under it dropped. It reads the
// full rendering rather than re-deriving a short one, which is what makes the
// two renderings incapable of disagreeing: the line a reader sees here is
// character for character the line the terminal prints, and what is removed is
// only what was indented under it.
//
// The trailing colon goes with them. "Running (2 developer runs):" promises a
// list that is not there, and a promise a message does not keep reads as
// something having been lost rather than as something having been left out.
//
// A line that is not indented is a head of its own and survives with the first:
// the fourth line prints one for each mover other than the operator, and the
// head is what says how much waits on each.
//
// One indented line survives, and it is the one that is not an entry: a count
// assembled from a source that could not be fully read says so under itself, and
// a brief rendering that dropped the caveat and kept the number would be the
// confident emptiness this format exists to refuse.
func brief(rendered string) string {
	lines := strings.SplitAfter(rendered, "\n")
	head, rest := lines[0], lines[1:]
	kept := strings.TrimSuffix(strings.TrimSuffix(head, "\n"), ":") + "\n"
	for _, line := range rest {
		switch {
		case strings.HasPrefix(line, partialRead), strings.HasPrefix(line, tally):
			kept += line
		case line != "" && !strings.HasPrefix(line, "  "):
			// A second head under the first — the fourth line's head for each
			// mover other than the operator — is a count rather than an entry,
			// and is kept as the first head is.
			kept += strings.TrimSuffix(strings.TrimSuffix(line, "\n"), ":") + "\n"
		}
	}
	return kept
}

func (s Standing) renderRunning() string {
	if s.RunningProblem != "" {
		return unreadable("Running", s.RunningProblem)
	}
	var rendered strings.Builder
	// A dispatch waiting out the tracker before it claims anything holds a slot
	// with no run record, so it is said in the head of the line as well as under
	// it: the brief rendering the channel carries keeps only the head, and a slot
	// held for two hours by a line that read "nothing" is the hang this is here to
	// tell apart from a wait.
	waiting := ""
	if len(s.Dispatching) > 0 {
		waiting = dispatches(len(s.Dispatching)) + " waiting out a tracker failure before claiming anything"
	}
	// A slot the scheduler left empty while ready work waits is said in the head
	// as well, for the reason a dispatch's wait is: the brief rendering keeps
	// only the head, and this is a problem rather than a state.
	if s.EmptySlots != nil {
		empty := s.EmptySlots.SlotsSaid() + " empty while ready work waits"
		if waiting == "" {
			waiting = empty
		} else {
			waiting += ", and " + empty
		}
	}
	developers, publications := s.developerRuns()
	// The runs listed under the head are the ones a live process is working on;
	// a run in flight that waits on something is listed on the waiting line
	// instead (renderPaused), so the two never name the same run. The head's
	// figure still counts the developer slots as the scheduler does.
	developers, publications = beingWorkedOn(developers), beingWorkedOn(publications)
	underWay := s.UnderWayWithNoDeveloper()
	switch {
	case underWay != "":
		if waiting != "" {
			underWay += "; " + waiting
		}
		if len(developers) > 0 || waiting != "" || s.FreeSlots != nil || s.EmptySlotsForEpics != nil {
			underWay += ":"
		}
		fmt.Fprintf(&rendered, "Running: %s\n", underWay)
	case len(s.Running) == 0 && waiting == "":
		if queued := queuedApartSays(s.MergeQueues); queued != "" {
			fmt.Fprintf(&rendered, "Running: nothing; %s\n", queued)
		} else {
			rendered.WriteString("Running: nothing\n")
		}
	case len(s.Running) == 0:
		fmt.Fprintf(&rendered, "Running: no run yet, and %s:\n", waiting)
	case waiting == "":
		fmt.Fprintf(&rendered, "Running (%s%s):\n", s.RunningFigure(), withNoProcess(s.Running))
	default:
		fmt.Fprintf(&rendered, "Running (%s%s, and %s):\n", s.RunningFigure(), withNoProcess(s.Running), waiting)
	}
	if len(developers) > 0 {
		listed, further := bound(len(developers))
		for _, run := range developers[:listed] {
			fmt.Fprintf(&rendered, "  %s — %s%s, %s elapsed, %s%s\n",
				s.named(run.WorkItemID, ""), phaseOf(run), atEffort(run.Model, run.Effort, run.EffortDescription), age(run.Elapsed), spendOf(run), slotOf(run, s.SlotsPrefer()))
			if run.Subagents != "" {
				fmt.Fprintf(&rendered, "    %s\n", run.Subagents)
			}
			if run.Environments != "" {
				fmt.Fprintf(&rendered, "    %s\n", run.Environments)
			}
			if run.ProcessStop != "" {
				fmt.Fprintf(&rendered, "    %s\n", run.ProcessStop)
			}
		}
		rendered.WriteString(remainder(further, "developer run"))
	}
	listed, further := bound(len(s.Dispatching))
	for _, wait := range s.Dispatching[:listed] {
		fmt.Fprintf(&rendered, "  %s\n", wait.Says())
	}
	if further > 0 {
		fmt.Fprintf(&rendered, "  and %s not named here\n", dispatches(further))
	}
	if s.DispatchingProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.DispatchingProblem)
	}
	rendered.WriteString(s.renderEmptySlots())
	rendered.WriteString(s.renderEmptySlotsForEpics())
	rendered.WriteString(s.renderFreeSlots())
	// The slots with nothing in them, each with what it prefers, said under the
	// runs where some slot prefers a label. A free slot that prefers a label is
	// the one fact about capacity a reader cannot infer from the runs: it says
	// what the next pull will look for first. Nothing is said where no slot
	// prefers anything, so the line reads as it always did.
	if s.SlotsPrefer() {
		for _, slot := range s.DeveloperSlots {
			if slot.Free() {
				fmt.Fprintf(&rendered, "  %s\n", slot.Says)
			}
		}
	}
	if len(publications) > 0 {
		// Document publications are said on a head of their own under the line:
		// no developer works on one and none holds a developer slot, so listing
		// them among the developer runs is what made the line count more
		// developers than there are slots. The head is not indented, so the brief
		// rendering keeps its count.
		fmt.Fprintf(&rendered, "Publishing documents (%s, holding no developer slot):\n", count(len(publications), "document publication"))
		listed, further = bound(len(publications))
		for _, run := range publications[:listed] {
			fmt.Fprintf(&rendered, "  %s — %s, %s elapsed, %s, run %s\n", run.Publishes, phaseOf(run), age(run.Elapsed), spendOf(run), run.RunID)
		}
		rendered.WriteString(remainder(further, "document publication"))
	}
	return rendered.String()
}

// renderLeftProcesses names, under its run, every process a run left running,
// and says nothing where there is none.
func (s Standing) renderLeftProcesses() string {
	if len(s.LeftProcesses) == 0 && s.LeftProcessesProblem == "" {
		return ""
	}
	var rendered strings.Builder
	if s.LeftProcessesProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.LeftProcessesProblem)
	}
	if len(s.LeftProcesses) == 0 {
		return rendered.String()
	}
	fmt.Fprintf(&rendered, "Left running by runs (%s):\n", processes(len(s.LeftProcesses)))
	listed, further := bound(len(s.LeftProcesses))
	for _, process := range s.LeftProcesses[:listed] {
		fmt.Fprintf(&rendered, "  %s, run %s: %s\n", s.named(process.WorkItemID, ""), process.RunID, process.Says)
	}
	if further > 0 {
		fmt.Fprintf(&rendered, "  and %s not named here\n", processes(further))
	}
	return rendered.String()
}

// processes counts processes, whose plural count would misspell.
func processes(number int) string {
	if number == 1 {
		return "1 process"
	}
	return fmt.Sprintf("%d processes", number)
}

// named is one work item as a list the harness builds names it: with its
// priority, labels, and title as this reading of the tracker holds them
// (WorkItemTitles.Name). A standing read with no tracker at all names it as
// the line always did: by the title the caller passes, where it has one, and
// otherwise by its id.
func (s Standing) named(id, recorded string) string {
	if s.Titles == nil {
		if recorded = strings.TrimSpace(recorded); recorded != "" {
			return recorded + " (" + id + ")"
		}
		return id
	}
	return s.Titles.Name(id)
}

// withNoProcess is how many of the runs in flight have no process behind them,
// said in the head of the line because the head is what the channel carries: a
// run holding a slot with nothing working on it is the one entry a reader of the
// brief rendering must not be left to think is running. It also says how many
// hold no developer slot because their worker's process is gone, so the head
// counts the slots the way the scheduler does. It is empty where every run has
// a process and a slot.
func withNoProcess(running []RunningRun) string {
	missing := 0
	for _, run := range running {
		if run.NoProcess != "" {
			missing++
		}
	}
	slotless := 0
	for _, run := range running {
		if run.HoldsNoSlot != "" {
			slotless++
		}
	}
	said := ""
	if missing > 0 {
		said = fmt.Sprintf(", %d with no process behind it", missing)
	}
	if slotless > 0 {
		said += fmt.Sprintf(", %d holding no developer slot", slotless)
	}
	return said
}

// developerRuns splits the runs in flight into the developer runs and the
// document publications, each in the order the standing holds them.
func (s Standing) developerRuns() (developers, publications []RunningRun) {
	for _, run := range s.Running {
		if run.DocumentPublication {
			publications = append(publications, run)
			continue
		}
		developers = append(developers, run)
	}
	return developers, publications
}

// RunningFigure is the running line's figure: the developers working out of
// the configured developer slots, what they are doing, and the document
// publications beside them — "3 of 3 developer slots taken: 2 developing, 1 in
// its checks; 1 document publication". It is read off the slots where the
// configuration names any, so it can never count more developers than there
// are slots: a developer run in flight beyond them is said apart, and a
// document publication, which holds no slot and has no developer, is counted
// on its own. Where no slots are configured it counts the developer runs.
func (s Standing) RunningFigure() string {
	developers, publications := s.developerRuns()
	var said string
	var working []RunningRun
	beyond := 0
	if len(s.DeveloperSlots) > 0 {
		taken := 0
		for _, slot := range s.DeveloperSlots {
			if !slot.Free() {
				taken++
			}
		}
		if taken == 0 {
			said = fmt.Sprintf("none of %d developer slots taken", len(s.DeveloperSlots))
		} else {
			said = fmt.Sprintf("%d of %d developer slots taken", taken, len(s.DeveloperSlots))
		}
		for _, run := range developers {
			switch {
			case run.Slot != 0:
				working = append(working, run)
			case run.HoldsNoSlot == "":
				beyond++
			}
		}
	} else {
		said = count(len(developers), "developer run")
		for _, run := range developers {
			if run.HoldsNoSlot == "" {
				working = append(working, run)
			}
		}
	}
	if doing := doingOf(working); doing != "" {
		said += ": " + doing
	}
	if beyond > 0 {
		said += fmt.Sprintf("; %s in flight beyond the configured slots", count(beyond, "developer run"))
	}
	if len(publications) > 0 {
		said += "; " + count(len(publications), "document publication")
	}
	if queued := queuedApartSays(s.MergeQueues); queued != "" {
		said += "; " + queued
	}
	return said
}

// UnderWayWithNoDeveloper is what is under way while no developer slot is taken:
// "No developer is working right now; 2 pieces are at GitHub's checks and 1 is
// landing". A change GitHub has answered about and nothing has taken up is
// counted apart from those still at its checks. It is empty where a developer
// slot is taken, or where nothing is under way but approved changes waiting
// their turn in the merge queue, which queuedApartSays says.
func (s Standing) UnderWayWithNoDeveloper() string {
	var checks, answered, landing, waiting, elsewhere int
	for _, run := range s.Running {
		switch {
		case run.DocumentPublication:
		case run.Slot != 0 || run.HoldsNoSlot == "":
			return ""
		default:
			elsewhere++
		}
	}
	for _, run := range s.PausedRuns {
		switch {
		case run.CIDecided != "":
			answered++
		case run.WaitingForCI:
			checks++
		case run.WaitingForGitHub != "":
			landing++
		default:
			elsewhere++
		}
	}
	for _, queue := range s.MergeQueues {
		held := 0
		for _, entry := range queue.Entries[:min(queue.Open, len(queue.Entries))] {
			if entry.State != QueueEntryWaiting {
				held++
			}
		}
		landing += held
		waiting += queue.Open - held
	}
	var said []string
	for _, piece := range []struct {
		number int
		says   string
	}{
		{checks, "at GitHub's checks"},
		{answered, "answered by GitHub's checks and next for the harness to take up"},
		{landing, "landing"},
		{waiting, "approved and waiting in the merge queue"},
		{elsewhere, "waiting on something else"},
	} {
		if piece.number == 0 {
			continue
		}
		number := fmt.Sprint(piece.number)
		if len(said) == 0 {
			number = count(piece.number, "piece")
		}
		said = append(said, number+" "+isAre(piece.number)+" "+piece.says)
	}
	if len(said) == 0 || checks+answered+landing+elsewhere == 0 {
		return ""
	}
	last := said[len(said)-1]
	if len(said) > 1 {
		last = strings.Join(said[:len(said)-1], ", ") + " and " + last
	}
	return "No developer is working right now; " + last
}

// queuedApartSays is how many approved changes wait in the merge queues, said
// beside the runs being worked on: a run whose change was admitted has ended
// and holds no developer slot (runstate.State.HoldsDeveloperSlot), so the
// slots counted taken never include one, and a reader who sees every slot
// taken can tell that apart from the queue filling up. It is empty where no
// queue holds a waiting change.
func queuedApartSays(queues []MergeQueueStanding) string {
	waiting := 0
	for _, queue := range queues {
		waiting += queue.Open
	}
	if waiting == 0 {
		return ""
	}
	return count(waiting, "approved change") + " waiting in the merge queue, holding no developer slot"
}

// doingOf is what the developer runs in the slots are doing, counted by stage
// in the order a run passes through them: "2 developing, 1 in its checks". A
// run asked to stop is counted as stopping, whatever its stage. A run with no
// process behind it is left out, because the head says those apart
// (withNoProcess). A run in a slot that nothing is taking up, or that waits on
// something (RunningRun.Waits), is counted as "held by a run that waits" rather
// than by its stage, so every slot the head counts taken is accounted for and
// none is said as a developer working who is not.
func doingOf(runs []RunningRun) string {
	const stopping, waiting Stage = "stopping", "waiting"
	words := []struct {
		stage        Stage
		one, several string
	}{
		{StageStarting, "starting", "starting"},
		{StageDeveloping, "developing", "developing"},
		{StageChecking, "in its checks", "in their checks"},
		{StageReviewing, "in review", "in review"},
		{StageIntegrating, "landing", "landing"},
		{StageUnknown, "at a step this build does not know", "at a step this build does not know"},
		{stopping, "being stopped", "being stopped"},
		{waiting, "held by a run that waits", "held by runs that wait"},
	}
	counts := map[Stage]int{}
	for _, run := range runs {
		switch {
		case run.NoProcess != "":
		case run.Unrecorded != "" || run.Waits():
			counts[waiting]++
		case run.Stopping != "":
			counts[stopping]++
		default:
			counts[run.Stage]++
		}
	}
	var said []string
	for _, word := range words {
		switch number := counts[word.stage]; number {
		case 0:
		case 1:
			said = append(said, "1 "+word.one)
		default:
			said = append(said, fmt.Sprintf("%d %s", number, word.several))
		}
	}
	return strings.Join(said, ", ")
}

// beingWorkedOn is the runs among runs that wait on nothing, in their order.
func beingWorkedOn(runs []RunningRun) []RunningRun {
	var working []RunningRun
	for _, run := range runs {
		if !run.Waits() {
			working = append(working, run)
		}
	}
	return working
}

// renderPaused is the waiting line: every run in flight that no live process
// is working on, each with what it waits on as the read model words it
// (Standing.WaitingRuns, runwaits.go), and nothing where there are none. The
// dashboard says the same words on the item's card. The runs holding no developer slot are counted in the
// head, because a run counted on the running line would be a slot said to be
// taken that the next pull fills.
func (s Standing) renderPaused() string {
	waitingRuns := s.WaitingRuns()
	if len(waitingRuns) == 0 {
		return ""
	}
	var rendered strings.Builder
	switch slotless := len(s.PausedRuns); {
	case slotless == len(waitingRuns):
		fmt.Fprintf(&rendered, "Waiting, not being worked on (%s, holding no developer slot):\n", count(len(waitingRuns), "run"))
	case slotless == 0:
		fmt.Fprintf(&rendered, "Waiting, not being worked on (%s):\n", count(len(waitingRuns), "run"))
	default:
		fmt.Fprintf(&rendered, "Waiting, not being worked on (%s, %d of them holding no developer slot):\n", count(len(waitingRuns), "run"), slotless)
	}
	listed, further := bound(len(waitingRuns))
	for _, run := range waitingRuns[:listed] {
		name := s.named(run.WorkItemID, "")
		if run.DocumentPublication && run.WorkItemID == "" {
			name = run.Publishes
		}
		fmt.Fprintf(&rendered, "  %s — %s\n", name, waitingSaid(run))
		if run.CIDecided != "" {
			// GitHub has answered and the run is still parked: nothing has
			// taken it up, which is a problem rather than the ordinary wait.
			fmt.Fprintf(&rendered, "    problem: GitHub has decided (%s), and nothing has taken the run up yet; it is due to be continued ahead of new work\n", run.CIDecided)
		}
		if run.ContinuationWaiting != "" {
			fmt.Fprintf(&rendered, "    %s\n", run.ContinuationWaiting)
		}
		if run.NotContinued != "" {
			fmt.Fprintf(&rendered, "    %s\n", run.NotContinued)
		}
		if run.Environments != "" {
			fmt.Fprintf(&rendered, "    %s\n", run.Environments)
		}
		if run.ProcessStop != "" {
			fmt.Fprintf(&rendered, "    %s\n", run.ProcessStop)
		}
	}
	rendered.WriteString(remainder(further, "run"))
	return rendered.String()
}

// waitingSaid is what a waiting run waits on: the read model's words, or, for
// a run listed with none, that the reason is not recorded rather than a guess.
func waitingSaid(run RunningRun) string {
	if run.Waiting != "" {
		return run.Waiting
	}
	if run.wait != nil {
		return run.wait.says(nil)
	}
	return "no process is working on it, and its record does not say what it waits on"
}

// SayWaitingForGitHub is the banner for the runs waiting at their merge step for
// GitHub to be reachable again, and nothing where there are none: the first such
// run as its record says it, its work item named by its title where the tracker
// gives one, and how many more there are.
func SayWaitingForGitHub(paused []RunningRun, titles *WorkItemTitles) string {
	var waiting []RunningRun
	for _, run := range paused {
		if run.WaitingForGitHub != "" {
			waiting = append(waiting, run)
		}
	}
	if len(waiting) == 0 {
		return ""
	}
	said := fmt.Sprintf("Waiting for GitHub: the approved change for %s is %s", titles.Name(waiting[0].WorkItemID), waiting[0].WaitingForGitHub)
	if more := len(waiting) - 1; more > 0 {
		said += fmt.Sprintf("; %s more %s waiting for it too", count(more, "run"), plural(more, "is", "are"))
	}
	return said + ". Nothing has been charged to the work, and the merge carries on by itself once GitHub answers."
}

// pausedAgo is how long a paused run has been waiting, said as an age, or that
// its record does not say where it carries no time.
func pausedAgo(now, since time.Time) string {
	if since.IsZero() {
		return "at a time its record does not say"
	}
	return age(now.Sub(since)) + " ago"
}

// dispatches counts dispatches, which count cannot: its plural is the noun with
// an s on it.
func dispatches(number int) string {
	if number == 1 {
		return "1 dispatch"
	}
	return fmt.Sprintf("%d dispatches", number)
}

// slotOf is which developer slot a run occupies, and what that slot prefers,
// said after the spend where some configured slot prefers a label. It is empty
// where none does — a project that configured no preference reads exactly as it
// did — and for a run in flight beyond the configured capacity, which no slot
// holds.
//
// A run moved to another slot when it was taken up again says so after it,
// whatever the slots prefer, so a move is never silent.
func slotOf(run RunningRun, preferring bool) string {
	moved := ""
	if run.SlotMoved != "" {
		moved = ", " + run.SlotMoved
	}
	if run.Slot == 0 || !preferring {
		return moved
	}
	slot := developerslot.Slot{Number: run.Slot, Preferred: run.SlotPrefers, Dedicated: run.SlotDedicated}
	if working := slot.Working(run.Labels); working != "" {
		return ", in " + slot.Says() + ", " + working + moved
	}
	return ", in " + slot.Says() + moved
}

func (s Standing) renderWorking() string {
	if s.WorkingProblem != "" && len(s.Working) == 0 {
		return unreadable("Working", s.WorkingProblem) + s.renderWaitingTurns()
	}
	var rendered strings.Builder
	if len(s.Working) == 0 {
		if len(s.Waiting) == 0 {
			rendered.WriteString("Working: nothing\n")
		} else {
			fmt.Fprintf(&rendered, "Working (%s waiting):\n", count(len(s.Waiting), "conversation turn"))
		}
	} else {
		waiting := ""
		if len(s.Waiting) > 0 {
			waiting = "; " + count(len(s.Waiting), "turn") + " waiting"
		}
		fmt.Fprintf(&rendered, "Working (%s%s):\n", count(len(s.Working), "conversation"), waiting)
		listed, further := bound(len(s.Working))
		for _, turn := range s.Working[:listed] {
			fmt.Fprintf(&rendered, "  %s — %s%s, a turn in flight for %s after %s\n",
				turn.Agent, turn.Role, atEffort(turn.Model, turn.Effort, turn.EffortDescription), age(turn.Elapsed), count(turn.Turns, "recorded turn"))
		}
		rendered.WriteString(remainder(further, "conversation"))
	}
	// A partial answer is said under the count rather than in place of it: the
	// conversations that did answer are still worth reporting, and a count nobody
	// was told was partial is a count somebody trusts.
	if s.WorkingProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.WorkingProblem)
	}
	return rendered.String() + s.renderWaitingTurns()
}

func (s Standing) renderWaitingTurns() string {
	var rendered strings.Builder
	if len(s.Waiting) > 0 {
		listed, further := bound(len(s.Waiting))
		for _, wait := range s.Waiting[:listed] {
			fmt.Fprintf(&rendered, "  %s — conversation %s, process %d: %s; this turn releases the conversation while it waits\n",
				wait.Agent, wait.ConversationID, wait.PID, wait.Reason)
		}
		rendered.WriteString(remainder(further, "waiting turn"))
	}
	if s.WaitingProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.WaitingProblem)
	}
	return rendered.String()
}

// renderNotStartable is the not-startable line: its head, then the ready work
// waiting only for a developer slot, which is counted apart and never in the
// head's figure, then the refused work counted by what it waits on with the next
// step and whose it is, then one sentence on whether any of it is the
// operator's, and then the items themselves.
func (s Standing) renderNotStartable() string {
	if s.NotStartableProblem != "" && len(s.NotStartable) == 0 && s.WaitingForSlot == nil && len(s.SchedulingWaits) == 0 {
		return unreadable("Not startable", s.NotStartableProblem) + s.renderDocumentWaits()
	}
	var rendered strings.Builder
	if len(s.NotStartable) == 0 {
		fmt.Fprintf(&rendered, "Not startable: nothing, of %s\n", count(s.Admitted, "admitted item"))
	} else {
		fmt.Fprintf(&rendered, "Not startable (%d of %s%s):\n",
			len(s.NotStartable), count(s.Admitted, "admitted item"), s.heldSplit())
	}
	if said := s.ListingProblem(); said != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, said)
	}
	if s.WaitingForSlot != nil {
		fmt.Fprintf(&rendered, "%s%s — %s\n", tally, s.WaitingForSlot.Says(), slotWaitNext)
	}
	rendered.WriteString(s.renderPlacedFirst())
	rendered.WriteString(s.renderDocumentWaits())
	for _, group := range s.NotStartableGroups {
		fmt.Fprintf(&rendered, "%s%s\n", tally, group.Says())
	}
	if s.NotStartableForOperator != "" && (len(s.NotStartable) > 0 || s.WaitingForSlot != nil) {
		fmt.Fprintf(&rendered, "%s%s\n", tally, s.NotStartableForOperator)
	}
	if len(s.NotStartable) > 0 {
		listed, further := bound(len(s.NotStartable))
		for _, refused := range s.NotStartable[:listed] {
			fmt.Fprintf(&rendered, "  %s — %s%s", s.named(refused.WorkItemID, ""), heldSince(refused.HeldSince, s.ObservedAt), refused.Reason)
			if refused.Asks != "" {
				rendered.WriteString(". " + refused.Asks)
			}
			rendered.WriteString("\n")
		}
		rendered.WriteString(remainder(further, "refused item"))
	}
	// Why the scheduler has not started ready work, a problem first.
	// An item placed first is said with its placement above, its reason beside it.
	waiting := slices.DeleteFunc(append(append([]WorkItemRef{}, s.SchedulingWaitProblems...), notProlonged(s.SchedulingWaits)...),
		func(item WorkItemRef) bool { return item.PlacedFirst != "" })
	listedWaits, furtherWaits := bound(len(waiting))
	for _, item := range waiting[:listedWaits] {
		fmt.Fprintf(&rendered, "  %s — not started: %s\n", s.named(item.WorkItemID, item.Title), item.WaitReason)
	}
	rendered.WriteString(remainder(furtherWaits, "item the scheduler has kept a reason for not starting"))
	if s.NotStartableProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.NotStartableProblem)
	}
	return rendered.String()
}

// renderPlacedFirst names each admitted item the Lead Product Manager placed
// first among work of its priority, in the queue's order, so the order a
// promise set is visible where the queue is read. It says nothing where no item
// is placed, which is most of the time. At most three items are placed in one
// priority, so the list is bounded without being cut.
//
// A placed item the scheduler has kept a reason for not starting carries that
// reason on the same line, so an item placed first that lower work was started
// ahead of says why wherever it is read, whether or not a slot stands empty. A
// refused item's reason is in its refusal, which says it already.
func (s Standing) renderPlacedFirst() string {
	why := make(map[string]string, len(s.SchedulingWaits))
	for _, item := range s.SchedulingWaits {
		why[item.WorkItemID] = item.WaitReason
	}
	var rendered strings.Builder
	for _, item := range s.AdmittedItems {
		if item.PlacedFirst == "" {
			continue
		}
		fmt.Fprintf(&rendered, "  %s — %s", s.named(item.WorkItemID, item.Title), item.PlacedFirst)
		if reason := why[item.WorkItemID]; reason != "" {
			fmt.Fprintf(&rendered, "; not started: %s", reason)
		}
		rendered.WriteString("\n")
	}
	return rendered.String()
}

// renderDocumentWaits is the confirmed documents waiting for a document landing
// to free, each with its owning role, said beside the ready work waiting for a
// developer slot because both are work the harness starts by itself as room
// frees, and after them the revisions held for the development manager.
func (s Standing) renderDocumentWaits() string {
	var rendered strings.Builder
	// One the named epics refused is said with their problems.
	waiting := slices.DeleteFunc(slices.Clone(s.DocumentsWaitingForSlot), func(wait DocumentSlotWait) bool { return wait.Outside != "" })
	listed, further := bound(len(waiting))
	for _, wait := range waiting[:listed] {
		fmt.Fprintf(&rendered, "%s%s — %s\n", tally, wait.Says(), wait.Next())
	}
	rendered.WriteString(remainder(further, "waiting document"))
	if s.DocumentsWaitingProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.DocumentsWaitingProblem)
	}
	listedHeld, furtherHeld := bound(len(s.DocumentsHeld))
	for _, held := range s.DocumentsHeld[:listedHeld] {
		fmt.Fprintf(&rendered, "%s%s — %s\n", tally, held.Says(), held.Next())
	}
	rendered.WriteString(remainder(furtherHeld, "held document"))
	if s.DocumentsHeldProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.DocumentsHeldProblem)
	}
	return rendered.String()
}

// renderNeedsHuman is the fourth line. It lists only what waits on the
// operator, because the operator is the one human the line is named for:
// under the operator's ruling of 2026-09-26 he moves only a change to the
// fundamental goals, and a line that listed sixty things as needing a human
// while three of them were his told him something false about the rest. What
// waits on a role, the harness, the forge, or nobody is printed under it, one
// headed line per mover in the movers' order, each head counting its entries,
// so every entry is still printed and none of them is said to need a person.
//
// Under the line come two heads. "Yours to decide" is what the operator owns,
// each entry with the reason from his closed list; its count is the line's.
// "A role's decision that needs your hand" is what a role owns and the harness
// cannot yet carry out for it, each entry naming the role that decided, what
// to type, and the item that ends the need. Those are counted as the harness's
// missing capability, apart from his count, and are printed there rather than
// under their role's head, so each is printed once and none under the first
// (ownership.Answer.NeedsHand).
func (s Standing) renderNeedsHuman() string {
	head, rest := s.needsHumanParts(0)
	return head + rest
}

// needsHumanParts is the needs-a-human line split where the operator's
// questions about intake messages go (RenderLinesWithQuestions): head is the
// line's head and his entries under "Yours to decide", and rest is everything
// after them. questions is how many such questions the caller lists between
// the two; they are counted as his, on the line and under his head.
func (s Standing) needsHumanParts(questions int) (string, string) {
	if s.NeedsHumanProblem != "" && len(s.NeedsHuman) == 0 && questions == 0 {
		return unreadable("Needs a human", s.NeedsHumanProblem), ""
	}
	byMover := map[Mover][]Attention{}
	order := Movers()
	var operator, hand, noStep []Attention
	// Work outside every open epic waits by design while epic mode is on, so
	// it is counted once, below, and under no owner. The count is the Blocked
	// list's own group's: the list holds entries this line does not carry,
	// and two numbers for one group is a disagreement the operator would have
	// to settle.
	outside := OutsideEpicsCount(s.BlockedGroups)
	for _, waiting := range s.NeedsHuman {
		switch {
		case waiting.OutsideEpics:
			continue
		case waiting.NamesYouWithoutStep():
			// It names him but offers no step he can take, so it is a fault in
			// the harness and never counted as his (blockedgroups.go).
			noStep = append(noStep, waiting)
			continue
		case waiting.Mover.IsOperator():
			operator = append(operator, waiting)
			continue
		case waiting.Ownership.NeedsHand():
			hand = append(hand, waiting)
			continue
		}
		if _, seen := byMover[waiting.Mover]; !seen && !waiting.Mover.Valid() {
			order = append(order, waiting.Mover)
		}
		byMover[waiting.Mover] = append(byMover[waiting.Mover], waiting)
	}
	var head, rendered strings.Builder
	yours := len(operator) + questions
	switch {
	case yours == 0 && len(hand) == 0:
		head.WriteString("Needs a human: nothing\n")
	case len(hand) == 0:
		fmt.Fprintf(&head, "Needs a human (%d):\n", yours)
	default:
		fmt.Fprintf(&head, "Needs a human (%d, and %s, counted as the harness's missing capability):\n",
			yours, handCounted(len(hand)))
	}
	if yours > 0 || len(hand) > 0 {
		if yours == 0 {
			head.WriteString("  " + YoursToDecide + ": nothing\n")
		} else {
			fmt.Fprintf(&head, "  %s (%d):\n", YoursToDecide, yours)
			head.WriteString(indent(renderWaiting(operator)))
		}
		if len(hand) > 0 {
			fmt.Fprintf(&rendered, "  %s (%d), each the harness's missing capability rather than yours to decide:\n", NeedsYourHand, len(hand))
			rendered.WriteString(indent(renderHand(hand)))
		}
	}
	// A partial reading qualifies the whole line, every mover's head as well as
	// the operator's, so it is said once under the line's own head and says so.
	if s.NeedsHumanProblem != "" {
		fmt.Fprintf(&rendered, "%s%s (this covers every head of this line)\n", partialRead, s.NeedsHumanProblem)
	}
	for _, mover := range order {
		entries := byMover[mover]
		if mover.IsOperator() || len(entries) == 0 {
			continue
		}
		fmt.Fprintf(&rendered, "%s (%d):\n", mover.WaitingOn(), len(entries))
		rendered.WriteString(renderWaiting(entries))
	}
	if outside > 0 {
		fmt.Fprintf(&rendered, "%s (%d), not counted as waiting on anybody: %s\n", blockedOutsideName, outside, BlockedOutsideSays)
	}
	if reports := OutsideEpicsCount(s.ReportGroups); reports > 0 {
		fmt.Fprintf(&rendered, "Reports outside the open epics (%d), not counted as waiting on anybody: %s\n", reports, ReportsOutsideSays)
	}
	if len(noStep) > 0 {
		fmt.Fprintf(&rendered, "%s (%d), each naming you without a step you can take:\n", blockedFaultName, len(noStep))
		for _, waiting := range noStep {
			fmt.Fprintf(&rendered, "  %s — %s\n", waiting.CitedWhat(), BlockedNoStepSays)
		}
	}
	return head.String(), rendered.String()
}

// The two heads under the needs-a-human line, worded once here so the
// terminal, the channel, and the dashboard's list name them alike.
const (
	YoursToDecide = "Yours to decide"
	NeedsYourHand = "A role's decision that needs your hand"
)

// handCounted is how many of a role's decisions need the operator's hand, in
// the words the line's head says it.
func handCounted(number int) string {
	if number == 1 {
		return "1 decision a role made that needs your hand"
	}
	return fmt.Sprintf("%d decisions roles made that need your hand", number)
}

// indent puts one more level of indentation on every line, so the entries
// under a head beneath the line sit under that head.
func indent(rendered string) string {
	if rendered == "" {
		return ""
	}
	lines := strings.SplitAfter(rendered, "\n")
	var indented strings.Builder
	for _, line := range lines {
		if line != "" {
			indented.WriteString("  " + line)
		}
	}
	return indented.String()
}

// renderHand is the entries under the head for a role's decision that needs
// the operator's hand: each entry, then the role that decided, what to type,
// and the item whose landing ends the need. Each is named wherever it falls,
// because what he has to type is in the entry and nowhere else on the line.
func renderHand(entries []Attention) string {
	var rendered strings.Builder
	for _, waiting := range entries {
		fmt.Fprintf(&rendered, "  %s — %s\n", waiting.CitedWhat(), waiting.CitedHand())
		rendered.WriteString(renderAccount(waiting))
	}
	return rendered.String()
}

// renderAccount is a decision entry's account (Attention.Account), one part to
// a line under the entry, so the operator can decide from the line alone. An
// entry that is no decision of his has none. The lines are indented under the
// entry, so the brief rendering drops them with it.
func renderAccount(waiting Attention) string {
	account, ok := waiting.Account()
	if !ok {
		return ""
	}
	var rendered strings.Builder
	for _, line := range account.Lines() {
		rendered.WriteString("    " + line + "\n")
	}
	return rendered.String()
}

// renderWaiting is the entries under one mover's head. A named entry is
// printed wherever it falls and is never counted into the remainder; the
// bound is spent on the rest. A finding only the operator can act on that
// reached him as "and 3 things not named here" is one that did not reach him.
func renderWaiting(entries []Attention) string {
	var rendered strings.Builder
	listed, further := 0, 0
	for _, waiting := range entries {
		if !waiting.Named() {
			if listed >= maxListed {
				further++
				continue
			}
			listed++
		}
		whose := waiting.CitedWhose()
		fmt.Fprintf(&rendered, "  %s — %s%s\n", waiting.CitedWhat(), whose, operatorsBecause(waiting, whose))
		rendered.WriteString(renderAccount(waiting))
	}
	rendered.WriteString(remainder(further, "thing waiting on somebody"))
	return rendered.String()
}

// operatorsBecause closes one of the operator's entries on the reason from his
// closed list that the ownership registry gave it, so every entry under his
// head says why it is his. It is empty on every entry that is not his, and on
// one whose sentence already names the reason in the same words, and on a
// decision whose account says it.
func operatorsBecause(waiting Attention, whose string) string {
	says := waiting.Ownership.ReasonSays()
	if _, accounted := waiting.Account(); accounted {
		// The account under the entry closes on the same reason (DecisionAccount.WhyYours).
		return ""
	}
	if says == "" || strings.Contains(whose, says) {
		return ""
	}
	return " (the operator's because it is " + says + ")"
}

// heldSplit is how much of the not-startable line is held work, said in the head
// and split by whose move it is: items the development manager has still to
// decide about, and items whose decision she recorded and the harness has still
// to act on.
//
// It is in the head rather than under it because the head is the whole of what
// an hourly message carries — the brief rendering drops every entry and keeps
// the heads — so a distinction only the entries made would be invisible in
// exactly the message that woke somebody. It says nothing at all when neither
// kind is present, which is a queue held by dependencies and directives and
// where a clause about triage would be noise.
//
// The decisions the harness has not carried out are counted beside it by what
// became of them — refused by a gate, or never attempted by a pass — whenever
// either kind stands, because the two are fixed in different places and the
// second is the one that used to be invisible.
func (s Standing) heldSplit() string {
	decision := fmt.Sprintf("%d %s the development manager's decision", s.AwaitingDecision, awaits(s.AwaitingDecision))
	carryOut := fmt.Sprintf("%d %s the harness carrying out a decision already recorded", s.AwaitingCarryOut, awaits(s.AwaitingCarryOut))
	var split string
	switch {
	case s.AwaitingDecision > 0 && s.AwaitingCarryOut > 0:
		split = "; " + decision + ", " + carryOut
	case s.AwaitingDecision > 0:
		split = "; " + decision
	case s.AwaitingCarryOut > 0:
		split = "; " + carryOut
	}
	// Waits on named work are said apart from both, because neither person has
	// anything to do about them until that work lands.
	if s.AwaitingWork > 0 {
		split += fmt.Sprintf("; %d %s admitted work the development manager decided to wait for", s.AwaitingWork, awaits(s.AwaitingWork))
	}
	if s.AwaitingTime > 0 {
		split += fmt.Sprintf("; %d %s a time the development manager set", s.AwaitingTime, awaits(s.AwaitingTime))
	}
	if s.AwaitingNamedEpics > 0 {
		split += fmt.Sprintf("; %d %s the epics the operator named letting the item start, with the decision already recorded", s.AwaitingNamedEpics, awaits(s.AwaitingNamedEpics))
	}
	if s.CarryOutsRefused > 0 || s.CarryOutsUnattempted > 0 {
		split += fmt.Sprintf("; decisions not carried out: %d refused, %d unattempted", s.CarryOutsRefused, s.CarryOutsUnattempted)
	}
	return split
}

// unreadable is a line whose source could not be read. It is never "nothing":
// what this says is that the harness does not know, which is a different answer
// and the one a reader has to act on.
func unreadable(label, problem string) string {
	return fmt.Sprintf("%s: could not be read — %s\n", label, problem)
}

// phaseOf is where a run has got to, or the stated absence. A record written
// before the run reached a phase has none, and a blank in the middle of a line
// reads as a bug in the printing.
//
// A run promoting again after the environment stopped it says so in the read
// model's own words rather than as the bare phase: what an operator who signed
// overrides for that stop is reading the line for is that the approval stood
// and nothing was spent.
//
// A run in its checks says where the stage stands rather than the bare phase,
// for the same reason: "checks: 14m of 30m" is what an operator watching a
// slow stage is reading the line for, and the bound is the number that says
// whether it is slow.
//
// A run with no process behind it says that first and in place of the phase,
// because the phase is what the dead process last wrote and reads as work under
// way: run-3b94404c read "checking" in slot 1 for twenty hours on 2026-09-26.
//
// A run whose continuations keep coming back without taking it up says that
// before anything else: nothing is working on it and nothing will, and the
// sweep stops it for the development manager at the bound.
func phaseOf(run RunningRun) string {
	if run.Unrecorded != "" {
		return "not being worked on: " + run.Unrecorded
	}
	if run.NoProcess != "" {
		recorded := strings.TrimSpace(string(run.Phase))
		if recorded == "" {
			recorded = "not yet started"
		}
		said := "no process can be found behind it: " + run.NoProcess + "; recorded as " + recorded
		if run.HoldsNoSlot != "" {
			said += "; it holds no developer slot"
		}
		if run.NoProcessRemedy != "" {
			said += "; " + run.NoProcessRemedy
		}
		return said
	}
	if run.HoldsNoSlot != "" {
		return run.HoldsNoSlot
	}
	if run.Stopping != "" {
		return run.Stopping
	}
	if run.ResumingIntegration {
		return runstate.ResumingIntegrationSays
	}
	if run.Checks != "" {
		return run.Checks
	}
	if run.AfterReply != "" {
		return run.AfterReply
	}
	if run.Install != "" {
		return run.Install
	}
	if strings.TrimSpace(string(run.Phase)) == "" {
		return "starting, no phase recorded yet"
	}
	if run.Phase == runstate.PhaseChecking {
		return "in its checks"
	}
	return string(run.Phase)
}

// spendOf is what a run has spent so far. A run whose evidence cannot be read is
// stated as unpriceable rather than as free, and it says why: a figure of zero
// against an hour of provider work is the one number nobody may print.
func spendOf(run RunningRun) string {
	if run.UnknownCost != "" {
		return "cost unknown (" + run.UnknownCost + ")"
	}
	return run.Tokens.CostText(run.CostUSD) + " so far"
}

// count says a number with the noun it counts, in the three forms that read
// differently: none, one, and several. "0 developer runs" is arithmetic; "no
// developer runs" is an answer.
func count(number int, noun string) string {
	switch number {
	case 0:
		return "no " + noun + "s"
	case 1:
		return "1 " + noun
	default:
		return fmt.Sprintf("%d %ss", number, noun)
	}
}

// bound is how many entries a line names and how many it only counts.
func bound(total int) (int, int) {
	if total <= maxListed {
		return total, 0
	}
	return maxListed, total - maxListed
}

// remainder says what a bounded line did not name. A line that silently stopped
// at ten would read as ten being all there was, which is the truncation that
// makes a status worse than no status.
func remainder(further int, noun string) string {
	if further == 0 {
		return ""
	}
	return fmt.Sprintf("  and %s not named here\n", count(further, noun))
}

// heldSince opens a held item's entry with when it was held and how long ago
// that was, in the reader's own zone, so a stoppage from yesterday and one from
// three weeks ago do not read alike. It is empty for an entry that names no
// moment.
func heldSince(since *time.Time, now time.Time) string {
	if since == nil || since.IsZero() {
		return ""
	}
	return fmt.Sprintf("held since %s, %s; ", localMoment(*since), agoSaid(now.Sub(*since)))
}

// ListingProblem is the sentence a standing read from the tracker's last good
// listing calls for, because its latest listing failed: that the open and
// ready work is that listing, when it was taken, and what the failed listing
// said. It is empty where the latest listing did not fail. Every surface that
// says what is admitted and ready says it — the four lines `yoyo status` and
// Slack print, under the not-startable line and kept in the brief rendering,
// and the health observation, as the held source not read whole — so a
// tracker that keeps failing is never shown as current work.
func (s Standing) ListingProblem() string {
	listing := s.TrackerListing
	if listing == nil || listing.Failure == "" {
		return ""
	}
	said := fmt.Sprintf("the open and ready work is the tracker's last good listing, taken %s, %s, because the latest listing failed",
		localMoment(listing.TakenAt), agoSaid(s.ObservedAt.Sub(listing.TakenAt)))
	if listing.FailedAt != nil && !listing.FailedAt.IsZero() {
		said += " at " + localMoment(*listing.FailedAt)
	}
	return said + ": " + listing.Failure
}

// localMoment is a moment as a person reads one: the day and the minute in the
// machine's local zone, with the zone named.
func localMoment(moment time.Time) string {
	return moment.Local().Format("2006-01-02 15:04 MST")
}

// agoSaid is how long ago something happened, in words rather than in the
// compact form the running line uses: a hold is read for whether it has sat for
// hours or for weeks, and "3 days ago" says that without being decoded.
func agoSaid(elapsed time.Duration) string {
	switch {
	case elapsed < 0:
		return "a moment stamped ahead of this reading"
	case elapsed < time.Minute:
		return "less than a minute ago"
	case elapsed < time.Hour:
		return count(int(elapsed.Minutes()), "minute") + " ago"
	case elapsed < 48*time.Hour:
		return count(int(elapsed.Hours()), "hour") + " ago"
	default:
		return count(int(elapsed.Hours())/24, "day") + " ago"
	}
}

// age is an elapsed time as somebody says one. It is coarse on purpose: what a
// status answers is roughly how long this has been going, and a duration printed
// to the nanosecond is a number a reader has to parse before they can read it.
func age(elapsed time.Duration) string {
	switch {
	case elapsed < 0:
		// A record stamped ahead of this reading. It is said as itself rather than
		// as a negative duration, which reads as a bug in the arithmetic.
		return "no time at all; its record is stamped ahead of this reading"
	case elapsed < time.Minute:
		return fmt.Sprintf("%ds", int(elapsed.Seconds()))
	case elapsed < time.Hour:
		return fmt.Sprintf("%dm", int(elapsed.Minutes()))
	case elapsed < 24*time.Hour:
		return fmt.Sprintf("%dh%02dm", int(elapsed.Hours()), int(elapsed.Minutes())%60)
	default:
		return fmt.Sprintf("%dd%02dh", int(elapsed.Hours())/24, int(elapsed.Hours())%24)
	}
}

// RenderProgramManagers is one line per program manager instance, printed under
// the four lines rather than as a fifth: nothing on it waits on a person, and
// the operator reads an instance when he chooses. Each line names the instance,
// its lane, and its status word, and says why where the word is not working
// or where the instance has missed a pass. Under it come the three lists its
// lane report opens with — Completed and Handed off over the last 24 hours, and
// Blocked on a human — one line per entry, each named by what it is, and
// "none" in words where a list is empty, so the layout never depends on how the
// instance wrote its report. Last come the requests made for its pass, where
// anybody has asked, each with what became of it.
// It is empty where no instance is configured and none has asked for anything,
// and says so where the instances were listed but something behind them could
// not be read.
func (s Standing) RenderProgramManagers() string {
	if len(s.ProgramManagers) == 0 && s.ProgramManagersProblem == "" {
		return ""
	}
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "Program managers (%d):\n", len(s.ProgramManagers))
	for _, instance := range s.ProgramManagers {
		lane := instance.Lane
		if lane == "" {
			lane = "no lane configured"
		} else {
			lane = "lane " + lane
		}
		fmt.Fprintf(&rendered, "  %s — %s — %s%s\n", instance.Agent, lane, instance.Status, instance.why())
		rendered.WriteString(instance.RenderOpeningLists("    "))
		rendered.WriteString(instance.RenderPassRequests("    "))
	}
	if s.ProgramManagersProblem != "" {
		rendered.WriteString(partialRead + s.ProgramManagersProblem + "\n")
	}
	return s.Titles.Cite(rendered.String())
}

// RenderOpeningLists is the three lists a lane report opens with, as plain
// text: a heading per list and one indented line per entry, or "none". Every
// surface that prints them as text prints this.
func (p ProgramManager) RenderOpeningLists(indent string) string {
	var rendered strings.Builder
	list := func(heading string, lines []string) {
		if len(lines) == 0 {
			fmt.Fprintf(&rendered, "%s%s: none\n", indent, heading)
			return
		}
		fmt.Fprintf(&rendered, "%s%s:\n", indent, heading)
		for _, line := range lines {
			fmt.Fprintf(&rendered, "%s  - %s\n", indent, line)
		}
	}
	says := func(entries []LaneEntry) []string {
		lines := make([]string, 0, len(entries))
		for _, entry := range entries {
			lines = append(lines, entry.Says())
		}
		return lines
	}
	list("Completed (last 24 hours)", says(p.Completed))
	list("Handed off (last 24 hours)", says(p.HandedOff))
	blocked := make([]string, 0, len(p.BlockedOnAHuman))
	for _, block := range p.BlockedOnAHuman {
		blocked = append(blocked, block.Says())
	}
	list("Blocked on a human", blocked)
	return rendered.String()
}

// RenderPassRequests is the requests made for the instance's pass, one line
// each saying who asked, when, and what became of it, and nothing for an
// instance nobody has asked.
func (p ProgramManager) RenderPassRequests(indent string) string {
	if len(p.PassRequests) == 0 {
		return ""
	}
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "%sPass requests:\n", indent)
	for _, request := range p.PassRequests {
		fmt.Fprintf(&rendered, "%s  - %s\n", indent, request.Says())
	}
	return rendered.String()
}

// why is what follows an instance's status word: the reason it is stale, how
// many open asks of its own block it, how many of its report's blockers the
// record does not bear out, and the pass it missed since its last completed
// one. Both halves are said where both hold, because stale outranks blocked in
// the word and the reader should still see the second; a missed pass is said
// under any word, because it is the stall before the instance reads stale.
func (p ProgramManager) why() string {
	var parts []string
	if p.Stale {
		parts = append(parts, p.StaleSays)
	}
	if len(p.Blockers) > 0 {
		cited := make([]string, 0, len(p.Blockers))
		for _, blocker := range p.Blockers {
			cited = append(cited, blocker.Cites)
		}
		parts = append(parts, fmt.Sprintf("blocked on %s (%s)", count(len(p.Blockers), "open ask"), strings.Join(cited, ", ")))
	}
	if len(p.BlockedOnAHuman) > 0 {
		parts = append(parts, fmt.Sprintf("blocked on a human for %s", count(len(p.BlockedOnAHuman), "thing")))
	}
	if len(p.Claims) > 0 {
		parts = append(parts, fmt.Sprintf("%s its report names that the record does not bear out", count(len(p.Claims), "blocker")))
	}
	if p.MissedPass != nil {
		parts = append(parts, p.MissedPass.sentence())
	}
	if len(parts) == 0 {
		return ""
	}
	return ": " + strings.Join(parts, "; ")
}

// StaleProgramManagersLine is the count the channel's hourly line carries of
// stale instances, and empty where none is stale. It is said only inside a
// message that line already posts for another reason: a stale instance is
// something the operator reviews when he chooses, and a message sent for it
// alone would be the push he asked not to be sent.
func (s Standing) StaleProgramManagersLine() string {
	stale := s.StaleProgramManagers()
	if len(stale) == 0 {
		return ""
	}
	return fmt.Sprintf("Program managers stale: %d of %d (%s)\n", len(stale), len(s.ProgramManagers), strings.Join(stale, ", "))
}

// atEffort says the recorded Codex level and source, or the requested level
// for records without a description. It does not infer a provider's level.
func atEffort(model, effort, description string) string {
	if description != "" {
		if model == "" {
			return ", effort " + description
		}
		return ", on " + model + ", effort " + description
	}
	effort = strings.TrimSpace(effort)
	if effort == "" {
		return ""
	}
	if model = strings.TrimSpace(model); model == "" {
		return ", at " + effort + " effort"
	}
	return ", on " + model + " at " + effort + " effort"
}

// notProlonged is the waits that have not yet stood long enough to be a problem.
func notProlonged(waits []WorkItemRef) []WorkItemRef {
	var kept []WorkItemRef
	for _, wait := range waits {
		if !wait.SchedulingWaitProlonged {
			kept = append(kept, wait)
		}
	}
	return kept
}
