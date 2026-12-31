package chat

// Work saying whether it counts as an epic
// (docs/designs/epics-nobody-has-named.md, ruling 1). "epic" on a "create" or a
// "serves" answers it, and the answer is a line in the item's notes
// (internal/goal/builds.go), which is what a document's page shows an epic
// nobody has named by.

import (
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goal"
)

// epicClause is what the two roles that may answer are told about it.
const epicClause = `"epic" on a "create" or a "serves" says whether the item counts as an epic, and is true or false. An epic is work with one outcome, which is finished when its pieces are; a general heading only collects work of one kind and is never finished. The page of a document shows the epic its work is under, with its state and how many of its pieces have landed, and shows none for an item with no answer. Give it when you create an item other work will be filed under, and with a "serves", which may give it alone, for one already admitted, open or closed. The harness adds the line "` + goal.CountsAsEpic + `" or "` + goal.NotAnEpic + `" to the item's notes, the newest line decides, and it changes nothing about what may start or which documents the item builds. Other text holding either line is refused.`

// epicAnswerRefusal refuses a program manager's creation that says whether the
// item counts as an epic.
func (s *Session) epicAnswerRefusal(action TrackerAction) string {
	if action.Epic == nil || s.state.Role != domain.RoleProgramManager {
		return ""
	}
	return `nothing was created: whether an item counts as an epic is for the Lead Product Manager or the development manager to say, so send the same "create" again without "epic", and ask one of them where it matters`
}

// epicNote is the line an item's notes gain for the answer, and empty where
// there is none.
func epicNote(epic *bool) string {
	if epic == nil {
		return ""
	}
	return "\n\n" + goal.EpicNote(*epic)
}

func describeEpicAnswer(epic bool) string {
	if epic {
		return "counts as an epic"
	}
	return "does not count as an epic"
}
