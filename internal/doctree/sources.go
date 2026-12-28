package doctree

import (
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
)

// Source is one document as a reader that already holds its text hands it to
// the tree, rather than the tree reading the file under a root: the
// dashboard, which reads each document from Git at the commit its reading was
// taken at, is one.
type Source struct {
	ID     string
	Title  string
	Kind   string
	Path   string
	Parent string
	Built  string
	Covers []string
	// Body is the document's text below its header.
	Body string
	// Unread says the text could not be read: the document is in the tree with
	// no size and no links, and is never said to miss a link to a child.
	Unread bool
}

// FromSources builds the tree from documents whose text the caller has read,
// in force and outside the history folder, so Check holds them to the same
// rules it holds the files under a root to (Read). root is the repository the
// documents' links are resolved in.
func FromSources(root string, sources []Source) Tree {
	tree := Tree{byID: map[string]int{}, outside: map[string]bool{}}
	for _, source := range sources {
		if source.Kind == string(artifact.KindInvariant) || doclink.InHistory(source.Path) {
			continue
		}
		node := Node{
			ID: source.ID, Title: source.Title, Kind: source.Kind, Path: source.Path,
			Parent: strings.TrimSpace(source.Parent), Built: source.Built, Covers: source.Covers,
		}
		if !source.Unread {
			node.Bytes = len(strings.TrimSpace(source.Body))
			node.PartOf = partOfLine(source.Body)
			node.links = map[string]bool{}
			for _, target := range doclink.LinkTargets(root, source.Path, source.Body) {
				node.links[target] = true
			}
		}
		if source.Kind == string(artifact.KindOverview) {
			tree.Overview = source.ID
		}
		tree.Nodes = append(tree.Nodes, node)
	}
	tree.index()
	return tree
}
