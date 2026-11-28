package cli

// The tests here read the shipped epic-mode prompt —
// skills/yoyo-epic-mode/SKILL.md — against the commands it tells an assistant
// to run and the status fields it tells it to read.
//
// As with the operator-questions prompt (skill_operator_questions_test.go),
// nothing executes this document: an assistant reads it and acts on what it
// names. So every `yoyo` command line it names is asked for its own usage, and
// every status field and epic state it keys on is looked for in the types
// `yoyo status --json` is written from.

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

const epicModeSkillPath = "../../skills/yoyo-epic-mode/SKILL.md"

// TestTheEpicModeSkillNamesOnlyCommandsThatExist: every command the prompt
// says to run is one this build has, with the flags it says to give it.
func TestTheEpicModeSkillNamesOnlyCommandsThatExist(t *testing.T) {
	commands := commandsNamedIn(readEpicModeSkill(t))
	// The prompt names every epic subcommand but one and the status and start
	// commands around them, so finding few means the reading stopped finding them.
	if len(commands) < 15 {
		t.Fatalf("read only %d yoyo command lines from %s; the reading has stopped finding them", len(commands), epicModeSkillPath)
	}
	for _, command := range commands {
		if problem := commandProblem(t, command); problem != "" {
			t.Errorf("%s names %q: %s", epicModeSkillPath, command.text, problem)
		}
	}
	for _, subcommand := range []string{"start", "add", "remove", "budget", "end", "list", "off"} {
		if !slices.ContainsFunc(commands, func(command namedCommand) bool {
			return slices.Equal(command.path, []string{"epic", subcommand})
		}) {
			t.Errorf("%s never names `yoyo epic %s`", epicModeSkillPath, subcommand)
		}
	}
}

// TestTheEpicModeSkillNamesTheStatusItReadsFrom holds the prompt to the JSON it
// tells the assistant to act on: each field it names is one status writes, and
// each state an epic can be in is in its table, so a state renamed or added
// leaves the prompt red rather than silently wrong.
func TestTheEpicModeSkillNamesTheStatusItReadsFrom(t *testing.T) {
	t.Parallel()

	document := readEpicModeSkill(t)
	if !strings.Contains(document, "`standing.epics`") {
		t.Errorf("%s does not say the epics are under standing.epics", epicModeSkillPath)
	}
	for _, field := range []struct {
		reported reflect.Type
		name     string
	}{
		{reflect.TypeOf(readmodel.Standing{}), "epics"},
		{reflect.TypeOf(readmodel.Epics{}), "open"},
		{reflect.TypeOf(readmodel.Epics{}), "problems"},
		{reflect.TypeOf(readmodel.EpicStanding{}), "state"},
		{reflect.TypeOf(readmodel.EpicStanding{}), "state_problem"},
		{reflect.TypeOf(readmodel.EpicStanding{}), "waits"},
		{reflect.TypeOf(readmodel.EpicWait{}), "owner"},
	} {
		if !slices.Contains(jsonFieldNames(field.reported), field.name) {
			t.Errorf("%s has no %q field, which %s tells the assistant to read", field.reported.Name(), field.name, epicModeSkillPath)
			continue
		}
		if field.name != "epics" && !strings.Contains(document, "`"+field.name+"`") {
			t.Errorf("%s does not name the %q field", epicModeSkillPath, field.name)
		}
	}
	for _, state := range []readmodel.EpicState{
		readmodel.EpicCancelled,
		readmodel.EpicIntegrated,
		readmodel.EpicHandedOver,
		readmodel.EpicWorking,
		readmodel.EpicOutOfBudget,
		readmodel.EpicWaitsOnOperator,
		readmodel.EpicBlockedOutside,
	} {
		if !strings.Contains(document, "`"+string(state)+"`") {
			t.Errorf("%s does not name the epic state %q", epicModeSkillPath, state)
		}
	}
}

// TestTheEpicModeSkillIsReachableFromTheReadme: a prompt nothing in the README
// points at is one nobody installs.
func TestTheEpicModeSkillIsReachableFromTheReadme(t *testing.T) {
	t.Parallel()

	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !strings.Contains(string(readme), "skills/yoyo-epic-mode/SKILL.md") {
		t.Fatalf("the README does not point at %s", epicModeSkillPath)
	}
}

func readEpicModeSkill(t *testing.T) string {
	t.Helper()

	document, err := os.ReadFile(epicModeSkillPath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	return string(document)
}
