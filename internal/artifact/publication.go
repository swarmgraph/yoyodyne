package artifact

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// ConfirmedDocument is the immutable candidate the harness confirmed or the
// operator approved, its last revision carrying that approval. Content
// includes generated metadata and the owner's prose; Before names the file it
// replaces so a later target cannot silently overwrite another revision.
//
// From is set only on a retire: the file the document moves from, which the
// run publishing it removes as it writes Content at the artifact's path in the
// history folder. Before is then the identity of the file at From.
type ConfirmedDocument struct {
	Artifact Artifact `json:"artifact"`
	Content  string   `json:"content"`
	Before   string   `json:"before,omitempty"`
	From     string   `json:"from,omitempty"`
	// Settle is set only on a revision that only settles open edits. Such a
	// candidate carries no approval of its own: it changes nothing anybody
	// approved, and an approval of it would read as one of the text.
	Settle *Settlement `json:"settle,omitempty"`
}

// WrittenRevision is the revision the candidate records: the settling one for
// a candidate that only settles open edits, which a short header keeps no line
// for, and otherwise the latest the header holds.
func (d ConfirmedDocument) WrittenRevision() (Revision, bool) {
	if d.Settle != nil {
		return d.Settle.Revision, true
	}
	return d.Artifact.LatestRevision()
}

// Source is the file Before names: the file a retire moves from, and the
// artifact's own path for every other write.
func (d ConfirmedDocument) Source() string {
	if d.From != "" {
		return d.From
	}
	return d.Artifact.Path
}

// Changes is every file publishing the document changes, in sorted order: the
// file a retire moves from and the file it moves to, or the one file any
// other write lands.
func (d ConfirmedDocument) Changes() []string {
	if d.From == "" {
		return []string{d.Artifact.Path}
	}
	changes := []string{d.From, d.Artifact.Path}
	if changes[1] < changes[0] {
		changes[0], changes[1] = changes[1], changes[0]
	}
	return changes
}

func DocumentIdentity(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// PrepareConfirmation checks ownership and policy and renders the candidate
// without writing into the primary checkout. A false result retains the human
// confirmation path.
//
// A document of the product's intent answers to no approval setting. What makes
// a document product intent is the setting that governs it rather than its kind:
// the brief, the goals, the non-goals, the operating rules, and anything else
// filed in the specification home. One whose revision — a creation or an
// amendment — the Lead Product Manager recorded as consistent with intent,
// naming the work item that directed it, is approved as hers, because the
// operator's ruling of 2026-09-26 delegated that decision to her; it is not put
// to the operator however approvals.goals or approvals.brief is set. Any other
// revision of one, marked fundamental or not marked at all, is the operator's,
// however those settings are set: an automatic setting is not a way to approve a
// change of what the goals admit without him. Nor is the mark, where it cannot
// be right: creating the goals or the brief, a revision of either that adds or
// removes a goal, and a revision of either that was not approved as it stood
// before it, are his however they are marked (markOverruled).
func (s Store) PrepareConfirmation(role domain.AgentRole, write Write, policy Policy, reason string, now time.Time) (ConfirmedDocument, bool, error) {
	if isInvariant, err := s.writesInvariant(write); err != nil {
		return ConfirmedDocument{}, false, err
	} else if isInvariant {
		prepared, err := s.prepareInvariant(role, write, now)
		if err != nil {
			return ConfirmedDocument{}, false, err
		}
		name, mode, governed := policy.Setting(KindInvariant)
		if !governed || mode != domain.ApprovalAutomatic {
			return ConfirmedDocument{}, false, nil
		}
		confirmed, err := s.invariantCandidate(prepared, Approval{By: ApproverHarness, Policy: name, At: now.UTC(), Reason: reason})
		return confirmed, err == nil, err
	}
	recorded, body, from, err := s.prepareCandidate(role, write, now)
	if err != nil {
		return ConfirmedDocument{}, false, err
	}
	// What became of an edit is its owning role's to say whatever the approval
	// settings are, so nobody is asked about a settle.
	if write.Action == WriteSettle {
		confirmed, err := s.settleCandidate(write, recorded, body)
		return confirmed, err == nil, err
	}
	// A revision that asks the owner a question is confirmed only by his answer,
	// whatever its kind's setting is and however it is marked (impact.go).
	if write.Impact.Asked() != nil {
		return ConfirmedDocument{}, false, nil
	}
	// The overview's first real version waits on the operator whatever the
	// designs setting says, once: its creation, or the first revision of the
	// page setup wrote. Every revision after it follows that setting (overview.go).
	if recorded.Kind == KindOverview {
		waits, err := s.OverviewWaitsForOwner(write)
		if err != nil {
			return ConfirmedDocument{}, false, err
		}
		if waits {
			return ConfirmedDocument{}, false, nil
		}
	}
	// A retire is governed by where the document was filed, not where it is
	// going: a goals document retired into the history folder is still the
	// product's intent ending.
	governing := recorded
	if from != "" {
		governing.Path = from
	}
	name, mode, governed := policy.SettingFor(governing)
	if IntentPolicy(name) {
		revision := recorded.RevisionNumber()
		overruled, err := s.markOverruled(role, write, recorded, body)
		if err != nil {
			return ConfirmedDocument{}, false, err
		}
		if overruled != "" {
			return ConfirmedDocument{}, false, nil
		}
		recorded.Approvals = append(recorded.Approvals, Approval{Revision: revision, By: ApproverProductManager, At: now.UTC(), Reason: DelegatedApprovalReason(latestRevision(recorded))})
		confirmed, err := s.renderCandidate(recorded, body, from)
		if err != nil {
			return ConfirmedDocument{}, false, err
		}
		return confirmed, true, nil
	}
	if !governed || mode != domain.ApprovalAutomatic {
		return ConfirmedDocument{}, false, nil
	}
	recorded.Approvals = append(recorded.Approvals, Approval{Revision: recorded.RevisionNumber(), By: ApproverHarness, Policy: name, At: now.UTC(), Reason: reason})
	confirmed, err := s.renderCandidate(recorded, body, from)
	if err != nil {
		return ConfirmedDocument{}, false, err
	}
	return confirmed, true, nil
}

// ConsistentMarkOverruled says why a write its owner marked consistent with
// intent waits for the operator however it is marked, in a clause a person
// reads: it creates the goals or the brief, adds or removes a goal, or revises
// one of them that was not approved as it stood. It is
// empty for any other write, including one held back only because its own
// record is short — no directing item named, say — which is the owner's to put
// right rather than the operator's to decide, and which is handed back to her
// (UnnamedConsistentMark) rather than left waiting. It is offered apart from
// PrepareConfirmation so whoever is left waiting can be told why.
func (s Store) ConsistentMarkOverruled(role domain.AgentRole, write Write, now time.Time) (string, error) {
	if write.Intent != IntentConsistent {
		return "", nil
	}
	if isInvariant, err := s.writesInvariant(write); err != nil || isInvariant {
		return "", err
	}
	recorded, body, _, err := s.prepareCandidate(role, write, now)
	if err != nil {
		return "", err
	}
	if !IntentKind(recorded.Kind) {
		return "", nil
	}
	return s.goalsChanged(write, recorded, body)
}

// UnnamedConsistentMark says, in a sentence its writer reads, why a revision of
// the product's intent marked consistent with it is refused back to its writer:
// its reason does not open with a work item (DirectingItem), and that is the only
// thing keeping it from being approved as the Lead Product Manager's. It is
// empty for every other write: one not marked consistent, one that is not a
// creation or an amendment of the product's intent, one some other part of its
// record leaves the operator's (Rewording), and one that is his whatever it is
// marked (goalsChanged), which waits for him and is told as
// ConsistentMarkOverruled says.
//
// Such a revision is handed back rather than left waiting because the gap is in
// its writer's record, which only she can put right; left waiting, the operator
// would be asked to approve a change that was hers to approve.
func (s Store) UnnamedConsistentMark(role domain.AgentRole, write Write, now time.Time) (string, error) {
	if write.Intent != IntentConsistent || write.Action == WriteRetire {
		return "", nil
	}
	if isInvariant, err := s.writesInvariant(write); err != nil || isInvariant {
		return "", err
	}
	recorded, body, _, err := s.prepareCandidate(role, write, now)
	if err != nil {
		return "", err
	}
	revision := latestRevision(recorded)
	if _, named := DirectingItem(revision.Reason); named {
		return "", nil
	}
	if delegated, _ := recorded.rewordingApartFromItem(revision); !delegated || role != domain.RoleProductManager {
		return "", nil
	}
	if changed, err := s.goalsChanged(write, recorded, body); err != nil || changed != "" {
		return "", err
	}
	return fmt.Sprintf("it is marked consistent with intent, and %s, so the harness cannot approve it as the %s's and would otherwise leave it waiting for the operator. Its reason must open with the identifier of the work item that directed it, followed by a colon; write it again with that reason",
		unnamedItemReason, domain.RoleProductManager.Title()), nil
}

// markOverruled is why a prepared revision of the product's intent is not the
// Lead Product Manager's to approve, or empty where it is: a record short of
// what makes it hers (Rewording), or a change to the goals no mark can make hers
// (goalsChanged).
func (s Store) markOverruled(role domain.AgentRole, write Write, recorded Artifact, body string) (string, error) {
	revision := latestRevision(recorded)
	if delegated, why := recorded.Rewording(revision); !delegated {
		return why, nil
	}
	if role != domain.RoleProductManager {
		return fmt.Sprintf("it was written by the %s, and only the %s's own change is approved as hers", role.Title(), domain.RoleProductManager.Title()), nil
	}
	return s.goalsChanged(write, recorded, body)
}

// goalsChanged says why a creation or revision of a document that states goals
// is the operator's whatever it is marked, or is empty where it is not one of
// those: creating the goals or the brief, and a revision that adds or removes a
// goal, change what the goals admit by definition; and a revision of a document
// that was not approved as it stood before it (Artifact.DelegatedAt) would make
// goals the operator never approved read as approved.
//
// The write's own action is read as well as the revision's, because a creation
// that was already transcribed by hand is recorded as an amendment of the copy
// on disk (prepareCandidate), and that copy is one the operator has not
// approved either.
func (s Store) goalsChanged(write Write, recorded Artifact, body string) (string, error) {
	if !StatesGoals(recorded.Kind) {
		return "", nil
	}
	if write.Action == WriteCreate || latestRevision(recorded).Action == ActionCreated {
		return createdGoalsReason(recorded.Kind), nil
	}
	_, before, err := s.loadOne(recorded.ID)
	if err != nil {
		return "", err
	}
	if change := GoalChange(before, body); change != "" {
		return change + ", and adding or removing a goal changes what the goals admit, so it is the operator's to approve whatever it is marked", nil
	}
	if !recorded.StoodApproved(recorded.RevisionNumber()) {
		return unapprovedGoalsReason(recorded.Kind), nil
	}
	return "", nil
}

// PrepareApproval renders the candidate an operator approved, with their
// approval recorded against the revision it produces, without writing into the
// primary checkout. It is PrepareConfirmation for a document a person decided
// rather than a policy, so it answers to no approval setting: the operator may
// approve any revision its owner may write, a change of fundamental intent
// included. The candidate lands the way a confirmed one does, through a reviewed
// run, so an approval never leaves the checkout holding a change nobody
// committed.
func (s Store) PrepareApproval(role domain.AgentRole, write Write, reason string, now time.Time) (ConfirmedDocument, error) {
	if strings.TrimSpace(reason) == "" {
		return ConfirmedDocument{}, fmt.Errorf("approving artifact %q needs a reason saying how the approval was given", strings.TrimSpace(write.ID))
	}
	if isInvariant, err := s.writesInvariant(write); err != nil {
		return ConfirmedDocument{}, err
	} else if isInvariant {
		prepared, err := s.prepareInvariant(role, write, now)
		if err != nil {
			return ConfirmedDocument{}, err
		}
		return s.invariantCandidate(prepared, Approval{By: ApproverOperator, At: now.UTC(), Reason: strings.TrimSpace(reason)})
	}
	recorded, body, from, err := s.prepareCandidate(role, write, now)
	if err != nil {
		return ConfirmedDocument{}, err
	}
	if write.Action == WriteSettle {
		return s.settleCandidate(write, recorded, body)
	}
	recorded.Approvals = append(recorded.Approvals, Approval{Revision: recorded.RevisionNumber(), By: ApproverOperator, At: now.UTC(), Reason: strings.TrimSpace(reason)})
	return s.renderCandidate(recorded, body, from)
}

// settleCandidate is the candidate a settle publishes, carrying no approval.
func (s Store) settleCandidate(write Write, recorded Artifact, body string) (ConfirmedDocument, error) {
	confirmed, err := s.renderCandidate(recorded, body, "")
	if err != nil {
		return ConfirmedDocument{}, err
	}
	confirmed.Settle = &Settlement{Revision: latestRevision(recorded), Edits: write.Settle}
	return confirmed, nil
}

// prepareCandidate checks the role's authority over a write and records the
// revision it would make, returning the document, its body and, for a retire,
// the file it moves from, without writing any of them.
func (s Store) prepareCandidate(role domain.AgentRole, write Write, now time.Time) (Artifact, string, string, error) {
	if err := s.CheckWrite(role, write); err != nil {
		// An older waiting creation can already have been transcribed by hand.
		// Only the same owner-authored document can be confirmed in that case;
		// different content must return to its owner rather than be overwritten.
		if write.Action != WriteCreate {
			return Artifact{}, "", "", err
		}
		set, loadErr := s.Load()
		if loadErr != nil {
			return Artifact{}, "", "", loadErr
		}
		existing, found := set.Find(write.ID)
		if !found || existing.Kind != write.Kind || existing.Title != write.Title || path.Dir(existing.Path) != path.Clean(write.Directory) || !reflect.DeepEqual(existing.Supports, trimmedList(write.Supports)) {
			return Artifact{}, "", "", err
		}
		_, body, readErr := s.loadOne(existing.ID)
		if readErr != nil || strings.TrimSpace(body) != strings.TrimSpace(write.Body) {
			return Artifact{}, "", "", err
		}
		write.Action, write.Kind, write.Directory = WriteRevise, "", ""
		if err := s.CheckWrite(role, write); err != nil {
			return Artifact{}, "", "", err
		}
	}
	var recorded Artifact
	var err error
	body := write.Body
	switch write.Action {
	case WriteCreate:
		recorded, _, err = s.prepareCreate(role, write.Draft(), now)
	case WriteRetire:
		return s.prepareRetire(role, write.ID, write.Reason, now)
	case WriteSettle:
		recorded, body, err = s.prepareSettle(role, write.ID, write.Settle, write.Reason, now)
	default:
		var amended string
		recorded, amended, err = s.prepareAmend(role, write.ID, write.Amendment(), now)
		// A section revision is the document as the checkout holds it with one
		// section replaced, which only the store's splice knows; a whole revision
		// is the owner's body exactly as written.
		if strings.TrimSpace(write.Section) != "" {
			body = amended
		}
	}
	if err != nil {
		return Artifact{}, "", "", err
	}
	return recorded, body, "", nil
}

// renderCandidate is the file a prepared document with its approval recorded
// would be, bound to the file it replaces: the file at its own path, or, for a
// retire, the file at from that it moves.
func (s Store) renderCandidate(recorded Artifact, body, from string) (ConfirmedDocument, error) {
	if err := recorded.Validate(); err != nil {
		return ConfirmedDocument{}, err
	}
	body, err := s.withPartOf(recorded, body)
	if err != nil {
		return ConfirmedDocument{}, err
	}
	content, err := render(recorded, body)
	if err != nil {
		return ConfirmedDocument{}, err
	}
	if len(content) > MaxFileBytes {
		return ConfirmedDocument{}, fmt.Errorf("artifact %q would be a file of %d bytes, its header and the outcomes in it included, and the limit is %d", recorded.ID, len(content), MaxFileBytes)
	}
	confirmed := ConfirmedDocument{Artifact: recorded.Short(), Content: content, From: from}
	prior, err := os.ReadFile(filepath.Join(s.RepositoryRoot, confirmed.Source()))
	if err == nil {
		confirmed.Before = DocumentIdentity(prior)
	} else if !errors.Is(err, os.ErrNotExist) {
		return ConfirmedDocument{}, err
	}
	return confirmed, nil
}

// DelegatedApprovalReason is the reason the Lead Product Manager's approval of
// a revision records: the work item that directed it first, so the approval
// names it the way her revision does, then whose decision it was and why it was
// hers. The reason given for a harness confirmation is not carried into it,
// because it says the approval came from a setting, which this one did not.
func DelegatedApprovalReason(revision Revision) string {
	item, _ := DirectingItem(revision.Reason)
	change := "amendment"
	switch revision.Action {
	case ActionCreated:
		change = "creation"
	case ActionPlaced:
		change = "placement"
	}
	return fmt.Sprintf("%s - approved by the %s, who recorded this %s as consistent with intent; a change consistent with the goals is hers to approve under the operator's ruling of 2026-09-26, so he was not asked",
		item, domain.RoleProductManager.Title(), change)
}

// OperatorApproved reports a candidate the operator approved, rather than one
// the harness confirmed under an automatic approval setting.
func (d ConfirmedDocument) OperatorApproved() bool {
	approval, ok := d.Artifact.LatestApproval()
	return ok && d.Settle == nil && approval.By == ApproverOperator
}

// ProductManagerApproved reports a candidate the Lead Product Manager approved
// as a change consistent with intent, which the operator delegated to her.
func (d ConfirmedDocument) ProductManagerApproved() bool {
	approval, ok := d.Artifact.LatestApproval()
	return ok && d.Settle == nil && approval.By == ApproverProductManager
}

// Decided reports a candidate whose approval is somebody's decision rather than
// a setting's: the operator's, the Lead Product Manager's under the authority he
// delegated to her, or an owning role's settling of its own open edits. Such a candidate answers to no approval setting, and goes
// through a reviewed run whatever the integration setting, left for the
// operator to merge where integration is not automatic.
func (d ConfirmedDocument) Decided() bool {
	return d.Settle != nil || d.OperatorApproved() || d.ProductManagerApproved()
}

// IntentPolicy reports whether an approval setting governs the product's
// intent. A document it governs is confirmed by policy only on its owner's
// recorded claim that the revision leaves fundamental intent unchanged.
func IntentPolicy(name string) bool {
	return name == "approvals.goals" || name == "approvals.brief"
}

// IntentKind reports whether a kind is product intent wherever it is filed.
func IntentKind(kind Kind) bool {
	switch kind {
	case KindBrief, KindGoals, KindNonGoals, KindRules:
		return true
	}
	return false
}

// ConsistentIntentClaim reports whether a revision is a creation, an
// amendment or a placement its owner recorded as consistent with intent, directed by a work
// item.
func ConsistentIntentClaim(revision Revision) bool {
	_, directed := DirectingItem(revision.Reason)
	return carriesIntent(revision.Action) && revision.Intent == IntentConsistent && directed
}

// Validate checks that the saved bytes and saved identity describe one file.
func (d ConfirmedDocument) Validate() error {
	var problems []error
	if len(d.Content) > MaxFileBytes {
		problems = append(problems, errors.New("confirmed content exceeds the artifact file limit"))
	}
	if d.Before != "" {
		decoded, err := hex.DecodeString(d.Before)
		if err != nil || len(decoded) != sha256.Size {
			problems = append(problems, errors.New("confirmed document has an invalid prior content identity"))
		}
	}
	if err := d.Artifact.Validate(); err != nil {
		problems = append(problems, err)
	}
	if d.Settle != nil {
		if d.Settle.Revision.Action != ActionSettled || len(d.Settle.Edits) == 0 || d.Before == "" || d.From != "" {
			problems = append(problems, errors.New("a document that only settles open edits names them and the file it revises"))
		}
		problems = append(problems, d.Settle.Revision.Validate())
		problems = append(problems, writtenOutcomeProblems(nil, d.Settle.Edits)...)
	}
	if err := errors.Join(problems...); err != nil {
		return err
	}
	if d.Artifact.Kind == KindInvariant {
		// An invariant's file keeps its own directory's form, and its approval is
		// kept on this candidate rather than in the file; see invariantwrite.go.
		if err := d.invariantContentProblem(); err != nil {
			return err
		}
	} else {
		parsed, err := parse(d.Content)
		if err != nil {
			return err
		}
		parsed.Path = d.Artifact.Path
		if !reflect.DeepEqual(parsed, d.Artifact) {
			return errors.New("confirmed content and artifact identity disagree")
		}
	}
	if path.Clean(d.Artifact.Path) != d.Artifact.Path || strings.HasPrefix(d.Artifact.Path, "../") || path.IsAbs(d.Artifact.Path) || path.Base(d.Artifact.Path) != d.Artifact.ID+".md" {
		return errors.New("confirmed document has an invalid path")
	}
	if d.From != "" {
		switch {
		case path.Clean(d.From) != d.From || strings.HasPrefix(d.From, "../") || path.IsAbs(d.From) || path.Base(d.From) != d.Artifact.ID+".md" || d.From == d.Artifact.Path:
			return errors.New("confirmed retire moves from an invalid path")
		case d.Artifact.Status != StatusRetired || d.Before == "":
			return errors.New("only a retired document moves, and it moves from a file that exists")
		}
	}
	if d.Settle != nil {
		return nil
	}
	approval, ok := d.Artifact.LatestApproval()
	if !ok || !approval.By.Valid() || approval.Revision != d.Artifact.RevisionNumber() {
		return errors.New("confirmed document needs the operator's or the Lead Product Manager's approval, or the harness's confirmation, for its last revision")
	}
	if approval.By == ApproverHarness && IntentKind(d.Artifact.Kind) && !IntentPolicy(approval.Policy) {
		return fmt.Errorf("a %s document is product intent and cannot be confirmed under %s", d.Artifact.Kind, approval.Policy)
	}
	return nil
}

// CheckedAgainst is the confirmed document with checked_at set to commit, the
// target branch commit the run publishing it started from. The run calls it
// as it builds the document's commit, so a role never writes a commit id and
// the store that keeps a waiting document never needs to know the target
// branch. It changes nothing for a document that covers no code, for an
// invariant, whose file keeps its own form, or for one already checked at
// commit, and reports whether it changed anything.
//
// If a landing between the run's start and its merge changed a covered path,
// the document shows as behind the code, which is the safe way to be wrong.
func (d ConfirmedDocument) CheckedAgainst(commit string) (ConfirmedDocument, bool, error) {
	if d.Artifact.Kind == KindInvariant || len(d.Artifact.Covers) == 0 || d.Artifact.CheckedAt == commit {
		return d, false, nil
	}
	if !commitID.MatchString(commit) {
		return d, false, fmt.Errorf("document %s is checked against a full commit id, and %q is not one", d.Artifact.ID, commit)
	}
	_, body, err := splitDocument(d.Content)
	if err != nil {
		return d, false, fmt.Errorf("read the confirmed document %s: %w", d.Artifact.ID, err)
	}
	checked := d.Artifact
	checked.CheckedAt = commit
	content, err := render(checked, body)
	if err != nil {
		return d, false, err
	}
	if len(content) > MaxFileBytes {
		return d, false, fmt.Errorf("confirmed document exceeds %d bytes", MaxFileBytes)
	}
	stamped := d
	stamped.Artifact, stamped.Content = checked, content
	if err := stamped.Validate(); err != nil {
		return d, false, err
	}
	return stamped, true, nil
}

// LandedAsConfirmed reports whether landed is the confirmed document's
// content, allowing for the one difference its publishing run makes: the
// commit it records as checked_at (CheckedAgainst). Anything else that
// differs is another form of the document.
func LandedAsConfirmed(landed []byte, confirmed string) bool {
	if strings.TrimSpace(string(landed)) == strings.TrimSpace(confirmed) {
		return true
	}
	expected, err := parse(confirmed)
	if err != nil || len(expected.Covers) == 0 {
		return false
	}
	found, err := parse(string(landed))
	if err != nil || found.CheckedAt == expected.CheckedAt {
		return false
	}
	_, body, err := splitDocument(string(landed))
	if err != nil {
		return false
	}
	found.CheckedAt = expected.CheckedAt
	unstamped, err := render(found, body)
	return err == nil && strings.TrimSpace(unstamped) == strings.TrimSpace(confirmed)
}
