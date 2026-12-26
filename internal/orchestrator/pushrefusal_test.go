package orchestrator

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
)

// scanForSecrets makes a bare remote refuse, in the words GitHub's push
// protection uses, any push bringing a commit whose files include secret.txt.
// Like GitHub it reads every commit the push brings, not only the tip.
func scanForSecrets(t *testing.T, remote string) {
	t.Helper()
	script := `#!/bin/sh
while read -r old new ref; do
	for commit in $(git rev-list "$new" --not --all); do
		if git ls-tree -r --name-only "$commit" | grep -qx secret.txt; then
			echo "error: GH013: Repository rule violations found for $ref." >&2
			echo "- GITHUB PUSH PROTECTION" >&2
			echo "  - Push cannot contain secrets" >&2
			echo "    —— OpenAI API Key ——" >&2
			echo "     locations:" >&2
			echo "       - commit: $commit" >&2
			echo "         path: secret.txt:1" >&2
			exit 1
		fi
	done
done
exit 0
`
	if err := os.WriteFile(filepath.Join(remote, "hooks", "pre-receive"), []byte(script), 0o700); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}

// A push the forge refuses for a secret in the change goes back to the
// developer as a repair round with the forge's words in it, rather than ending
// the run, and the repaired change is pushed as one commit onto the base, so
// the refused commit is never offered to the forge again.
func TestAPushRefusedForASecretGoesBackToTheDeveloperAsARepairRound(t *testing.T) {
	t.Parallel()

	repository, remote := publishedRepository(t)
	scanForSecrets(t, remote)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	forge := &orchestratortest.Forge{Remote: remote}
	attempts := 0
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		attempts++
		if attempts == 1 {
			if err := os.WriteFile(filepath.Join(request.WorkingDirectory, "secret.txt"), []byte("a key written out whole\n"), 0o600); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
		}
		return os.Remove(filepath.Join(request.WorkingDirectory, "secret.txt"))
	}, approveVerdict)
	pipeline, store := newPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})
	base := publishedCommit(t, repository, "main")

	outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
	if err != nil {
		t.Fatalf("Run() error = %v, want the refusal repaired and the change landed", err)
	}
	if !outcome.WorkItemClosed {
		t.Fatalf("outcome = %#v, want the item closed once the repaired change landed", outcome)
	}

	developers := provider.RequestsForRole(domain.RoleDeveloper)
	if len(developers) != 2 {
		t.Fatalf("developer invoked %d times, want the first attempt and one repair round", len(developers))
	}
	repair := developers[1].Prompt
	for _, want := range []string{
		"The forge refused to accept the push of your change",
		"This is repair attempt 1 of",
		"Push cannot contain secrets",
		"path: secret.txt:1",
	} {
		if !strings.Contains(repair, want) {
			t.Errorf("repair prompt does not carry %q:\n%s", want, repair)
		}
	}

	state, err := store.Load(pipelineRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if state.RepairAttempts != 1 {
		t.Errorf("repair attempts = %d, want the refusal charged one repair round", state.RepairAttempts)
	}
	refusal := state.PushRefusal
	if refusal == nil {
		t.Fatal("the run record does not say the push was refused")
	}
	if !strings.Contains(refusal.Says, "Push cannot contain secrets") || !refusal.HandedBack || refusal.Onto != base || refusal.Rebuilt == "" {
		t.Fatalf("push refusal = %#v, want the forge's words, handed back, and the repair rebuilt onto the base %s", refusal, base)
	}
	if parent := strings.TrimSpace(gitOutput(t, repository, "rev-parse", refusal.Rebuilt+"^")); parent != base {
		t.Errorf("rebuilt commit's parent = %s, want the base %s, so the refused commit is not in what was pushed", parent, base)
	}
	if exec.Command("git", "-C", remote, "cat-file", "-e", refusal.Commit).Run() == nil {
		t.Errorf("the remote holds the refused commit %s", refusal.Commit)
	}
}

// A refusal for anything other than what the change carries is not the
// developer's to repair: it ends the run as it did, with no repair round spent
// and nothing recorded as a refusal of the content.
func TestAPushRefusedForTheBranchIsNotChargedToTheDeveloper(t *testing.T) {
	t.Parallel()

	repository, remote := publishedRepository(t)
	script := "#!/bin/sh\necho \"error: GH006: Protected branch update failed\" >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(remote, "hooks", "pre-receive"), []byte(script), 0o700); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	forge := &orchestratortest.Forge{Remote: remote}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict)
	pipeline, store := newPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})

	_, err := pipeline.Run(context.Background(), "yoyodyne-task")
	if err == nil || !strings.Contains(err.Error(), "Protected branch update failed") {
		t.Fatalf("Run() error = %v, want the refusal to stop the run", err)
	}
	var failing checkFailure
	if errors.As(err, &failing) {
		t.Fatalf("Run() error = %v, want no failed check made of it", err)
	}
	if developers := provider.RequestsForRole(domain.RoleDeveloper); len(developers) != 1 {
		t.Errorf("developer invoked %d times, want no repair round", len(developers))
	}
	state, err := store.Load(pipelineRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if state.RepairAttempts != 0 || state.PushRefusal != nil {
		t.Errorf("repair attempts = %d, push refusal = %#v; want nothing charged or recorded as the change's", state.RepairAttempts, state.PushRefusal)
	}
}
