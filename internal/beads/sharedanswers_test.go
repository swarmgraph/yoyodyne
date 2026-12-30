package beads

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// answerAskerVariable has this test binary ask the store in the directory it
// names the one question its first argument names, as another harness process.
const answerAskerVariable = "YOYODYNE_BEADS_TEST_ANSWER_ASKER"

// answeringBD stands in for bd: it keeps each command in the file asked, and
// answers a listing only once the file hold is gone, or after ten seconds.
const answeringBD = `#!/bin/sh
here=$(dirname "$0")
printf '%s\n' "$*" >> "$here/asked"
case $1 in
list|ready)
	tries=0
	while [ -e "$here/hold" ] && [ $tries -lt 200 ]; do sleep 0.05; tries=$((tries+1)); done
	[ -e "$here/fail" ] && exit 1
	printf '%s\n' '[{"id":"yoyodyne-1","title":"One","status":"open"},{"id":"yoyodyne-2","title":"Two","status":"blocked"}]' ;;
show) printf '%s\n' '[{"id":"yoyodyne-1","title":"One","status":"open"}]' ;;
*) printf '%s\n' '[{"id":"yoyodyne-1","title":"One","status":"in_progress"}]' ;;
esac
`

func answeringStore(t *testing.T) (string, Client) {
	t.Helper()
	dir := listingStore(t)
	if err := os.WriteFile(filepath.Join(dir, "bd"), []byte(answeringBD), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir, answeringClient(dir)
}

func answeringClient(dir string) Client {
	return Client{Runner: execution.OSProcessRunner{}, Binary: filepath.Join(dir, "bd"), Dir: dir, Timeout: 30 * time.Second}
}

// askQuestion asks one of the three shared questions, or makes a write. Its
// "out of line" forms skip the line, so that they overlap another call.
func askQuestion(client Client, question string) error {
	ctx := context.Background()
	question, client.UnorderedCalls = strings.CutSuffix(question, " out of line")
	var items int
	var err error
	switch question {
	case "open":
		var found []WorkItem
		found, err = client.ListUnfinished(ctx)
		items = len(found)
	case "ready":
		var found []WorkItem
		found, err = client.Ready(ctx)
		items = len(found)
	case "many":
		var found map[string]WorkItem
		found, err = client.ItemsAsListed(ctx, []string{"yoyodyne-1", "yoyodyne-2"})
		items = len(found)
	case "write":
		_, err = client.write(ctx, "yoyodyne-1", "update", "yoyodyne-1", "--add-label=x", "--json")
		items = 2
	default:
		return fmt.Errorf("no question is called %q", question)
	}
	if err == nil && items != 2 {
		return fmt.Errorf("%s answered %d items, want 2", question, items)
	}
	return err
}

func askAsAnotherProcess(directory string) {
	if err := askQuestion(answeringClient(directory), os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func startElsewhere(t *testing.T, dir, question string) (wait func()) {
	t.Helper()
	asker := exec.Command(os.Args[0], question)
	asker.Env = append(os.Environ(), answerAskerVariable+"="+dir)
	var said strings.Builder
	asker.Stdout, asker.Stderr = &said, &said
	if err := asker.Start(); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := asker.Wait(); err != nil {
			t.Fatalf("the other process asking %s: %v: %s", question, err, said.String())
		}
	}
}

func ask(t *testing.T, client Client, question string) {
	t.Helper()
	if err := askQuestion(client, question); err != nil {
		t.Fatalf("asking %s: %v", question, err)
	}
}

func bdCalls(t *testing.T, dir string) []string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, "asked"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
}

func wantCalls(t *testing.T, dir string, want int, why string) {
	t.Helper()
	if calls := bdCalls(t, dir); len(calls) != want {
		t.Fatalf("bd ran %d times, want %d: %s: %v", len(calls), want, why, calls)
	}
}

func waitFor(t *testing.T, what string, come func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if come() {
			return
		}
	}
	t.Fatalf("waited 20s for %s", what)
}

func hold(t *testing.T, dir string) (release func()) {
	t.Helper()
	path := filepath.Join(dir, "hold")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return func() { _ = os.Remove(path) }
}

func sharedQuestions(t *testing.T, test func(t *testing.T, question string)) {
	for _, question := range []string{"open", "ready", "many"} {
		t.Run(question, func(t *testing.T) { t.Parallel(); test(t, question) })
	}
}

func TestOneProcessIsGivenAnothersAnswer(t *testing.T) {
	t.Parallel()
	sharedQuestions(t, func(t *testing.T, question string) {
		dir, client := answeringStore(t)
		startElsewhere(t, dir, question)()
		ask(t, client, question)
		wantCalls(t, dir, 1, "the second process asked what the first had just read")
	})
}

// Callers that find a store with no mark at the same moment are all given one,
// so a read any of them began under it still answers the rest.
func TestCallersThatFindNoMarkAreGivenOne(t *testing.T) {
	t.Parallel()
	for range 3 {
		store := Client{Dir: listingStore(t)}.answersStore()
		const callers = 8
		begin, marks := make(chan struct{}), make(chan string, callers)
		for range callers {
			go func() {
				<-begin
				marks <- writesTo(store).Mark
			}()
		}
		close(begin)
		first := <-marks
		for range callers - 1 {
			if mark := <-marks; mark != first || mark == "" {
				t.Fatalf("two callers were given the marks %q and %q, want one", first, mark)
			}
		}
	}
}

type answeredCalls struct{ calls chan LoggedCall }

func (k answeredCalls) LogCall(call LoggedCall) { k.calls <- call }

// Not parallel: the log of calls is the whole process's.
func TestCallInLineUsesAnAnswerThatArrivedWhileItWaited(t *testing.T) {
	dir, client := answeringStore(t)
	logged := answeredCalls{calls: make(chan LoggedCall, 8)}
	LogCallsTo(logged)
	defer LogCallsTo(nil)
	release := hold(t, dir)
	defer release()

	wait := startElsewhere(t, dir, "many")
	waitFor(t, "the other process's read to begin", func() bool { return bdCalls(t, dir)[0] != "" })
	answered := make(chan error, 1)
	go func() { answered <- askQuestion(client, "many") }()
	waitFor(t, "this process's call to join the line", func() bool {
		tickets, _ := filepath.Glob(filepath.Join(dir, ".beads", turnDirectory, "*"+turnSuffix))
		return len(tickets) == 2
	})
	release()
	wait()
	if err := <-answered; err != nil {
		t.Fatal(err)
	}
	wantCalls(t, dir, 1, "the answer arrived while the second call was in line")
	call := <-logged.calls
	if !call.Shared || call.Took != 0 || call.Waited <= 0 {
		t.Fatalf("the call was logged as %+v, want it shared, with its wait and no time run", call)
	}
}

func TestWriteInOneProcessClearsTheAnswerForAnother(t *testing.T) {
	t.Parallel()
	sharedQuestions(t, func(t *testing.T, question string) {
		dir, client := answeringStore(t)
		ask(t, client, question)
		startElsewhere(t, dir, "write")()
		ask(t, client, question)
		wantCalls(t, dir, 3, "the read, the other process's write, and a read afresh")
	})
}

func TestAnswerReadWhileAnotherProcessWroteIsNotKept(t *testing.T) {
	t.Parallel()
	sharedQuestions(t, func(t *testing.T, question string) {
		dir, client := answeringStore(t)
		release := hold(t, dir)
		defer release()
		answered := make(chan error, 1)
		go func() { answered <- askQuestion(client, question+" out of line") }()
		waitFor(t, "the read to begin", func() bool { return bdCalls(t, dir)[0] != "" })
		startElsewhere(t, dir, "write out of line")()
		release()
		if err := <-answered; err != nil {
			t.Fatal(err)
		}
		ask(t, client, question)
		wantCalls(t, dir, 3, "a read a write landed in answers only its own caller")
	})
}

// A write whose process died says nothing of its end, and bd may still be
// running, so nothing read meanwhile is kept, until bd is certain to have been
// stopped.
func TestAnswerReadWhileADeadProcessesWriteMayRunIsNotKept(t *testing.T) {
	t.Parallel()
	dir, client := answeringStore(t)
	client.noteWrite(time.Minute)
	ask(t, client, "many")
	ask(t, client, "many")
	wantCalls(t, dir, 2, "a write may still be running")

	dir, client = answeringStore(t)
	client.noteWrite(-time.Minute)
	ask(t, client, "many")
	ask(t, client, "many")
	wantCalls(t, dir, 1, "the write's time is long past")
}

func TestClaimReadsItsItemAfreshBesideAnothersAnswer(t *testing.T) {
	t.Parallel()
	dir, client := answeringStore(t)
	for _, question := range []string{"open", "ready", "many"} {
		startElsewhere(t, dir, question)()
	}
	if _, _, err := client.Claim(context.Background(), "yoyodyne-1"); err != nil {
		t.Fatal(err)
	}
	calls := bdCalls(t, dir)
	if len(calls) < 5 || !strings.HasPrefix(calls[3], "show yoyodyne-1") || !strings.HasPrefix(calls[4], "update yoyodyne-1 --claim") {
		t.Fatalf("the claim did not read its item from the tracker and then claim it: %v", calls)
	}
}

// What is written to an item is never decided from a shared answer, so the
// readings a write follows ask the tracker.
func TestReadingsAWriteFollowsAskTheTracker(t *testing.T) {
	t.Parallel()
	dir, client := answeringStore(t)
	client.Reads = &ItemReads{}
	ctx, ids := context.Background(), []string{"yoyodyne-1", "yoyodyne-2"}
	ask(t, client, "many")
	if _, err := client.Statuses(ctx, ids); err != nil {
		t.Fatal(err)
	}
	defer client.PrefetchItems(ctx, ids)()
	wantCalls(t, dir, 3, "neither the statuses nor the items read ahead come from the shared answer")
}

func TestUnusableAnswerIsIgnored(t *testing.T) {
	t.Parallel()
	rewrite := func(change func(line, data string) string) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			line, data, _ := strings.Cut(string(content), "\n")
			if err := os.WriteFile(path, []byte(change(line, data)), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, spoil := range map[string]func(*testing.T, string){
		"damaged":      rewrite(func(line, data string) string { return line + "\n" + strings.Replace(data, "One", "Won", 1) }),
		"half written": rewrite(func(line, data string) string { return line + "\n" + data[:len(data)/2] }),
		"cut in its first line": rewrite(func(line, _ string) string {
			return line[:len(line)/2]
		}),
		"too old": rewrite(func(line, data string) string {
			return changedLine(t, line, func(kept *keptAnswer) { kept.Begun = kept.Begun.Add(-sharedListingFresh) }) + "\n" + data
		}),
		"another build": rewrite(func(line, data string) string {
			return changedLine(t, line, func(kept *keptAnswer) { kept.Build = "v0 another" }) + "\n" + data
		}),
		"readable by others": func(t *testing.T, path string) {
			if err := os.Chmod(path, 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"beside a damaged mark": func(t *testing.T, path string) {
			if err := os.WriteFile(filepath.Join(filepath.Dir(path), writesName), []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, client := answeringStore(t)
			ask(t, client, "many")
			spoil(t, onlyAnswer(t, dir))
			ask(t, client, "many")
			wantCalls(t, dir, 2, "the kept answer was "+name)
			ask(t, client, "many")
			wantCalls(t, dir, 2, "the answer read afresh is kept in its place")
		})
	}
}

func changedLine(t *testing.T, line string, change func(*keptAnswer)) string {
	var kept keptAnswer
	if err := json.Unmarshal([]byte(line), &kept); err != nil {
		t.Error(err)
	}
	change(&kept)
	changed, err := json.Marshal(kept)
	if err != nil {
		t.Error(err)
	}
	return string(changed)
}

func onlyAnswer(t *testing.T, dir string) string {
	t.Helper()
	answers, err := filepath.Glob(filepath.Join(dir, ".beads", answersDirectory, "*"+answerSuffix))
	if err != nil || len(answers) != 1 {
		t.Fatalf("kept answers = %v, %v; want one", answers, err)
	}
	return answers[0]
}

func TestFailedReadIsNotKeptForAnotherProcess(t *testing.T) {
	t.Parallel()
	dir, client := answeringStore(t)
	if err := os.WriteFile(filepath.Join(dir, "fail"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := askQuestion(client, "many"); err == nil {
		t.Fatal("a failed bd answered")
	}
	if err := os.Remove(filepath.Join(dir, "fail")); err != nil {
		t.Fatal(err)
	}
	startElsewhere(t, dir, "many")()
	wantCalls(t, dir, 2, "a failed read is not an answer")
}

func TestSharedAnswersArePrivateAndNeverCommitted(t *testing.T) {
	t.Parallel()
	dir, client := answeringStore(t)
	ask(t, client, "write")
	ask(t, client, "open")
	answer := onlyAnswer(t, dir)
	// An answer long past use is taken away when the next is kept.
	old := filepath.Join(filepath.Dir(answer), "old"+answerSuffix)
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(old, time.Time{}, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	ask(t, client, "ready")
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("the old answer is still there: %v", err)
	}

	directory := filepath.Dir(answer)
	if info, err := os.Stat(directory); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the answers' directory: %v, %v; want only its owner let in", info.Mode(), err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if info, err := entry.Info(); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v; want 0600", entry.Name(), info.Mode(), err)
		}
	}
	if said, err := exec.Command("git", "init", "--quiet", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, said)
	}
	status, err := exec.Command("git", "-C", dir, "status", "--porcelain", "--untracked-files=all").CombinedOutput()
	if err != nil || strings.Contains(string(status), "shared-answers") {
		t.Errorf("git would commit the shared answers: %v\n%s", err, status)
	}
}
