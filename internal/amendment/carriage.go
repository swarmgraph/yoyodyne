package amendment

// Which revision of its document carries an approved change, and which run is
// trying to land that revision.
//
// The owner's document write names the approved proposals it carries
// (artifact.Write.Carries). Once a run that publishes that revision has
// started, a carriage is recorded for each one: the revision and the run, and
// never for a run that was planned and never opened. A run
// returned to its writer keeps its carriage, and the later revision that carries
// the change again adds its own, so a proposal's record lists every revision
// and run that tried, in order, and then the landing (landing.go) with the
// commit. The rule is the ownership design's, under "What the record of a
// proposal keeps", point 3.

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Carriage records that one revision of a document, handed to one publishing
// run, carries an approved proposal. It does not take the proposal off the
// list of approved changes not yet written: only a landing does, because the
// run may be returned and the change written again.
type Carriage struct {
	SchemaVersion int    `json:"schema_version"`
	ProposalID    string `json:"proposal_id"`
	// Artifact is the document the revision is of, recorded for the reason a
	// landing records it: a revision of one document never carries a change to
	// another.
	Artifact string `json:"artifact"`
	// Revision is the document's revision number that carries the change, and
	// zero for a document with no revision list, such as an invariant.
	Revision int    `json:"revision,omitempty"`
	Run      string `json:"run"`
	// Conversation and Write name where the owner wrote the revision, so the
	// record leads back to the words that carry the change.
	Conversation string    `json:"conversation,omitempty"`
	Write        string    `json:"write,omitempty"`
	CarriedAt    time.Time `json:"carried_at"`
}

// Validate reports every contract violation in the carriage at once.
func (c Carriage) Validate() error {
	var problems []error
	if c.SchemaVersion != SchemaVersion {
		problems = append(problems, fmt.Errorf("schema_version must be %d", SchemaVersion))
	}
	if !idPattern.MatchString(c.ProposalID) {
		problems = append(problems, errors.New("proposal id is invalid"))
	}
	if strings.TrimSpace(c.Artifact) == "" {
		problems = append(problems, errors.New("artifact is required"))
	}
	if c.Revision < 0 {
		problems = append(problems, fmt.Errorf("revision %d is negative", c.Revision))
	}
	switch run := strings.TrimSpace(c.Run); {
	case run == "":
		problems = append(problems, errors.New("run is required"))
	case len(run) > maxLandingTextBytes:
		problems = append(problems, fmt.Errorf("run is %d bytes, limit is %d", len(run), maxLandingTextBytes))
	}
	for field, value := range map[string]string{"conversation": c.Conversation, "write": c.Write} {
		if len(strings.TrimSpace(value)) > maxLandingTextBytes {
			problems = append(problems, fmt.Errorf("%s is %d bytes, limit is %d", field, len(strings.TrimSpace(value)), maxLandingTextBytes))
		}
	}
	if c.CarriedAt.IsZero() {
		problems = append(problems, errors.New("carried_at is required"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("invalid carriage of %q: %w", c.ProposalID, err)
	}
	return nil
}

// MayCarry reports why a revision of artifactID may not name a proposal as
// carried, or nil where it may: the proposal has to be named by its whole id,
// exist, be against that same document, be approved, and not already be
// landed. A document write is checked against it before anybody is asked about
// the write, and the store checks it again before it records a carriage.
func MayCarry(records []Record, id, artifactID string) error {
	id = strings.TrimSpace(id)
	if !idPattern.MatchString(id) {
		return fmt.Errorf("%q is not a proposed change's whole id; name each change a revision carries by its whole id, such as amendment-0123456789abcdef0123456789abcdef", id)
	}
	proposal, found := Find(records, id)
	if !found {
		return fmt.Errorf("no proposed change %q was raised for this product, so no revision can carry it", id)
	}
	if proposal.Artifact != strings.TrimSpace(artifactID) {
		return fmt.Errorf("%s proposes a change to %s, so a revision of %s cannot carry it", proposal.ID, proposal.Artifact, strings.TrimSpace(artifactID))
	}
	decision, decided := DecisionOn(records, proposal.ID)
	switch {
	case !decided:
		return fmt.Errorf("%s is not decided yet, so no revision can carry it; only an approved change is written into its document", proposal.ID)
	case decision.Verdict != VerdictApproved:
		return fmt.Errorf("%s was %s, so no revision can carry it; only an approved change is written into its document", proposal.ID, decision.Verdict)
	}
	if earlier, landed := LandingOn(records, proposal.ID); landed {
		return fmt.Errorf("%s already landed in commit %s by run %s", proposal.ID, earlier.Commit, earlier.Run)
	}
	return nil
}

// CarriagesOn returns every carriage of a proposal by a revision of its own
// document, in the order they were recorded.
func CarriagesOn(records []Record, id string) []Carriage {
	proposal, found := Find(records, id)
	if !found {
		return nil
	}
	var carried []Carriage
	for _, record := range records {
		if record.Carriage != nil && record.Carriage.ProposalID == id && strings.TrimSpace(record.Carriage.Artifact) == proposal.Artifact {
			carried = append(carried, *record.Carriage)
		}
	}
	return carried
}

// Render is one carriage as a line under its proposal.
func (c Carriage) Render() string {
	return fmt.Sprintf("      carried by revision %d of %s, handed to run %s on %s\n",
		c.Revision, c.Artifact, c.Run, c.CarriedAt.UTC().Format(time.RFC3339))
}
