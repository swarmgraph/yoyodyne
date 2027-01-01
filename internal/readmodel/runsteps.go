package readmodel

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

// The steps of a run, drawn below the roles in the picture of the workflow. What
// the steps are and where each leads is the definition a run is given, which the
// code that runs work compiles and hands over as DeliverySteps, because this
// package cannot ask it. What a step means in this project, such as who does it,
// is read here from the loaded configuration.

// DeliverySteps is the definition a run of the project is given.
type DeliverySteps struct {
	Summary string
	// Initial is the step a run starts at.
	Initial string
	Steps   []DeliveryStep
	Ends    []DeliveryEnd
	// Differs is a sentence for each place the project's own copy of the steps
	// differs from the ones this build ships.
	Differs []string
	// Problem is why the project's own copy cannot be used, and nothing else is
	// given beside it.
	Problem string
}

// DeliveryStep is one step, and what performing it requires.
type DeliveryStep struct {
	Name, Summary string
	// PersonFirst names what a person has to do before the step, where anything.
	PersonFirst  string
	Capabilities []capability.Capability
	Outcomes     []DeliveryOutcome
}

// DeliveryOutcome is one thing a step can come to, and the step or end it leads
// to.
type DeliveryOutcome struct{ Name, When, To string }

// DeliveryEnd is one way a run ends.
type DeliveryEnd struct{ Name, Summary string }

// RunSteps is the whole reading, in the order it is drawn.
type RunSteps struct {
	// Notes are said over the steps.
	Notes []string `json:"notes"`
	// Rows are the steps, those as far from the start as each other in one row,
	// and last the ends. There is none where the steps could not be read, which
	// Notes then says.
	Rows  [][]PictureBox `json:"rows"`
	Moves []StepMove     `json:"moves"`
	// Under is said below the ends.
	Under []string `json:"under"`
}

// StepMove is where one outcome of a step leads.
type StepMove struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
	// Goes says where, and When on what outcome.
	Goes string `json:"goes"`
	When string `json:"when"`
}

// raisedInRun are the handoffs that end a run the definition has no outcome for:
// a role says that the item cannot be met, or has to wait for a design
// (raisesAnEscalation in internal/orchestrator/declarative.go).
var raisedInRun = []handoffs.ID{handoffs.DeveloperCannotMeet, handoffs.ReviewerCannotMeet, handoffs.RunNeedsDesign}

// ReadRunSteps is the steps a run of a loaded configuration follows.
func ReadRunSteps(c config.Config, unread config.Unread, steps DeliverySteps, mayGive MayGive) RunSteps {
	r := pictureReading{config: c, unread: unread, mayGive: mayGive, agents: agentsInOrder(c)}
	landing := r.landing()
	if landing.Unread {
		return RunSteps{Notes: []string{"Which steps a run follows is not known, because a setting for how a change lands could not be read. The command yoyo config validate says what is wrong."}}
	}
	compared := c.Execution.DeclarativeDelivery
	if steps.Problem != "" {
		follows := "A new run stops before it takes its item."
		if !compared {
			follows = "Runs follow the steps built into yoyo and do not read the copy, because execution.declarative_delivery is off."
		}
		return RunSteps{Notes: []string{"This project's own copy of the steps cannot be used. " + follows, "What is wrong: " + steps.Problem}}
	}
	reading := RunSteps{Notes: append([]string{sentence(steps.Summary)}, followed(compared, steps.Differs)...), Under: r.underSteps()}

	queued := c.ChangeLands(false) == config.MergeQueueLands
	lands := func(step DeliveryStep) bool { return slices.Contains(step.Capabilities, capability.TargetBranchMutate) }
	publishes := func(step DeliveryStep) bool {
		return slices.Contains(step.Capabilities, capability.ForgePublish) && !lands(step) && !callsProvider(step)
	}
	// A run whose change joins the merge queue ends there, so nothing its
	// landing step could come to is shown.
	outcomes := map[string][]DeliveryOutcome{}
	for _, step := range steps.Steps {
		if !queued || !lands(step) {
			outcomes[step.Name] = step.Outcomes
		}
	}
	away := map[string]int{steps.Initial: 0}
	for next := []string{steps.Initial}; len(next) > 0; next = next[1:] {
		for _, outcome := range outcomes[next[0]] {
			if _, reached := away[outcome.To]; !reached {
				away[outcome.To] = away[next[0]] + 1
				next = append(next, outcome.To)
			}
		}
	}

	var unreached []string
	ordered := slices.DeleteFunc(slices.Clone(steps.Steps), func(step DeliveryStep) bool {
		_, reached := away[step.Name]
		if !reached {
			unreached = append(unreached, step.Name)
		}
		return !reached
	})
	slices.SortStableFunc(ordered, func(a, b DeliveryStep) int { return away[a.Name] - away[b.Name] })
	isEnd := map[string]bool{}
	for _, end := range steps.Ends {
		isEnd[end.Name] = true
	}

	landingShown := false
	for i, step := range ordered {
		box := r.doneBy(step)
		box.ID, box.Kind, box.Title, box.Called = "step:"+step.Name, PictureStep, fmt.Sprintf("Step %d: %s", i+1, step.Name), step.Name
		box.Says = append(box.Says, sentence(step.Summary))
		if step.PersonFirst != "" {
			box.Says = append(box.Says, "It waits first for a step only a person can take: "+step.PersonFirst+".")
		}
		if slices.Contains(step.Capabilities, capability.ChecksExecute) {
			box.Says = append(box.Says, checksRun(c)...)
			box.Settings = append(box.Settings, "checks", "path_checks", "execution.ci_checks")
		}
		if publishes(step) && !c.OpensPullRequests(false) {
			said := "This project opens no pull requests."
			if c.ChangeLands(false) == config.PersonMergesBranch {
				said = "This project opens no pull requests, so the change stays on its branch."
			}
			box.Says = append(box.Says, said)
		}
		if lands(step) || publishes(step) && c.ChangeLands(false).ByPerson() {
			landingShown = true
			box.Says = append(box.Says, landing.Says...)
			box.Settings = append(box.Settings, landing.Settings...)
		}
		if queued && lands(step) {
			box.Says = append(box.Says, "So a run ends at this step, when its change joins the queue. The box for how a change lands, in the picture of the roles, is where the change goes next.")
		}
		if i == 0 || away[step.Name] != away[ordered[i-1].Name] {
			reading.Rows = append(reading.Rows, nil)
		}
		last := len(reading.Rows) - 1
		reading.Rows[last] = append(reading.Rows[last], box)
		for _, outcome := range outcomes[step.Name] {
			move := StepMove{ID: "step:" + step.Name + ":" + outcome.Name, From: box.ID, To: "step:" + outcome.To, When: outcome.When}
			switch {
			case isEnd[outcome.To]:
				move.To, move.Goes = "end:"+outcome.To, "ends as "+outcome.To
			case outcome.To == step.Name:
				move.Goes = "does " + outcome.To + " again"
			case away[outcome.To] < away[step.Name]:
				move.Goes = "goes back to " + outcome.To
			default:
				move.Goes = "goes on to " + outcome.To
			}
			reading.Moves = append(reading.Moves, move)
		}
	}
	if !landingShown {
		reading.Notes = append(reading.Notes, landing.Says...)
	}

	var ends []PictureBox
	for _, end := range steps.Ends {
		if _, reached := away[end.Name]; !reached {
			unreached = append(unreached, end.Name)
			continue
		}
		ends = append(ends, PictureBox{ID: "end:" + end.Name, Kind: PictureEnd, Title: "End: " + end.Name, Called: end.Name, Says: nonBlank(sentence(end.Summary))})
	}
	if len(ends) > 0 {
		reading.Rows = append(reading.Rows, ends)
	}
	if queued && len(unreached) > 0 {
		reading.Notes = append(reading.Notes, "The definition also has "+saidTogether(unreached)+", which a run here does not reach, because the merge queue lands its change.")
	}
	return reading
}

// followed says which steps runs follow. The harness compares a run with the
// definition and is not driven by it.
func followed(compared bool, differs []string) []string {
	said := []string{"Runs follow the steps built into yoyo. The harness compares each run with the steps drawn here and records any difference."}
	if !compared {
		said = []string{"Runs follow the steps built into yoyo. No run is compared with the steps drawn here, because execution.declarative_delivery is off."}
	}
	if len(differs) > 0 {
		said = append(said, "The steps drawn here are this project's own copy, which differs from the built ones:")
	}
	return append(said, differs...)
}

func callsProvider(step DeliveryStep) bool {
	return slices.Contains(step.Capabilities, capability.ProviderInvoke)
}

// doneBy is the start of a step's box: who does it, and the models of an agent
// that does.
func (r pictureReading) doneBy(step DeliveryStep) PictureBox {
	if !callsProvider(step) {
		return PictureBox{By: "done by the harness"}
	}
	role := domain.RoleDeveloper
	if slices.Contains(step.Capabilities, capability.ReviewVerdict) {
		role = domain.RoleReviewer
	}
	name := r.config.AgentNameForRole(role)
	if name == "" {
		for _, unread := range r.unread.Agents {
			if r.config.Agents[unread].Role == "" {
				return PictureBox{By: "who does it is not known", Unread: true, Says: []string{"The role of the agent " + unread + " could not be read."}}
			}
		}
		return PictureBox{By: "nobody to do it", Says: []string{"No configured agent can do this step. It needs a " + role.Title() + "."}}
	}
	// The agent's own box already says its models, or that they could not be
	// read. What else it says is about the agent and not about the step.
	box := r.agent(name)
	if !box.Unread {
		box.Says = nil
	}
	box.Name, box.Definition, box.Lane, box.InRun = "", "", "", false
	box.By = "done by the " + role.Title() + " (" + name + ")"
	return box
}

// checksRun says which checks a run's change has to pass, by name. The
// configuration knows its own checks only by their commands, so those are
// counted, and a check on GitHub has a name unless that is a command too.
func checksRun(c config.Config) []string {
	counted := func(n int) string {
		switch n {
		case 0:
			return "no check"
		case 1:
			return "1 check, which has no name apart from its command"
		}
		return fmt.Sprintf("%d checks, which have no names apart from their commands", n)
	}
	ci := c.Execution.CIChecks
	said := []string{"It runs " + counted(len(c.Checks)) + "."}
	if ci.WaitsOnForge() {
		said = []string{"On this machine it runs " + counted(len(ci.Local)) + "."}
	}
	if more := len(c.PathChecks); more > 0 {
		said = append(said, fmt.Sprintf("It runs up to %d more, each only where a change touches certain files.", more))
	}
	if ci.WaitsOnForge() {
		var names []string
		unnamed := 0
		for _, name := range ci.Required {
			if isCommand(c, name) {
				unnamed++
				continue
			}
			names = append(names, name)
		}
		if unnamed > 0 {
			names = append(names, fmt.Sprintf("%d known only by a command", unnamed))
		}
		said = append(said, "Then it waits for these checks on GitHub: "+saidTogether(names)+".")
		if !c.OpensPullRequests(false) {
			said = append(said, "It opens a draft pull request only so that GitHub runs them.")
		}
	}
	return said
}

func isCommand(c config.Config, name string) bool {
	same := func(command string) bool { return strings.TrimSpace(command) == strings.TrimSpace(name) }
	return slices.ContainsFunc(c.Checks, same) ||
		slices.ContainsFunc(c.PathChecks, func(check config.PathCheck) bool { return same(check.Command) })
}

// underSteps is what holds of every run that ends early. Which stops reach the
// development manager is one function's to decide (StopGoesOnTheList in
// internal/runstate/runstop.go), so none is listed.
func (r pictureReading) underSteps() []string {
	said := []string{
		"When a run stops, the harness decides from the run's record whether the development manager has to decide what happens next. Her list shows which runs those are.",
		"A document that was judged and refused goes back to the role that owns it. One that could not be published, and that nothing judged, goes to the development manager when trying it again would not help.",
	}
	called := map[string]string{}
	for _, box := range r.boxes() {
		called[box.ID] = box.Called
	}
	var raised []string
	for _, handoff := range r.handoffs() {
		if slices.Contains(raisedInRun, handoff.Entry) {
			raised = append(raised, startUpper(called[handoff.From])+" can end a run by handing to "+called[handoff.To]+": "+handoff.Words+".")
		}
	}
	return append(append(said, raised...), "A run can also end because something failed that these steps do not name.")
}

// sentence is words from a definition as a sentence.
func sentence(words string) string {
	words = startUpper(strings.Join(strings.Fields(words), " "))
	if words == "" || strings.HasSuffix(words, ".") {
		return words
	}
	return words + "."
}

func nonBlank(words string) []string {
	if words == "" {
		return nil
	}
	return []string{words}
}
