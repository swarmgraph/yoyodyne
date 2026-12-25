package cli

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// A running copy's build is placed against the build on disk by a real
// repository's history: a later commit is newer, an earlier one older, the same
// commit current, a commit on a separate branch neither, and a revision the
// repository does not hold is never called older.
func TestTheRepositoryPlacesACopysBuildAgainstTheBuildOnDisk(t *testing.T) {
	t.Parallel()
	repository := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		command := exec.Command("git", append([]string{"-C", repository}, args...)...)
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.test",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.test")
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(message string) string {
		t.Helper()
		git("commit", "-q", "--allow-empty", "-m", message)
		return git("rev-parse", "HEAD")
	}
	git("init", "-q", "-b", "main")
	older := commit("older")
	deployed := commit("deployed")
	newer := commit("newer")
	git("checkout", "-q", "-b", "aside", older)
	aside := commit("aside")

	order := repositoryDeployments{repository: repository, runner: execution.OSProcessRunner{}, timeout: time.Minute}
	ctx := context.Background()
	if ahead, behind, err := order.Apart(ctx, newer, deployed); err != nil || ahead != 1 || behind != 0 {
		t.Fatalf("Apart(newer, deployed) = %d, %d, %v; want 1, 0", ahead, behind, err)
	}
	for _, tc := range []struct {
		name, build string
		want        readmodel.BuildPlace
	}{
		{"newer", newer, readmodel.BuildNewer},
		{"older", older, readmodel.BuildOlder},
		{"matching", deployed, readmodel.BuildCurrent},
		{"on another branch", aside, readmodel.BuildOther},
		{"not in this repository", strings.Repeat("a", 40), readmodel.BuildOther},
		{"not a revision", "--upload-pack=touch /tmp/x", readmodel.BuildOther},
	} {
		if got := readmodel.PlaceBuild(ctx, order, tc.build, deployed); got != tc.want {
			t.Errorf("a build %s is placed %q, want %q", tc.name, got, tc.want)
		}
	}
}
