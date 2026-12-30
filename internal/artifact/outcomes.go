package artifact

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// What became of each edit to an agreed passage, as a document's header
// records it (docs/designs/edit-outcomes.md, rulings 1 to 4): `outcomes` on a
// revision's own line, and `open_edits` and `settled` beside `passages`. A
// role gives them in its write; the harness checks them against the passages it
// matched and records them (recordEdits, settle). A write that says nothing of
// them keeps `open_edits` and `settled` as read. Outcomes belong to the revision
// that carries them, so they leave the header with its line when a later
// revision replaces it, and stay in the file's Git history.

// Outcome is the one word an edit to an agreed passage ends with.
type Outcome string

const (
	OutcomeAlreadyTrue  Outcome = "already-true"
	OutcomeExistingWork Outcome = "existing-work"
	OutcomeNewWork      Outcome = "new-work"
	OutcomeReplaced     Outcome = "replaced"
	OutcomeDeclined     Outcome = "declined"
	OutcomeWordingOnly  Outcome = "wording-only"
	OutcomeOpen         Outcome = "open"
)

// Outcomes lists the seven words.
func Outcomes() []Outcome {
	return []Outcome{OutcomeAlreadyTrue, OutcomeExistingWork, OutcomeNewWork, OutcomeReplaced, OutcomeDeclined, OutcomeWordingOnly, OutcomeOpen}
}

// Valid reports one of the seven words.
func (o Outcome) Valid() bool { return slices.Contains(Outcomes(), o) }

const (
	// MaxOutcomeEntries bounds the outcomes of one revision and the settled
	// entries: a revision can remove every passage a header may hold and add
	// as many new ones, each with an entry.
	MaxOutcomeEntries = 2 * MaxPassageEntries
	// MaxOpenEdits is the most edits one document holds open.
	MaxOpenEdits = 50
)

// PassageOutcome is what became of a revision's edit to one agreed passage.
// Names is what the word names: a work item, a passage or revision, evidence
// entries by their short names (EvidenceNamed), a reason in words, or the role
// that moves an open edit next. An already-true outcome recorded before evidence
// had entries keeps its evidence in words.
type PassageOutcome struct {
	Passage string  `yaml:"passage" json:"passage"`
	Outcome Outcome `yaml:"outcome" json:"outcome"`
	Names   string  `yaml:"names,omitempty" json:"names,omitempty"`
}

// OpenEdit is an edit with no outcome yet: the revision that made it, the
// passage, the role that moves it next and when it was opened.
type OpenEdit struct {
	Revision int              `yaml:"revision" json:"revision"`
	Passage  string           `yaml:"passage" json:"passage"`
	Next     domain.AgentRole `yaml:"next" json:"next"`
	Opened   time.Time        `yaml:"opened" json:"opened"`
}

// SettledEdit is the outcome recorded later for an edit that was open:
// the revision that made the edit, and what became of it.
type SettledEdit struct {
	Revision int     `yaml:"revision" json:"revision"`
	Passage  string  `yaml:"passage" json:"passage"`
	Outcome  Outcome `yaml:"outcome" json:"outcome"`
	Names    string  `yaml:"names,omitempty" json:"names,omitempty"`
}

// passageOutcomeProblem is what makes one entry's passage, word or text
// unusable. Only shape and size are held here; whether an entry names a passage
// or a role that exists is checked where one is written (recordEdits, settle),
// and work the tracker holds by the conversation, which can read it. Size is
// asked first, so an entry wrong in another way never hides one over its bound.
func passageOutcomeProblem(passage string, outcome Outcome, names string) error {
	switch {
	case len(names) > MaxReasonBytes:
		return fmt.Errorf("names is %d bytes, limit is %d", len(names), MaxReasonBytes)
	case !passageID.MatchString(passage):
		return fmt.Errorf("passage %q must be p, a revision number, a dot and a number, such as p12.3", passage)
	case !outcome.Valid():
		return fmt.Errorf("outcome %q must be one of %q", outcome, Outcomes())
	}
	return nil
}

// outcomeProblems reports what makes a revision's outcomes unusable.
func outcomeProblems(entries []PassageOutcome) []error {
	var problems []error
	if len(entries) > MaxOutcomeEntries {
		problems = append(problems, fmt.Errorf("outcomes has %d entries, limit is %d", len(entries), MaxOutcomeEntries))
	}
	for index, entry := range entries {
		if err := passageOutcomeProblem(entry.Passage, entry.Outcome, entry.Names); err != nil {
			problems = append(problems, fmt.Errorf("outcomes[%d] %w", index, err))
		}
	}
	return problems
}

// editProblems reports what makes the header's open_edits and settled fields
// unusable.
func (a Artifact) editProblems() []error {
	var problems []error
	if len(a.OpenEdits) > MaxOpenEdits {
		problems = append(problems, fmt.Errorf("open_edits has %d entries, limit is %d", len(a.OpenEdits), MaxOpenEdits))
	}
	for index, entry := range a.OpenEdits {
		err := domain.ValidateIdentifier("next", string(entry.Next))
		switch {
		case entry.Revision < 0:
			err = fmt.Errorf("revision is %d; a revision number is never negative", entry.Revision)
		case !passageID.MatchString(entry.Passage):
			err = fmt.Errorf("passage %q must be p, a revision number, a dot and a number, such as p12.3", entry.Passage)
		case entry.Opened.IsZero():
			err = errors.New("opened is required")
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("open_edits[%d] %w", index, err))
		}
	}
	if len(a.Settled) > MaxOutcomeEntries {
		problems = append(problems, fmt.Errorf("settled has %d entries, limit is %d", len(a.Settled), MaxOutcomeEntries))
	}
	for index, entry := range a.Settled {
		err := passageOutcomeProblem(entry.Passage, entry.Outcome, entry.Names)
		if entry.Revision < 0 {
			err = fmt.Errorf("revision is %d; a revision number is never negative", entry.Revision)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("settled[%d] %w", index, err))
		}
	}
	return problems
}

// Settlement is a revision that only settles open edits, as the candidate that
// publishes it carries it: a short header keeps no line for such a revision, so
// who wrote it, when and why are kept here.
type Settlement struct {
	Revision Revision      `json:"revision"`
	Edits    []SettledEdit `json:"edits"`
}

// OpenDocument is one document with edits still open.
type OpenDocument struct {
	ID    string
	Edits []OpenEdit
}

// OpenEditsOf is every edit still open in the documents a role owns that have
// not stopped applying, by document.
func (s Store) OpenEditsOf(role domain.AgentRole) ([]OpenDocument, error) {
	set, err := s.Load()
	if err != nil {
		return nil, err
	}
	var open []OpenDocument
	for _, recorded := range set.Artifacts {
		owner, owned := Owner(recorded.Kind)
		if _, ended := recorded.Ended(); ended || !owned || owner != role || len(recorded.OpenEdits) == 0 {
			continue
		}
		open = append(open, OpenDocument{ID: recorded.ID, Edits: recorded.OpenEdits})
	}
	return open, nil
}

// namesProblem is what makes the text beside a word unusable whatever document
// it is written for (edit-outcomes, ruling 2).
func namesProblem(outcome Outcome, names string) error {
	switch outcome {
	case OutcomeAlreadyTrue:
		if len(EvidenceNamed(names)) == 0 {
			return errors.New("\"already-true\" needs names, one or more evidence entries of the passage by their short names")
		}
	case OutcomeExistingWork, OutcomeNewWork:
		return workItemReference(string(outcome)+" names", names)
	case OutcomeReplaced:
		if names == "" {
			return errors.New("\"replaced\" needs names, the passage or the revision number of this document that replaces it")
		}
	case OutcomeDeclined:
		if names == "" {
			return errors.New("\"declined\" needs names, giving the reason")
		}
	case OutcomeWordingOnly:
		if names != "" {
			return errors.New("\"wording-only\" names nothing; leave names out")
		}
	case OutcomeOpen:
		if names == "" {
			return errors.New("\"open\" needs names, the role that moves it next")
		}
		if !domain.AgentRole(names).Valid() {
			return fmt.Errorf("open names %q, which is not a role; the roles are %s", names, strings.Join(domain.RoleNames(), ", "))
		}
	}
	return nil
}

// writtenOutcomeProblems reports what makes the outcomes and settle entries of
// a write unusable whatever document it names. An outcome's passage may be an
// address as well as an identity, because the role cannot know the identity
// the harness will give a passage the revision adds.
func writtenOutcomeProblems(outcomes []PassageOutcome, settled []SettledEdit) []error {
	var problems []error
	if len(outcomes) > MaxOutcomeEntries {
		problems = append(problems, fmt.Errorf("outcomes has %d entries, limit is %d", len(outcomes), MaxOutcomeEntries))
	}
	if len(settled) > MaxOpenEdits {
		problems = append(problems, fmt.Errorf("settle has %d entries, limit is %d", len(settled), MaxOpenEdits))
	}
	// Size is held first and whatever else is wrong, so an entry that is too
	// long is always named as that.
	tooLong := func(label, names string) {
		if len(names) > MaxReasonBytes {
			problems = append(problems, fmt.Errorf("%s: names is %d bytes, limit is %d", label, len(names), MaxReasonBytes))
		}
	}
	check := func(label, passage string, outcome Outcome, names string) {
		if len(names) > MaxReasonBytes {
			return
		}
		shape := passage
		if strings.Contains(passage, "/") && len(passage) <= MaxPassageAddressBytes {
			shape = "p0.0"
		}
		err := passageOutcomeProblem(shape, outcome, names)
		if err == nil {
			err = namesProblem(outcome, strings.TrimSpace(names))
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s, for passage %q: %w", label, oneline.Bound(passage, passageLabelBytes), err))
		}
	}
	for index, entry := range outcomes {
		tooLong(fmt.Sprintf("outcomes[%d]", index), entry.Names)
		check(fmt.Sprintf("outcomes[%d]", index), strings.TrimSpace(entry.Passage), entry.Outcome, entry.Names)
	}
	for index, entry := range settled {
		label := fmt.Sprintf("settle[%d]", index)
		tooLong(label, entry.Names)
		switch {
		case entry.Outcome == OutcomeOpen:
			problems = append(problems, fmt.Errorf("%s, for passage %q: open is no outcome to settle an edit with; name what became of it", label, oneline.Bound(entry.Passage, passageLabelBytes)))
		case !passageID.MatchString(strings.TrimSpace(entry.Passage)):
			problems = append(problems, fmt.Errorf("%s: passage %q is not a passage's identity, which reads like p12.3", label, oneline.Bound(entry.Passage, passageLabelBytes)))
		default:
			check(label, strings.TrimSpace(entry.Passage), entry.Outcome, entry.Names)
		}
	}
	return problems
}

// passageLabelBytes bounds a passage quoted in a refusal, whatever was written.
const passageLabelBytes = 120

// ChangedPassage is one agreed passage a revision changed, added or removed:
// its identity; its address, in the new text where Added and in the text before
// otherwise; and what a refusal calls it.
type ChangedPassage struct {
	ID, At, Says string
	Added        bool
}

// named reports whether a role's name for a passage is this one's.
func (p ChangedPassage) named(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && (name == p.ID || name == p.At)
}

// changedPassages lists the agreed passages a revision changed, added or
// removed. before and after are the document's text either side of it, and
// earlier and recorded the header's passages. A document whose header held no
// identities before gains them all in one revision, so there a passage whose
// words the earlier text already had is not one the revision changed.
func changedPassages(kind Kind, earlier, recorded []PassageEntry, before, after string, revision int) []ChangedPassage {
	unchanged := map[string]bool{}
	if len(earlier) == 0 {
		had := map[string]bool{}
		for _, each := range passageTexts(kind, before) {
			if each.Agreed {
				had[each.words] = true
			}
		}
		for _, each := range passageTexts(kind, after) {
			unchanged[each.Address] = had[each.words]
		}
	}
	known, kept := map[string]string{}, map[string]bool{}
	for _, entry := range earlier {
		known[entry.ID] = entry.At
	}
	var changed []ChangedPassage
	for _, entry := range recorded {
		kept[entry.ID] = true
		switch {
		case entry.Changed != revision || unchanged[entry.At]:
		case known[entry.ID] != "":
			changed = append(changed, ChangedPassage{ID: entry.ID, At: known[entry.ID], Says: fmt.Sprintf("%s, reworded, which now reads %q", entry.ID, entry.Words)})
		default:
			changed = append(changed, ChangedPassage{ID: entry.ID, At: entry.At, Added: true, Says: fmt.Sprintf("%s, added, which reads %q", entry.At, entry.Words)})
		}
	}
	for _, entry := range earlier {
		if !kept[entry.ID] {
			changed = append(changed, ChangedPassage{ID: entry.ID, At: entry.At, Says: fmt.Sprintf("%s, removed, which read %q", entry.ID, entry.Words)})
		}
	}
	return changed
}

// replacement is what a replaced entry names, as the header records it: the
// identity of a passage of this document, given by identity or by its address
// in the new text, or the number of one of its revisions, latest at most.
func replacement(names string, latest int, passages ...[]PassageEntry) (string, error) {
	if number, err := strconv.Atoi(names); err == nil && number >= 0 && number <= latest {
		return strconv.Itoa(number), nil
	}
	for _, entries := range passages {
		for _, entry := range entries {
			if entry.ID == names || entry.At == names {
				return entry.ID, nil
			}
		}
	}
	return "", fmt.Errorf("replaced names %q, and this document has no such passage or revision", names)
}

// recordEdits records what the role says became of each agreed passage the
// document's latest revision changed: on the revision, and under open_edits for
// each edit with no outcome yet. existing is the document before the revision,
// and madeAt when the role wrote it, or zero where only the revision's own time
// is known. It refuses, naming each problem, a changed passage without exactly
// one entry and an entry that names no changed passage. A later edit of a
// passage that changes its meaning ends any earlier edit of it still open, which
// is settled as replaced by this revision (edit-outcomes, ruling 8).
//
// A creation is not an edit of anything agreed, so its passages need no entry;
// one it gives is checked and recorded like any other.
//
// impact is the role's account of what the change affects, copied onto the
// revision beside the outcomes with each changed passage named by its identity.
// What it must answer for is checked when the role writes it (AnswerProblems).
func (a *Artifact) recordEdits(existing Artifact, before, after string, entries []PassageOutcome, impact *Impact, madeAt time.Time) error {
	number, creation := a.RevisionNumber(), a.RevisionNumber() == 0
	changed := changedPassages(a.Kind, existing.Passages, a.Passages, before, after, number)
	byName := map[string]string{}
	for _, entry := range a.Passages {
		byName[entry.At] = entry.ID
	}
	isChanged := map[string]bool{}
	for _, passage := range changed {
		isChanged[passage.ID] = true
	}
	var problems []error
	said, replaces := map[string]bool{}, map[string]bool{}
	var recorded []PassageOutcome
	var opened []OpenEdit
	at := madeAt.UTC()
	if madeAt.IsZero() {
		at = latestRevision(*a).At
	}
	for _, entry := range entries {
		named := strings.TrimSpace(entry.Passage)
		entry.Names = strings.TrimSpace(entry.Names)
		entry.Passage = named
		if id, found := byName[named]; found {
			entry.Passage = id
		}
		if !isChanged[entry.Passage] {
			problems = append(problems, fmt.Errorf("outcomes has an entry for %s, and this revision did not change an agreed passage of that name", named))
			continue
		}
		if said[entry.Passage] {
			problems = append(problems, fmt.Errorf("outcomes has two entries for %s; each changed passage has exactly one", named))
			continue
		}
		said[entry.Passage] = true
		switch entry.Outcome {
		case OutcomeReplaced:
			name, err := replacement(entry.Names, number, a.Passages, existing.Passages)
			if err != nil {
				problems = append(problems, fmt.Errorf("outcomes for %s: %w", named, err))
			}
			entry.Names = name
		case OutcomeOpen:
			opened = append(opened, OpenEdit{Revision: number, Passage: entry.Passage, Next: domain.AgentRole(entry.Names), Opened: at})
		}
		replaces[entry.Passage] = entry.Outcome != OutcomeWordingOnly
		recorded = append(recorded, entry)
	}
	if impact != nil {
		account := *impact
		account.Passages = slices.Clone(impact.Passages)
		for index, entry := range account.Passages {
			at := slices.IndexFunc(changed, func(passage ChangedPassage) bool {
				return passage.ID == cmp.Or(byName[strings.TrimSpace(entry.Passage)], strings.TrimSpace(entry.Passage))
			})
			if at < 0 {
				problems = append(problems, fmt.Errorf("impact has an entry for %s, and this revision did not change an agreed passage of that name", oneline.Bound(entry.Passage, passageLabelBytes)))
				continue
			}
			account.Passages[index].Passage = changed[at].ID
		}
		a.Revisions[len(a.Revisions)-1].Impact = &account
	}
	var missing []string
	for _, passage := range changed {
		if !said[passage.ID] && !creation {
			missing = append(missing, passage.Says)
		}
	}
	if len(missing) > 0 {
		problems = append(problems, fmt.Errorf(`outcomes has no entry for these agreed passages this revision changed: %s. Write the document again with "outcomes" giving each exactly one, such as {"passage":"p12.3","outcome":"wording-only"}, naming a passage it adds by its address`, strings.Join(missing, "; ")))
	}
	if err := errors.Join(problems...); err != nil {
		return err
	}
	var still []OpenEdit
	var ended []SettledEdit
	for _, edit := range a.OpenEdits {
		if replaces[edit.Passage] {
			ended = append(ended, SettledEdit{Revision: edit.Revision, Passage: edit.Passage, Outcome: OutcomeReplaced, Names: strconv.Itoa(number)})
			continue
		}
		still = append(still, edit)
	}
	a.OpenEdits = append(still, opened...)
	a.keepSettled(ended)
	a.Revisions[len(a.Revisions)-1].Outcomes = recorded
	if len(a.OpenEdits) > MaxOpenEdits {
		return fmt.Errorf("this revision would leave %d edits open, and a document holds at most %d; settle some of them first, with the settle action or in this revision's \"settle\"", len(a.OpenEdits), MaxOpenEdits)
	}
	return nil
}

// settle records the outcome of each edit named and takes it off the open
// edits, refusing, with each problem named, an edit that is not open.
func (a *Artifact) settle(edits []SettledEdit) error {
	still := slices.Clone(a.OpenEdits)
	var problems []error
	var settled []SettledEdit
	for _, edit := range edits {
		edit.Passage, edit.Names = strings.TrimSpace(edit.Passage), strings.TrimSpace(edit.Names)
		at := slices.IndexFunc(still, func(open OpenEdit) bool {
			return open.Revision == edit.Revision && open.Passage == edit.Passage
		})
		if at < 0 {
			problems = append(problems, fmt.Errorf("settle names the edit of %s in revision %d, which is not open", edit.Passage, edit.Revision))
			continue
		}
		if edit.Outcome == OutcomeReplaced {
			name, err := replacement(edit.Names, a.RevisionNumber(), a.Passages)
			if err != nil {
				problems = append(problems, fmt.Errorf("settle for the edit of %s in revision %d: %w", edit.Passage, edit.Revision, err))
				continue
			}
			edit.Names = name
		}
		still = slices.Delete(still, at, at+1)
		settled = append(settled, edit)
	}
	if err := errors.Join(problems...); err != nil {
		return err
	}
	a.OpenEdits = still
	if len(still) == 0 {
		// None reads back from the header as none (publication.go compares them).
		a.OpenEdits = nil
	}
	a.keepSettled(settled)
	return nil
}

// keepSettled adds settled edits after the ones the header holds. Past the
// limit the oldest leave the header, so a document can always be settled; each
// stays in the file's Git history, in the header of the revision that settled it.
func (a *Artifact) keepSettled(edits []SettledEdit) {
	if len(edits) == 0 {
		return
	}
	kept := append(slices.Clone(a.Settled), edits...)
	a.Settled = kept[max(0, len(kept)-MaxOutcomeEntries):]
}

// Settle records what became of edits still open, in a revision that changes
// no text: it raises the revision number and moves neither the changed nor the
// amended line nor the count since approval, as an identity revision does.
func (s Store) Settle(role domain.AgentRole, id string, edits []SettledEdit, reason string, now time.Time) (Artifact, error) {
	recorded, body, err := s.prepareSettle(role, id, edits, reason, now)
	if err != nil {
		return Artifact{}, err
	}
	if err := s.write(recorded.Path, recorded, body); err != nil {
		return Artifact{}, err
	}
	return recorded.Short(), nil
}

func (s Store) prepareSettle(role domain.AgentRole, id string, edits []SettledEdit, reason string, now time.Time) (Artifact, string, error) {
	id = strings.TrimSpace(id)
	existing, body, err := s.loadOne(id)
	if err != nil {
		return Artifact{}, "", err
	}
	if err := Authorize(role, existing.Kind); err != nil {
		return Artifact{}, "", err
	}
	if ended, hasEnding := existing.Ended(); hasEnding {
		return Artifact{}, "", fmt.Errorf("artifact %q was %s on %s and is not revised afterwards: %s", id, ended.Action, ended.At.UTC().Format(time.RFC3339), ended.Reason)
	}
	settled := existing
	if err := settled.settle(edits); err != nil {
		return Artifact{}, "", fmt.Errorf("artifact %q: %w", id, err)
	}
	settled.Revisions = append(slices.Clone(existing.Revisions), Revision{Action: ActionSettled, By: role, At: now.UTC(), Reason: strings.TrimSpace(reason)})
	if err := settled.changeEvidence(existing, nil, edits); err != nil {
		return Artifact{}, "", fmt.Errorf("artifact %q: %w", id, err)
	}
	if err := settled.Validate(); err != nil {
		return Artifact{}, "", err
	}
	return settled, body, nil
}

// OutcomeBytes is about what these entries take in a saved record, which
// bounds the room its documents may have.
func OutcomeBytes(outcomes []PassageOutcome, settled []SettledEdit) int {
	total := 0
	for _, entry := range outcomes {
		total += len(entry.Passage) + len(entry.Outcome) + len(entry.Names)
	}
	for _, entry := range settled {
		total += len(entry.Passage) + len(entry.Outcome) + len(entry.Names)
	}
	return total
}
