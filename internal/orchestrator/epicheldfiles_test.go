package orchestrator

// A run epic mode holds because its item is outside the named epics keeps no
// member from starting over the files they share (takeOutsideEpics), and is
// brought up to date with the member's landed change when it may go on.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestAnEpicMemberStartsPastARunHeldOutsideTheEpicsOverTheFilesTheyShare(t *testing.T) {
	t.Parallel()
	const held, shared = "yoyodyne-task", "internal/shared/file.go"
	epics := newEpicSwitch(t)
	harness := newRealScheduleHarness(t, 1, held, blockedMember)
	harness.Mu.Lock()
	for i := range harness.Items {
		harness.Items[i].Description = "conflict-surface: " + shared
	}
	harness.Mu.Unlock()
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		if request.Role != domain.RoleDeveloper {
			return nil
		}
		// The first run is the held item's: epic mode is turned on under it, so
		// it waits before its review with its change kept.
		item := held
		if _, err := os.Stat(filepath.Join(request.WorkingDirectory, held+".txt")); err == nil || !strings.Contains(request.WorkingDirectory, held) {
			item = blockedMember
		} else if err := epics.on(); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(request.WorkingDirectory, item+".txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict)
	start := func(ctx context.Context, id string, selection runstate.Selection) (Outcome, error) {
		pipeline := automatic(newSharedPipeline(t, harness.repository, harness.worktreeRoot, harness.store, harness, provider, []string{"exit 0"}), provider)
		pipeline.Config.Execution.MaxConcurrentDevelopers = 1
		pipeline.Selection, pipeline.MayStart = selection, epics.decide
		// Two runs are on record at once, so each needs an identifier of its own.
		pipeline.NewRunID = runstate.NewRunID
		return pipeline.Run(ctx, id)
	}
	schedule := func() Schedule {
		t.Helper()
		made, err := Scheduler{Open: func(ctx context.Context) (Pull, error) {
			pull, err := harness.open(ctx)
			pull.Continuations, pull.Start, pull.MayStart = harnessContinuations{harness: harness}, start, epics.decide
			return pull, err
		}}.Schedule(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return made
	}
	startedFor := func(pass Schedule, id string) (Started, bool) {
		for _, started := range pass.Started {
			if started.WorkItemID == id {
				return started, true
			}
		}
		return Started{}, false
	}

	first := schedule()
	heldStart, ok := startedFor(first, held)
	if !ok || !heldStart.Outcome.Paused || heldStart.Outcome.PausedByEpic == nil {
		t.Fatalf("first pass = %s, want %s started and paused for its epic", first.Render(), held)
	}
	heldRun := heldStart.Outcome.RunID
	waitsForEpic(t, harness.store, heldRun)

	// The member names the same file as the held run and starts anyway, in the
	// slot the held run gave back, saying what it was started past.
	member, ok := startedFor(first, blockedMember)
	for pass := 0; !ok && pass < 2; pass++ {
		member, ok = startedFor(schedule(), blockedMember)
	}
	if member.Outcome.Integration == nil {
		t.Fatalf("the epic member was not started and landed past the held run")
	}
	if !strings.Contains(member.Reason, "It was started although "+heldRun+" ("+held+") shares the surface "+shared) {
		t.Fatalf("member's selection reason = %q, want it to name the held run and the shared file", member.Reason)
	}
	waitsForEpic(t, harness.store, heldRun)

	// Once the operator adds the held item, it goes on and is brought up to date
	// with the member's change before it lands.
	if err := epics.permits(held)["its item is added"](); err != nil {
		t.Fatal(err)
	}
	var resumed Started
	for pass := 0; pass < 3; pass++ {
		if found, started := startedFor(schedule(), held); started && found.Outcome.RunID == heldRun {
			resumed = found
			break
		}
	}
	if resumed.Outcome.Integration == nil {
		t.Fatalf("the held run did not go on and land once its item was added")
	}
	landed := member.Outcome.Integration.TargetCommit
	if got := resumed.Outcome.Integration.PreviousTargetCommit; got != landed {
		t.Fatalf("the held run landed on %s, want it brought up to date with the member's landing %s", got, landed)
	}
	if err := exec.Command("git", "-C", harness.repository, "merge-base", "--is-ancestor", landed, resumed.Outcome.Integration.TargetCommit).Run(); err != nil {
		t.Fatalf("the member's landing is not under the held run's: %v", err)
	}
	for _, file := range []string{held + ".txt", blockedMember + ".txt"} {
		if err := exec.Command("git", "-C", harness.repository, "cat-file", "-e", "main:"+file).Run(); err != nil {
			t.Fatalf("main lacks %s: %v", file, err)
		}
	}
}
