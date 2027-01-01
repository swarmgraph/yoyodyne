package orchestrator

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/workflow"
)

// deliveryWorkflowFor names the definition a run is given for the way its change
// lands.
func deliveryWorkflowFor(lands config.ChangeLanding) string {
	if lands.ByPerson() {
		return HumanApprovalWorkflowID
	}
	return DeliveryWorkflowID
}

// DeliverySteps is the definition a run of this project is given, compiled as a
// run compiles it, for the picture of the steps of a run
// (docs/designs/workflow-diagrams.md). It reads and writes nothing else.
func DeliverySteps(c config.Config, configPath string) readmodel.DeliverySteps {
	id := deliveryWorkflowFor(c.ChangeLands(false))
	// What is said about a copy names it by where a project keeps one, and
	// never by where this machine does.
	refused := func(err error) readmodel.DeliverySteps {
		said := err.Error()
		if path := projectDefinitionPath(id, configPath); path != "" {
			said = strings.ReplaceAll(said, path, ProjectDefinitionPath(id))
		}
		return readmodel.DeliverySteps{Problem: strings.Join(strings.Fields(said), " ")}
	}
	sequence, err := deliverySequenceFor(id, configPath)
	if err != nil {
		return refused(err)
	}
	graph, err := compileDelivery(sequence)
	if err != nil {
		return refused(err)
	}
	definition, err := workflow.Decode(bytes.NewReader(sequence.Definition))
	if err != nil {
		return refused(err)
	}
	steps := readmodel.DeliverySteps{Summary: definition.Summary, Initial: graph.Initial()}
	for _, name := range graph.States() {
		node, _ := graph.Node(name)
		step := readmodel.DeliveryStep{Name: name, Summary: node.Summary(), PersonFirst: node.Gate(), Capabilities: node.Action().Capabilities}
		if step.Summary == "" {
			step.Summary = node.Action().Summary
		}
		// The outcomes in the order the step's own list has them.
		for _, outcome := range deliveryAnswers[node.Action().Name] {
			if to, routed := node.Next(outcome); routed {
				step.Outcomes = append(step.Outcomes, readmodel.DeliveryOutcome{Name: outcome, When: answerWords(node.Action().Name, outcome), To: to.Name})
			}
		}
		steps.Steps = append(steps.Steps, step)
	}
	for _, name := range graph.Terminals() {
		steps.Ends = append(steps.Ends, readmodel.DeliveryEnd{Name: name, Summary: definition.Terminals[name].Summary})
	}
	if !sequence.Project {
		return steps
	}
	for _, builtin := range builtinDeliveryWorkflows() {
		if builtin.ID != id {
			continue
		}
		drift, err := compareDeliveryDefinitions(builtin, sequence)
		if err != nil {
			return refused(err)
		}
		build, err := workflow.Decode(bytes.NewReader(builtin.Definition))
		if err != nil {
			return refused(err)
		}
		steps.Differs = drift.inWords(build, definition)
	}
	return steps
}

// answerWordsByAction says each outcome in deliveryAnswers as what happened, for
// a person. A test holds it to that list.
var answerWordsByAction = map[string]map[string]string{
	"work-item.claim": {
		"claimed":     "the item is taken",
		"unavailable": "the item cannot be taken",
	},
	"candidate.develop": {
		"produced":         "the developer's work is ready to check",
		"reissued":         "the AI session ended early and can be started again",
		"relaunches-spent": "the AI session ended early too many times",
		"stopped":          "the run was stopped, or the AI session failed in another way",
	},
	"candidate.check": {
		"passed":             "every check passed",
		"failed":             "a check failed, and the change can be sent back again",
		"failed-unrepaired":  "a check failed, and the change cannot be sent back again",
		"refused":            "the change was refused before the checks, and can be sent back again",
		"refused-unrepaired": "the change was refused before the checks, and cannot be sent back again",
		"unrunnable":         "a check could not run",
	},
	"candidate.review": {
		"approved":          "the change is approved",
		"changes-requested": "the reviewer asks for something to be fixed",
		"unresolved":        "the reviewer still asks for something to be fixed, and the change cannot be sent back again",
		"stopped":           "the run was stopped before the review",
	},
	"candidate.publish": {
		"published":  "the approved change is ready for the person who merges it",
		"superseded": "a check over the whole project failed",
		"stopped":    "the change could not be published",
	},
	"candidate.integrate": {
		"integrated":  "the landing succeeded",
		"superseded":  "the target branch moved, and the change was brought up to date with it",
		"contended":   "other changes landed first too many times",
		"reconciling": "the change conflicts with the target branch, and can be sent back again",
		"conflicted":  "the change conflicts with the target branch, and cannot be sent back again",
	},
	"run.complete": {"completed": "the outcome is recorded"},
	"run.clean-up": {
		"cleaned": "everything the run made is removed",
		"partial": "something the run made could not be removed",
	},
}

func answerWords(action, outcome string) string {
	if words := answerWordsByAction[action][outcome]; words != "" {
		return words
	}
	return outcome
}

// inWords is a sentence for each place the project's copy and the built steps
// differ. A step or an end only one of them has is one sentence, whatever else
// it holds.
func (d DefinitionDrift) inWords(build, yours workflow.Definition) []string {
	var said []string
	for _, change := range d.Changes {
		kind, rest, nested := strings.Cut(change.Key, ".")
		name, field, _ := strings.Cut(rest, ".")
		_, inBuild := build.States[name]
		_, inYours := yours.States[name]
		if kind == "terminals" {
			_, inBuild = build.Terminals[name]
			_, inYours = yours.Terminals[name]
		}
		called := map[string]string{"states": "the step ", "terminals": "the end "}[kind] + name
		sentence := ""
		switch {
		case !nested:
			sentence = map[string]string{"summary": "The copy describes the whole in other words.",
				"initial": fmt.Sprintf("The copy starts at %s, and the built steps start at %s.", change.Yours, change.Build)}[change.Key]
		case inBuild && !inYours:
			sentence = "The copy leaves out " + called + "."
		case inYours && !inBuild:
			sentence = "Only the copy has " + called + "."
		case field == "summary":
			sentence = "The copy describes " + called + " in other words."
		case field == "action":
			sentence = "The copy does something else at " + called + "."
		case field == "gate":
			sentence = "The copy and the built steps differ on what a person has to do before " + called + "."
		default:
			outcome := strings.TrimPrefix(field, "on.")
			action := build.States[name].Action
			if change.Build == "" {
				action = yours.States[name].Action
			}
			goes := func(to string) string {
				if to == "" {
					return "does not say where to go"
				}
				return "goes to " + to
			}
			sentence = fmt.Sprintf("At %s, when %s, the copy %s and the built version %s.", called, answerWords(action, outcome), goes(change.Yours), goes(change.Build))
		}
		if sentence != "" && !slices.Contains(said, sentence) {
			said = append(said, sentence)
		}
	}
	return said
}
