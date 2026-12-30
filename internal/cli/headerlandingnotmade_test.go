package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// stillTrueAsker answers every check of the pass that the document holds.
type stillTrueAsker struct{ asked int }

func (a *stillTrueAsker) Ask(context.Context, budget.Permission, doccheck.Request) (doccheck.Reply, error) {
	a.asked++
	return doccheck.Reply{Text: `{"answer": "still true", "why": "fine"}`, Model: "haiku"}, nil
}

// In a project that does not integrate by itself, and in one that keeps its
// documents in a repository of their own, the weekly header landing is not
// made: the pipeline is not asked for it, the day's check is made, and yoyo
// status has no problem to show however many passes go by.
func TestAProjectThatMakesNoHeaderLandingHasNoRefusalAndNoProblem(t *testing.T) {
	t.Parallel()
	byHand, apart := config.Config{}, config.Config{}
	byHand.Approvals.Integration = domain.ApprovalHuman
	apart.Approvals.Integration = domain.ApprovalAutomatic
	apart.Product.IntentRepository = "intent"
	for name, each := range map[string]struct {
		cfg config.Config
		why string
	}{
		"does not integrate by itself":   {byHand, "only where the project integrates automatically"},
		"separate documents' repository": {apart, "companion intent repository"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := t.TempDir()
			gitIn(t, repo, "init", "-q", "-b", "main")
			commit := func(code string) string {
				t.Helper()
				for path, text := range map[string]string{"queue/order.go": code, "docs/designs/queue.md": "# The queue\n"} {
					if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, path)), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(repo, path), []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				gitIn(t, repo, "add", "-A")
				gitIn(t, repo, "commit", "-q", "-m", "queue")
				return gitIn(t, repo, "rev-parse", "HEAD")
			}
			documents := []doccoverage.Document{{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"queue"}, CheckedAt: commit("one\n")}}
			record, err := doccheck.NewRecord(t.TempDir(), "yoyodyne")
			if err != nil {
				t.Fatal(err)
			}
			ask := &stillTrueAsker{}
			week := doccheck.Budget{WeekStart: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), NextWeek: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), Unlimited: true}
			ended := make(chan struct{}, 4)
			for day := range 2 {
				commit(strings.Repeat("more\n", day+1))
				now := time.Date(2026, 12, 2+day, 20, 0, 0, 0, time.UTC)
				watch := &doccheck.PassWatch{Record: record, Pass: func() (doccheck.UpkeepPass, error) {
					return doccheck.UpkeepPass{
						Git:       doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repo},
						Documents: func() ([]doccoverage.Document, error) { return documents, nil },
						Asker:     ask, Record: record, Now: func() time.Time { return now },
						Budget:  func() (doccheck.Budget, error) { return week, nil },
						Headers: headerLander{pipeline: orchestrator.Pipeline{Config: each.cfg}},
					}, nil
				}, Log: func(format string, _ ...any) {
					// The last thing the pass says, after its start is recorded.
					if strings.Contains(format, "is not made here") {
						ended <- struct{}{}
					}
				}}
				watch.Look(context.Background(), now)
				select {
				case <-ended:
				case <-time.After(30 * time.Second):
					t.Fatal("the pass did not say the landing is not made here")
				}
			}
			if ask.asked != 2 {
				t.Fatalf("checks made = %d, want one each day", ask.asked)
			}
			lines, err := record.Headers()
			if err != nil || len(lines) != 1 || lines[0].Outcome != doccheck.HeaderNotMade || !strings.Contains(lines[0].Reason, each.why) {
				t.Fatalf("lines = %+v, %v; want one saying the landing was not made and why", lines, err)
			}
			if landings, err := record.RefusedLandings(); err != nil || len(landings) != 0 {
				t.Fatalf("refused landings = %+v, %v", landings, err)
			}
			for _, problem := range readmodel.ReadStanding(context.Background(), readmodel.Sources{DocumentPassStarts: record}).Problems {
				if problem.Entry.Kind == readmodel.AttentionFailingTask {
					t.Fatalf("status shows %q", problem.Entry.What())
				}
			}
		})
	}
}
