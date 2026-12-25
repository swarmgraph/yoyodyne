package releasecut

// An item that reads like a release and that the harness does not treat as one
// is said so wherever it matters: when it is admitted, in what its developer
// and reviewer are shown, and on the item when its run lands. The harness owes
// a tag only for a decided release (decidedVersion): an unfinished item titled
// "Cut vX.Y.Z" or "Cut release vX.Y.Z" that the Lead Product Manager admitted.
// Anything else closes on landing like ordinary work and no tag is ever cut
// for it, so an item that looks like a release and fails that test is the one
// case where the item, its run and the maintenance pass would otherwise say
// three different things about the same release.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// maxQuotedTitleBytes keeps a title quoted back in a refusal to one line.
const maxQuotedTitleBytes = 160

// ReleaseLabel is the label the Lead Product Manager puts on release work.
const ReleaseLabel = "release"

// releaseNamingTitle is a title that opens by releasing a version, whether or
// not in the form decidedVersion reads: "Release v0.8.0: …", "cut the v1.0.0
// release", "v0.8.0 release: …". Only the opening is read, so a title about a
// bug in a release ("A release cut by hand tags …") does not match.
var releaseNamingTitle = regexp.MustCompile(`(?i)^(?:(?:cut|cutting|release|releasing|ship|shipping|tag|tagging)\b[^:]{0,40}?\b(v[0-9]+\.[0-9]+\.[0-9]+)\b|(v[0-9]+\.[0-9]+\.[0-9]+)\s+release\b)`)

// releaseNamingText is a sentence asking for a version to be released: "cut
// v0.8.0", "release v0.8.0", "tag release v0.8.0".
var releaseNamingText = regexp.MustCompile(`(?i)\b(?:cut|release|ship|tag)\s+(?:release\s+)?(v[0-9]+\.[0-9]+\.[0-9]+)\b`)

// Candidate is what the release test reads of a work item: its title,
// description and labels, who admitted it, and whether it is finished. It is
// separate from beads.WorkItem so an admission can be judged before the item
// exists.
type Candidate struct {
	Title       string
	Description string
	Labels      []string
	AdmittedBy  domain.AgentRole
	Closed      bool
}

// CandidateOf is the candidate a work item already in the tracker is.
func CandidateOf(item beads.WorkItem) Candidate {
	return Candidate{
		Title: item.Title, Description: item.Description, Labels: item.Labels,
		AdmittedBy: item.Origin.AdmittedBy, Closed: item.Status == "closed",
	}
}

// Recognition is what the release test says of one candidate.
type Recognition struct {
	// Owed is the version a tag is owed for: the candidate is a decided release.
	Owed string
	// Resembles says why the candidate reads like a release, where it does and
	// is not one: its label, its title, or its description. Empty otherwise.
	Resembles string
	// Named is the version the candidate names, where it names one.
	Named string
	// TitleNamesRelease says the title opens by releasing a version, so the
	// candidate is meant as a release whatever else it says.
	TitleNamesRelease bool
	// Problems are which parts of the test the candidate fails, in plain words.
	Problems []string
}

// Recognise runs the release test over a candidate.
func Recognise(c Candidate) Recognition {
	title := strings.TrimSpace(c.Title)
	var named string
	var resembles []string
	titleNames := false
	if match := releaseNamingTitle.FindStringSubmatch(title); match != nil {
		named = firstNonEmpty(match[1], match[2])
		titleNames = true
		resembles = append(resembles, fmt.Sprintf("its title names %s to release", named))
	}
	if match := releaseTitle.FindStringSubmatch(title); match != nil {
		named = match[1]
	}
	titled := releaseTitle.MatchString(title)
	if !titleNames {
		if match := releaseNamingText.FindStringSubmatch(c.Description); match != nil {
			named = firstNonEmpty(named, match[1])
			resembles = append(resembles, fmt.Sprintf("its description asks for %s to be released", match[1]))
		}
	}
	if hasLabel(c.Labels, ReleaseLabel) {
		resembles = append([]string{"it is labelled " + ReleaseLabel}, resembles...)
	}
	var problems []string
	if !titled {
		problems = append(problems, fmt.Sprintf("its title %q does not begin \"Cut vX.Y.Z\" or \"Cut release vX.Y.Z\"", oneline.Fold(title, maxQuotedTitleBytes)))
	}
	if c.AdmittedBy != domain.RoleProductManager {
		if c.AdmittedBy == "" {
			problems = append(problems, "its record names no role that admitted it, and only a release the Lead Product Manager admitted is cut")
		} else {
			problems = append(problems, fmt.Sprintf("it was admitted by the %s, and only a release the Lead Product Manager admitted is cut", c.AdmittedBy.Title()))
		}
	}
	if c.Closed {
		problems = append(problems, "it is closed")
	}
	recognition := Recognition{Named: named, TitleNamesRelease: titleNames}
	if len(problems) == 0 {
		recognition.Owed = named
		return recognition
	}
	recognition.Resembles = strings.Join(resembles, ", and ")
	recognition.Problems = problems
	return recognition
}

// LooksUnrecognised reports a candidate that reads like a release and is not
// one, so no tag is owed for it.
func (r Recognition) LooksUnrecognised() bool {
	return r.Owed == "" && r.Resembles != ""
}

// Needs is the title and origin a release has to have for the harness to cut
// its tag, naming the version where the candidate names one.
func (r Recognition) Needs() string {
	version := firstNonEmpty(r.Named, "vX.Y.Z")
	return fmt.Sprintf("a release the harness cuts a tag for is an open item titled \"Cut %s: …\" (or \"Cut release %s: …\") that the Lead Product Manager admitted", version, version)
}

// NotOwed is the sentence saying no tag is owed for a candidate that reads
// like a release and is not one, and why; empty for any other candidate.
func (r Recognition) NotOwed() string {
	if !r.LooksUnrecognised() {
		return ""
	}
	return fmt.Sprintf("No release tag is owed for this item, and the release step will not cut one when it lands: %s, but %s. Closing it closes it as ordinary work; %s.",
		r.Resembles, strings.Join(r.Problems, ", and "), r.Needs())
}

// NotOwedFor is NotOwed for a work item already in the tracker.
func NotOwedFor(item beads.WorkItem) string { return Recognise(CandidateOf(item)).NotOwed() }

// refusalLead opens a refusal of an item meant as a release that would never
// be cut.
const refusalLead = "it reads as a release the harness would never cut, so nothing was written: "

// AdmissionProblem judges a work item about to be admitted. A refusal is for
// an item meant as a release that the harness would not cut: one whose title
// opens by releasing a version in another form, or one titled as a release
// that a role other than the Lead Product Manager is admitting. A flag is for
// an item that only reads like one, by its label or its description, which may
// be ordinary work about releases: it is admitted and the role is told. Both
// say the title and origin a release needs.
func AdmissionProblem(c Candidate) (refusal, flag string) {
	recognition := Recognise(c)
	if !recognition.LooksUnrecognised() {
		return "", ""
	}
	if recognition.TitleNamesRelease {
		return refusalLead + recognition.said() + ". Retitle it in that form, or, where it is not the release itself, title it as the change it makes", ""
	}
	return "", recognition.said() + ". Where it is meant to be the release, retitle it in that form"
}

// RetitleProblem judges an item already admitted as an update would leave it.
// Only the title can be mended by an update, so only a title that names a
// release in a form the harness does not read is refused; an origin that fails
// the test is said rather than refused, because no retitle could mend it.
func RetitleProblem(c Candidate) (refusal, flag string) {
	recognition := Recognise(c)
	if !recognition.LooksUnrecognised() {
		return "", ""
	}
	if recognition.TitleNamesRelease && !releaseTitle.MatchString(strings.TrimSpace(c.Title)) {
		return refusalLead + recognition.said() + ". Retitle it in that form, or, where it is not the release itself, title it as the change it makes", ""
	}
	return "", recognition.said()
}

// said is the account an admission or a retitle gives of a candidate that
// reads like a release and is not one.
func (r Recognition) said() string {
	return fmt.Sprintf("%s, but the harness would not treat it as a release and no tag would be cut when it lands, because %s; %s",
		r.Resembles, strings.Join(r.Problems, ", and "), r.Needs())
}

func hasLabel(labels []string, want string) bool {
	for _, label := range labels {
		if strings.EqualFold(strings.TrimSpace(label), want) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
