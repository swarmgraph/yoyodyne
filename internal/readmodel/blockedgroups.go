package readmodel

// The Blocked list in groups, worked out once for every surface.
//
// The Blocked list is the problems of kind blocked (problems.go). The design
// for the Blocked list in groups (docs/designs/blocked-list-groups.md) puts
// each of its entries in exactly one group, by who or what it waits on: what
// the operator can move now first, each with the step he can take; then each
// role; then other work; then faults in the harness; and, while epic mode is
// on, work outside every open epic last, apart, and not counted as blocked.
// The dashboard and `yoyo status` show these groups as they are here and
// group nothing themselves.
//
// Who an entry waits on is the ownership registry's answer the entry carries,
// and whether its work item is outside the open epics is the start rule's
// answer (maystart.Decision.Outside), asked through the standing's epic
// records; neither is decided here.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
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
)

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
// waits for.
type BlockedEntry struct {
	Identity string        `json:"identity"`
	Step     *OperatorStep `json:"step,omitempty"`
	NoStep   string        `json:"no_step,omitempty"`
	Decision string        `json:"decision,omitempty"`
	WaitsOn  string        `json:"waits_on,omitempty"`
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
// epics, and whether a work item is outside every one of them.
type EpicScope struct {
	On        bool
	OpenEpics []string
	// Outside answers for one work item, from the start rule.
	Outside func(workItemID string) bool
}

// epicScopeOf is the scope a standing's epic records give, and an empty one
// where epic mode is off, could not be read, or nothing can ask the start rule.
func epicScopeOf(epics *Epics, records EpicRecords) EpicScope {
	if epics == nil || epics.Mode != epicscope.ModeEpic || records == nil {
		return EpicScope{}
	}
	scope := EpicScope{On: true}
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
		if heldOnOtherWork(entry) {
			listed.WaitsOn = entry.HeldWork.WaitsOn
		}
		if scope.On && scope.Outside != nil && entry.WorkItemID != "" && !isOpenEpic(scope, entry.WorkItemID) && scope.Outside(entry.WorkItemID) {
			add(BlockedOutside, blockedOutsideName, BlockedOutsideSays, false, listed)
			continue
		}
		key, name, says := blockedGroupOf(entry)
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
// Blocked list's groups put outside the open epics, and clears the mark on
// every other, so the line's counts by owner leave that work out.
func (s *Standing) MarkOutsideEpics() {
	outside := outsideIdentities(s.BlockedGroups)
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
// in the harness (docs/designs/blocked-list-groups.md, "What the operator can
// do, on each entry").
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
		if d := a.DocumentApproval; d != nil && d.Placement == nil {
			account, _ := a.Account()
			return OperatorStep{
				Question: "Approve or decline " + d.what() + "?",
				Answers: []StepAnswer{
					{Answer: "approve", Command: d.approveCommand(), Causes: account.IfApproved},
					{Answer: "decline", Command: fmt.Sprintf("%s --message \"decline %s <reason>\"", d.reach(), d.WriteID), Causes: account.IfDeclined},
				},
			}, true
		}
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

// RenderBlocked is the Blocked list as `yoyo status` prints it. A terminal
// cannot fold a list, so it prints one line for each group with its name and
// count, and the line for the work outside the open epics carries its
// sentence. Under the operator's group it prints every entry with its step;
// it prints the other groups' entries only where all is set, which is
// `yoyo status --blocked`.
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
		}
	}
	return s.Titles.Cite(rendered.String())
}
