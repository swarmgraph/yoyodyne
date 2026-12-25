package chat

import (
	"fmt"
	"strconv"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The project's work item size range reaches the three roles that plan work —
// the Lead Product Manager, the development manager and the architect — as one
// line in every turn, rendered from configuration, so a project that changes
// its range edits no instructions (docs/decisions/work-item-size.md, section
// 4). How to use the range is in each role's instructions; the numbers are
// only here.

// sizesWork reports whether a role is one the range is put in front of.
func sizesWork(role domain.AgentRole) bool {
	switch role {
	case domain.RoleProductManager, domain.RoleDevelopmentManager, domain.RoleArchitect:
		return true
	}
	return false
}

// renderWorkItemSizeLine is the size line for this turn, or nothing for a role
// that does not plan work or a conversation opened without the range.
func (s *Session) renderWorkItemSizeLine() string {
	if s.options.WorkItemSize == nil || !sizesWork(s.state.Role) {
		return ""
	}
	return WorkItemSizeLine(*s.options.WorkItemSize) + "\n\n"
}

// WorkItemSizeLine states a project's range and its combine and split points
// in one plain sentence. A point the project left unset is stated at its
// default.
func WorkItemSizeLine(size config.WorkItemSize) string {
	inForce := size.InForce()
	return fmt.Sprintf("This project's work item size: aim each work item at %s to %s changed lines (lines added plus lines deleted, code, tests and documents together); combine a piece expected under %s lines with a neighbour that touches the same code, and split a piece expected over %s lines.",
		lines(inForce.TargetLow), lines(inForce.TargetHigh), lines(inForce.CombineBelow), lines(inForce.SplitAbove))
}

// lines writes a count of lines with its thousands grouped, as 1,200.
func lines(count int) string {
	digits := strconv.Itoa(count)
	if count < 0 || len(digits) <= 3 {
		return digits
	}
	grouped := make([]byte, 0, len(digits)+len(digits)/3)
	for index := range len(digits) {
		if index > 0 && (len(digits)-index)%3 == 0 {
			grouped = append(grouped, ',')
		}
		grouped = append(grouped, digits[index])
	}
	return string(grouped)
}
