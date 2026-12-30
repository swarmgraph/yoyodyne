package doccoverage

import (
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
)

// LabelStates lists every state a label can have.
func LabelStates() []LabelState {
	return []LabelState{LabelPlanned, LabelPartly, LabelBuilt, LabelNotStated, LabelNotRead, LabelDisagrees, LabelBehind}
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
// that a check found it untrue of the code (Standing.BehindTheCode). moved is
// what a planned document says of the code it plans to change
// (MovedSinceWritten). A planned document is never behind the code, because it
// does not describe it yet. The documents that state intent have no labels.
func Labels(kind, built string, disagrees, behind bool, moved string) []Label {
	if ProductKind(kind) {
		return nil
	}
	var labels []Label
	if artifact.CarriesBuilt(artifact.Kind(kind)) {
		labels = append(labels, builtMark(built, moved))
	}
	if disagrees {
		labels = append(labels, Label{State: LabelDisagrees, Says: disagreesSays})
	}
	if behind && !Planned(built) {
		labels = append(labels, Label{State: LabelBehind, Says: behindSays})
	}
	return labels
}

// Planned says a built value is that of a document nothing of which is built.
func Planned(built string) bool { return built == string(artifact.BuiltProposed) }

func builtMark(built, moved string) Label {
	switch built {
	case string(artifact.BuiltProposed):
		return Label{State: LabelPlanned, Says: "Planned, not built yet", Short: "Planned", Detail: moved}
	case string(artifact.BuiltPartly):
		return Label{State: LabelPartly, Says: "Partly built", Short: "Partly", Detail: "The document's own text says which parts are built."}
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

// DueReasons is why the document is on the list of documents due, one sentence
// for each reason, a disagreement told apart from how it stands against the
// code. A planned document gives its reason in words about the plan, followed by
// moved, MovedSinceWritten's sentence.
func (s Standing) DueReasons(moved string) []string {
	var reasons []string
	for _, found := range s.Contradictions {
		reasons = append(reasons, disagreesSays+": "+found.Says())
	}
	switch {
	case Planned(s.Document.Built):
		for _, says := range []string{s.PlanFinding, moved} {
			if says != "" {
				reasons = append(reasons, says)
			}
		}
	case s.CodeFinding == "":
	case s.BehindTheCode():
		reasons = append(reasons, behindSays+": "+s.CodeFinding)
	default:
		reasons = append(reasons, s.CodeFinding)
	}
	return reasons
}
