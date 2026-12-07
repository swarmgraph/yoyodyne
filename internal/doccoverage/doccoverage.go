// Package doccoverage answers which documents describe which code, from the
// documents' own headers and the target branch's history alone, with no
// provider call: which documents cover a file, which code no part description
// covers, and which documents are behind the code they cover. It is the map
// the design for design document upkeep (docs/designs/design-document-upkeep.md,
// sections 1, 2 and 9) describes.
//
// Nothing here is stored. Every answer is worked out afresh from the headers
// and Git each time it is asked, so a restart loses nothing and two readers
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
	// Covers is the repository paths the document describes, each a file or a
	// folder. Empty is a document that describes no code.
	Covers []string `json:"covers,omitempty"`
	// CheckedAt is the commit the document was last checked against, empty
	// where no check was ever recorded for it.
	CheckedAt string `json:"checked_at,omitempty"`
	// Built is how much of what the document describes is built, as its
	// header says: proposed, partly built or built. It is empty for one whose
	// header does not say, and for a kind that does not carry it.
	Built string `json:"built,omitempty"`
	// Parent is the id of the document this one sits under, empty for one not
	// placed in the tree yet.
	Parent string `json:"parent,omitempty"`
	// Revised is when the document's last recorded revision was made, the zero
	// time for one that records none, such as an invariant. A check or a
	// finding older than it was about text the document no longer holds.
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
	return d.Built == "" && artifact.CarriesBuilt(artifact.Kind(d.Kind))
}

// BuiltLabel is what a list shows first for the document: its built value,
// "built not stated" where its header should say and does not, or empty for a
// kind that does not carry one.
func (d Document) BuiltLabel() string {
	if d.BuiltMissing() {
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
			Revised:   revised,
			Answers:   answers,
		})
	}
	for _, recorded := range invariants.Active {
		documents = append(documents, Document{
			ID:     recorded.ID,
			Title:  recorded.Title,
			Kind:   KindInvariant,
			Path:   recorded.Path,
			Covers: cleaned(recorded.Scope),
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

// nearest is how closely a document covers file: the length of the longest of
// its entries that holds the file, or -1 when none does.
func nearest(document Document, file string) int {
	best := -1
	for _, entry := range document.Covers {
		if within(file, entry) && len(entry) > best {
			best = len(entry)
		}
	}
	return best
}

// Covering returns every document that covers file, nearest first: a document
// naming the file itself before one naming its folder, and that before one
// naming a folder above it. Documents equally near are in id order.
func Covering(documents []Document, file string) []Document {
	file = path.Clean(strings.TrimSpace(file))
	type match struct {
		document Document
		depth    int
	}
	var matches []match
	for _, document := range documents {
		if depth := nearest(document, file); depth >= 0 {
			matches = append(matches, match{document: document, depth: depth})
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
		covering = append(covering, each.document)
	}
	return covering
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
			if nearest(part, file) >= 0 {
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
// every other document, each nearest the paths first and then in id order. A path may be a
// file or a folder. A document covers a folder it names, one inside it, or one
// holding it, so an item that names a whole folder is handed what describes
// the code inside it. Invariants are left out: every run is handed those
// already, whatever it touches.
//
// The nearness of a document is the longest of its entries that holds one of
// the paths, or of the paths that holds one of its entries; a longer entry is
// a narrower one, describing that code more closely.
func ForPaths(documents []Document, paths []string) []Document {
	type match struct {
		document Document
		depth    int
	}
	var matches []match
	for _, document := range documents {
		if document.Kind == KindInvariant {
			continue
		}
		best := -1
		for _, entry := range document.Covers {
			for _, touched := range paths {
				touched = path.Clean(strings.TrimSpace(touched))
				if touched == "" || touched == "." {
					continue
				}
				switch {
				case within(touched, entry) && len(entry) > best:
					best = len(entry)
				case within(entry, touched) && len(touched) > best:
					best = len(touched)
				}
			}
		}
		if best >= 0 {
			matches = append(matches, match{document: document, depth: best})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		orderI, orderJ := handOrder(matches[i].document.Kind), handOrder(matches[j].document.Kind)
		if orderI != orderJ {
			return orderI < orderJ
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
