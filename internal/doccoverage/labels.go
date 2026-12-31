package doccoverage

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// LabelState is what one label on a document says, as a code a page chooses
// its colour by. The words a person reads are the label's own.
type LabelState string

const (
	LabelPlanned   LabelState = "planned"
	LabelPartly    LabelState = "partly-built"
	LabelBuilt     LabelState = "built"
	LabelNotStated LabelState = "not-stated"
	// LabelNotRead is a mark for how much is built that could not be read.
	LabelNotRead   LabelState = "not-read"
	LabelDisagrees LabelState = "disagrees"
	LabelBehind    LabelState = "behind"
	// LabelNewVersion is a revision of the document that has not landed, and
	// LabelNewVersionYours one that waits for the operator to approve it.
	LabelNewVersion      LabelState = "new-version"
	LabelNewVersionYours LabelState = "new-version-yours"
	// LabelBeingBuilt is work on the document under way now.
	LabelBeingBuilt LabelState = "being-built"
)

// LabelStates lists every state a label can have.
func LabelStates() []LabelState {
	return []LabelState{LabelPlanned, LabelPartly, LabelBuilt, LabelNotStated, LabelNotRead, LabelDisagrees, LabelBehind, LabelNewVersion, LabelNewVersionYours, LabelBeingBuilt}
}

// The words of the two labels that stand beside how much is built.
const (
	disagreesSays = "Disagrees with another document"
	behindSays    = "Behind the code"
)

// Label is one label on a document: what it says and, for how much is built,
// the short word a tree shows in its place and the sentence that explains it.
type Label struct {
	State  LabelState `json:"state"`
	Says   string     `json:"says"`
	Short  string     `json:"short,omitempty"`
	Detail string     `json:"detail,omitempty"`
}

// Labels is what stands under a document's title, in the order it is read:
// how much of it is built, then a disagreement, then being behind the code,
// each of the last two only where it is true. built is the document's built
// value or BuiltNotStated, disagrees says a contradiction marks it, and behind
// that a check found it untrue of the code (Standing.BehindTheCode). detail is
// what a planned document says of the code it plans to change
// (MovedSinceWritten), or what a reading of the code found missing from one
// partly built (Mark.NotBuilt). A planned document is never behind the code, because it
// does not describe it yet. The documents that state intent have no labels.
func Labels(kind, built string, disagrees, behind bool, detail string) []Label {
	if ProductKind(kind) {
		return nil
	}
	var labels []Label
	if artifact.CarriesBuilt(artifact.Kind(kind)) {
		labels = append(labels, builtMark(built, detail))
	}
	if disagrees {
		labels = append(labels, Label{State: LabelDisagrees, Says: disagreesSays})
	}
	if behind && !Planned(built) {
		labels = append(labels, Label{State: LabelBehind, Says: behindSays})
	}
	return labels
}

// NewVersion is the label of a document with a revision on its way to the
// target branch, for the step it is at, such as "in review", or for the
// operator to approve where it waits on him. Any kind of document can have it.
func NewVersion(step string, yours bool) Label {
	if yours {
		return Label{State: LabelNewVersionYours, Says: "New version for you to approve"}
	}
	return Label{State: LabelNewVersion, Says: "New version on its way: " + step}
}

// BeingBuilt is the label of a document a run, or the merge queue, holds a piece
// of now. It stands beside how much is built and does not change it.
func BeingBuilt() Label {
	return Label{State: LabelBeingBuilt, Says: "Being built now"}
}

// BuiltSays is how much of the document is built in the words its label has,
// and empty for a kind that does not carry it.
func (d Document) BuiltSays() string {
	for _, label := range Labels(d.Kind, d.BuiltLabel(), false, false, "") {
		return label.Says
	}
	return ""
}

// Planned says a built value is that of a document nothing of which is built.
func Planned(built string) bool { return built == string(artifact.BuiltProposed) }

func builtMark(built, detail string) Label {
	switch built {
	case string(artifact.BuiltProposed):
		return Label{State: LabelPlanned, Says: "Planned, not built yet", Short: "Planned", Detail: detail}
	case string(artifact.BuiltPartly):
		return Label{State: LabelPartly, Says: "Partly built", Short: "Partly", Detail: cmp.Or(detail, "The document's own text says which parts are built.")}
	case string(artifact.BuiltBuilt):
		return Label{State: LabelBuilt, Says: "Built", Short: "Built"}
	case "", BuiltNotStated:
		return Label{State: LabelNotStated, Says: "Not stated", Short: "Not stated", Detail: "Its header does not say how much of it is built."}
	}
	return MarkNotRead(fmt.Sprintf("its header says %q, which is none of the values it may hold", built))
}

// MarkNotRead is the label where how much is built could not be read, for the
// reason why.
func MarkNotRead(why string) Label {
	return Label{State: LabelNotRead, Says: "How much is built could not be read", Short: "Not read", Detail: "The reason: " + strings.TrimSuffix(why, ".") + "."}
}

// BehindTheCode says a check, or the review of every design, found the
// document untrue of the code it covers. A contradiction with another document
// does not make it so, and neither does code that changed with no check since.
func (s Standing) BehindTheCode() bool { return s.CodeState == StateNeedsUpdate }

// MovedSinceWritten is the sentence a planned document says where the code it
// covers changed on the target branch after its latest recorded revision, and
// empty where it did not, where the document is not planned, or where no
// revision is recorded. Where Git cannot say, the sentence says that.
func MovedSinceWritten(ctx context.Context, git Git, standing Standing, head string) string {
	document := standing.Document
	if !Planned(document.Built) || !document.DescribesCode() || document.Revised.IsZero() {
		return ""
	}
	const moved = "The code it plans to change has moved since this was written."
	if len(standing.Changes) > 0 && standing.Changes[0].At.After(document.Revised) {
		return moved
	}
	changed, err := git.changedAfter(ctx, head, document.Covers, document.Revised)
	switch {
	case err != nil:
		return "Whether the code it plans to change has moved since this was written could not be read: " + err.Error() + "."
	case changed:
		return moved
	}
	return ""
}

// changedAfter reports whether a change to any of paths landed on to's
// first-parent line after since.
func (g Git) changedAfter(ctx context.Context, to string, paths []string, since time.Time) (bool, error) {
	args := append([]string{"log", "--first-parent", "--format=%H %ct", "--max-count=1", "--since=" + since.UTC().Format(time.RFC3339), to, "--"}, pathspecs(paths)...)
	out, err := g.run(ctx, args...)
	if err != nil {
		return false, err
	}
	commits, err := listedCommits(out)
	return len(commits) > 0 && commits[0].At.After(since), err
}

// Found is what the check, or the review of every design, that found a
// document untrue recorded: what it found, empty where no reason was recorded,
// when, and the headings the part of the document it is about begins and ends
// with (CheckResult), which are the same where that part is one section.
type Found struct {
	Says         string    `json:"says,omitempty"`
	At           time.Time `json:"at,omitzero"`
	FirstSection string    `json:"first_section,omitempty"`
	LastSection  string    `json:"last_section,omitempty"`
}

// OneSection says the part it is about is known to be a single section. A part
// of several says no more than that the fault is somewhere in it.
func (f Found) OneSection() bool { return f.FirstSection != "" && f.FirstSection == f.LastSection }

// NoReasonRecorded is what is said where a check found a document untrue and
// recorded nothing of why.
const NoReasonRecorded = "The check that found this recorded no reason."

// Reason is what was found as a sentence, or that no reason was recorded.
func (f Found) Reason() string {
	says := strings.TrimSpace(f.Says)
	if says == "" {
		return NoReasonRecorded
	}
	return strings.TrimSuffix(says, ".") + "."
}

// said is the reason with the part it is about and the date, for a list with no links.
func (f Found) said() string {
	said := f.Reason()
	switch {
	case f.OneSection():
		said += fmt.Sprintf(" It is about the section %q.", f.FirstSection)
	case f.FirstSection != "":
		said += fmt.Sprintf(" It is about the part from %q to %q.", f.FirstSection, f.LastSection)
	case f.LastSection != "":
		said += fmt.Sprintf(" It is about the part from the top to %q.", f.LastSection)
	}
	if !f.At.IsZero() {
		said += " Found " + f.At.Local().Format("Jan 2, 2006 15:04 MST") + "."
	}
	return said
}

// planWrongSays opens the reason a planned document found untrue is due.
const planWrongSays = "Found wrong with the plan"

// FoundWrongSays is how many documents a check found wrong, and NeedReviewSays
// how many need a review, in the words every list and line of documents due uses.
func FoundWrongSays(count int) string { return fmt.Sprintf("%d found wrong", count) }

func NeedReviewSays(count int) string { return fmt.Sprintf("%d need a review", count) }

// StandsSays is where the document stands in the words a person reads: its
// labels' own where it disagrees with another document or is behind the code.
func (s Standing) StandsSays() string {
	var says []string
	if len(s.Contradictions) > 0 {
		says = append(says, disagreesSays)
	}
	switch {
	case s.BehindTheCode() && Planned(s.Document.Built):
		says = append(says, planWrongSays)
	case s.BehindTheCode():
		says = append(says, behindSays)
	case s.UntrueByReading:
		says = append(says, "needs update")
	case s.CodeState == StateNeedsReview || s.MarkQuestion != "":
		says = append(says, "needs review")
	}
	if len(says) == 0 {
		return "current"
	}
	return strings.Join(says, "; ")
}

// DueReasons is why the document is on the list of documents due, one sentence
// for each reason and nothing that is no reason: a disagreement, then how it
// stands against the code where that is not current, then a question about its
// mark, which is no result of a check against the code. A planned document gives
// its reason in words about the plan, followed by moved, MovedSinceWritten's
// sentence, where the plan itself is due.
func (s Standing) DueReasons(moved string) []string {
	reasons := s.reasonsBesideMark(moved)
	if s.UntrueByReading && !s.Document.DescribesCode() {
		reasons = append(reasons, "Found untrue by the daily reading of what is built: "+s.Found.said())
	}
	if s.MarkQuestion != "" {
		reasons = append(reasons, s.MarkQuestion)
	}
	return reasons
}

// reasonsBesideMark is the reasons that are not about its mark.
func (s Standing) reasonsBesideMark(moved string) []string {
	var reasons []string
	for _, found := range s.Contradictions {
		reasons = append(reasons, disagreesSays+": "+found.Says())
	}
	if s.CodeState == "" || s.CodeState == StateCurrent {
		return reasons
	}
	planned := Planned(s.Document.Built)
	switch {
	case s.BehindTheCode() && s.Found != nil:
		opens := behindSays
		if planned {
			opens = planWrongSays
		}
		reasons = append(reasons, opens+": "+s.Found.said())
	case planned && s.PlanFinding != "":
		reasons = append(reasons, s.PlanFinding)
	case planned || s.CodeFinding == "":
	case s.BehindTheCode():
		reasons = append(reasons, behindSays+": "+s.CodeFinding)
	default:
		reasons = append(reasons, s.CodeFinding)
	}
	if planned && moved != "" {
		reasons = append(reasons, moved)
	}
	return reasons
}
