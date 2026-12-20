package orchestrator

// The message an item was started from, in its run's evidence
// (docs/designs/scheduled-message-intake.md, section 3). An item a decision to
// start admitted carries the intake message's number in its origin and none of
// the message's text, because the tracker's export is committed. The developer
// and the reviewer of a run of that item are given the text from this
// machine's intake record instead, marked as untrusted text from outside, with
// the values the harness holds as secrets removed. The merge queue's reviewer
// of a candidate carrying that run's change is given the same section
// (candidateIntakeMessages in mergequeuecandidatereview.go). Such a run also
// holds no MCP tool (mcpask.go).

import (
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// IntakeMessages is the intake record as a run reads it. *intake.Records is
// the one the harness has.
type IntakeMessages interface {
	Evidence(number string) (section string, found bool, err error)
}

// intakeMessageHeading opens what a run is told where the text could not be
// read, as intake.EvidenceHeading opens the section where it could.
const intakeMessageHeading = "# The message this work was started from"

// intakeMessageEvidence is the section added after an item's context where the
// item was started from a message, and empty for every other item. Where the
// text cannot be read here, the section says so rather than leaving the run to
// take the item for ordinary work.
func (p Pipeline) intakeMessageEvidence(item beads.WorkItem) string {
	if !item.Origin.FromMessage() {
		return ""
	}
	number := strings.TrimSpace(item.Origin.IntakeMessage)
	unread := func(why string) string {
		return fmt.Sprintf("\n\n%s\n\nThis work item was started by the harness from intake message %s, but %s. Work from the item's description and done criteria, and say in your summary that the message could not be read.\n",
			intakeMessageHeading, number, why)
	}
	if p.IntakeMessages == nil {
		return unread("this harness was not given the intake record, so the message's text could not be read here")
	}
	section, found, err := p.IntakeMessages.Evidence(number)
	switch {
	case err != nil:
		return unread("the intake record could not be read: " + oneline.Fold(err.Error(), 300))
	case !found:
		return unread("this machine's intake record holds no message with that number")
	}
	return "\n\n" + execution.NewRedactor(p.RedactValues...).Redact(section)
}
