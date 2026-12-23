package doccoverage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// recordingRunner runs each command as the operating system does, and keeps
// the arguments of each.
type recordingRunner struct {
	mu   *sync.Mutex
	runs *[][]string
}

func newRecordingRunner() recordingRunner {
	return recordingRunner{mu: &sync.Mutex{}, runs: &[][]string{}}
}

func (r recordingRunner) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	r.mu.Lock()
	*r.runs = append(*r.runs, slices.Clone(command.Args))
	r.mu.Unlock()
	return execution.OSProcessRunner{}.Run(ctx, command, observer)
}

// coveredAsked is the paths each `git log` that asked about some paths was
// given, one entry a command, since the runner was last emptied.
func (r recordingRunner) coveredAsked() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var asked [][]string
	for _, args := range *r.runs {
		if len(args) == 0 || args[0] != "log" {
			continue
		}
		if at := slices.Index(args, "--"); at >= 0 && at < len(args)-1 {
			asked = append(asked, slices.Clone(args[at+1:]))
		}
	}
	*r.runs = nil
	return asked
}

// standingsJSON is what Stand says, for comparing two readings.
func standingsJSON(t *testing.T, git Git, documents []Document, head string) string {
	t.Helper()
	standings, err := Stand(context.Background(), git, documents, head, nil)
	if err != nil {
		t.Fatalf("Stand() error = %v", err)
	}
	encoded, _ := json.Marshal(standings)
	return string(encoded)
}

func savingReader(r repository, runner recordingRunner, saved string) Git {
	return Git{Process: runner, Directory: r.dir, SavedIn: saved}
}

// The answers one reading got from Git are saved and taken up by the next: a
// second reading with nothing landed between asks Git nothing about any
// document's covered code, and says what the first said.
func TestASecondReadingWithNoLandingAsksGitNothingAboutCoveredCode(t *testing.T) {
	t.Parallel()
	repo := newRepository(t)
	checked := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n", "internal/lease/lease.go": "one\n"})
	repo.commit(day.Add(time.Hour), map[string]string{"internal/queue/order.go": "two\n"})
	head := repo.commit(day.Add(2*time.Hour), map[string]string{"README.md": "unrelated\n"})
	documents := []Document{
		{ID: "queue", Covers: []string{"internal/queue"}, CheckedAt: checked},
		{ID: "lease", Covers: []string{"internal/lease/lease.go"}, CheckedAt: checked},
		{ID: "pattern", Covers: []string{"internal/queue/*.go"}, CheckedAt: checked},
	}
	runner := newRecordingRunner()
	saved := t.TempDir()
	first := standingsJSON(t, savingReader(repo, runner, saved), documents, head)
	if asked := runner.coveredAsked(); len(asked) != 3 {
		t.Fatalf("the first reading asked Git about %v, want each document's covers once", asked)
	}
	second := standingsJSON(t, savingReader(repo, runner, saved), documents, head)
	if asked := runner.coveredAsked(); len(asked) != 0 {
		t.Fatalf("the second reading asked Git about %v, want nothing", asked)
	}
	if second != first {
		t.Fatalf("the second reading says\n%s\nwant what the first said\n%s", second, first)
	}
	if fresh := standingsJSON(t, repo.reader(), documents, head); second != fresh {
		t.Fatalf("the saved answers say\n%s\nwant what asking Git says\n%s", second, fresh)
	}
}

// After landings, only the documents whose covered code the landed commits
// touched are asked again, and every standing is what asking Git for every
// document gives: a merge whose second parent changed covered code, a covers
// pattern, and a new tip whose line of first parents does not hold the old
// one, after which every answer about the old tip is asked again.
func TestAfterALandingOnlyTheDocumentsItTouchedAreAskedAgain(t *testing.T) {
	t.Parallel()
	repo := newRepository(t)
	checked := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n", "internal/lease/lease.go": "one\n", "internal/lease/deep/x.go": "one\n"})
	tip := repo.commit(day.Add(time.Hour), map[string]string{"internal/queue/order.go": "two\n"})
	documents := []Document{
		{ID: "queue", Covers: []string{"internal/queue"}, CheckedAt: checked},
		{ID: "lease", Covers: []string{"internal/lease/lease.go"}, CheckedAt: checked},
		{ID: "pattern", Covers: []string{"internal/lease/*.go"}, CheckedAt: checked},
		{ID: "deep", Covers: []string{"internal/lease/deep"}, CheckedAt: checked},
	}
	runner := newRecordingRunner()
	saved := t.TempDir()
	standingsJSON(t, savingReader(repo, runner, saved), documents, tip)
	runner.coveredAsked()

	// A side line changes lease.go, and is merged with a merge of its own.
	repo.git("checkout", "-q", "-b", "side")
	repo.commit(day.Add(2*time.Hour), map[string]string{"internal/lease/lease.go": "two\n"})
	repo.git("checkout", "-q", "main")
	repo.commit(day.Add(3*time.Hour), map[string]string{"README.md": "unrelated\n"})
	repo.git("-c", "user.name=test", "-c", "user.email=test@example.com", "merge", "-q", "--no-ff", "-m", "merge side", "side")
	merged := repo.git("rev-parse", "HEAD")

	got := standingsJSON(t, savingReader(repo, runner, saved), documents, merged)
	asked := runner.coveredAsked()
	slices.SortFunc(asked, func(a, b []string) int { return strings.Compare(strings.Join(a, " "), strings.Join(b, " ")) })
	want := [][]string{{"internal/lease/*.go"}, {"internal/lease/lease.go"}}
	if len(asked) != 2 || !slices.Equal(asked[0], []string{":(glob)internal/lease/*.go"}) || !slices.Equal(asked[1], want[1]) {
		t.Fatalf("after the merge Git was asked about %v, want only the lease file and the pattern matching it", asked)
	}
	if fresh := standingsJSON(t, repo.reader(), documents, merged); got != fresh {
		t.Fatalf("after the merge the saved answers say\n%s\nwant what asking Git says\n%s", got, fresh)
	}

	// A new tip whose first parent is a line that left before the old tip, with
	// the old tip merged in as its second parent.
	repo.git("checkout", "-q", "-b", "elsewhere", checked)
	repo.commit(day.Add(4*time.Hour), map[string]string{"docs/note.md": "note\n"})
	repo.git("-c", "user.name=test", "-c", "user.email=test@example.com", "merge", "-q", "--no-ff", "-m", "merge main", "main")
	across := repo.git("rev-parse", "HEAD")
	got = standingsJSON(t, savingReader(repo, runner, saved), documents, across)
	if asked := runner.coveredAsked(); len(asked) != len(documents) {
		t.Fatalf("with the old tip off the new tip's first parents Git was asked about %v, want every document", asked)
	}
	if fresh := standingsJSON(t, repo.reader(), documents, across); got != fresh {
		t.Fatalf("across lines the saved answers say\n%s\nwant what asking Git says\n%s", got, fresh)
	}
}

// An answer naming a commit the repository does not hold is never saved, and
// once the commit is fetched the next reading answers from Git.
func TestAnAnswerAboutACommitNotHeldIsNotSaved(t *testing.T) {
	t.Parallel()
	repo := newRepository(t)
	base := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n"})
	other := repository{t: t, dir: t.TempDir()}
	other.git("clone", "-q", repo.dir, ".")
	other.commit(day.Add(time.Hour), map[string]string{"internal/queue/order.go": "elsewhere\n"})
	elsewhere := other.git("rev-parse", "HEAD")
	head := repo.commit(day.Add(2*time.Hour), map[string]string{"README.md": "unrelated\n"})
	documents := []Document{
		{ID: "queue", Covers: []string{"internal/queue"}, CheckedAt: base},
		{ID: "away", Covers: []string{"internal/queue"}, CheckedAt: elsewhere},
	}
	runner := newRecordingRunner()
	saved := t.TempDir()
	standingsJSON(t, savingReader(repo, runner, saved), documents, head)
	content, err := os.ReadFile(filepath.Join(saved, SavedAnswersFolder, savedAnswersName))
	if err != nil {
		t.Fatalf("no answers were saved: %v", err)
	}
	if strings.Contains(string(content), elsewhere) {
		t.Fatalf("the saved answers name %s, a commit the repository does not hold: %s", elsewhere, content)
	}

	repo.git("fetch", "-q", other.dir, "HEAD")
	repo.git("-c", "user.name=test", "-c", "user.email=test@example.com", "merge", "-q", "--no-ff", "-m", "merge fetched", "FETCH_HEAD")
	fetched := repo.git("rev-parse", "HEAD")
	got := standingsJSON(t, savingReader(repo, runner, saved), documents, fetched)
	if fresh := standingsJSON(t, repo.reader(), documents, fetched); got != fresh {
		t.Fatalf("once fetched the saved answers say\n%s\nwant what asking Git says\n%s", got, fresh)
	}
}

// A saved file that is missing, cut short or in another format is passed
// over: its answers are asked of Git, the standing is Git's, and the file is
// written again for the next reading.
func TestASpoiledAnswersFileIsRebuilt(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(path string) error{
		"missing":        os.Remove,
		"cut short":      func(path string) error { info, _ := os.Stat(path); return os.Truncate(path, info.Size()/2) },
		"another format": func(path string) error { return os.WriteFile(path, []byte(`{"version":99}`), 0o600) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := newRepository(t)
			checked := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n"})
			head := repo.commit(day.Add(time.Hour), map[string]string{"internal/queue/order.go": "two\n"})
			documents := []Document{{ID: "queue", Covers: []string{"internal/queue"}, CheckedAt: checked}}
			runner := newRecordingRunner()
			saved := t.TempDir()
			git := savingReader(repo, runner, saved)
			standingsJSON(t, git, documents, head)
			if err := spoil(filepath.Join(saved, SavedAnswersFolder, savedAnswersName)); err != nil {
				t.Fatal(err)
			}
			runner.coveredAsked()
			got := standingsJSON(t, git, documents, head)
			if asked := runner.coveredAsked(); len(asked) != 1 {
				t.Fatalf("over a file %s Git was asked about %v, want the document's covers once", name, asked)
			}
			if fresh := standingsJSON(t, repo.reader(), documents, head); got != fresh {
				t.Fatalf("over a file %s the standing is\n%s\nwant\n%s", name, got, fresh)
			}
			if again, ok := git.readSaved(); !ok || again.Tip != head {
				t.Fatalf("the file %s was not written again for %s: %+v, %v", name, head, again, ok)
			}
		})
	}
}
