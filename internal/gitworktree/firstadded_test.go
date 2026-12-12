package gitworktree

import (
	"context"
	"strings"
	"testing"
)

// The commit that first added a file is the side branch's own commit that wrote
// it, not the merge that brought it in, and a later revision of the file on the
// branch does not move it.
func TestFirstAddedIsTheCommitThatWroteTheFileFirst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repository := newRepository(t)
	manager := newManager(t, repository, t.TempDir())
	head := func() string { return strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD")) }
	before := head()

	runGit(t, repository, "checkout", "-b", "work")
	writeFile(t, repository, "docs/design.md", "first\n")
	runGit(t, repository, "add", "docs/design.md")
	runGit(t, repository, "commit", "-m", "add the design")
	added := head()
	runGit(t, repository, "checkout", "main")
	runGit(t, repository, "merge", "--no-ff", "-m", "merge the design", "work")
	merged := head()
	writeFile(t, repository, "docs/design.md", "revised\n")
	runGit(t, repository, "commit", "-am", "revise the design")
	revised := head()

	for _, from := range []string{merged, revised} {
		if first, err := manager.FirstAdded(ctx, from, "docs/design.md"); err != nil || first != added {
			t.Errorf("FirstAdded(%s) = %q, %v, want the commit that wrote it, %s", from, first, err, added)
		}
	}
	if first, err := manager.FirstAdded(ctx, before, "docs/design.md"); err != nil || first != "" {
		t.Errorf("FirstAdded() before the design existed = %q, %v, want none", first, err)
	}
	if first, err := manager.FirstAdded(ctx, revised, "docs/never.md"); err != nil || first != "" {
		t.Errorf("FirstAdded() of a file never added = %q, %v, want none", first, err)
	}
	if _, err := manager.FirstAdded(ctx, "main", "docs/design.md"); err == nil {
		t.Error("FirstAdded() accepted a commit that is not a full commit id")
	}

	if descends, err := manager.CommitDescendsFrom(ctx, added, revised); err != nil || !descends {
		t.Errorf("CommitDescendsFrom(added, revised) = %v, %v, want true", descends, err)
	}
	if descends, err := manager.CommitDescendsFrom(ctx, added, added); err != nil || !descends {
		t.Errorf("CommitDescendsFrom of a commit and itself = %v, %v, want true", descends, err)
	}
	if descends, err := manager.CommitDescendsFrom(ctx, added, before); err != nil || descends {
		t.Errorf("CommitDescendsFrom(added, before) = %v, %v, want false", descends, err)
	}
}
