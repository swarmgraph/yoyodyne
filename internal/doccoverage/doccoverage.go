// Package doccoverage answers which documents describe which code, from the
// documents' own headers, the target branch's history, and the checks,
// readings and building work a caller hands it, with no provider call: which documents cover a file, which code no part description
// covers, and which documents are behind the code they cover. It is the map
// the design for design document upkeep (docs/designs/design-document-upkeep.md,
// sections 1, 2 and 9) describes.
//
// Nothing here is stored. Every answer is worked out afresh from those
// each time it is asked, so a restart loses nothing and two readers
// cannot disagree about what one of them remembered.
package doccoverage

import (
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// KindInvariant is the kind a document read from the invariants directory is
// listed under. An invariant keeps its own header scheme and names the paths it
// constrains as its scope, which the map reads as what it covers.
const KindInvariant = string(artifact.KindInvariant)

// kindPart is the kind of a part description: a short account of how one part
// of the product works now. Only part descriptions count when the map says
// which code nothing covers, because a design covering a whole folder says how
// a feature was meant to be built rather than how its part works today.
const kindPart = string(artifact.KindPart)

// kindGuide is the kind of a guide: a document written for a person using or
// running the product, naming the code it covers. A guide is listed, checked
// after a landing and handed to runs like any document that covers code, after
// the part descriptions and before the designs.
const kindGuide = string(artifact.KindGuide)

// handOrder is where a document of a kind comes in what a run or a reviewer is
// handed: part descriptions, then guides, then every other document
// (docs/designs/documents-pass.md, decision 1).
func handOrder(kind string) int {
	switch kind {
	case kindPart:
		return 0
	case kindGuide:
		return 1
	default:
		return 2
	}
}

// Document is one document that may describe code, as its header states it.
type Document struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	// Covers is the repository paths the document describes, each a file, a
	// folder, or a pattern naming files directly in one folder
	// (artifact.CoverSpecificity). Empty is a document that describes no code.
	Covers []string `json:"covers,omitempty"`
	// CheckedAt is the commit the document was last checked against, empty
	// where no check was ever recorded for it.
	CheckedAt string `json:"checked_at,omitempty"`
	// Built is how much of what the document describes is built: proposed,
	// partly built or built. It is worked out where Mark is set (WorkOutMarks),
	// and otherwise as the header says. It is empty for one nothing says it of,
	// and for a kind that does not carry it.
	Built string `json:"built,omitempty"`
	// Mark is how Built was worked out, nil where it was not.
	Mark *Mark `json:"mark,omitempty"`
	// Parent is the id of the document this one sits under, empty for one not
	// placed in the tree yet.
	Parent string `json:"parent,omitempty"`
	// Supports is the ids of the documents the header says this one supports.
	Supports []string `json:"supports,omitempty"`
	// Revised is when the document's last recorded revision was made, an
	// invariant's included, and the zero time for one that records none. A
	// check or a finding older than it was about text the document no longer
	// holds.
	Revised time.Time `json:"revised,omitzero"`
	// Answers is the work item the document's latest revision names by the
	// first word of its reason (runstate.ReasonAnswers), empty where it names
	// none. It is what the repository keeps of what a document answers; the
	// "answers" of the write that made it are kept in the items' notes.
	Answers []string `json:"answers,omitempty"`
}

// DescribesCode reports a document that names code it covers.
func (d Document) DescribesCode() bool { return len(d.Covers) > 0 }

// BuiltMissing reports a document whose kind says whether it is built and
// whose header does not.
func (d Document) BuiltMissing() bool {
	header := d.Built
	if d.Mark != nil {
		header = d.Mark.Header
	}
	return header == "" && artifact.CarriesBuilt(artifact.Kind(d.Kind))
}

// BuiltLabel is what a list shows first for the document: its built value,
// "built not stated" where its header should say and does not, or empty for a
// kind that does not carry one.
func (d Document) BuiltLabel() string {
	if d.Built == "" && d.BuiltMissing() {
		return BuiltNotStated
	}
	return d.Built
}

// Documents lists the documents in force from the artifact set and the active
// invariants, in id order. A superseded or retired document is left out: it no
// longer says what the product intends, so nobody keeps it true. An invariant
// with no scope applies to the whole repository and names no particular code,
// so it is listed as covering none.
func Documents(set artifact.Set, invariants invariant.Set) []Document {
	documents := make([]Document, 0, len(set.Artifacts)+len(invariants.Active))
	for _, recorded := range set.InForce() {
		// The changed line of a short header, and of a long one the latest
		// revision that said something.
		var revised time.Time
		var answers []string
		if latest, ok := recorded.ChangedRevision(); ok {
			revised = latest.At
			if named := runstate.ReasonAnswers(latest.Reason); named != "" {
				answers = []string{named}
			}
		}
		documents = append(documents, Document{
			ID:        recorded.ID,
			Title:     recorded.Title,
			Kind:      string(recorded.Kind),
			Path:      recorded.Path,
			Covers:    cleaned(recorded.Covers),
			CheckedAt: recorded.CheckedAt,
			Built:     string(recorded.Built),
			Parent:    recorded.Parent,
			Supports:  recorded.Supports,
			Revised:   revised,
			Answers:   answers,
		})
	}
	for _, recorded := range invariants.Active {
		var revised time.Time
		if count := len(recorded.Revisions); count > 0 {
			revised = recorded.Revisions[count-1].At
		}
		documents = append(documents, Document{
			ID:      recorded.ID,
			Title:   recorded.Title,
			Kind:    KindInvariant,
			Path:    recorded.Path,
			Covers:  cleaned(recorded.Scope),
			Revised: revised,
		})
	}
	sort.SliceStable(documents, func(i, j int) bool { return documents[i].ID < documents[j].ID })
	return documents
}

func cleaned(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	out := make([]string, 0, len(paths))
	for _, entry := range paths {
		if trimmed := strings.TrimSpace(entry); trimmed != "" {
			out = append(out, path.Clean(trimmed))
		}
	}
	return out
}

// within reports whether file is the path entry names or lies in the folder
// it names.
func within(file, entry string) bool {
	return file == entry || strings.HasPrefix(file, entry+"/")
}

// specificity is how specifically a document covers file: the highest
// artifact.CoverSpecificity of its entries, or -1 when none matches. A file
// entry beats a pattern, a pattern beats a folder, and a deeper folder beats a
// shallower one (docs/designs/documents-pass.md, decision 14).
func specificity(document Document, file string) int {
	best := -1
	for _, entry := range document.Covers {
		if rank := artifact.CoverSpecificity(entry, file); rank > best {
			best = rank
		}
	}
	return best
}

// Covering returns every document that covers file, most specific first: a
// document naming the file itself before one whose pattern matches it, that
// before one naming its folder, and that before one naming a folder above it.
// Documents equally specific are in id order.
//
// Of the part descriptions, only those covering the file by the most specific
// entry any part description has for it are listed, because that is the part
// that covers it; two are listed only where they are equally specific, which
// the tree check refuses. Every other kind is listed whenever it covers the
// file.
func Covering(documents []Document, file string) []Document {
	file = path.Clean(strings.TrimSpace(file))
	type match struct {
		document Document
		depth    int
	}
	var matches []match
	partBest := -1
	for _, document := range documents {
		if depth := specificity(document, file); depth >= 0 {
			matches = append(matches, match{document: document, depth: depth})
			if document.Kind == kindPart && depth > partBest {
				partBest = depth
			}
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].depth != matches[j].depth {
			return matches[i].depth > matches[j].depth
		}
		return matches[i].document.ID < matches[j].document.ID
	})
	covering := make([]Document, 0, len(matches))
	for _, each := range matches {
		if each.document.Kind == kindPart && each.depth < partBest {
			continue
		}
		covering = append(covering, each.document)
	}
	return covering
}

// CoveringParts returns the part descriptions that cover file, by the rule on
// the most specific entry: usually one, none where no part description covers
// it, and more than one only where their entries are equally specific.
func CoveringParts(documents []Document, file string) []Document {
	var parts []Document
	for _, document := range Covering(documents, file) {
		if document.Kind == kindPart {
			parts = append(parts, document)
		}
	}
	return parts
}

// Uncovered returns the code files no part description covers, in the order
// given. The code is every file given that lies in one of codeFolders, the
// project's product.code_folders, or every file where it names none; and in
// either case outside the document homes, where the documents themselves are
// filed.
func Uncovered(documents []Document, files, codeFolders, documentHomes []string) []string {
	var parts []Document
	for _, document := range documents {
		if document.Kind == kindPart {
			parts = append(parts, document)
		}
	}
	var uncovered []string
	for _, file := range files {
		if inAny(file, documentHomes) || (len(codeFolders) > 0 && !inAny(file, codeFolders)) {
			continue
		}
		covered := false
		for _, part := range parts {
			if specificity(part, file) >= 0 {
				covered = true
				break
			}
		}
		if !covered {
			uncovered = append(uncovered, file)
		}
	}
	return uncovered
}

func inAny(file string, folders []string) bool {
	for _, folder := range folders {
		folder = path.Clean(strings.TrimSpace(folder))
		if folder == "" || folder == "." {
			continue
		}
		if within(file, folder) {
			return true
		}
	}
	return false
}

// ForPaths returns the documents that cover any of paths, in the order a run
// or a reviewer is handed them: part descriptions first, then guides, then
// every other document, each most specific to the paths first and then in id
// order. A path may be a file or a folder. A document covers a path one of its
// entries holds, or a folder holding one of its entries, so an item that names
// a whole folder is handed what describes the code inside it. Invariants are
// left out: every run is handed those already, whatever it touches.
//
// For a path an entry holds, its specificity is artifact.CoverSpecificity. For
// a folder holding an entry, it is the folder's depth.
//
// Of the part descriptions that hold a path, the one holding it most
// specifically is handed, by the same rule Covering reads, and so is each one
// above it in the document tree that holds the path too, because a file is held
// to the rules of every part it sits under. One that holds the path less
// specifically and is not above it is left out. Those handed only for being
// above come after every closest one, so where there is no room for all of them
// a closest one is never the one left out for a part above. Which part a file
// belongs to is Covering's to say, and is the closest alone.
func ForPaths(documents []Document, paths []string) []Document {
	var touched []string
	for _, each := range paths {
		each = path.Clean(strings.TrimSpace(each))
		if each != "" && each != "." {
			touched = append(touched, each)
		}
	}
	partBest := make([]int, len(touched))
	for index, each := range touched {
		partBest[index] = -1
		for _, document := range documents {
			if document.Kind != kindPart {
				continue
			}
			if rank := specificity(document, each); rank > partBest[index] {
				partBest[index] = rank
			}
		}
	}
	type match struct {
		document Document
		depth    int
		above    bool
	}
	var matches []match
	above := partsAbove(documents, touched, partBest)
	for _, document := range documents {
		if document.Kind == KindInvariant {
			continue
		}
		best := -1
		for _, entry := range document.Covers {
			for index, each := range touched {
				if rank := artifact.CoverSpecificity(entry, each); rank >= 0 {
					if document.Kind == kindPart && rank < partBest[index] {
						continue
					}
					if rank > best {
						best = rank
					}
				} else if !artifact.CoverIsPattern(each) && artifact.CoverHolds(each, entry) {
					if depth := strings.Count(each, "/") + 1; depth > best {
						best = depth
					}
				}
			}
		}
		if best >= 0 {
			matches = append(matches, match{document: document, depth: best})
		} else if depth, ok := above[document.ID]; ok {
			matches = append(matches, match{document: document, depth: depth, above: true})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		orderI, orderJ := handOrder(matches[i].document.Kind), handOrder(matches[j].document.Kind)
		if orderI != orderJ {
			return orderI < orderJ
		}
		if matches[i].above != matches[j].above {
			return !matches[i].above
		}
		if matches[i].depth != matches[j].depth {
			return matches[i].depth > matches[j].depth
		}
		return matches[i].document.ID < matches[j].document.ID
	})
	covering := make([]Document, 0, len(matches))
	for _, each := range matches {
		covering = append(covering, each.document)
	}
	return covering
}

// partsAbove returns, by id, the part descriptions that hold one of touched and
// sit above, in the document tree, a part description ForPaths hands for that
// same path, each with how specifically it holds it. partBest is the highest
// specificity any part description has for each path.
func partsAbove(documents []Document, touched []string, partBest []int) map[string]int {
	byID := make(map[string]Document, len(documents))
	for _, document := range documents {
		byID[document.ID] = document
	}
	above := map[string]int{}
	for index, each := range touched {
		for _, document := range documents {
			if document.Kind != kindPart || !closestFor(document, each, partBest[index]) {
				continue
			}
			// Parents that run in a loop are the tree check's to report; here
			// the walk only has to end.
			seen := map[string]bool{document.ID: true}
			for id := document.Parent; id != "" && !seen[id]; id = byID[id].Parent {
				seen[id] = true
				if byID[id].Kind != kindPart {
					continue
				}
				if depth := specificity(byID[id], each); depth >= 0 {
					above[id] = max(above[id], depth)
				}
			}
		}
	}
	return above
}

// closestFor reports a part description that holds touched as specifically as
// best, the highest any has, or describes something inside it where it is a
// folder.
func closestFor(part Document, touched string, best int) bool {
	if best >= 0 && specificity(part, touched) == best {
		return true
	}
	if artifact.CoverIsPattern(touched) {
		return false
	}
	for _, entry := range part.Covers {
		if artifact.CoverSpecificity(entry, touched) < 0 && artifact.CoverHolds(touched, entry) {
			return true
		}
	}
	return false
}

// namedPath is a run of characters a repository path is written in. Only a run
// holding a slash is read as a path, so the ordinary words of an item's prose
// are never taken for files at the repository's top.
var namedPath = regexp.MustCompile(`[A-Za-z0-9._/-]+`)

// NamedPaths returns the code an item touches before it has a change: every
// path written in texts that exists, as exists says, and the code covered by
// each document the texts name, by its path or, for an id of more than one
// word, by its id. A document that answers an item is named in the item's
// notes, so what that document covers is code the item touches too. The paths
// are in the order first found, without repeats.
func NamedPaths(texts []string, documents []Document, exists func(string) bool) []string {
	joined := strings.Join(texts, "\n")
	var paths []string
	seen := map[string]bool{}
	add := func(candidate string) {
		if candidate == "" || candidate == "." || seen[candidate] {
			return
		}
		seen[candidate] = true
		paths = append(paths, candidate)
	}
	written := map[string]bool{}
	for _, token := range namedPath.FindAllString(joined, -1) {
		token = strings.TrimRight(strings.TrimPrefix(token, "./"), ".-")
		if !strings.Contains(token, "/") {
			continue
		}
		clean := path.Clean(strings.Trim(token, "/"))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			continue
		}
		written[clean] = true
		if exists(clean) {
			add(clean)
		}
	}
	for _, document := range documents {
		if document.Kind == KindInvariant || !document.DescribesCode() {
			continue
		}
		if !written[path.Clean(document.Path)] && !namesID(joined, document.ID) {
			continue
		}
		for _, entry := range document.Covers {
			add(entry)
		}
	}
	return paths
}

// namesID reports text naming a document by an id of more than one word, as a
// whole word: a one-word id is as likely to be the word as the document.
func namesID(text, id string) bool {
	if !strings.Contains(id, "-") {
		return false
	}
	for start := 0; ; {
		index := strings.Index(text[start:], id)
		if index < 0 {
			return false
		}
		index += start
		end := index + len(id)
		if (index == 0 || !idCharacter(text[index-1])) && (end == len(text) || !idCharacter(text[end])) {
			return true
		}
		start = index + 1
	}
}

func idCharacter(b byte) bool {
	return b == '-' || b == '_' || ('0' <= b && b <= '9') || ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}
