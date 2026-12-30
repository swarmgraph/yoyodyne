package main

import (
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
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
}

const (
	labelCommit  = "8f2c4e1a9b7d3c5e6f708192a3b4c5d6e7f80912"
	lendingWords = "A tool is lent for a week."
	otherWords   = "A tool is lent for a month."
	planFound    = "This was found wrong with the plan by the check after the landing of 8f2c4e1a9b7d: a reminder is planned by post."
	behindFound  = "the last check found the reminder described as sent by post"
)

var labelledDocuments = []labelledDocument{
	{id: "lending-goals", title: "Lending goals", kind: "goals"},
	{id: "lending", title: "Lending", kind: "design", built: "built", code: doccoverage.StateCurrent, finding: "still true at 8f2c4e1a9b7d"},
	{id: "reminders", title: "Reminders", kind: "design", built: "partly built", code: doccoverage.StateCurrent, finding: "still true at 8f2c4e1a9b7d"},
	{id: "waiting-list", title: "The waiting list", kind: "design", built: "proposed", disagrees: true, code: doccoverage.StateNeedsUpdate, finding: behindFound,
		moved: "The code it plans to change has moved since this was written."},
	{id: "repairs", title: "Repairs", kind: "design", built: doccoverage.BuiltNotStated, code: doccoverage.StateNeedsReview, finding: "its header does not say how much of it is built"},
	{id: "returns", title: "Returns", kind: "part", built: "built", disagrees: true},
	{id: "notices", title: "Notices", kind: "part", built: "built", code: doccoverage.StateNeedsUpdate, finding: behindFound},
	{id: "late-fees", title: "Late fees", kind: "part", built: "partly built", disagrees: true, code: doccoverage.StateNeedsUpdate, finding: behindFound},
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
		line(each.id, each.title, each.kind, each.built, "overview", each.moved)
		if each.covers != "" {
			reading.Tree[len(reading.Tree)-1].Covers = []string{each.covers}
		}
		if each.code == "" && !each.disagrees {
			continue
		}
		document := readmodel.DesignDocument{ID: each.id, Title: each.title, Kind: each.kind, Path: "docs/" + each.id + ".md", Built: each.built,
			State: each.code, Finding: each.finding, CodeState: each.code, CodeFinding: each.finding}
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
		return fmt.Appendf(nil, "---\nid: %s\nkind: %s\ntitle: %s\nparent: overview\n%s---\n\n# %s\n\n## How long\n\n%s\n", id, each.kind, each.title, built, each.title, words), nil
	}
	return nil, fmt.Errorf("the labels sample has no document at %s", file)
}
