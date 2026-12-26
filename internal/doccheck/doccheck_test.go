package doccheck

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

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

func (r repository) commit(files map[string]string) string {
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
	r.git("commit", "-q", "-m", "change")
	return r.git("rev-parse", "HEAD")
}

func (r repository) reader() doccoverage.Git {
	return doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: r.dir}
}

// asker answers every check with the reply it holds and remembers what it
// was asked.
type asker struct {
	mu    sync.Mutex
	reply string
	err   error
	asked []Request
}

func (a *asker) Ask(_ context.Context, permit budget.Permission, request Request) (Reply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !permit.Granted() {
		return Reply{}, errors.New("not permitted")
	}
	a.asked = append(a.asked, request)
	return Reply{Text: a.reply, Model: "haiku", CostUSD: 0.01, CostKnown: true}, a.err
}

var at = time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)

func checker(t *testing.T, repo repository, ask *asker, documents []doccoverage.Document) Checker {
	t.Helper()
	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	return Checker{
		Git:       repo.reader(),
		Documents: func() ([]doccoverage.Document, []string, error) { return documents, []string{"docs/designs"}, nil },
		Asker:     ask,
		Record:    record,
		Now:       func() time.Time { return at },
	}
}

func TestALandingInCoveredCodeIsCheckedOnceForEachCoveringDocument(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{
		"internal/queue/order.go": "one\n", "internal/lease/lease.go": "one\n",
		"docs/designs/queue.md": "# The queue\nIt orders by age.\n", "docs/designs/lease.md": "# The lease\n",
		"docs/designs/whole.md": "# Everything\n",
	})
	landing := repo.commit(map[string]string{"internal/queue/order.go": "two\n", "README.md": "unrelated\n"})
	documents := []doccoverage.Document{
		{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}},
		{ID: "whole", Title: "Everything", Path: "docs/designs/whole.md", Covers: []string{"internal"}},
		{ID: "lease", Title: "The lease", Path: "docs/designs/lease.md", Covers: []string{"internal/lease"}},
	}
	ask := &asker{reply: "Here it is:\n```json\n{\"answer\": \"Untrue\", \"why\": \"The order is now two.\"}\n```"}
	c := checker(t, repo, ask, documents)

	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil {
		t.Fatalf("CheckLanding() error = %v", err)
	}
	if len(checks) != 2 || len(ask.asked) != 2 || checks[0].DocumentID != "queue" || checks[1].DocumentID != "whole" {
		t.Fatalf("checks = %+v; the lease's code did not change", checks)
	}
	first := checks[0]
	if first.Answer != doccoverage.AnswerUntrue || first.Reason != "The order is now two." || first.Commit != landing || !first.Spent || first.CostUSD != 0.01 || !first.CostKnown || first.Model != "haiku" {
		t.Fatalf("first check = %+v", first)
	}
	// The check is handed the document whole and the change to its covered
	// paths only, and its cost line is named by the check.
	prompt := ask.asked[0].Prompt
	if !strings.Contains(prompt, "It orders by age.") || !strings.Contains(prompt, "+two") || strings.Contains(prompt, "unrelated") || ask.asked[0].ID != first.ID {
		t.Fatalf("prompt = %q", prompt)
	}
	latest, err := c.Record.Latest()
	if err != nil || latest["queue"].Answer != doccoverage.AnswerUntrue || latest["whole"].Commit != landing {
		t.Fatalf("record = %+v, %v", latest, err)
	}
}

func TestDocumentsOnlyOwnRevisionsAndOversizedChangesSpendNothing(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": "# The queue\n", "docs/designs/big.md": "# Big\n"})
	documents := []doccoverage.Document{
		{ID: "queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}},
		{ID: "big", Path: "docs/designs/big.md", Covers: []string{"internal/queue"}},
	}
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, documents)

	documentsOnly := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue, revised\n"})
	if checks, err := c.CheckLanding(context.Background(), documentsOnly); err != nil || len(checks) != 0 {
		t.Fatalf("a landing of documents only: %+v, %v", checks, err)
	}
	// The queue design's own revision is not checked against it; the other
	// design covering the same code is, and its oversized change is not sent.
	// Five files of 40 KiB each are five parts of the change, more than one
	// check may take.
	files := map[string]string{"docs/designs/queue.md": "# The queue, again\n"}
	for index := 0; index < MaxChangeParts+1; index++ {
		files[fmt.Sprintf("internal/queue/file%d.go", index)] = strings.Repeat("x\n", 20<<10)
	}
	ownRevision := repo.commit(files)
	checks, err := c.CheckLanding(context.Background(), ownRevision)
	if err != nil {
		t.Fatalf("CheckLanding() error = %v", err)
	}
	if len(checks) != 1 || checks[0].DocumentID != "big" || checks[0].Answer != doccoverage.AnswerCannotTell || checks[0].Spent || !strings.Contains(checks[0].Reason, "5 parts of at most 64 KiB, more than the 4 one check may take, so nothing was sent") {
		t.Fatalf("checks = %+v", checks)
	}
	if len(ask.asked) != 0 {
		t.Fatalf("asked %d times, want none", len(ask.asked))
	}
}

func TestAnAnswerThatCannotBeReadIsRecordedAsCannotTell(t *testing.T) {
	t.Parallel()

	for reply, says := range map[string]string{
		"I think it is fine.":                       "did not answer with the JSON object",
		`{"answer": "probably", "why": "hmm"}`:      `answered "probably"`,
		`{"answer": "still true", "why": "fine"} }`: "could not be read",
	} {
		if _, _, err := readReply(reply); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("readReply(%q) error = %v, want it to say %q", reply, err, says)
		}
	}
	repo := newRepository(t)
	repo.commit(map[string]string{"internal/a.go": "one\n", "docs/designs/a.md": "# A\n"})
	landing := repo.commit(map[string]string{"internal/a.go": "two\n"})
	ask := &asker{err: errors.New("the provider\nrefused")}
	c := checker(t, repo, ask, []doccoverage.Document{{ID: "a", Path: "docs/designs/a.md", Covers: []string{"internal"}}})
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || checks[0].Answer != doccoverage.AnswerCannotTell || checks[0].Reason != "the check could not be made: the provider refused" || !checks[0].Spent {
		t.Fatalf("checks = %+v, %v", checks, err)
	}
}

func TestOneRoundMakesAtMostTheLimitOfChecks(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	files := map[string]string{"internal/a.go": "one\n"}
	var documents []doccoverage.Document
	for index := 0; index < MaxChecksPerRound+3; index++ {
		name := fmt.Sprintf("d%02d", index)
		files["docs/designs/"+name+".md"] = "# " + name + "\n"
		documents = append(documents, doccoverage.Document{ID: name, Path: "docs/designs/" + name + ".md", Covers: []string{"internal"}})
	}
	repo.commit(files)
	landing := repo.commit(map[string]string{"internal/a.go": "two\n"})
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	checks, err := checker(t, repo, ask, documents).CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != MaxChecksPerRound || len(ask.asked) != MaxChecksPerRound {
		t.Fatalf("checks = %d, asked = %d, err = %v", len(checks), len(ask.asked), err)
	}
}

func TestTheWatchChecksWhatLandedSinceItLastLooked(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"internal/a.go": "one\n", "docs/designs/a.md": "# A\n"})
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, []doccoverage.Document{{ID: "a", Path: "docs/designs/a.md", Covers: []string{"internal"}}})
	watch := &Watch{Git: repo.reader(), Every: time.Nanosecond, Checker: func() (Checker, error) { return c, nil }}
	ctx := context.Background()

	// The first look makes a round at where the branch stands, which finds
	// nothing behind the code: the document was never checked and nothing has
	// landed since the harness started.
	watch.Look(ctx, at)
	waitForChecks(t, watch)
	if len(ask.asked) != 0 {
		t.Fatalf("asked %d times at the first look, want none", len(ask.asked))
	}
	landing := repo.commit(map[string]string{"internal/a.go": "two\n"})
	watch.Look(ctx, at.Add(time.Second))
	deadline := time.Now().Add(30 * time.Second)
	for {
		watch.mu.Lock()
		checking := watch.checking
		watch.mu.Unlock()
		if !checking || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	checks, err := c.Record.List()
	if err != nil || len(checks) != 1 || checks[0].Commit != landing {
		t.Fatalf("record = %+v, %v", checks, err)
	}
}
