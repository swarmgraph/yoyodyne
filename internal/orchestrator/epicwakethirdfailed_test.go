package orchestrator

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// A pass woken for a third failed check of the whole epic is given, under the
// epic, what each of the three checks found missing and the commit each read,
// whole, however long the event's own line is: the decision after the rounds of
// correction is made from the message alone.
func TestAThirdFailedCheckWakesTheLeadWithEveryFindingAndTheCommit(t *testing.T) {
	t.Parallel()
	named := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	epic := epicscope.Epic{WorkItemID: "yoyodyne-ep", NamedAt: named}
	var entry epicprogress.Entry
	long := strings.Repeat("the page on adding a project says nothing of the steps a person takes first, ", 8)
	for round := 1; round <= 3; round++ {
		entry.Checks = append(entry.Checks, epicprogress.Check{
			ID: fmt.Sprintf("check-%d", round), Commit: fmt.Sprintf("commit%d", round), Found: epicprogress.FoundNotMet,
			At: named.Add(time.Duration(round) * time.Hour),
			Findings: []epicprogress.Finding{
				{Asks: "every guide is linked", Answer: epicprogress.Met, Says: "docs/guides/README.md"},
				{Asks: fmt.Sprintf("thing %d is written", round), Answer: epicprogress.NotMet, Says: fmt.Sprintf("finding %d: %s", round, long)},
			},
		})
	}
	event := epicwake.Kept{Event: epicwake.Event{Key: "step:third", Role: domain.RoleProductManager, Namings: []epicprogress.Naming{epicprogress.Of(epic)},
		Says: "epic yoyodyne-ep: the check of the whole epic found something missing a third time, after two rounds of correction, so no correction starts by itself: decide on one more round or ask about scope. The latest check, check-3, read commit commit3; found missing: thing 3 is written: " + long}}
	message := epicWakeMessage("lead-sweep", []epicwake.Kept{event}, EpicWakeDue{Epics: map[string]EpicBrief{
		"yoyodyne-ep": {Title: "The documents epic", Description: "Write the guides.", Checks: epicprogress.ChecksSaid(epic, entry)},
	}}, domain.RoleProductManager, amendmentBatch{})
	for round := 1; round <= 3; round++ {
		for _, want := range []string{
			fmt.Sprintf("check-%d", round),
			fmt.Sprintf("read commit commit%d", round),
			fmt.Sprintf("round %d of correction: thing %d is written: finding %d: %s", round, round, round, strings.TrimSpace(long)),
		} {
			if !strings.Contains(message, want) {
				t.Errorf("the message does not carry %q:\n%s", want, message)
			}
		}
	}
	if strings.Contains(message, "every guide is linked") {
		t.Errorf("the message names as found something every check found met:\n%s", message)
	}
	if !strings.Contains(message, "The latest check, check-3, read commit commit3") {
		t.Errorf("the event's own line does not name the latest check and its commit:\n%s", message)
	}
}

// A pass for an epic no check has failed is told nothing of checks.
func TestAWakeForAnEpicWithNoFailedCheckSaysNothingOfChecks(t *testing.T) {
	t.Parallel()
	event := epicwake.Kept{Event: epicwake.Event{Key: "step:x", Role: domain.RoleDevelopmentManager, Namings: []epicprogress.Naming{{WorkItemID: "yoyodyne-ep"}}, Says: "epic yoyodyne-ep: a member stopped"}}
	message := epicWakeMessage("manager-sweep", []epicwake.Kept{event}, EpicWakeDue{Epics: map[string]EpicBrief{"yoyodyne-ep": {Description: "Write the guides."}}}, domain.RoleDevelopmentManager, amendmentBatch{})
	if strings.Contains(message, "What each check of the whole epic found") {
		t.Errorf("the message speaks of checks for an epic with none:\n%s", message)
	}
}
