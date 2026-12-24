package amendment

// Whether an approved change has been written into its document.
//
// An approval writes nothing (decision.go): the owner then writes a revision of
// its document, and that revision lands through its own reviewed run. So an
// approved proposal is owed until a landed revision carries it, and the only
// thing that says a revision carries it is a record naming the proposal. A
// revision of the same document that does not name it carries something else,
// whenever it lands; deciding a change was written by matching the document
// and the time of a revision would read that revision as this change's, which
// is how two approved changes came to be shown as written when the commit named
// carried neither. The rule is the ownership design's, under "What the record
// of a proposal keeps".

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// maxLandingTextBytes bounds each named field of a landing. Each is an
// identifier — a run, a commit — and nothing near this long is one.
const maxLandingTextBytes = 256

// Landing records that a landed revision of a document carries an approved
// proposal: the proposal it names, the document, the revision number, the run
// that landed it, and the commit it landed in. It is written once, when that
// revision lands, and it is the only thing that takes a proposal off the list
// of approved changes not yet written.
type Landing struct {
	SchemaVersion int    `json:"schema_version"`
	ProposalID    string `json:"proposal_id"`
	// Artifact is the document the landed revision is of. It is recorded rather
	// than read off the proposal so a landing of one document can never be
	// taken as carrying a change to another.
	Artifact string `json:"artifact"`
	// Revision is the document's revision number that carries the change, and
	// zero for a document with no revision list, such as an invariant.
	Revision int       `json:"revision,omitempty"`
	Run      string    `json:"run"`
	Commit   string    `json:"commit"`
	LandedAt time.Time `json:"landed_at"`
}

// Validate reports every contract violation in the landing at once.
func (l Landing) Validate() error {
	var problems []error
	if l.SchemaVersion != SchemaVersion {
		problems = append(problems, fmt.Errorf("schema_version must be %d", SchemaVersion))
	}
	if !idPattern.MatchString(l.ProposalID) {
		problems = append(problems, errors.New("proposal id is invalid"))
	}
	if strings.TrimSpace(l.Artifact) == "" {
		problems = append(problems, errors.New("artifact is required"))
	}
	if l.Revision < 0 {
		problems = append(problems, fmt.Errorf("revision %d is negative", l.Revision))
	}
	for field, value := range map[string]string{"run": l.Run, "commit": l.Commit} {
		switch trimmed := strings.TrimSpace(value); {
		case trimmed == "":
			problems = append(problems, fmt.Errorf("%s is required", field))
		case len(trimmed) > maxLandingTextBytes:
			problems = append(problems, fmt.Errorf("%s is %d bytes, limit is %d", field, len(trimmed), maxLandingTextBytes))
		}
	}
	if l.LandedAt.IsZero() {
		problems = append(problems, errors.New("landed_at is required"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("invalid landing of %q: %w", l.ProposalID, err)
	}
	return nil
}

// MayLand reports why a landing may not be recorded against the log as it
// stands, or nil where it may: the proposal it names has to exist, be against
// the same document, be approved, and not already be landed. The store calls
// it before it writes, so no path records a landing these refuse.
func MayLand(records []Record, landing Landing) error {
	proposal, found := Find(records, landing.ProposalID)
	if !found {
		return fmt.Errorf("no proposed change %q was raised for this product, so no revision can carry it", landing.ProposalID)
	}
	if proposal.Artifact != strings.TrimSpace(landing.Artifact) {
		return fmt.Errorf("%s proposes a change to %s, so a revision of %s cannot carry it", proposal.ID, proposal.Artifact, landing.Artifact)
	}
	decision, decided := DecisionOn(records, proposal.ID)
	if !decided || decision.Verdict != VerdictApproved {
		return fmt.Errorf("%s is not approved, so no revision can carry it", proposal.ID)
	}
	if earlier, landed := LandingOn(records, proposal.ID); landed {
		return fmt.Errorf("%s already landed in commit %s by run %s", proposal.ID, earlier.Commit, earlier.Run)
	}
	return nil
}

// LandingOn returns the landed revision that carries a proposal, and whether
// one does. Only a landing of the proposal's own document counts, and the
// first stands, for the reason the first decision does.
func LandingOn(records []Record, id string) (Landing, bool) {
	proposal, found := Find(records, id)
	if !found {
		return Landing{}, false
	}
	for _, record := range records {
		if record.Landing != nil && record.Landing.ProposalID == id && strings.TrimSpace(record.Landing.Artifact) == proposal.Artifact {
			return *record.Landing, true
		}
	}
	return Landing{}, false
}

// Approved is one approved proposal no landed revision carries yet, with the
// approval that made it owed and every revision carried by a started run that has
// carried it so far. A carried change stays owed until it lands, because its
// run may be returned and the change written again; the carriages say it is
// written and on its way rather than not written at all.
type Approved struct {
	Proposal Proposal   `json:"proposal"`
	Approval Decision   `json:"approval"`
	Carried  []Carriage `json:"carried,omitempty"`
}

// Unlanded returns every approved proposal no landed revision names as
// carried, oldest approval first, which is the order they have been owed in.
func Unlanded(records []Record) []Approved {
	var owed []Approved
	for _, proposal := range Proposals(records) {
		decision, decided := DecisionOn(records, proposal.ID)
		if !decided || decision.Verdict != VerdictApproved {
			continue
		}
		if _, landed := LandingOn(records, proposal.ID); landed {
			continue
		}
		owed = append(owed, Approved{Proposal: proposal, Approval: decision, Carried: CarriagesOn(records, proposal.ID)})
	}
	sort.SliceStable(owed, func(i, j int) bool { return owed[i].Approval.DecidedAt.Before(owed[j].Approval.DecidedAt) })
	return owed
}

// UnlandedFor returns the approved changes not yet written into one role's
// documents, which is what that role owes and is shown on its pass.
func UnlandedFor(records []Record, owner domain.AgentRole) []Approved {
	var owed []Approved
	for _, approved := range Unlanded(records) {
		if approved.Proposal.Owner == owner {
			owed = append(owed, approved)
		}
	}
	return owed
}

// RenderUnlanded describes one approved change not yet written, for the role
// that owes it and for the listing. The change is provider text, so it is
// indented under the harness's own line as a proposal's is.
func (a Approved) RenderUnlanded() string {
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "  [%s] %s, approved by %s under the %s's authority, %s\n",
		a.Proposal.ID, a.Proposal.Artifact, a.approver(), a.Approval.Authority, a.Approval.DecidedAt.UTC().Format(time.RFC3339))
	for _, line := range indent("change: " + a.Proposal.Change) {
		rendered.WriteString(line)
	}
	if len(a.Carried) == 0 {
		rendered.WriteString("      not yet written: no revision names it as carried\n")
	}
	for _, carriage := range a.Carried {
		rendered.WriteString(carriage.Render())
	}
	if len(a.Carried) > 0 {
		rendered.WriteString("      not landed yet: it stays owed until a revision that carries it lands\n")
	}
	return rendered.String()
}

func (a Approved) approver() string {
	if a.Approval.Decider == DeciderOwner {
		return "the " + string(a.Approval.Authority)
	}
	return "the operator"
}
