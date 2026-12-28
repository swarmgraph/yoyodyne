package maincheck

// Keeping each failing test's output.
//
// The record of a run names only the failing tests, and the worktree the checks
// ran in is removed when the run ends, so without this whoever fixes a failure
// on main starts by reproducing it. Each run in which a check failed keeps one
// file under the product's state directory (Check.OutputRoot) holding, for
// every check that failed, the output of each failing test from its first run
// and from the run of only those tests once more. The record names the file
// (runstate.MainCheckRun.OutputFile), and so does the report the failure files,
// near its start, so the work admitted from that report carries the path to the
// developer run that takes it. The check of a whole epic keeps the same file for
// the checks it runs itself (RunOn, TestOn), in a directory of its own, and each
// failed result names it.
//
// What one test's output is, is read from the lines the check printed, by the
// failure markers checks.FailingNameOf knows, and nothing about a language: a
// test's output is the lines printed since the previous failure line (which is
// where a log, a data race or a panic is printed), at most maxLeadBytes of
// them, then the line naming it failing, then the indented lines straight
// after it (which is where Go prints a test's errors and its subtests). A
// check whose output named no failing test keeps the end of its output
// instead.
//
// Every line is masked before it is kept: the values the checks runner masks,
// and every secret recognized by its shape. The limits are on output kept: at
// most MaxOutputPerTest for one test, and at most MaxOutputPerCheck for one
// check across both its runs, of which the first may take at most
// maxFirstRunOutput so the second always has room for one whole test. Only the
// latest keptOutputFiles files are kept; older ones are removed as each new
// one is written.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The limits on what is kept.
const (
	// MaxOutputPerTest is the most one failing test's output takes in a run.
	MaxOutputPerTest = 16 << 10
	// MaxOutputPerCheck is the most one check's output takes, both its runs
	// together.
	MaxOutputPerCheck = 64 << 10
	// maxFirstRunOutput is the most a check's first run takes, leaving the run
	// of its failing tests once more at least one test's worth.
	maxFirstRunOutput = MaxOutputPerCheck - MaxOutputPerTest
	// maxLeadBytes is the most of the lines before a test's failure line its
	// output takes.
	maxLeadBytes = 4 << 10
	// keptOutputFiles is how many runs' files are kept.
	keptOutputFiles = 20
)

// The lines the file says where something was left out.
const (
	leadCutLine   = "[earlier lines before this test's failure line were left out]"
	testCutLine   = "[the rest of this test's output was left out: a test keeps at most 16 KiB, and a check at most 64 KiB across both its runs]"
	tailCutLine   = "[earlier output was left out]"
	unnamedHeader = "No failing test was named in this output, so its end is kept:"
)

// outputFileName is the name of one run's file: when it started, in UTC so the
// names sort in the order the runs started, and the commit it ran on.
var outputFileName = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{1,12}\.txt$`)

// outputCapture is one run of one check's output, read line by line as the
// check prints it.
type outputCapture struct {
	redactor execution.Redactor
	// budget is how many bytes of output this capture may keep, and used how
	// many it has.
	budget, used int
	tests        []*testOutput
	byName       map[string]*testOutput
	// current is the test whose indented lines are being read, and nil
	// outside one.
	current *testOutput
	// lead is the lines since the latest failure line and the lines that
	// continued it, at most maxLeadBytes of the latest of them.
	lead      []string
	leadBytes int
	leadCut   bool
	// tail is the end of the output, at most MaxOutputPerTest, kept for a
	// failure that names no test.
	tail    string
	tailCut bool
	// leftOut is how many failing tests were named past checks.MaxFailingTests.
	leftOut int
	seen    bool
}

type testOutput struct {
	name string
	text strings.Builder
	cut  bool
}

func newOutputCapture(redactor execution.Redactor, budget int) *outputCapture {
	return &outputCapture{redactor: redactor, budget: max(budget, 0), byName: map[string]*testOutput{}}
}

// add reads one piece of output, one or more whole lines.
func (c *outputCapture) add(text string) {
	c.seen = true
	text = strings.TrimSuffix(text, "\n")
	for _, raw := range strings.Split(text, "\n") {
		c.line(strings.TrimRight(raw, "\r"))
	}
}

func (c *outputCapture) line(raw string) {
	line := c.redactor.Redact(raw)
	c.keepTail(line)
	name := checks.FailingNameOf(line)
	switch {
	case name != "":
		c.open(name, line)
	case c.current != nil && strings.TrimSpace(line) != "" && (line[0] == ' ' || line[0] == '\t'):
		c.keep(c.current, line)
	default:
		c.current = nil
		c.addLead(line)
	}
}

// open starts, or continues, the output of the test a failure line names.
func (c *outputCapture) open(name, line string) {
	test := c.byName[name]
	if test == nil {
		if len(c.tests) >= checks.MaxFailingTests {
			c.leftOut++
			c.current = nil
			c.clearLead()
			return
		}
		test = &testOutput{name: name}
		c.tests = append(c.tests, test)
		c.byName[name] = test
	}
	if c.leadCut {
		c.keep(test, leadCutLine)
	}
	for _, earlier := range c.lead {
		c.keep(test, earlier)
	}
	c.clearLead()
	c.keep(test, line)
	c.current = test
}

// keep adds one line to a test's output, within the test's limit and the
// capture's.
func (c *outputCapture) keep(test *testOutput, line string) {
	if test.cut {
		return
	}
	room := min(MaxOutputPerTest-test.text.Len(), c.budget-c.used)
	text := line + "\n"
	if len(text) > room {
		text = cutStart(text, room)
		test.cut = true
	}
	test.text.WriteString(text)
	c.used += len(text)
}

func (c *outputCapture) addLead(line string) {
	c.lead = append(c.lead, line)
	c.leadBytes += len(line) + 1
	for c.leadBytes > maxLeadBytes && len(c.lead) > 0 {
		c.leadBytes -= len(c.lead[0]) + 1
		c.lead = c.lead[1:]
		c.leadCut = true
	}
}

func (c *outputCapture) clearLead() {
	c.lead, c.leadBytes, c.leadCut = nil, 0, false
}

func (c *outputCapture) keepTail(line string) {
	// The tail is cut back only once it has grown to twice its bound, so a
	// suite printing many thousands of lines is not copied once a line.
	c.tail += line + "\n"
	if len(c.tail) > 2*MaxOutputPerTest {
		c.tail = cutEnd(c.tail, MaxOutputPerTest)
		c.tailCut = true
	}
}

// end is the kept end of the output, at most MaxOutputPerTest and the
// capture's budget, and whether anything before it was left out.
func (c *outputCapture) end() (string, bool) {
	limit := min(MaxOutputPerTest, c.budget)
	if len(c.tail) > limit {
		return cutEnd(c.tail, limit), true
	}
	return c.tail, c.tailCut
}

// render is the capture as the file says it, under a heading of its own.
func (c *outputCapture) render(heading string) string {
	var out strings.Builder
	out.WriteString(heading + "\n")
	if len(c.tests) == 0 {
		out.WriteString(unnamedHeader + "\n")
		tail, cut := c.end()
		if cut {
			out.WriteString(tailCutLine + "\n")
		}
		out.WriteString(tail)
		return out.String()
	}
	for _, test := range c.tests {
		out.WriteString("--- " + test.name + "\n")
		out.WriteString(test.text.String())
		if test.cut {
			if !strings.HasSuffix(test.text.String(), "\n") {
				out.WriteString("\n")
			}
			out.WriteString(testCutLine + "\n")
		}
	}
	if c.leftOut > 0 {
		out.WriteString(fmt.Sprintf("[%d more failing test(s) were named and are not kept: a run keeps at most %d]\n", c.leftOut, checks.MaxFailingTests))
	}
	return out.String()
}

// spent is how many bytes of output the capture kept.
func (c *outputCapture) spent() int {
	if len(c.tests) == 0 {
		tail, _ := c.end()
		return len(tail)
	}
	return c.used
}

// cutStart keeps at most limit bytes from the start of text, on a rune
// boundary.
func cutStart(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

// cutEnd keeps at most limit bytes from the end of text, on a rune boundary.
func cutEnd(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	cut := len(text) - limit
	for cut < len(text) && !utf8.RuneStart(text[cut]) {
		cut++
	}
	return text[cut:]
}

// outputCaptures is the captures of one call to the checks runner, by the
// command each check's events name.
type outputCaptures struct {
	redactor execution.Redactor
	budget   int
	byCheck  map[string]*outputCapture
}

func newOutputCaptures(redactor execution.Redactor, budget int) *outputCaptures {
	return &outputCaptures{redactor: redactor, budget: budget, byCheck: map[string]*outputCapture{}}
}

// sink reads every line a check printed from the runner's events.
func (o *outputCaptures) sink(event execution.Event) error {
	if event.Type != execution.EventProcessOutput {
		return nil
	}
	var payload struct {
		Kind    string `json:"kind"`
		Command string `json:"command"`
		Text    string `json:"text"`
	}
	if json.Unmarshal(event.Payload, &payload) != nil || payload.Kind != "check" {
		return nil
	}
	o.of(payload.Command).add(payload.Text)
	return nil
}

func (o *outputCaptures) of(command string) *outputCapture {
	capture := o.byCheck[command]
	if capture == nil {
		capture = newOutputCapture(o.redactor, o.budget)
		o.byCheck[command] = capture
	}
	return capture
}

// result is the capture of one check's result. A runner that sent no events
// for the check, as one built for a test does, is read from what its process
// result kept.
func (o *outputCaptures) result(result checks.Result) *outputCapture {
	capture := o.of(result.Command)
	if !capture.seen {
		for _, text := range []string{result.Process.Stdout, result.Process.Stderr} {
			if text != "" {
				capture.add(text)
			}
		}
	}
	return capture
}

// failingOutput is what one run kept of the checks that failed in it.
type failingOutput struct {
	checks []*checkOutput
}

type checkOutput struct {
	command string
	first   *outputCapture
	// second is the run of only the failing tests once more, nil where there
	// was none.
	second *outputCapture
	// forge is set where first is the end of the forge's log of a failing
	// check rather than a run here.
	forge bool
}

func (f *failingOutput) find(command string) *checkOutput {
	if f == nil {
		return nil
	}
	for _, check := range f.checks {
		if check.command == command {
			return check
		}
	}
	return nil
}

// render is the whole file for one run.
func (f *failingOutput) render(run runstate.MainCheckRun) string {
	var out strings.Builder
	where := "at commit " + run.Commit
	if run.Branch != "" {
		where = "on " + run.Branch + " " + where
	}
	fmt.Fprintf(&out, "Output of each failing test in the checks run %s, in the run started at %s.\n", where, runstate.LocalStamp(run.StartedAt))
	out.WriteString("Secrets are masked. One test keeps at most 16 KiB of output, and one check at most 64 KiB across both its runs.\n")
	for _, check := range f.checks {
		out.WriteString("\n")
		if check.forge {
			out.WriteString(check.first.render(fmt.Sprintf("=== %q, as the forge's log of it ends", check.command)))
			continue
		}
		out.WriteString(check.first.render(fmt.Sprintf("=== %q, first run, which failed", check.command)))
		if check.second != nil {
			out.WriteString("\n")
			out.WriteString(check.second.render(fmt.Sprintf("=== %q, run once more with only the failing tests", check.command)))
		}
	}
	return out.String()
}

func (c *Check) redactor() execution.Redactor {
	return execution.NewRedactor(c.RedactValues...).WithSecretShapes()
}

// keepOutput writes the run's file and removes all but the latest
// keptOutputFiles, answering the file's path. It writes nothing, and answers
// nothing, where no check failed or no OutputRoot is wired.
func (c *Check) keepOutput(run runstate.MainCheckRun, kept *failingOutput) (string, error) {
	if c.OutputRoot == "" || kept == nil || len(kept.checks) == 0 {
		return "", nil
	}
	// The directory above is the product's own, made when the run's worktree
	// was; it is resolved first because the primitive refuses a link in the
	// path it is given, and the state directory may sit under one.
	parent, err := filepath.EvalSymlinks(filepath.Dir(c.OutputRoot))
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", filepath.Dir(c.OutputRoot), err)
	}
	root, err := repowrite.OpenPinnedRoot(parent)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", parent, err)
	}
	defer root.Close()
	base := filepath.Base(c.OutputRoot)
	if err := root.MakeDirectory(base, 0o700); err != nil {
		return "", fmt.Errorf("create %s: %w", c.OutputRoot, err)
	}
	directory, err := root.OpenDirectory(base)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", c.OutputRoot, err)
	}
	defer directory.Close()
	named := func(at time.Time) string {
		return at.UTC().Format("20060102T150405Z") + "-" + short(run.Commit) + ".txt"
	}
	// Two runs on one commit can start in the same second, as a check run once
	// more or a second environment's test does, so a taken name moves on by one.
	name := named(run.StartedAt)
	err = directory.CreateFile(name, []byte(kept.render(run)), 0o600)
	for later := 1; errors.Is(err, os.ErrExist) && later <= keptOutputFiles; later++ {
		name = named(run.StartedAt.Add(time.Duration(later) * time.Second))
		err = directory.CreateFile(name, []byte(kept.render(run)), 0o600)
	}
	if err != nil {
		return "", fmt.Errorf("write %s: %w", filepath.Join(c.OutputRoot, name), err)
	}
	if err := removeOlderOutput(directory); err != nil {
		c.log("the checks on main could not remove older failing test output from %s: %v", c.OutputRoot, err)
	}
	if err := errors.Join(directory.Unchanged(), root.Unchanged()); err != nil {
		return "", err
	}
	return filepath.Join(c.OutputRoot, name), nil
}

// keepFor writes the file for checks run on commit for a caller that keeps its
// own record, and names it on each result whose output it holds, or says there
// why it could not be written. Checks the caller stopped part way are no result,
// so nothing is kept of them.
func (c *Check) keepFor(ctx context.Context, commit string, startedAt time.Time, ended []runstate.MainCheckResult, kept *failingOutput) {
	if ctx.Err() != nil {
		return
	}
	path, err := c.keepOutput(runstate.MainCheckRun{Commit: commit, StartedAt: startedAt}, kept)
	for i := range ended {
		if kept.find(ended[i].Command) == nil {
			continue
		}
		ended[i].OutputFile = path
		if err != nil {
			ended[i].OutputNotKept = runstate.BoundMainCheckText("it could not be kept: " + err.Error())
		}
	}
}

// removeOlderOutput removes every run's file but the latest keptOutputFiles.
// Only files named as a run's file are counted or removed.
func removeOlderOutput(directory *repowrite.PinnedRoot) error {
	entries, err := directory.ReadDirectory(".")
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && outputFileName.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	var problems []error
	for len(names) > keptOutputFiles {
		if err := directory.Remove(names[0]); err != nil && !errors.Is(err, os.ErrNotExist) {
			problems = append(problems, err)
		}
		names = names[1:]
	}
	return errors.Join(problems...)
}
