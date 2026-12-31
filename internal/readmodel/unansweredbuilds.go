package readmodel

// The items that name a document not wholly built and do not say whether they
// build it (docs/designs/what-is-built-and-what-is-wanted.md, rulings 2, 15 and
// 16), and those with a document's work below them that nobody has said is an
// epic or is not (docs/designs/epics-nobody-has-named.md, ruling 2). The list is
// worked out from the items on each read and stored nowhere; `yoyo document
// builds` and the Lead Product Manager's pass both show it.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

// MaxUnansweredBuildsShown is how many of the items are listed at a time.
const MaxUnansweredBuildsShown = 20

// maxUnansweredTitleBytes bounds one title on a line of the list.
const maxUnansweredTitleBytes = 160

// buildsAskedFrom is when items began to say which document they build. One
// that closed before it is never listed.
var buildsAskedFrom = time.Date(2026, time.December, 30, 23, 0, 0, 0, time.UTC)

// NotWhollyBuilt reports a document in force whose mark is proposed or partly
// built. The mark is the document's Built, which Marked sets to the one worked
// out.
func NotWhollyBuilt(document artifact.Artifact) bool {
	return document.InForce() && artifact.CarriesBuilt(document.Kind) &&
		(document.Built == artifact.BuiltProposed || document.Built == artifact.BuiltPartly)
}

// BuiltSays is a document's mark in the words every surface shows it in.
func BuiltSays(document artifact.Artifact) string {
	for _, label := range doccoverage.Labels(string(document.Kind), string(document.Built), false, false, "") {
		return label.Says
	}
	return string(document.Built)
}

// Marked is documents with Built set to the mark worked out for each, by id. One
// the marks leave out keeps what its header says.
func Marked(documents []artifact.Artifact, marks map[string]string) []artifact.Artifact {
	marked := slices.Clone(documents)
	for index := range marked {
		if built := marks[marked[index].ID]; built != "" {
			marked[index].Built = artifact.Built(built)
		}
	}
	return marked
}

// UnansweredBuild is one item on the list: the documents it names, where that is
// a question, and whether it is asked if it counts as an epic.
type UnansweredBuild struct {
	WorkItemID string            `json:"work_item_id"`
	Title      string            `json:"title"`
	Closed     bool              `json:"closed,omitempty"`
	InOpenEpic bool              `json:"in_open_epic,omitempty"`
	Documents  []UnbuiltDocument `json:"documents,omitempty"`
	AsksEpic   bool              `json:"asks_epic,omitempty"`
}

// UnbuiltDocument is one document an item names that is not wholly built.
type UnbuiltDocument struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Built string `json:"built"`
}

// UnansweredBuilds is the whole list, in the order it is settled in: unfinished
// items first, those of open epics before the rest, then closed ones, and the
// longest admitted first within each. The scope is empty while
// epic mode is off, and then no item counts as in an open epic. named reports an
// item the operator has ever named as an epic, and nil is that he named none.
func UnansweredBuilds(items []beads.WorkItem, documents []artifact.Artifact, scope maystart.Scope, named func(id string) bool) []UnansweredBuild {
	asked := epicsToAskOf(items, named)
	var unbuilt []artifact.Artifact
	for _, document := range documents {
		if NotWhollyBuilt(document) {
			unbuilt = append(unbuilt, document)
		}
	}
	items = slices.Clone(items)
	slices.SortStableFunc(items, func(a, b beads.WorkItem) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), strings.Compare(a.ID, b.ID))
	})
	var open, rest, closed []UnansweredBuild
	for _, item := range items {
		entry := UnansweredBuild{WorkItemID: item.ID, Title: oneLineText(item.Title), Closed: item.Status == "closed", InOpenEpic: scope.Holds(item.ID), AsksEpic: asked[item.ID]}
		settled := goal.HoldsBuildsLine(item.Notes) || entry.Closed && item.ClosedAt.Before(buildsAskedFrom)
		for _, document := range unbuilt {
			if !settled && document.NamedIn(item.Title+"\n"+item.Description) {
				entry.Documents = append(entry.Documents, UnbuiltDocument{ID: document.ID, Title: oneLineText(document.Title), Built: BuiltSays(document)})
			}
		}
		switch {
		case len(entry.Documents) == 0 && !entry.AsksEpic:
		case entry.Closed:
			closed = append(closed, entry)
		case entry.InOpenEpic:
			open = append(open, entry)
		default:
			rest = append(rest, entry)
		}
	}
	return slices.Concat(open, rest, closed)
}

// epicsToAskOf is each item to be asked whether it counts as an epic: one with an
// item that belongs to a document below it, however far down, that is not closed,
// is not a developer run's, was never named as an epic, and has no answer.
func epicsToAskOf(items []beads.WorkItem, named func(id string) bool) map[string]bool {
	byID := make(map[string]beads.WorkItem, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	asked, seen := map[string]bool{}, map[string]bool{}
	for _, item := range items {
		if len(documentsOf(item)) == 0 {
			continue
		}
		for _, above := range beads.Above(item, byID) {
			if seen[above.ID] {
				break
			}
			seen[above.ID] = true
			_, answered := goal.EpicAnswer(above.WithText().Notes)
			asked[above.ID] = !answered && !isClosed(above) && !above.Executor.DeveloperRun() && (named == nil || !named(above.ID))
		}
	}
	return asked
}

// UnansweredBuildsSources is what the list is read from.
type UnansweredBuildsSources struct {
	Items interface {
		List(ctx context.Context, status string) ([]beads.WorkItem, error)
	}
	Documents func() (artifact.Set, error)
	// Marks is how much of each document is built as it is worked out, by id. Nil
	// reads the headers.
	Marks func(ctx context.Context) (map[string]string, error)
	// Epics is the open epics while epic mode is on, which only order the list.
	Epics func(ctx context.Context) (maystart.Scope, error)
	// Named is the record of every epic the operator named, whatever the mode.
	Named func() (epicscope.Record, error)
}

// Read is the list as it stands now. Epics that cannot be read leave the list
// whole and in the order it has with none, and problem says so. Where the epics
// the operator named cannot be read, no item is asked whether it is one.
func (s UnansweredBuildsSources) Read(ctx context.Context) (list []UnansweredBuild, problem string, err error) {
	set, err := s.Documents()
	if err != nil {
		return nil, "", fmt.Errorf("read the documents: %w", err)
	}
	items, err := s.Items.List(ctx, "")
	if err != nil {
		return nil, "", fmt.Errorf("list the work items: %w", err)
	}
	documents := set.Artifacts
	if s.Marks != nil {
		marks, err := s.Marks(ctx)
		if err != nil {
			problem = "how much of each document is built could not be worked out, so it is read from the headers: " + err.Error()
		}
		documents = Marked(documents, marks)
	}
	scope, err := s.Epics(ctx)
	if err != nil {
		problem = joinProblems(problem, "which items are in an open epic could not be read, so none is listed ahead for it: "+err.Error())
	}
	record, err := s.Named()
	if err != nil {
		problem = joinProblems(problem, "which epics the operator named could not be read, so no item is asked here whether it counts as an epic: "+err.Error())
	}
	named := func(id string) bool {
		_, found := record.Named(id)
		return found || err != nil
	}
	return UnansweredBuilds(items, documents, scope, named), problem, nil
}

// RenderUnansweredBuilds is the first MaxUnansweredBuildsShown of the list, one
// line each, and how many are left. It is empty where there is none.
func RenderUnansweredBuilds(list []UnansweredBuild) string {
	var out strings.Builder
	for _, entry := range list[:min(len(list), MaxUnansweredBuildsShown)] {
		closed := ""
		if entry.Closed {
			closed = ", closed"
		}
		named := make([]string, 0, len(entry.Documents))
		for _, document := range entry.Documents {
			named = append(named, fmt.Sprintf("%q (%s; %s)", singleLine(document.Title, maxUnansweredTitleBytes), document.ID, document.Built))
		}
		var asks []string
		if len(named) > 0 {
			asks = append(asks, "names "+strings.Join(named, " and "))
		}
		if entry.AsksEpic {
			asks = append(asks, `has work under it that belongs to a document: does it count as an epic? "epic":true if it is work with one outcome, finished when its pieces are, or "epic":false if it only collects work of one kind`)
		}
		fmt.Fprintf(&out, "- %s (%s)%s, %s\n", singleLine(entry.Title, maxUnansweredTitleBytes), entry.WorkItemID, closed, strings.Join(asks, "; and "))
	}
	if left := len(list) - MaxUnansweredBuildsShown; left > 0 {
		fmt.Fprintf(&out, "%d more are left, and are listed once these are settled.\n", left)
	}
	return out.String()
}

// UnansweredBuildsSection is the list as the Lead Product Manager's pass is
// handed it, and empty where there is nothing to settle.
func UnansweredBuildsSection(list []UnansweredBuild) string {
	if len(list) == 0 {
		return ""
	}
	return fmt.Sprintf("## Items that do not say whether they build the document they name, or whether they count as an epic (%d)\n\n", len(list)) +
		"Settle each with a \"serves\" naming the item. For one that names a document that is not wholly built, give \"builds\":[\"document-id\"] where its work builds the document, or \"builds\":[] where it only names it. A closed item is settled the same way. For one asked whether it counts as an epic, give \"epic\":true or \"epic\":false: until then the page of a document whose work is under it shows no epic for that work. One \"serves\" may give both.\n\n" +
		RenderUnansweredBuilds(list)
}
