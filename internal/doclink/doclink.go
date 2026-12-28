// Package doclink is the links a repository's documentation makes to itself,
// resolved rather than believed.
//
// The artifact layer already reports a reference that names nothing: a
// `supports` entry pointing at an id no document answers to is a broken
// relationship, and it is reported beside the set rather than left to be read
// out of prose. That covers the links documents make in their frontmatter and
// nothing else. The links a reader actually follows are written in the prose —
// `[the product brief](../brief.md)`, `[design invariant
// 1](../../designs/v1-harness-design.md#design-invariants)` — and until now
// nothing resolved one.
//
// Nobody can. A relative path is checkable by eye only by holding the directory
// layout in your head, and a `#fragment` is worse: it names a heading in another
// file, through a slug nobody writes down, so a reviewer looking at a patch can
// see the link and cannot see the target. That is what the reviews of this
// repository kept saying — "the anchor slug could not be verified from the
// evidence available", "a grep for those two anchors across the repo would
// confirm it before merge" — and a check that a reviewer has to end by asking
// somebody else to run is attention spent on nothing.
//
// So both ends are resolved here. A relative target has to be a file that is
// there, and a fragment has to be a heading the target document carries. What is
// deliberately not resolved is anything outside the repository: an absolute URL
// is somebody else's to keep working, and reaching for one would make the check
// depend on the network.
//
// An absolute URL naming this repository's own forge home is not outside it. A
// document that writes `https://github.com/owner/repo#getting-started` names a
// heading in the README of this checkout, and that spelling is what a link has
// to use when it is read somewhere other than in a checkout:
// `.github/release-notes-preamble.md` is appended to every release's notes and
// rendered on the forge, where a relative path leads nowhere. It is the same
// argument the generated configuration below makes — published text this
// repository cannot correct afterwards — and until yoyodyne-ifd.315 nothing
// resolved it, so a README restructure could move that heading and break the
// call to action in every release already out with no check to say so. The home
// is derived from go.mod's module path, which is where this repository already
// says what it is called.
//
// Source files are read for the same fragments, because prose is not the only
// thing that cites a heading. `internal/config/scaffold.go` writes
// `docs/configuration.md#checks` into every `.yoyodyne/config.yaml` `yoyo init`
// has ever generated, and a workflow definition names an anchor in a comment.
// Those are the citations that cost most when they die — a generated
// configuration is on a disk this repository cannot rewrite — and they were the
// ones nothing here resolved, so a documentation split that moved a heading
// could pass every check and break them. yoyodyne-ifd.121 moved twenty-two
// README sections at once, which is the size of that exposure.
//
// A path a document writes in code formatting, `internal/doclink`, is a
// reference too, though no link syntax marks it. In the documents that say how
// the product is built now — the part descriptions, the guides, the README and
// docs/README.md — one that names nothing is reported the same as a broken
// link; codePathProblems says which spans count as paths.
package doclink

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

// MaxFileBytes bounds one document read. It is generous — this repository's
// longest document is well over a hundred kilobytes — and it is here so that a
// walk that meets something enormous reports it rather than reading it into
// memory.
const MaxFileBytes = 4 << 20

// Problem is one link that resolves to nothing.
type Problem struct {
	// Path is the repository-relative document the link is written in and Line
	// the physical line it is written on, because what somebody has to open is the
	// document making the link rather than the one that is missing.
	Path string `json:"path"`
	Line int    `json:"line"`
	// Target is the link as the document writes it, so what is reported can be
	// found by searching for it.
	Target string `json:"target"`
	Reason string `json:"reason"`
	// Missing is the repository-relative file or folder the link names that is
	// not in the repository, and empty for a link whose file is there and whose
	// fragment names no heading, or one that leaves the repository. See Gone.
	Missing string `json:"missing,omitempty"`
}

// Gone reports whether the link names a file or folder that is not in the
// repository, as opposed to a heading a file that is there does not carry.
//
// The difference decides who has to act on a link written in a document no
// developer's change may edit. A document written through a role's
// conversation has its links resolved before it is filed (CheckDocument), so a
// link of its that names a missing file was broken afterwards, by a change that
// moved or deleted the file it names. That change is the one to fail: it can
// put the file back, and otherwise it lands and leaves the link broken for
// whoever reads the document next, which is how a move once landed with two
// designs still linking to the old path.
func (p Problem) Gone() bool {
	return p.Missing != ""
}

func (p Problem) String() string {
	return fmt.Sprintf("%s:%d: %s", p.Path, p.Line, p.Reason)
}

// Check reports every link the repository's Markdown documents make to
// themselves that resolves to nothing, and every fragment its source files cite
// that names no heading. Problems are reported in the order the documents are
// walked and the order the links are written, and the source files after them,
// so two runs over one checkout report the same thing in the same order.
//
// A document that cannot be read fails the whole check rather than being
// reported as a document with no links: a walk that quietly skipped what it
// could not open would report a repository with fewer links instead of a named
// problem, which is the failure this exists to prevent arrived at from the other
// side. A source file is treated the other way and skipped when it cannot be
// read, because it is read opportunistically for something it may not contain
// at all, and failing the documentation check over a file nobody was documenting
// would be the check reaching past what it is for.
func Check(root string) ([]Problem, error) {
	documents, err := Documents(root)
	if err != nil {
		return nil, err
	}
	contents := make(map[string]string, len(documents))
	headings := make(map[string]map[string]bool, len(documents))
	for _, document := range documents {
		content, err := read(filepath.Join(root, filepath.FromSlash(document)))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", document, err)
		}
		contents[document] = content
		headings[document] = anchorsIn(content)
	}
	home := forgeHome(root)
	carried, err := carriedBy(root)
	if err != nil {
		return nil, err
	}
	var problems []Problem
	for _, document := range documents {
		// A file in the history folder is never edited, so a link in it that
		// has stopped resolving cannot be mended, and rightly points at what was
		// there when it was written (docs/designs/documents-pass.md, decision
		// 13). Its headings are still read above, for the links into it.
		if InHistory(document) {
			continue
		}
		problems = append(problems, problemsIn(root, home, document, contents[document], headings, carried)...)
	}
	sources, err := Sources(root)
	if err != nil {
		return nil, err
	}
	for _, source := range sources {
		content, err := read(filepath.Join(root, filepath.FromSlash(source)))
		if err != nil {
			continue
		}
		problems = append(problems, citationsIn(source, content, headings)...)
	}
	return problems, nil
}

// CheckDocument reports the links one document makes that would resolve to
// nothing once it is filed at document, before it is: what a role writes from
// its conversation is checked here when it is written, rather than by the run
// that lands it. The repository's documents supply the headings a fragment may
// name, with content standing in for whatever document holds now, and each
// problem's line is the line of content the link is written on.
func CheckDocument(root, document, content string) ([]Problem, error) {
	documents, err := Documents(root)
	if err != nil {
		return nil, err
	}
	headings := make(map[string]map[string]bool, len(documents)+1)
	for _, existing := range documents {
		if existing == document {
			continue
		}
		read, err := read(filepath.Join(root, filepath.FromSlash(existing)))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", existing, err)
		}
		headings[existing] = anchorsIn(read)
	}
	headings[document] = anchorsIn(content)
	carried, err := carriedBy(root)
	if err != nil {
		return nil, err
	}
	return problemsIn(root, forgeHome(root), document, content, headings, carried), nil
}

// skippedDirectories are the trees a documentation check has no business
// walking: the two databases a checkout carries, the fixtures tests write to be
// malformed on purpose, the release output, and the packages npm installs for
// the dashboard's browser tests, whose own documents link to files their
// publishers did not ship. Everything else under the root
// is documentation somebody will read, including the agent instructions and the
// personas, which link into the same documents the guides do.
//
// The stores are named because they are not in the checkout — they are written
// beside it and ignored — and a check that reads whatever a tool happened to
// leave in one is a check that fails on one machine and passes on the next.
var skippedDirectories = map[string]bool{".git": true, ".dolt": true, "testdata": true, "dist": true, "node_modules": true}

// Documents is every Markdown file under the root, repository-relative and in
// sorted order. It is exported because what was checked is part of what a check
// reports: a walk that found nothing and a repository with no documentation are
// the same result otherwise.
func Documents(root string) ([]string, error) {
	return walkFor(root, "documentation", func(name string) bool {
		return strings.EqualFold(filepath.Ext(name), ".md")
	})
}

// sourceExtensions are the kinds of file that are read for citations of this
// repository's documentation. It is an allow-list rather than "everything that
// is not Markdown" for two reasons: a binary read as text produces matches
// nobody wrote, and the tracker's JSON export carries the anchors of work items
// this repository must not rewrite, so reporting one would be a check nobody can
// clear. These four are the kinds that carry a citation here — Go source, the
// workflow and CI definitions, and the shell beside them. A repository that
// grows a fifth adds it here, which is the same moment internal/composition
// makes it write down what exercises the new class.
var sourceExtensions = map[string]bool{".go": true, ".yaml": true, ".yml": true, ".sh": true}

// Sources is every file under the root whose kind can carry a citation of this
// repository's documentation, repository-relative and in sorted order. It is
// exported beside Documents and for the same reason: what was read is part of
// what the check reports.
func Sources(root string) ([]string, error) {
	return walkFor(root, "citations", func(name string) bool {
		return sourceExtensions[strings.ToLower(filepath.Ext(name))]
	})
}

// walkFor is every file under the root the predicate accepts, skipping the trees
// nothing is checked in.
func walkFor(root, what string, wanted func(name string) bool) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if current != root && skippedDirectories[entry.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		if !wanted(entry.Name()) {
			return nil
		}
		relative, err := filepath.Rel(root, current)
		if err != nil {
			return err
		}
		found = append(found, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s for %s: %w", root, what, err)
	}
	sort.Strings(found)
	return found, nil
}

// linkPattern matches a Markdown inline link and captures its target: the text
// in brackets, which may itself contain one level of brackets and may wrap
// across lines of its paragraph, then the target in parentheses, which may
// not, optionally angle-bracketed and optionally followed by a quoted title. An image is matched too — the `!` is simply the character
// before the bracket — because a picture that is not there is as broken as a
// document that is not.
var linkPattern = regexp.MustCompile(`\[(?:[^\[\]]|\[[^\[\]]*\])*\]\(\s*(<[^>\n]*>|[^()\s]*)(?:\s+"[^"]*")?\s*\)`)

// codeSpanPattern matches a Markdown inline code span. A link inside one is an
// example of a link rather than a link, so the spans are removed before the
// pattern above is run and a document teaching the syntax is not reported for
// what it teaches. Links are read a paragraph at a time (linksIn), so a span may
// wrap onto the next line of its paragraph; what is left of an unbalanced
// backtick is prose, and prose is what the rest of the paragraph already is.
// Paths in code formatting are still read a line at a time (codePathProblems).
var codeSpanPattern = regexp.MustCompile("`[^`]*`")

// headingPattern matches an ATX Markdown heading and captures its text, which is
// what a fragment names through its slug.
var headingPattern = regexp.MustCompile(`^#{1,6}\s+(.*)$`)

// fencePattern matches the line that opens or closes a fenced code block.
var fencePattern = regexp.MustCompile("^(?:```|~~~)")

// schemePattern matches a target that names something outside the repository:
// an absolute URL, a `mailto:`, anything with a scheme. None of it is this
// check's to resolve.
var schemePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.\-]*:`)

// problemsIn reports the links one document makes that resolve to nothing.
func problemsIn(root, home, document, content string, headings map[string]map[string]bool, carried *carriedFiles) []Problem {
	return problemsWith(onDisk(root), home, document, content, headings, carried)
}

// lookup says whether a repository-relative path is there, and whether it is a
// folder: on the disk under a root for a checkout, or in a commit's tree for a
// document checked against one (CheckDocumentAtCommit).
type lookup func(named string) (present, folder bool)

// onDisk looks a path up on the disk under root, following a link as os.Stat
// does.
func onDisk(root string) lookup {
	return func(named string) (bool, bool) {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(named)))
		if err != nil {
			return false, false
		}
		return true, info.IsDir()
	}
}

// problemsWith reports the links one document makes that resolve to nothing,
// looking each linked path up with there.
func problemsWith(there lookup, home, document, content string, headings map[string]map[string]bool, carried *carriedFiles) []Problem {
	var problems []Problem
	directory := path.Dir(document)
	for _, link := range linksIn(content) {
		written := link.written
		if written == "" {
			continue
		}
		target := written
		if schemePattern.MatchString(written) || strings.HasPrefix(written, "//") {
			// A URL naming this repository is a link into this checkout however it
			// is spelled; anything else absolute is somebody else's to keep working.
			if target = repositoryTarget(home, written); target == "" {
				continue
			}
		}
		if reason, missing := resolve(there, document, directory, target, written, headings); reason != "" {
			problems = append(problems, Problem{Path: document, Line: link.line, Target: written, Reason: reason, Missing: missing})
		}
	}
	if checksCodePaths(document) {
		fenced := false
		for index, raw := range strings.Split(content, "\n") {
			if fencePattern.MatchString(strings.TrimSpace(raw)) {
				fenced = !fenced
				continue
			}
			if !fenced {
				problems = append(problems, codePathProblems(carried, document, index+1, raw, headings)...)
			}
		}
		// Links come first on a line, then its paths in code formatting.
		sort.SliceStable(problems, func(i, j int) bool { return problems[i].Line < problems[j].Line })
	}
	return problems
}

// writtenLink is one inline link a document makes: its address as written,
// with any angle brackets and surrounding space taken off, and the line the
// address starts on.
type writtenLink struct {
	line    int
	written string
}

// linksIn is every inline link a document's content makes, in the order they
// are written, read a paragraph at a time: the lines between two blank lines,
// outside fenced code blocks. Both the broken-link check and the document tree
// check read links through it, so the two never disagree about what a
// document links to.
//
// A paragraph rather than a line, because a link's text, and a code span, may
// wrap onto the next line, and read a line at a time such a link was not seen
// at all. A link's address may not span a line break: one that does is not
// read as a link. Code spans are blanked out rather than removed, so every
// offset left in the paragraph still names its line.
func linksIn(content string) []writtenLink {
	var links []writtenLink
	var paragraph []string
	first := 0
	flush := func() {
		if len(paragraph) == 0 {
			return
		}
		text := strings.Join(paragraph, "\n")
		blanked := codeSpanPattern.ReplaceAllStringFunc(text, blankKeepingLines)
		for _, match := range linkPattern.FindAllStringSubmatchIndex(blanked, -1) {
			written := strings.TrimSpace(blanked[match[2]:match[3]])
			written = strings.TrimSuffix(strings.TrimPrefix(written, "<"), ">")
			line := first + strings.Count(blanked[:match[2]], "\n")
			links = append(links, writtenLink{line: line, written: written})
		}
		paragraph = nil
	}
	fenced := false
	for index, raw := range strings.Split(content, "\n") {
		if fencePattern.MatchString(strings.TrimSpace(raw)) {
			flush()
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if strings.TrimSpace(raw) == "" {
			flush()
			continue
		}
		if len(paragraph) == 0 {
			first = index + 1
		}
		paragraph = append(paragraph, raw)
	}
	flush()
	return links
}

// blankKeepingLines is span with every character but a line break replaced by
// a space, so taking a code span out of a paragraph moves nothing after it.
func blankKeepingLines(span string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		return ' '
	}, span)
}

// codePathHomes are the folders whose documents are held to the rule for paths
// written in code formatting, beside the two indexes codePathDocuments names.
// They are the documents that describe the product as it is built now — part
// descriptions and guides — so a path they name that has moved is a sentence
// that is no longer true. Designs, decisions, release notes and the accounts of
// past failures are left out on purpose: they record what was true when they
// were written, and rightly name paths that have since moved
// (docs/designs/documents-pass.md, decision 2).
var codePathHomes = []string{config.DefaultParts, "docs/guides"}

// codePathDocuments are the single files held to the same rule: the README a
// newcomer reads first, and the table of the documentation beside it.
var codePathDocuments = map[string]bool{"README.md": true, "docs/README.md": true}

// checksCodePaths reports whether a document's paths in code formatting are
// checked, as well as its links.
func checksCodePaths(document string) bool {
	if codePathDocuments[document] {
		return true
	}
	for _, home := range codePathHomes {
		if strings.HasPrefix(document, home+"/") {
			return true
		}
	}
	return false
}

// notAPathPattern matches what makes a span in code formatting something other
// than a path: a space, which makes it a command or a sentence, and the
// characters a placeholder or a pattern is written with — `<id>`, `docs/*.md`,
// `$TMPDIR/run.log`.
var notAPathPattern = regexp.MustCompile(`[\s<*$]`)

// untrackedHomes are the folders at the repository root whose paths in code
// formatting are passed over whatever the checkout holds there: the ones the
// walk skips (skippedDirectories) that Git tracks nothing under. No checkout
// can show whether such a path names something, and their shape differs from
// one checkout to the next — `.git` is a file in a worktree and a folder in a
// fresh clone — so checking them would give one commit two answers
// (docs/designs/documents-pass.md, decision 2). `testdata` is skipped by the
// walk but is tracked, so a path under it is still checked.
var untrackedHomes = map[string]bool{".git": true, ".dolt": true, "dist": true, "node_modules": true}

// codePathProblems reports the spans in code formatting on one line that are
// repository paths naming nothing. A span counts as a path only when it
// contains a slash, its first segment is a folder at the repository root other
// than one untrackedHomes names, and it holds none of what notAPathPattern
// matches; anything else in backticks is
// a command, an identifier or an example and is passed over. A Markdown path
// carrying a fragment, `docs/configuration.md#checks`, has the fragment
// resolved too, the same as a link's.
//
// The path is written from the repository root, which is how a document names
// code: `internal/doclink` in a part description means the same folder wherever
// the description is filed.
//
// What counts as there is what carried lists, not what is on disk: a built file
// such as `bin/yoyo` is on the disk of a machine that has built it and nowhere
// in the commit, so reading the disk would pass a guide on that machine and fail
// the same commit on GitHub.
func codePathProblems(carried *carriedFiles, document string, line int, raw string, headings map[string]map[string]bool) []Problem {
	var problems []Problem
	for _, span := range codeSpanPattern.FindAllString(raw, -1) {
		written := strings.Trim(span, "`")
		if !strings.Contains(written, "/") || notAPathPattern.MatchString(written) {
			continue
		}
		reference, fragment, _ := strings.Cut(written, "#")
		first, _, _ := strings.Cut(reference, "/")
		if first == "" || first == "." || first == ".." || untrackedHomes[first] {
			continue
		}
		if present, folder := carried.has(first); !present || !folder {
			continue
		}
		named := path.Clean(reference)
		if named == document {
			if reason := resolveFragment(named, fragment, written, headings); reason != "" {
				problems = append(problems, Problem{Path: document, Line: line, Target: written, Reason: reason})
			}
			continue
		}
		present, folder := carried.has(named)
		if !present {
			problems = append(problems, Problem{
				Path:    document,
				Line:    line,
				Target:  written,
				Reason:  fmt.Sprintf("it names the path %q in code formatting, and %s is not in the repository%s", written, named, carried.absence()),
				Missing: named,
			})
			continue
		}
		if folder {
			continue
		}
		if reason := resolveFragment(named, fragment, written, headings); reason != "" {
			problems = append(problems, Problem{Path: document, Line: line, Target: written, Reason: reason})
		}
	}
	return problems
}

// carriedFiles is what a commit made from the checkout at a root would hold:
// the files Git tracks there plus the untracked ones it is not ignoring, which
// is what the harness commits with `git add --all`, less any listed file that
// has since been deleted, and every folder above one of them. It is the same
// list internal/composition's census reads, for the same reason: a run's own
// new files are untracked while its checks run and are in its commit, and a
// built or ignored file is on one machine's disk and in nobody's commit.
//
// A root that is not in a Git working tree has no commit to answer for, so
// there files is nil and the disk is all there is to read.
type carriedFiles struct {
	root    string
	files   map[string]bool
	folders map[string]bool
}

// carriedBy lists what Git carries at root, or leaves the list empty where root
// is not in a Git working tree. Git that cannot be run at all, or that fails
// listing a working tree it recognized, fails the check rather than falling
// back to the disk, because the disk is the answer that differs between
// machines.
func carriedBy(root string) (*carriedFiles, error) {
	if err := exec.Command("git", "-C", root, "rev-parse", "--is-inside-work-tree").Run(); err != nil {
		var exited *exec.ExitError
		if errors.As(err, &exited) {
			return &carriedFiles{root: root}, nil
		}
		return nil, fmt.Errorf("ask Git whether %s is a working tree: %w", root, err)
	}
	listed, err := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		return nil, fmt.Errorf("list what Git carries at %s: %w", root, err)
	}
	carried := &carriedFiles{root: root, files: map[string]bool{}, folders: map[string]bool{}}
	for _, name := range strings.Split(string(listed), "\x00") {
		if name == "" {
			continue
		}
		// A file staged and since deleted is listed and is not there, so it is not
		// in the commit the checkout would make.
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err != nil {
			continue
		}
		carried.files[name] = true
		for folder := path.Dir(name); folder != "."; folder = path.Dir(folder) {
			carried.folders[folder] = true
		}
	}
	return carried, nil
}

// has reports whether a repository-relative path is carried, and whether it is
// a folder.
func (c *carriedFiles) has(named string) (present, folder bool) {
	if c.files == nil {
		info, err := os.Stat(filepath.Join(c.root, filepath.FromSlash(named)))
		if err != nil {
			return false, false
		}
		return true, info.IsDir()
	}
	if c.files[named] {
		return true, false
	}
	return c.folders[named], c.folders[named]
}

// absence is what a missing path's reason adds, so a person who finds the file
// on their own disk is told why it still counts as missing.
func (c *carriedFiles) absence() string {
	if c.files == nil {
		return ""
	}
	return ": Git neither tracks it nor would commit it, whatever this machine's disk holds"
}

// modulePattern matches the module path go.mod declares, which is where this
// repository says what it is called.
var modulePattern = regexp.MustCompile(`(?m)^module\s+(\S+)`)

// forgeHome is the URL this repository is read at on its forge —
// `github.com/mason-bryant/yoyodyne` in go.mod is
// `https://github.com/mason-bryant/yoyodyne` — and the empty string for a root
// that does not say. It is derived rather than configured because the module
// path is already this repository's own name for itself, committed here, and a
// second place to write it down is a second place for it to go stale.
//
// A root carrying no go.mod, or one whose module path is not a forge host and an
// owner and a repository, has no home, and every absolute URL under it stays
// somebody else's — which is the behaviour this package had before any of them
// were resolved.
func forgeHome(root string) string {
	content, err := read(filepath.Join(root, "go.mod"))
	if err != nil {
		return ""
	}
	return forgeHomeIn(content)
}

// forgeHomeIn is the forge home a go.mod's content declares, as forgeHome reads
// it.
func forgeHomeIn(content string) string {
	module := modulePattern.FindStringSubmatch(content)
	if module == nil {
		return ""
	}
	segments := strings.Split(module[1], "/")
	if len(segments) != 3 || !strings.Contains(segments[0], ".") {
		return ""
	}
	return "https://" + module[1]
}

// blobViewPattern matches what a forge puts in front of a repository-relative
// path in its blob view, once the home has been taken off.
var blobViewPattern = regexp.MustCompile(`^/blob/[^/]+/`)

// repositoryTarget is the repository-relative target an absolute URL names when
// it names this repository, and the empty string for a URL that names anything
// else. Two spellings resolve, and they are the two this repository's own
// documents and generated files write: a file in the forge's blob view, and the
// repository root carrying a fragment, which is a link into the README because
// the root is where the forge renders it.
//
// A root URL with no fragment names the repository rather than a heading in it,
// so there is nothing here to resolve and it is left alone. So is everything
// else under the home — a release, a pull request, an issue — which is the
// forge's own furniture rather than a document this checkout has.
func repositoryTarget(home, written string) string {
	if home == "" || !strings.HasPrefix(written, home) {
		return ""
	}
	rest, fragment, carried := strings.Cut(strings.TrimPrefix(written, home), "#")
	if carried {
		fragment = "#" + fragment
	}
	switch {
	case rest == "" || rest == "/":
		if !carried {
			return ""
		}
		return "/README.md" + fragment
	case blobViewPattern.MatchString(rest):
		return "/" + blobViewPattern.ReplaceAllString(rest, "") + fragment
	}
	return ""
}

// resolve says why one target names nothing, and returns nothing for one that
// resolves. The two halves are separate questions: whether the file is there,
// and — for a Markdown file, which is the only kind whose headings are known —
// whether it carries the heading the fragment names.
//
// The target is resolved and the written form is reported: a link spelled as a
// URL into this repository resolves as the path it names, and what a reader has
// to search the document for is what the document says.
//
// The second result is the repository path the link names where that path is
// not there at all, which is what Problem.Missing carries.
func resolve(there lookup, document, directory, target, written string, headings map[string]map[string]bool) (string, string) {
	reference, fragment, _ := strings.Cut(target, "#")
	// A path is written as a URL, so what it says and what the filesystem holds
	// differ wherever a character had to be escaped. A target that is not valid
	// escaping is left as written rather than refused, because the filesystem is
	// what decides and a name containing a stray percent is a name.
	if unescaped, err := url.PathUnescape(reference); err == nil {
		reference = unescaped
	}
	if unescaped, err := url.PathUnescape(fragment); err == nil {
		fragment = unescaped
	}

	// An empty path is a fragment naming a heading in the document making the
	// link, which is how a long guide points at its own sections.
	linked := document
	if reference != "" {
		// A target that opens with a separator is written from the repository root,
		// which is how the forge reads one; anything else is written from the
		// document making the link.
		if strings.HasPrefix(reference, "/") {
			linked = path.Clean(strings.TrimPrefix(reference, "/"))
		} else {
			linked = path.Clean(path.Join(directory, reference))
		}
		if linked == ".." || strings.HasPrefix(linked, "../") {
			return fmt.Sprintf("it links to %q, which leaves the repository, so nothing here can say whether it is there", written), ""
		}
		// A document naming itself by its path is there however the filesystem
		// answers: one being checked before it is written is not on disk yet.
		if linked == document {
			return resolveFragment(linked, fragment, written, headings), ""
		}
		present, folder := there(linked)
		if !present {
			return fmt.Sprintf("it links to %q, and %s is not in the repository", written, linked), linked
		}
		if folder {
			// A link to a directory is a link to a place rather than to a heading, so
			// a fragment on one is not something to resolve.
			return "", ""
		}
	}
	return resolveFragment(linked, fragment, written, headings), ""
}

// resolveFragment says why a fragment names no heading in the document linked,
// and returns nothing for one that does or for a link carrying none.
func resolveFragment(linked, fragment, written string, headings map[string]map[string]bool) string {
	if fragment == "" {
		return ""
	}
	anchors, known := headings[linked]
	if !known {
		// Only a Markdown document's headings were collected. A fragment on
		// anything else is an anchor in something this does not read, and guessing
		// would be worse than saying nothing.
		return ""
	}
	if !anchors[slug(fragment)] {
		return fmt.Sprintf("it links to %q, and %s carries no heading with that anchor", written, linked)
	}
	return ""
}

// citationPattern matches a Markdown path carrying a fragment, which is how a
// source file names a heading: `docs/configuration.md#checks` bare in a comment
// or a string, the same path spelled from the citing file's own directory, or
// either inside the forge URL for this repository's blob view. It is
// deliberately narrower than the Markdown link pattern above — there is no link
// syntax to key on in Go or YAML, so the path and the `#` are the whole of the
// evidence that a citation is what this is.
var citationPattern = regexp.MustCompile(`[A-Za-z0-9_.\-/]+\.md#[A-Za-z0-9_\-]+`)

// blobPrefixPattern matches what a forge URL puts in front of a
// repository-relative path in its blob view, so the URL form of a citation
// resolves to the same document the bare form does.
var blobPrefixPattern = regexp.MustCompile(`^.*/blob/[^/]+/`)

// citationsIn reports the fragments one source file cites that name no heading.
//
// A citation whose path is not a document this repository has is passed over
// rather than reported. A source file names paths for every reason there is —
// a fixture written to be broken on purpose, a document in somebody else's
// repository, a string assembled from parts — and this is read opportunistically
// rather than because anything declared it a link. What it exists to catch is
// the other case: a path that is here and a fragment that is not, which is a
// heading somebody moved and a citation nobody could see go dead.
func citationsIn(source, content string, headings map[string]map[string]bool) []Problem {
	var problems []Problem
	directory := path.Dir(source)
	for index, raw := range strings.Split(content, "\n") {
		for _, citation := range citationPattern.FindAllString(raw, -1) {
			reference, fragment, _ := strings.Cut(citation, "#")
			document, anchors := citedDocument(directory, reference, headings)
			if document == "" || anchors[slug(fragment)] {
				continue
			}
			problems = append(problems, Problem{
				Path:   source,
				Line:   index + 1,
				Target: citation,
				Reason: fmt.Sprintf("it cites %q, and %s carries no heading with that anchor", citation, document),
			})
		}
	}
	return problems
}

// citedDocument is the document a citation names and the fragments it answers
// to, resolved in the three spellings a citation is written in: the path from
// the repository root, that path inside a forge blob URL, and the path from the
// directory the citing file sits in — `../README.md#further-reading` from a
// script in scripts/ names a document this repository has, and resolving only
// the root form would pass it over as if it named somebody else's. A reference
// naming none of the three returns the empty path, which is how a citation this
// repository has no document for is passed over.
//
// The root form is tried first, because that is the form the citations here are
// written in and it is the one a generated file carries. Where a repository has
// both a root `README.md` and one in the citing file's own directory, a bare
// `README.md#…` therefore resolves to the root one. That is a guess rather than
// a reading, and it is the right way round: passing over a citation that names a
// document twice over would lose the check for the sake of an ambiguity nothing
// in the citation settles.
func citedDocument(directory, reference string, headings map[string]map[string]bool) (string, map[string]bool) {
	for _, candidate := range []string{
		reference,
		blobPrefixPattern.ReplaceAllString(reference, ""),
		path.Join(directory, reference),
	} {
		candidate = path.Clean(candidate)
		if anchors, known := headings[candidate]; known {
			return candidate, anchors
		}
	}
	return "", nil
}

// anchorsIn is every fragment one document answers to: the slug of each of its
// headings, with the suffix a repeated heading gets so that the second `## Why`
// in a document is reachable as `why-1`. That numbering is the forge's, and it
// is followed rather than invented because the links being checked are the ones
// a reader clicks on the forge.
func anchorsIn(content string) map[string]bool {
	anchors := map[string]bool{}
	seen := map[string]int{}
	fenced := false
	for _, raw := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(raw)
		if fencePattern.MatchString(trimmed) {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		heading := headingPattern.FindStringSubmatch(trimmed)
		if heading == nil {
			continue
		}
		anchor := slug(heading[1])
		if anchor == "" {
			continue
		}
		if repeated := seen[anchor]; repeated > 0 {
			anchors[fmt.Sprintf("%s-%d", anchor, repeated)] = true
		} else {
			anchors[anchor] = true
		}
		seen[anchor]++
	}
	return anchors
}

// closingHashesPattern matches the optional trailing hashes of a closed ATX
// heading, which are punctuation rather than part of what the heading says.
var closingHashesPattern = regexp.MustCompile(`\s+#+$`)

// inlineLinkTextPattern matches a link inside a heading, capturing the text: a
// heading that links somewhere is slugged from what it reads as, not from where
// it points.
var inlineLinkTextPattern = regexp.MustCompile(`\[([^\[\]]*)\]\([^()]*\)`)

// emphasisPattern matches the markers a heading's words may be wrapped in.
// Underscores are deliberately not among them: the forge keeps an underscore in
// a slug, so stripping one would make `check_timeout` unreachable as itself.
var emphasisPattern = regexp.MustCompile(`\*+`)

// droppedPattern matches what a slug does not keep. Letters, digits, marks,
// underscores, hyphens, and spaces survive; everything else is dropped rather
// than replaced, which is why `what fails, closed` and `what fails closed` are
// the same anchor.
var droppedPattern = regexp.MustCompile(`[^\p{L}\p{N}\p{M}_\- ]`)

// slug is the anchor a heading answers to, derived the way the forge derives it:
// the heading's text with its markup taken off, lowercased, punctuation dropped,
// and spaces turned into hyphens.
func slug(heading string) string {
	text := closingHashesPattern.ReplaceAllString(strings.TrimSpace(heading), "")
	text = inlineLinkTextPattern.ReplaceAllString(text, "$1")
	text = strings.ReplaceAll(text, "`", "")
	text = emphasisPattern.ReplaceAllString(text, "")
	text = droppedPattern.ReplaceAllString(strings.ToLower(text), "")
	return strings.ReplaceAll(strings.TrimSpace(text), " ", "-")
}

// read reads one document, bounded, so that a file too large to be
// documentation is reported rather than loaded.
func read(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("it is not a regular file")
	}
	if info.Size() > MaxFileBytes {
		return "", fmt.Errorf("it is %d bytes, limit is %d", info.Size(), MaxFileBytes)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

// InHistory reports a repository-relative document kept in the history
// folder, config.DefaultHistory, whose links are not checked.
func InHistory(document string) bool {
	return strings.HasPrefix(document, config.DefaultHistory+"/")
}

// LinkingDocuments is every Markdown document under the root, outside the
// history folder and other than target itself, that links to target: a
// repository-relative file, linked by a relative path, a path from the root,
// or a URL naming this repository, with or without a fragment. They are in
// sorted order. It is what a retire is refused over, because a document that
// moves into the history folder leaves every such link naming nothing.
func LinkingDocuments(root, target string) ([]string, error) {
	documents, err := Documents(root)
	if err != nil {
		return nil, err
	}
	home := forgeHome(root)
	var linking []string
	for _, document := range documents {
		if document == target || InHistory(document) {
			continue
		}
		content, err := read(filepath.Join(root, filepath.FromSlash(document)))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", document, err)
		}
		if linksTo(home, document, content, target) {
			linking = append(linking, document)
		}
	}
	return linking, nil
}

// LinkTargets is every repository-relative file one document's content links
// to, read exactly as LinkingDocuments reads links: by a relative path, a path
// from the root, or a URL naming this repository, with any fragment dropped.
// The document tree check reads it for whether a parent links to each of its
// children (internal/doctree).
func LinkTargets(root, document, content string) []string {
	return linkTargets(forgeHome(root), document, content)
}

// linksTo reports whether one document's content links to target, reading its
// links exactly as problemsIn does.
func linksTo(home, document, content, target string) bool {
	for _, linked := range linkTargets(home, document, content) {
		if linked == target {
			return true
		}
	}
	return false
}

// Link is one link a document's text makes to a file of the repository: the
// file's repository-relative path, the document's own for a link to one of its
// headings, and the heading's anchor or passage it names there, if any.
type Link struct {
	Path     string
	Fragment string
	// within is a link written as a fragment alone, which names a place in the
	// document making it.
	within bool
}

// RelativeLinks is every link a document's content makes by a path in the
// repository, read as LinkTargets reads links but leaving out addresses, which
// the dashboard's page for a document opens as outside pages.
func RelativeLinks(document, content string) []Link { return repositoryLinks("", document, content) }

// linkTargets is the files one document's content links to, in the order
// they are written.
func linkTargets(home, document, content string) []string {
	var targets []string
	for _, link := range repositoryLinks(home, document, content) {
		if !link.within {
			targets = append(targets, link.Path)
		}
	}
	return targets
}

// repositoryLinks is every link one document's content makes into the
// repository, in the order they are written.
func repositoryLinks(home, document, content string) []Link {
	directory := path.Dir(document)
	var links []Link
	for _, link := range linksIn(content) {
		written := link.written
		if schemePattern.MatchString(written) || strings.HasPrefix(written, "//") {
			written = repositoryTarget(home, written)
		}
		reference, fragment, _ := strings.Cut(written, "#")
		if unescaped, err := url.PathUnescape(reference); err == nil {
			reference = unescaped
		}
		if unescaped, err := url.PathUnescape(fragment); err == nil {
			fragment = unescaped
		}
		if reference == "" {
			if fragment != "" {
				links = append(links, Link{Path: document, Fragment: fragment, within: true})
			}
			continue
		}
		linked := path.Clean(path.Join(directory, reference))
		if strings.HasPrefix(reference, "/") {
			linked = path.Clean(strings.TrimPrefix(reference, "/"))
		}
		links = append(links, Link{Path: linked, Fragment: fragment})
	}
	return links
}
