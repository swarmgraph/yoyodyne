package readmodel

// What a passage connects to, for the graph on the page for one document
// (docs/designs/document-tree-as-the-specification.md, section 7). Every link
// is read from a record: the parent and the supports lines in the documents'
// headers, the code those headers say each document covers, the
// contradictions the document checks recorded, a goal's own Supports line, and
// the links in the documents' text. Each is said in one of six words. A link
// in the text says that one thing points at another and not how, so its word is
// worked out from the two documents' kinds and the link is marked suggested,
// unless a header says it too.
//
// Links are between passages where the record names a passage and between whole
// documents where it names only the document, and a passage is part of its
// document, so moving from one to the other reaches both.

import (
	"context"
	"errors"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
)

// The words a link is said in, from the first thing to the second.
const (
	LinkSupports    = "supports"
	LinkPartOf      = "is part of"
	LinkConstrains  = "constrains"
	LinkImplements  = "implements"
	LinkCheckedBy   = "is checked by"
	LinkContradicts = "contradicts"
)

// LinkNode is one thing a link joins: a passage, a whole document, or code a
// document covers. Name is what a person reads. Key is what the page asks for
// it by and is never shown.
type LinkNode struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Address is the page it is read on, empty for code, which has none.
	Address string `json:"address,omitempty"`
}

// PassageLink is one link: From, what it says, To. Suggested marks one whose
// word no record states, and Why says what the link was read from.
type PassageLink struct {
	From      LinkNode `json:"from"`
	Says      string   `json:"says"`
	To        LinkNode `json:"to"`
	Suggested bool     `json:"suggested,omitempty"`
	Why       string   `json:"why"`
	// rank orders the links of one thing: contradictions, then what a record
	// states, then what is suggested, then a passage's place in its document.
	rank int
}

// PassageLinks is one thing and every link to or from it, at Commit. Unread is
// how many documents' text could not be read, whose links are missing.
type PassageLinks struct {
	Commit string        `json:"commit"`
	Centre LinkNode      `json:"centre"`
	Links  []PassageLink `json:"links"`
	Unread int           `json:"unread"`
}

// ErrNoSuchLinkNode is a key that names nothing the reading holds.
var ErrNoSuchLinkNode = errors.New("nothing the documents reading holds is recorded under that name")

// keptGraph is a reading's graph, built once.
type keptGraph struct {
	once  sync.Once
	graph *documentGraph
}

// documentGraph is every link of a reading, by the key of each end.
type documentGraph struct {
	nodes  map[string]LinkNode
	at     map[string][]PassageLink
	seen   map[string]bool
	unread int
	// agreed is the agreed passages, a header's marks included; dependents the
	// agreed passages that depend on each passage; and wholeNamedBy the other
	// documents that name each document rather than a passage of it
	// (passageimpact.go).
	agreed       map[string]bool
	dependents   map[string][]passageDependent
	wholeNamedBy map[string]map[string]bool
}

func documentKey(id string) string         { return "document:" + id }
func passageKey(id, address string) string { return "passage:" + id + "#" + address }
func codeKey(entry string) string          { return "code:" + entry }

// passageAddress is where a passage is read: its document's page, opened at it.
func passageAddress(line TreeDocument, address string) string {
	return line.Address + "#" + (&url.URL{Fragment: address}).EscapedFragment()
}

// ReadPassageLinks is what the thing key names connects to. The graph is built
// from the texts the reading kept, and read reads one it did not keep, at the
// reading's commit.
func ReadPassageLinks(ctx context.Context, reading DesignDocuments, key string, read func(ctx context.Context, commit, path string) ([]byte, error)) (PassageLinks, error) {
	graph := graphOf(ctx, reading, read)
	centre, found := graph.nodes[key]
	if !found {
		return PassageLinks{}, ErrNoSuchLinkNode
	}
	links := append([]PassageLink{}, graph.at[key]...)
	if len(links) == 0 {
		// A passage nothing else links to is still part of its document.
		if id, _, isPassage := strings.Cut(strings.TrimPrefix(key, "passage:"), "#"); isPassage && strings.HasPrefix(key, "passage:") {
			links = append(links, partOfDocument(centre, graph.nodes[documentKey(id)]))
		}
	}
	sort.SliceStable(links, func(i, j int) bool {
		if links[i].rank != links[j].rank {
			return links[i].rank < links[j].rank
		}
		// What the thing itself points at comes before what points at it.
		return links[i].From.Key == key && links[j].From.Key != key
	})
	return PassageLinks{Commit: reading.Commit, Centre: centre, Links: links, Unread: graph.unread}, nil
}

// graphOf is the reading's graph, built the first time it is asked for.
func graphOf(ctx context.Context, reading DesignDocuments, read func(ctx context.Context, commit, path string) ([]byte, error)) *documentGraph {
	kept := reading.graph
	if kept == nil {
		kept = &keptGraph{}
	}
	// The graph outlives the request that builds it, so that request being
	// dropped must not leave it short of documents.
	kept.once.Do(func() { kept.graph = buildGraph(context.WithoutCancel(ctx), reading, read) })
	return kept.graph
}

// shortTitle is how the graph names a document, whose boxes are narrow: its
// title up to the first colon, where many titles go on to explain
// themselves, and its kind, which tells a part from the design of the same
// name.
func shortTitle(line TreeDocument) string {
	title, _, _ := strings.Cut(titleOf(line), ": ")
	return title + " (" + line.Kind + ")"
}

// passageName is how a passage is named in words: its document, the heading it
// sits under and its first words.
func passageName(line TreeDocument, passage artifact.PassageReading) string {
	under := ""
	if passage.Heading != "" {
		under = ", under “" + passage.Heading + "”"
	}
	return shortTitle(line) + under + ": “" + openingWords(passage.Words) + "”"
}

func partOfDocument(passage, document LinkNode) PassageLink {
	return PassageLink{From: passage, Says: LinkPartOf, To: document, Why: "The passage is in that document's text.", rank: 3}
}

// add records a link once at both its ends. A link from a thing to itself is
// left out.
func (g *documentGraph) add(from, says, to string, suggested bool, why string) {
	id := from + "\n" + says + "\n" + to
	if from == to || g.seen[id] {
		return
	}
	g.seen[id] = true
	link := PassageLink{From: g.nodes[from], Says: says, To: g.nodes[to], Suggested: suggested, Why: why, rank: 1}
	if says == LinkContradicts {
		link.rank = 0
	} else if suggested {
		link.rank = 2
	}
	g.at[from] = append(g.at[from], link)
	g.at[to] = append(g.at[to], link)
}

// graphDocument is one document as the graph reads it.
type graphDocument struct {
	line     TreeDocument
	body     string
	passages []artifact.PassageReading
}

func buildGraph(ctx context.Context, reading DesignDocuments, read func(ctx context.Context, commit, path string) ([]byte, error)) *documentGraph {
	g := &documentGraph{nodes: map[string]LinkNode{}, at: map[string][]PassageLink{}, seen: map[string]bool{},
		agreed: map[string]bool{}, dependents: map[string][]passageDependent{}, wholeNamedBy: map[string]map[string]bool{}}
	byID, byPath := map[string]*graphDocument{}, map[string]*graphDocument{}
	documents := make([]*graphDocument, 0, len(reading.Tree))
	for _, line := range reading.Tree {
		document := &graphDocument{line: line}
		body, kept := reading.texts[line.ID]
		marked := line.marked
		if !kept {
			content, err := read(ctx, reading.Commit, line.Path)
			if err != nil {
				g.unread++
			} else if body, err = artifact.DocumentBody(content); err != nil {
				body = string(content)
			}
			marked = markedPassages(content)
		}
		document.body = body
		document.passages = artifact.ReadPassages(artifact.Kind(line.Kind), body)
		title := shortTitle(line)
		g.nodes[documentKey(line.ID)] = LinkNode{Key: documentKey(line.ID), Name: title + ", the whole document", Address: line.Address}
		for _, passage := range document.passages {
			key := passageKey(line.ID, passage.Address)
			g.nodes[key] = LinkNode{Key: key, Name: passageName(line, passage), Address: passageAddress(line, passage.Address)}
			g.agreed[key] = passage.Agreed || slices.Contains(marked, passage.Address)
		}
		documents = append(documents, document)
		byID[line.ID], byPath[line.Path] = document, document
	}
	for _, document := range documents {
		g.addHeader(document, byID)
	}
	for _, listed := range reading.Documents {
		for _, found := range listed.Contradictions {
			lower, upper := byID[found.Lower], byID[found.Upper]
			if lower == nil || upper == nil {
				continue
			}
			g.add(quotedIn(lower, found.LowerPassage), LinkContradicts, quotedIn(upper, found.UpperPassage), false,
				"A check of the documents recorded that “"+quoteAround(found.LowerPassage, 0)+"” contradicts “"+quoteAround(found.UpperPassage, 0)+"”. They were compared because "+found.Related.Says(shortTitle(lower.line), shortTitle(upper.line))+".")
		}
	}
	for _, document := range documents {
		g.addText(document, byID, byPath)
	}
	// Each passage a link names is also shown on its document, so moving to the
	// document and back reaches it.
	for _, document := range documents {
		whole := documentKey(document.line.ID)
		for _, passage := range document.passages {
			key := passageKey(document.line.ID, passage.Address)
			if len(g.at[key]) > 0 {
				link := partOfDocument(g.nodes[key], g.nodes[whole])
				g.at[key], g.at[whole] = append(g.at[key], link), append(g.at[whole], link)
			}
		}
	}
	return g
}

// testNamed matches a path one of whose parts, split at the marks file names
// use, is test, tests, spec or specs, in whatever language the project is.
var testNamed = regexp.MustCompile(`(?i)(^|[/._-])(tests?|specs?)([/._-]|$)`)

// addHeader adds what a document's header states: its parent, what it
// supports, and the code it covers. Code a document covers carries it out,
// except a file named as a test, which is suggested as what checks it.
func (g *documentGraph) addHeader(document *graphDocument, byID map[string]*graphDocument) {
	key, title := documentKey(document.line.ID), shortTitle(document.line)
	if parent := byID[document.line.Parent]; parent != nil {
		g.add(key, LinkPartOf, documentKey(parent.line.ID), false, title+" records "+shortTitle(parent.line)+" as its parent in the document tree.")
	}
	for _, id := range document.line.Supports {
		if upstream := byID[id]; upstream != nil {
			g.add(key, LinkSupports, documentKey(id), false, title+" says in its header that it supports "+shortTitle(upstream.line)+".")
			g.nameWhole(documentKey(id), key)
		}
	}
	for _, entry := range document.line.Covers {
		code := codeKey(entry)
		g.nodes[code] = LinkNode{Key: code, Name: "The code in " + entry}
		if testNamed.MatchString(entry) {
			g.nodes[code] = LinkNode{Key: code, Name: "The test in " + entry}
			g.add(key, LinkCheckedBy, code, true, title+" says in its header that it covers this file, whose name says it is a test.")
			continue
		}
		g.add(code, LinkImplements, key, false, title+" says in its header that it covers this code.")
	}
}

// supportsLine is the line under a goal naming the goal above it that it
// serves.
var supportsLine = regexp.MustCompile(`\bSupports: (.+?)\.?$`)

// addText adds what a document's text links to: from each passage, and from
// the document as a whole for a link outside every passage, as in a table.
func (g *documentGraph) addText(document *graphDocument, byID, byPath map[string]*graphDocument) {
	inPassages := map[doclink.Link]int{}
	for _, passage := range document.passages {
		key := passageKey(document.line.ID, passage.Address)
		if named := supportsLine.FindStringSubmatch(passage.Words); named != nil && document.line.Kind == string(artifact.KindGoals) {
			for _, id := range document.line.Supports {
				if goal := goalNamed(byID[id], named[1]); goal != "" {
					g.add(key, LinkSupports, goal, false, "The goal's own Supports line names it.")
					g.depend(goal, key, dependsBySupport)
				}
			}
		}
		for _, link := range doclink.RelativeLinks(document.line.Path, passage.Source) {
			inPassages[link]++
			g.addLink(document, key, passage.Agreed, link, byPath)
		}
	}
	for _, link := range doclink.RelativeLinks(document.line.Path, document.body) {
		if inPassages[link] > 0 {
			inPassages[link]--
			continue
		}
		g.addLink(document, documentKey(document.line.ID), false, link, byPath)
	}
}

// addLink adds one link in a document's text, from the passage or document
// source names. A link to a file that is no document in the tree is left out,
// as the page shows it with nowhere to go.
func (g *documentGraph) addLink(document *graphDocument, source string, agreed bool, link doclink.Link, byPath map[string]*graphDocument) {
	target := byPath[link.Path]
	if target == nil {
		return
	}
	to, toAgreed := documentKey(target.line.ID), false
	anchor := strings.ToLower(link.Fragment)
	// The link is drawn once, to the first passage directly under the heading,
	// and every passage in the heading's section counts it as depending on it.
	section := []string{}
	for _, passage := range target.passages {
		key := passageKey(target.line.ID, passage.Address)
		directly := path.Dir(passage.Address) == anchor
		if directly && len(section) == 0 {
			to, toAgreed = key, passage.Agreed
		}
		if directly || slices.Contains(passage.Under, anchor) {
			section = append(section, key)
		}
	}
	// A passage's link to a section it is in says nothing of what depends on it.
	if !slices.Contains(section, source) {
		for _, key := range section {
			g.depend(key, source, dependsByLink)
		}
	}
	if len(section) == 0 {
		g.nameWhole(documentKey(target.line.ID), documentKey(document.line.ID))
	}
	if target != document && target.line.Parent == document.line.ID {
		for _, passage := range target.passages {
			g.depend(source, passageKey(target.line.ID, passage.Address), dependsByPlace)
		}
	}
	here, there := shortTitle(document.line), shortTitle(target.line)
	switch {
	case document == target:
	case document.line.Parent == target.line.ID:
		g.add(source, LinkPartOf, to, false, here+" records "+there+" as its parent, and its text links there.")
		return
	case target.line.Parent == document.line.ID:
		g.add(to, LinkPartOf, source, false, there+" records "+here+" as its parent, and this passage links to it.")
		return
	case slices.Contains(document.line.Supports, target.line.ID):
		g.add(source, LinkSupports, to, false, here+" says in its header that it supports "+there+", and its text links there.")
		return
	}
	why := here + " links to " + there + " in its text. Nothing recorded says how the two are related, so the word is suggested from what kind of document each is."
	if document == target {
		why = "One place in " + here + " links to another. Nothing recorded says how the two are related, so the word is suggested."
	}
	says, forward := suggestedWord(document.line.Kind, agreed, target.line.Kind, toAgreed)
	if forward {
		g.add(source, says, to, true, why)
	} else {
		g.add(to, says, source, true, why)
	}
}

// suggestedWord is the word for a link one document's text makes to another,
// from the kind of each, and whether it reads from the first to the second.
// What sets a rule constrains what points at it or is pointed at; what serves a
// goal supports it; a part carries out the design it is tied to; and anything
// else supports what it links to.
func suggestedWord(from string, fromAgreed bool, to string, toAgreed bool) (says string, forward bool) {
	rules := func(kind string, agreed bool) bool {
		switch artifact.Kind(kind) {
		case artifact.KindNonGoals, artifact.KindRules, artifact.KindDecision:
			return true
		case artifact.KindPart, artifact.KindDesign:
			return agreed
		}
		return false
	}
	goals := func(kind string) bool {
		return kind == string(artifact.KindGoals) || kind == string(artifact.KindBrief)
	}
	part, design := string(artifact.KindPart), string(artifact.KindDesign)
	switch {
	case rules(to, toAgreed):
		return LinkConstrains, false
	case rules(from, fromAgreed):
		return LinkConstrains, true
	case goals(to):
		return LinkSupports, true
	case goals(from):
		return LinkSupports, false
	case from == part && to == design:
		return LinkImplements, true
	case from == design && to == part:
		return LinkImplements, false
	}
	return LinkSupports, true
}

// goalNamed is the passage of a document that states the goal words name, as
// a goal's Supports line quotes it, or empty where none does.
func goalNamed(document *graphDocument, words string) string {
	if document == nil {
		return ""
	}
	wanted := plainWords(words)
	for _, passage := range document.passages {
		if strings.HasPrefix(plainWords(passage.Words), wanted) {
			return passageKey(document.line.ID, passage.Address)
		}
	}
	return ""
}

// shortestQuoted is the fewest bytes of a passage taken as part of a longer
// quotation, so a passage of a word or two is not found in any that holds it.
const shortestQuoted = 24

// quotedIn is the passage of a document a recorded quotation comes from, or
// the whole document where its text no longer holds the words.
func quotedIn(document *graphDocument, quoted string) string {
	if passage, found := passageQuoted(document.passages, quoted); found {
		return passageKey(document.line.ID, passage.Address)
	}
	return documentKey(document.line.ID)
}

// passageQuoted is the first of passages a recorded quotation comes from, and
// false where none holds the words any more.
func passageQuoted(passages []artifact.PassageReading, quoted string) (artifact.PassageReading, bool) {
	wanted := plainWords(quoted)
	for _, passage := range passages {
		if held := plainWords(passage.Words); wanted != "" && (strings.Contains(held, wanted) || len(held) >= shortestQuoted && strings.Contains(wanted, held)) {
			return passage, true
		}
	}
	return artifact.PassageReading{}, false
}

// plainWords is text for comparing: lower case, with Markdown's marks and
// quotation marks left out and each run of spaces one space.
func plainWords(text string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("*", "", "`", "", "“", "", "”", "", "\"", "", "’", "'").Replace(strings.ToLower(text))), " ")
}

// openingWords is the first eight words of a passage, whose words have one
// space between them, as the page names it.
func openingWords(text string) string {
	words := strings.SplitN(text, " ", 9)
	if len(words) == 9 {
		words[8] = ""
		return strings.TrimSpace(strings.Join(words, " ")) + "…"
	}
	return text
}
