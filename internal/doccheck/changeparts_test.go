package doccheck

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// scriptedAsker answers each call with the next of its replies, the last one
// again once they run out, and remembers what it was asked.
type scriptedAsker struct {
	mu      sync.Mutex
	replies []string
	asked   []Request
}

func (a *scriptedAsker) Ask(_ context.Context, permit budget.Permission, request Request) (Reply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !permit.Granted() {
		return Reply{}, errors.New("not permitted")
	}
	reply := a.replies[len(a.replies)-1]
	if len(a.asked) < len(a.replies) {
		reply = a.replies[len(a.asked)]
	}
	a.asked = append(a.asked, request)
	return Reply{Text: reply, Model: "haiku", CostUSD: 0.01, CostKnown: true}, nil
}

const (
	stillTrue  = `{"answer": "still true", "why": "fine"}`
	untrue     = `{"answer": "untrue", "why": "the order changed"}`
	cannotTell = `{"answer": "cannot tell", "why": "unclear"}`
)

// landChange makes a repository holding one small design covering
// internal/queue, then lands files there, and returns the checker and the
// landing.
func landChange(t *testing.T, ask Asker, document string, files map[string]string) (Checker, string) {
	t.Helper()
	repo := newRepository(t)
	start := map[string]string{"docs/designs/queue.md": document, "internal/queue/keep.go": "keep\n"}
	repo.commit(start)
	landing := repo.commit(files)
	c := checker(t, repo, nil, []doccoverage.Document{{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}}})
	c.Asker = ask
	return c, landing
}

// twoFiles is a change of about 100 KiB: two new files of 32 KiB, whose
// patches are 48 KiB each.
func twoFiles() map[string]string {
	return map[string]string{
		"internal/queue/a.go": strings.Repeat("a\n", 16<<10),
		"internal/queue/b.go": strings.Repeat("b\n", 16<<10),
	}
}

func TestAChangeOver64KiBIsCheckedInPartsCutAtFileBoundaries(t *testing.T) {
	t.Parallel()

	ask := &scriptedAsker{replies: []string{stillTrue}}
	c, landing := landChange(t, ask, "# The queue\n", twoFiles())
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 {
		t.Fatalf("checks = %+v, %v", checks, err)
	}
	check := checks[0]
	if check.Answer != doccoverage.AnswerStillTrue || !check.Spent || check.CostUSD != 0.02 || !strings.Contains(check.Reason, "checked in 2 parts cut at file boundaries, in 2 calls") {
		t.Fatalf("check = %+v", check)
	}
	if len(ask.asked) != 2 {
		t.Fatalf("asked %d times, want 2", len(ask.asked))
	}
	for index, request := range ask.asked {
		if request.ID != check.ID || request.Part != index+1 || len(request.Prompt) > MaxChangeBytes+4<<10 ||
			!strings.Contains(request.Prompt, fmt.Sprintf("part %d of 2 of the change", index+1)) {
			t.Fatalf("call %d = part %d, %d bytes", index, request.Part, len(request.Prompt))
		}
	}
	// Each file's patch is in exactly one part, whole.
	first, second := ask.asked[0].Prompt, ask.asked[1].Prompt
	if !strings.Contains(first, "b/internal/queue/a.go") || strings.Contains(first, "b/internal/queue/b.go") ||
		!strings.Contains(second, "b/internal/queue/b.go") || strings.Contains(second, "b/internal/queue/a.go") {
		t.Fatal("the change was not cut at file boundaries")
	}
}

func TestAnswersOfAChangeInPartsCombine(t *testing.T) {
	t.Parallel()

	for _, each := range []struct {
		name    string
		replies []string
		answer  doccoverage.Answer
		calls   int
		says    string
	}{
		{"one untrue stops the later calls", []string{untrue, stillTrue}, doccoverage.AnswerUntrue, 1, "with change part 1 of 2 the document is untrue: the order changed"},
		{"any cannot tell", []string{stillTrue, cannotTell}, doccoverage.AnswerCannotTell, 2, "change part 2 of 2: unclear"},
		{"untrue after cannot tell", []string{cannotTell, untrue}, doccoverage.AnswerUntrue, 2, "change part 2 of 2"},
		{"every call still true", []string{stillTrue, stillTrue}, doccoverage.AnswerStillTrue, 2, "every call found the document still true"},
	} {
		t.Run(each.name, func(t *testing.T) {
			t.Parallel()
			ask := &scriptedAsker{replies: each.replies}
			c, landing := landChange(t, ask, "# The queue\n", twoFiles())
			checks, err := c.CheckLanding(context.Background(), landing)
			if err != nil || len(checks) != 1 {
				t.Fatalf("checks = %+v, %v", checks, err)
			}
			if checks[0].Answer != each.answer || len(ask.asked) != each.calls || !strings.Contains(checks[0].Reason, each.says) {
				t.Fatalf("check = %+v after %d calls", checks[0], len(ask.asked))
			}
		})
	}
}

func TestADocumentNeedingNineCallsIsCannotTellWithNothingSpent(t *testing.T) {
	t.Parallel()

	// A document of three sections of 40 KiB is three parts, and a change of
	// three files of 40 KiB is three more: nine calls, one past the limit.
	var document strings.Builder
	files := map[string]string{}
	for index := 0; index < 3; index++ {
		fmt.Fprintf(&document, "## Section %d\n\n%s\n", index, strings.Repeat("y", 40<<10))
		files[fmt.Sprintf("internal/queue/file%d.go", index)] = strings.Repeat("x\n", 20<<10)
	}
	ask := &scriptedAsker{replies: []string{stillTrue}}
	c, landing := landChange(t, ask, document.String(), files)
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 {
		t.Fatalf("checks = %+v, %v", checks, err)
	}
	if checks[0].Answer != doccoverage.AnswerCannotTell || checks[0].Spent || len(ask.asked) != 0 ||
		!strings.Contains(checks[0].Reason, "need 9 calls, more than the 8 one document may make, so nothing was sent") {
		t.Fatalf("check = %+v after %d calls", checks[0], len(ask.asked))
	}
	latest, err := c.Record.Latest()
	if err != nil || latest["queue"].Answer != doccoverage.AnswerCannotTell {
		t.Fatalf("record = %+v, %v", latest, err)
	}
}

func TestAFileWhoseOwnChangeIsOver64KiBIsShownWholeWhereItFits(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\n", "internal/queue/order.go": strings.Repeat("a\n", 15<<10)})
	// Every line replaced: the patch is about 45 KiB of removals and 90 KiB of
	// additions, and the file as it now stands is 60 KiB.
	landing := repo.commit(map[string]string{"internal/queue/order.go": strings.Repeat("b\n", 15<<10) + strings.Repeat("c\n", 15<<10)})
	ask := &scriptedAsker{replies: []string{stillTrue}}
	c := checker(t, repo, nil, []doccoverage.Document{{ID: "queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}}})
	c.Asker = ask
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || len(ask.asked) != 1 {
		t.Fatalf("checks = %+v, %v, asked %d", checks, err, len(ask.asked))
	}
	prompt := ask.asked[0].Prompt
	if checks[0].Answer != doccoverage.AnswerStillTrue || !strings.Contains(prompt, "internal/queue/order.go changed by more than 64 KiB, so instead of its patch it is shown whole") ||
		strings.Contains(prompt, "-a\n") || !strings.Contains(prompt, "\nc\nc\n") || ask.asked[0].Part != 0 {
		t.Fatalf("check = %+v, prompt of %d bytes", checks[0], len(prompt))
	}
}

func TestAFileTooLargeToShowMakesStillTrueCannotTell(t *testing.T) {
	t.Parallel()

	// A new file of 100 KiB, whose patch is 150 KiB: both are over 64 KiB, so it is named, and the call's still true is recorded as cannot
	// tell.
	ask := &scriptedAsker{replies: []string{stillTrue}}
	c, landing := landChange(t, ask, "# The queue\n", map[string]string{
		"internal/queue/huge.go":  strings.Repeat("h\n", 50<<10),
		"internal/queue/small.go": "small\n",
	})
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || len(ask.asked) != 1 {
		t.Fatalf("checks = %+v, %v, asked %d", checks, err, len(ask.asked))
	}
	check := checks[0]
	if check.Answer != doccoverage.AnswerCannotTell || !check.Spent ||
		!strings.Contains(check.Reason, "internal/queue/huge.go changed too much to be shown, so it can answer at most cannot tell") {
		t.Fatalf("check = %+v", check)
	}
	prompt := ask.asked[0].Prompt
	if !strings.Contains(prompt, "internal/queue/huge.go changed by 150 KiB, and is too large to show") || !strings.Contains(prompt, "+small") || strings.Contains(prompt, "+h\n") {
		t.Fatalf("prompt of %d bytes does not name the file too large to show", len(prompt))
	}
	// An untrue answer still stands: the file too large only caps still true.
	ask = &scriptedAsker{replies: []string{untrue}}
	c, landing = landChange(t, ask, "# The queue\n", map[string]string{"internal/queue/huge.go": strings.Repeat("h\n", 50<<10)})
	if checks, err := c.CheckLanding(context.Background(), landing); err != nil || len(checks) != 1 || checks[0].Answer != doccoverage.AnswerUntrue {
		t.Fatalf("checks = %+v, %v", checks, err)
	}
}

func TestAChangeAndADocumentBothInPartsNumberEveryCall(t *testing.T) {
	t.Parallel()

	// Two sections of 40 KiB and two files' patches of 48 KiB: four calls, numbered 1
	// to 4, the document's parts within each part of the change.
	document := "## One\n\n" + strings.Repeat("y", 40<<10) + "\n## Two\n\n" + strings.Repeat("z", 40<<10) + "\n"
	ask := &scriptedAsker{replies: []string{stillTrue}}
	c, landing := landChange(t, ask, document, twoFiles())
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || checks[0].Answer != doccoverage.AnswerStillTrue || len(ask.asked) != 4 {
		t.Fatalf("checks = %+v, %v, asked %d", checks, err, len(ask.asked))
	}
	for index, request := range ask.asked {
		change, part := index/2+1, index%2+1
		if request.Part != index+1 || !strings.Contains(request.Prompt, fmt.Sprintf("part %d of 2 of the change", change)) ||
			!strings.Contains(request.Prompt, fmt.Sprintf("part %d of 2 of the document", part)) {
			t.Fatalf("call %d is part %d", index, request.Part)
		}
	}
}

func TestFilesOfKeepsEveryByteAndNamesEachPath(t *testing.T) {
	t.Parallel()

	patch := "diff --git a/x/one.go b/x/one.go\n--- a/x/one.go\n+++ b/x/one.go\n@@ -1 +1 @@\n-a\n+b\n" +
		"diff --git a/a b/c.go b/a b/c.go\n+x\n" +
		"diff --git a/old.go b/new.go\nrename from old.go\n"
	files := filesOf(patch)
	var joined strings.Builder
	var paths []string
	for _, file := range files {
		joined.WriteString(file.text)
		paths = append(paths, file.path)
	}
	if joined.String() != patch || strings.Join(paths, "|") != "x/one.go|a b/c.go|new.go" {
		t.Fatalf("paths = %q", paths)
	}
}
