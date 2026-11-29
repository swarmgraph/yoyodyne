package maincheck

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func indented(lines int, width int) string {
	var out strings.Builder
	for i := range lines {
		fmt.Fprintf(&out, "    file_test.go:%d: %s\n", i, strings.Repeat("x", width))
	}
	return out.String()
}

func TestOneTestKeepsItsLeadItsFailureLineAndItsIndentedLines(t *testing.T) {
	capture := newOutputCapture(execution.NewRedactor(), MaxOutputPerCheck)
	capture.add("ok  \tgithub.com/example/fine\t0.1s\n=== RUN   TestQueue\nqueue log line\n")
	capture.add("--- FAIL: TestQueue (0.01s)\n    queue_test.go:12: got 1, want 2\n")
	capture.add("FAIL\n")
	capture.add("FAIL\tgithub.com/example/queue\t0.2s\n")
	capture.add("ok  \tgithub.com/example/later\t0.1s\n")
	rendered := capture.render("heading")
	queue, pkg, _ := strings.Cut(rendered, "--- github.com/example/queue\n")
	for _, want := range []string{"--- TestQueue\n", "=== RUN   TestQueue\nqueue log line\n--- FAIL: TestQueue (0.01s)\n    queue_test.go:12: got 1, want 2\n"} {
		if !strings.Contains(queue, want) {
			t.Errorf("the test's output does not hold %q:\n%s", want, rendered)
		}
	}
	if !strings.Contains(pkg, "FAIL\nFAIL\tgithub.com/example/queue") || strings.Contains(pkg, "later") {
		t.Errorf("the package's output should hold the lines since the test's and its own line, and nothing after:\n%s", rendered)
	}
}

func TestOneTestKeepsAtMostSixteenKiB(t *testing.T) {
	capture := newOutputCapture(execution.NewRedactor(), MaxOutputPerCheck)
	capture.add("--- FAIL: TestBig (0.01s)\n" + indented(400, 100))
	capture.add("--- FAIL: TestSmall (0.01s)\n    small_test.go:1: small\n")
	if got := capture.byName["TestBig"].text.Len(); got > MaxOutputPerTest || got < MaxOutputPerTest-200 {
		t.Fatalf("TestBig kept %d bytes; want just under %d", got, MaxOutputPerTest)
	}
	rendered := capture.render("heading")
	if !strings.Contains(rendered, testCutLine) || !strings.Contains(rendered, "small_test.go:1: small") {
		t.Fatalf("the cut test should say it was cut and the next test should be kept whole:\n%s", rendered[len(rendered)-500:])
	}
}

func TestACheckKeepsAtMostSixtyFourKiBAcrossBothRuns(t *testing.T) {
	first := newOutputCapture(execution.NewRedactor(), maxFirstRunOutput)
	for i := range 8 {
		first.add(fmt.Sprintf("--- FAIL: TestMany%d (0.01s)\n", i) + indented(100, 100))
	}
	if first.spent() > maxFirstRunOutput {
		t.Fatalf("the first run kept %d bytes; want at most %d", first.spent(), maxFirstRunOutput)
	}
	second := newOutputCapture(execution.NewRedactor(), MaxOutputPerCheck-first.spent())
	for i := range 8 {
		second.add(fmt.Sprintf("--- FAIL: TestMany%d (0.01s)\n", i) + indented(100, 100))
	}
	if total := first.spent() + second.spent(); total > MaxOutputPerCheck {
		t.Fatalf("both runs kept %d bytes; want at most %d", total, MaxOutputPerCheck)
	}
	if second.spent() < MaxOutputPerTest-200 {
		t.Fatalf("the second run kept %d bytes; it always has room for one whole test", second.spent())
	}
}

func TestAFailureNamingNoTestKeepsTheEndOfItsOutput(t *testing.T) {
	capture := newOutputCapture(execution.NewRedactor(), maxFirstRunOutput)
	capture.add("first line\n" + strings.Repeat("noise\n", 6000) + "panic: the end\n")
	rendered := capture.render("heading")
	if !strings.Contains(rendered, unnamedHeader) || !strings.Contains(rendered, tailCutLine) || !strings.HasSuffix(rendered, "panic: the end\n") {
		t.Fatalf("want the end of the output, saying it was cut:\n%s", rendered[:200])
	}
	if strings.Contains(rendered, "first line") || capture.spent() > MaxOutputPerTest {
		t.Fatalf("kept %d bytes, including the start; want at most %d of the end", capture.spent(), MaxOutputPerTest)
	}
}

func TestEveryLineIsMaskedBeforeItIsKept(t *testing.T) {
	capture := newOutputCapture(execution.NewRedactor("hunter2-held-by-the-harness").WithSecretShapes(), MaxOutputPerCheck)
	capture.add("environment: OPENAI_API_KEY=sk-proj-abcdefghijklmnopqrstuvwx and hunter2-held-by-the-harness\n")
	capture.add("--- FAIL: TestSecret (0.01s)\n    secret_test.go:3: Authorization: Bearer abcdefghijklmnopqrstuvwxyz\n")
	rendered := capture.render("heading")
	for _, secret := range []string{"sk-proj-abcdefghijklmnopqrstuvwx", "hunter2-held-by-the-harness", "abcdefghijklmnopqrstuvwxyz"} {
		if strings.Contains(rendered, secret) {
			t.Errorf("the kept output still holds %q:\n%s", secret, rendered)
		}
	}
	if !strings.Contains(rendered, execution.RedactedMarker) {
		t.Errorf("the kept output does not say what was masked:\n%s", rendered)
	}
}

func TestAtMostTwentyTestsAreKeptAndTheRestCounted(t *testing.T) {
	capture := newOutputCapture(execution.NewRedactor(), MaxOutputPerCheck)
	for i := range 23 {
		capture.add(fmt.Sprintf("--- FAIL: TestN%d (0.01s)\n", i))
	}
	if len(capture.tests) != 20 || !strings.Contains(capture.render("heading"), "[3 more failing test(s)") {
		t.Fatalf("kept %d tests; want 20 and the other 3 counted", len(capture.tests))
	}
}
