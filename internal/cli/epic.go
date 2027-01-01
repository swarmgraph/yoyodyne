package cli

// `yoyo epic`: the operator naming the epics the factory works only on, and the
// one way the record of them is written (internal/epicscope). Every act but
// `list` is a person's, refused to a process the harness launched for a role and
// to one it started itself.
//
// What is below an epic is read from the tracker once, when the epic is named.
// Afterwards membership is the record's alone.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epiccost"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// epicCommand is one `yoyo epic` command. The list of paths and the tracker are
// its own so that a test can answer for both.
type epicCommand struct {
	paths   []maystart.PathEntry
	tracker func(configPath string) (itemLister, error)
	// standing is where the named epics stand, as status reads it, for list to
	// print under each; nil prints nothing there.
	standing func(ctx context.Context, configPath string) readmodel.Standing

	stdout, stderr io.Writer
	configPath     string
	jsonOutput     bool
	words          string
	reason         string
	product        domain.ProductID
	stateRoot      string
}

type epicOutput struct {
	Record *epicscope.Record `json:"record,omitempty"`
	// Named and TurnedOn are what start did: gave the epic a new entry, and
	// turned epic mode on.
	Named    bool `json:"named,omitempty"`
	TurnedOn bool `json:"turned_on,omitempty"`
	// NotMembers is each open item below an epic whose members start left as
	// they were, and WorkedOnAgain each other epic that turning epic mode on
	// brought back.
	NotMembers    []string `json:"not_members,omitempty"`
	WorkedOnAgain []string `json:"worked_on_again,omitempty"`
	// CameFrom is each piece still in the epic that came from the item remove took
	// out, and CameFromProblem why they could not be read.
	CameFrom        []string `json:"came_from,omitempty"`
	CameFromProblem string   `json:"came_from_problem,omitempty"`
	// Answer is the answer land or keep recorded about a document kept waiting.
	Answer *epicscope.DocumentAnswer `json:"answer,omitempty"`
	// SentBack is each event send-back gave back to the role it moved up from.
	SentBack []epicwake.Kept `json:"sent_back,omitempty"`
	Error    string          `json:"error,omitempty"`
}

func runEpic(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	command := epicCommand{paths: maystart.Paths(), stdout: stdout, stderr: stderr}
	command.tracker = func(configPath string) (itemLister, error) {
		parts, err := buildComponents(configPath)
		if err != nil {
			return nil, err
		}
		return parts.tracker(), nil
	}
	command.standing = func(ctx context.Context, configPath string) readmodel.Standing {
		return readmodel.ReadStanding(ctx, standingSources(configPath))
	}
	return command.run(ctx, args)
}

func (c epicCommand) run(ctx context.Context, args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printEpicUsage(c.stdout)
		return 0
	}
	verb := args[0]
	takes := map[string]int{"start": 1, "add": 2, "end": 1, "remove": 2, "budget": 2, "list": 0, "off": 0, "land": 1, "keep": 1, "send-back": 1}
	count, known := takes[verb]
	if !known {
		fmt.Fprintf(c.stderr, "unknown epic command %q\n\n", verb)
		printEpicUsage(c.stderr)
		return 2
	}
	flags := flag.NewFlagSet("epic "+verb, flag.ContinueOnError)
	flags.SetOutput(c.stderr)
	flags.StringVar(&c.configPath, "config", "", "configuration file path (default: the nearest project configuration)")
	flags.BoolVar(&c.jsonOutput, "json", false, "emit machine-readable JSON")
	if verb == "start" || verb == "end" || verb == "remove" || verb == "land" || verb == "keep" {
		flags.StringVar(&c.words, "words", "", "what you say with it, kept in the record")
	}
	if verb == "send-back" {
		flags.StringVar(&c.reason, "reason", "", "why it goes back, which the role is told (required)")
	}
	named, err := parseArguments(flags, args[1:])
	if err != nil {
		return 2
	}
	// start and add may also name the items outside an epic that could block a
	// member, which is what their refusal asks for.
	if many := verb == "start" || verb == "add"; many && len(named) < count || !many && len(named) != count {
		fmt.Fprintf(c.stderr, "epic %s takes %d argument(s), and was given %d\n\n", verb, count, len(named))
		printEpicUsage(c.stderr)
		return 2
	}
	if verb != "list" {
		if err := refusedUnlessAPersons("yoyo epic " + verb); err != nil {
			return c.fail(err)
		}
	}
	// Before anything is read, because it holds whatever the record says.
	if verb == "start" {
		if err := refusedUntilWired(c.paths); err != nil {
			return c.fail(err)
		}
	}
	resolved, err := loadConfiguration(c.configPath)
	if err != nil {
		return c.fail(err)
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		return c.fail(err)
	}
	c.product, c.stateRoot = resolved.Config.Product.ID, stateRoot
	if verb == "list" {
		return c.list(ctx, stateRoot)
	}
	if verb == "send-back" {
		return c.sendBack(named[0], carriesEpicWork(resolved.Config.RecurringTasks))
	}
	operator, err := epicscope.ForOperator(stateRoot, c.product)
	if err != nil {
		return c.fail(err)
	}
	operator = operator.Knowing(epicprogress.Holding(stateRoot, c.product))
	switch verb {
	case "start":
		return c.start(ctx, operator, named[0], named[1:]...)
	case "add":
		return c.add(ctx, operator, named[0], named[1:]...)
	case "remove":
		return c.remove(ctx, operator, named[0], named[1])
	case "end":
		return c.end(ctx, operator, named[0])
	case "budget":
		return c.budget(ctx, operator, named[0], named[1])
	case "land":
		return c.answerDocument(operator, named[0], epicscope.DocumentLand)
	case "keep":
		return c.answerDocument(operator, named[0], epicscope.DocumentKeep)
	default:
		return c.off(ctx, operator)
	}
}

// refusedUnlessAPersons is the refusal of a process the harness launched for a
// role, or started itself.
func refusedUnlessAPersons(verb string) error {
	const act = "a person names the epics the factory works only on"
	if err := refusedToAgentProcess(verb, act); err != nil {
		return err
	}
	if by, started := execution.StartedBy(nil); started {
		return fmt.Errorf("%s is refused from a process the harness started (%s): %s", verb, by, act)
	}
	return nil
}

// refusedUntilWired refuses epic mode while something could start without
// asking whether it may, naming each way it could.
func refusedUntilWired(paths []maystart.PathEntry) error {
	var unwired []string
	for _, path := range paths {
		if !path.Wired {
			unwired = append(unwired, "\n  "+path.Says)
		}
	}
	if len(unwired) == 0 {
		return nil
	}
	return errors.New("epic mode cannot be turned on yet: work could still start outside the epics you name, because each of these starts work without asking whether it may:" + strings.Join(unwired, ""))
}

func (c epicCommand) start(ctx context.Context, operator *epicscope.Operator, id string, also ...string) int {
	items, err := c.items(ctx)
	if err != nil {
		return c.fail(err)
	}
	epic, found := findItem(items, id)
	if !found {
		return c.fail(fmt.Errorf("the tracker has no work item %s", id))
	}
	titles := c.titlesOf(items)
	if err := c.describes(epic); err != nil {
		return c.refused(titles, err, id)
	}
	below := beads.UnfinishedBelow(id, items)
	naming := epicscope.Naming{Epic: id, From: viaCommandLine, Words: c.words, Description: epic.Description, Texts: map[string]epicscope.Text{}}
	for _, item := range below {
		naming.Members = append(naming.Members, item.ID)
		naming.Texts[item.ID] = epicscope.TextOf(item)
	}
	// An epic still open keeps its members, so starting it again only turns epic
	// mode on, and there is nothing new to follow links from.
	if !c.stillOpen(id) {
		for _, item := range also {
			added, found := findItem(items, item)
			if !found {
				return c.fail(fmt.Errorf("the tracker has no work item %s", item))
			}
			if item != id && !slices.Contains(naming.Members, item) {
				naming.Members = append(naming.Members, item)
				naming.Texts[item] = epicscope.TextOf(added)
			}
		}
		inside := append([]string{id}, naming.Members...)
		if blockers := beads.OutsideBlockers(inside, func(item string) bool { return slices.Contains(inside, item) }, items); len(blockers) > 0 {
			return c.fail(outsideRefusal(fmt.Sprintf("epic %s cannot be started", titles.Name(id)), "yoyo epic start "+id, also, blockers))
		}
	} else if len(also) > 0 {
		return c.fail(fmt.Errorf("epic %s is still open, so its members are unchanged by starting it; `yoyo epic add %s %s` adds to it", id, id, strings.Join(also, " ")))
	}
	started, err := operator.Start(naming, time.Now())
	if err != nil {
		return c.refused(titles, err, append(itemIDs(below), id)...)
	}
	// What joined is in an epic already. Where that cannot be read the act stands
	// and the record alone says what is.
	view, err := epicprogress.Read(c.stateRoot, c.product, started.Record)
	if err != nil {
		view = epicprogress.View{Record: started.Record}
	}
	entry, _ := view.Entry(epicprogress.Of(started.Epic))
	output := epicOutput{Record: &started.Record, Named: started.Named, TurnedOn: started.TurnedOn}
	if !started.Named {
		for _, item := range below {
			if !slices.Contains(view.Items(started.Epic), item.ID) {
				output.NotMembers = append(output.NotMembers, item.ID)
			}
		}
	}
	if started.TurnedOn {
		for _, other := range started.Record.OpenEpics() {
			if other.WorkItemID != id {
				output.WorkedOnAgain = append(output.WorkedOnAgain, other.WorkItemID)
			}
		}
	}
	c.settle()
	if c.jsonOutput {
		return writeJSON(c.stdout, c.stderr, output)
	}
	if started.Named {
		fmt.Fprintf(c.stdout, "named epic %s; epic mode is on\n", titles.Name(id))
	} else {
		fmt.Fprintf(c.stdout, "epic mode is on again, and epic %s is still open; its members are unchanged\n", titles.Name(id))
		if strings.TrimSpace(c.words) != "" {
			fmt.Fprintln(c.stdout, "the words you gave were not kept, because the epic's entry is unchanged")
		}
	}
	// The members are printed from what was recorded, so the two cannot differ.
	fmt.Fprintf(c.stdout, "%d member(s), the only items that may start in it:\n", len(view.Items(started.Epic)))
	for _, member := range started.Epic.Members {
		fmt.Fprintf(c.stdout, "  %s\n", titles.Name(member.WorkItemID))
	}
	for _, piece := range entry.Joined {
		if started.Epic.Has(piece.WorkItemID) || !slices.Contains(view.Items(started.Epic), piece.WorkItemID) {
			continue
		}
		fmt.Fprintf(c.stdout, "  %s, which joined it\n", titles.Name(piece.WorkItemID))
	}
	if len(output.NotMembers) > 0 {
		fmt.Fprintln(c.stdout, "open items below it that are not members, and the command that adds each:")
		for _, item := range output.NotMembers {
			if holders := view.Holders(item); len(holders) > 0 {
				fmt.Fprintf(c.stdout, "  %s: in epic %s, and can be added once that has ended: yoyo epic add %s %s\n", titles.Name(item), titles.Name(holders[0].WorkItemID), id, item)
				continue
			}
			fmt.Fprintf(c.stdout, "  %s: yoyo epic add %s %s\n", titles.Name(item), id, item)
		}
	}
	if len(output.WorkedOnAgain) > 0 {
		fmt.Fprintln(c.stdout, "also worked on again, and the command that ends each:")
		for _, other := range output.WorkedOnAgain {
			fmt.Fprintf(c.stdout, "  %s: yoyo epic end %s\n", titles.Name(other), other)
		}
	}
	return 0
}

// describes refuses to name an epic whose description is empty, because the
// check of the whole epic reads what the copied description asks and there would
// be nothing to read. It refuses no other description: no code can tell whether
// words ask for something that can be checked. An epic still open keeps the copy
// it was named with, so turning epic mode back on for it is not refused here.
func (c epicCommand) describes(epic beads.WorkItem) error {
	if strings.TrimSpace(epic.Description) != "" {
		return nil
	}
	if c.stillOpen(epic.ID) {
		return nil
	}
	return fmt.Errorf("epic %s has an empty description, so it cannot be named: when it is done, the check of the whole epic compares the work with what its description asks, and there would be nothing to compare it with. Write what the epic is for in its description, then name it again with yoyo epic start", epic.ID)
}

// stillOpen says the record holds the epic open. A record that cannot be read
// answers no, and the act that follows reads it again and refuses.
func (c epicCommand) stillOpen(epic string) bool {
	record, err := epicscope.Read(c.stateRoot, c.product)
	if err != nil {
		return false
	}
	named, found := record.Named(epic)
	return found && named.Open()
}

// outsideRefusal is a start or an add refused because open items outside the
// epic could block a member: each is named with how, and the one command that
// brings them all in as one act of the operator's
// (docs/designs/epic-mode-design.md, section 5, "An item outside the epic that
// could block a member").
func outsideRefusal(refused, command string, listed []string, blockers []beads.OutsideBlocker) error {
	var lines strings.Builder
	fmt.Fprintf(&lines, "%s while open work outside it could block a member, because nothing outside the epics you name starts:", refused)
	for _, blocker := range blockers {
		fmt.Fprintf(&lines, "\n  %s", blocker.Describe())
	}
	words := append([]string{command}, listed...)
	for _, blocker := range blockers {
		words = append(words, blocker.ID)
	}
	fmt.Fprintf(&lines, "\nthe command that brings them all in, as one act:\n  %s", strings.Join(words, " "))
	return errors.New(lines.String())
}

func (c epicCommand) add(ctx context.Context, operator *epicscope.Operator, epic string, adding ...string) int {
	// The record is the operator's word for exactly these items, so a name the
	// tracker does not have is refused rather than kept as a member that can
	// never start.
	items, err := c.items(ctx)
	if err != nil {
		return c.fail(err)
	}
	// Each item's text is copied beside it, so a piece split from it is judged
	// against what it said when you put it in.
	texts := map[string]epicscope.Text{}
	for _, item := range adding {
		added, found := findItem(items, item)
		if !found {
			return c.fail(fmt.Errorf("the tracker has no work item %s", item))
		}
		texts[item] = epicscope.TextOf(added)
	}
	titles := c.titlesOf(items)
	// What is in the epic already is read only to bound the walk; an epic that is
	// not open is refused by the act itself, with its own reason.
	if record, err := epicscope.Read(c.stateRoot, c.product); err == nil {
		if named, found := record.Named(epic); found && named.Open() {
			view, err := epicprogress.Read(c.stateRoot, c.product, record)
			if err != nil {
				return c.fail(fmt.Errorf("what is already in epic %s cannot be read, so whether these items could be blocked by work outside it cannot be known: %w", epic, err))
			}
			inside := append(append([]string{epic}, view.Items(named)...), adding...)
			if blockers := beads.OutsideBlockers(adding, func(item string) bool { return slices.Contains(inside, item) }, items); len(blockers) > 0 {
				return c.fail(outsideRefusal(fmt.Sprintf("adding to epic %s is refused", titles.Name(epic)), "yoyo epic add "+epic, adding, blockers))
			}
		}
	}
	record, err := operator.AddAll(epic, adding, texts, time.Now())
	if err != nil {
		return c.refused(titles, err, append([]string{epic}, adding...)...)
	}
	c.settle()
	if c.jsonOutput {
		return writeJSON(c.stdout, c.stderr, epicOutput{Record: &record})
	}
	for _, item := range adding {
		fmt.Fprintf(c.stdout, "%s is a member of epic %s\n", titles.Name(item), titles.Name(epic))
	}
	if !record.On() {
		fmt.Fprintln(c.stdout, "epic mode is off, so this changes nothing that starts until `yoyo epic start` turns it on")
	}
	return 0
}

func (c epicCommand) remove(ctx context.Context, operator *epicscope.Operator, epic, item string) int {
	record, err := operator.Remove(epic, item, c.words, time.Now())
	titles := c.titles(ctx)
	if err != nil {
		return c.refused(titles, err, epic, item)
	}
	c.settle()
	output := epicOutput{Record: &record}
	named, _ := record.Named(epic)
	view, err := epicprogress.Read(c.stateRoot, c.product, record)
	if err == nil {
		if why := view.Unreadable(epicprogress.Of(named)); why != "" {
			err = errors.New(why)
		}
	}
	if err != nil {
		output.CameFromProblem = err.Error()
	} else {
		entry, _ := view.Entry(epicprogress.Of(named))
		for _, piece := range entry.Joined {
			if piece.From == item && slices.Contains(view.Items(named), piece.WorkItemID) {
				output.CameFrom = append(output.CameFrom, piece.WorkItemID)
			}
		}
	}
	if c.jsonOutput {
		return writeJSON(c.stdout, c.stderr, output)
	}
	if removals := named.Removed; len(removals) > 0 && removals[len(removals)-1].WorkItemID == item && removals[len(removals)-1].KeptOut {
		fmt.Fprintf(c.stdout, "kept %s out of epic %s, with your words as your answer to the question whether it belongs there; the question leaves every list, and `yoyo epic add %s %s` still puts it in\n",
			titles.Name(item), titles.Name(epic), epic, item)
	} else {
		fmt.Fprintf(c.stdout, "took %s out of epic %s; a run under way for it waits with its work kept\n", titles.Name(item), titles.Name(epic))
	}
	if len(output.CameFrom) > 0 {
		fmt.Fprintln(c.stdout, "pieces that came from it and stay, and the command that takes each out:")
		for _, piece := range output.CameFrom {
			fmt.Fprintf(c.stdout, "  %s: yoyo epic remove %s %s --words <text>\n", titles.Name(piece), epic, piece)
		}
	}
	if output.CameFromProblem != "" {
		fmt.Fprintf(c.stdout, "which pieces came from it could not be read: %s\n", output.CameFromProblem)
	}
	return 0
}

// budget sets the limit on what an open epic may spend before it starts nothing
// new. It is the only way a limit is set or raised.
func (c epicCommand) budget(ctx context.Context, operator *epicscope.Operator, epic, amount string) int {
	limit, err := strconv.ParseFloat(strings.TrimPrefix(strings.TrimSpace(amount), "$"), 64)
	if err != nil {
		return c.fail(fmt.Errorf("%q is not an amount of US dollars, such as 25 or 12.50", amount))
	}
	record, err := operator.SetBudget(epic, limit, time.Now())
	if err != nil {
		return c.refused(c.titles(ctx), err, epic)
	}
	c.settle()
	if c.jsonOutput {
		return writeJSON(c.stdout, c.stderr, epicOutput{Record: &record})
	}
	fmt.Fprintf(c.stdout, "epic %s may spend %s in provider reported cost before nothing new starts in it; what is under way always finishes\n",
		c.titles(ctx).Name(epic), epiccost.Dollars(limit))
	fmt.Fprintln(c.stdout, "`yoyo status` shows what it has spent")
	return 0
}

// answerDocument records the operator's one answer about a confirmed document
// epic mode keeps waiting because it serves none of the open epics
// (docs/designs/design-document-upkeep.md, section 7, "Carrying out the
// operator's answer"). It answers for the write the record of what was not
// started holds now. Letting it land lifts epic mode's hold for that write
// alone: the next time the scheduler looks at the waiting documents it starts
// the publishing run with the confirmed text as it stands. Keeping it records
// the answer and asks nothing more.
func (c epicCommand) answerDocument(operator *epicscope.Operator, documentID string, choice epicscope.DocumentChoice) int {
	refusals, err := maystart.ReadRefusals(c.stateRoot, c.product)
	if err != nil {
		return c.fail(err)
	}
	index := slices.IndexFunc(refusals.Documents, func(entry maystart.RefusedDocument) bool { return entry.DocumentID == documentID })
	if index < 0 {
		if record, err := epicscope.Read(c.stateRoot, c.product); err == nil {
			if first, answered := record.LatestDocumentAnswer(documentID); answered {
				return c.fail(fmt.Errorf("document %s (%s) was already answered: %s, by %s from %s at %s, and is no longer kept waiting; a second answer is refused",
					first.DocumentID, first.WriteID, first.Says(), first.By, first.From, localTime(first.At)))
			}
		}
		return c.fail(fmt.Errorf("document %s is not kept waiting for the epics, so there is nothing to answer; `yoyo status` lists the documents that are", documentID))
	}
	waiting := refusals.Documents[index]
	record, err := operator.AnswerDocument(epicscope.DocumentAnswer{
		DocumentID: waiting.DocumentID, WriteID: waiting.WriteID, Choice: choice, Title: waiting.Title, Writer: waiting.Owner,
		By: epicscope.AnsweredBy, From: viaCommandLine, Words: c.words,
	}, time.Now())
	if err != nil {
		return c.fail(err)
	}
	answer, _ := record.DocumentAnswerFor(epicscope.DocumentWrite{DocumentID: waiting.DocumentID, WriteID: waiting.WriteID})
	c.settle()
	if c.jsonOutput {
		return writeJSON(c.stdout, c.stderr, epicOutput{Record: &record, Answer: &answer})
	}
	title := waiting.Title
	if title == "" {
		title = "a document with no title recorded"
	}
	if choice == epicscope.DocumentLand {
		fmt.Fprintf(c.stdout, "document %s (%s, %s) may land now: epic mode's hold is lifted for this one write, and its publishing run starts the next time the harness looks at the documents waiting, with the confirmed text as written\n",
			documentID, title, waiting.WriteID)
		fmt.Fprintln(c.stdout, "epic mode stays on for everything else")
		c.sayWriterTold(waiting.Owner)
		return 0
	}
	fmt.Fprintf(c.stdout, "document %s (%s, %s) is kept until epic mode ends; you are asked nothing more about it, and its writer may still tie it to a member or withdraw it\n",
		documentID, title, waiting.WriteID)
	c.sayWriterTold(waiting.Owner)
	return 0
}

// sendBack gives work about item that moved up to the Lead Product Manager, or
// from her to status as a problem, back to the role it moved up from, with the
// operator's reason and its count of passes started again (internal/epicwake).
// It writes the record of epic events, which is the harness's own, and nothing
// else: the role is woken by the harness's next look at the named epics.
func (c epicCommand) sendBack(item string, carries func(domain.AgentRole) bool) int {
	store, err := epicwake.Open(c.stateRoot, c.product, time.Now)
	if err != nil {
		return c.fail(err)
	}
	sent, err := store.SendBack(item, c.reason, epicwake.SentByOperator, carries)
	if err != nil {
		return c.fail(err)
	}
	if c.jsonOutput {
		return writeJSON(c.stdout, c.stderr, epicOutput{SentBack: sent})
	}
	for _, event := range sent {
		fmt.Fprintf(c.stdout, "sent back to the %s, with its count of passes started again: %s\n", event.Role.Title(), event.Says)
	}
	fmt.Fprintf(c.stdout, "the %s is woken for it about %d minutes after the harness next looks at the named epics, and is told your reason\n",
		sent[0].Role.Title(), int(epicwake.Gather/time.Minute))
	return 0
}

// sayWriterTold says who is told the answer, and when: the harness tells the
// conversation that wrote the document at its next look at the named epics
// (epicWakes.tellAnswers), and again at each look until it has.
func (c epicCommand) sayWriterTold(writer domain.AgentRole) {
	if writer.Valid() {
		fmt.Fprintf(c.stdout, "the %s's conversation is told your answer the next time the harness looks at the named epics\n", writer.Title())
	}
}

func (c epicCommand) end(ctx context.Context, operator *epicscope.Operator, epic string) int {
	record, err := operator.End(epic, c.words, time.Now())
	if err != nil {
		return c.refused(c.titles(ctx), err, epic)
	}
	if c.jsonOutput {
		return writeJSON(c.stdout, c.stderr, epicOutput{Record: &record})
	}
	fmt.Fprintf(c.stdout, "ended epic %s; its record is kept\n", c.titles(ctx).Name(epic))
	if record.On() {
		fmt.Fprintf(c.stdout, "epic mode is still on, with %d epic(s) open; `yoyo epic off` returns the factory to goal mode\n", len(record.OpenEpics()))
	}
	return 0
}

func (c epicCommand) off(ctx context.Context, operator *epicscope.Operator) int {
	record, err := operator.TurnOff()
	if err != nil {
		return c.fail(err)
	}
	c.settle()
	if c.jsonOutput {
		return writeJSON(c.stdout, c.stderr, epicOutput{Record: &record})
	}
	fmt.Fprintln(c.stdout, "epic mode is off; the factory works in goal mode")
	if open := record.OpenEpics(); len(open) > 0 {
		fmt.Fprintln(c.stdout, "epics still open, and the command that ends each:")
		titles := c.titles(ctx)
		for _, epic := range open {
			fmt.Fprintf(c.stdout, "  %s: yoyo epic end %s\n", titles.Name(epic.WorkItemID), epic.WorkItemID)
		}
	}
	return 0
}

func (c epicCommand) list(ctx context.Context, stateRoot string) int {
	record, err := epicscope.Read(stateRoot, c.product)
	if err != nil {
		return c.fail(err)
	}
	if c.jsonOutput {
		return writeJSON(c.stdout, c.stderr, epicOutput{Record: &record})
	}
	if record.On() {
		fmt.Fprintf(c.stdout, "epic mode is on, with %d epic(s) open\n", len(record.OpenEpics()))
	} else {
		fmt.Fprintln(c.stdout, "epic mode is off; the factory works in goal mode")
	}
	if len(record.Epics) == 0 {
		fmt.Fprintln(c.stdout, "no epic has been named")
		return 0
	}
	titles := c.titles(ctx)
	var standing readmodel.Standing
	if c.standing != nil {
		standing = c.standing(ctx, c.configPath)
	}
	for _, epic := range record.Epics {
		state := "open"
		if !epic.Open() {
			state = "ended at " + localTime(epic.Ended.At)
		}
		fmt.Fprintf(c.stdout, "\n%s: %s; named at %s from %s\n", titles.Name(epic.WorkItemID), state, localTime(epic.NamedAt), epic.NamedFrom)
		if epic.Words != "" {
			printIndented(c.stdout, "said when naming it:", titles.Cite(epic.Words))
		}
		if !epic.Open() && epic.Ended.Words != "" {
			printIndented(c.stdout, "said when ending it:", titles.Cite(epic.Ended.Words))
		}
		fmt.Fprintf(c.stdout, "  %d member(s):\n", len(epic.Members))
		for _, member := range epic.Members {
			how := "on the list when the epic was named"
			if member.Act == epicscope.ActAdd {
				how = "added at " + localTime(member.AddedAt)
			}
			fmt.Fprintf(c.stdout, "    %s, %s\n", titles.Name(member.WorkItemID), how)
		}
		if epic.Budget != nil {
			fmt.Fprintf(c.stdout, "  budget: %s in provider reported cost, set at %s\n", epiccost.Dollars(epic.Budget.LimitUSD), localTime(epic.Budget.SetAt))
		}
		for _, removal := range epic.Removed {
			how := "taken out"
			if removal.KeptOut {
				how = "kept out, never having joined,"
			}
			printIndented(c.stdout, fmt.Sprintf("%s, %s at %s:", titles.Name(removal.WorkItemID), how, localTime(removal.RemovedAt)), titles.Cite(removal.Words))
		}
		if strings.TrimSpace(epic.Description) != "" {
			printIndented(c.stdout, "its description when it was named:", titles.Cite(epic.Description))
		}
		if stands := standing.RenderEpicStanding(epic.WorkItemID); stands != "" {
			fmt.Fprintf(c.stdout, "  where it stands, as status shows it:\n%s", stands)
		}
	}
	if len(record.Documents) > 0 {
		fmt.Fprintln(c.stdout, "\nyour answers about documents kept waiting for the epics:")
		for _, answer := range record.Documents {
			fmt.Fprintf(c.stdout, "  %s (%s): %s, by %s from %s at %s\n", answer.DocumentID, answer.WriteID, answer.Says(), answer.By, answer.From, localTime(answer.At))
			if answer.Started != nil {
				fmt.Fprintf(c.stdout, "    its publishing run %s started at %s\n", answer.Started.RunID, localTime(answer.Started.At))
			}
			if answer.Told != nil {
				fmt.Fprintf(c.stdout, "    the %s was told your answer at %s\n", answer.Writer.Title(), localTime(answer.Told.At))
			}
		}
	}
	return 0
}

func printIndented(writer io.Writer, heading, text string) {
	fmt.Fprintf(writer, "  %s\n    %s\n", heading, strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n    "))
}

// settle takes away the refused starts the act just made lets go ahead. The act
// stands where it fails: the next start that is asked about takes them away.
func (c epicCommand) settle() {
	if err := maystart.Settle(c.stateRoot, c.product); err != nil {
		fmt.Fprintf(c.stderr, "the record of starts refused because of the named epics was not updated: %v\n", err)
	}
}

// items is every work item of the tracker, closed ones included.
func (c epicCommand) items(ctx context.Context) ([]beads.WorkItem, error) {
	tracker, err := c.tracker(c.configPath)
	if err != nil {
		return nil, err
	}
	listed, err := tracker.List(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("read the tracker: %w", err)
	}
	return listed, nil
}

func findItem(items []beads.WorkItem, id string) (beads.WorkItem, bool) {
	for _, item := range items {
		if item.ID == id {
			return item, true
		}
	}
	return beads.WorkItem{}, false
}

func itemIDs(items []beads.WorkItem) []string {
	var ids []string
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}

func (c epicCommand) titlesOf(items []beads.WorkItem) *readmodel.WorkItemTitles {
	return readmodel.NewWorkItemTitles(items, string(c.product))
}

// titles is for a command that needs the tracker only to name work items. One
// that cannot be read stops nothing: each item is then said with that beside it.
func (c epicCommand) titles(ctx context.Context) *readmodel.WorkItemTitles {
	ctx, cancel := context.WithTimeout(ctx, trackerCommandTimeout)
	defer cancel()
	items, err := c.items(ctx)
	if err != nil {
		return readmodel.UnreadableWorkItemTitles(time.Now(), string(c.product))
	}
	return c.titlesOf(items)
}

// refused is an act the record refused, with each work item the refusal names
// said as the tracker has it.
func (c epicCommand) refused(titles *readmodel.WorkItemTitles, err error, ids ...string) int {
	return c.fail(errors.New(titles.CiteKnowing(err.Error(), ids...)))
}

func (c epicCommand) fail(err error) int {
	if c.jsonOutput {
		if code := writeJSON(c.stdout, c.stderr, epicOutput{Error: err.Error()}); code != 0 {
			return code
		}
		return 1
	}
	fmt.Fprintln(c.stderr, err)
	return 1
}

func printEpicUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo epic <start|add|remove|budget|end|land|keep|send-back|list|off> [options]

Name the epics the factory works only on. While epic mode is on, only the members
of an open epic and the pieces that joined it are to start. The members are the list
recorded when the epic was named and what you add to it: nothing is worked out from
the tracker afterwards, and the epic itself is not one of them. A piece made from a
member joins without you only where it is judged to ask for nothing beyond the epic's
description or the member it came from, as that member read when you put it in; see
"What joins a named epic" in the guide to choosing what the factory works on
(docs/guides/choosing-what-the-factory-works-on.md).

"start" is refused until every way the harness starts work asks whether it may
start, and the refusal names each one that does not yet.

  start <item> [<item>...]
                     name an epic, with every open item below it and any other
                     items given as its members, and turn epic mode on; an epic
                     that ended is named again. On an epic still open while epic
                     mode is off, turn epic mode back on and leave its members as
                     they are
  add <epic> <item> [<item>...]
                     add items to an open epic's members, as one act
  remove <epic> <item>
                     take an item out of an open epic, a member or a piece that
                     joined it, or keep out one the harness asked you whether it
                     belongs there; --words is required. "add" puts it back
  budget <epic> <dollars>
                     set the limit on what an open epic may spend, in provider
                     reported cost. Once it is reached nothing new starts in the
                     epic, and what is under way finishes. There is none unless set
  end <epic>         end an open epic; its record is kept, and epic mode stays on
  land <document>    let a confirmed document epic mode keeps waiting, because it
                     serves none of the open epics, land now: the hold is lifted
                     for its current write alone, and its publishing run starts
                     with the confirmed text as written. Epic mode stays on
  keep <document>    keep such a document waiting until epic mode ends; you are
                     asked nothing more about it. Each document takes one answer,
                     land or keep; --words is kept with it
  send-back <item>   give work about the item that moved up to the Lead Product
                     Manager, or from her to status as a problem, back to the
                     role it moved up from. That role is woken for it again with
                     its count of passes started over and told your --reason,
                     which is required. Refused where the work never moved up,
                     or where no enabled recurring task wakes that role
  list               show the record
  off                return the factory to goal mode; no epic is ended

"start" and "add" refuse an item another open epic has or that joined one, and
name that epic. They also refuse while an open item outside the epic could block
a member, by a dependency it waits on or a child it holds, followed at any
depth; the refusal names each such item and the one command that adds them all.

All but "list" are a person's. A process the harness launched for a role, or
started itself, is refused them and told so.

Options:
  --config <path>   configuration file (default: the nearest .yoyodyne/config.yaml)
  --json            emit machine-readable JSON

start, remove, end, land and keep options:
  --words <text>    what you say with it, kept in the record

send-back options:
  --reason <text>   why it goes back, which the role is told`)
}
