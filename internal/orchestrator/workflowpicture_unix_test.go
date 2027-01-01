//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package orchestrator

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The picture and a run choose the same models for a developer slot. Each run
// is carried out in a slot, one of them with its first model out of capacity,
// and what the providers were asked for is what the picture shows for it.
func TestThePictureAndARunChooseTheSameModelsForASlot(t *testing.T) {
	t.Parallel()
	nothing := func(backend.RunRequest) *backend.UsageLimit { return nil }
	full := func(backend.RunRequest) *backend.UsageLimit { return &backend.UsageLimit{Kind: "five_hour"} }
	const labeled = "on work labeled small, except in developer slot 2"
	for _, test := range []struct {
		name  string
		slot  int
		codex func(backend.RunRequest) *backend.UsageLimit
		// when is the picture's words for each model the run asks for, in order.
		when []string
	}{
		{"a slot with no pair", 1, nothing, []string{labeled}},
		{"a slot with a pair", 2, nothing, []string{"in developer slot 2"}},
		{"a pair whose first has no capacity", 2, full, []string{"in developer slot 2", "in developer slot 2, when the slot's first model has no capacity"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			repository, worktreeRoot, store := restartableFixture(t)
			tracker := routedTracker()
			tracker.Item.Labels = []string{"small"}
			claude := newRoutedProvider(domain.BackendClaudeCode, "claude-session", nothing, writeRoutedFeature)
			codex := newRoutedProvider(domain.BackendCodex, "codex-session", test.codex, writeRoutedFeature)
			slots := routedSlots([2]*domain.EndpointSpec{}, [2]*domain.EndpointSpec{codexSol, claudeSonnet})
			pipeline := routedPipeline(t, repository, worktreeRoot, store, tracker, claude, codex, slots)
			pipeline.Config.Execution.DeveloperModels = []config.DeveloperModelRule{{Label: "small", Model: "haiku"}}

			var asked []string
			note := func(provider *routedProvider) {
				respond := provider.fake.Respond
				provider.fake.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
					asked = append(asked, fmt.Sprintf("%s of %s", request.Model, provider.name))
					return respond(request)
				}
			}
			note(claude)
			note(codex)
			picture := readmodel.ReadWorkflowPicture(pipeline.Config, config.Unread{}, chat.MayGive)
			if _, err := pipeline.Run(withDeveloperSlot(context.Background(), test.slot), tracker.Item.ID); err != nil {
				t.Fatalf("Run() error = %v", err)
			}

			at := slices.IndexFunc(picture.Boxes, func(b readmodel.PictureBox) bool { return b.Name == pipeline.developerName() })
			var shown []string
			for _, when := range test.when {
				for _, line := range picture.Boxes[at].Models {
					if line.When == when {
						shown = append(shown, fmt.Sprintf("%s of %s", line.Model, line.Provider))
					}
				}
			}
			if len(shown) != len(test.when) || !slices.Equal(asked, shown) {
				t.Errorf("the run asked for %q, and the picture shows %q", asked, shown)
			}
		})
	}
}

// The picture and a document's run choose the same model for its review where
// the reviewer has a fallback: the run records no pair, so it asks for the
// model the picture shows for documents, asks for it again after a usage
// limit, and never asks the fallback.
func TestThePictureAndADocumentsRunChooseTheSameReviewerModel(t *testing.T) {
	t.Parallel()
	const fallsBack = "when its own model has no capacity, except on reviews of changes no developer made"
	for _, test := range []struct {
		name    string
		models  config.ReviewerModels
		limited bool
		// when is the picture's words for each model the run asks for, in order.
		when []string
	}{
		{"documents on the cheaper model", config.ReviewerModels{Documents: config.ModelKindCheaper}, false, []string{"on reviews of documents"}},
		{"the cheaper model out of capacity", config.ReviewerModels{Documents: config.ModelKindCheaper}, true, []string{"on reviews of documents", "on reviews of documents"}},
		{"documents compared", config.ReviewerModels{CompareDocuments: true}, false, []string{"for all work not named below", "on a second review of each document, which decides nothing"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, _, provider, pipeline, runs := automaticFixture(t)
			pipeline = waiting(pipeline, &pausingClock{now: baseTime}, 48*time.Hour, 48*time.Hour)
			agent := pipeline.Config.Agents["reviewer"]
			agent.Failover = config.Failover{Enabled: true, Model: "haiku"}
			pipeline.Config.Agents["reviewer"] = agent
			pipeline.Config.Execution.ReviewerModels = test.models
			pipeline.ReviewerFor = func(endpoint runstate.RoutedEndpoint) (ChangeReviewer, bool) {
				return review.Reviewer{Backend: provider, Model: requestedModel(endpoint)}, true
			}
			if _, routed, err := pipeline.reviewerPair(); err != nil || !routed {
				t.Fatalf("reviewerPair() = %v, %v; want the reviewer's fallback in force", routed, err)
			}
			original, limited := provider.Respond, test.limited
			provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
				if request.Role == domain.RoleArchitect {
					return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "author-session", FinalText: submittedDesign("recovery-design", "# Recovery\n\nThe owner's exact words.")}, nil
				}
				if request.Role == domain.RoleReviewer && limited {
					limited = false
					return backend.RunResult{Backend: domain.BackendClaudeCode, IsError: true, StopReason: "usage_limit",
						UsageLimit: &backend.UsageLimit{Kind: "five_hour", ResetsAt: baseTime.Add(time.Hour)},
						Process:    execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1}, LastEvent: request.LastSequence}, nil
				}
				return original(request)
			}
			options, _ := publicationConversation(t, pipeline, provider)
			session, err := chat.Open(options)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := session.Send(context.Background(), "Write the design."); err != nil {
				t.Fatal(err)
			}
			if recorded := documentRuns(t, runs); len(recorded) != 1 || recorded[0].Status != runstate.StatusSucceeded {
				t.Fatalf("runs = %+v, want the one document landed", recorded)
			}

			var asked, shown []string
			for _, request := range provider.RequestsForRole(domain.RoleReviewer) {
				asked = append(asked, request.Model)
			}
			picture := readmodel.ReadWorkflowPicture(pipeline.Config, config.Unread{}, chat.MayGive)
			at := slices.IndexFunc(picture.Boxes, func(b readmodel.PictureBox) bool { return b.Name == "reviewer" })
			byWhen := map[string]string{}
			for _, line := range picture.Boxes[at].Models {
				byWhen[line.When] = line.Model
			}
			for _, when := range test.when {
				shown = append(shown, byWhen[when])
			}
			if !slices.Equal(asked, shown) || byWhen[fallsBack] != "haiku" {
				t.Errorf("the run's reviews asked for %q, and the picture shows %q in %v", asked, shown, byWhen)
			}
		})
	}
}
