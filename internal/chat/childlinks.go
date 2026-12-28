package chat

// The links down from a parent document to its children, as a role writes one
// of them (docs/designs/missing-child-links-reach-their-owner.md, decisions 1
// and 4).
//
//   - The answer to a write names each child the written text does not link to,
//     and the parent that does not link to the written document, reading the
//     tree on the target branch with the written document in place of its landed
//     copy (linksSaid). It refuses nothing: a child and its parent's line land
//     separately.
//   - While epic mode is on, a revision inside no open epic is let through
//     where the document has an open child-linked follow-up the writing role
//     owns, and the revision only adds lines, each linking to a child one of
//     those follow-ups names (addsOnlyChildLinks). The children are kept on the
//     write and its handoff (runstate.DocumentPublication.ForChildLinks), so its
//     run is not held for the epics and its reviewer is told why.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// DocumentTree reads the document tree on the target branch. It is satisfied
// by doctree.AtCommit.
type DocumentTree interface {
	CurrentBranch(ctx context.Context) (string, error)
	BranchCommit(ctx context.Context, branch string) (string, error)
	Tree(ctx context.Context, commit string) (doctree.Tree, error)
	// Document is one document's file as commit holds it.
	Document(ctx context.Context, commit, path string) ([]byte, error)
}

// FollowUps lists the follow-ups the product keeps. It is satisfied by
// *runstate.FollowUpStore.
type FollowUps interface {
	List() ([]followup.FollowUp, error)
}

// targetTree is the document tree at the commit the target branch was at when
// it was read, or why it could not be.
type targetTree struct {
	commit string
	tree   doctree.Tree
	err    error
}

// readTargetTree reads the tree on the target branch, once for each block of
// documents: refuseWrites forgets the last reading.
func (s *Session) readTargetTree(ctx context.Context) targetTree {
	if s.targetTree != nil {
		return *s.targetTree
	}
	var read targetTree
	branch, err := s.options.DocumentTree.CurrentBranch(ctx)
	if err == nil {
		read.commit, err = s.options.DocumentTree.BranchCommit(ctx, branch)
	}
	if err == nil {
		read.tree, err = s.options.DocumentTree.Tree(ctx, read.commit)
	}
	read.err = err
	s.targetTree = &read
	return read
}

// writtenText is the text below its header a write leaves the document with:
// its body, or for a section revision the target branch's copy with that
// section replaced. landed is that copy's text, empty where the branch holds no
// copy, and a section revision is then the checkout's copy with it replaced.
func (s *Session) writtenText(write artifact.Write, landed string) (string, error) {
	if strings.TrimSpace(write.Section) == "" {
		return write.Body, nil
	}
	if landed == "" {
		text, _, err := s.options.Documents.SectionDocument(write)
		return text, err
	}
	return artifact.ReplaceSection(landed, write.Section, write.Body)
}

// landedText is the target branch's copy of one document: its header and the
// text below it.
func (s *Session) landedText(ctx context.Context, commit, path string) (artifact.Artifact, string, error) {
	content, err := s.options.DocumentTree.Document(ctx, commit, path)
	if err != nil {
		return artifact.Artifact{}, "", err
	}
	recorded, err := artifact.ParseDocument(content)
	if err != nil {
		return artifact.Artifact{}, "", fmt.Errorf("read %s: %w", path, err)
	}
	text, err := artifact.DocumentBody(content)
	return recorded, text, err
}

// linksSaid is what the answer to a write says of the links between the written
// document and the ones above and below it: each child it does not link to, and
// its parent where that does not link to it. It is empty where every link is
// there, for a write that leaves no document in the tree, such as a retire or an
// invariant, and for a settle, which changes no text. A tree that could not be read is said, and refuses nothing.
func (s *Session) linksSaid(write artifact.Write) string {
	if s.options.DocumentTree == nil || s.options.Documents == nil || write.Action == artifact.WriteRetire || write.Action == artifact.WriteSettle {
		return ""
	}
	said, err := s.missingLinksSaid(context.Background(), write)
	if err != nil {
		return fmt.Sprintf("Whether it links to each of its children, and its parent links to it, could not be told, because the document tree on the target branch could not be read: %s. The write is not refused for this. ", singleLine(err.Error(), maxTrackerFailureBytes))
	}
	return said
}

func (s *Session) missingLinksSaid(ctx context.Context, write artifact.Write) (string, error) {
	id := strings.TrimSpace(write.ID)
	kind := write.Kind
	if kinds, ok := s.options.Documents.(documentKinds); ok && write.Action == artifact.WriteRevise {
		kind, _ = kinds.KindOf(id)
	}
	if kind == artifact.KindInvariant {
		return "", nil
	}
	read := s.readTargetTree(ctx)
	if read.err != nil {
		return "", read.err
	}
	written := artifact.Artifact{ID: id, Kind: kind, Status: artifact.StatusActive, Parent: strings.TrimSpace(write.Parent)}
	landed := ""
	if node, found := read.tree.Find(id); found && write.Action == artifact.WriteRevise {
		written.Kind, written.Path = artifact.Kind(node.Kind), node.Path
		if written.Parent == "" {
			written.Parent = node.Parent
		}
		if strings.TrimSpace(write.Section) != "" {
			var err error
			if _, landed, err = s.landedText(ctx, read.commit, node.Path); err != nil {
				return "", err
			}
		}
	} else {
		path, err := s.options.Documents.WritePath(write)
		if err != nil {
			return "", err
		}
		written.Path = path
	}
	text, err := s.writtenText(write, landed)
	if err != nil {
		return "", err
	}
	// The tree reads only the text below the header, and the harness has not
	// written the header yet, so an empty one stands in for it.
	tree, err := read.tree.WithDocument(s.options.Documents.Checkout(), artifact.ConfirmedDocument{Artifact: written, Content: "---\n---\n" + text})
	if err != nil {
		return "", err
	}
	var children []string
	var said strings.Builder
	above := ""
	for _, link := range tree.MissingLinks() {
		switch id {
		case link.Parent:
			children = append(children, documentNamed(tree, link.Child, link.ChildPath))
		case link.Child:
			above = fmt.Sprintf("Its parent, %s, does not link to it on the target branch", documentNamed(tree, link.Parent, link.ParentPath))
			if owner, owned := artifact.Owner(artifact.Kind(link.ParentKind)); owned {
				above += fmt.Sprintf("; the %s, who owns that document, will be asked for the line once this one lands", owner.Title())
			}
			above += ". The write is not refused for this. "
		}
	}
	if len(children) > 0 {
		fmt.Fprintf(&said, "It does not link to %d of its children: %s. The write is not refused for this; add a line for %s, saying what it covers, in this revision or your next one. ",
			len(children), strings.Join(children, "; "), either(len(children), "it", "each"))
	}
	said.WriteString(above)
	for _, unread := range read.tree.Unread {
		if unread.ID != id {
			fmt.Fprintf(&said, "The header of %s could not be read, so whether a link to or from it is missing could not be told. ", unread.Path)
		}
	}
	return said.String(), nil
}

// documentNamed is one document by title, id and path.
func documentNamed(tree doctree.Tree, id, path string) string {
	title := id
	if node, found := tree.Find(id); found && node.Title != "" {
		title = node.Title
	}
	return fmt.Sprintf("%s (%s, at %s)", title, id, path)
}

// owedChildLinks is the children this role owes a link to from one document:
// what the open child-linked follow-ups it owns name for that parent.
func (s *Session) owedChildLinks(parent string) ([]string, error) {
	kept, err := s.options.FollowUps.List()
	var children []string
	for _, standing := range kept {
		if standing.State != followup.StateOpen || standing.Check.Name != followup.CheckChildLinked ||
			standing.Owner != ownership.Mover(s.state.Role) || standing.Check.Arguments[followup.ArgParent] != parent {
			continue
		}
		if child := standing.Check.Arguments[followup.ArgChild]; !slices.Contains(children, child) {
			children = append(children, child)
		}
	}
	return children, err
}

// addsOnlyChildLinks is the children a write outside the open epics adds links
// to, where that is all it does and each is owed (owedChildLinks), and empty
// otherwise. why is what the refusal then says to the role, where the document
// has such follow-ups: what the revision does besides, or what could not be
// read. A document with none is judged as every write is, and why is empty.
func (s *Session) addsOnlyChildLinks(ctx context.Context, write artifact.Write) (children []string, why string) {
	if s.options.DocumentTree == nil || s.options.FollowUps == nil || write.Action != artifact.WriteRevise {
		return nil, ""
	}
	id := strings.TrimSpace(write.ID)
	owed, err := s.owedChildLinks(id)
	if err != nil {
		s.notice("not every follow-up could be read, so a link %s is owed may have been missed: %v", id, err)
	}
	if len(owed) == 0 {
		return nil, ""
	}
	added, err := s.addedChildLinks(ctx, write, owed)
	if err == nil {
		return added, ""
	}
	return nil, fmt.Sprintf("%s has open follow-ups for links missing to its children %s. A revision that only adds lines, each holding a link to one of them, is let through without naming an epic. This one is not, because %s.", id, strings.Join(owed, ", "), singleLine(err.Error(), maxTrackerFailureBytes))
}

// addedChildLinks compares a revision line by line with the document's copy on
// the target branch and returns the owed children its added lines link to, or
// an error saying what else it does. The "Part of" line, like the header, is
// the harness's to write, so it is left out; the header fields a role does set
// have to stay as they are.
func (s *Session) addedChildLinks(ctx context.Context, write artifact.Write, owed []string) ([]string, error) {
	read := s.readTargetTree(ctx)
	if read.err != nil {
		return nil, fmt.Errorf("the document tree on the target branch could not be read: %w", read.err)
	}
	node, found := read.tree.Find(strings.TrimSpace(write.ID))
	if !found {
		return nil, errors.New("the target branch holds no copy of it to compare with")
	}
	recorded, landed, err := s.landedText(ctx, read.commit, node.Path)
	if err != nil {
		return nil, fmt.Errorf("its copy on the target branch could not be read: %w", err)
	}
	if field := changedHeader(write, recorded); field != "" {
		return nil, fmt.Errorf("it also sets %s", field)
	}
	text, err := s.writtenText(write, landed)
	if err != nil {
		return nil, err
	}
	added, missing, kept := addedLines(comparedLines(landed), comparedLines(text))
	if !kept {
		return nil, fmt.Errorf("it changes, moves or removes a line of the copy on the target branch: %q", missing)
	}
	root := s.options.Documents.Checkout()
	paths := map[string]string{}
	for _, child := range owed {
		if node, found := read.tree.Find(child); found {
			paths[node.Path] = child
		}
	}
	// A line inside a code block holds no link though it reads as one alone, so
	// the whole text has to link to the child as well.
	inText := doclink.LinkTargets(root, node.Path, text)
	var children []string
	for _, line := range added {
		if strings.TrimSpace(line) == "" {
			continue
		}
		links := false
		for _, target := range doclink.LinkTargets(root, node.Path, line) {
			child, isOwed := paths[target]
			if !isOwed || !slices.Contains(inText, target) {
				continue
			}
			links = true
			if !slices.Contains(children, child) {
				children = append(children, child)
			}
		}
		if !links {
			return nil, fmt.Errorf("it adds a line that links to none of them: %q", line)
		}
	}
	if len(children) == 0 {
		return nil, errors.New("it adds no link to any of them")
	}
	return children, nil
}

// changedHeader names the first header field a write sets to something other
// than what the recorded document has, and is empty where it changes none. A
// claim about the document's agreed passages is always a change, and so is an
// open edit settled beside the text. The outcomes of passages the text changes
// are not: an added line that is an agreed passage has to have one.
func changedHeader(write artifact.Write, recorded artifact.Artifact) string {
	title, parent := strings.TrimSpace(write.Title), strings.TrimSpace(write.Parent)
	switch {
	case title != "" && title != recorded.Title:
		return "its title"
	case parent != "" && parent != recorded.Parent:
		return "its parent"
	case write.Built != "" && write.Built != recorded.Built:
		return "how much of it is built"
	case write.Supports != nil && !slices.Equal(trimmedItems(write.Supports), recorded.Supports):
		return "what it supports"
	case write.Covers != nil && !slices.Equal(trimmedItems(*write.Covers), recorded.Covers):
		return "the code it covers"
	case len(write.Passages) > 0:
		return "its agreed passages"
	case len(write.Settle) > 0:
		return "what became of its open edits"
	}
	return ""
}

// comparedLines is a document's text as lines, without the "Part of" line the
// harness writes under the title.
func comparedLines(text string) []string {
	return strings.Split(strings.TrimSpace(artifact.PlacePartOf(strings.TrimSpace(text), nil)), "\n")
}

// addedLines is the lines after holds beyond before's, where it holds every
// line of before in order (kept); otherwise missing is the first it does not.
func addedLines(before, after []string) (added []string, missing string, kept bool) {
	next := 0
	for _, line := range after {
		if next < len(before) && line == before[next] {
			next++
			continue
		}
		added = append(added, line)
	}
	if next < len(before) {
		return nil, before[next], false
	}
	return added, "", true
}

// childLinksNotice tells the role its revision was let through epic mode for
// the links it adds.
func childLinksNotice(pending PendingWrite) string {
	if len(pending.ForChildLinks) == 0 {
		return ""
	}
	return fmt.Sprintf("Document %s names no open epic and is let through while only the named epics' work may start, because all it does is add %s to %s, which an open follow-up of yours asks for; its reviewer is told so.\n",
		pending.ID, either(len(pending.ForChildLinks), "a link", "links"), strings.Join(pending.ForChildLinks, ", "))
}
