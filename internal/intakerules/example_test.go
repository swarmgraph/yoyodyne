package intakerules

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/goal"
)

// The worked rules document the message intake guide ships
// (docs/guides/configuration/message-intake.md), and the goals its rule's
// goal is checked against.
var (
	rulesExample = filepath.Join("..", "..", "docs", "examples", "intake-rules.md")
	v1Goals      = filepath.Join("..", "..", "docs", "product", "goals", "v1-goals.md")
)

// exampleRepository is a target branch holding one file at one commit.
type exampleRepository struct {
	path    string
	content []byte
}

func (r exampleRepository) TargetCommit(context.Context, string) (string, error) {
	return "c0ffee", nil
}

func (r exampleRepository) FileAtCommit(_ context.Context, _ string, path string, _ int64) (gitworktree.FileAt, error) {
	if path != r.path {
		return gitworktree.FileAt{}, gitworktree.ErrNotAtCommit
	}
	return gitworktree.FileAt{Content: r.content, Size: int64(len(r.content))}, nil
}

// statedGoals is every goal the v1 goals document states, by its identifier,
// each in force, so the example's rule names a goal this repository states.
func statedGoals(t *testing.T) goal.Set {
	t.Helper()
	document, err := os.ReadFile(v1Goals)
	if err != nil {
		t.Fatal(err)
	}
	var set goal.Set
	for _, found := range regexp.MustCompile(`(?m)^- \[([a-z0-9-]+)\] (.*)$`).FindAllStringSubmatch(string(document), -1) {
		set.Goals = append(set.Goals, goal.Goal{Identity: found[1], Statement: found[2], InForce: true})
	}
	if len(set.Goals) == 0 {
		t.Fatalf("%s states no goal by its identifier", v1Goals)
	}
	return set
}

// The worked rules document reads, through the rules reader a query run uses,
// as one rule that starts ordinary delivery work from a bug report, with every
// part of the work stated. A change to the reader or the document that refuses
// the example fails here.
func TestTheIntakeRulesWorkedExampleReadsAsOneDeliveryRule(t *testing.T) {
	t.Parallel()

	content, err := os.ReadFile(rulesExample)
	if err != nil {
		t.Fatalf("read the worked example: %v", err)
	}
	if !strings.Contains(string(content), "**An example to copy and adapt. Yoyodyne never loads this file.**") {
		t.Fatal("the worked rules example does not say it is an example to copy and adapt")
	}
	const path = "docs/product/intake/intake-rules.md"
	rules, err := Read(context.Background(), exampleRepository{path: path, content: content},
		Request{Query: "slack-bugs", Path: path, TargetBranch: "main", Goals: statedGoals(t)})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if rules.Unreadable != "" || len(rules.Refused) != 0 || len(rules.Rules) != 1 {
		t.Fatalf("the worked example reads as %+v, want one rule that can be used", rules.Parsed)
	}
	rule := rules.Rules[0]
	if rule.ID != "slack-bug-report" || rule.Workflow != WorkflowDelivery || rule.Goal != "nearly-autonomous" || rule.Priority != 1 ||
		rule.Type != "bug" || rule.Title == "" || !strings.Contains(rule.Done, "reviewed") || !strings.Contains(rule.Description, "broken") {
		t.Fatalf("the worked example's rule = %+v", rule)
	}
}
