package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

// An ordinary comment on the pull request of a document goes on the development
// manager's list, as one on a developer's change does. The role that owns the
// document is not asked for anything by it.
func TestACommentOnADocumentsPullRequestGoesToTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	repository, tracker, provider, pipeline, runs := automaticFixture(t)
	original := provider.Respond
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleArchitect {
			return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author", FinalText: submittedDesign("commented-design", "# Commented")}, nil
		}
		return original(request)
	}
	forge := &orchestratortest.Forge{Remote: addBareRemote(t, repository)}
	pipeline = publishing(pipeline, forge)
	pipeline.Config.Approvals.Integration = domain.ApprovalHuman
	pipeline.Config.Approvals.Designs = domain.ApprovalHuman
	options, _ := publicationConversation(t, pipeline, provider)
	options.DocumentPolicy.Designs = domain.ApprovalHuman
	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Send(context.Background(), "Write it."); err != nil {
		t.Fatal(err)
	}
	if _, _, err := session.DecideWrites("approve " + session.Writes()[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := session.PublishApproved(context.Background()); err != nil {
		t.Fatal(err)
	}
	recorded, err := runs.Recorded()
	if err != nil || len(recorded) != 1 || recorded[0].Document == nil || !recorded[0].WaitingForPersonMerge() {
		t.Fatalf("runs = %+v, %v, want the document waiting for a person to merge its pull request", recorded, err)
	}
	askedOwner := len(provider.RequestsForRole(domain.RoleArchitect))

	reports := &collectedReports{}
	settled, err := Reconciler{
		Tracker: tracker, Worktrees: pipeline.Worktrees.(ReconcileWorktrees), Store: runs, Publisher: forge, Capacity: 1, HostsRuns: true, Reports: reports,
		Feedback: &fakeTeamFeedback{readings: map[int]publish.FeedbackReading{recorded[0].PullRequest.Number: {
			State:    "OPEN",
			Comments: []publish.FeedbackComment{{ID: 41, Author: "teammate", Body: "Who decides this?", At: time.Now().Add(time.Hour).UTC()}},
		}}},
	}.TakeUpFeedback(context.Background())
	if err != nil || len(settled) != 1 || settled[0].Listed != 1 || settled[0].Failure != "" || len(reports.reported) != 1 {
		t.Fatalf("TakeUpFeedback() = %#v, %v with %d report(s), want the comment listed once", settled, err, len(reports.reported))
	}
	if !strings.Contains(reports.reported[0].Message, "Who decides this?") {
		t.Fatalf("report = %#v, want the comment's words", reports.reported[0])
	}
	crossing.Crossed(t, handoffs.CommentMade, landingGives, reportedTo(reports.reported[0].For))
	if got := len(provider.RequestsForRole(domain.RoleArchitect)); got != askedOwner {
		t.Fatalf("the owner was asked %d more time(s), want none", got-askedOwner)
	}
}
