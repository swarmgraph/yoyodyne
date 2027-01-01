package readmodel

// Which mode the factory is in and, in epic mode, the epics the operator named:
// how many of each one's members are done, running, ready and waiting, what is
// held out, and each problem in the words the operator reads.
//
// Membership is the recorded list (epicscope) and nothing else. The tracker's
// parent links never make an item a member: they are read for which epic an
// `yoyo epic add` command names where more than one is open, and for when a
// closed member whose work was split into children is done (epicstate.go).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epiccost"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/protectedpath"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/surface"
)

// maxEpicReasonBytes bounds why a record could not be read, which names the file.
const maxEpicReasonBytes = 512

// NamedEpics is the record of the epics the operator named, which says whether
// epic mode is on.
type NamedEpics interface {
	// Named is the epics the operator named; it names none where there is no
	// record.
	Named() (epicscope.Record, error)
}

// EpicRecords is the records the epic lines are read from.
type EpicRecords interface {
	NamedEpics
	// NotStarted is what was refused a start.
	NotStarted() (maystart.Refusals, error)
	// MayStart is the one decision on a start, with nothing kept.
	MayStart(start maystart.Start) maystart.Decision
	// Progress is what is kept of the named epics' progress, beside a reading of
	// the record of them, and where it is kept.
	Progress(record epicscope.Record) (view epicprogress.View, files string, err error)
}

// itemRuns lists one item's runs. It is an optional capability of Runs, and
// every store the harness wires satisfies it.
type itemRuns interface {
	Runs(workItemID string) ([]runstate.State, error)
}

type epicRecords struct {
	stateRoot string
	product   domain.ProductID
	// kept, where set, is what the surface building the standing keeps between
	// its builds, which the cost of each epic is read through (KeptReadings).
	kept *KeptReadings
	// limitsOnly works out the cost only of an open epic with a spending limit,
	// for a reader that shows no cost (KeptReadings.OverEpicLimits).
	limitsOnly bool
	// stamps stamps each file once for the build the records were wired for,
	// for checking the prices kept (runstate.FileStamps).
	stamps *runstate.FileStamps
	// reading, where set, is what one status reading has read of these
	// records, so that it reads each file once however many members, entries
	// and epics ask of it (epicreading.go).
	reading *epicReading
}

// NewEpicRecords reads one product's records under a state root.
func NewEpicRecords(stateRoot string, product domain.ProductID) EpicRecords {
	return epicRecords{stateRoot: stateRoot, product: product}
}

func (e epicRecords) Named() (epicscope.Record, error) {
	if e.reading != nil {
		return e.reading.named(e)
	}
	return epicscope.Read(e.stateRoot, e.product)
}

func (e epicRecords) NotStarted() (maystart.Refusals, error) {
	if e.reading != nil {
		return e.reading.notStarted(e)
	}
	return maystart.ReadRefusals(e.stateRoot, e.product)
}

func (e epicRecords) MayStart(start maystart.Start) maystart.Decision {
	if e.reading != nil {
		return e.reading.mayStart(e, start)
	}
	return maystart.Decide(e.stateRoot, e.product, start)
}

func (e epicRecords) Progress(record epicscope.Record) (epicprogress.View, string, error) {
	if e.reading != nil {
		view, err := e.reading.progress(e, record)
		return view, epicprogress.Files(e.stateRoot, e.product), err
	}
	view, err := epicprogress.Read(e.stateRoot, e.product, record)
	return view, epicprogress.Files(e.stateRoot, e.product), err
}

func (e epicRecords) Cost(view epicprogress.View, epic epicscope.Epic) (epiccost.Standing, error) {
	if e.reading != nil {
		return e.reading.cost(e, view, epic)
	}
	return e.readCost(view, epic)
}

// readCost reads what one epic has cost, through what the surface keeps where
// it keeps anything.
func (e epicRecords) readCost(view epicprogress.View, epic epicscope.Epic) (epiccost.Standing, error) {
	if e.limitsOnly && (!epic.Open() || epic.Budget == nil) {
		return epiccost.Standing{}, nil
	}
	if e.kept != nil {
		return e.kept.cost(e, view, epic)
	}
	return epiccost.Read(e.stateRoot, e.product, view, epic)
}

// EpicWakesRaised is each event of a named epic that no pass settled, which
// status shows as a problem (internal/epicwake). It is an optional capability of
// EpicRecords.
type EpicWakesRaised interface {
	Raised() ([]epicwake.Kept, error)
}

func (e epicRecords) Raised() ([]epicwake.Kept, error) {
	record, err := e.wakes()
	return record.Raised(), err
}

// EpicWakesPaced is every event of a named epic the harness is pacing, with the
// role it is with now and whether it was put on status, so the Blocked list
// can tell a role whose passes for an event have run out from one that will
// still be woken (EpicScope.Wakes). It is an optional capability of
// EpicRecords.
type EpicWakesPaced interface {
	Paced() ([]epicwake.Kept, error)
}

func (e epicRecords) Paced() ([]epicwake.Kept, error) {
	record, err := e.wakes()
	return record.Events, err
}

// wakes is the record of the epics' passes, read once for a reading.
func (e epicRecords) wakes() (epicwake.Record, error) {
	if e.reading != nil {
		return e.reading.wakes(e)
	}
	return epicwake.Read(e.stateRoot, e.product)
}

// Epics is the mode and the named epics as of one reading.
type Epics struct {
	// Mode is empty where the record of named epics could not be read.
	Mode epicscope.Mode `json:"mode,omitempty"`
	// ModeSays is the mode in the words status prints after "Mode: " and the
	// dashboard shows at the top of its main page (Epics.modeSays).
	ModeSays string `json:"mode_says"`
	// NoneOpenSays is what is said in epic mode where no epic is open.
	NoneOpenSays string `json:"none_open_says,omitempty"`
	// WaysNotAsking is how many ways of starting work do not ask about the named
	// epics yet, so epic mode does not hold them out.
	WaysNotAsking int        `json:"ways_not_asking,omitempty"`
	Open          []OpenEpic `json:"open,omitempty"`
	// Ended is each epic the operator ended and has not named again.
	Ended []EndedEpic `json:"ended,omitempty"`
	// Suggestions is how many unfinished items outside the open epics were admitted
	// from a report filed during one. They start nothing.
	Suggestions        int    `json:"suggestions"`
	SuggestionsProblem string `json:"suggestions_problem,omitempty"`
	// ItemsHeldOut is how many ready items are not a member of an open epic, and
	// ItemsHeldOutSince when the first of them was refused a start, where one was.
	ItemsHeldOut      int        `json:"items_held_out"`
	ItemsHeldOutSince *time.Time `json:"items_held_out_since,omitempty"`
	// PassesNotStarted is how many role passes were refused, and
	// PassesNotStartedSince when the first of them was.
	PassesNotStarted      int        `json:"passes_not_started"`
	PassesNotStartedSince *time.Time `json:"passes_not_started_since,omitempty"`
	// Refused is each start that was refused and not made since, one for each
	// item and way of starting it.
	Refused []maystart.RefusedItem `json:"refused,omitempty"`
	// RefusedDocuments is each document whose run was refused and has not started
	// since.
	RefusedDocuments []maystart.RefusedDocument `json:"refused_documents,omitempty"`
	// HeldDocuments is each of those documents, with who has to act next, as
	// status and the Design Documents page list them (helddocuments.go).
	HeldDocuments []HeldDocument `json:"held_documents,omitempty"`
	// RefusedUpdates is each target branch whose update from the team's branch was
	// refused and still may not start.
	RefusedUpdates []maystart.RefusedUpdate `json:"refused_updates,omitempty"`
	// Problems is each problem in full, one line each: the runs that stopped,
	// then the members that wait, then the starts that were refused.
	Problems []string `json:"problems,omitempty"`
	// FactoryWide is whether each kind of work that is allowed or not for the
	// whole factory may start now.
	FactoryWide []FactoryWideStart `json:"factory_wide,omitempty"`
	// ParkedStall is the factory stalled on parked items that alone hold the
	// epics' work, where it is (epicparked.go).
	ParkedStall *EpicParkedStall `json:"parked_stall,omitempty"`
	// ItemsProblem is why the items could not be counted, and NotStartedProblem
	// why what was refused could not be read.
	ItemsProblem string `json:"items_problem,omitempty"`
	// RecordProblem is why the record of the named epics could not be read.
	RecordProblem     string `json:"record_problem,omitempty"`
	NotStartedProblem string `json:"not_started_problem,omitempty"`

	// record and view are the record of the named epics and what is kept of
	// their progress, as this reading read them, so the Blocked list can ask
	// the list of epic events (EpicWakeEvents) which role a pass starts for.
	// read says they were read with epic mode on.
	record epicscope.Record
	view   epicprogress.View
	read   bool
	// wakesProblem is why the events no pass settled could not be read.
	wakesProblem string
	// namedFirst is each unfinished item the Lead Product Manager named first for
	// a role's next pass, and documentsHeld each revision held for the development
	// manager, as this reading read them: EpicWakeEvents wakes that role for the
	// ones that concern an open epic.
	namedFirst    []beads.WorkItem
	documentsHeld []DocumentReturnsWait
}

// FactoryWideStart is whether one kind of work may start, and why not.
type FactoryWideStart struct {
	Path     maystart.Path `json:"path"`
	MayStart bool          `json:"may_start"`
	Why      string        `json:"why,omitempty"`
}

// factoryWide asks the one decision about what nothing else is kept of.
func factoryWide(records EpicRecords) []FactoryWideStart {
	var starts []FactoryWideStart
	for _, start := range []maystart.Start{maystart.GoalReview(), maystart.MessageReading()} {
		decision := records.MayStart(start)
		starts = append(starts, FactoryWideStart{Path: start.Path(), MayStart: decision.MayStart(), Why: singleLine(decision.Why, maxEpicReasonBytes)})
	}
	return starts
}

// renderFactoryWide says each in its own line.
func (e Epics) renderFactoryWide() string {
	var rendered strings.Builder
	for _, start := range e.FactoryWide {
		says := string(start.Path)
		switch start.Path {
		case maystart.UnmetGoalReview:
			says = "The review of unmet goals"
		case maystart.MessagesForWork:
			says = "Reading outside messages for work"
		}
		if start.MayStart {
			fmt.Fprintf(&rendered, "  %s: may start\n", says)
		} else {
			fmt.Fprintf(&rendered, "  %s: may not start; %s\n", says, start.Why)
		}
	}
	return rendered.String()
}

// OpenEpic is one epic that has not ended. Every member is counted once.
type OpenEpic struct {
	WorkItemID string `json:"work_item_id"`
	// LastReadAt is when this card was read, where it is an earlier reading's
	// (KeptSections).
	LastReadAt *time.Time `json:"last_read_at,omitempty"`
	Title      string     `json:"title"`
	Done       int        `json:"done"`
	Running    int        `json:"running"`
	Ready      int        `json:"ready"`
	Waiting    int        `json:"waiting"`
	// OpenMembers is how many members are not done, and MembersSays the counts
	// in the words status prints beside the epic (OpenEpic.membersSays).
	OpenMembers int    `json:"open_members"`
	MembersSays string `json:"members_says,omitempty"`
	// Progress is each line status prints under the epic, saying where it
	// stands and what it waits for.
	Progress []string `json:"progress,omitempty"`
	// RunningMembers is each member counted in Running, by title, which the
	// dashboard's epic card lists as running now.
	RunningMembers []EpicMember `json:"running_members,omitempty"`
	EpicStanding
	// readyMembers is each member counted in Ready, which the judgment of what
	// a free slot could take names (emptyslotsepics.go).
	readyMembers []string
}

// EpicMember is one member of an epic by its identifier and title.
type EpicMember struct {
	WorkItemID string `json:"work_item_id"`
	Title      string `json:"title"`
}

// forTheCard puts beside the epic's fields what the dashboard's epic card
// names them by, so the card draws each from a field of its own and never
// from a sentence taken apart: each item's title, who moves each wait, and the
// line status prints for each landed commit, feedback and finding. Status's
// own lines are unchanged. Taken-out members are carried for an epic not yet
// delivered too, for the card's history; status still says them beside a
// delivery only (EpicStanding.render).
func (o *OpenEpic) forTheCard(f epicFacts, epic epicscope.Epic) {
	if o.State != "" && o.TakenOut == nil {
		o.TakenOut = takenOut(epic)
	}
	for at := range o.TakenOut {
		o.TakenOut[at].Title = f.title(o.TakenOut[at].WorkItemID, "")
	}
	for at := range o.Joined {
		o.Joined[at].Title, o.Joined[at].How = f.title(o.Joined[at].WorkItemID, ""), o.Joined[at].how()
	}
	for at := range o.LeftOut {
		o.LeftOut[at].Title = f.title(o.LeftOut[at].WorkItemID, "")
	}
	for at := range o.Landed {
		o.Landed[at].Says = o.Landed[at].Line()
	}
	for at := range o.Feedback {
		o.Feedback[at].Said = o.Feedback[at].Line(o.WorkItemID)
	}
	for at := range o.Findings {
		o.Findings[at].Says = o.Findings[at].Line()
	}
	for at := range o.Waits {
		o.Waits[at].WaitingOn = o.Waits[at].Owner.WaitingOn()
	}
}

// readEpics reads the epic lines from the records, the runs and the queue the
// standing already read, and the one tracker listing, and puts the mode and each
// open epic's counts and progress in the words status prints them in, so the
// dashboard shows the same words from the same reading.
func readEpics(ctx context.Context, sources Sources, standing Standing, needs []Attention, needsProblem string, listed []beads.WorkItem, listedErr error) *Epics {
	epics := readEpicLines(ctx, sources, standing, needs, needsProblem, listed, listedErr)
	if epics == nil {
		return nil
	}
	epics.ModeSays = epics.modeSays()
	if epics.Mode == epicscope.ModeEpic && len(epics.Open) == 0 {
		epics.NoneOpenSays = everyEpicEnded
	}
	for at := range epics.Open {
		open := &epics.Open[at]
		// Where the members could not be counted, status prints no counts and
		// says why, and the dashboard does the same.
		if epics.ItemsProblem == "" {
			open.OpenMembers = open.Running + open.Ready + open.Waiting
			open.MembersSays = open.membersSays()
		}
		open.Progress = nil
		for _, line := range strings.Split(strings.TrimRight(open.render(), "\n"), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				open.Progress = append(open.Progress, line)
			}
		}
	}
	return epics
}

// modeSays is which mode the factory is in, in one sentence. Goal mode is the
// mode of a product that never named an epic as well as one that turned epic
// mode off.
func (e Epics) modeSays() string {
	switch e.Mode {
	case epicscope.ModeEpic:
		if e.WaysNotAsking == 0 {
			return "epic mode; only work in the epics you named starts"
		}
		return fmt.Sprintf("epic mode; a start that asks about the epics you named goes ahead only for work in them, and %s of starting work do not ask yet", count(e.WaysNotAsking, "way"))
	case epicscope.ModeGoal:
		return "goal mode; epic mode is off, so the factory works the whole backlog in priority order"
	default:
		return "could not be read"
	}
}

// membersSays is how many members the epic has, how many are open, and how
// many are done, running, ready and waiting.
func (o OpenEpic) membersSays() string {
	all := o.Done + o.Running + o.Ready + o.Waiting
	return fmt.Sprintf("%s, %d open: %d done, %d running, %d ready, %d waiting", count(all, "member"), o.Running+o.Ready+o.Waiting, o.Done, o.Running, o.Ready, o.Waiting)
}

// unread is why the record of the named epics could not be read, and nothing
// where it was.
func (e *Epics) unread() string {
	if e == nil {
		return ""
	}
	return e.RecordProblem
}

// entriesUnread is why this reading may lack an entry about the named epics:
// their record, their items, their events or where one of them stands could not
// be read.
func (e *Epics) entriesUnread() string {
	if e == nil {
		return ""
	}
	problem := joinProblems(joinProblems(e.RecordProblem, e.ItemsProblem), e.wakesProblem)
	for _, open := range e.Open {
		if open.Problem != "" {
			problem = joinNew(problem, open.Problem)
		}
	}
	return problem
}

func readEpicLines(ctx context.Context, sources Sources, standing Standing, needs []Attention, needsProblem string, listed []beads.WorkItem, listedErr error) *Epics {
	if sources.Epics == nil {
		return nil
	}
	record, err := sources.Epics.Named()
	if err != nil {
		why := singleLine(err.Error(), maxEpicReasonBytes)
		epics := &Epics{RecordProblem: fmt.Sprintf("the record of the epics you named could not be read (%s)", why),
			Problems: []string{fmt.Sprintf("Every start that asks about the epics you named is refused: the record of them could not be read (%s).", why)}}
		epics.FactoryWide = factoryWide(sources.Epics)
		facts := epicFacts{items: make(map[string]beads.WorkItem, len(listed)), readable: sources.Tracker != nil && listedErr == nil, running: map[string]bool{}}
		for _, item := range listed {
			facts.items[item.ID] = item
		}
		refusals, err := sources.Epics.NotStarted()
		if err != nil {
			epics.NotStartedProblem = singleLine(err.Error(), maxEpicReasonBytes)
		}
		for _, run := range standing.Running {
			facts.running[run.WorkItemID] = true
		}
		epics.refuse(facts, refusals, nil)
		return epics
	}
	// A product that never named an epic is in goal mode, and says so.
	epics := &Epics{Mode: record.Mode}
	if !record.On() {
		return epics
	}
	epics.FactoryWide = factoryWide(sources.Epics)
	for _, path := range maystart.Paths() {
		if !path.Wired {
			epics.WaysNotAsking++
		}
	}
	for _, problem := range []string{standing.RunningProblem, standing.NotStartableProblem} {
		epics.ItemsProblem = joinProblems(epics.ItemsProblem, problem)
	}
	switch {
	case sources.Tracker == nil:
		listedErr = errors.New("nothing was wired to read the tracker")
		fallthrough
	case listedErr != nil:
		epics.ItemsProblem = joinProblems(epics.ItemsProblem, fmt.Sprintf("the tracker could not be listed: %v", listedErr))
	}
	view, files, progressErr := sources.Epics.Progress(record)
	if progressErr != nil {
		// Membership is then the record's alone, for showing only.
		view = epicprogress.View{Record: record}
	}
	epics.record, epics.view, epics.read = record, view, true
	for _, item := range listed {
		if item.PassFirst != nil {
			epics.namedFirst = append(epics.namedFirst, item)
		}
	}
	epics.documentsHeld = standing.DocumentsHeld
	facts := epicFacts{
		record:    record,
		view:      view,
		items:     make(map[string]beads.WorkItem, len(listed)),
		readable:  listedErr == nil,
		running:   map[string]bool{},
		ready:     map[string]bool{},
		protected: sources.Protected,
	}
	for _, item := range listed {
		facts.items[item.ID] = item
	}
	for _, run := range standing.Running {
		if !run.waitingForEpic {
			facts.running[run.WorkItemID] = true
		}
	}
	// What the queue holds ready, whether or not something stops all starts now.
	for _, item := range standing.StartableItems {
		facts.ready[item.WorkItemID] = true
	}
	for _, refused := range standing.NotStartable {
		if refused.Kind == backlog.HeldByStall {
			facts.ready[refused.WorkItemID] = true
		}
	}
	refusals, err := sources.Epics.NotStarted()
	if err != nil {
		refusals = maystart.Refusals{}
		epics.NotStartedProblem = singleLine(err.Error(), maxEpicReasonBytes)
	}

	standings := newEpicStandings(ctx, facts, sources, standing, needs, needsProblem, epics.ItemsProblem, progressErr)
	for _, epic := range record.Epics {
		if latest, _ := record.Named(epic.WorkItemID); !latest.NamedAt.Equal(epic.NamedAt) {
			continue
		}
		if epic.Open() {
			counted := facts.count(epic)
			counted.EpicStanding = standings.of(epic)
			counted.forTheCard(facts, epic)
			epics.Open = append(epics.Open, counted)
			continue
		}
		epics.Ended = append(epics.Ended, EndedEpic{WorkItemID: epic.WorkItemID, Title: facts.title(epic.WorkItemID, ""), EpicStanding: standings.of(epic), counted: facts.count(epic)})
	}
	epics.Suggestions, epics.SuggestionsProblem = facts.suggestions(sources)
	if wakes, readable := sources.Epics.(EpicWakesRaised); readable && record.On() {
		raised, err := wakes.Raised()
		if err != nil {
			why := singleLine(err.Error(), maxEpicReasonBytes)
			epics.wakesProblem = fmt.Sprintf("the events of the named epics no pass settled could not be read (%s)", why)
			epics.Problems = append(epics.Problems, fmt.Sprintf("Which events of the named epics no pass settled could not be read (%s).", why))
		}
		for _, event := range raised {
			if standings.answered[event.Key] {
				// Its role answered it by asking the operator for a command, so the
				// epic's line names him instead (epicaskedofoperator.go).
				continue
			}
			// The role named is the one whose passes left it: the Lead Product
			// Manager for a step that moved up to her, and for a step only its own
			// role can take, that role, whose step it still is.
			problem := fmt.Sprintf("Since %s nothing more starts for this, because %d passes of the %s ended without settling it: %s",
				localMoment(*event.Raised), epicwake.PassesBeforeMoving, event.Role.Title(), singleLine(event.Says, maxEpicReasonBytes))
			if item := event.Item(); event.From != "" && item != "" {
				problem += fmt.Sprintf(". It moved up from the %s; `yoyo epic send-back %s --reason <why>` gives it back to that role, which is woken for it again with its count of passes started over",
					event.From.Title(), item)
			}
			epics.Problems = append(epics.Problems, problem)
		}
		epics.markStepsNotTaken(raised)
	}
	refusedSince := map[string]time.Time{}
	for _, refused := range refusals.Items {
		if since, known := refusedSince[refused.WorkItemID]; !known || refused.Since.Before(since) {
			refusedSince[refused.WorkItemID] = refused.Since
		}
	}
	for id := range facts.ready {
		// An epic is carried out by its members and is not work of its own.
		if facts.inside(id) || facts.isOpenEpic(id) {
			continue
		}
		epics.ItemsHeldOut++
		if since, refused := refusedSince[id]; refused {
			epics.ItemsHeldOutSince = earliest(epics.ItemsHeldOutSince, since)
		}
	}
	for _, passes := range refusals.Passes {
		epics.PassesNotStarted += passes.Count
		epics.PassesNotStartedSince = earliest(epics.PassesNotStartedSince, passes.Since)
	}

	if progressErr != nil {
		epics.Problems = append(epics.Problems, fmt.Sprintf("Every start that asks about the epics you named is refused: what is kept of their progress could not be read (%s).",
			singleLine(progressErr.Error(), maxEpicReasonBytes)))
	} else {
		epics.Problems = append(epics.Problems, facts.progressProblems(sources.Runs, files)...)
	}
	stopped := map[string]bool{}
	for _, runs := range [][]RunningRun{standing.Running, standing.PausedRuns} {
		for _, run := range runs {
			if run.waitingForEpic && !facts.inside(run.WorkItemID) {
				stopped[run.WorkItemID] = true
				epics.Problems = append(epics.Problems, fmt.Sprintf("%s has stopped before its next step because it is not in an epic you named. Its work is kept.",
					facts.name(run.WorkItemID, run.Title))+facts.sharedWithMembers(run.WorkItemID))
			}
		}
	}
	epics.Problems = append(epics.Problems, facts.waitsOutside()...)
	epics.refuse(facts, refusals, stopped)
	return epics
}

// refuse says each refused start, one line for each document, target branch and item. The run that stopped
// is already said, and an item that is running, is finished or has joined since
// was not left unstarted.
func (e *Epics) refuse(facts epicFacts, refusals maystart.Refusals, stopped map[string]bool) {
	says := map[maystart.Path]string{}
	for _, path := range maystart.Paths() {
		says[path.Path] = path.Says
	}
	for _, refused := range refusals.Documents {
		if slices.ContainsFunc(refused.Answers, func(id string) bool { return facts.inside(id) || facts.isOpenEpic(id) }) ||
			facts.record.LetsLand(epicscope.DocumentWrite{DocumentID: refused.DocumentID, WriteID: refused.WriteID}) {
			continue
		}
		e.RefusedDocuments = append(e.RefusedDocuments, refused)
		e.Problems = append(e.Problems, facts.refusedDocument(refused, says))
	}
	e.HeldDocuments = heldDocuments(refusals.Documents, facts.servesAnEpic, facts.record)
	// Any open epic lets an update start, at the next check that finds it due.
	if !slices.ContainsFunc(facts.record.Epics, epicscope.Epic.Open) {
		for _, refused := range refusals.Updates {
			way := says[refused.Path]
			if way == "" {
				way = string(refused.Path)
			}
			e.RefusedUpdates = append(e.RefusedUpdates, refused)
			e.Problems = append(e.Problems, fmt.Sprintf("Not started: %s, for %s (refused since %s, last at %s: %s).", way, refused.TargetBranch,
				localMoment(refused.Since), localMoment(refused.Last), singleLine(refused.Why, maxEpicReasonBytes)))
		}
	}
	var order []string
	byItem := map[string][]maystart.RefusedItem{}
	for _, refused := range refusals.Items {
		id := refused.WorkItemID
		if stopped[id] || facts.running[id] || facts.inside(id) || facts.isOpenEpic(id) || facts.done(id) || facts.gone(id) {
			continue
		}
		if byItem[id] == nil {
			order = append(order, id)
		}
		byItem[id] = append(byItem[id], refused)
		e.Refused = append(e.Refused, refused)
	}
	for _, id := range order {
		var ways []string
		for _, refused := range byItem[id] {
			way := says[refused.Path]
			if way == "" {
				way = string(refused.Path)
			}
			ways = append(ways, fmt.Sprintf("%s (refused since %s, last at %s: %s)", way, localMoment(refused.Since), localMoment(refused.Last),
				singleLine(strings.ReplaceAll(refused.Why, id, "it"), maxEpicReasonBytes)))
		}
		e.Problems = append(e.Problems, fmt.Sprintf("Not started: %s, by %s.%s", facts.name(id, ""), strings.Join(ways, "; "), facts.toAdd(id)))
	}
}

// refusedDocument is the line for a refused document: which, why, since when,
// and what it answers with the commands that would let it start.
func (f epicFacts) refusedDocument(refused maystart.RefusedDocument, says map[maystart.Path]string) string {
	way := says[refused.Path]
	if way == "" {
		way = string(refused.Path)
	}
	title := singleLine(refused.Title, maxCitedTitleBytes)
	if title == "" {
		title = "a document with no title recorded"
	}
	line := fmt.Sprintf("Not started: %s (%s, %s), by %s (refused since %s, last at %s: %s).", title, refused.DocumentID, refused.WriteID, way,
		localMoment(refused.Since), localMoment(refused.Last), singleLine(refused.Why, maxEpicReasonBytes))
	var names, commands []string
	for _, id := range refused.Answers {
		names = append(names, f.name(id, ""))
		for _, command := range f.addCommands(id) {
			if !slices.Contains(commands, command) {
				commands = append(commands, command)
			}
		}
	}
	if len(names) > 0 {
		line += " It answers " + strings.Join(names, ", ") + "."
	}
	if len(commands) > 0 {
		line += " To let it start: " + strings.Join(commands, ", or ")
	}
	return line
}

// epicFacts is what the epic lines are worked out from.
type epicFacts struct {
	record   epicscope.Record
	view     epicprogress.View
	items    map[string]beads.WorkItem
	readable bool
	running  map[string]bool
	ready    map[string]bool
	// protected is the paths no developer run may write unless its item grants
	// them, so a file both items only answer to is not read as shared (writable).
	protected protectedpath.Set
}

func (f epicFacts) inside(id string) bool {
	return len(f.view.Holders(id)) > 0
}

func (f epicFacts) isOpenEpic(id string) bool {
	return slices.ContainsFunc(f.record.Epics, func(epic epicscope.Epic) bool { return epic.Open() && epic.WorkItemID == id })
}

func (f epicFacts) done(id string) bool { return f.items[id].Status == trackerClosed }

// gone is an item a tracker that was read does not hold.
func (f epicFacts) gone(id string) bool {
	_, held := f.items[id]
	return f.readable && !held
}

// closedOrGone is an item closed, or one a tracker that was read does not hold: a
// piece that ended so asks nothing more of anyone.
func (f epicFacts) closedOrGone(id string) bool { return f.done(id) || f.gone(id) }

func (f epicFacts) count(epic epicscope.Epic) OpenEpic {
	counted := OpenEpic{WorkItemID: epic.WorkItemID, Title: f.title(epic.WorkItemID, "")}
	for _, id := range f.view.Items(epic) {
		switch {
		case f.done(id):
			counted.Done++
		case f.running[id]:
			counted.Running++
			counted.RunningMembers = append(counted.RunningMembers, EpicMember{WorkItemID: id, Title: f.title(id, "")})
		case f.ready[id]:
			counted.Ready++
			counted.readyMembers = append(counted.readyMembers, id)
		default:
			counted.Waiting++
		}
	}
	return counted
}

// progressProblems is what is wrong with the progress of the open epics: an epic
// whose progress cannot be read or is missing, a call whose result cannot be
// known, and an item in more than one epic.
func (f epicFacts) progressProblems(runs Runs, files string) []string {
	var says []string
	shared := map[string]bool{}
	for _, epic := range f.record.OpenEpics() {
		id := epic.WorkItemID
		for _, item := range f.view.Items(epic) {
			holders := f.view.Holders(item)
			if len(holders) < 2 || shared[item] {
				continue
			}
			shared[item] = true
			var names, ends, removes []string
			for _, holder := range holders {
				names = append(names, f.name(holder.WorkItemID, ""))
				ends = append(ends, "yoyo epic end "+holder.WorkItemID)
				removes = append(removes, fmt.Sprintf("yoyo epic remove %s %s --words <text>", holder.WorkItemID, item))
			}
			says = append(says, fmt.Sprintf("%s is in more than one open epic, so it does not start: %s. To settle it, end all but one: %s; or take it out of all but one: %s",
				f.name(item, ""), strings.Join(names, ", "), strings.Join(ends, ", or "), strings.Join(removes, ", or ")))
		}
		if why := f.view.Unreadable(epicprogress.Of(epic)); why != "" {
			says = append(says, fmt.Sprintf("Nothing starts in %s, because its progress cannot be read (%s; the files are %s). To begin it again: yoyo epic end %s, then yoyo epic start %s",
				f.name(id, ""), why, files, id, id))
			continue
		}
		for _, reserved := range f.view.UnknownResults(epicprogress.Of(epic)) {
			if reserved.JudgedAPiece() {
				continue
			}
			if why, refused := reserved.Result.Refusal(); refused {
				says = append(says, fmt.Sprintf("In %s, the answer to %s, written down at %s before it was made, was refused, so nothing of it was kept: %s. It is not sent again until the %s decides.",
					f.name(id, ""), reserved.For, localMoment(reserved.At), singleLine(why, maxEpicReasonBytes), reserved.UnknownReportFor().Title()))
				continue
			}
			says = append(says, fmt.Sprintf("In %s, the result of %s, written down at %s before it was made, cannot be known: %s. The development manager decides.",
				f.name(id, ""), reserved.For, localMoment(reserved.At), singleLine(reserved.Result.Says, maxEpicReasonBytes)))
		}
		older, err := f.olderRuns(runs, epic)
		switch {
		case err != nil:
			says = append(says, fmt.Sprintf("Whether the progress of %s is missing could not be told: %s", f.name(id, ""), singleLine(err.Error(), maxEpicReasonBytes)))
		case older > 0:
			says = append(says, fmt.Sprintf("The progress of %s is missing: %s of it %s older than anything kept in %s. The files were removed, or the runs are from while epic mode was off.",
				f.name(id, ""), count(older, "run"), areOrIs(older), files))
		}
	}
	return says
}

func areOrIs(count int) string {
	if count == 1 {
		return "is"
	}
	return "are"
}

// olderRuns counts the runs of the epic's items, made since each was in it, that
// are older than anything kept of its progress. Which pieces joined an epic is
// kept only there, so the members are what is asked about.
func (f epicFacts) olderRuns(runs Runs, epic epicscope.Epic) (int, error) {
	listing, can := runs.(itemRuns)
	if !can {
		return 0, nil
	}
	older := 0
	for _, member := range epic.Members {
		recorded, err := listing.Runs(member.WorkItemID)
		if err != nil {
			return 0, err
		}
		for _, run := range recorded {
			if !run.StartedAt.Before(member.AddedAt) && f.view.Precedes(epicprogress.Of(epic), run.RunID, run.StartedAt) {
				older++
			}
		}
	}
	return older, nil
}

// waitsOutside is each member that has not started and waits for an unfinished
// item in no open epic.
func (f epicFacts) waitsOutside() []string {
	unfinished := make(map[string]struct{}, len(f.items))
	for id := range f.items {
		if !f.done(id) {
			unfinished[id] = struct{}{}
		}
	}
	var says []string
	for _, epic := range f.record.Epics {
		if !epic.Open() {
			continue
		}
		for _, id := range f.view.Items(epic) {
			if f.done(id) || f.running[id] {
				continue
			}
			for _, on := range f.items[id].WaitingOn(unfinished) {
				if f.done(on) || f.inside(on) || f.isOpenEpic(on) {
					continue
				}
				says = append(says, fmt.Sprintf("%s waits for %s, which is not in an epic you named. To add it: yoyo epic add %s %s",
					f.name(id, ""), f.name(on, ""), epic.WorkItemID, on))
			}
		}
	}
	return says
}

// sharedWithMembers says, for a run epic mode holds, each unfinished member of
// an open epic that names files the held item names too, and which files: the
// scheduler starts such a member past the held run rather than behind it, and
// the held run is brought up to date with the member's change when it goes on
// (orchestrator's takeOutsideEpics). Files are read as the scheduler reads them
// (protectedpath.Set.Writable), so a design both items answer to is not one.
// It is empty where the item shares no file with any member.
func (f epicFacts) sharedWithMembers(id string) string {
	held := f.writable(f.items[id])
	if len(held) == 0 {
		return ""
	}
	var said []string
	seen := map[string]bool{id: true}
	for _, epic := range f.record.Epics {
		if !epic.Open() {
			continue
		}
		for _, member := range f.view.Items(epic) {
			if seen[member] || f.done(member) {
				continue
			}
			seen[member] = true
			if shared := surface.AllShared(f.writable(f.items[member]), held); len(shared) > 0 {
				said = append(said, fmt.Sprintf("%s, in epic %s, over %s", f.name(member, ""), f.name(epic.WorkItemID, ""), strings.Join(shared, ", ")))
			}
		}
	}
	if len(said) == 0 {
		return ""
	}
	return " It shares files with " + strings.Join(said, "; and with ") +
		". Each of those starts without waiting for it, and it is brought up to date with their changes when it goes on." + f.toAdd(id)
}

// writable is the files an item's run could change, as the scheduler reads them.
// The texts are the ones a grant is honoured from (orchestrator's grantEvidence).
func (f epicFacts) writable(item beads.WorkItem) []string {
	item = item.WithText()
	named := surface.Of(item)
	if len(named) == 0 {
		return nil
	}
	return f.protected.Writable(named, protectedpath.Grants(item.Title, item.Description, item.Design, item.AcceptanceCriteria))
}

// toAdd is the commands that add an item, in words, and nothing where none would.
func (f epicFacts) toAdd(id string) string {
	commands := f.addCommands(id)
	if len(commands) == 0 {
		return ""
	}
	return " To add it: " + strings.Join(commands, ", or ")
}

// addCommands is the command that adds an item: to the open epic it is below in
// the tracker, and otherwise to any of the open ones. With none open there is no
// command that would.
func (f epicFacts) addCommands(id string) []string {
	seen := map[string]bool{}
	for above := id; above != "" && !seen[above]; above = f.items[above].DecomposedFrom() {
		seen[above] = true
		if f.isOpenEpic(above) {
			return []string{fmt.Sprintf("yoyo epic add %s %s", above, id)}
		}
	}
	var commands []string
	for _, epic := range f.record.Epics {
		if epic.Open() {
			commands = append(commands, fmt.Sprintf("yoyo epic add %s %s", epic.WorkItemID, id))
		}
	}
	return commands
}

// title is the item's title, or that it has none here: an item is never shown
// as a bare identifier.
func (f epicFacts) title(id, recorded string) string {
	for _, title := range []string{f.items[id].Title, recorded} {
		if said := singleLine(title, maxCitedTitleBytes); said != "" {
			return said
		}
	}
	switch {
	case f.gone(id):
		return notInTracker
	case !f.readable:
		return "its title could not be read"
	default:
		return untitledWorkItem
	}
}

// name is "TITLE (ID)".
func (f epicFacts) name(id, recorded string) string {
	return f.title(id, recorded) + " (" + id + ")"
}

func earliest(current *time.Time, other time.Time) *time.Time {
	if current != nil && !other.Before(*current) {
		return current
	}
	return &other
}

// everyEpicEnded is what status and the dashboard say in epic mode with no
// epic open.
const everyEpicEnded = "Every epic you named has ended."

// RenderEpics is the mode and what it holds out, printed under the four lines. Its words carry commands,
// so work items are named in them already and are not cited again.
func (s Standing) RenderEpics() string {
	if s.Epics == nil {
		return ""
	}
	e := s.Epics
	var rendered strings.Builder
	rendered.WriteString("Mode: " + e.modeSays() + "\n")
	if e.Mode == epicscope.ModeEpic {
		if len(e.Open) == 0 {
			rendered.WriteString("  " + everyEpicEnded + "\n")
		}
		for _, epic := range e.Open {
			fmt.Fprintf(&rendered, "  Open epic: %s (%s)", epic.Title, epic.WorkItemID)
			if e.ItemsProblem == "" {
				rendered.WriteString(" — " + epic.membersSays())
			}
			rendered.WriteString("\n" + epic.render())
		}
		for _, epic := range e.Ended {
			fmt.Fprintf(&rendered, "  Ended epic: %s (%s), as it stood when you ended it\n%s", epic.Title, epic.WorkItemID, epic.render())
		}
		if e.ItemsProblem == "" {
			fmt.Fprintf(&rendered, "  Ready items held out: %d%s\n", e.ItemsHeldOut, sinceSaid(e.ItemsHeldOutSince))
		} else {
			fmt.Fprintf(&rendered, "%sthe members and the items held out could not be counted: %s\n", partialRead, e.ItemsProblem)
		}
		if e.SuggestionsProblem == "" {
			fmt.Fprintf(&rendered, "  Items suggested during an open epic, which start nothing: %d\n", e.Suggestions)
		} else {
			fmt.Fprintf(&rendered, "%sthe items suggested during an epic could not be counted: %s\n", partialRead, e.SuggestionsProblem)
		}
		if e.NotStartedProblem == "" {
			fmt.Fprintf(&rendered, "  Role passes not started: %d%s\n", e.PassesNotStarted, sinceSaid(e.PassesNotStartedSince))
		} else {
			fmt.Fprintf(&rendered, "%swhat was not started could not be read: %s\n", partialRead, e.NotStartedProblem)
		}
		if e.NotStartedProblem == "" {
			rendered.WriteString(renderHeldDocuments(e.HeldDocuments))
		}
	}
	if e.Mode == epicscope.ModeEpic {
		rendered.WriteString(e.renderFactoryWide())
	}
	listed, further := bound(len(e.Problems))
	if e.Mode == "" && e.NotStartedProblem != "" {
		fmt.Fprintf(&rendered, "%swhat was not started could not be read: %s\n", partialRead, e.NotStartedProblem)
	}
	for _, problem := range e.Problems[:listed] {
		fmt.Fprintf(&rendered, "  %s\n", problem)
	}
	rendered.WriteString(remainder(further, "problem"))
	return rendered.String()
}

// RenderEpicStanding is where one named epic stands and what it waits for, in the
// lines status prints under that epic, and empty where the epic is not among those
// read.
func (s Standing) RenderEpicStanding(id string) string {
	if s.Epics == nil {
		return ""
	}
	if at := slices.IndexFunc(s.Epics.Open, func(epic OpenEpic) bool { return epic.WorkItemID == id }); at >= 0 {
		return s.Epics.Open[at].render()
	}
	if at := slices.IndexFunc(s.Epics.Ended, func(epic EndedEpic) bool { return epic.WorkItemID == id }); at >= 0 {
		return s.Epics.Ended[at].render()
	}
	return ""
}

func sinceSaid(since *time.Time) string {
	if since == nil {
		return ""
	}
	return ", since " + localMoment(*since)
}
