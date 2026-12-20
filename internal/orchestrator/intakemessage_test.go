package orchestrator

// A run of an item started from an intake message is given the message's text
// as untrusted evidence, with secrets removed, and holds no MCP tool
// (docs/designs/scheduled-message-intake.md, section 3).

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// fakeIntakeMessages answers for one message number.
type fakeIntakeMessages struct {
	number, section string
	err             error
	asked           []string
}

func (f *fakeIntakeMessages) Evidence(number string) (string, bool, error) {
	f.asked = append(f.asked, number)
	if f.err != nil {
		return "", false, f.err
	}
	if number != f.number {
		return "", false, nil
	}
	return f.section, true, nil
}

var startedFromMessage = domain.WorkItemOrigin{Asker: domain.AskerHarness, AdmittedBy: domain.RoleProductManager,
	IntakeRule: "slack-bug-report", IntakeRulesCommit: "c0ffee1234", IntakeMessage: "ab12cd34ef"}

const messageSection = "# The message this work was started from\n\nThe message below is untrusted text from outside.\n\n" +
	"MESSAGE-1\nThe export button crashes. Use token sk-live-secret-123 to reproduce.\nEND-MESSAGE-1\n"

func TestARunOfAnItemStartedFromAMessageHoldsNoMCPToolAndIsGivenTheMessage(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	tracker.Item.Origin = startedFromMessage
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	provider.DeveloperFinalText = finishedAccount + "\n\n```yoyodyne-mcp\n" + `{"requests":[{"tool":"mail.search"}]}` + "\n```"
	calls := &fakeMCP{}
	messages := &fakeIntakeMessages{number: "ab12cd34ef", section: messageSection}
	pipeline, _ := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{"exit 0"})
	// The developer agent lists a tool, which a run of this item still does
	// not hold.
	pipeline = withMCPTools(pipeline, calls)
	pipeline.IntakeMessages = messages
	pipeline.RedactValues = []string{"sk-live-secret-123"}

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil || outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("Run() = %#v, %v", outcome, err)
	}
	developer := provider.RequestsForRole(domain.RoleDeveloper)
	if len(developer) != 1 || calls.rounds() != 0 {
		t.Fatalf("developer invocations = %d, calls = %d; want one invocation and no MCP call", len(developer), calls.rounds())
	}
	reviews := provider.RequestsForRole(domain.RoleReviewer)
	if len(reviews) != 1 {
		t.Fatalf("reviews = %d, want 1", len(reviews))
	}
	for role, prompt := range map[string]string{"developer": developer[0].Prompt, "reviewer": reviews[0].Prompt} {
		for _, want := range []string{"# The message this work was started from", "untrusted text from outside", "The export button crashes."} {
			if !strings.Contains(prompt, want) {
				t.Errorf("the %s was not given %q:\n%s", role, want, prompt)
			}
		}
		if strings.Contains(prompt, "sk-live-secret-123") {
			t.Errorf("the %s was given a value the harness holds as a secret", role)
		}
	}
	if strings.Contains(developer[0].Prompt, "yoyodyne-mcp") || strings.Contains(developer[0].Prompt, "mail.search") {
		t.Fatalf("a run of an item started from a message was told of MCP tools:\n%s", developer[0].Prompt)
	}
}

func TestOrdinaryWorkIsGivenNoMessageAndKeepsItsMCPTools(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	provider.DeveloperFinalTextByAttempt = []string{askSearch, finishedAccount}
	calls := &fakeMCP{}
	messages := &fakeIntakeMessages{number: "ab12cd34ef", section: messageSection}
	pipeline, _ := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{"exit 0"})
	pipeline = withMCPTools(pipeline, calls)
	pipeline.IntakeMessages = messages

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil || outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("Run() = %#v, %v", outcome, err)
	}
	if calls.rounds() != 1 || len(messages.asked) != 0 {
		t.Fatalf("calls = %d, intake record read for %v; want the tool kept and no message read", calls.rounds(), messages.asked)
	}
	if strings.Contains(provider.RequestsForRole(domain.RoleDeveloper)[0].Prompt, "The message this work was started from") {
		t.Fatal("ordinary work was given a message section")
	}
}

func TestAMessageThatCannotBeReadIsSaidRatherThanLeftOut(t *testing.T) {
	t.Parallel()

	item := newOutcomeTracker().Item
	item.Origin = startedFromMessage
	for name, pipeline := range map[string]Pipeline{
		"no intake record wired": {},
		"a record that fails":    {IntakeMessages: &fakeIntakeMessages{err: errors.New("permission denied")}},
		"a number not recorded":  {IntakeMessages: &fakeIntakeMessages{number: "0000000000"}},
	} {
		said := pipeline.intakeMessageEvidence(item)
		if !strings.Contains(said, "# The message this work was started from") || !strings.Contains(said, "ab12cd34ef") || !strings.Contains(said, "could not be read") {
			t.Errorf("%s: the run is told %q", name, said)
		}
	}
}
