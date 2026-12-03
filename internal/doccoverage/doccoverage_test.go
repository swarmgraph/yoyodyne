package doccoverage

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
)

// repository is a real Git repository for a test, so what is claimed about
// history is claimed about Git rather than about how this package spells a
// command.
type repository struct {
	t   *testing.T
	dir string
}

func newRepository(t *testing.T) repository {
	t.Helper()
	r := repository{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r repository) git(args ...string) string {
	r.t.Helper()
	command := exec.Command("git", args...)
	command.Dir = r.dir
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := command.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes files and commits them at a fixed time, returning the commit.
func (r repository) commit(at time.Time, files map[string]string) string {
	r.t.Helper()
	for name, content := range files {
		full := filepath.Join(r.dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	stamp := at.Format(time.RFC3339)
	command := exec.Command("git", "commit", "-q", "-m", "change")
	command.Dir = r.dir
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp,
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := command.CombinedOutput(); err != nil {
		r.t.Fatalf("git commit: %v\n%s", err, out)
	}
	return r.git("rev-parse", "HEAD")
}

func (r repository) reader() Git {
	return Git{Process: execution.OSProcessRunner{}, Directory: r.dir}
}

var day = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func TestDocumentsAreReadFromHeadersAndInvariantScopes(t *testing.T) {
	t.Parallel()

	set := artifact.Set{Artifacts: []artifact.Artifact{
		{ID: "queue", Title: "The queue", Kind: artifact.KindDesign, Status: artifact.StatusActive, Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: strings.Repeat("a", 40)},
		{ID: "old", Title: "Old", Kind: artifact.KindDesign, Status: artifact.StatusRetired, Covers: []string{"internal/queue"}, CheckedAt: strings.Repeat("a", 40)},
		{ID: "brief", Title: "Brief", Kind: artifact.KindBrief, Status: artifact.StatusActive},
	}}
	invariants := invariant.Set{Active: []invariant.Invariant{{ID: "one-lease", Title: "One lease", Scope: []string{"internal/lease"}, Path: "docs/decisions/invariants/one-lease.md"}}}

	documents := Documents(set, invariants)
	var ids []string
	for _, document := range documents {
		ids = append(ids, document.ID+"="+strings.Join(document.Covers, "+"))
	}
	// The retired design keeps nothing true, so it is not listed; the brief is
	// listed as covering nothing; the invariant's scope is what it covers.
	if got := strings.Join(ids, ","); got != "brief=,one-lease=internal/lease,queue=internal/queue" {
		t.Fatalf("documents = %s", got)
	}
}

func TestCoveringListsTheNearestDocumentFirst(t *testing.T) {
	t.Parallel()

	documents := []Document{
		{ID: "whole", Covers: []string{"internal"}},
		{ID: "folder", Covers: []string{"internal/queue"}},
		{ID: "file", Covers: []string{"internal/queue/order.go"}},
		{ID: "elsewhere", Covers: []string{"internal/queueing"}},
		{ID: "nothing"},
	}
	var ids []string
	for _, document := range Covering(documents, "internal/queue/order.go") {
		ids = append(ids, document.ID)
	}
	// A folder whose name merely begins the same way covers nothing here.
	if got := strings.Join(ids, ","); got != "file,folder,whole" {
		t.Fatalf("covering = %s", got)
	}
}

func TestUncoveredCountsOnlyPartDescriptionsAndSkipsTheDocumentHomes(t *testing.T) {
	t.Parallel()

	documents := []Document{
		{ID: "design", Kind: "design", Covers: []string{"internal/queue"}},
		{ID: "queue-part", Kind: kindPart, Covers: []string{"internal/queue"}},
	}
	files := []string{"internal/queue/order.go", "internal/lease/lease.go", "docs/designs/queue.md", "README.md"}
	got := Uncovered(documents, files, nil, []string{"docs/designs"})
	if strings.Join(got, ",") != "internal/lease/lease.go,README.md" {
		t.Fatalf("uncovered = %v", got)
	}
	// Where the project names its code folders, only files in them are code.
	got = Uncovered(documents, files, []string{"internal"}, []string{"docs/designs"})
	if strings.Join(got, ",") != "internal/lease/lease.go" {
		t.Fatalf("uncovered within the code folders = %v", got)
	}
	// With no part description, a design covering the code does not make it
	// covered.
	got = Uncovered(documents[:1], files, nil, []string{"docs/designs"})
	if strings.Join(got, ",") != "internal/queue/order.go,internal/lease/lease.go,README.md" {
		t.Fatalf("uncovered with no part description = %v", got)
	}
}

func TestStandSaysWhichDocumentsAreBehindTheCode(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	checked := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n", "internal/lease/lease.go": "one\n"})
	repo.commit(day.Add(24*time.Hour), map[string]string{"internal/queue/order.go": "two\n"})
	repo.commit(day.Add(48*time.Hour), map[string]string{"internal/queue/order.go": "three\n"})
	head := repo.commit(day.Add(72*time.Hour), map[string]string{"README.md": "unrelated\n"})

	documents := []Document{
		{ID: "queue", Covers: []string{"internal/queue"}, CheckedAt: checked},
		{ID: "lease", Covers: []string{"internal/lease/lease.go"}, CheckedAt: checked},
		{ID: "scoped-invariant", Kind: KindInvariant, Covers: []string{"internal/lease"}},
		{ID: "stray", Covers: []string{"internal/lease"}, CheckedAt: strings.Repeat("b", 40)},
		{ID: "process"},
	}
	standings, err := Stand(context.Background(), repo.reader(), documents, head, nil)
	if err != nil {
		t.Fatalf("Stand() error = %v", err)
	}
	if len(standings) != 4 {
		t.Fatalf("standings = %#v; the document describing no code is left out", standings)
	}
	queue, lease, invariantStanding, stray := standings[0], standings[1], standings[2], standings[3]
	if queue.State != StateNeedsReview || len(queue.Changes) != 2 || !queue.BehindSince.Equal(day.Add(24*time.Hour)) {
		t.Fatalf("queue = %#v", queue)
	}
	if queue.LateDays(day.Add(96*time.Hour)) != 3 || !strings.Contains(queue.Finding, "2 commits") {
		t.Fatalf("queue late %d days, finding %q", queue.LateDays(day.Add(96*time.Hour)), queue.Finding)
	}
	if lease.State != StateCurrent || lease.Behind() {
		t.Fatalf("lease = %#v", lease)
	}
	if invariantStanding.State != StateNeedsReview || !strings.Contains(invariantStanding.Finding, "no check") {
		t.Fatalf("invariant = %#v", invariantStanding)
	}
	if stray.State != StateNeedsReview || !strings.Contains(stray.Finding, "not a commit on the target branch") {
		t.Fatalf("stray = %#v", stray)
	}
	counts := Count(standings)
	if counts[StateNeedsReview] != 3 || counts[StateCurrent] != 1 || counts[StateNeedsUpdate] != 0 {
		t.Fatalf("counts = %v", counts)
	}
}

func TestCheckHeadersRefusesAMissingPathAndACommitOffTheBranch(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	checked := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n"})
	head := repo.commit(day.Add(time.Hour), map[string]string{"internal/queue/order.go": "two\n"})
	repo.git("checkout", "-q", "-b", "side", checked)
	side := repo.commit(day.Add(2*time.Hour), map[string]string{"side.txt": "off the branch\n"})
	repo.git("checkout", "-q", "main")

	documents := []Document{
		{ID: "good", Path: "docs/designs/good.md", Covers: []string{"internal/queue", "internal/queue/order.go"}, CheckedAt: checked},
		{ID: "missing", Path: "docs/designs/missing.md", Covers: []string{"internal/gone"}, CheckedAt: checked},
		{ID: "side", Path: "docs/designs/side.md", Covers: []string{"internal/queue"}, CheckedAt: side},
		{ID: "unknown", Path: "docs/designs/unknown.md", Covers: []string{"internal/queue"}, CheckedAt: strings.Repeat("c", 40)},
		{ID: "scoped", Kind: KindInvariant, Covers: []string{"internal/nowhere"}},
	}
	problems, err := CheckHeaders(context.Background(), repo.reader(), documents, head)
	if err != nil {
		t.Fatalf("CheckHeaders() error = %v", err)
	}
	var got []string
	for _, problem := range problems {
		got = append(got, problem.ID)
	}
	if strings.Join(got, ",") != "missing,side,unknown" {
		t.Fatalf("problems = %v", problems)
	}
	if !strings.Contains(problems[0].Reason, `covers "internal/gone"`) || !strings.Contains(problems[1].Reason, "not a commit on the target branch") {
		t.Fatalf("problems = %v", problems)
	}
}

// A checkout made without its history, as a CI checkout is by default, holds
// none of the commits a header was checked at. The check says it cannot tell
// and why, rather than calling the header wrong; given the whole history, the
// same header passes and one truly off the branch still fails.
func TestCheckHeadersCannotTellInAShallowCheckout(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	checked := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n"})
	repo.commit(day.Add(time.Hour), map[string]string{"internal/queue/order.go": "two\n"})
	head := repo.commit(day.Add(2*time.Hour), map[string]string{"internal/queue/order.go": "three\n"})

	shallow := repository{t: t, dir: filepath.Join(t.TempDir(), "shallow")}
	repo.git("clone", "-q", "--depth", "1", "file://"+repo.dir, shallow.dir)
	if got := shallow.git("rev-parse", "--is-shallow-repository"); got != "true" {
		t.Fatalf("the clone is not shallow: %q", got)
	}

	documents := []Document{{ID: "good", Path: "docs/designs/good.md", Covers: []string{"internal/queue"}, CheckedAt: checked}}
	problems, err := CheckHeaders(context.Background(), shallow.reader(), documents, head)
	if err != nil {
		t.Fatalf("CheckHeaders() in the shallow checkout error = %v", err)
	}
	if len(problems) != 1 || !problems[0].CannotTell || problems[0].ID != "good" ||
		!strings.Contains(problems[0].Reason, "cannot tell") || !strings.Contains(problems[0].Reason, "without the branch's history") ||
		strings.Contains(problems[0].Reason, "is not a commit on the target branch") {
		t.Fatalf("problems in the shallow checkout = %v; want one saying it cannot tell, naming the document and why", problems)
	}

	shallow.git("fetch", "-q", "--unshallow")
	documents = append(documents, Document{ID: "unknown", Path: "docs/designs/unknown.md", Covers: []string{"internal/queue"}, CheckedAt: strings.Repeat("c", 40)})
	problems, err = CheckHeaders(context.Background(), shallow.reader(), documents, head)
	if err != nil {
		t.Fatalf("CheckHeaders() with the whole history error = %v", err)
	}
	if len(problems) != 1 || problems[0].ID != "unknown" || problems[0].CannotTell || !strings.Contains(problems[0].Reason, "not a commit on the target branch") {
		t.Fatalf("problems with the whole history = %v; want only the commit off the branch", problems)
	}
}

func TestTheReadingCopyHoldsTheDocumentsAsHeadHoldsThem(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	first := repo.commit(day, map[string]string{"docs/designs/queue.md": "first\n"})
	// The state folder is pinned by its real path, as the harness's own is.
	state, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var folder string
	folder, err = RefreshReadingCopy(context.Background(), repo.reader(), state, first, []string{"docs/designs/queue.md"})
	if err != nil {
		t.Fatalf("RefreshReadingCopy() error = %v", err)
	}
	if content, _ := os.ReadFile(filepath.Join(folder, "docs/designs/queue.md")); string(content) != "first\n" {
		t.Fatalf("copy = %q", content)
	}
	// An uncommitted edit in the checkout is never what the copy shows.
	if err := os.WriteFile(filepath.Join(repo.dir, "docs/designs/queue.md"), []byte("being edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo.git("checkout", "--", "docs/designs/queue.md")
	second := repo.commit(day.Add(time.Hour), map[string]string{"docs/designs/queue.md": "second\n"})
	moved, err := RefreshReadingCopy(context.Background(), repo.reader(), state, second, []string{"docs/designs/queue.md"})
	if err != nil {
		t.Fatalf("RefreshReadingCopy() error = %v", err)
	}
	if content, _ := os.ReadFile(filepath.Join(moved, "docs/designs/queue.md")); string(content) != "second\n" {
		t.Fatalf("copy after main moved = %q", content)
	}
	// The copy of the earlier head is gone, so only one copy is ever kept.
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("the copy of the earlier head is still there: %v", err)
	}
	if !strings.HasPrefix(moved, filepath.Join(state, ReadingCopyDirectory)) || strings.HasPrefix(moved, repo.dir) {
		t.Fatalf("the copy is at %s, not under the state folder", moved)
	}
}

func TestLinks(t *testing.T) {
	t.Parallel()

	if got := OpenURL("", "/Users/someone/state/copy/docs/a b.md"); got != "vscode://file/Users/someone/state/copy/docs/a%20b.md" {
		t.Fatalf("OpenURL = %s", got)
	}
	if got := OpenURL("cursor", "/x/y.md"); got != "cursor://file/x/y.md" {
		t.Fatalf("OpenURL(cursor) = %s", got)
	}
	if got := OpenURL("notepad", "/x/y.md"); got != "" {
		t.Fatalf("OpenURL(unknown) = %s", got)
	}
	for remote, want := range map[string]string{
		"git@github.com:owner/repository.git":       "https://github.com/owner/repository",
		"https://github.com/owner/repository.git":   "https://github.com/owner/repository",
		"https://github.com/owner/repository":       "https://github.com/owner/repository",
		"ssh://git@github.com/owner/repository.git": "https://github.com/owner/repository",
		"https://gitlab.com/owner/repository.git":   "",
		"/some/local/path":                          "",
	} {
		if got := WebRepository(remote); got != want {
			t.Errorf("WebRepository(%q) = %q, want %q", remote, got, want)
		}
	}
	if got := CompareURL("https://github.com/o/r", "aaa", "bbb"); got != "https://github.com/o/r/compare/aaa...bbb" {
		t.Fatalf("CompareURL = %s", got)
	}
}

// Every editor the configuration accepts has an Open link, so a project can
// name none this package cannot make a link for.
func TestEveryConfiguredEditorHasAnOpenLink(t *testing.T) {
	t.Parallel()

	for _, editor := range config.DashboardEditors {
		if OpenURL(editor, "/x.md") == "" {
			t.Errorf("the configuration accepts the editor %q, and no Open link is made for it", editor)
		}
	}
	if config.DefaultDashboardEditor != DefaultEditor {
		t.Errorf("the configuration's default editor %q is not this package's %q", config.DefaultDashboardEditor, DefaultEditor)
	}
}
