package epicprogress

import (
	"errors"
	"fmt"
)

// A change request on a member's open pull request is repaired without a judgment
// (docs/decisions/roles-decide-what-joins-an-epic.md, point 9). Earlier builds had
// a reviewer session judge it first, started no repair for one judged outside, and
// put it to the Lead Product Manager. Her answer to one stands, and one she has not
// answered is given to the repair.

// AskedChangeRequest is a change request an earlier build judged outside an epic,
// or could not tell about, and that has not been given to its repair since.
type AskedChangeRequest struct {
	Naming Naming
	// ID is the forge's identifier of it, and Question the report that put it to the
	// Lead Product Manager, empty where a stop came before that was written.
	ID       string
	Question string
}

// ChangeRequestsAsked is each such change request on one pull request of a work
// item, of every naming that is kept, whether or not it has ended.
func (v View) ChangeRequestsAsked(member string, pullRequest int) []AskedChangeRequest {
	var asked []AskedChangeRequest
	for _, entry := range v.progress.Entries {
		for _, comment := range entry.Comments {
			if comment.Member == member && comment.PullRequest == pullRequest && comment.Outcome != nil && comment.Outcome.Answer.Asks() && comment.RepairAt == nil {
				asked = append(asked, AskedChangeRequest{entry.Naming, comment.ID, comment.Question})
			}
		}
	}
	return asked
}

// ChangeRequestToRepair writes that a change request an earlier build judged
// outside, or could not tell about, is given to the ordinary repair. One already
// given is left as it is.
func (s *Store) ChangeRequestToRepair(naming Naming, id string) error {
	return s.changeComment(naming, id, func(comment *Comment) error {
		if comment.Outcome == nil || !comment.Outcome.Answer.Asks() {
			return errors.New("the change request " + id + " was not judged outside the epic")
		}
		if comment.RepairAt != nil {
			return errUnchanged
		}
		at := s.now().UTC()
		comment.RepairAt = &at
		comment.Became = fmt.Sprintf("judged %s by %s, and not answered by the Lead Product Manager, so the ordinary repair answers it on pull request #%d", comment.Outcome.Answer, comment.Judgment, comment.PullRequest)
		return nil
	})
}
