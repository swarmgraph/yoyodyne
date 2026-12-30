package readmodel

// The Blocked list in groups, worked out once for every surface.
//
// The Blocked list is the problems of kind blocked (problems.go), less the
// reports not yet handled. The dashboard design's section on the Blocked list
// in groups (docs/designs/dashboard-design.md) puts each of its entries in
// exactly one group, by who or what it waits on: what the operator can move now
// first, each with the step he can take; then each role; then other work; then
// faults in the harness; and, while epic mode is on, work outside every open
// epic last, apart, and not counted as blocked. A report not yet handled is
// never blocked work: it is in the list of reports not yet handled
// (GroupReports), with groups and a count of its own, unless the operator owns
// it and has a step to take. The dashboard and `yoyo status` show these groups
// as they are here and group nothing themselves.
//
// Who an entry waits on is the ownership registry's answer the entry carries;
// whether its work item is outside the open epics is the start rule's answer
// (maystart.Decision.Outside), asked through the standing's epic records; and
// whether a role's pass will start for it while epic mode is on is the list of
// epic events (EpicWakeEvents). None of the three is decided here.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// The groups' keys, in the order the list shows them. A program manager's
// group is keyed by its instance after BlockedProgramManager and a colon, and
// a group for any other mover by the mover after BlockedMover and a colon.
const (
	BlockedYours              = "yours"
	BlockedProductManager     = "product-manager"
	BlockedArchitect          = "architect"
	BlockedDevelopmentManager = "development-manager"
	BlockedProgramManager     = "program-manager"
	BlockedMover              = "mover"
	BlockedOtherWork          = "other-work"
	BlockedHarnessFault       = "harness-fault"
	BlockedOutside            = "outside"
)

// The words the groups are shown with, worded once here so the page and the
// terminal say the same.
const (
	blockedYoursName       = "Waiting on you"
	blockedNothingYours    = "Nothing waits on you"
	blockedOtherWorkName   = "Waiting on other work"
	blockedFaultName       = "Waiting on a fault in the harness"
	blockedOutsideName     = "Outside the open epics"
	BlockedOutsideSays     = "Nothing here starts until it is added to an open epic, or epic mode is turned off."
	BlockedNoStepSays      = "This names you, but offers no step you can take; the harness has to be fixed"
	blockedOtherWorkSays   = "Each waits on another item that is not finished."
	blockedHarnessFaultSay = "Each is the harness's to fix, or names you without offering a step."
	// ReportsName heads the list of reports not yet handled, and
	// ReportsOutsideSays is the sentence its group outside the open epics
	// carries.
	ReportsName        = "Reports not yet handled"
	ReportsOutsideSays = "These start no pass while epic mode is on: each names no work in an open epic and is not critical. They are read when epic mode is turned off, or when what they name joins an open epic."
)

// NotWokenSays is the sentence on an entry inside an open epic that its owner
// names a role for and that nothing will start the role's pass for.
func NotWokenSays(role Mover) string {
	title := strings.TrimPrefix(role.WaitingOn(), "Waiting on ")
	return "This waits on " + title + ", but nothing will start " + title + "'s pass for it; the harness has to be fixed"
}

// BlockedGroup is one group of the Blocked list: its key, its name, the
// sentence it carries where it has one, how many entries it holds, whether
// those are counted in the Blocked count, and its entries, the longest waiting
// first.
type BlockedGroup struct {
	Key     string         `json:"key"`
	Name    string         `json:"name"`
	Says    string         `json:"says,omitempty"`
	Count   int            `json:"count"`
	Counted bool           `json:"counted"`
	Entries []BlockedEntry `json:"entries"`
}

// Heading is the group as it is shown closed: its name and its count, or, for
// the operator's group when it is empty, that nothing waits on him.
func (g BlockedGroup) Heading() string {
	if g.Key == BlockedYours && g.Count == 0 {
		return blockedNothingYours
	}
	return fmt.Sprintf("%s: %d", g.Name, g.Count)
}

// BlockedEntry is one entry of a group: the identity of the problem it is
// (Problem.Identity), the step the operator can take on an entry of his group,
// and on an entry that names him and offers no step, the sentence saying so.
// Decision is the key of the decision the dashboard's decisions window
// approves, declines, or asks about (OperatorDecision.Key), on an entry of his
// that is one; WaitsOn is the unfinished item an entry waiting on other work
// waits for. NotWoken is the sentence on an entry inside an open epic whose
// role no pass will start for (NotWokenSays). Critical marks a critical report
// in the list of reports not yet handled.
type BlockedEntry struct {
	Identity string        `json:"identity"`
	Step     *OperatorStep `json:"step,omitempty"`
	NoStep   string        `json:"no_step,omitempty"`
	NotWoken string        `json:"not_woken,omitempty"`
	Critical bool          `json:"critical,omitempty"`
	Decision string        `json:"decision,omitempty"`
	WaitsOn  string        `json:"waits_on,omitempty"`
	// Serves is each passage the notes of the entry's work item say it serves,
	// on an entry of the operator's (NameServedPassages).
	Serves []ServedPassage `json:"serves,omitempty"`
	// OnItemRow is an entry about one work item that the list of work items
	// holds as unfinished (MarkItemEntries): the item's row and card carry it,
	// so the dashboard leaves it out of Waiting on a decision. The group's own
	// count and what `yoyo status` prints still hold it.
	OnItemRow bool `json:"on_item_row,omitempty"`
}

// ServedPassage is one passage a work item serves, as its notes record it
// (goal.PassagesIn).
type ServedPassage struct {
	Document string `json:"document"`
	Passage  string `json:"passage"`
	Revision int    `json:"revision"`
}

// NameServedPassages puts on each entry of the operator's the passages its work
// item serves, so the page for a document can open them from the list of what
// waits on him.
func (s *Standing) NameServedPassages(items []beads.WorkItem) {
	about := map[string]string{}
	for _, problem := range s.Problems {
		about[problem.Identity] = problem.Entry.WorkItemID
	}
	notes := func(id string) string {
		for _, item := range items {
			if id != "" && item.ID == id {
				return item.WithText().Notes
			}
		}
		return ""
	}
	for _, group := range s.BlockedGroups {
		if group.Key != BlockedYours {
			continue
		}
		for at := range group.Entries {
			group.Entries[at].Serves = nil
			for _, line := range goal.PassagesIn(notes(about[group.Entries[at].Identity])) {
				group.Entries[at].Serves = append(group.Entries[at].Serves, ServedPassage(line))
			}
		}
	}
}

// MarkItemEntries marks each entry of a group other than the operator's that is
// about one unfinished work item the standing's list of work items holds. With
// no list read, no entry is marked, so none is left out for a row nobody can
// see. An entry about a finished item is not marked, because its row says only
// that it is finished, and neither is one that only names an item: a proposed
// document change or a report, with the item its writer was working on, and an
// act asked for by a report rather than by the item's own stopped run.
func (s *Standing) MarkItemEntries() {
	if s.WorkItems == nil || s.WorkItems.Problem != "" {
		return
	}
	rows := map[string]bool{}
	for _, row := range s.WorkItems.Unfinished().Items {
		rows[row.ID] = true
	}
	about := map[string]string{}
	for _, problem := range s.Problems {
		switch action := problem.Entry.OperatorAction; problem.Entry.Kind {
		case AttentionOperatorAction:
			if action == nil || action.RunID == "" {
				continue
			}
			fallthrough
		case AttentionCarriedItem, AttentionHeldWork, AttentionHumanGate, AttentionProductDecision, AttentionLaneHumanBlock,
			AttentionOwedStep, AttentionPublication, AttentionCapacityBlocked:
			about[problem.Identity] = problem.Entry.WorkItemID
		}
	}
	for _, group := range s.BlockedGroups {
		for at := range group.Entries {
			group.Entries[at].OnItemRow = group.Key != BlockedYours && rows[about[group.Entries[at].Identity]]
		}
	}
}

// OperatorStep is what the operator can do about one entry, in one of two
// forms. A command is the command to type, whole, and what it does; where the
// entry asks for an act no command takes, such as putting a file in place by
// hand, Command is empty and Does says the act. A question is every answer the
// harness accepts, each with the command that gives it and what it causes.
type OperatorStep struct {
	Command  string       `json:"command,omitempty"`
	Does     string       `json:"does,omitempty"`
	Question string       `json:"question,omitempty"`
	Answers  []StepAnswer `json:"answers,omitempty"`
}

// StepAnswer is one answer a question takes.
type StepAnswer struct {
	// Answer is the answer in words, and empty where the question's own words
	// say what each command answers.
	Answer  string `json:"answer,omitempty"`
	Command string `json:"command"`
	Causes  string `json:"causes,omitempty"`
}

// Lines is the step as a terminal prints it, one line to the command or to
// each answer.
func (s OperatorStep) Lines() []string {
	if s.Question == "" {
		if s.Command == "" {
			return []string{"What you can do: " + s.Does}
		}
		return []string{"Type `" + s.Command + "`: " + s.Does}
	}
	lines := []string{"It asks: " + s.Question}
	for _, answer := range s.Answers {
		line := "To answer " + answer.Answer + ", type `" + answer.Command + "`"
		if answer.Answer == "" {
			// A finding's own words name what each command answers.
			line = "Type `" + answer.Command + "`"
		}
		if answer.Causes != "" {
			line += ": " + answer.Causes
		}
		lines = append(lines, line)
	}
	return lines
}

// EpicScope is what the grouping needs of epic mode: whether it is on, the open
// epics, whether a work item is outside every one of them, and the events that
// start a role's pass.
type EpicScope struct {
	On        bool
	OpenEpics []string
	// Outside answers for one work item, from the start rule.
	Outside func(workItemID string) bool
	// Events is the list of epic events owed now (EpicWakeEvents): while epic
	// mode is on, a role's pass starts only for one of these.
	Events []epicwake.Event
	// Paced is the harness's record of pacing those events (internal/epicwake),
	// by event key: which role each event is with now and whether its passes
	// have run out. An event the record does not hold yet is with the role it
	// is owed to.
	Paced map[string]epicwake.Kept
}

// Wakes reports whether, while epic mode is on, the role's pass will start for
// an entry: the list of epic events holds an event for that role about the
// entry's work item, or about its report. An event is for the role the pacing
// record has it with now: once the passes of the role it is owed to end
// without settling it, it moves up to the Lead Product Manager, and once hers
// do too it is put on status and wakes nobody (epicwake.PassesBeforeMoving),
// so a role whose passes for it have run out is not woken for it. A document
// kept waiting for the epics wakes its writer about the document, not about the
// members its event lists for the pass to read, so it wakes no role for an
// entry. With epic mode off every role's pass runs on its schedule, so every
// role is woken.
func (s EpicScope) Wakes(role Mover, workItemID, reportID string) bool {
	if !s.On {
		return true
	}
	for _, event := range s.Events {
		with := event.Role
		if paced, kept := s.Paced[event.Key]; kept {
			if paced.Raised != nil {
				continue
			}
			with = paced.Role
		}
		if MoverOf(with) != role {
			continue
		}
		if reportID != "" && event.Report == reportID {
			return true
		}
		if workItemID == "" || strings.HasPrefix(event.Key, epicwake.HeldDocumentEvent) {
			continue
		}
		if slices.Contains(event.Items, workItemID) {
			return true
		}
		for _, naming := range event.Namings {
			if naming.WorkItemID == workItemID {
				return true
			}
		}
	}
	return false
}

// wakesFor is whether the pass an entry's owner stands for will start for it:
// a program manager is woken for nothing while epic mode is on, because the
// events it would owe go to the Lead Product Manager, so its entries are hers
// where she is woken for them. It answers with the role whose group the entry
// goes to.
func (s EpicScope) wakesFor(entry Attention, reportID string) (Mover, bool) {
	if entry.Mover == MoverProgramManager && s.On {
		return MoverProductManager, s.Wakes(MoverProductManager, entry.WorkItemID, reportID)
	}
	return entry.Mover, s.Wakes(entry.Mover, entry.WorkItemID, reportID)
}

// epicScopeOf is the scope a standing's epic records give, and an empty one
// where epic mode is off, could not be read, or nothing can ask the start rule.
// The reports are the pile as the standing read it, for the list of epic
// events.
func epicScopeOf(epics *Epics, records EpicRecords, reports []report.Report, handlings []report.Handling) EpicScope {
	if epics == nil || epics.Mode != epicscope.ModeEpic || records == nil {
		return EpicScope{}
	}
	scope := EpicScope{On: true}
	if epics.read {
		scope.Events = EpicWakeEvents(epics, epics.record, epics.view, reports, handlings)
	}
	if paced, readable := records.(EpicWakesPaced); readable {
		// Where the pacing record cannot be read, each event is taken to be with
		// the role it is owed to; the epics' problems already say it could not be
		// read (EpicWakesRaised).
		if kept, err := paced.Paced(); err == nil {
			scope.Paced = make(map[string]epicwake.Kept, len(kept))
			for _, event := range kept {
				scope.Paced[event.Key] = event
			}
		}
	}
	for _, epic := range epics.Open {
		scope.OpenEpics = append(scope.OpenEpics, epic.WorkItemID)
	}
	asked := map[string]bool{}
	scope.Outside = func(item string) bool {
		outside, seen := asked[item]
		if !seen {
			// A run of the item is what epic mode holds out, and continuing one is
			// a path no epic's budget refuses, so the answer is about membership.
			outside = records.MayStart(maystart.Run(maystart.ContinueRun, item)).Outside
			asked[item] = outside
		}
		return outside
	}
	return scope
}

// GroupBlocked is the Blocked list in groups, from the problems list and the
// epic scope. The operator's group is always present; every other group is
// present only where it holds an entry.
func GroupBlocked(problems []Problem, scope EpicScope) []BlockedGroup {
	yours := BlockedGroup{Key: BlockedYours, Name: blockedYoursName, Counted: true, Entries: []BlockedEntry{}}
	var keys []string
	groups := map[string]*BlockedGroup{}
	add := func(key, name, says string, counted bool, entry BlockedEntry) {
		group, seen := groups[key]
		if !seen {
			group = &BlockedGroup{Key: key, Name: name, Says: says, Counted: counted}
			groups[key] = group
			keys = append(keys, key)
		}
		group.Entries = append(group.Entries, entry)
	}
	for _, problem := range problems {
		if problem.Kind != ProblemBlocked {
			continue
		}
		entry := problem.Entry
		if scope.On && isOpenEpic(scope, entry.WorkItemID) && !entry.Mover.IsOperator() {
			// An open epic carries no work of its own: its members are its work.
			continue
		}
		listed := BlockedEntry{Identity: problem.Identity}
		if entry.Mover.IsOperator() {
			if step, ok := entry.OperatorStep(); ok {
				listed.Step = &step
				listed.Decision = entry.decisionKey()
				yours.Entries = append(yours.Entries, listed)
				continue
			}
			// The design tests a fault in the harness before work outside the
			// open epics, so a fault is never hidden in the uncounted group.
			listed.NoStep = BlockedNoStepSays
			add(BlockedHarnessFault, blockedFaultName, blockedHarnessFaultSay, true, listed)
			continue
		}
		if IsUnhandledReport(entry) {
			// A report not yet handled is not blocked work (GroupReports).
			continue
		}
		if heldOnOtherWork(entry) {
			listed.WaitsOn = entry.HeldWork.WaitsOn
		}
		if entry.Ownership.NeedsHand() {
			// A role's decision that needs the operator's hand moves when he
			// types, not when the role's pass starts. A document waiting only on
			// his approval is put to him with its step, in his group, which is
			// the summary's "Needs your decision" on the dashboard; the decision
			// stays the role's. Any other is never put outside the open epics,
			// where the summary and the needs-a-human line would leave it out,
			// nor called a fault for want of a pass: it stays under the role
			// that decided it, counted.
			if step, ok := entry.handStep(); ok {
				listed.Step = &step
				yours.Entries = append(yours.Entries, listed)
				continue
			}
			key, name, says := blockedGroupOf(entry)
			add(key, name, says, true, listed)
			continue
		}
		if scope.On && scope.Outside != nil && entry.WorkItemID != "" && !isOpenEpic(scope, entry.WorkItemID) && scope.Outside(entry.WorkItemID) {
			add(BlockedOutside, blockedOutsideName, BlockedOutsideSays, false, listed)
			continue
		}
		key, name, says := blockedGroupOf(entry)
		if scope.On && roleGroup(key) {
			// While epic mode is on, an entry is under a role only where the
			// list of epic events starts that role's pass for it.
			if role, woken := scope.wakesFor(entry, ""); woken {
				if role != entry.Mover {
					key, name, says = BlockedProductManager, role.WaitingOn(), ""
				}
			} else if entry.WorkItemID != "" {
				// Inside an open epic and woken for by nobody: nobody will move
				// it, which is the harness's to fix.
				listed.NotWoken = NotWokenSays(entry.Mover)
				key, name, says = BlockedHarnessFault, blockedFaultName, blockedHarnessFaultSay
			} else {
				add(BlockedOutside, blockedOutsideName, BlockedOutsideSays, false, listed)
				continue
			}
		}
		add(key, name, says, true, listed)
	}
	yours.Count = len(yours.Entries)
	grouped := []BlockedGroup{yours}
	for _, key := range blockedOrder(keys) {
		group := *groups[key]
		group.Count = len(group.Entries)
		grouped = append(grouped, group)
	}
	return grouped
}

// roleGroup reports a group of the Blocked list for a role whose pass epic
// mode starts only for an event: the Lead Product Manager's, the architect's,
// the development manager's, or a program manager's, whose events go to the
// Lead Product Manager.
func roleGroup(key string) bool {
	switch {
	case key == BlockedProductManager, key == BlockedArchitect, key == BlockedDevelopmentManager:
		return true
	}
	return key == BlockedProgramManager || strings.HasPrefix(key, BlockedProgramManager+":")
}

// IsUnhandledReport reports an entry that is a report not yet handled, or the
// pile of them, and not the operator's: the list of reports not yet handled
// holds it, never the Blocked list. One the operator owns stays in the Blocked
// list, where it is a decision he owes or a fault in the harness.
func IsUnhandledReport(entry Attention) bool {
	return (entry.Kind == AttentionAddressedReport || entry.Kind == AttentionReports) && !entry.Mover.IsOperator()
}

// GroupReports is the list of reports not yet handled in groups, from the
// problems list and the epic scope: one group for each role a report is for,
// the Lead Product Manager's first and holding every report addressed to no
// role, and, while epic mode is on, every report no role's pass will start for
// last, apart, and not counted. A critical report starts a pass of the role it
// is for whatever it names, so it is always under that role. Within a group
// critical reports come first, then the rest, the longest waiting first.
func GroupReports(problems []Problem, scope EpicScope) []BlockedGroup {
	var keys []string
	groups := map[string]*BlockedGroup{}
	for _, problem := range problems {
		if problem.Kind != ProblemBlocked || !IsUnhandledReport(problem.Entry) {
			continue
		}
		entry := problem.Entry
		reportID := ""
		critical := false
		if entry.Report != nil {
			reportID = entry.Report.ID
			critical = entry.Report.Severity == report.SeverityCritical
		}
		listed := BlockedEntry{Identity: problem.Identity, Critical: critical}
		key, name, says, counted := reportGroupOf(entry)
		if scope.On && !critical {
			if _, woken := scope.wakesFor(entry, reportID); !woken || reportID == "" {
				key, name, says, counted = BlockedOutside, blockedOutsideName, ReportsOutsideSays, false
			}
		}
		group, seen := groups[key]
		if !seen {
			group = &BlockedGroup{Key: key, Name: name, Says: says, Counted: counted}
			groups[key] = group
			keys = append(keys, key)
		}
		group.Entries = append(group.Entries, listed)
	}
	grouped := []BlockedGroup{}
	for _, key := range blockedOrder(keys) {
		group := *groups[key]
		slices.SortStableFunc(group.Entries, func(a, b BlockedEntry) int {
			switch {
			case a.Critical == b.Critical:
				return 0
			case a.Critical:
				return -1
			}
			return 1
		})
		group.Count = len(group.Entries)
		grouped = append(grouped, group)
	}
	return grouped
}

// reportGroupOf is the group of the list of reports a report goes to by the
// owner it carries: the role it is for, the Lead Product Manager where it is
// for none.
func reportGroupOf(entry Attention) (key, name, says string, counted bool) {
	switch entry.Mover {
	case MoverProductManager, MoverUnnamed, "":
		return BlockedProductManager, reportsFor(MoverProductManager), "", true
	case MoverArchitect:
		return BlockedArchitect, reportsFor(MoverArchitect), "", true
	case MoverDevelopmentManager:
		return BlockedDevelopmentManager, reportsFor(MoverDevelopmentManager), "", true
	case MoverProgramManager:
		return BlockedProgramManager, "For a program manager", "", true
	}
	return BlockedMover + ":" + string(entry.Mover), reportsFor(entry.Mover), "", true
}

// reportsFor is the name of the group of reports for one owner: "For the
// architect".
func reportsFor(mover Mover) string {
	return "For " + strings.TrimPrefix(mover.WaitingOn(), "Waiting on ")
}

func isOpenEpic(scope EpicScope, item string) bool {
	for _, epic := range scope.OpenEpics {
		if item != "" && epic == item {
			return true
		}
	}
	return false
}

// blockedGroupOf is the group an entry that is not in the operator's group and
// not outside the open epics goes to, by the owner it carries.
func blockedGroupOf(entry Attention) (key, name, says string) {
	switch {
	case entry.Mover == MoverHarness && !heldOnOtherWork(entry), entry.Mover == MoverUnnamed:
		return BlockedHarnessFault, blockedFaultName, blockedHarnessFaultSay
	case heldOnOtherWork(entry):
		return BlockedOtherWork, blockedOtherWorkName, blockedOtherWorkSays
	case entry.Mover == MoverProductManager:
		return BlockedProductManager, entry.Mover.WaitingOn(), ""
	case entry.Mover == MoverArchitect:
		return BlockedArchitect, entry.Mover.WaitingOn(), ""
	case entry.Mover == MoverDevelopmentManager:
		return BlockedDevelopmentManager, entry.Mover.WaitingOn(), ""
	case entry.Mover == MoverProgramManager:
		instance := programManagerInstance(entry)
		if instance == "" {
			return BlockedProgramManager, "Waiting on a program manager the record does not name", ""
		}
		return BlockedProgramManager + ":" + instance, "Waiting on the program manager " + instance, ""
	}
	return BlockedMover + ":" + string(entry.Mover), entry.Mover.WaitingOn(), ""
}

// heldOnOtherWork reports an entry held by other work that is not finished:
// stopped work the development manager decided to wait on admitted work for.
func heldOnOtherWork(entry Attention) bool {
	return entry.Kind == AttentionHeldWork && entry.HeldWork != nil && entry.HeldWork.Awaiting == HeldAwaitingWork
}

// programManagerInstance is the program manager instance an entry's record
// names, and empty where it names none.
func programManagerInstance(entry Attention) string {
	switch {
	case entry.LaneHumanBlock != nil:
		return entry.LaneHumanBlock.Agent
	case entry.Concern != nil:
		return entry.Concern.Agent
	case entry.DocumentApproval != nil:
		return entry.DocumentApproval.Agent
	}
	return ""
}

// blockedOrder is the groups' keys in the order the design lists them, each
// program manager's and each other mover's in the order they were met, which
// is the order of their longest waiting entry.
func blockedOrder(keys []string) []string {
	rank := func(key string) int {
		switch {
		case key == BlockedProductManager:
			return 1
		case key == BlockedArchitect:
			return 2
		case key == BlockedDevelopmentManager:
			return 3
		case key == BlockedProgramManager, strings.HasPrefix(key, BlockedProgramManager+":"):
			return 4
		case strings.HasPrefix(key, BlockedMover+":"):
			return 5
		case key == BlockedOtherWork:
			return 6
		case key == BlockedHarnessFault:
			return 7
		}
		return 8
	}
	ordered := make([]string, 0, len(keys))
	for want := 1; want <= 8; want++ {
		for _, key := range keys {
			if rank(key) == want {
				ordered = append(ordered, key)
			}
		}
	}
	return ordered
}

// BlockedCount is how many entries of the Blocked list are counted as blocked:
// every group's but the one outside the open epics.
func BlockedCount(groups []BlockedGroup) int {
	counted := 0
	for _, group := range groups {
		if group.Counted {
			counted += group.Count
		}
	}
	return counted
}

// MarkOutsideEpics marks each entry of the needs-a-human line that the
// Blocked list's groups, or the groups of reports not yet handled, put outside
// the open epics, and clears the mark on every other, so the line's counts by
// owner leave that work out.
func (s *Standing) MarkOutsideEpics() {
	outside := outsideIdentities(s.BlockedGroups)
	for identity := range outsideIdentities(s.ReportGroups) {
		outside[identity] = true
	}
	for index := range s.NeedsHuman {
		s.NeedsHuman[index].OutsideEpics = outside[string(ProblemBlocked)+":"+attentionIdentity(s.NeedsHuman[index])]
	}
}

// OutsideEpicsCount is how many entries the Blocked list put outside the open
// epics, and zero where epic mode is off.
func OutsideEpicsCount(groups []BlockedGroup) int {
	for _, group := range groups {
		if group.Key == BlockedOutside {
			return group.Count
		}
	}
	return 0
}

// ReportsCount is how many reports not yet handled the list of them counts:
// every group's but the one outside the open epics.
func ReportsCount(groups []BlockedGroup) int { return BlockedCount(groups) }

// listedIdentities is the identities of every problem a list's groups hold.
func listedIdentities(groups []BlockedGroup) map[string]bool {
	listed := map[string]bool{}
	for _, group := range groups {
		for _, entry := range group.Entries {
			listed[entry.Identity] = true
		}
	}
	return listed
}

// outsideIdentities is the identities of the problems the grouping put
// outside the open epics, so the summary leaves them out of what is blocked.
func outsideIdentities(groups []BlockedGroup) map[string]bool {
	outside := map[string]bool{}
	for _, group := range groups {
		if group.Key != BlockedOutside {
			continue
		}
		for _, entry := range group.Entries {
			outside[entry.Identity] = true
		}
	}
	return outside
}

// NamesYouWithoutStep reports an entry of the Blocked list whose owner is the
// operator and which offers him no step he can take now, or asks a question
// and offers fewer answers than it takes. It is not his to move: it is a fault
// in the harness, shown in the Blocked list's group for those, recorded as a
// broken problem, and never counted as waiting on him.
func (a Attention) NamesYouWithoutStep() bool {
	if !a.Mover.IsOperator() || problemKindOf(a) != ProblemBlocked {
		return false
	}
	_, ok := a.OperatorStep()
	return !ok
}

// backticked is a command set in backticks within a sentence.
var backticked = regexp.MustCompile("`([^`]+)`")

// OperatorStep is the step the operator can take on an entry of his, and false
// where the entry offers none he can take now, or asks a question and offers
// fewer answers than it takes. Such an entry is not his to move: it is a fault
// in the harness (docs/designs/dashboard-design.md, "Open and closed, and what
// the operator can do").
func (a Attention) OperatorStep() (OperatorStep, bool) {
	if !a.Mover.IsOperator() {
		return OperatorStep{}, false
	}
	switch a.Kind {
	case AttentionAmendment:
		if a.Amendment != nil {
			return amendmentStep(a, a.Amendment.ID), true
		}
	case AttentionAmendmentQueue:
		if a.OldestProposal != nil {
			return amendmentStep(a, a.OldestProposal.ID), true
		}
	case AttentionDocumentApproval:
		return a.documentStep()
	case AttentionConcern:
		if c := a.Concern; c != nil {
			return concernStep(*c), true
		}
	case AttentionHold:
		switch {
		case a.OperatorHold != nil:
			return OperatorStep{Command: "yoyo resume", Does: "lifts your hold, so the harness starts work again"}, true
		case a.IntakeHold != nil:
			return OperatorStep{Command: "yoyo release", Does: "releases intake, so the harness chooses ready work again"}, true
		}
	case AttentionHumanGate:
		if g := a.HumanGate; g != nil && g.Gate != "" && a.WorkItemID != "" {
			does := "records that you took the step the item keeps for a person"
			if g.Statement != "" {
				does += ": " + g.Statement
			}
			return OperatorStep{Command: GateRecordCommand(g.Gate, a.WorkItemID), Does: does}, true
		}
	case AttentionDirective:
		if a.Directive != nil {
			return OperatorStep{
				Command: "yoyo directive resolve --resolution \"<how it is settled>\" " + a.Directive.ID,
				Does:    "records how the direction is settled, and the work it pauses is pulled",
			}, true
		}
	case AttentionOperatorAction:
		if a.OperatorAction != nil && a.OperatorAction.Step != nil {
			return *a.OperatorAction.Step, true
		}
		if a.OperatorAction != nil {
			return writtenStep(a.OperatorAction.Needs)
		}
	case AttentionLaneHumanBlock:
		if a.LaneHumanBlock != nil {
			return writtenStep(a.LaneHumanBlock.Entry.What)
		}
	}
	return OperatorStep{}, false
}

// documentStep is approving or declining a document waiting for the
// operator's approval, and false for one that waits for nothing he decides.
func (a Attention) documentStep() (OperatorStep, bool) {
	d := a.DocumentApproval
	if d == nil || d.Placement != nil || d.HarnessConfirms {
		return OperatorStep{}, false
	}
	account, _ := a.Account()
	return OperatorStep{
		Question: "Approve or decline " + d.what() + "?",
		Answers: []StepAnswer{
			{Answer: "approve", Command: d.approveCommand(), Causes: account.IfApproved},
			{Answer: "decline", Command: fmt.Sprintf("%s --message \"decline %s <reason>\"", d.reach(), d.WriteID), Causes: account.IfDeclined},
		},
	}, true
}

// handStep is the step the operator takes on a role's decision that needs his
// hand and is put to him in his group: approving or declining a document the
// role wrote that waits only on his approval, as its kind's approval setting
// asks. Every other decision needing his hand offers none here and stays
// under the role that made it.
func (a Attention) handStep() (OperatorStep, bool) {
	if !a.Ownership.NeedsHand() || a.Kind != AttentionDocumentApproval {
		return OperatorStep{}, false
	}
	return a.documentStep()
}

func amendmentStep(a Attention, id string) OperatorStep {
	account, _ := a.Account()
	if a.Kind == AttentionAmendmentQueue && a.OldestProposal != nil {
		account = amendmentAccount(*a.OldestProposal, a.Ownership.ReasonSays())
	}
	return OperatorStep{
		Question: "Approve or decline the proposed change " + id + "?",
		Answers: []StepAnswer{
			{Answer: "approve", Command: "yoyo amendment approve " + id, Causes: account.IfApproved},
			{Answer: "decline", Command: "yoyo amendment decline " + id + " --reason \"<why>\"", Causes: account.IfDeclined},
		},
	}
}

// concernStep is a role's question: each answer it offers, or, where it offers
// none, the one command that takes any answer.
func concernStep(c ConcernWait) OperatorStep {
	question := c.Question
	if question == "" {
		question = "Should the " + c.Role.Title() + " go on to propose: " + c.Subject + "?"
	}
	causes := "the " + c.Role.Title() + " is told your answer and goes on from it"
	step := OperatorStep{Question: question}
	if len(c.Options) == 0 {
		step.Answers = []StepAnswer{{Answer: "it in your own words", Command: c.answerCommand(), Causes: causes}}
		return step
	}
	for _, option := range c.Options {
		step.Answers = append(step.Answers, StepAnswer{
			Answer:  "\"" + option + "\"",
			Command: fmt.Sprintf("%s --message \"answer %s %s\"", c.reach(), c.ConcernID, option),
			Causes:  causes,
		})
	}
	return step
}

// writtenStep is the step a finding or a program manager's entry asks of the
// operator in its own words. A command it sets in backticks is the command to
// type. Where it asks a question, every answer has to come with its command,
// and a question offering one command or none is a fault rather than a step.
func writtenStep(text string) (OperatorStep, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return OperatorStep{}, false
	}
	var commands []string
	for _, match := range backticked.FindAllStringSubmatch(text, -1) {
		commands = append(commands, strings.TrimSpace(match[1]))
	}
	if strings.Contains(text, "?") {
		if len(commands) < 2 {
			return OperatorStep{}, false
		}
		step := OperatorStep{Question: text}
		for _, command := range commands {
			step.Answers = append(step.Answers, StepAnswer{Command: command})
		}
		return step, true
	}
	if len(commands) > 0 {
		return OperatorStep{Command: commands[0], Does: text}, true
	}
	return OperatorStep{Does: text}, true
}

// RenderBlocked is the Blocked list as `yoyo status` prints it, and after it
// the list of reports not yet handled. A terminal cannot fold a list, so it
// prints one line for each group with its name and count, and the line for the
// work outside the open epics carries its sentence. Under the operator's group
// it prints every entry with its step; it prints the other groups' entries,
// and the reports, only where all is set, which is `yoyo status --blocked`.
func (s Standing) RenderBlocked(all bool) string {
	if s.BlockedGroups == nil {
		return ""
	}
	problems := map[string]Problem{}
	for _, problem := range s.Problems {
		problems[problem.Identity] = problem
	}
	var rendered strings.Builder
	head := fmt.Sprintf("Blocked (%d", BlockedCount(s.BlockedGroups))
	for _, group := range s.BlockedGroups {
		if !group.Counted && group.Count > 0 {
			head += fmt.Sprintf(", not counting %d outside the open epics", group.Count)
		}
	}
	rendered.WriteString(head + "):\n")
	if s.ProblemsProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.ProblemsProblem)
	}
	for _, group := range s.BlockedGroups {
		line := "  " + group.Heading()
		if group.Key == BlockedYours && group.Count > 0 {
			// Set apart in words as well as by its place, so it survives a
			// terminal that shows no colour.
			line = "  >> " + group.Heading() + " <<"
		}
		if group.Key == BlockedOutside {
			line += " — " + group.Says
		}
		rendered.WriteString(line + "\n")
		if group.Key != BlockedYours && !all {
			continue
		}
		for _, entry := range group.Entries {
			problem, found := problems[entry.Identity]
			if !found {
				continue
			}
			waiting := problem.Entry
			waiting.titles = s.Titles
			fmt.Fprintf(&rendered, "    - %s — %s\n", waiting.CitedWhat(), waiting.CitedWhose())
			if entry.Step != nil {
				for _, step := range entry.Step.Lines() {
					rendered.WriteString("      " + step + "\n")
				}
			}
			if entry.NoStep != "" {
				rendered.WriteString("      " + entry.NoStep + "\n")
			}
			if entry.NotWoken != "" {
				rendered.WriteString("      " + entry.NotWoken + "\n")
			}
		}
	}
	s.renderReportGroups(&rendered, problems, all)
	return s.Titles.Cite(rendered.String())
}

// renderReportGroups is the list of reports not yet handled as `yoyo status`
// prints it after the Blocked list: its head and count, then one line for each
// group with its name and count, the line for the reports outside the open
// epics carrying its sentence. It prints each group's reports only where all
// is set, each critical one marked so in words.
func (s Standing) renderReportGroups(rendered *strings.Builder, problems map[string]Problem, all bool) {
	if s.ReportGroups == nil {
		return
	}
	head := fmt.Sprintf("%s: %d", ReportsName, ReportsCount(s.ReportGroups))
	for _, group := range s.ReportGroups {
		if !group.Counted && group.Count > 0 {
			head += fmt.Sprintf(", not counting %d outside the open epics", group.Count)
		}
	}
	rendered.WriteString(head + "\n")
	for _, group := range s.ReportGroups {
		line := "  " + group.Heading()
		if group.Key == BlockedOutside {
			line += " — " + group.Says
		}
		rendered.WriteString(line + "\n")
		if !all {
			continue
		}
		for _, entry := range group.Entries {
			problem, found := problems[entry.Identity]
			if !found {
				continue
			}
			waiting := problem.Entry
			waiting.titles = s.Titles
			mark := ""
			if entry.Critical {
				mark = "critical: "
			}
			fmt.Fprintf(rendered, "    - %s%s — %s\n", mark, waiting.CitedWhat(), waiting.CitedWhose())
		}
	}
}
