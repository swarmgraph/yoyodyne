package review

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
)

// PostCheckReserveBytes is the part of MaxReviewInputBytes kept for what the
// reviewer's copy holds only once checks have run: the forge's check results,
// this machine's check results, the checks the run's record shows passed, the
// tests that failed and then passed, and the environments' results. The size
// check in front of the checks compares the rest of the copy with
// MaxReviewInputBytes less this, and boundedCheckResults holds those parts to it,
// so a copy that passed the size check is never too large once the checks have
// run (docs/decisions/review-size-limits.md, decision 4).
const PostCheckReserveBytes = 64 << 10

// MaxChangeListBytes is the limit on the status listing, the diff stat and the
// list of new files together, as the reviewer's copy shows them
// (docs/decisions/review-size-limits.md, decision 5). It is held here and no
// project sets it.
const MaxChangeListBytes = 32 << 10

// CopyPart is one part of the reviewer's copy that does not come from the
// change, with its size in the copy.
type CopyPart struct {
	Name  string
	Bytes int
}

// CopySize is the reviewer's copy as the size check counts it, built by the
// code that builds it for the reviewer (MeasureCopy).
type CopySize struct {
	// Bytes is the copy without the repository listing, the copies of project
	// files, and the parts that exist only after checks.
	Bytes int
	// ChangeBytes is the part of Bytes that comes from the change: the
	// description of the change and its patch.
	ChangeBytes int
	// Parts are the parts of Bytes that do not come from the change, largest
	// first.
	Parts []CopyPart
}

// Limit is what Bytes is compared with: the whole limit less the part kept for
// what exists only after checks.
func (s CopySize) Limit() int { return MaxReviewInputBytes - PostCheckReserveBytes }

// TooLarge reports a copy that would pass the whole limit once its checks had
// run.
func (s CopySize) TooLarge() bool { return s.Bytes > s.Limit() }

// OutsideChange is how much of the copy does not come from the change.
func (s CopySize) OutsideChange() int { return s.Bytes - s.ChangeBytes }

// OutsideChangeTooLarge reports a copy whose parts that do not come from the
// change, with the part kept for after the checks, leave less than the
// project's diff limit of the whole. No smaller change makes such a copy fit,
// so it is not handed back to the developer.
func (s CopySize) OutsideChangeTooLarge(diffLimit int) bool {
	return s.OutsideChange()+PostCheckReserveBytes > MaxReviewInputBytes-diffLimit
}

// Describe is the copy's size against its limit, in one line.
func (s CopySize) Describe() string {
	return fmt.Sprintf("the reviewer's copy would be %d bytes before its checks run, against the %d bytes allowed (%d KiB less the %d KiB kept for check results); %d bytes of it come from the change and %d bytes do not",
		s.Bytes, s.Limit(), MaxReviewInputBytes>>10, PostCheckReserveBytes>>10, s.ChangeBytes, s.OutsideChange())
}

// Largest names the largest parts that do not come from the change, at most
// limit of them, each with its size.
func (s CopySize) Largest(limit int) string {
	named := s.Parts
	if len(named) > limit {
		named = named[:limit]
	}
	parts := make([]string, 0, len(named))
	for _, part := range named {
		parts = append(parts, fmt.Sprintf("%s, %d bytes", part.Name, part.Bytes))
	}
	return strings.Join(parts, "; ")
}

// MeasureCopy builds the copy this reviewer would be shown for request, by the
// code Review builds it with, and measures it as the size check counts it: the
// repository listing and the copies of project files are left out, because they
// take what room is left and are cut to it, and so are the parts that exist
// only after checks, which have PostCheckReserveBytes kept for them.
func (r Reviewer) MeasureCopy(request Request) CopySize {
	return MeasureCopy(r.Persona, request)
}

// MeasureCopy is Reviewer.MeasureCopy for a reviewer with the given persona,
// for a caller that holds no reviewer of this package's own.
func MeasureCopy(persona string, request Request) CopySize {
	measured := request
	measured.Repository = RepositoryEvidence{}
	measured.ProjectCode = RepositoryEvidence{}
	measured.ProjectCodeCommit = ""
	measured.CIChecks = ""
	measured.Checks = nil
	measured.RecordedChecks = nil
	measured.UntouchedReruns = ""
	measured.Environments = ""
	measured.Reask = nil
	system := len(reviewSystemPrompt(measured.scope(), persona))
	redactor := execution.NewRedactor(measured.RedactValues...)
	evidence := func(req Request) int { return len(redactor.Redact(reviewEvidencePrompt(req))) }
	whole := evidence(measured)
	without := func(clear func(*Request)) int {
		cleared := measured
		clear(&cleared)
		return whole - evidence(cleared)
	}
	size := CopySize{Bytes: system + whole}
	size.ChangeBytes = without(func(req *Request) { req.Changes = gitworktree.ChangeDiff{} })
	parts := []CopyPart{
		{Name: "the reviewer's contract and persona", Bytes: system},
		{Name: "the work item context", Bytes: without(func(req *Request) { req.Context = "" })},
		{Name: "the architectural invariants", Bytes: without(func(req *Request) { req.Invariants, req.ArchitectInvariant = "", "" })},
		{Name: "how conditions on whole test suites are read", Bytes: without(func(req *Request) { req.WholeSuites = "" })},
		{Name: "the developer's summaries", Bytes: without(func(req *Request) {
			req.DeveloperSummary, req.DeveloperSummaryContext, req.EarlierDeveloperSummaries, req.EarlierDeveloperSummariesDropped = "", "", nil, 0
		})},
		{Name: "the records of the developer's tool calls", Bytes: without(func(req *Request) { req.MCPCalls = MCPCallEvidence{} })},
		{Name: "the reports standing in the project", Bytes: without(func(req *Request) { req.StandingReports = "" })},
		{Name: "the developer's landing claim and record of what it ran", Bytes: without(func(req *Request) { req.Landing, req.Verification = "", "" })},
		{Name: "the earlier review that approved the change", Bytes: without(func(req *Request) { req.ApprovingReview = "" })},
	}
	counted := size.ChangeBytes
	for _, part := range parts {
		counted += part.Bytes
	}
	if rest := size.Bytes - counted; rest > 0 {
		parts = append(parts, CopyPart{Name: "the headings and notes around them", Bytes: rest})
	}
	kept := parts[:0]
	for _, part := range parts {
		if part.Bytes > 0 {
			kept = append(kept, part)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Bytes > kept[j].Bytes })
	size.Parts = kept
	return size
}

// boundedCheckResults is the check results section of the copy, held to
// PostCheckReserveBytes. Past it, the quoted output of checks is left out
// first, oldest check first, each check keeping its command and result; then
// the tests that failed and then passed, the environments' results and the
// forge's results are cut at what is left. Every cut says how much it left out
// and where the whole is.
func boundedCheckResults(request Request) string {
	record := execution.EventLogOf(request.RunID)
	checked := len(request.Checks)
	if checked == 0 && request.RecordedChecks != nil {
		checked = len(request.RecordedChecks.Ran)
	}
	ci, reruns, environments := strings.TrimSpace(request.CIChecks), request.UntouchedReruns, request.Environments
	render := func(quiet int) string {
		var rendered strings.Builder
		rendered.WriteString("\n# Check results\n\n")
		if ci != "" {
			rendered.WriteString("## The forge's required checks\n\n")
			rendered.WriteString(ci)
			rendered.WriteString("\n\n## Checks run on this machine\n\n")
		}
		rendered.WriteString(renderChecksQuieting(request.Checks, request.CheckPatterns, record, request.RecordedChecks, quiet))
		rendered.WriteString(renderUntouchedReruns(reruns))
		rendered.WriteString(renderEnvironments(environments))
		return rendered.String()
	}
	rendered := render(0)
	for quiet := 1; len(rendered) > PostCheckReserveBytes && quiet <= checked; quiet++ {
		rendered = render(quiet)
	}
	// Every check's quoted output is out and it still does not fit: the text the
	// harness rendered from the run's record is cut next, each at what the rest
	// leaves of the bound.
	for _, text := range []*string{&reruns, &environments, &ci} {
		if over := len(rendered) - PostCheckReserveBytes; over > 0 && *text != "" {
			*text = cutForCheckResults(*text, len(*text)-over)
			rendered = render(checked)
		}
	}
	return rendered
}

// cutForCheckResults cuts text to at most room bytes at a line, ending it with
// how much was left out and where the whole is.
func cutForCheckResults(text string, room int) string {
	note := func(omitted int) string {
		return fmt.Sprintf("\n[%d bytes of this were left out to keep the check results within the %d bytes kept for them; the whole is on the run's record]", omitted, PostCheckReserveBytes)
	}
	keep := room - len(note(len(text)))
	if keep <= 0 {
		return strings.TrimPrefix(note(len(text)), "\n")
	}
	if keep > len(text) {
		keep = len(text)
	}
	if line := strings.LastIndexByte(text[:keep], '\n'); line > 0 {
		keep = line
	}
	for keep > 0 && keep < len(text) && !utf8.RuneStart(text[keep]) {
		keep--
	}
	return text[:keep] + note(len(text)-keep)
}

// boundedChangeLists is the status listing, the diff stat and the list of new
// files held to MaxChangeListBytes together. They are cut in that order of
// priority from the other end: the list of new files first, then the diff
// stat, then the status listing, each from its tail. The diff stat keeps its
// closing summary line. Each list that was cut ends with a line saying how many
// entries were left out.
func boundedChangeLists(changes gitworktree.ChangeDiff) (status, diffStat string, newFiles []string) {
	statusLines := splitListLines(changes.Status)
	statLines := splitListLines(changes.DiffStat)
	newFiles = append([]string(nil), changes.UntrackedFiles...)
	size := func() int {
		total := 0
		for _, list := range [][]string{statusLines, statLines, newFiles} {
			for _, line := range list {
				total += len(line) + 1
			}
		}
		return total
	}
	// Room is left for the three lines that say what was cut.
	budget := MaxChangeListBytes - 3*(len(listCutNote(0))+16)
	over := size() - budget
	if over <= 0 {
		return changes.Status, changes.DiffStat, changes.UntrackedFiles
	}
	cutNewFiles := 0
	for over > 0 && len(newFiles) > 0 {
		over -= len(newFiles[len(newFiles)-1]) + 1
		newFiles = newFiles[:len(newFiles)-1]
		cutNewFiles++
	}
	cutStat := 0
	for over > 0 && len(statLines) > 1 {
		// The last line is the stat's summary of the whole change, and is kept.
		last := len(statLines) - 2
		over -= len(statLines[last]) + 1
		statLines = append(statLines[:last], statLines[last+1])
		cutStat++
	}
	cutStatus := 0
	for over > 0 && len(statusLines) > 0 {
		over -= len(statusLines[len(statusLines)-1]) + 1
		statusLines = statusLines[:len(statusLines)-1]
		cutStatus++
	}
	status, diffStat = strings.Join(statusLines, "\n"), strings.Join(statLines, "\n")
	if cutStatus > 0 {
		status += "\n" + listCutNote(cutStatus)
	}
	if cutStat > 0 {
		diffStat += "\n" + listCutNote(cutStat)
	}
	if cutNewFiles > 0 {
		newFiles = append(newFiles, listCutNote(cutNewFiles))
	}
	return status, diffStat, newFiles
}

// listCutNote says how many entries a list describing the change left out, and
// what a cut list does and does not prove.
func listCutNote(omitted int) string {
	return fmt.Sprintf("[%d further entries of this list are left out to keep the status listing, the diff stat and the list of new files within %d KiB together; the patch and the files kept out above and below are not cut by this, and a cut list says nothing about a path it does not show]", omitted, MaxChangeListBytes>>10)
}

func splitListLines(text string) []string {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}
