package main

import (
	"cmp"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// labelSample is the documents sample holding a document in every state a label
// can have, named in a scenario where the others name a fixture.
const labelSample = "documents-labels"

// labelledDocument is one document of that sample. disagrees gives it a
// contradiction with the lending design, and code is where it stands against
// the code it covers.
type labelledDocument struct {
	id, title, kind, built string
	disagrees              bool
	code                   doccoverage.State
	finding, moved, covers string
	// parent is the document above it, the overview where it names none, stage
	// and yours the revision of it on its way, and found what the check that
	// found it untrue recorded.
	parent, stage string
	yours         bool
	found         *readmodel.FoundUntrue
	// notBuilt is what a reading of the code found missing, words what it gave
	// each agreed passage, which decision holds.
	notBuilt, decision string
	words              map[string]string
}

const (
	labelCommit  = "8f2c4e1a9b7d3c5e6f708192a3b4c5d6e7f80912"
	lendingWords = "A tool is lent for a week."
	otherWords   = "A tool is lent for a month."
	planFound    = "This was found wrong with the plan by the check after the landing of 8f2c4e1a9b7d: a reminder is planned by post."
	behindFound  = "the last check found the reminder described as sent by post"
)

var labelFoundAt = time.Date(2026, 12, 5, 18, 30, 0, 0, time.UTC)

var labelledDocuments = []labelledDocument{
	{id: "lending-goals", title: "Lending goals", kind: "goals", stage: readmodel.StageWaitingForApproval, yours: true},
	{id: "lending", title: "Lending", kind: "design", built: "built", stage: readmodel.StageInMergeQueue, code: doccoverage.StateCurrent, finding: "still true at 8f2c4e1a9b7d"},
	{id: "reminders", title: "Reminders", kind: "design", built: "partly built", stage: readmodel.StageDraft, code: doccoverage.StateCurrent, finding: "still true at 8f2c4e1a9b7d",
		notBuilt: "Nobody can ask for a reminder by post yet.",
		words:    map[string]string{"decision/1": "built", "decision/2": "proposed", "decision/3": "partly built"},
		decision: "- A neighbour is reminded the day before a tool is due back, by a note through the door that names the tool and who lent it.\n- A neighbour is reminded by post.\n" +
			"- A neighbour who is late is reminded each week.\n- A neighbour can say how they would like to be reminded.\n"},
	{id: "waiting-list", title: "The waiting list", kind: "design", built: "proposed", disagrees: true, code: doccoverage.StateNeedsUpdate, finding: behindFound,
		moved: "The code it plans to change has moved since this was written.",
		found: &readmodel.FoundUntrue{Says: "A reminder is planned by post.", At: labelFoundAt, Link: "Open the section it is about, “How long”", Address: "/documents/waiting-list#how-long"}},
	{id: "deposits", title: "Deposits", kind: "design", built: "proposed", parent: "waiting-list", code: doccoverage.StateNeedsUpdate, finding: behindFound,
		found: &readmodel.FoundUntrue{Says: doccoverage.NoReasonRecorded, At: labelFoundAt}},
	{id: "repairs", title: "Repairs", kind: "design", built: doccoverage.BuiltNotStated, code: doccoverage.StateNeedsReview, finding: "its header does not say how much of it is built"},
	{id: "returns", title: "Returns", kind: "part", built: "built", disagrees: true, stage: readmodel.StageWaitingForApproval},
	{id: "notices", title: "Notices", kind: "part", built: "built", stage: readmodel.StageApprovedNotLanded, code: doccoverage.StateNeedsUpdate, finding: behindFound,
		found: &readmodel.FoundUntrue{Says: "A reminder is described as sent by post.", At: labelFoundAt, Link: "Open the section it is about, “How long”", Address: "/documents/notices#how-long"}},
	{id: "late-fees", title: "Late fees", kind: "part", built: "partly built", parent: "returns", disagrees: true, code: doccoverage.StateNeedsUpdate, finding: behindFound,
		found: &readmodel.FoundUntrue{Says: "A late fee is described as a flat sum.", At: labelFoundAt, Link: "Open where the part it is about begins: it runs from “How long” to “What is owed”", Address: "/documents/late-fees#how-long"}},
	{id: "donations", title: "Donations", kind: "design", built: "half done", covers: "internal/donations"},
}

// labelledReading is the sample's reading, its labels left to LabelTree.
func labelledReading() readmodel.DesignDocuments {
	at := time.Date(2026, 12, 7, 14, 0, 0, 0, time.UTC)
	reading := readmodel.DesignDocuments{ObservedAt: at.Add(time.Hour), Commit: labelCommit, Editor: "vscode", Overview: "overview"}
	line := func(id, title, kind, built, parent, moved string) {
		reading.Tree = append(reading.Tree, readmodel.TreeDocument{ID: id, Title: title, Kind: kind, Path: "docs/" + id + ".md", Parent: parent, Built: built, Moved: moved,
			Level: 1, Limit: 16 << 10, Bytes: 900, Address: "/documents/" + id})
	}
	line("overview", "The tool library", "overview", "", "", "")
	for _, each := range labelledDocuments {
		line(each.id, each.title, each.kind, each.built, cmp.Or(each.parent, "overview"), each.moved)
		if each.words != nil {
			reading.Tree[len(reading.Tree)-1].Mark = &doccoverage.Mark{NotBuilt: each.notBuilt, Read: &doccoverage.MarkReading{Commit: labelCommit, At: at, Built: each.built, Passages: each.words}}
		}
		reading.Tree[len(reading.Tree)-1].Stage = readmodel.DocumentStage{Stage: cmp.Or(each.stage, readmodel.StageMerged), Says: "Made up for this sample.", Yours: each.yours}
		if each.covers != "" {
			reading.Tree[len(reading.Tree)-1].Covers = []string{each.covers}
		}
		if each.code == "" && !each.disagrees {
			continue
		}
		document := readmodel.DesignDocument{ID: each.id, Title: each.title, Kind: each.kind, Path: "docs/" + each.id + ".md", Built: each.built,
			State: each.code, Finding: each.finding, CodeState: each.code, CodeFinding: each.finding, Found: each.found}
		if doccoverage.Planned(each.built) {
			document.PlanFinding = planFound
		}
		if each.disagrees {
			document.State = doccoverage.StateNeedsUpdate
			document.Contradictions = []doccoverage.Contradiction{{Lower: each.id, Upper: "lending", LowerPassage: otherWords, UpperPassage: lendingWords, Commit: labelCommit, At: at}}
			document.Finding = document.Contradictions[0].Says()
		}
		switch document.State {
		case doccoverage.StateNeedsUpdate:
			reading.NeedsUpdate++
		case doccoverage.StateNeedsReview:
			reading.NeedsReview++
		default:
			reading.Current++
		}
		reading.Documents = append(reading.Documents, document)
	}
	// Each document due is one unsettled thing, as the read model counts it.
	for _, document := range reading.Documents {
		if document.State == doccoverage.StateCurrent {
			continue
		}
		for at := range reading.Tree {
			if line := &reading.Tree[at]; line.ID == document.ID {
				line.Unsettled, line.UnsettledBelow = 1, 1
			} else if line.ID == reading.Overview {
				line.UnsettledBelow++
			}
		}
	}
	reading.Due = reading.NeedsUpdate + reading.NeedsReview
	return reading
}

// labelledText is the text of the sample's document at file.
func labelledText(file string) ([]byte, error) {
	id := strings.TrimSuffix(path.Base(file), ".md")
	if id == "overview" {
		return []byte("---\nid: overview\nkind: overview\ntitle: The tool library\n---\n\n# The tool library\n\nNeighbours lend each other tools.\n"), nil
	}
	for _, each := range labelledDocuments {
		if each.id != id {
			continue
		}
		words := lendingWords
		if each.disagrees {
			words = otherWords
		}
		built := ""
		if each.built != "" && each.built != doccoverage.BuiltNotStated {
			built = "built: " + each.built + "\n"
		}
		if each.decision != "" {
			words += "\n\n## Decision\n\n" + strings.TrimSuffix(each.decision, "\n")
		}
		return fmt.Appendf(nil, "---\nid: %s\nkind: %s\ntitle: %s\nparent: overview\n%s---\n\n# %s\n\n## How long\n\n%s\n", id, each.kind, each.title, built, each.title, words), nil
	}
	return nil, fmt.Errorf("the labels sample has no document at %s", file)
}

// nameEpicSample gives the labels sample's documents their epics, those of the
// epics sample and one not started: Lending has the one being worked on, and a
// run holds its item; Reminders the one not started; Notices the delivered one;
// Returns two; Late fees all three; and Repairs is only mentioned by an item.
// The waiting list has one nobody has named, whose seven pieces are not started
// beside a finished design and a piece retired; Donations has that one and a
// named one; and the work on Deposits is under a general heading.
func nameEpicSample(standing *readmodel.Standing) {
	standing.Epics.Open = append(standing.Epics.Open, readmodel.OpenEpic{WorkItemID: "yoyodyne-ep4", Title: "A picture of the lending rules, drawn from the rules themselves",
		Ready: 7, OpenMembers: 7, EpicStanding: readmodel.EpicStanding{State: readmodel.EpicWorking}})
	builds := func(document string) string { return "Builds document: " + document + " at revision 1\n" }
	items := []beads.WorkItem{
		{ID: "yoyodyne-ep1.1", Notes: builds("late-fees")},
		{ID: "yoyodyne-ep1.4", Notes: builds("lending") + builds("returns")},
		{ID: "yoyodyne-ep2.1", Notes: builds("notices") + builds("late-fees")},
		{ID: "yoyodyne-ep4.1", Notes: builds("reminders") + builds("returns") + builds("late-fees") + builds("donations")},
		{ID: "yoyodyne-ep4.2", Description: "See docs/repairs.md.", Notes: "Goal served: repairs"},
	}
	const unnamed, heading = "yoyodyne-ep5", "yoyodyne-heading"
	items = append(items,
		beads.WorkItem{ID: unnamed, Title: "A waiting list for each tool, kept in the order asked", Notes: "Builds no document\n" + goal.CountsAsEpic},
		beads.WorkItem{ID: unnamed + ".design", Parent: unnamed, Status: "closed", Executor: domain.ConversationWith(domain.RoleArchitect), Notes: builds("waiting-list")},
		beads.WorkItem{ID: unnamed + ".retired", Parent: unnamed, Status: "closed", CloseReason: beads.RetiredWithoutBeingDone},
		beads.WorkItem{ID: heading, Title: "Lending rules", Notes: goal.NotAnEpic},
		beads.WorkItem{ID: heading + ".1", Parent: heading, Notes: builds("deposits")})
	for number := range 7 {
		items = append(items, beads.WorkItem{ID: fmt.Sprintf("%s.%d", unnamed, number+1), Parent: unnamed, Status: "open", Notes: builds("waiting-list") + builds("donations")})
	}
	list := noWorkItems(standing.ObservedAt)
	list.Items = []readmodel.WorkItemRow{{ID: "yoyodyne-ep1.4", State: readmodel.WorkItemWorkedOn, Detail: readmodel.DetailDeveloping}}
	named := *standing
	named.WorkItems = list
	named.NameDocumentWork(items, nil, []readmodel.EpicItems{
		{ID: "yoyodyne-ep1", Items: []string{"yoyodyne-ep1.1", "yoyodyne-ep1.4"}},
		{ID: "yoyodyne-ep2", Items: []string{"yoyodyne-ep2.1"}},
		{ID: "yoyodyne-ep4", Items: []string{"yoyodyne-ep4.1", "yoyodyne-ep4.2"}},
	}, nil)
	named.WorkItems = standing.WorkItems
	*standing = named
}
