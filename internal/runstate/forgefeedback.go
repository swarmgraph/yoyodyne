package runstate

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// What people say on a published pull request.
//
// A change published for a person to merge sits open on the forge, where
// anybody who can read it can review it or comment on it. Each check of the
// forge reads what a person wrote that no check has acted on, whatever head the
// harness pushed in between (PullRequestFeedback says where reading starts),
// leaving out what a factory of this product wrote (PullRequest.Wrote, and the
// mark factory.Identity.Mark describes), and sorts it by kind:
//
//   - A review that requests changes, or a comment on a line of the change, is
//     somebody asking for the change to be different. It starts a repair round
//     on the same run, and the feedback is that round's repair input
//     (State.ForgeFeedback), handed to the developer as evidence with its author
//     and time.
//   - An ordinary comment on the request is as often a question as a request,
//     so it is put on the development manager's list for her to decide.
//   - An approval is recorded on the publication as information
//     (PullRequestFeedback.Approvals). It never stands in for the independent
//     review, and nothing that gates a promotion reads it.
//
// The design is docs/designs/working-alongside-other-contributors.md, section 2.

// ForgeFeedbackKind is the kind of one piece of feedback left on a pull
// request, as the harness sorts it.
type ForgeFeedbackKind string

const (
	// FeedbackChangesRequested is a review whose verdict asks for changes.
	FeedbackChangesRequested ForgeFeedbackKind = "changes_requested"
	// FeedbackLineComment is a comment left on a line of the change.
	FeedbackLineComment ForgeFeedbackKind = "line_comment"
	// FeedbackComment is a comment on the request as a whole, or a review that
	// only commented.
	FeedbackComment ForgeFeedbackKind = "comment"
	// FeedbackApproval is a review that approved the change.
	FeedbackApproval ForgeFeedbackKind = "approval"
)

// StartsRepair reports feedback that asks for the change to be different, which
// is what starts a repair round on its own.
func (k ForgeFeedbackKind) StartsRepair() bool {
	return k == FeedbackChangesRequested || k == FeedbackLineComment
}

// Says is the kind in ordinary words.
func (k ForgeFeedbackKind) Says() string {
	switch k {
	case FeedbackChangesRequested:
		return "requested changes"
	case FeedbackLineComment:
		return "commented on a line of the change"
	case FeedbackComment:
		return "commented on the pull request"
	case FeedbackApproval:
		return "approved the pull request"
	}
	return string(k)
}

func (k ForgeFeedbackKind) valid() bool {
	switch k {
	case FeedbackChangesRequested, FeedbackLineComment, FeedbackComment, FeedbackApproval:
		return true
	}
	return false
}

const (
	// MaxForgeFeedbackItems bounds the feedback one record carries. A round
	// answering more than this was asked for a different change, and the rest is
	// on the forge.
	MaxForgeFeedbackItems = 20
	// MaxForgeFeedbackBodyBytes bounds what one piece of feedback says.
	MaxForgeFeedbackBodyBytes = 4096
	// maxForgeFeedbackFieldBytes bounds the forge's own short strings: who wrote
	// it, the file it names, and its link.
	maxForgeFeedbackFieldBytes = 400
	// maxFeedbackCursorIDs bounds the identifiers an earlier build kept for the
	// one moment its time mark stood at (PullRequestFeedback.Through).
	maxFeedbackCursorIDs = 50
	// MaxFeedbackSeen bounds the pieces of feedback a request's record names as
	// acted on, those it names as carried to a later round, and those it names
	// at its reading point. A request reviewed past it has its record refused,
	// and the check that would write it says so, rather than forgetting a piece
	// and acting on it again; a request gathering a thousand reviews and
	// comments is one somebody is already looking at.
	MaxFeedbackSeen = 1000
	// MaxForgeWrites bounds the identifiers a request's record keeps of what the
	// harness wrote on it; the oldest goes first. The harness writes a handful of
	// comments on a request in its life, so the bound is never reached in use.
	MaxForgeWrites = 50
)

// feedbackIDPattern is the shape of a piece of feedback's identifier: what
// the forge recorded it as, and the forge's number for it.
var feedbackIDPattern = regexp.MustCompile(`^(review|line-comment|comment)-[0-9]{1,20}$`)

// FeedbackID is the identifier of a review, a comment on a line, or a comment
// on the request, from the forge's number for it.
func FeedbackID(what string, number int64) string {
	return fmt.Sprintf("%s-%d", what, number)
}

// ForgeWrites is the forge's identifier for each comment and review the
// harness wrote on one pull request (PullRequest.Wrote).
type ForgeWrites struct {
	IDs []string `json:"ids"`
}

// RecordWrite keeps the forge's identifier for a comment or review the harness
// wrote on the request, once, newest last, within MaxForgeWrites. An identifier
// that is not one is not kept.
func (p *PullRequest) RecordWrite(id string) {
	if p == nil || !feedbackIDPattern.MatchString(id) || p.WroteIt(id) {
		return
	}
	// A new list each time, so a copy of the record taken before this write
	// keeps the list it had.
	ids := []string{id}
	if p.Wrote != nil {
		ids = append(append([]string(nil), p.Wrote.IDs...), id)
	}
	if len(ids) > MaxForgeWrites {
		ids = ids[len(ids)-MaxForgeWrites:]
	}
	p.Wrote = &ForgeWrites{IDs: ids}
}

// WroteIt reports a comment or review the harness recorded writing on the
// request.
func (p *PullRequest) WroteIt(id string) bool {
	if p == nil || p.Wrote == nil {
		return false
	}
	for _, wrote := range p.Wrote.IDs {
		if wrote == id {
			return true
		}
	}
	return false
}

func (p PullRequest) validateWrote() error {
	if p.Wrote == nil {
		return nil
	}
	var problems []error
	if len(p.Wrote.IDs) > MaxForgeWrites {
		problems = append(problems, fmt.Errorf("at most %d are kept", MaxForgeWrites))
	}
	for _, id := range p.Wrote.IDs {
		if !feedbackIDPattern.MatchString(id) {
			problems = append(problems, fmt.Errorf("%q is not a forge review or comment identifier", id))
		}
	}
	return errors.Join(problems...)
}

// ForgeFeedbackItem is one piece of feedback as the forge recorded it: who
// wrote it, when, what it said, and where on the change, where it named a line.
type ForgeFeedbackItem struct {
	// ID is the forge's identifier, prefixed with what kind of thing it is, so a
	// review and a comment with the same number are told apart
	// (feedbackIDPattern).
	ID     string            `json:"id"`
	Kind   ForgeFeedbackKind `json:"kind"`
	Author string            `json:"author"`
	At     time.Time         `json:"at"`
	Body   string            `json:"body,omitempty"`
	Path   string            `json:"path,omitempty"`
	Line   int               `json:"line,omitempty"`
	URL    string            `json:"url,omitempty"`
}

// Validate checks one piece of feedback names its kind, author and time.
func (f ForgeFeedbackItem) Validate() error {
	var problems []error
	if !feedbackIDPattern.MatchString(f.ID) {
		problems = append(problems, fmt.Errorf("id %q is not a forge review or comment identifier", f.ID))
	}
	if !f.Kind.valid() {
		problems = append(problems, fmt.Errorf("kind %q is not a kind of feedback", f.Kind))
	}
	if strings.TrimSpace(f.Author) == "" {
		problems = append(problems, errors.New("author is required"))
	}
	if f.At.IsZero() {
		problems = append(problems, errors.New("at is required"))
	}
	if f.Line < 0 {
		problems = append(problems, errors.New("line cannot be negative"))
	}
	return errors.Join(problems...)
}

// ForgeFeedback is the repair input of a round a person's feedback on the
// published pull request started: the request, the head the feedback was left
// on, and what was asked. It stays on the run until the repaired change is
// approved and published, so a round interrupted part-way hands the developer
// the same feedback when it is picked up.
//
// DispatchPending is set as the check of the forge makes the run live, and
// cleared by the process that takes the round up, so the check hosts only the
// rounds it started and nothing takes one up twice.
type ForgeFeedback struct {
	PullRequest     int                 `json:"pull_request"`
	HeadCommit      string              `json:"head_commit"`
	FoundAt         time.Time           `json:"found_at"`
	Items           []ForgeFeedbackItem `json:"items"`
	DispatchPending bool                `json:"dispatch_pending,omitempty"`
}

// Validate checks the round names its request and carries feedback that asks
// for a repair.
func (f ForgeFeedback) Validate() error {
	var problems []error
	if f.PullRequest <= 0 {
		problems = append(problems, errors.New("pull_request must be positive"))
	}
	if f.HeadCommit != "" && !commitPattern.MatchString(f.HeadCommit) {
		problems = append(problems, errors.New("head_commit is invalid"))
	}
	if f.FoundAt.IsZero() {
		problems = append(problems, errors.New("found_at is required"))
	}
	if len(f.Items) == 0 {
		problems = append(problems, errors.New("at least one piece of feedback is required"))
	}
	if len(f.Items) > MaxForgeFeedbackItems {
		problems = append(problems, fmt.Errorf("at most %d pieces of feedback are kept", MaxForgeFeedbackItems))
	}
	asks := false
	for index, item := range f.Items {
		if err := item.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("items[%d]: %w", index, err))
		}
		asks = asks || item.Kind.StartsRepair()
	}
	if len(f.Items) > 0 && !asks {
		problems = append(problems, errors.New("a repair round needs feedback that requests changes or comments on a line"))
	}
	return errors.Join(problems...)
}

// PullRequestFeedback is what the checks of the forge have read of the
// feedback on one published pull request: each piece acted on, by the forge's
// own identifier for it, each request for changes read but left for a later
// repair round, and the approvals people gave, kept as information.
//
// Where reading starts. The record keeps how far the checks have read the
// request: the forge's own time of the newest piece a check acted on
// (ReadThrough), and the identifiers of every piece at exactly that time
// (ReadThroughIDs). A check reads everything a person wrote after that point,
// whatever happened to the head in between: a person who writes while a repair
// round works, or while the harness brings the request up to date, writes
// before that round's push and has not seen its head, and is still owed an
// answer. Before any feedback has been acted on, a check reads everything a
// person wrote on the request. The point is kept in the forge's time and never
// the harness's clock, so a difference between the two clocks can neither
// hide a piece nor show it twice.
//
// A piece counts as handled only when its identifier is in Acted, which is
// kept for as long as the request is read. The forge lists reviews, comments
// on lines and comments on the request in three separate reads, and a pending
// review's comments on lines carry the time they were drafted, so a piece can
// reach the harness after one written later than it was. Such a piece is older
// than the reading point and named nowhere in Acted, and it is read too: the
// point says where reading starts for what is new, never that what lies behind
// it was handled (decision 5 of
// docs/decisions/guarantees-checked-where-the-act-happens.md).
//
// A record an earlier build wrote shows feedback acted on and keeps no reading
// point. That build forgot what it acted on before the latest head it pushed,
// so such a record starts from the time its head was last pushed, and the
// first check that writes it keeps that time as ReadFrom, where every later
// check starts too (ReadsFrom).
type PullRequestFeedback struct {
	ReadAt    time.Time `json:"read_at"`
	ReadError string    `json:"read_error,omitempty"`
	// Through and ThroughIDs are what builds before Acted kept: the newest time
	// read, and the identifiers read at exactly that time. Only those
	// identifiers count as handled; the time hides nothing, so a piece an
	// earlier build missed behind its mark is acted on, and a piece it did act
	// on before that time may be acted on once more, which is the lesser of the
	// two harms. The first write of a check adopts the identifiers into Acted
	// and drops both fields (adoptEarlierMark), and nothing writes them again.
	Through    *time.Time `json:"through,omitempty"`
	ThroughIDs []string   `json:"through_ids,omitempty"`
	// Acted is every piece a check acted on, by identifier, with the time the
	// forge gave it.
	Acted []FeedbackSeen `json:"acted,omitempty"`
	// ReadThrough is the forge's time of the newest piece a check acted on, and
	// ReadThroughIDs the identifiers of every piece acted on at exactly that
	// time. Both are absent until a check acts on something.
	ReadThrough    *time.Time `json:"read_through,omitempty"`
	ReadThroughIDs []string   `json:"read_through_ids,omitempty"`
	// ReadFrom is, on a record an earlier build wrote, the time its head was
	// last pushed when this build first wrote it: that build forgot what it
	// had acted on before then, so nothing older is read. Absent on every
	// record this build began.
	ReadFrom *time.Time `json:"read_from,omitempty"`
	// Carried is each request for changes a check read and no round has been
	// given yet, because a round answers at most MaxForgeFeedbackItems. It is
	// read again whatever head was pushed since, until a check acts on it.
	Carried   []FeedbackSeen      `json:"carried,omitempty"`
	Approvals []ForgeFeedbackItem `json:"approvals,omitempty"`
}

// FeedbackSeen is one piece of feedback named by the forge's identifier for
// it, with the time the forge gave it.
type FeedbackSeen struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

// Handled reports feedback a check has already acted on.
func (f *PullRequestFeedback) Handled(item ForgeFeedbackItem) bool {
	if f == nil {
		return false
	}
	return seenHolds(f.Acted, item.ID) || slices.Contains(f.ReadThroughIDs, item.ID) || slices.Contains(f.ThroughIDs, item.ID)
}

// ReadsFrom is the forge time before which a check reads nothing on the
// request, given when its head was last pushed: none on a record that has acted
// on nothing or that keeps a reading point, and the time its head was last
// pushed on a record an earlier build wrote, which shows feedback acted on and
// keeps no reading point. A request for changes carried to a later round is
// read whatever this says.
func (f *PullRequestFeedback) ReadsFrom(pushed time.Time) time.Time {
	switch {
	case f == nil:
		return time.Time{}
	case f.ReadFrom != nil:
		return *f.ReadFrom
	case f.ReadThrough != nil:
		return time.Time{}
	case len(f.Acted) > 0 || f.Through != nil || len(f.ThroughIDs) > 0:
		return pushed
	}
	return time.Time{}
}

// keepEarlierStart records, on a record an earlier build wrote, the time its
// reading starts from (ReadsFrom), before the record gains a reading point of
// its own and so stops reading as one an earlier build wrote.
func (f *PullRequestFeedback) keepEarlierStart(pushed time.Time) {
	if f.ReadFrom != nil || f.ReadThrough != nil {
		return
	}
	if from := f.ReadsFrom(pushed); !from.IsZero() {
		f.ReadFrom = &from
	}
}

// adoptEarlierMark records the identifiers an earlier build kept at its time
// mark as acted on, at that time, and drops the mark, so a record any check
// has written since names what was handled by identifier alone.
func (f *PullRequestFeedback) adoptEarlierMark() {
	if f.Through != nil {
		f.Acted = slices.Clone(f.Acted)
		for _, id := range f.ThroughIDs {
			if !seenHolds(f.Acted, id) {
				f.Acted = append(f.Acted, FeedbackSeen{ID: id, At: *f.Through})
			}
		}
	}
	f.Through, f.ThroughIDs = nil, nil
}

// IsCarried reports a request for changes read and left for a later round.
func (f *PullRequestFeedback) IsCarried(item ForgeFeedbackItem) bool {
	return f != nil && seenHolds(f.Carried, item.ID)
}

func seenHolds(seen []FeedbackSeen, id string) bool {
	return slices.ContainsFunc(seen, func(s FeedbackSeen) bool { return s.ID == id })
}

// Act records each piece as acted on, once, takes it off Carried, and moves the
// reading point on to the newest of them, by the forge's time.
func (f *PullRequestFeedback) Act(items []ForgeFeedbackItem) {
	f.Acted = slices.Clone(f.Acted)
	f.Carried = slices.Clone(f.Carried)
	f.ReadThroughIDs = slices.Clone(f.ReadThroughIDs)
	for _, item := range items {
		if !seenHolds(f.Acted, item.ID) {
			f.Acted = append(f.Acted, FeedbackSeen{ID: item.ID, At: item.At})
		}
		f.Carried = slices.DeleteFunc(f.Carried, func(s FeedbackSeen) bool { return s.ID == item.ID })
		switch {
		case item.At.IsZero():
		case f.ReadThrough == nil || item.At.After(*f.ReadThrough):
			at := item.At
			f.ReadThrough, f.ReadThroughIDs = &at, []string{item.ID}
		case item.At.Equal(*f.ReadThrough) && !slices.Contains(f.ReadThroughIDs, item.ID):
			f.ReadThroughIDs = append(f.ReadThroughIDs, item.ID)
		}
	}
	if len(f.Carried) == 0 {
		f.Carried = nil
	}
}

// Carry records each request for changes as read and left for a later round.
func (f *PullRequestFeedback) Carry(items []ForgeFeedbackItem) {
	f.Carried = slices.Clone(f.Carried)
	for _, item := range items {
		if !seenHolds(f.Carried, item.ID) && !seenHolds(f.Acted, item.ID) {
			f.Carried = append(f.Carried, FeedbackSeen{ID: item.ID, At: item.At})
		}
	}
}

// putBack takes each identifier acted on off what was acted on and carries it to a
// later round, and reports whether there was one.
func (f *PullRequestFeedback) putBack(ids []string) bool {
	var acted, back []FeedbackSeen
	for _, seen := range f.Acted {
		if slices.Contains(ids, seen.ID) {
			back = append(back, seen)
		} else {
			acted = append(acted, seen)
		}
	}
	if len(back) == 0 {
		return false
	}
	f.Acted, f.Carried = acted, append(slices.Clone(f.Carried), back...)
	f.ReadThroughIDs = slices.DeleteFunc(slices.Clone(f.ReadThroughIDs), func(id string) bool { return slices.Contains(ids, id) })
	return true
}

// RecordApproval keeps an approval as information, once, newest last, within
// the bound.
func (f *PullRequestFeedback) RecordApproval(item ForgeFeedbackItem) {
	for _, kept := range f.Approvals {
		if kept.ID == item.ID {
			return
		}
	}
	f.Approvals = append(f.Approvals, item)
	if len(f.Approvals) > MaxForgeFeedbackItems {
		f.Approvals = f.Approvals[len(f.Approvals)-MaxForgeFeedbackItems:]
	}
}

// Validate checks the record's approvals are approvals.
func (f PullRequestFeedback) Validate() error {
	var problems []error
	if len(f.Approvals) > MaxForgeFeedbackItems {
		problems = append(problems, fmt.Errorf("at most %d approvals are kept", MaxForgeFeedbackItems))
	}
	for index, approval := range f.Approvals {
		if err := approval.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("approvals[%d]: %w", index, err))
		}
		if approval.Kind != FeedbackApproval {
			problems = append(problems, fmt.Errorf("approvals[%d] is %s, not an approval", index, approval.Kind))
		}
	}
	if len(f.ThroughIDs) > maxFeedbackCursorIDs {
		problems = append(problems, fmt.Errorf("at most %d through_ids are kept", maxFeedbackCursorIDs))
	}
	for _, id := range f.ThroughIDs {
		if !feedbackIDPattern.MatchString(id) {
			problems = append(problems, fmt.Errorf("through_ids holds %q, which is not a forge review or comment identifier", id))
		}
	}
	if f.ReadThrough != nil && f.ReadThrough.IsZero() {
		problems = append(problems, errors.New("read_through has no time"))
	}
	if f.ReadThrough == nil && len(f.ReadThroughIDs) > 0 {
		problems = append(problems, errors.New("read_through_ids names feedback with no read_through time"))
	}
	if len(f.ReadThroughIDs) > MaxFeedbackSeen {
		problems = append(problems, fmt.Errorf("read_through_ids holds %d identifiers, and at most %d are kept", len(f.ReadThroughIDs), MaxFeedbackSeen))
	}
	for _, id := range f.ReadThroughIDs {
		if !feedbackIDPattern.MatchString(id) {
			problems = append(problems, fmt.Errorf("read_through_ids holds %q, which is not a forge review or comment identifier", id))
		}
	}
	if f.ReadFrom != nil && f.ReadFrom.IsZero() {
		problems = append(problems, errors.New("read_from has no time"))
	}
	for _, list := range []struct {
		name string
		seen []FeedbackSeen
	}{{"acted", f.Acted}, {"carried", f.Carried}} {
		if len(list.seen) > MaxFeedbackSeen {
			problems = append(problems, fmt.Errorf("%s holds %d pieces of feedback, and at most %d are kept on one pull request", list.name, len(list.seen), MaxFeedbackSeen))
		}
		for index, seen := range list.seen {
			if !feedbackIDPattern.MatchString(seen.ID) {
				problems = append(problems, fmt.Errorf("%s[%d] holds %q, which is not a forge review or comment identifier", list.name, index, seen.ID))
			}
			if seen.At.IsZero() {
				problems = append(problems, fmt.Errorf("%s[%d] has no time", list.name, index))
			}
		}
	}
	return errors.Join(problems...)
}

// WaitingOnAPersonsMerge reports a run whose approved change is published and
// left for a person to merge: it succeeded without promoting anything because
// the merge setting leaves the merge to a person, its pull request is open and
// unmerged, and its branch and checkout are still there to repair the change
// in. These are the runs whose feedback a check of the forge reads.
func (s State) WaitingOnAPersonsMerge() bool {
	if s.Status != StatusSucceeded || s.Integration != nil || s.Retirement != nil || s.StopClass != StopIntegrationPolicy {
		return false
	}
	// A later run of the item replaced this run's change on the request and waits
	// on it now, and a decided repair holding the request answers feedback itself.
	if s.PersonMerge != nil && (s.PersonMerge.Superseded() || s.PersonMerge.RepairHoldsRequest()) {
		return false
	}
	published := s.PullRequest
	if published == nil || published.Number <= 0 || published.Merged || published.Superseded != "" || published.HandedBack != nil {
		return false
	}
	if published.State != "" && !strings.EqualFold(published.State, "open") {
		return false
	}
	return s.WorktreePath != "" && s.Branch != "" && !s.WorktreeRemoved && !s.BranchRemoved
}

// AnsweringForgeFeedback reports a run a check of the forge put back at its
// developer to answer feedback on its pull request, and that nothing has taken
// up yet.
func (s State) AnsweringForgeFeedback() bool {
	return s.Status == StatusRunning && s.Phase == PhaseDeveloping && s.ForgeFeedback != nil && s.ForgeFeedback.DispatchPending
}

// forgeFeedbackTexts names the free text the feedback records carry, each
// bounded where the records are validated.
func (s *State) forgeFeedbackTexts(unstated func(key, path string, text *string, limit int)) {
	item := func(key, path string, feedback *ForgeFeedbackItem) {
		unstated(key+".author", path+".author", &feedback.Author, maxForgeFeedbackFieldBytes)
		unstated(key+".body", path+".body", &feedback.Body, MaxForgeFeedbackBodyBytes)
		unstated(key+".path", path+".path", &feedback.Path, maxForgeFeedbackFieldBytes)
		unstated(key+".url", path+".url", &feedback.URL, maxForgeFeedbackFieldBytes)
	}
	if s.ForgeFeedback != nil {
		for index := range s.ForgeFeedback.Items {
			item("forge_feedback.items[]", fmt.Sprintf("forge_feedback.items[%d]", index), &s.ForgeFeedback.Items[index])
		}
	}
	if s.PullRequest != nil && s.PullRequest.Feedback != nil {
		unstated("pull_request.feedback.read_error", "pull_request.feedback.read_error", &s.PullRequest.Feedback.ReadError, MaxRecordedTextBytes)
		for index := range s.PullRequest.Feedback.Approvals {
			item("pull_request.feedback.approvals[]", fmt.Sprintf("pull_request.feedback.approvals[%d]", index), &s.PullRequest.Feedback.Approvals[index])
		}
	}
	if s.TeamMerge != nil && s.TeamMerge.PullRequest != nil && s.TeamMerge.PullRequest.Feedback != nil {
		feedback := s.TeamMerge.PullRequest.Feedback
		unstated("team_merge.pull_request.feedback.read_error", "team_merge.pull_request.feedback.read_error", &feedback.ReadError, MaxRecordedTextBytes)
		for index := range feedback.Approvals {
			item("team_merge.pull_request.feedback.approvals[]", fmt.Sprintf("team_merge.pull_request.feedback.approvals[%d]", index), &feedback.Approvals[index])
		}
	}
	if s.TeamMerge != nil {
		for index := range s.TeamMerge.Repairs {
			repair := &s.TeamMerge.Repairs[index]
			path := fmt.Sprintf("team_merge.repairs[%d]", index)
			item("team_merge.repairs[].feedback", path+".feedback", &repair.Feedback)
			unstated("team_merge.repairs[].reason", path+".reason", &repair.Reason, MaxTeamFeedbackRepairReasonBytes)
			unstated("team_merge.repairs[].decided_by", path+".decided_by", &repair.DecidedBy, MaxTriageDecisionByBytes)
			unstated("team_merge.repairs[].conversation", path+".conversation", &repair.Conversation, MaxTriageDecisionConversationBytes)
		}
	}
	if s.PersonMerge != nil {
		for index := range s.PersonMerge.Repairs {
			repair := &s.PersonMerge.Repairs[index]
			path := fmt.Sprintf("person_merge.repairs[%d]", index)
			item("person_merge.repairs[].feedback", path+".feedback", &repair.Feedback)
			unstated("person_merge.repairs[].reason", path+".reason", &repair.Reason, MaxTeamFeedbackRepairReasonBytes)
			unstated("person_merge.repairs[].decided_by", path+".decided_by", &repair.DecidedBy, MaxTriageDecisionByBytes)
			unstated("person_merge.repairs[].conversation", path+".conversation", &repair.Conversation, MaxTriageDecisionConversationBytes)
		}
	}
}

// withoutEarlierRound clears what the round that published the head
// established about it: its checks and its approval were for the head the
// feedback is about, and the repaired change earns both again before anything
// is published. Repair inputs left from that round are answered already.
func (s State) withoutEarlierRound() State {
	cleared := s
	cleared.ChecksPassed = nil
	cleared.KeptChecks = nil
	cleared.CheckFailure = nil
	cleared.PathRefusal = nil
	cleared.ReviewBoundRefusal = nil
	cleared.ReplayConflict = nil
	cleared.ReviewSessionID = ""
	cleared.ReviewModel = ""
	cleared.ReviewResolvedModel = ""
	cleared.ReviewEffort = ""
	cleared.ReviewResolvedEffort = ""
	cleared.ReviewEffortDescription = ""
	cleared.ReviewEffortReported = false
	cleared.ReviewLoaded = nil
	cleared.ReviewBaseCommit = ""
	cleared.ReviewHeadCommit = ""
	cleared.ReviewDecision = ""
	cleared.ReviewApproves = ""
	cleared.ReviewSummary = ""
	cleared.ReviewFindings = 0
	cleared.ReviewFindingDetails = nil
	return cleared
}

// readFeedback records on the publication the feedback a check acted on and the
// requests for changes it carried to a later round, and keeps the approvals
// among what it acted on as information.
func (s *State) readFeedback(read, carried []ForgeFeedbackItem, at time.Time) error {
	published := *s.PullRequest
	feedback := PullRequestFeedback{}
	if published.Feedback != nil {
		feedback = *published.Feedback
		feedback.Approvals = append([]ForgeFeedbackItem(nil), feedback.Approvals...)
	}
	// Where an earlier build's record started reading is kept before the record
	// gains a reading point of its own, and before its time mark is adopted.
	feedback.keepEarlierStart(PushedOf(*s))
	feedback.adoptEarlierMark()
	feedback.ReadAt = at
	feedback.ReadError = ""
	for _, item := range read {
		if item.Kind == FeedbackApproval {
			feedback.RecordApproval(item)
		}
	}
	feedback.Act(read)
	feedback.Carry(carried)
	if err := feedback.Validate(); err != nil {
		return fmt.Errorf("run %s cannot record what was read of pull request %d: %w", s.RunID, published.Number, err)
	}
	published.Feedback = &feedback
	s.PullRequest = &published
	return nil
}

// PushedOf is when the harness last pushed the request's head, or, for a record
// written before that was kept, when the run that published it ended. Reading
// starts there only on a record an earlier build wrote
// (PullRequestFeedback.ReadsFrom).
func PushedOf(s State) time.Time {
	if s.PullRequest != nil && s.PullRequest.PushedAt != nil {
		return *s.PullRequest.PushedAt
	}
	if s.CompletedAt != nil {
		return *s.CompletedAt
	}
	return time.Time{}
}

// checkCarried refuses a carried piece that is not a request for changes, or
// that the same write records as acted on.
func checkCarried(read, carried []ForgeFeedbackItem) error {
	for _, item := range carried {
		if !item.Kind.StartsRepair() {
			return fmt.Errorf("feedback %s is %s, and only a request for changes is carried to a later round", item.ID, item.Kind)
		}
		if slices.ContainsFunc(read, func(r ForgeFeedbackItem) bool { return r.ID == item.ID }) {
			return fmt.Errorf("feedback %s is both acted on and carried to a later round", item.ID)
		}
	}
	return nil
}

// waitingFor refuses an update about a request the run is not waiting on a
// person to merge.
func (s State) waitingFor(number int, what string) error {
	if !s.WaitingOnAPersonsMerge() || s.PullRequest.Number != number {
		return fmt.Errorf("run %s is not waiting for a person to merge pull request %d, so %s is not recorded on it", s.RunID, number, what)
	}
	return nil
}

// FeedbackRead records feedback a check acted on without starting a repair
// round — ordinary comments put on the development manager's list, approvals
// kept as information, and change requests the Lead Product Manager had already
// answered — by recording it on the publication as acted on.
type FeedbackRead struct {
	Number int
	Read   []ForgeFeedbackItem
	At     time.Time
	// Answered is each change request, by identifier, that an earlier build put to
	// the Lead Product Manager instead of repairing it and that she answered, which
	// a read does answer.
	Answered []string
}

func (u FeedbackRead) apply(state *State) (bool, error) {
	if err := state.waitingFor(u.Number, "what was read of it"); err != nil {
		return false, err
	}
	for _, item := range u.Read {
		if item.Kind.StartsRepair() && !slices.Contains(u.Answered, item.ID) {
			return false, fmt.Errorf("feedback %s asks for a repair, which a read alone does not answer", item.ID)
		}
	}
	if err := state.readFeedback(u.Read, nil, u.At); err != nil {
		return false, err
	}
	state.UpdatedAt = u.At
	return true, nil
}

// FeedbackPutBack has each named change request that a check read past without a
// repair read again, as one left for a later round. One no check acted on is left
// as it is.
type FeedbackPutBack struct {
	Number int
	IDs    []string
	At     time.Time
}

func (u FeedbackPutBack) apply(state *State) (bool, error) {
	if err := state.waitingFor(u.Number, "a change request put back"); err != nil {
		return false, err
	}
	if state.PullRequest.Feedback == nil {
		return false, nil
	}
	published, feedback := *state.PullRequest, *state.PullRequest.Feedback
	feedback.keepEarlierStart(PushedOf(*state))
	feedback.adoptEarlierMark()
	if !feedback.putBack(u.IDs) {
		return false, nil
	}
	if err := feedback.Validate(); err != nil {
		return false, fmt.Errorf("run %s cannot put back what was asked on pull request %d: %w", state.RunID, published.Number, err)
	}
	published.Feedback = &feedback
	state.PullRequest, state.UpdatedAt = &published, u.At
	return true, nil
}

// FeedbackRepairRefused stops a run waiting for a person to merge its pull
// request because feedback asked for a repair and its repair budget is spent:
// the ordinary stop on a spent budget, with the feedback as the repair input a
// decided repair hands back, what was read recorded as acted on, and the
// requests for changes the repair input had no room for recorded as carried.
type FeedbackRepairRefused struct {
	Feedback ForgeFeedback
	Read     []ForgeFeedbackItem
	Carried  []ForgeFeedbackItem
	Limit    int
	Blocker  string
	At       time.Time
}

func (u FeedbackRepairRefused) apply(state *State) (bool, error) {
	if err := state.waitingFor(u.Feedback.PullRequest, "a repair its budget cannot answer"); err != nil {
		return false, err
	}
	if state.RepairAttempts < u.Limit {
		return false, fmt.Errorf("run %s has %d of %d repair attempt(s) spent, so the feedback starts a round rather than stopping it", state.RunID, state.RepairAttempts, u.Limit)
	}
	if err := checkCarried(u.Read, u.Carried); err != nil {
		return false, err
	}
	stopped := state.withoutEarlierRound()
	feedback := u.Feedback
	feedback.DispatchPending = false
	stopped.ForgeFeedback = &feedback
	if err := stopped.readFeedback(u.Read, u.Carried, u.At); err != nil {
		return false, err
	}
	stopped.Status = StatusFailed
	stopped.Phase = PhaseDeveloping
	stopped.StopClass = StopRepairBudget
	stopped.Failure = fmt.Sprintf("changes were asked for on pull request %d after %d of %d permitted repair attempt(s) were spent", feedback.PullRequest, state.RepairAttempts, u.Limit)
	stopped.Blocker = RecordBlocker(u.Blocker)
	at := u.At
	stopped.CompletedAt = &at
	stopped.UpdatedAt = u.At
	*state = stopped
	return true, nil
}

// PutBackForFeedback is a run waiting for a person to merge its pull request
// made live again at its developer, to answer feedback that asked for a
// repair: the feedback is the round's repair input, one repair attempt is
// charged as every round is charged before its developer is invoked, what was
// read is recorded as acted on, and the requests for changes the round had no
// room for are recorded as carried to a later one. The result is for
// Store.ReserveLive, which takes the run's developer slot in the same write.
func (s State) PutBackForFeedback(feedback ForgeFeedback, read, carried []ForgeFeedbackItem, limit int, at time.Time) (State, error) {
	if err := s.waitingFor(feedback.PullRequest, "a repair round"); err != nil {
		return State{}, err
	}
	if err := checkCarried(read, carried); err != nil {
		return State{}, err
	}
	if s.RepairAttempts >= limit {
		return State{}, fmt.Errorf("run %s has spent %d of %d repair attempt(s), so the feedback cannot start a round", s.RunID, s.RepairAttempts, limit)
	}
	live := s.withoutEarlierRound()
	feedback.DispatchPending = true
	live.ForgeFeedback = &feedback
	if err := live.readFeedback(read, carried, at); err != nil {
		return State{}, err
	}
	live.RepairAttempts++
	live.Status = StatusRunning
	live.Phase = PhaseDeveloping
	live.StopClass = ""
	live.Failure = ""
	live.Blocker = ""
	live.CompletedAt = nil
	live.SettledQuietSince = nil
	live.UpdatedAt = at
	return live, nil
}
