package chat

// A role recording what it observed of a system outside the repository, for an
// outside evidence entry that names it as the reader
// (docs/designs/verification-made-real.md, ruling 3), resting on a read the
// harness made for the role in this conversation.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// EvidenceResults keeps the results of evidence the harness cannot check by
// itself. It is satisfied by doccheck.Record.
type EvidenceResults interface {
	AppendEvidence(doccheck.EvidenceResult) error
}

// The two answers an observation gives.
const (
	observedHeld    = "held"
	observedNotHeld = "failed"
)

// observedClause is what every role is told about the "observed" action.
const observedClause = `Where a document names evidence of the kind "outside" with your role as its "reader", record what you found with "observed", which takes no "id". "read" is the identifier the harness gave you with the read it rests on, made in this conversation: of the factory's health, the forge's settings or the repository. Another role's entry, or a read not recorded here, is refused. It is kept for the document's page and changes nothing else; the newest counts.`

// observableReads are the reads an observation may rest on.
var observableReads = []capability.Capability{
	capability.HealthObserve, capability.HealthFollow, capability.ForgeSettingsRead,
	capability.RepositoryRead, capability.RepositoryList, capability.RepositorySearch,
}

// noteRead keeps the identifier of a read just recorded, for readsRecorded.
func (s *Session) noteRead(audit ToolAudit) {
	if slices.Contains(observableReads, audit.Tool) {
		s.recordedReads = append(s.recordedReads, audit.ID)
	}
}

// readsRecorded names the reads recorded since it was last asked, for the role
// to rest an observation on, and is empty where there were none.
func (s *Session) readsRecorded() string {
	recorded := s.recordedReads
	s.recordedReads = nil
	if len(recorded) == 0 {
		return ""
	}
	return fmt.Sprintf("The harness recorded this as %s, which is what \"read\" names in an \"observed\" action.\n\n", strings.Join(recorded, ", "))
}

func (a TrackerAction) observedProblems() []error {
	var problems []error
	for _, field := range []struct{ name, value, says string }{
		{"document", a.Document, "the identifier of the document that names the evidence"},
		{"entry", a.Entry, "the evidence entry's name in that document"},
		{"read", a.Read, "the identifier of the read it rests on, which the harness gave you with it"},
	} {
		if strings.TrimSpace(field.value) == "" {
			problems = append(problems, fmt.Errorf("observed requires %q, %s", field.name, field.says))
		} else if len(field.value) > artifact.MaxReasonBytes {
			problems = append(problems, fmt.Errorf("%s is %d bytes, limit is %d", field.name, len(field.value), artifact.MaxReasonBytes))
		}
	}
	if len(a.Reason) > artifact.MaxReasonBytes {
		problems = append(problems, fmt.Errorf("reason is %d bytes, limit is %d", len(a.Reason), artifact.MaxReasonBytes))
	}
	if decision := strings.TrimSpace(a.Decision); decision != observedHeld && decision != observedNotHeld {
		problems = append(problems, fmt.Errorf("observed requires \"decision\", %q or %q", observedHeld, observedNotHeld))
	}
	return problems
}

// recordObserved carries out one "observed" action.
func (s *Session) recordObserved(ctx context.Context, outcome *TrackerOutcome) {
	action := outcome.Action
	if s.options.EvidenceResults == nil || s.options.Documents == nil || s.options.DocumentLandings == nil {
		outcome.fail(errors.New("nothing is wired to this conversation to read the document or keep the observation, so nothing was recorded"))
		return
	}
	landed, err := s.landedDocument(ctx, action.Document)
	if err != nil {
		outcome.refused(err)
		return
	}
	result, err := doccheck.ResultFor(landed.document, action.Entry, artifact.EvidenceOutside, strings.TrimSpace(action.Decision) == observedHeld, action.Reason)
	if err != nil {
		outcome.refused(err)
		return
	}
	if reader := result.Of.Reader; reader != s.state.Role {
		outcome.refused(fmt.Errorf("%q of %s is read by the %s, and you are the %s, so nothing was recorded", result.Entry, result.DocumentID, reader.Title(), s.state.Role.Title()))
		return
	}
	result.Read = strings.TrimSpace(action.Read)
	if err := s.recordedRead(result.Read); err != nil {
		outcome.refused(err)
		return
	}
	result.Role, result.Conversation, result.Commit, result.At = s.state.Role, s.state.ConversationID, landed.commit, s.options.clock().Now().UTC()
	if err := s.options.EvidenceResults.AppendEvidence(result); err != nil {
		outcome.fail(err)
		return
	}
	said := "held"
	if !result.Held {
		said = "did not hold"
	}
	outcome.applied("recorded that %q of %s %s, resting on the read %s", result.Entry, result.DocumentID, said, result.Read)
}

// recordedRead refuses a read this conversation's own log does not hold as
// carried out.
func (s *Session) recordedRead(id string) error {
	events, err := s.options.Store.LoadEvents(s.state.ConversationID)
	if err != nil {
		return fmt.Errorf("the record of this conversation's reads could not be read, so nothing was recorded; ask again: %w", err)
	}
	for _, event := range events {
		if event.Type != execution.EventToolPerformed {
			continue
		}
		var audit ToolAudit
		if json.Unmarshal(event.Payload, &audit) == nil && audit.ID == id && audit.Role == s.state.Role && slices.Contains(observableReads, audit.Tool) {
			return nil
		}
	}
	return fmt.Errorf("the harness recorded no read %q for you in this conversation, so nothing was recorded; name one by the identifier it was handed to you with", id)
}
