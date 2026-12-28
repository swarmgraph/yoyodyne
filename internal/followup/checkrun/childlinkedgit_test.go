package checkrun

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/followup"
)

// checkout is a project's main checkout in Git, whose design "tree" has the
// child "links" once it lands.
type checkout struct {
	t    *testing.T
	root string
}

func newCheckout(t *testing.T) checkout {
	t.Helper()
	c := checkout{t: t, root: t.TempDir()}
	c.git("init", "-q", "-b", "main")
	c.write("docs/overview.md", "overview", "overview", "", "[The design](designs/tree.md)")
	c.write("docs/designs/tree.md", "tree", "design", "overview", "No line for its child.")
	c.commit()
	return c
}

func (c checkout) git(args ...string) string {
	c.t.Helper()
	command := exec.Command("git", append([]string{"-C", c.root}, args...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := command.CombinedOutput()
	if err != nil {
		c.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (c checkout) write(file, id, kind, parent, body string) {
	c.t.Helper()
	header := "---\nid: " + id + "\nkind: " + kind + "\ntitle: " + id + "\nstatus: active\n"
	if parent != "" {
		header += "parent: " + parent + "\n"
	}
	location := filepath.Join(c.root, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(location), 0o755); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(location, []byte(header+"---\n"+body+"\n"), 0o644); err != nil {
		c.t.Fatal(err)
	}
}

func (c checkout) commit() string {
	c.t.Helper()
	c.git("add", "-A")
	c.git("commit", "-q", "-m", "documents")
	return c.git("rev-parse", "HEAD")
}

func (c checkout) tree() doctree.AtCommit {
	return doctree.AtCommit{Git: doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: c.root}, Root: c.root,
		Folders: []string{"docs/designs"}, Files: []string{"docs/overview.md"}}
}

// A child lands while the main checkout is held behind the landing, and then
// while it is on another branch that never holds the child. Its follow-up stays
// open through both, and closes once the target branch itself holds the
// parent's line, or no longer holds the child because it was removed.
func TestALinkFollowUpStaysOpenWhileTheMainCheckoutDoesNotShowTheLanding(t *testing.T) {
	t.Parallel()
	for name, settle := range map[string]func(checkout){
		"the parent's line lands": func(c checkout) {
			c.write("docs/designs/tree.md", "tree", "design", "overview", "[The links design](links.md)")
		},
		"the child is removed": func(c checkout) { c.git("rm", "-q", "docs/designs/links.md") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCheckout(t)
			// The landing is a commit the repository holds and main is not at.
			c.git("checkout", "-q", "--detach")
			c.write("docs/designs/links.md", "links", "design", "tree", "What was decided.")
			landed := c.commit()
			c.git("checkout", "-q", "main")

			store := newStore(t)
			offered := openLinkFollowUp()
			offered.ReadFrom = &followup.BranchReading{Branch: "main", Commit: landed}
			written, err := store.Add(offered)
			if err != nil {
				t.Fatal(err)
			}
			runner := &Runner{Store: store, Checks: map[followup.CheckName]Evaluator{followup.CheckChildLinked: &ChildLinked{Tree: c.tree()}}}
			now := start
			round := func() followup.FollowUp {
				t.Helper()
				if ran := runner.Round(context.Background(), now); len(ran.Problems) != 0 {
					t.Fatalf("Round() = %+v", ran)
				}
				now = now.Add(DefaultInterval)
				stored, err := store.Load(written.ID)
				if err != nil {
					t.Fatal(err)
				}
				return stored
			}
			if held := round(); held.State != followup.StateOpen || !strings.Contains(held.LastResult.CouldNotRun, "has to catch up first") {
				t.Fatalf("with main held behind the landing: %+v, want it open and the check not run", held)
			}

			// Main catches up while the checkout is on a branch with no such child.
			c.git("checkout", "-q", "-b", "somebody-elses-work")
			c.git("branch", "-f", "main", landed)
			if away := round(); away.State != followup.StateOpen || away.LastResult.CouldNotRun != "" || !strings.Contains(away.LastResult.Detail, "does not link to its child") {
				t.Fatalf("with the checkout on another branch: %+v, want it open, main's link missing", away)
			}

			c.git("checkout", "-q", "main")
			settle(c)
			c.commit()
			c.git("checkout", "-q", "somebody-elses-work")
			if done := round(); done.State != followup.StatePassed {
				t.Fatalf("once nothing is owed on main: %+v, want it passed", done)
			}
		})
	}
}
