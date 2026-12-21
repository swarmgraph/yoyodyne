package runstate

// What a run's record alone says about repeating the merge of its published
// change: whether the forge can be asked again for exactly the merge the
// reviewer's verdict authorized. The step that carries a re-arm out
// (orchestrator.rearmablePublication) and the list's offer of one
// (DecisionsAccepted) answer from RearmRefusal, so the offer and the carry-out
// cannot disagree about what the record shows.

import (
	"fmt"
	"strings"
)

// RearmRefusal says why the merge of this run's pull request cannot be
// repeated, from its record alone, and nothing where it can. unmakeable marks a
// record that cannot describe the merge a re-arm makes at all (no promotion, no
// merge method, or a head that is not the promoted commit), which nothing the
// forge does later changes.
func (s State) RearmRefusal() (why string, unmakeable bool) {
	published := s.PullRequest
	switch {
	case published == nil:
		return fmt.Sprintf("run %s published nothing, so it has no merge request to repeat", s.RunID), false
	case s.CheckFailure != nil && s.CheckFailure.ForgeHeadCommit != "":
		return fmt.Sprintf("pull request %d failed this change's forge checks on %s, so its unchanged revision cannot be re-armed; a repair decided by the development manager continues the preserved change through `yoyo triage repair %s`, with fresh checks and independent review. If its developer session or preserved change cannot be recovered, the supported alternative is a re-run decided by the development manager through `yoyo triage rerun %s`",
			published.Number, s.CheckFailure.ForgeHeadCommit, s.RunID, s.RunID), false
	case s.Integration == nil:
		return fmt.Sprintf("run %s recorded no promotion, so pull request %d carries nothing this harness integrated and its merge is not one to repeat", s.RunID, published.Number), true
	case published.Merged:
		return fmt.Sprintf("pull request %d is merged, so there is no dropped merge to repeat", published.Number), false
	// A request nothing ever asked the forge to merge has no method on its
	// record, and arming it makes the request the run's own merge would have
	// made, so only a request that was asked for and kept no method is refused.
	case strings.TrimSpace(published.MergeMethod) == "" && !s.PublicationUnarmed():
		return fmt.Sprintf("run %s records no merge method for pull request %d, so nothing says which request the reviewer's verdict authorized; a re-arm repeats that request rather than making one of its own",
			s.RunID, published.Number), true
	case published.HeadCommit != s.Integration.SourceCommit:
		return fmt.Sprintf("pull request %d carries %s and run %s promoted %s, so repeating its merge would put on the remote a change the authoritative branch does not have",
			published.Number, published.HeadCommit, s.RunID, s.Integration.SourceCommit), true
	}
	return "", false
}
