package chat

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The range a project sets reaches the turn as it is set, so a changed value
// is what the role reads (docs/decisions/work-item-size.md, section 4).
func TestATurnStatesTheProjectsWorkItemSizeRange(t *testing.T) {
	t.Parallel()
	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleDevelopmentManager} {
		provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Understood."}}}
		options := testOptions(t, provider)
		options.Role, options.Agent = role, string(role)
		options.WorkItemSize = &config.WorkItemSize{CombineBelow: 100, TargetLow: 250, TargetHigh: 900, SplitAbove: 2500}
		session := openTestSession(t, options)
		if _, err := session.Send(context.Background(), "What is due?"); err != nil {
			t.Fatalf("%s: Send() error = %v", role, err)
		}
		want := "This project's work item size: aim each work item at 250 to 900 changed lines (lines added plus lines deleted, code, tests and documents together); combine a piece expected under 100 lines with a neighbour that touches the same code, and split a piece expected over 2,500 lines."
		if prompt := provider.requests[0].Prompt; !strings.Contains(prompt, want) {
			t.Fatalf("%s: the turn does not state the project's range:\n%s", role, prompt)
		}
	}
}

func TestTheSizeLineStatesTheDefaultsForPointsLeftUnset(t *testing.T) {
	t.Parallel()
	got := WorkItemSizeLine(config.WorkItemSize{SplitAbove: 1600})
	for _, want := range []string{"at 300 to 600 changed lines", "under 150 lines", "over 1,600 lines"} {
		if !strings.Contains(got, want) {
			t.Fatalf("WorkItemSizeLine() = %q, want it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "\n") {
		t.Fatalf("WorkItemSizeLine() = %q, want one line", got)
	}
}

// Only the three roles that plan work are told the range, and a conversation
// opened without it states none.
func TestOnlyTheRolesThatPlanWorkAreToldTheRange(t *testing.T) {
	t.Parallel()
	size := &config.WorkItemSize{}
	for role, want := range map[domain.AgentRole]bool{
		domain.RoleProductManager:     true,
		domain.RoleDevelopmentManager: true,
		domain.RoleArchitect:          true,
		domain.RoleProgramManager:     false,
		domain.RoleDeveloper:          false,
		domain.RoleReviewer:           false,
	} {
		session := &Session{options: Options{WorkItemSize: size}}
		session.state.Role = role
		if got := session.renderWorkItemSizeLine() != ""; got != want {
			t.Fatalf("%s: states the range = %t, want %t", role, got, want)
		}
	}
	session := &Session{}
	session.state.Role = domain.RoleArchitect
	if line := session.renderWorkItemSizeLine(); line != "" {
		t.Fatalf("a conversation without the range stated %q", line)
	}
}

// sizingSections is the heading of the passage in each planning role's
// instructions that says how to use the range.
var sizingSections = map[string]string{
	"architect.md":           "## Sizing build pieces",
	"development-manager.md": "## Sizing the pieces you create",
	"product-manager.md":     "## Sizing the work you admit",
}

// The shipped instructions and this repository's copies say how to use the
// range, point at the line the turn carries, and write none of its numbers, so
// a project that changes its range edits no instructions.
func TestThePlanningRolesInstructionsSayHowToUseTheRangeWithoutItsNumbers(t *testing.T) {
	t.Parallel()
	opening := "This project's work item size"
	if !strings.HasPrefix(WorkItemSizeLine(config.WorkItemSize{}), opening) {
		t.Fatalf("the size line no longer opens with %q, which the instructions point at", opening)
	}
	for _, directory := range []string{
		filepath.Join("..", "config", "builtin", "v1", "personas"),
		filepath.Join("..", "..", ".yoyodyne", "personas"),
	} {
		for name, heading := range sizingSections {
			path := filepath.Join(directory, name)
			text, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			_, section, found := strings.Cut(string(text), heading+"\n")
			if !found {
				t.Fatalf("%s has no %q passage", path, heading)
			}
			if end := strings.Index(section, "\n## "); end >= 0 {
				section = section[:end]
			}
			prose := strings.Join(strings.Fields(section), " ")
			for _, want := range []string{opening, "split point", "cannot be checked on its own"} {
				if !strings.Contains(prose, want) {
					t.Errorf("%s: %q does not say %q", path, heading, want)
				}
			}
			if strings.ContainsAny(section, "0123456789") {
				t.Errorf("%s: %q writes a number, which belongs only in the line the turn carries:\n%s", path, heading, section)
			}
		}
	}
}
