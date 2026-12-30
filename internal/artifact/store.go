package artifact

// The on-disk half of an artifact: the metadata in YAML frontmatter at the top
// of the document it identifies, in the artifact homes the project configures,
// reviewed with the code like every other canonical document. The prose below
// the frontmatter is the artifact's content and no shape is imposed on it — a
// brief, a goals document, and a decision record have nothing in common
// structurally, and imposing one on all three would be a second contract nobody
// agreed to on top of the identity this adds. A mutation carries that prose
// through unchanged unless it was asked to replace it.
//
// Reading is open to anything that needs the set; writing the document goes
// through Authorize, so the ownership boundary is enforced by the only code that
// can change an artifact rather than by the callers that ask it to. Recording
// the operator's approval of one is the exception and lives in approval.go,
// which says why: Authorize is the boundary between the roles the harness runs,
// and the operator is not one of them.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// MaxFileBytes bounds one artifact file. It is generous, because an artifact is
// a whole document rather than a tightly stated constraint, and it is bounded
// at all because the frontmatter is read by loading the file: a document larger
// than the entire product context budget could not be delivered anywhere
// afterwards.
const MaxFileBytes = 512 << 10

// frontmatterFence opens and closes the machine-readable half of an artifact
// file, which is where every other tool that reads Markdown expects to find it.
const frontmatterFence = "---"

// indexFileName is the one Markdown name in an artifact home that is not an
// artifact. A directory index describes what is filed beside it rather than
// stating any intent of its own, nothing downstream ever needs to refer to one,
// and `README` is not a usable id in the first place.
const indexFileName = "readme.md"

// Store reads one repository's canonical artifacts.
type Store struct {
	// RepositoryRoot is the repository the artifacts belong to.
	RepositoryRoot string
	// Homes are the artifact directories, relative to the repository root and
	// read in the order given. Each is walked to any depth, because the product
	// keeps its goals in a directory beneath its brief and a project may file
	// designs the same way.
	Homes []string
	// Excluded are directories inside those homes that are not read, because
	// they carry an identity scheme of their own. The invariants directory is
	// the one that exists today: it sits inside the decisions home, its files
	// are already identified by their own file names, and reading them twice
	// under two schemes is exactly the confusion one identity model is for.
	Excluded []string
	// KindHomes is which home each kind of document is filed in. Reading needs
	// none of it — a document says what kind it is — and writing one needs all of
	// it: a role has to be told where its own documents go, and a design filed in
	// the product manager's home is the wrong-home mistake nothing else here can
	// see, because it is inside an artifact home like any other. It is empty on a
	// store assembled without it, and a write is then refused rather than filed
	// on a guess: see Filing.
	KindHomes map[Kind]string
	// Overview is the one file the overview is filed in, relative to the
	// repository root (config.DefaultOverview). It is read beside the homes, and
	// it is the only place a document of the overview kind is read from or
	// written to; empty, the store reads and writes no overview (overview.go).
	Overview string
	// History is the folder retired documents are moved into, each under the
	// folder of its kind (config.DefaultHistory). Only those kind folders are
	// read, so a retired document's id still resolves, and nothing is ever
	// created there; empty, the store reads no history and a retire is refused
	// (history.go).
	History string
	// CompanionIntent says RepositoryRoot is the project's companion intent
	// repository rather than the project's own checkout, which changes what is
	// true to say about a write landing there: see PendingCommitInCompanion.
	CompanionIntent bool
}

// KindHome pairs one kind of document with the directory this project files it
// in. It is what a role is told before it names a directory, and what a write to
// the wrong home is judged against.
type KindHome struct {
	Kind      Kind
	Directory string
}

// Filing returns where each kind a role owns is filed, in the order the kinds
// are declared. It is empty for a role that owns no document and for a store
// that was not told where kinds are filed, and both mean the same thing to the
// caller: this role is not offered the write, because a mechanism that would
// have to guess the directory is one that files documents in the wrong place.
func (s Store) Filing(role domain.AgentRole) ([]KindHome, error) {
	owned := Owned(role)
	filing := make([]KindHome, 0, len(owned))
	for _, kind := range owned {
		home, filed := s.KindHomes[kind]
		if !filed || strings.TrimSpace(home) == "" {
			continue
		}
		if kind == KindOverview {
			// The overview is one file rather than a home; a role is told the
			// folder that holds it, and the write names that file (overview.go).
			if s.Overview != "" {
				filing = append(filing, KindHome{Kind: kind, Directory: path.Dir(s.Overview)})
			}
			continue
		}
		resolve := s.resolveDirectory
		if kind == KindInvariant {
			// The invariants directory is not an artifact home, and is excluded
			// from them where it sits inside one; it is filed in as itself.
			resolve = s.invariantDirectory
		}
		directory, err := resolve(home)
		if err != nil {
			return nil, err
		}
		filing = append(filing, KindHome{Kind: kind, Directory: directory})
	}
	if len(filing) == 0 {
		return nil, nil
	}
	return filing, nil
}

// homeFor returns the directory a kind is filed in, and whether this store knows
// one. It is the single reading of that table, so what a role is told and what a
// write is refused against cannot disagree.
func (s Store) homeFor(kind Kind) (string, bool) {
	home, filed := s.KindHomes[kind]
	if !filed || strings.TrimSpace(home) == "" {
		return "", false
	}
	return home, true
}

// Load reads every artifact the repository records. A home that does not exist
// is not an error: a project that has not written its designs down yet has no
// design artifacts rather than a broken configuration. Anything else that stops
// a home being read is an error, because a set that silently came back empty
// would look exactly like a repository with nothing written down.
func (s Store) Load() (Set, error) {
	root, err := resolveRoot(s.RepositoryRoot)
	if err != nil {
		return Set{}, err
	}
	homes, err := resolveDirectories("artifact home", s.Homes)
	if err != nil {
		return Set{}, err
	}
	excluded, err := resolveDirectories("excluded directory", s.Excluded)
	if err != nil {
		return Set{}, err
	}
	set := Set{Homes: homes}

	// Homes may overlap — a project that pointed two of them at one directory
	// gets one artifact per file rather than a set where everything duplicates
	// itself. The overview's file and the history folder are read after the
	// homes (documentFiles).
	read := map[string]bool{}
	claims := map[string][]Artifact{}
	files, err := s.documentFiles(root, homes, excluded)
	if err != nil {
		return Set{}, err
	}
	for _, file := range files {
		relative := file.relative
		if read[relative] {
			continue
		}
		read[relative] = true
		loaded, err := s.read(file.location, relative)
		if err == nil {
			// Where a document is filed is part of what it is: the overview
			// only at its one file, and nothing in the history folder that has
			// not stopped applying.
			err = s.placementProblem(loaded)
		}
		if err != nil {
			var unreadable unreadableError
			if errors.As(err, &unreadable) {
				set.Problems = append(set.Problems, Problem{Path: relative, Reason: unreadable.reason})
				if marked := unreadable.markRefused; marked != nil && s.placementProblem(*marked) == nil {
					set.MarkRefused = append(set.MarkRefused, *marked)
				}
				continue
			}
			return Set{}, err
		}
		claims[loaded.ID] = append(claims[loaded.ID], loaded)
	}

	for id, claimants := range claims {
		if len(claimants) == 1 {
			set.Artifacts = append(set.Artifacts, claimants[0])
			continue
		}
		// Neither file is admitted. One id names one artifact, and choosing
		// between two files that both claim it would hand whatever refers to that
		// id a document nobody decided on.
		sort.Slice(claimants, func(first, second int) bool { return claimants[first].Path < claimants[second].Path })
		for index, claimant := range claimants {
			others := make([]string, 0, len(claimants)-1)
			for other, competitor := range claimants {
				if other != index {
					others = append(others, competitor.Path)
				}
			}
			set.Problems = append(set.Problems, Problem{
				Path:   claimant.Path,
				Reason: fmt.Sprintf("its id %q is also claimed by %s; one id names one artifact, so none of them is read as %q", id, strings.Join(others, ", "), id),
			})
		}
	}

	// An id more than one file claims names no document here either.
	refused := map[string]int{}
	for _, marked := range set.MarkRefused {
		refused[marked.ID]++
	}
	set.MarkRefused = slices.DeleteFunc(set.MarkRefused, func(marked Artifact) bool {
		return refused[marked.ID] > 1 || len(claims[marked.ID]) > 0
	})
	sort.Slice(set.MarkRefused, func(first, second int) bool { return set.MarkRefused[first].ID < set.MarkRefused[second].ID })
	sort.Slice(set.Artifacts, func(first, second int) bool { return set.Artifacts[first].ID < set.Artifacts[second].ID })
	sort.Slice(set.Problems, func(first, second int) bool { return set.Problems[first].Path < set.Problems[second].Path })
	// The relationships, and the authority each document records having been
	// changed under, are checked here rather than by each caller remembering to: a
	// rule validated only when somebody asked holds only where somebody asked.
	// Nothing loaded above is dropped over what either of them finds.
	set.ReferenceProblems = append(referenceProblems(set.Artifacts, set.Problems), UnauthorizedRevisions(set.Artifacts)...)
	return set, nil
}

// Draft is a new artifact as its owning role states it. The lifecycle fields
// are absent because the store owns them: the status, the revision log, and the
// file it lands in are the record of the mutation rather than something an
// author asserts.
type Draft struct {
	ID    string
	Kind  Kind
	Title string
	// Supports names the artifacts upstream of this one. It is empty for the
	// brief, which is the root, and for a decision record, which is a record of
	// how something was decided rather than a link in the intent chain.
	Supports []string
	// Covers names the code the document describes, empty for one that
	// describes none.
	Covers []string
	// Built is how much of it is built, empty where the owner does not say.
	Built Built
	// Parent is the id of the document it sits under, empty for one not
	// placed yet.
	Parent string
	// Directory is the repository-relative directory the document lands in: one
	// of the homes, or a directory beneath one, because the product files its
	// goals below its brief. An artifact written outside every home is a document
	// nothing reads, which is a worse outcome than a refused mutation.
	Directory string
	// Body is the document itself, everything below the frontmatter. It is
	// required: an artifact is an identity attached to a document, and there is
	// nothing to identify without one.
	Body string
	// Reason is why this artifact is being recorded, kept as the first revision.
	Reason string
	// Intent is what the creating role says the new document does to what the
	// product intends: consistent where it records intent already given, such as
	// rules the operator already directed. Left empty it says nothing, and a
	// creation that says nothing is treated as the operator's to approve. See
	// rewording.go.
	Intent Intent
	// Passages is what the creating role says about passages no agreed
	// heading covers that it marks agreed; every agreed passage of a new
	// document is new (passagematch.go).
	Passages []PassageClaim
	// Outcomes is what the role says of the new document's agreed passages;
	// a creation needs none (outcomes.go).
	Outcomes []PassageOutcome
	// Impact is the role's account of what it affects, where it gives one.
	Impact *Impact
	// Evidence is the evidence it names for its agreed passages (evidence.go).
	Evidence []EvidenceChange
	// MadeAt is when the role wrote it, where that is known (Write.MadeAt).
	MadeAt time.Time
}

// Amendment is a bounded change to an artifact that already exists. Every field
// is a pointer so an amendment says exactly what it changes, rather than
// replacing what nobody mentioned with the zero value of a struct.
//
// The kind is deliberately not amendable. It is what decides who owns the
// document, so changing it would be a mutation that reassigns its own
// authorization — which is a new artifact and a retirement, both recorded, and
// not an edit.
type Amendment struct {
	Title    *string
	Supports *[]string
	// Covers replaces the code the document covers; an empty list removes it,
	// and with it the commit it was last checked against.
	Covers *[]string
	// Built and Parent replace the document's built value and parent; left
	// unset, the revision keeps them.
	Built  *Built
	Parent *string
	// Body replaces the document below the frontmatter. Leaving it unset amends
	// the metadata and carries the prose through untouched.
	Body *string
	// Section names the heading whose section Body replaces, the rest of the
	// document kept as it was; empty, Body is the whole document. See
	// ReplaceSection.
	Section string
	// Reason is why the artifact is changing, recorded as a revision. It is
	// required for the same reason an ending's is: a change nobody explained is
	// one nobody can evaluate later.
	Reason string
	// Intent is what the amending role says the change does to what the document
	// intends, recorded on the revision; left empty it says nothing, and an
	// amendment that says nothing is treated as the operator's to approve. See
	// rewording.go.
	Intent Intent
	// Passages is what the role says about the agreed passages of the new
	// text where the harness cannot match them with certainty
	// (passagematch.go). It is read only where Body is set: a revision that
	// keeps the text keeps the header's passages as they were.
	Passages []PassageClaim
	// Outcomes is what became of each agreed passage the new text changes,
	// adds or removes, and Settle the outcomes of edits still open that the
	// revision records beside it (outcomes.go).
	Outcomes []PassageOutcome
	Settle   []SettledEdit
	// Impact is the role's account of what the revision affects (impact.go).
	Impact *Impact
	// Evidence is the entries added to the header's evidence and taken out of
	// it; left empty, the revision keeps them (evidence.go).
	Evidence []EvidenceChange
	// MadeAt is when the role wrote it, where that is known (Write.MadeAt).
	MadeAt time.Time
}

// Create records a new artifact. Only the role that owns the kind may: see
// Authorize.
func (s Store) Create(role domain.AgentRole, draft Draft, now time.Time) (Artifact, error) {
	recorded, body, err := s.prepareCreate(role, draft, now)
	if err != nil {
		return Artifact{}, err
	}
	if err := s.write(recorded.Path, recorded, body); err != nil {
		return Artifact{}, err
	}
	return recorded.Short(), nil
}

func (s Store) prepareCreate(role domain.AgentRole, draft Draft, now time.Time) (Artifact, string, error) {
	if err := Authorize(role, draft.Kind); err != nil {
		return Artifact{}, "", err
	}
	created := Artifact{
		ID:       strings.TrimSpace(draft.ID),
		Kind:     draft.Kind,
		Title:    strings.TrimSpace(draft.Title),
		Supports: trimmedList(draft.Supports),
		Covers:   trimmedList(draft.Covers),
		Built:    draft.Built,
		Parent:   strings.TrimSpace(draft.Parent),
		Status:   StatusActive,
		Revisions: []Revision{{
			Action: ActionCreated,
			By:     role,
			At:     now.UTC(),
			Reason: strings.TrimSpace(draft.Reason),
			Intent: draft.Intent,
		}},
	}
	if err := created.Validate(); err != nil {
		return Artifact{}, "", err
	}
	body := strings.TrimSpace(draft.Body)
	if body == "" {
		return Artifact{}, "", fmt.Errorf("artifact %q has no document below its frontmatter; identity is attached to a document rather than standing on its own", created.ID)
	}
	if err := checkBody(created.Kind, body); err != nil {
		return Artifact{}, "", fmt.Errorf("artifact %q: %w", created.ID, err)
	}
	path, relative, err := s.path(created.ID, draft.Directory)
	if err != nil {
		return Artifact{}, "", err
	}
	if err := s.overviewFiling(created.Kind, relative); err != nil {
		return Artifact{}, "", err
	}
	if err := s.unclaimed(created.ID, path, relative); err != nil {
		return Artifact{}, "", err
	}
	set, err := s.Load()
	if err != nil {
		return Artifact{}, "", err
	}
	if err := requireParent(set, created.Kind, created.ID, created.Parent); err != nil {
		return Artifact{}, "", err
	}
	created.Path = relative
	// Every agreed passage of a new document is new, and takes its identity
	// from this first revision (passagematch.go).
	if created.Passages, err = MatchPassages(created.ID, created.Kind, nil, "", PlacePartOf("\n"+body+"\n", ParentChain(set, created)), draft.Passages, created.RevisionNumber()); err != nil {
		return Artifact{}, "", err
	}
	if err := created.recordEdits(Artifact{}, "", body, draft.Outcomes, draft.Impact, draft.MadeAt); err != nil {
		return Artifact{}, "", fmt.Errorf("artifact %q: %w", created.ID, err)
	}
	if err := created.changeEvidence(Artifact{}, draft.Evidence, nil); err != nil {
		return Artifact{}, "", fmt.Errorf("artifact %q: %w", created.ID, err)
	}
	if err := created.Validate(); err != nil {
		return Artifact{}, "", err
	}
	return created, "\n" + body + "\n", nil
}

// unclaimed reports whether anything already answers to an id. It looks across
// every home rather than only at the file being written, because one id names
// one artifact: a second document claiming it is refused whichever home it is
// filed in, and creating one anyway would leave both of them unreadable and
// whatever refers to the id holding nothing.
func (s Store) unclaimed(id, path, relative string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("artifact %q already exists at %s; amend it instead", id, relative)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect artifact %q: %w", id, err)
	}
	set, err := s.Load()
	if err != nil {
		return err
	}
	if found, exists := set.Find(id); exists {
		return fmt.Errorf("artifact %q already exists at %s; amend it instead", id, found.Path)
	}
	for _, problem := range set.Problems {
		if idForPath(problem.Path) == id {
			return fmt.Errorf("%s already claims the id %q, and is not readable as one: %s", problem.Path, id, problem.Reason)
		}
	}
	return nil
}

// Amend changes an artifact that already exists and records why. Only the role
// that owns the kind may, which is why the artifact is read before the authority
// is judged: what a role is authorized over is decided by the document it is
// changing rather than by what the caller says it is.
func (s Store) Amend(role domain.AgentRole, id string, amendment Amendment, now time.Time) (Artifact, error) {
	recorded, body, err := s.prepareAmend(role, id, amendment, now)
	if err != nil {
		return Artifact{}, err
	}
	if err := s.write(recorded.Path, recorded, body); err != nil {
		return Artifact{}, err
	}
	return recorded.Short(), nil
}

func (s Store) prepareAmend(role domain.AgentRole, id string, amendment Amendment, now time.Time) (Artifact, string, error) {
	existing, body, err := s.loadOne(id)
	if err != nil {
		return Artifact{}, "", err
	}
	if err := Authorize(role, existing.Kind); err != nil {
		return Artifact{}, "", err
	}
	// Amending an artifact that was superseded or retired would revive replaced
	// intent by editing it, which is not a decision anybody made. What replaces it
	// is a later artifact, and that is a creation rather than this.
	if ended, hasEnding := existing.Ended(); hasEnding {
		return Artifact{}, "", fmt.Errorf("artifact %q was %s on %s and is not amended back into force: %s",
			id, ended.Action, ended.At.Format(time.RFC3339), ended.Reason)
	}
	if s.InHistory(existing.Path) {
		return Artifact{}, "", fmt.Errorf("artifact %q is kept in the history folder at %s, which is never edited; a correction is a new document naming it", id, existing.Path)
	}
	if amendment.changesNothing() {
		return Artifact{}, "", fmt.Errorf("amending artifact %q changes nothing; name what is being amended", id)
	}
	amended, before := existing, body
	if amendment.Title != nil {
		amended.Title = strings.TrimSpace(*amendment.Title)
	}
	if amendment.Supports != nil {
		amended.Supports = trimmedList(*amendment.Supports)
	}
	if amendment.Covers != nil {
		amended.Covers = trimmedList(*amendment.Covers)
		if len(amended.Covers) == 0 {
			amended.Covers, amended.CheckedAt = nil, ""
		}
	}
	if amendment.Built != nil {
		amended.Built = *amendment.Built
	}
	if amendment.Parent != nil {
		amended.Parent = strings.TrimSpace(*amendment.Parent)
	}
	if amendment.Body != nil {
		replacement := strings.TrimSpace(*amendment.Body)
		if replacement == "" {
			return Artifact{}, "", fmt.Errorf("amending artifact %q to an empty document would leave an identity with nothing under it; retire it instead", id)
		}
		if amendment.Section != "" {
			spliced, err := ReplaceSection(body, amendment.Section, replacement)
			if err != nil {
				return Artifact{}, "", fmt.Errorf("amending artifact %q: %w", id, err)
			}
			body = spliced
		} else {
			body = "\n" + replacement + "\n"
		}
	}
	// A revision that only places the document is recorded as the placement it
	// is, whatever the write called it (placement.go).
	action := ActionAmended
	if len(amendment.Outcomes) == 0 && amendment.Impact == nil && len(amendment.Evidence) == 0 && isPlacement(existing, before, amended, body) {
		action = ActionPlaced
	}
	amended.Revisions = append(append([]Revision(nil), existing.Revisions...), Revision{
		Action: action,
		By:     role,
		At:     now.UTC(),
		Reason: strings.TrimSpace(amendment.Reason),
		Intent: amendment.Intent,
	})
	// The harness writes the passages field, and only on a revision that
	// carries text: the agreed passages of the text being recorded are matched
	// with the header's entries, which is where a document first gains them
	// (passagematch.go). The match was made when the write was checked and is
	// made again here on the text actually recorded, so a section spliced into
	// a document that moved meanwhile is refused rather than slipped through.
	if amendment.Body == nil && len(amendment.Outcomes) > 0 {
		return Artifact{}, "", fmt.Errorf("artifact %q: outcomes say what became of passages a revision changes, and this one changes no text", id)
	}
	if len(amendment.Settle) > 0 {
		if err := amended.settle(amendment.Settle); err != nil {
			return Artifact{}, "", fmt.Errorf("artifact %q: %w", id, err)
		}
	}
	if amendment.Body != nil {
		set, err := s.Load()
		if err != nil {
			return Artifact{}, "", err
		}
		if amended.Passages, err = MatchPassages(id, amended.Kind, existing.Passages, before, PlacePartOf(body, ParentChain(set, amended)), amendment.Passages, amended.RevisionNumber()); err != nil {
			return Artifact{}, "", err
		}
		// The text is checked before its passages' outcomes are asked for, so
		// a role is not asked what became of one it may not write. The outcomes
		// are asked for after the match, so an entry always names a passage the
		// harness has matched (outcomes.go).
		if err := checkBody(amended.Kind, body); err != nil {
			return Artifact{}, "", fmt.Errorf("amending artifact %q: %w", id, err)
		}
		if err := amended.recordEdits(existing, before, body, amendment.Outcomes, amendment.Impact, amendment.MadeAt); err != nil {
			return Artifact{}, "", fmt.Errorf("artifact %q: %w", id, err)
		}
	}
	if err := amended.changeEvidence(existing, amendment.Evidence, amendment.Settle); err != nil {
		return Artifact{}, "", fmt.Errorf("artifact %q: %w", id, err)
	}
	if err := amended.Validate(); err != nil {
		return Artifact{}, "", err
	}
	if err := checkBody(amended.Kind, body); err != nil {
		return Artifact{}, "", fmt.Errorf("amending artifact %q: %w", id, err)
	}
	return amended, body, nil
}

// changesNothing reports an amendment that names no change at all, which is a
// recorded revision with nothing to record.
func (a Amendment) changesNothing() bool {
	return a.Title == nil && a.Supports == nil && a.Covers == nil && a.Built == nil && a.Parent == nil && a.Body == nil && len(a.Evidence) == 0
}

// Supersede records that a later artifact replaced this one, leaving the file
// where it is: the record of what was intended is what makes the change that
// followed traceable. Retiring a document, which moves it into the history
// folder, is history.go's.
func (s Store) Supersede(role domain.AgentRole, id, reason string, now time.Time) (Artifact, error) {
	return s.end(role, id, ActionSuperseded, StatusSuperseded, reason, now)
}

// end records a supersession in place: the authority, the recorded ending and
// its status.
func (s Store) end(role domain.AgentRole, id string, action Action, status Status, reason string, now time.Time) (Artifact, error) {
	existing, body, err := s.loadOne(id)
	if err != nil {
		return Artifact{}, err
	}
	if err := Authorize(role, existing.Kind); err != nil {
		return Artifact{}, err
	}
	if ended, hasEnding := existing.Ended(); hasEnding {
		return Artifact{}, fmt.Errorf("artifact %q was already %s on %s: %s", id, ended.Action, ended.At.Format(time.RFC3339), ended.Reason)
	}
	existing.Status = status
	existing.Revisions = append(existing.Revisions, Revision{
		Action: action,
		By:     role,
		At:     now.UTC(),
		Reason: strings.TrimSpace(reason),
	})
	if err := existing.Validate(); err != nil {
		return Artifact{}, err
	}
	if err := s.write(existing.Path, existing, body); err != nil {
		return Artifact{}, err
	}
	return existing.Short(), nil
}

// loadOne reads the single artifact a mutation names, with the document below
// its frontmatter, and returns the file it came from so the mutation replaces
// exactly what it read. It goes through Load rather than guessing at a path,
// because an id is answered by whatever file claims it: an id two files claim is
// answered by neither, and a mutation that went straight to a path would edit
// one of them anyway.
func (s Store) loadOne(id string) (recorded Artifact, body string, err error) {
	set, err := s.Load()
	if err != nil {
		return Artifact{}, "", err
	}
	found, ok := set.Find(id)
	if !ok {
		for _, problem := range set.Problems {
			if idForPath(problem.Path) == id {
				return Artifact{}, "", fmt.Errorf("no artifact %q is recorded in %s; %s is not readable as one: %s",
					id, strings.Join(set.Homes, ", "), problem.Path, problem.Reason)
			}
		}
		return Artifact{}, "", fmt.Errorf("no artifact %q is recorded in %s", id, strings.Join(set.Homes, ", "))
	}
	if body, err = s.Text(found); err != nil {
		return Artifact{}, "", err
	}
	return found, body, nil
}

// Text is a recorded document's text, everything below its frontmatter.
func (s Store) Text(found Artifact) (string, error) {
	root, err := resolveRoot(s.RepositoryRoot)
	if err != nil {
		return "", err
	}
	// Resolved rather than joined, for the reason Load's walk is: the document
	// this reads is the one the mutation below will write back over, and a
	// mutation that read one file and replaced another is the escape read
	// backwards.
	location, err := root.Resolve(found.Path)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(location)
	if err != nil {
		return "", fmt.Errorf("read artifact %q: %w", found.Path, err)
	}
	_, body, err := splitDocument(string(content))
	if err != nil {
		return "", fmt.Errorf("read artifact %q: %w", found.Path, err)
	}
	return body, nil
}

// path returns where an artifact lands, absolute and repository-relative. The id
// is validated first because it becomes a file name, and the directory is held
// to the homes because an artifact filed outside them is one nothing reads.
func (s Store) path(id, directory string) (absolute, relative string, err error) {
	trimmed := strings.TrimSpace(id)
	if err := domain.ValidateIdentifier("artifact id", trimmed); err != nil {
		return "", "", err
	}
	name := trimmed + ".md"
	if strings.EqualFold(name, indexFileName) {
		return "", "", fmt.Errorf("%s is a directory index rather than an artifact, and is not read as one", indexFileName)
	}
	root, err := resolveRoot(s.RepositoryRoot)
	if err != nil {
		return "", "", err
	}
	// The overview's one file sits outside every home, and is the one file
	// outside them a document may be written to (overview.go).
	target, err := s.overviewDirectory(directory, name)
	if err != nil {
		return "", "", err
	}
	if target == "" {
		if target, err = s.resolveDirectory(directory); err != nil {
			return "", "", err
		}
	}
	relative = target + "/" + name
	// Resolved the way the write that follows will resolve it, so what is
	// inspected here for a document already claiming the id is the file the write
	// would replace rather than whatever the same string reaches through a
	// symlink.
	absolute, err = root.Resolve(relative)
	if err != nil {
		return "", "", err
	}
	return absolute, relative, nil
}

// resolveDirectory is where a document may be filed: one of the artifact homes,
// or a directory beneath one, and never a directory that carries an identity
// scheme of its own. It touches no filesystem, so the same rule can be applied
// to an action before anything is written as is applied to the write itself —
// which is what lets a document be refused before the operator is asked about
// it rather than after they approved it.
func (s Store) resolveDirectory(directory string) (string, error) {
	homes, err := resolveDirectories("artifact home", s.Homes)
	if err != nil {
		return "", err
	}
	excluded, err := resolveDirectories("excluded directory", s.Excluded)
	if err != nil {
		return "", err
	}
	targets, err := resolveDirectories("artifact directory", []string{directory})
	if err != nil {
		return "", err
	}
	target := targets[0]
	if !within(target, homes) {
		return "", fmt.Errorf("artifact directory %q is not inside an artifact home (%s); an artifact filed outside one is a document nothing reads", directory, strings.Join(homes, ", "))
	}
	if within(target, excluded) {
		return "", fmt.Errorf("artifact directory %q carries an identity scheme of its own and is not read as an artifact home", directory)
	}
	return target, nil
}

// within reports a directory that is one of the named directories or below one.
func within(directory string, directories []string) bool {
	for _, candidate := range directories {
		if directory == candidate || strings.HasPrefix(directory, candidate+"/") {
			return true
		}
	}
	return false
}

// write replaces one artifact file, named by where it lives in the repository
// rather than by an absolute path. Going through repowrite is what keeps the
// write inside the repository: the home it lands in comes from configuration,
// and a lexical check on that configuration says nothing about what the
// filesystem has put along the path by the time anything writes there.
func (s Store) write(relative string, recorded Artifact, body string) error {
	root, err := repowrite.NewRoot(s.RepositoryRoot)
	if err != nil {
		return err
	}
	body, err = s.withPartOf(recorded, body)
	if err != nil {
		return err
	}
	rendered, err := render(recorded, body)
	if err != nil {
		return err
	}
	if len(rendered) > MaxFileBytes {
		return fmt.Errorf("artifact %q renders to %d bytes, limit is %d", recorded.ID, len(rendered), MaxFileBytes)
	}
	if _, err := root.WriteFile(relative, []byte(rendered)); err != nil {
		return fmt.Errorf("write artifact %q: %w", recorded.ID, err)
	}
	return nil
}

// render writes an artifact back out in the shape parse reads, so a mutation
// produces a file the next load accepts and a hand-written document and a
// generated one are the same thing. It always writes the short header, from
// the document's revisions and approvals folded together (Artifact.Short and
// header.go), whatever form the document was read in.
// The body is written exactly as it was given, because it is the document and
// this package identifies documents rather than rewriting them; the one line
// the harness owns in it is put there before this (partof.go).
func render(recorded Artifact, body string) (string, error) {
	short := recorded.Short()
	header := frontmatter{
		ID:        short.ID,
		Kind:      short.Kind,
		Title:     short.Title,
		Supports:  short.Supports,
		Covers:    short.Covers,
		CheckedAt: short.CheckedAt,
		Built:     short.Built,
		Parent:    short.Parent,
		Passages:  short.Passages,
		OpenEdits: short.OpenEdits,
		Settled:   short.Settled,
		Evidence:  short.Evidence,
		Status:    short.Status,
	}
	if summary := short.Base; summary != nil {
		number, changed := summary.Revision, summary.Changed
		header.Revision, header.Changed, header.Amended, header.Approved = &number, &changed, summary.Amended, summary.Approved
		if summary.Approved != nil && summary.Since > 0 {
			since := summary.Since
			header.Since = &since
		}
	}
	metadata, err := yaml.Marshal(header)
	if err != nil {
		return "", fmt.Errorf("render artifact %q frontmatter: %w", recorded.ID, err)
	}
	var rendered strings.Builder
	rendered.WriteString(frontmatterFence + "\n")
	rendered.Write(metadata)
	rendered.WriteString(frontmatterFence + "\n")
	rendered.WriteString(body)
	return rendered.String(), nil
}

// discovered is one Markdown file a home holds: the repository-relative path it
// is named by, and where the walk actually found it. The two are kept apart
// because a home may be reached through a symlink that stays inside the
// repository — a document behind one is still named by the home it was
// configured under, and is still read from where it really is rather than
// through the link a second time.
type discovered struct {
	relative string
	location string
}

// discover lists the Markdown one home holds, to any depth and without following
// symlinks out of the repository. The home itself is resolved component by
// component first, because joining it onto the root proves nothing about where
// it lands: one symlink above `docs/product` reads whatever is on the other side
// of it and reports every document there as the product's own. Every path it
// returns is still validated when it is read.
func discover(root repowrite.Root, home string, excluded []string) ([]discovered, error) {
	base, err := root.ResolveDirectory(home)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(base)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect artifact home %q: %w", home, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("artifact home %q is not a directory", home)
	}

	var found []discovered
	err = filepath.WalkDir(base, func(candidate string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(base, candidate)
		if err != nil {
			return err
		}
		slashed := path.Join(home, filepath.ToSlash(relative))
		if entry.IsDir() {
			if isExcluded(slashed, excluded) {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || strings.ToLower(filepath.Ext(entry.Name())) != ".md" {
			return nil
		}
		if strings.EqualFold(entry.Name(), indexFileName) {
			return nil
		}
		found = append(found, discovered{relative: slashed, location: candidate})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("discover artifacts under %q: %w", home, err)
	}
	sort.Slice(found, func(first, second int) bool { return found[first].relative < found[second].relative })
	return found, nil
}

// idForPath is the id a file in an artifact home has to answer to: its own
// name. It is one function rather than the same expression in two places
// because a reference that names a refused file is reported by matching the two
// against each other, and two rules that drifted apart would report a document
// that is on disk as one nobody wrote.
func idForPath(relative string) string {
	base := filepath.Base(relative)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func isExcluded(directory string, excluded []string) bool {
	for _, entry := range excluded {
		if directory == entry {
			return true
		}
	}
	return false
}

// unreadableError is a file that is not a usable artifact, as opposed to a
// filesystem failure. The two are told apart because the first is a problem
// reported alongside a set that still loads, and the second means the set
// itself is not known.
type unreadableError struct {
	reason string
	// markRefused is the document as read, where its built value is all that is
	// wrong with it.
	markRefused *Artifact
}

func (e unreadableError) Error() string { return e.reason }

// read parses one artifact file. Everything wrong with the file is reported as
// unreadable rather than fatal, so one malformed artifact never hides the rest.
func (s Store) read(path, relative string) (Artifact, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Artifact{}, err
	}
	if !info.Mode().IsRegular() {
		return Artifact{}, unreadableError{reason: "it is not a regular file"}
	}
	if info.Size() > MaxFileBytes {
		return Artifact{}, unreadableError{reason: fmt.Sprintf("it is %d bytes, limit is %d", info.Size(), MaxFileBytes)}
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return Artifact{}, fmt.Errorf("read artifact %q: %w", relative, err)
	}
	parsed, err := parse(string(content))
	if err != nil {
		return Artifact{}, unreadableError{reason: err.Error()}
	}
	// The file's name is the artifact's identity, so a file whose frontmatter
	// claims another id is refused rather than read as either: two names for one
	// artifact is how something downstream ends up referring to a document that
	// is not the one anybody edited.
	expected := idForPath(relative)
	if parsed.ID != expected {
		return Artifact{}, unreadableError{reason: fmt.Sprintf("its id %q does not match its file name; an artifact with that id lives in %s.md", parsed.ID, parsed.ID)}
	}
	parsed.Path = relative
	if err := parsed.Validate(); err != nil {
		refused := unreadableError{reason: err.Error()}
		unmarked := parsed
		unmarked.Built = ""
		if CarriesBuilt(parsed.Kind) && unmarked.Validate() == nil && kindProblem(parsed, string(content)) == nil {
			refused.markRefused = &parsed
		}
		return Artifact{}, refused
	}
	if err := kindProblem(parsed, string(content)); err != nil {
		return Artifact{}, err
	}
	return parsed, nil
}

// kindProblem refuses a document whose kind asks more of its file than a valid
// header.
func kindProblem(parsed Artifact, content string) error {
	// An invariant is written and read through its own directory's scheme, so a
	// document in an artifact home claiming the kind would be a constraint no
	// developer is delivered.
	if parsed.Kind == KindInvariant {
		return unreadableError{reason: "its kind is invariant, and an invariant is a file in the invariants directory in that directory's own form rather than an artifact"}
	}
	// A part description's sections and size are its contract as much as its
	// header is, so one that breaks them is refused the same way (part.go).
	if parsed.Kind == KindPart {
		_, body, err := splitDocument(content)
		if err != nil {
			return unreadableError{reason: err.Error()}
		}
		if err := PartProblems(body); err != nil {
			return unreadableError{reason: err.Error()}
		}
	}
	return nil
}

// frontmatter is the machine-readable half of an artifact file. It is a
// separate type from Artifact so the fields the store derives — the file the
// artifact was read from — cannot be asserted by the document itself.
//
// It is read in two forms and written in one. The short form, which every
// write produces, keeps the latest revision's number, the latest revision as
// the changed line, and the latest approval; earlier entries are in the
// file's Git history. The long form lists every revision and approval, and is
// how documents written before the short form read until their owners write
// them again. A header carrying both is refused, because the two could
// disagree about what the latest revision is.
type frontmatter struct {
	ID        string   `yaml:"id"`
	Kind      Kind     `yaml:"kind"`
	Title     string   `yaml:"title"`
	Supports  []string `yaml:"supports,omitempty"`
	Covers    []string `yaml:"covers,omitempty"`
	CheckedAt string   `yaml:"checked_at,omitempty"`
	Built     Built    `yaml:"built,omitempty"`
	Parent    string   `yaml:"parent,omitempty"`
	// Passages is kept as read and written back unchanged (passages.go).
	Passages []PassageEntry `yaml:"passages,omitempty"`
	// OpenEdits and Settled are the edits with no outcome yet and the ones
	// settled later (outcomes.go).
	OpenEdits []OpenEdit    `yaml:"open_edits,omitempty"`
	Settled   []SettledEdit `yaml:"settled,omitempty"`
	// Evidence is kept as read and written back unchanged (evidence.go).
	Evidence []EvidenceEntry `yaml:"evidence,omitempty"`
	Status   Status          `yaml:"status"`
	// The short form.
	Revision *int      `yaml:"revision,omitempty"`
	Changed  *Revision `yaml:"changed,omitempty"`
	Amended  *Revision `yaml:"amended,omitempty"`
	Approved *Approval `yaml:"approved,omitempty"`
	Since    *int      `yaml:"since,omitempty"`
	// The long form.
	Revisions []Revision `yaml:"revisions,omitempty"`
	Approvals []Approval `yaml:"approvals,omitempty"`
}

// parse reads one artifact's frontmatter. Unknown keys are refused rather than
// ignored, so a mistyped field fails visibly instead of leaving an artifact
// quietly missing half of what its author wrote.
func parse(content string) (Artifact, error) {
	metadata, _, err := splitDocument(content)
	if err != nil {
		return Artifact{}, err
	}
	decoder := yaml.NewDecoder(strings.NewReader(metadata))
	decoder.KnownFields(true)
	var decoded frontmatter
	if err := decoder.Decode(&decoded); err != nil {
		return Artifact{}, fmt.Errorf("its frontmatter could not be read: %w", err)
	}
	parsed := Artifact{
		ID:        strings.TrimSpace(decoded.ID),
		Kind:      decoded.Kind,
		Title:     strings.TrimSpace(decoded.Title),
		Supports:  trimmedList(decoded.Supports),
		Covers:    trimmedList(decoded.Covers),
		CheckedAt: strings.TrimSpace(decoded.CheckedAt),
		Built:     Built(strings.TrimSpace(string(decoded.Built))),
		Parent:    strings.TrimSpace(decoded.Parent),
		Passages:  decoded.Passages,
		OpenEdits: decoded.OpenEdits,
		Settled:   decoded.Settled,
		Evidence:  decoded.Evidence,
		Status:    decoded.Status,
		Revisions: decoded.Revisions,
		Approvals: decoded.Approvals,
	}
	short := decoded.Revision != nil || decoded.Changed != nil || decoded.Amended != nil || decoded.Approved != nil || decoded.Since != nil
	switch {
	case short && (len(decoded.Revisions) > 0 || len(decoded.Approvals) > 0):
		return Artifact{}, errors.New("its frontmatter carries both the short form (revision, changed, amended, approved, since) and the long one (revisions, approvals); keep one")
	case short && (decoded.Revision == nil || decoded.Changed == nil):
		return Artifact{}, errors.New("its frontmatter's short form needs both revision, the latest revision's number, and changed, the latest revision that said something")
	case short:
		base := Summary{Revision: *decoded.Revision, Changed: *decoded.Changed, Amended: decoded.Amended, Approved: decoded.Approved}
		if decoded.Since != nil {
			base.Since = *decoded.Since
		}
		parsed.Base, parsed.Revisions, parsed.Approvals = &base, nil, nil
	}
	return parsed, nil
}

// ParseDocument reads one artifact's identity and revision record from a copy
// of its file that is not in the store's checkout — a copy as a commit holds
// it. Path is left empty, since the bytes do not say where they were read from.
func ParseDocument(content []byte) (Artifact, error) {
	return parse(string(content))
}

// ErrNoHeader is a file that does not open with a header, so it is not a
// document at all, unlike one whose header could not be read.
var ErrNoHeader = errors.New("it does not open with `---` frontmatter naming its id, kind, title, status, and revisions")

// HeaderID is the id a file's header names, whatever else in the header this
// build cannot read, such as a field a newer build added. It is empty where the
// header is readable and names none, and an error where the header is not one.
func HeaderID(content []byte) (string, error) {
	metadata, _, err := splitDocument(string(content))
	if err != nil {
		return "", err
	}
	var named struct {
		ID string `yaml:"id"`
	}
	if err := yaml.Unmarshal([]byte(metadata), &named); err != nil {
		return "", fmt.Errorf("its frontmatter could not be read: %w", err)
	}
	return strings.TrimSpace(named.ID), nil
}

// DocumentBody is a document file's text below its header, verbatim, which is
// what a level's size limit in the document tree is measured on.
func DocumentBody(content []byte) (string, error) {
	_, body, err := splitDocument(string(content))
	return body, err
}

// DocumentParts is a document's header, the YAML between its fences, and its
// text below the header, each verbatim, for a reader that shows both as they
// are written, such as the dashboard's page for one document.
func DocumentParts(content []byte) (header, body string, err error) {
	return splitDocument(string(content))
}

// splitDocument separates the fenced metadata at the top of a file from the
// document below it. Only the metadata is parsed — this package identifies
// documents rather than reading what they say — and the body is returned
// verbatim so a mutation can write back exactly the prose it read.
func splitDocument(content string) (metadata, body string, err error) {
	// A byte-order mark ahead of the fence is still frontmatter; an editor that
	// wrote one must not turn an artifact into an unidentified document.
	lines := strings.Split(strings.TrimPrefix(content, "\ufeff"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != frontmatterFence {
		return "", "", ErrNoHeader
	}
	for index := 1; index < len(lines); index++ {
		if strings.TrimSpace(lines[index]) == frontmatterFence {
			return strings.Join(lines[1:index], "\n"), strings.Join(lines[index+1:], "\n"), nil
		}
	}
	return "", "", errors.New("its frontmatter is not closed by a `---` line")
}

// resolveRoot resolves the repository the artifacts belong to. It is the same
// root the writes are confined to rather than a second reading of it, so a path
// this package reads from and the path it would write to cannot disagree about
// where the repository is — and the reads below go through its own walk for the
// reason the writes do, because a home that reads as `docs/product` is wherever
// the filesystem has since decided that is.
func resolveRoot(repositoryRoot string) (repowrite.Root, error) {
	return repowrite.NewRoot(repositoryRoot)
}

// resolveDirectories keeps every configured directory inside the repository.
// Configuration refuses the same settings when it loads, and this repeats the
// rule rather than relying on it, because this package is what actually reads
// the filesystem: a confinement that holds only when a caller remembered to
// check is not one. A path that escaped the repository would put documents
// nobody reviewed with the code into the set that says what the product
// intends.
func resolveDirectories(what string, directories []string) ([]string, error) {
	resolved := make([]string, 0, len(directories))
	for _, directory := range directories {
		trimmed := strings.TrimSpace(directory)
		if trimmed == "" {
			return nil, fmt.Errorf("%s is required", what)
		}
		clean := filepath.Clean(trimmed)
		if filepath.IsAbs(trimmed) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("%s %q resolves outside the repository", what, directory)
		}
		resolved = append(resolved, filepath.ToSlash(clean))
	}
	return resolved, nil
}

func trimmedList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	trimmed := make([]string, 0, len(values))
	for _, value := range values {
		if cleaned := strings.TrimSpace(value); cleaned != "" {
			trimmed = append(trimmed, cleaned)
		}
	}
	if len(trimmed) == 0 {
		return nil
	}
	return trimmed
}

// RevisionCount is how many revisions the document with this identifier has in
// the repository, counting from the creation, and whether there is such a
// document. A short header's revision line says it, though it holds only the
// latest revision. A revision's number is its position in the log, counting from zero,
// as an approval names one.
func (s Store) RevisionCount(id string) (int, bool, error) {
	set, err := s.Load()
	if err != nil {
		return 0, false, err
	}
	recorded, found := set.Find(id)
	if !found {
		return 0, false, nil
	}
	return recorded.RevisionNumber() + 1, true, nil
}
