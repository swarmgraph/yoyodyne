package machinedash

// The document trees page (docs/designs/one-dashboard.md, section 1): every
// factory's document tree, drawn from `yoyo director documents --json`. Each
// factory's tree is drawn from that factory's own `yoyo document tree --json`
// answer, carried whole by the director; a factory whose tree could not be
// read shows the reason, and the others still show. Every document links to
// that factory's own page for it, under the factory's address here.

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// TreesPath is the document trees page, and DocumentTrees its menu entry and
// title.
const (
	TreesPath     = "/documents"
	DocumentTrees = "Document trees"
)

// How often a page reads again while it is open: the home page and a
// factory's pages every 30 seconds, the document trees page every five
// minutes, because each reading runs every factory's tree command.
const (
	RefreshSeconds      = 30
	TreesRefreshSeconds = 5 * 60
)

// Tree is one factory on the document trees page.
type Tree struct {
	ID string `json:"id"`
	// Heading is the factory's name, and what became of its tree where it
	// could not be read or has none.
	Heading string `json:"heading"`
	// Unread marks a factory whose tree could not be read, so the page can
	// set it apart; Why then says why in words.
	Unread bool   `json:"unread,omitempty"`
	Why    string `json:"why,omitempty"`
	ReadAt string `json:"read_at"`
	From   string `json:"from,omitempty"`
	// Groups is the tree from the overview down, then the documents not
	// placed yet and those not reachable from the overview, each with its
	// heading in words.
	Groups []TreeGroup `json:"groups,omitempty"`
	// Check is what the factory's tree check found, and Findings each thing
	// it found, in the factory's own words.
	Check    string   `json:"check,omitempty"`
	Findings []string `json:"findings,omitempty"`
}

// TreeGroup is one list of documents on a factory's tree.
type TreeGroup struct {
	Heading   string     `json:"heading,omitempty"`
	Documents []TreeNode `json:"documents"`
}

// TreeNode is one document, with the documents under it.
type TreeNode struct {
	Says string `json:"says"`
	// Link is the factory's own page for the document, under its address
	// here; empty where the id is not one a page can be opened for.
	Link     string     `json:"link,omitempty"`
	Children []TreeNode `json:"children,omitempty"`
}

// treeAnswer is a factory's `yoyo document tree --json` answer as this page
// reads it. It is decoded here rather than with the factory's own types
// because the factory may run another build than this one.
type treeAnswer struct {
	Tree      []treeEntry `json:"tree"`
	Unplaced  []treeEntry `json:"unplaced"`
	Elsewhere []treeEntry `json:"elsewhere"`
	Report    struct {
		Findings []struct {
			Rule   string `json:"rule"`
			Path   string `json:"path"`
			Detail string `json:"detail"`
		} `json:"findings"`
		Uncovered         int    `json:"uncovered"`
		HistoryCannotTell string `json:"history_cannot_tell"`
	} `json:"report"`
}

type treeEntry struct {
	ID       string      `json:"id"`
	Kind     string      `json:"kind"`
	Level    int         `json:"level"`
	Bytes    int         `json:"bytes"`
	Limit    int         `json:"limit"`
	Built    string      `json:"built"`
	State    string      `json:"state"`
	Children []treeEntry `json:"children"`
}

// DocumentPath is the address of a factory's own page for one document: the
// factory's own /documents/<id>, under the factory's address here.
func DocumentPath(factory, document string) string {
	return FactoryPath(factory) + "documents/" + url.PathEscape(document)
}

// BuildTrees is the document trees page, from one status reading for the menu
// and one documents reading for the trees, with times in the zone given.
func BuildTrees(report director.Report, documents director.DocumentsReport, zone *time.Location) View {
	view := View{Title: DocumentTrees, Menu: menu(report, TreesPath), Refresh: TreesRefreshSeconds}
	view.ThisPage = DocumentTrees
	if len(documents.LeftOut) > 0 {
		view.Notes = append(view.Notes, "Left out by the director's configuration: "+strings.Join(documents.LeftOut, ", ")+".")
	}
	view.Notes = append(view.Notes, "Each factory's tree is its own `yoyo document tree` answer. It is read when a page first needs it, and read again once that reading is five minutes old.")
	if len(documents.Factories) == 0 {
		view.Notes = append(view.Notes, "No factory on this machine is covered by the director.")
	}
	view.Trees = []Tree{}
	for _, factory := range documents.Factories {
		view.Trees = append(view.Trees, tree(factory, zone))
	}
	return view
}

func tree(factory director.DocumentTree, zone *time.Location) Tree {
	t := Tree{ID: factory.ID, Heading: factory.ID, ReadAt: "read at " + factory.ReadAt.In(zone).Format(timeLayout)}
	if factory.Directory != "" {
		t.From = "from " + factory.Directory
	}
	switch {
	case factory.NoRepository:
		t.Heading, t.Why = factory.ID+": no documents to show", "because "+factory.Unread
		return t
	case factory.EarlierHome:
		t.Heading, t.Why = factory.ID+": its document tree is not shown here", "because "+factory.Unread
		return t
	case factory.Unread != "":
		return unread(t, factory.Unread)
	}
	var answer treeAnswer
	if err := json.Unmarshal(factory.Tree, &answer); err != nil {
		return unread(t, "its document tree answer could not be read: "+err.Error())
	}
	if len(answer.Tree) == 0 {
		t.Groups = append(t.Groups, TreeGroup{Heading: "No overview is recorded yet, so nothing is placed under one.", Documents: []TreeNode{}})
	} else {
		t.Groups = append(t.Groups, TreeGroup{Documents: nodes(factory.ID, answer.Tree)})
	}
	if len(answer.Unplaced) > 0 {
		t.Groups = append(t.Groups, TreeGroup{Heading: "Not placed in the tree yet, " + count(len(answer.Unplaced), "document") + ":",
			Documents: nodes(factory.ID, answer.Unplaced)})
	}
	if len(answer.Elsewhere) > 0 {
		t.Groups = append(t.Groups, TreeGroup{Heading: "Not reachable from the overview, because a parent is missing or the parents loop, " +
			count(len(answer.Elsewhere), "document") + ":", Documents: nodes(factory.ID, answer.Elsewhere)})
	}
	if len(answer.Report.Findings) == 0 {
		t.Check = "The tree check finds nothing wrong."
	} else {
		t.Check = "The tree check finds " + count(len(answer.Report.Findings), "problem") + ":"
	}
	for _, finding := range answer.Report.Findings {
		t.Findings = append(t.Findings, fmt.Sprintf("%s: %s (%s)", finding.Path, finding.Detail, finding.Rule))
	}
	if answer.Report.HistoryCannotTell != "" {
		t.Findings = append(t.Findings, "The history rule could not be checked: "+answer.Report.HistoryCannotTell)
	}
	return t
}

func unread(t Tree, why string) Tree {
	t.Heading, t.Unread, t.Why = t.ID+": its document tree could not be read", true, "error: "+why
	return t
}

// nodes is each document as `yoyo document tree` prints its line, with a
// link to the factory's own page for it.
func nodes(factory string, entries []treeEntry) []TreeNode {
	out := make([]TreeNode, 0, len(entries))
	for _, entry := range entries {
		says := fmt.Sprintf("%s (%s): level %d, %s of %s, %s", entry.ID, entry.Kind, entry.Level, kilobytes(entry.Bytes), kilobytes(entry.Limit), entry.State)
		if entry.Built != "" {
			says = "[" + entry.Built + "] " + says
		}
		node := TreeNode{Says: says}
		if readmodel.ValidDocumentID(entry.ID) {
			node.Link = DocumentPath(factory, entry.ID)
		}
		if len(entry.Children) > 0 {
			node.Children = nodes(factory, entry.Children)
		}
		out = append(out, node)
	}
	return out
}

func kilobytes(bytes int) string { return fmt.Sprintf("%.1f KB", float64(bytes)/1024) }

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
