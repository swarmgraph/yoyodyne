package chat

// The approved proposed changes a document write says it carries.
//
// An approval writes nothing; the owner writes the revision that makes the
// change, and names the change in that write ("carries"). The names are checked
// against the amendment log before anybody is asked about the write, the
// revision and its publishing run are recorded against each change once that run
// has started, and the commit is recorded when the run lands it. Only that
// landing takes the change off its owner's list of approved changes not yet
// written (amendment.Unlanded). The rule is the ownership design's, under "What
// the record of a proposal keeps", point 3.

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// amendmentCarrier is the part of the amendment log that records what a
// revision carries. It is satisfied by runstate.AmendmentStore; a log without
// it records nothing a write carries, and a write naming a change is refused.
type amendmentCarrier interface {
	Carry(amendment.Carriage) error
	Land(amendment.Landing) error
}

// refuseCarries refuses a write naming a change it cannot carry: one that is not
// an approved, unlanded proposal against the document the write is of. It is
// one of the refusals made before anybody is asked, because no answer at a
// prompt would change it.
func (s *Session) refuseCarries(writes []artifact.Write) error {
	var named []artifact.Write
	for _, write := range writes {
		if len(write.Carries) > 0 {
			named = append(named, write)
		}
	}
	if len(named) == 0 {
		return nil
	}
	if _, ok := s.options.Amendments.(amendmentCarrier); !ok || s.options.Amendments == nil {
		return fmt.Errorf("document %s names the proposed changes it carries, and no amendment log is configured here to record them; write it without \"carries\", or from a conversation that has one", strings.TrimSpace(named[0].ID))
	}
	records, err := s.options.Amendments.List()
	if err != nil {
		return fmt.Errorf("read the amendment log to check the changes document %s carries: %w", strings.TrimSpace(named[0].ID), err)
	}
	for _, write := range named {
		for _, id := range write.Carries {
			if err := amendment.MayCarry(records, id, write.ID); err != nil {
				return fmt.Errorf("document %s cannot carry %s: %w", strings.TrimSpace(write.ID), strings.TrimSpace(id), err)
			}
		}
	}
	return nil
}

// carriedRevision is the revision number a confirmed document carries, and zero
// for one with no revision list.
func carriedRevision(candidate artifact.ConfirmedDocument) int {
	if number := candidate.Artifact.RevisionNumber(); number > 0 {
		return number
	}
	return 0
}

// recordStartedRun records, for each change a confirmed write names, the run
// its revision was handed to, once the run store says that run has started. A
// handoff whose run never opens — held, waiting for a slot or behind another
// copy, refused, or replaced by a newer revision before it started — records
// nothing, so the record of a change names only runs that exist.
func (s *Session) recordStartedRun(record *writeRecord) {
	publication := record.pending.Publication
	if publication == nil || len(record.pending.Write.Carries) == 0 {
		return
	}
	reader, ok := s.options.DocumentPublisher.(documentStandings)
	if !ok {
		return
	}
	standing, err := reader.DocumentStanding(*publication)
	if err != nil || !standing.Started {
		return
	}
	s.recordCarriage(record, standing.RunID)
}

// recordCarriage records, for each change a confirmed write names, that its
// revision is carried by one run that exists: a started run, or the run a
// settled delivery names. A run that stopped without judging the document is
// followed by another attempt of the same revision, and each attempt is its own
// run (runstate.DocumentPublication.RunIDFor), so the record of a carried change
// names every run that tried to land it. A run already recorded for a change is
// not recorded again. A carriage the log refuses — the change was landed or
// declined meanwhile — is told to the owning role and stops nothing: the
// document is the owner's, and it publishes either way.
func (s *Session) recordCarriage(record *writeRecord, run string) {
	publication := record.pending.Publication
	run = strings.TrimSpace(run)
	if publication == nil || run == "" || len(record.pending.Write.Carries) == 0 {
		return
	}
	carrier, ok := s.options.Amendments.(amendmentCarrier)
	if !ok || s.options.Amendments == nil {
		return
	}
	records, err := s.options.Amendments.List()
	if err != nil {
		s.notice("document %s names the changes it carries, and the amendment log could not be read to record run %s: %v", record.pending.ID, run, err)
		return
	}
	now := s.options.clock().Now().UTC()
	for _, id := range record.pending.Write.Carries {
		id = strings.TrimSpace(id)
		if carriedBy(records, id, run) {
			continue
		}
		carriage := amendment.Carriage{
			SchemaVersion: amendment.SchemaVersion,
			ProposalID:    id,
			Artifact:      publication.Candidate.Artifact.ID,
			Revision:      carriedRevision(publication.Candidate),
			Run:           run,
			Conversation:  publication.ConversationID,
			Write:         publication.WriteID,
			CarriedAt:     now,
		}
		if err := carrier.Carry(carriage); err != nil {
			s.notice("document %s names %s as carried, and the amendment log did not record run %s carrying it: %v", record.pending.ID, id, run, err)
		}
	}
}

// carriedBy reports whether the log already records run carrying a change.
func carriedBy(records []amendment.Record, id, run string) bool {
	for _, carriage := range amendment.CarriagesOn(records, id) {
		if carriage.Run == run {
			return true
		}
	}
	return false
}

// recordLandings records, for each change a write names, that its revision
// landed in the commit its run merged, which takes the change off its owner's
// list. A delivery naming no commit records nothing and says so, because a
// landing without its commit is one nobody could check.
func (s *Session) recordLandings(record *writeRecord, delivery runstate.DocumentDelivery, now time.Time) {
	publication := record.pending.Publication
	if publication == nil || len(record.pending.Write.Carries) == 0 {
		return
	}
	carrier, ok := s.options.Amendments.(amendmentCarrier)
	if !ok || s.options.Amendments == nil {
		return
	}
	commit := strings.TrimSpace(delivery.Commit)
	if commit == "" {
		s.notice("document %s landed through run %s, and the run named no commit, so the changes it carries (%s) are not recorded as landed and stay on the list of approved changes not yet written",
			record.pending.ID, delivery.RunID, strings.Join(record.pending.Write.Carries, ", "))
		return
	}
	run := strings.TrimSpace(delivery.RunID)
	if run == "" {
		run = publication.RunID()
	}
	for _, id := range record.pending.Write.Carries {
		landing := amendment.Landing{
			SchemaVersion: amendment.SchemaVersion,
			ProposalID:    strings.TrimSpace(id),
			Artifact:      publication.Candidate.Artifact.ID,
			Revision:      carriedRevision(publication.Candidate),
			Run:           run,
			Commit:        commit,
			LandedAt:      now.UTC(),
		}
		if err := carrier.Land(landing); err != nil {
			s.notice("document %s landed in commit %s carrying %s, and the amendment log did not record the landing: %v", record.pending.ID, shortCommit(commit), landing.ProposalID, err)
		}
	}
}
