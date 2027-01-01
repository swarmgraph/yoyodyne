package artifact

// The operator's approval of a document, recorded against the revision it was
// given for.
//
// An approval given in conversation is a fact about a person that nothing on
// disk holds. Everything downstream of the goals then has to treat an approved
// goal and a draft one as the same document, because they are the same document:
// the only difference between them lived in a chat log nobody reads
// programmatically. Recording it is what makes the difference readable, and
// recording it against a revision is what keeps it honest — an approval that
// named only the artifact would still read as current after the document was
// rewritten underneath it, which is the failure this exists to prevent.
//
// So an approval names the revision it was given for, the revision log is
// append-only, and an index into it always means the same change. An artifact
// amended after its approval is therefore distinguishable from one still
// approved, by arithmetic rather than by judgement: a revision that changed what
// the document says, and that the operator did not delegate, was recorded after
// the approved one. A revision that only gave its goals identifiers is not one
// of those (see identity.go), because it changed nothing the operator was asked
// to agree to. The one judgement in it is the owning role's, recorded on the
// revision itself: a change to the product's intent the Lead Product Manager
// records as consistent with intent is delegated, and the approval stands
// through it (see rewording.go).
//
// # What this deliberately does not do
//
// Nothing here moves a gate. An unapproved artifact still loads, still governs
// what is downstream of it, and stops nothing; an amendment after approval does
// not retire the document, change its status, or refuse anything. Approval and
// lifecycle status are kept apart on purpose — the status says what the document
// is to the product, and the approval says what the operator agreed to and
// when — because a record that silently deactivated a document the moment its
// owner corrected a sentence would be a gate nobody asked this to add.
//
// What reads this record can now make one thing turn on it. A project that has
// set `approvals.work_items` to automatic admits work to the queue without
// asking the operator where it traces to a goal an approved goals document
// states, so there an unapproved or amended-since goals document is one nothing
// is admitted under and the operator is asked per item instead. That gate lives
// where admission happens rather than here, it is off until a project turns it
// on, and this package still refuses nothing: what it does is answer, honestly,
// the question that gate asks.
//
// Who approves is not a role. Every artifact is drafted by the role that owns
// it, so an approval a role could record would be that role approving its own
// document; approval of what the product is for is the operator's, and it is
// recorded as theirs. That is also why recording one does not go through
// Authorize, which is the boundary between roles: the operator is not one of
// them, and holding the operator to a role's ownership would be the wrong
// boundary in the wrong direction. There are two other approvers. The harness
// records a confirmation only where the project's approval policy for a
// document outside the product's intent is automatic, naming that policy on the
// record. The Lead Product Manager is recorded as approving a document of the
// product's intent only where she wrote it herself and recorded it as
// consistent with intent, naming the work item that directed it: that is a
// decision the operator's ruling of 2026-09-26 made hers, so it is recorded as
// hers rather than as the operator's or as a policy's, and her approval names
// the revision it was given for and must be one that claim is on (see
// rewording.go and publication.go). Nobody but the operator approves a change
// of fundamental intent.
//
// What requires approval at all is the project's decision rather than this
// package's. Policy carries the `approvals` configuration into the terms this
// package thinks in, so what needs approving is what the configuration says
// needs approving.

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// Approver names the person who approved intent, the Lead Product Manager where
// she approved a change the operator delegated to her, or the harness that
// confirmed a document under the project's automatic approval policy.
type Approver string

// ApproverOperator is the person the harness works for.
const ApproverOperator Approver = "operator"

// ApproverHarness confirms a revision under an automatic approval policy.
const ApproverHarness Approver = "harness"

// ApproverProductManager is the Lead Product Manager approving a change to the
// product's intent she recorded as consistent with it. It is spelled as her
// role is, so the record names her the way every revision she makes does.
const ApproverProductManager = Approver(domain.RoleProductManager)

func (a Approver) Valid() bool {
	return a == ApproverOperator || a == ApproverHarness || a == ApproverProductManager
}

// Title is how an approver is named to a person.
func (a Approver) Title() string {
	if a == ApproverProductManager {
		return domain.RoleProductManager.Title()
	}
	return string(a)
}

// Approval is one recorded approval: which revision of the document was
// approved, who approved it, when, and how the approval was given.
type Approval struct {
	// Revision is the index into the artifact's revision log that was approved.
	// It is an index rather than a copy of the revision because the log is
	// append-only: an index names one change for good, and a copy could disagree
	// with the entry it claims to be.
	Policy   string   `yaml:"policy,omitempty" json:"policy,omitempty"`
	Revision int      `yaml:"revision" json:"revision"`
	By       Approver `yaml:"by" json:"by"`
	// At is when the approval was recorded. That is usually when it was given and
	// is not always — an approval given in conversation is recorded afterwards —
	// so this is the time the harness can honestly attest to, and when it was
	// actually given belongs in the reason, where a person says it.
	At time.Time `yaml:"at" json:"at"`
	// Reason is how the approval was given and what it covered — the conversation
	// it was given in, the amendment it was given for. It is required, for the
	// same reason a revision's is: a reader must be able to trace confirmation
	// to either a person's decision or the automatic policy that authorized it.
	Reason string `yaml:"reason" json:"reason"`
}

// Validate reports every contract violation in the approval at once. Whether
// the revision it names exists is checked by the artifact, which is the only
// thing that holds the log the index points into.
func (a Approval) Validate() error {
	var problems []error
	if a.Revision < 0 {
		problems = append(problems, fmt.Errorf("revision %d is not an index into a revision log", a.Revision))
	}
	if !a.By.Valid() {
		problems = append(problems, fmt.Errorf("by %q must name the operator, the harness, or the %s", a.By, ApproverProductManager))
	}
	if a.By == ApproverProductManager {
		if a.Policy != "" {
			problems = append(problems, errors.New("the Lead Product Manager's approval is her decision rather than a policy's, and names none"))
		}
		if _, named := DirectingItem(a.Reason); !named {
			problems = append(problems, errors.New("the Lead Product Manager's approval must open its reason with the work item that directed the change"))
		}
	}
	if a.By == ApproverHarness && a.Policy != "approvals.designs" && a.Policy != "approvals.goals" && a.Policy != "approvals.brief" {
		problems = append(problems, errors.New("harness confirmation requires a named approvals policy"))
	}
	if a.At.IsZero() {
		problems = append(problems, errors.New("at is required"))
	}
	switch reason := strings.TrimSpace(a.Reason); {
	case reason == "":
		problems = append(problems, errors.New("reason is required, saying how the approval was given"))
	case len(reason) > MaxReasonBytes:
		problems = append(problems, fmt.Errorf("reason is %d bytes, limit is %d", len(reason), MaxReasonBytes))
	}
	return errors.Join(problems...)
}

// ApprovalState is what a document's approval amounts to as it now stands. The
// three are separated because they are three different things to do: get the
// operator's approval, get it again for what changed, or nothing.
type ApprovalState string

const (
	// ApprovalUnapproved records no approval at all.
	ApprovalUnapproved ApprovalState = "unapproved"
	// ApprovalApproved is approved as it stands: the last revision recorded is the
	// one the operator approved, or one the Lead Product Manager approved under
	// the authority the operator delegated to her.
	ApprovalApproved ApprovalState = "approved"
	// ApprovalAmended was approved and has been amended since. The approval still
	// stands for what it was given for, and the document as it now reads is not
	// what was approved.
	ApprovalAmended ApprovalState = "amended"
)

// LatestApproval returns the most recent approval recorded against an artifact,
// and whether it has one. Approvals are recorded in the order they were given
// and each names a later revision than the one before it, so the last one this
// copy holds is the current one, and a short header's approved line where it
// holds none of its own.
func (a Artifact) LatestApproval() (Approval, bool) {
	if len(a.Approvals) > 0 {
		return a.Approvals[len(a.Approvals)-1], true
	}
	if a.Base != nil && a.Base.Approved != nil {
		return *a.Base.Approved, true
	}
	return Approval{}, false
}

// ApprovalState reports whether the document as it now stands is what the
// operator approved.
//
// A revision that changed only goal identities does not count against the
// approval. It changed no goal's words, so the intent the operator agreed to is
// the intent the document still states, and reading it as amended-since would
// put every admission under the document back to the operator over a change to
// nothing they were asked about.
//
// Nor does a rewording the Lead Product Manager recorded as consistent with
// intent (see rewording.go). The goals admit and refuse the same work after it
// as before, which is what the operator approved, and reading it as
// amended-since would put every admission under the document back to the
// operator over a decision the operator's ruling of 2026-09-26 delegated.
func (a Artifact) ApprovalState() ApprovalState {
	if _, approved := a.LatestApproval(); !approved {
		return ApprovalUnapproved
	}
	if a.RevisionsSinceApproval() == 0 {
		return ApprovalApproved
	}
	return ApprovalAmended
}

// RevisionsSinceApproval counts the revisions recorded after the approved one
// that changed what the document says and that the operator did not delegate,
// which is how much of it has moved since the operator saw it. Identity
// revisions and delegated rewordings are not counted, for the reasons
// ApprovalState gives. It is zero for an artifact that is approved as it stands
// and for one that was never approved, because in neither case is there an
// approval something has drifted from. A short header records the count as its
// since line, and the revisions recorded on top of it add to that.
func (a Artifact) RevisionsSinceApproval() int {
	summary, _ := a.Summary()
	if summary.Approved == nil {
		return 0
	}
	return summary.Since
}

// DelegatedAt is Rewording for the revision with this number, with one more
// condition on a document that states goals: the document as it stood before
// the revision was approved. A rewording of goals the operator never approved,
// or has not approved since they last changed, would otherwise be approved as
// hers, and that approval would make every goal the document states read as
// approved, including ones he never saw.
func (a Artifact) DelegatedAt(index int) (bool, string) {
	revision, held := a.RevisionAt(index)
	if !held {
		return false, fmt.Sprintf("revision %d is not held in the document's header, so nothing shows it was a rewording", index)
	}
	if delegated, why := a.Rewording(revision); !delegated {
		return false, why
	}
	if StatesGoals(a.Kind) && !a.StoodApproved(index) {
		return false, unapprovedGoalsReason(a.Kind)
	}
	return true, ""
}

// StoodApproved reports whether the document as it stood before the revision
// with this number was approved as it stood: an approval recorded, and no
// revision since it that counts against it. It reads a short header's approved
// and since lines for what came before the revisions this copy holds.
func (a Artifact) StoodApproved(index int) bool {
	if index < a.firstHeld() {
		return false
	}
	before, _ := a.fold(index)
	return before.Approved != nil && before.Since == 0
}

// RewordingsSinceApproval returns the delegated rewordings this copy holds
// recorded after the approved revision: what the Lead Product Manager changed
// under the operator's approval without asking again, which a surface names so
// the approval standing through them is visible rather than silent. Of what a
// short header records, its amended and changed lines are named where they
// are rewordings made after the approval was recorded; any earlier one is in
// the file's Git history.
func (a Artifact) RewordingsSinceApproval() []Revision {
	latest, approved := a.LatestApproval()
	if !approved {
		return nil
	}
	var rewordings []Revision
	if base := a.Base; base != nil && base.Approved != nil && len(a.Approvals) == 0 && base.Since == 0 {
		for _, said := range a.SaidRevisions()[:len(a.SaidRevisions())-len(a.Revisions)] {
			if delegated, _ := a.Rewording(said); delegated && said.At.After(base.Approved.At) {
				rewordings = append(rewordings, said)
			}
		}
	}
	for number := latest.Revision + 1; number <= a.RevisionNumber(); number++ {
		if delegated, _ := a.DelegatedAt(number); delegated {
			revision, _ := a.RevisionAt(number)
			rewordings = append(rewordings, revision)
		}
	}
	return rewordings
}

// unapprovedGoalsReason is why a revision marked consistent with intent of a
// document that states goals is the operator's when the document was not
// approved as it stood before it.
func unapprovedGoalsReason(kind Kind) string {
	what := "goals document"
	if kind == KindBrief {
		what = "brief"
	}
	return fmt.Sprintf("the %s as it stood before it was not approved, so approving it as consistent with intent would make goals the operator never approved read as approved, and it is the operator's to approve whatever it is marked", what)
}

// approvalProblems reports what makes a recorded approval unusable: one that
// names a revision the artifact does not have, and one recorded out of order.
// Both are refusals rather than reports, unlike a revision recorded under the
// wrong role: an approval that points nowhere says nothing about the document
// at all, and reading it as an approval would be worse than reading it as
// missing.
func (a Artifact) approvalProblems() []error {
	var problems []error
	previous := -1
	if a.Base != nil && a.Base.Approved != nil {
		previous = a.Base.Approved.Revision
		// Her approval of the revision the header names as its latest is of
		// its changed line where it was recorded with it: an identity revision
		// is never approved. A placement she approved is recorded after the
		// changed line, which no longer shows it, and was checked when it was
		// recorded, as a revision a short header no longer holds is below.
		if approved := a.Base.Approved; approved.By == ApproverProductManager && approved.Revision == a.Base.Revision && !approved.At.After(a.Base.Changed.At) {
			if delegated, why := a.Rewording(a.Base.Changed); !delegated {
				problems = append(problems, fmt.Errorf("approved is the %s's, and revision %d is not hers to approve: %s",
					domain.RoleProductManager.Title(), approved.Revision, why))
			}
		}
	}
	for index, approval := range a.Approvals {
		if err := approval.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("approvals[%d]: %w", index, err))
		}
		switch {
		case approval.Revision < 0:
			// Already reported above, and nothing further can be said about an index
			// that is not one.
		case approval.Revision > a.RevisionNumber():
			problems = append(problems, fmt.Errorf("approvals[%d] approves revision %d, and this artifact records %d",
				index, approval.Revision, a.RevisionNumber()+1))
		case approval.Revision <= previous:
			problems = append(problems, fmt.Errorf("approvals[%d] approves revision %d, which is not later than the revision approved before it; one revision is approved once, and approvals are recorded in the order they were given",
				index, approval.Revision))
		}
		// Her approval is recorded only for the change the operator delegated
		// to her, so one naming any other revision is a claim of authority the
		// record does not support.
		// A revision a short header no longer holds is in the file's Git
		// history, where the approval was checked when it was recorded.
		if revision, held := a.RevisionAt(approval.Revision); approval.By == ApproverProductManager && held {
			if delegated, why := a.Rewording(revision); !delegated {
				problems = append(problems, fmt.Errorf("approvals[%d] is the %s's, and revision %d is not hers to approve: %s",
					index, domain.RoleProductManager.Title(), approval.Revision, why))
			}
		}
		if approval.Revision > previous {
			previous = approval.Revision
		}
	}
	return problems
}

// Policy is what a project requires the operator's approval of: its `approvals`
// configuration, in the terms this package thinks in. It is passed in rather
// than read here because what requires approval is the project's decision and
// this package's job is only to say what is recorded — which is also why an
// artifact can be approved whether or not anything required it, and why nothing
// here refuses an artifact for being unapproved.
type Policy struct {
	Brief   domain.ApprovalMode
	Goals   domain.ApprovalMode
	Designs domain.ApprovalMode
	// SpecificationsHome is product.specifications, repository-relative. Every
	// document filed there is authoritative product intent — the operator's
	// direction of 2026-09-27 — so one that is neither the brief nor the goals is
	// governed as the goals are rather than as a design would be. Empty leaves the
	// kind alone to decide.
	SpecificationsHome string
}

// SettingFor is Setting for one recorded document: its kind decides, save that
// a document filed in the specification home that the kind would otherwise leave
// to approvals.designs, or to nothing, is governed by approvals.goals. It is
// product intent by where it is filed, and approving the product's intent is
// what that setting says the operator does.
func (p Policy) SettingFor(recorded Artifact) (name string, mode domain.ApprovalMode, governed bool) {
	switch recorded.Kind {
	case KindBrief, KindGoals, KindNonGoals, KindRules:
		return p.Setting(recorded.Kind)
	}
	if p.inSpecificationsHome(recorded.Path) {
		return "approvals.goals", p.Goals, true
	}
	return p.Setting(recorded.Kind)
}

// RequiresFor reports that the operator's approval of one recorded document is
// what this project asks for. For a document outside the product's intent that
// is its setting being human. A document of the product's intent asks for it
// whatever its setting says: only the operator approves a change of fundamental
// intent, and what the Lead Product Manager may approve instead is a change she
// recorded as consistent with intent, which is approved as hers (see
// publication.go) rather than left to a setting.
func (p Policy) RequiresFor(recorded Artifact) bool {
	name, mode, governed := p.SettingFor(recorded)
	return governed && (mode == domain.ApprovalHuman || IntentPolicy(name))
}

// AutomaticFor is the setting that governs one recorded document, and whether it
// lets the harness confirm the document without the operator being asked.
func (p Policy) AutomaticFor(recorded Artifact) (name string, automatic bool) {
	name, mode, governed := p.SettingFor(recorded)
	return name, governed && mode == domain.ApprovalAutomatic
}

func (p Policy) inSpecificationsHome(documentPath string) bool {
	home := strings.Trim(path.Clean(filepath.ToSlash(strings.TrimSpace(p.SpecificationsHome))), "/")
	if home == "" || home == "." {
		return false
	}
	return strings.HasPrefix(path.Clean(filepath.ToSlash(documentPath)), home+"/")
}

// Setting returns the configured approval that governs a kind, named as it is
// written in the configuration, and whether one governs it at all.
func (p Policy) Setting(kind Kind) (name string, mode domain.ApprovalMode, governed bool) {
	switch kind {
	case KindBrief:
		return "approvals.brief", p.Brief, true
	case KindGoals, KindNonGoals:
		// One setting governs both. The configuration states one, and what a
		// project means by approving its goals is the pair: the non-goals are where
		// the goals stop, and a bound on intent that nobody approved is as much an
		// unapproved statement of intent as a goal is.
		return "approvals.goals", p.Goals, true
	case KindRules:
		// The operating rules are product intent filed beside the goals, so the
		// setting that governs the product's intent governs them too.
		return "approvals.goals", p.Goals, true
	case KindDesign, KindSpecification, KindDecision, KindPart, KindGuide, KindOverview, KindInvariant:
		// A decision record is the architect's account of how something was
		// decided rather than a statement of what the product should do, so it is
		// governed as the architect's designs are: one written from a
		// conversation is confirmed or put to the operator as a design is, rather
		// than waiting for a decision no setting would ever make. An invariant is
		// a constraint extracted from those decisions, so the same setting governs
		// it rather than a key of its own.
		return "approvals.designs", p.Designs, true
	default:
		return "", "", false
	}
}

// Requires reports that the operator's approval of a kind is what this project
// asked for.
func (p Policy) Requires(kind Kind) bool {
	_, mode, governed := p.Setting(kind)
	return governed && mode == domain.ApprovalHuman
}

// Approve records the operator's approval of an artifact as it currently
// stands, against the last revision its log carries.
//
// It deliberately does not go through Authorize. That boundary is between the
// roles the harness runs, and the operator is not one of them: an approval an
// owning role could record would be that role approving its own document. What
// this writes is only the approval — the document's prose, its title, what it
// supports, and its status are untouched, so an approval can never become a way
// to edit a document by another name.
func (s Store) Approve(id, reason string, now time.Time) (Artifact, error) {
	approved, body, err := s.standingApproval(id, reason, now)
	if err != nil {
		return Artifact{}, err
	}
	if err := s.write(approved.Path, approved, body); err != nil {
		return Artifact{}, err
	}
	return approved.Short(), nil
}

// PrepareStandingApproval is Approve without the write: the document as it now
// stands with the operator's approval recorded against its last revision,
// rendered as the file a reviewed run lands, bound to the file it replaces. It
// is how `yoyo artifact approve` reaches the target branch without leaving an
// uncommitted change in the checkout.
func (s Store) PrepareStandingApproval(id, reason string, now time.Time) (ConfirmedDocument, error) {
	approved, body, err := s.standingApproval(id, reason, now)
	if err != nil {
		return ConfirmedDocument{}, err
	}
	return s.renderCandidate(approved, body, "")
}

// standingApproval is the operator's approval of a document as it now stands,
// recorded against its last revision, and the document's body.
//
// It is refused only where the last revision already carries an approval,
// because one revision is approved once. A document that reads as approved
// through an identity revision or a delegated rewording recorded after the
// approval is still approvable: the approval it stands on names an earlier
// revision, so the record says nothing about who approved it as it now reads,
// and the operator approving it is what makes the record say so. The new
// approval is appended after the earlier ones, which are left as they were.
func (s Store) standingApproval(id, reason string, now time.Time) (Artifact, string, error) {
	existing, body, err := s.loadOne(id)
	if err != nil {
		return Artifact{}, "", err
	}
	if ended, hasEnding := existing.Ended(); hasEnding {
		return Artifact{}, "", fmt.Errorf("artifact %q was %s on %s and is not approved afterwards: %s",
			id, ended.Action, ended.At.Format(time.RFC3339), ended.Reason)
	}
	if strings.TrimSpace(reason) == "" {
		return Artifact{}, "", fmt.Errorf("approving artifact %q needs a reason saying how the approval was given; this record speaks for a person, and one that cannot be traced back to them is a claim made on their behalf", id)
	}
	revision := existing.RevisionNumber()
	if latest, approved := existing.LatestApproval(); approved && latest.Revision == revision {
		return Artifact{}, "", fmt.Errorf("artifact %q is already approved as it stands, at revision %d by the %s on %s: %s",
			id, latest.Revision, latest.By.Title(), latest.At.Format(time.RFC3339), latest.Reason)
	}
	approved := existing
	approved.Approvals = append(append([]Approval(nil), existing.Approvals...), Approval{
		Revision: revision,
		By:       ApproverOperator,
		At:       now.UTC(),
		Reason:   strings.TrimSpace(reason),
	})
	if err := approved.Validate(); err != nil {
		return Artifact{}, "", err
	}
	return approved, body, nil
}

// PendingCommit is what a surface says, as it records an approval, about where
// that write landed: in the checkout the write was pointed at, uncommitted, and
// the operator's to commit.
//
// It is a function here rather than prose at each call site because every
// surface that writes an approval owes the operator the same fact, and a second
// one wording it differently would be a second account of what the harness just
// did. Its callers are `yoyo artifact approve` and the typed artifact write a
// conversation performs once the operator approves the document, each only
// where no reviewed run can carry the approval instead (a project with no
// reviewer configured, or one keeping its intent in a companion intent
// repository); everywhere else the approval lands through a run and nothing is
// written into the checkout.
//
// What it says is the settled shape rather than an apology for an unfinished
// one. The write stops at the working tree because the only ways into the target
// branch are a reviewed promotion and the operator's own hand — a harness-made
// commit would be a promotion by another name, sweeping in tree state nothing
// reviewed — and because stopping there keeps a document to two readings:
// committed, or an edit of the operator's that is visibly holding the runs up.
// The price of that is a dirty checkout, which every run over it then refuses to
// start over, and saying so at the moment of the write is what keeps the operator
// from meeting it as an unexplained refusal from whatever they run next.
//
// The checkout is named rather than called "yours", because which one it is is
// the configuration's answer rather than a constant: a `--config` naming another
// project, a `YOYODYNE_CONFIG` in the environment, and a linked worktree
// carrying its own `.yoyodyne` each point a write at a different repository. The
// run that refuses is a run over that repository, so a sentence saying "your
// checkout" would be right about the ordinary case and quietly wrong wherever
// the write did not land in the checkout the operator's runs come out of —
// which is the one case where an operator would go looking for a dirty file that
// is not there.
func PendingCommit(repositoryRoot, path string) string {
	return fmt.Sprintf("%s is now an uncommitted change in %s, and a run against that checkout refuses to start while it is; committing it is yours, under your own identity", path, repositoryRoot)
}

// PendingCommitInCompanion is PendingCommit for a write that landed in a
// project's companion intent repository rather than in the project's own
// checkout. The write stops at that repository's working tree for the same
// reasons, and is the operator's to commit there; what differs is that no run
// starts from that repository, so nothing refuses to start over it, and saying
// one does would send the operator looking for a refusal that never comes. Runs
// read that repository at the commit its target branch holds, not its checkout,
// so the change is not intent until it is committed there.
func PendingCommitInCompanion(intentRepository, path string) string {
	return fmt.Sprintf("%s is now an uncommitted change in %s, the project's companion intent repository; runs read that repository at its target branch's commit, so the change is not intent until it is committed there, and committing it there, and pushing it where your team shares it, is yours, under your own identity", path, intentRepository)
}

// PendingCommit says where a write through this store landed, in whichever of
// the two sentences above is true of the repository it writes into.
func (s Store) PendingCommit(path string) string {
	if s.CompanionIntent {
		return PendingCommitInCompanion(s.RepositoryRoot, path)
	}
	return PendingCommit(s.RepositoryRoot, path)
}
