package chat

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// EpicFindings is where a finding the Lead Product Manager admits while epic mode
// is on, naming one open epic it may belong to, is recorded for a reviewer
// session to judge whether it joins that epic
// (docs/designs/epic-mode-design.md, section 5, "A finding admitted while epic
// mode is on"). It is satisfied by *epicprogress.Store, and a conversation without one
// refuses a creation naming an epic.
type EpicFindings interface {
	// MayAdmitFinding is why no finding may name the epic, and nil where epic
	// mode is on and the epic is open.
	MayAdmitFinding(epic string) error
	// AdmitFinding records the created item as a finding admitted from the report.
	AdmitFinding(epic, item, report, digest string) error
}

// epicFindingProblems refuses a creation naming an epic for its finding that
// cannot be read as one: a finding is admitted from a report, and corrects no
// check or comment.
func (a TrackerAction) epicFindingProblems() []error {
	epic := strings.TrimSpace(a.EpicFinding)
	if epic == "" {
		return nil
	}
	var problems []error
	if strings.ContainsAny(epic, " \t\r\n") {
		problems = append(problems, fmt.Errorf("epic_finding: %q is not an epic's identifier; name it exactly as status shows it", epic))
	}
	if strings.TrimSpace(a.Report) == "" {
		problems = append(problems, errors.New(`epic_finding: a finding is admitted from a report, so name that report in "report"`))
	}
	if strings.TrimSpace(a.EpicCheck) != "" || strings.TrimSpace(a.EpicComment) != "" {
		problems = append(problems, errors.New("epic_finding: a finding corrects no check or review comment, so it names neither"))
	}
	return problems
}

// mayAdmitFinding is why a creation naming an epic for its finding is refused
// before anything is created, and empty where it may go ahead or names none.
func (s *Session) mayAdmitFinding(action TrackerAction) string {
	epic := strings.TrimSpace(action.EpicFinding)
	switch {
	case epic == "":
		return ""
	case s.state.Role != domain.RoleProductManager:
		return "only the Lead Product Manager names the epic a finding she admits may belong to"
	case s.options.EpicFindings == nil:
		return "no record of the epics' progress is wired to this conversation, so no finding can be judged for joining an epic"
	}
	if err := s.options.EpicFindings.MayAdmitFinding(epic); err != nil {
		return "refused, and nothing was created: " + singleLine(err.Error(), maxTrackerFailureBytes) +
			`. Leave "epic_finding" out to admit it as a suggestion, which starts nothing`
	}
	return ""
}

// linkFinding records the created item as a finding of the epic its creation
// named, and says how that went in the words reported for the creation. Where the
// record cannot be written the item stands as a suggestion and starts nothing.
func (s *Session) linkFinding(action TrackerAction, created beads.WorkItem) string {
	epic := strings.TrimSpace(action.EpicFinding)
	if epic == "" || s.options.EpicFindings == nil {
		return ""
	}
	authored := created
	authored.Title, authored.Description = strings.TrimSpace(action.Title), strings.TrimSpace(action.Description)
	if err := s.options.EpicFindings.AdmitFinding(epic, created.ID, strings.TrimSpace(action.Report), epicprogress.TextDigest(authored)); err != nil {
		return fmt.Sprintf(", and it was NOT recorded as a finding that may join epic %s, so it starts nothing and nobody is asked: %s", epic, singleLine(err.Error(), maxTrackerFailureBytes))
	}
	return fmt.Sprintf(", as a finding that may belong to epic %s: a reviewer session that neither found nor wrote it judges whether the epic already asks for it, and it joins only then or where the Lead Product Manager decides it in with \"epic-piece\"; otherwise the harness asks the operator whether to add it", epic)
}
