package runstate

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// DocumentPublication binds a candidate to its owning conversation and author.
// The conversation keeps this handoff until the run has settled; the run keeps
// it afterwards, independently of the provider's session.
type DocumentPublication struct {
	Candidate            artifact.ConfirmedDocument `json:"candidate"`
	ConversationID       string                     `json:"conversation_id"`
	WriteID              string                     `json:"write_id"`
	Turn                 int                        `json:"turn"`
	Owner                domain.AgentRole           `json:"owner"`
	AuthorSession        string                     `json:"author_session,omitempty"`
	AuthorBackend        string                     `json:"author_backend"`
	AuthorModel          string                     `json:"author_model"`
	AuthorAccount        string                     `json:"author_account,omitempty"`
	AuthorConfigRevision string                     `json:"author_config_revision,omitempty"`
	// Retried is set on a handoff the development manager's retry of a stopped
	// document run made; see DocumentPublication.RetryOf.
	Retried *DocumentRetried `json:"retried,omitempty"`
	// CountRestarted is set on a handoff whose text was written against a newer
	// copy of the document on the target branch than the copy the conversation's
	// last returned run was written against, after automatic publication had
	// stopped at MaxDocumentReturns. It says why the count of returned runs began
	// again at zero for this revision.
	CountRestarted *DocumentCountRestart `json:"count_restarted,omitempty"`
	// Released is set on a handoff the development manager released for one run
	// after automatic publication had stopped at MaxDocumentReturns.
	Released *DocumentReturnsDecision `json:"released,omitempty"`
	// Answers are the work items the role said the document is the design or
	// ruling for. AnsweredItems is what to read.
	Answers []string `json:"answers,omitempty"`
	// Covering are the members of an open epic whose code the document covers,
	// found when it was written while epic mode was on. They make the document
	// inside the epic as Answers do, without saying it is a member's design or
	// ruling. EpicItems is what to read.
	Covering []string `json:"covering,omitempty"`
	// ForPerson says a person's own command, `yoyo document update`, asked for
	// the write. Epic mode never refuses a person's command
	// (docs/designs/design-document-upkeep.md, section 7), so its publishing run
	// is not held for the open epics (maystart.Document.ForPerson). Only the
	// harness sets it, from the pass that command started
	// (chat.Session.ForPersonsCommand); nothing a role writes does.
	ForPerson bool `json:"for_person,omitempty"`
	// ForChildLinks are the children, by document id, this revision of their
	// parent adds links to, where that is all it does and an open follow-up of
	// its owner's asks for each. Epic mode does not hold its publishing run
	// (docs/designs/missing-child-links-reach-their-owner.md, decision 4), and
	// its reviewer is told why it was let through. Only the harness sets it, from
	// its own comparison of the revision with the target branch's copy as the
	// write arrived.
	ForChildLinks []string `json:"for_child_links,omitempty"`
}

// LetThroughEpicMode reports a document whose publishing run epic mode does not
// hold though it is inside no open epic: a person's own command asked for it, or
// it only adds links its owner owes to the document's children.
func (d DocumentPublication) LetThroughEpicMode() bool {
	return d.ForPerson || len(d.ForChildLinks) > 0
}

// EpicItems is every work item that places the document inside an open epic:
// the items it answers, and the members whose code it covers.
func (d DocumentPublication) EpicItems() []string {
	items := d.AnsweredItems()
	for _, id := range d.Covering {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(items, id) {
			items = append(items, id)
		}
	}
	return items
}

// AnsweredItems is every work item the document answers: each one its owner said
// it is the design or ruling for, the one its latest revision names, and the one
// an approval this write recorded names (ApprovalAnswers).
func (d DocumentPublication) AnsweredItems() []string {
	var answered []string
	for _, id := range append(slices.Clone(d.Answers), DocumentAnswers(d.Candidate), ApprovalAnswers(d.Candidate)) {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(answered, id) {
			answered = append(answered, id)
		}
	}
	return answered
}

// SameHandoff reports whether two records are of the same handoff. What the
// document answers, the members whose code it covers, whether a person's command
// asked for it, and the child links it was let through epic mode for are left
// out: none of them says which text is published, a run recorded by a build that did not keep them still carries on,
// and a document tied to a member after it was confirmed is still the same
// handoff.
//
// Nor is the checked_at commit a run records in its own copy of a document
// that covers code (artifact.ConfirmedDocument.CheckedAgainst): the run saves
// that stamped copy before it writes the file, while the owning conversation
// keeps the text as it was confirmed and offers it again at each message until
// the document lands. Without this, a run already waiting in a merge queue, or
// one that landed, read as holding a different handoff, and its owner was told
// the run could not start or finish.
func (d DocumentPublication) SameHandoff(other DocumentPublication) bool {
	d.Answers, other.Answers = nil, nil
	d.Covering, other.Covering = nil, nil
	d.ForPerson, other.ForPerson = false, false
	d.ForChildLinks, other.ForChildLinks = nil, nil
	if reflect.DeepEqual(d, other) {
		return true
	}
	return sameOnceStamped(d, other) || sameOnceStamped(other, d)
}

// sameOnceStamped reports whether unstamped, given the checked_at commit
// stamped carries, is stamped exactly.
func sameOnceStamped(stamped, unstamped DocumentPublication) bool {
	commit := stamped.Candidate.Artifact.CheckedAt
	if commit == "" || commit == unstamped.Candidate.Artifact.CheckedAt {
		return false
	}
	candidate, changed, err := unstamped.Candidate.CheckedAgainst(commit)
	if err != nil || !changed {
		return false
	}
	unstamped.Candidate = candidate
	return reflect.DeepEqual(stamped, unstamped)
}

// DocumentCountRestart is the reason a document's count of returned runs began
// again: the commit on the target branch that made the copy the last returned
// run was written against, and the one that made the copy the new revision was
// written against. Either is empty where no recent change of the document on
// the branch made that copy, or the text was written as a new document.
type DocumentCountRestart struct {
	PreviousCommit string `json:"previous_commit,omitempty"`
	NewCommit      string `json:"new_commit,omitempty"`
}

// Validate refuses a commit that is not a full commit hash.
func (r DocumentCountRestart) Validate() error {
	for name, commit := range map[string]string{"previous_commit": r.PreviousCommit, "new_commit": r.NewCommit} {
		if commit != "" && !commitPattern.MatchString(commit) {
			return fmt.Errorf("count restart %s must be a full commit hash", name)
		}
	}
	return nil
}

// RunID is the run that makes the first attempt to publish this document.
func (d DocumentPublication) RunID() string { return d.RunIDFor(0) }

// RunIDFor is the run that makes one attempt to publish this document, counted
// from zero. Every attempt is its own run, so a run that stopped keeps its
// record whole while the next one starts, and each is derived from the same
// handoff, so the conversation keeps one stored text however many attempts it
// takes. The first keeps the identifier a document run has always had.
func (d DocumentPublication) RunIDFor(attempt int) string {
	key := d.ConversationID + "\x00" + d.WriteID
	if attempt > 0 {
		key += fmt.Sprintf("\x00attempt-%d", attempt)
	}
	sum := sha256.Sum256([]byte(key))
	return fmt.Sprintf("run-%x", sum[:16])
}

// MaxDocumentReturns is how many runs that judged a document may hand it back
// to its owner, in one conversation, before automatic publication of it stops
// (see DocumentReturnsHold for what happens to the next revision).
const MaxDocumentReturns = 3

// MaxDocumentAttempts is how many runs one confirmed document is given when
// each stops for a cause that judged nothing about it. The harness starts the
// next with the same stored text; once this many have stopped, the last is
// handed to the development manager as a stopped run, with the text kept on
// its record, rather than back to the owner to write again.
const MaxDocumentAttempts = 3

// DocumentRetry is what a document run that stopped without judging its
// document records about the run after it.
type DocumentRetry struct {
	// DevelopersAtStop is how many runs held a developer slot when this run's
	// checks were stopped by a time limit, plus this run, as builds that made
	// the next attempt wait for fewer developer runs recorded it. Nothing writes
	// or reads it now — the next attempt waits only for a free document landing
	// (see orchestrator's documentRetryWaited) — and it is kept so a record that
	// carries it still loads.
	DevelopersAtStop int `json:"developers_at_stop,omitempty"`
	// WaitedFor says what the next attempt waited for before it started, in
	// the words the owning conversation was told.
	WaitedFor string `json:"waited_for,omitempty"`
	// Next is the run the next attempt was started as.
	Next string `json:"next,omitempty"`
	// HandedOver says this was the last attempt, and the run was put to the
	// development manager as a stopped run.
	HandedOver bool `json:"handed_over,omitempty"`
}

// DocumentAttempt is which attempt at its document this run is, counted from
// zero, and -1 for a run that is not a document run or is none of them.
func (s State) DocumentAttempt() int {
	if s.Document == nil {
		return -1
	}
	for attempt := 0; attempt < MaxDocumentAttempts; attempt++ {
		if s.Document.RunIDFor(attempt) == s.RunID {
			return attempt
		}
	}
	return -1
}

// DocumentJudged reports whether a document run that ended without landing
// stopped on a judgement of the document: a check that ran and failed, the
// independent reviewer refusing it, a path the change may not touch, or a
// target document that changed after it was confirmed. Those are what its
// owner has to answer by revising it. Every other stop — a check stopped by a
// time limit, the forge or the network failing, the machine or the harness
// stopping, a harness step failing — said nothing about the document, so the
// same text is tried again and nothing is counted against it.
func (s State) DocumentJudged() bool {
	if s.ReplayConflict != nil || s.PathRefusal != nil {
		return true
	}
	switch s.RecordedStopClass() {
	case StopReview:
		return true
	case StopReviewBound:
		// A document whose reviewer's copy would be too large cannot be published
		// as it stands, so it goes back to its owner like a refused one
		// (docs/decisions/review-size-limits.md, decision 4).
		return true
	case StopChecks:
		return s.CheckFailure != nil
	}
	return false
}

// DocumentStoppedOnTime reports a document run whose checks were stopped by a
// time limit: a check's own, the stage's, or the deadline of the work that
// started it.
func (s State) DocumentStoppedOnTime() bool {
	class := s.RecordedStopClass()
	return class == StopCheckTimeout || class == CauseCheckStageBound.StopClass() || class == CauseCheckTimeLimit.StopClass()
}

// ErrDocumentNotPublishable marks a publication refused before any run was
// opened for it, because the confirmation it carries no longer holds: the
// approval policy or the integration setting changed since, or the saved
// candidate is not one the harness can publish. Trying it again unchanged is
// refused the same way, so its conversation stops trying rather than keeping it.
var ErrDocumentNotPublishable = errors.New("the document's confirmation no longer allows a reviewed publication")

// DocumentLinksRevisedError marks a publication refused before any run was
// opened for it, because a document it links to or supports was revised after
// it was confirmed. Its owner revises it or says it still agrees, which writes
// it again; the same text offered unchanged is refused the same way.
type DocumentLinksRevisedError struct {
	ConfirmedAt time.Time
	Revised     []DocumentLinkRevised
}

// DocumentLinkRevised is one linked document and when it was last revised.
type DocumentLinkRevised struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	RevisedAt time.Time `json:"revised_at"`
}

func (e *DocumentLinksRevisedError) Error() string {
	var named []string
	for _, r := range e.Revised {
		named = append(named, fmt.Sprintf("%s (%s) was revised at %s", r.ID, r.Path, r.RevisedAt.Local().Format("2006-01-02 15:04 MST")))
	}
	return fmt.Sprintf("documents it links to or supports were revised after it was confirmed at %s: %s", e.ConfirmedAt.Local().Format("2006-01-02 15:04 MST"), strings.Join(named, "; "))
}

// DocumentDelivery is the durable run result returned to its owning conversation.
type DocumentDelivery struct {
	RunID   string `json:"run_id"`
	Settled bool   `json:"settled"`
	Landed  bool   `json:"landed"`
	Detail  string `json:"detail"`
	// Judged says a settled run that did not land stopped on a judgement of the
	// document, which is the only return its owner revises for and the only one
	// counted toward MaxDocumentReturns. HandedOver says the attempts were spent
	// on stops that judged nothing and the last run went to the development
	// manager instead.
	Judged     bool `json:"judged,omitempty"`
	HandedOver bool `json:"handed_over,omitempty"`
	// Passed says the run passed its checks and review. It is set beside Landed
	// on a run that landed, and alone on one that waits for the operator's merge
	// because the project's integration is not automatic: neither hands the
	// document back to its owner.
	Passed bool `json:"passed,omitempty"`
	// Commit is the commit on the target branch the run landed the document in,
	// set beside Landed and empty on every other delivery.
	Commit string `json:"commit,omitempty"`
	// Retrying is what an unsettled delivery tells the owning role: that a run
	// stopped without judging the document and the next attempt is waiting or
	// will start at the next message. Empty for every other unsettled delivery.
	Retrying string `json:"retrying,omitempty"`
	// WaitingForSlot is the developer capacity that refused the run, where every
	// slot was taken and the document is waiting for one (see DocumentWait), and
	// nil otherwise.
	WaitingForSlot *CapacityError `json:"waiting_for_slot,omitempty"`
	// WaitingBehind is the run of another handoff of the same document still
	// publishing its copy, which kept this handoff's run from starting (see
	// PublishingAhead), and nil otherwise.
	WaitingBehind *DocumentAhead `json:"waiting_behind,omitempty"`
	// Outside is why the epics the operator named kept the run from starting,
	// and empty otherwise.
	Outside string `json:"outside,omitempty"`
	// Queued is where a run that passed the document waits to land, in the
	// words State.MergeQueueSays gives, set on an unsettled delivery whose
	// document waits in a merge queue and empty on every other.
	Queued string `json:"queued,omitempty"`
}

// MergeQueueSays is where a run's passed change waits to land, naming the queue
// entry and the pull request: in the harness's merge queue
// (State.AwaitingMergeQueue), or queued with the forge. It is empty for a run
// whose change waits in no merge queue. It is one phrase here because the
// run's work item, its owning conversation and `yoyo status` all say it, and a
// queued change that each said differently is the confusion this exists to end:
// a run that ended once its change was queued read, everywhere, like a run that
// had lost it.
func (s State) MergeQueueSays() string {
	pullRequest := ""
	if s.PullRequest != nil && s.PullRequest.Number > 0 {
		pullRequest = fmt.Sprintf(" on pull request #%d", s.PullRequest.Number)
	}
	switch {
	case s.AwaitingMergeQueue():
		queued := s.MergeQueue
		return fmt.Sprintf("it passed its checks and the independent review and waits in the merge queue for %s as entry %d (%s)%s, admitted %s; nothing has landed it or handed it back yet",
			queued.TargetBranch, queued.Order, queued.EntryID, pullRequest, queued.AdmittedAt.Local().Format("Jan 2 15:04 MST"))
	case s.Status == StatusSucceeded && s.PullRequest != nil && s.PullRequest.MergeQueued:
		return fmt.Sprintf("it passed its checks and the independent review and the forge queued the merge of pull request #%d; nothing has landed it or handed it back yet", s.PullRequest.Number)
	}
	return ""
}

// DocumentItemSays names the work item a document run is recorded against: the
// item the document's revision names, or the one the harness filed for the
// publication where it names none (State.DocumentItem). Empty where it has
// neither.
func (s State) DocumentItemSays() string {
	if s.Document == nil {
		return ""
	}
	if s.DocumentItem != "" {
		return s.DocumentItem
	}
	return DocumentAnswers(s.Document.Candidate)
}

// DocumentAnswers is the work item a confirmed document's latest revision names,
// or empty where it names none. The item is named by the revision reason's
// first word, which is how an owning role records the item a revision was
// written for ("yoyodyne-ifd.433.11: ...").
func DocumentAnswers(document artifact.ConfirmedDocument) string {
	latest, ok := document.WrittenRevision()
	if !ok {
		return ""
	}
	return ReasonAnswers(latest.Reason)
}

// ApprovalAnswers is the work item a confirmed document's latest approval names
// by its reason's first word, where that approval is newer than the document's
// latest revision, so it was recorded by this write rather than carried over
// from an earlier one; empty otherwise.
//
// A write that only places a document in the tree, or only approves it, keeps
// a short header whose changed line still names the earlier revision's item:
// a placement is not a revision that says something (artifact.Summary). The
// approval it records opens with the item that directed the write
// (artifact.DelegatedApprovalReason), so that is where such a write names it.
// Only the first word is read, so an approval that mentions an item later in
// its reason answers nothing.
func ApprovalAnswers(document artifact.ConfirmedDocument) string {
	approval, ok := document.Artifact.LatestApproval()
	if !ok || document.Settle != nil {
		// A settle records no approval, so any it carries is an earlier one.
		return ""
	}
	if latest, ok := document.Artifact.LatestRevision(); ok && !approval.At.After(latest.At) {
		return ""
	}
	return ReasonAnswers(approval.Reason)
}

// ReasonAnswers is the work item a revision reason names by its first word, or
// empty where it names none; see DocumentAnswers.
func ReasonAnswers(reason string) string {
	fields := strings.Fields(reason)
	if len(fields) == 0 {
		return ""
	}
	id := strings.TrimRight(fields[0], ":,;")
	if !strings.Contains(id, "-") || !beads.ValidIssueID(id) {
		return ""
	}
	return id
}

// DocumentStanding is where one confirmed document's runs stand, read from the
// run store without starting or continuing anything. Started says a run of the
// handoff is recorded, RunID names the latest one, and Delivery is what that
// run would settle as. A handoff with no run recorded — waiting for a document
// landing to free, or kept by the intake hold — has not started, so its owner
// may still replace or withdraw it.
type DocumentStanding struct {
	RunID    string           `json:"run_id,omitempty"`
	Started  bool             `json:"started,omitempty"`
	Delivery DocumentDelivery `json:"delivery"`
}

// Running reports a run that has started and not ended, including one that
// passed and waits in a merge queue: a new revision waits behind it.
func (d DocumentStanding) Running() bool { return d.Started && !d.Delivery.Settled }

// Finished reports a run that has ended, however it ended.
func (d DocumentStanding) Finished() bool { return d.Started && d.Delivery.Settled }

// HandedBack reports a run that ended without landing or passing the document,
// for any cause — refused by review, a failing check, or stopped short of the
// target branch: the revision no longer counts as its document's waiting
// revision.
func (d DocumentStanding) HandedBack() bool {
	return d.Finished() && !d.Delivery.Landed && !d.Delivery.Passed
}

// StandingApprovalPrefix opens the WriteID of a handoff that lands the
// operator's approval of a document as it already stands, recorded with
// `yoyo artifact approve` rather than in a conversation.
const StandingApprovalPrefix = "approval-"

// StandingApproval reports a handoff that lands only the operator's approval of
// a document as it already stands. No conversation and no provider wrote it:
// the document's text is what its owner last recorded, and what the run adds is
// the approval the operator gave on the command line.
func (d DocumentPublication) StandingApproval() bool {
	return d.ConversationID == "" && strings.HasPrefix(d.WriteID, StandingApprovalPrefix)
}

// Origin says where a handoff came from, in the words a run's record and its
// owner are told.
func (d DocumentPublication) Origin() string {
	if d.StandingApproval() {
		return fmt.Sprintf("the operator's approval of %s as it stands, given with yoyo artifact approve", d.Candidate.Artifact.ID)
	}
	return fmt.Sprintf("written by the %s in conversation %s at turn %d", d.Owner.Title(), d.ConversationID, d.Turn)
}

func (d DocumentPublication) Validate() error {
	if err := d.Candidate.Validate(); err != nil {
		return err
	}
	if err := artifact.Authorize(d.Owner, d.Candidate.Artifact.Kind); err != nil {
		return err
	}
	if len(d.Answers) > artifact.MaxWriteAnswers {
		return fmt.Errorf("document publication answers %d work items, limit is %d", len(d.Answers), artifact.MaxWriteAnswers)
	}
	for _, id := range d.Answers {
		if !beads.ValidIssueID(id) {
			return fmt.Errorf("document publication answers %q, which is not a work item identifier", id)
		}
	}
	if len(d.Covering) > artifact.MaxWriteAnswers {
		return fmt.Errorf("document publication covers the code of %d work items, limit is %d", len(d.Covering), artifact.MaxWriteAnswers)
	}
	for _, id := range d.Covering {
		if !beads.ValidIssueID(id) {
			return fmt.Errorf("document publication covers the code of %q, which is not a work item identifier", id)
		}
	}
	for _, id := range d.ForChildLinks {
		if err := domain.ValidateIdentifier("child document id", id); err != nil {
			return err
		}
	}
	if d.Retried != nil {
		if err := d.Retried.Validate(); err != nil {
			return err
		}
	}
	if d.CountRestarted != nil {
		if err := d.CountRestarted.Validate(); err != nil {
			return err
		}
	}
	if d.Released != nil {
		if err := d.Released.Validate(); err != nil {
			return err
		}
		if d.Released.Decision != DocumentReturnsRelease {
			return errors.New("a released publication must carry a release")
		}
	}
	switch {
	case d.StandingApproval():
		if !d.Candidate.OperatorApproved() || d.Turn != 0 || len(d.WriteID) <= len(StandingApprovalPrefix) {
			return errors.New("a standing approval's publication must carry the operator's approval and name the approval it lands")
		}
	case !strings.HasPrefix(d.ConversationID, "chat-") || !strings.HasPrefix(d.WriteID, "document-") || d.Turn < 1 || !domain.Backend(d.AuthorBackend).Valid() || strings.TrimSpace(d.AuthorModel) == "":
		return errors.New("document publication must name its owning conversation, write, turn, and author provider")
	}
	revision, recorded := d.Candidate.WrittenRevision()
	if !recorded || revision.By != d.Owner {
		return errors.New("document publication names a different role from its last author")
	}
	if d.Candidate.Settle != nil {
		// The document's approval is an earlier revision's, and says nothing
		// of this one.
		return nil
	}
	// The setting the harness confirmed under decides, as it did at confirmation;
	// the candidate's own validation has already refused product intent recorded
	// under any other setting.
	approval, _ := d.Candidate.Artifact.LatestApproval()
	if artifact.IntentPolicy(approval.Policy) && !artifact.ConsistentIntentClaim(revision) {
		return errors.New("automatic publication cannot confirm a change of fundamental intent")
	}
	if approval.By == artifact.ApproverProductManager && d.Owner != domain.RoleProductManager {
		return errors.New("only the Lead Product Manager's own document can carry her approval")
	}
	return nil
}

// DocumentRuns lists every run that published a copy of the document with the
// given id, chosen by the run index (runindex.go). A record that will not read
// is left out rather than refusing the listing: what is asked of it is which
// earlier copies' pull requests to close, and a copy missed is a request left
// open for the next run of the document, not a run started twice.
func (s *Store) DocumentRuns(id string) ([]State, error) {
	return s.indexed("document "+id, func(entry runIndexEntry) bool { return entry.Document == id },
		func(unreadableRun) bool { return false }, func(state State) bool { return documentOf(state) == id })
}

// DocumentRunsAnswering lists every document run whose document answers one
// work item (DocumentPublication.AnsweredItems), most recently started first,
// chosen by the run index. A document run is filed under its own run
// identifier, so Runs never finds it for the item it answers; epic status asks
// this to find the document that is a closed ruling or design member's change
// (docs/designs/epic-mode-design.md, section 4, "When a member is done"). A record
// that will not read is left out rather than refusing the listing, as for
// DocumentRuns: a document missed leaves its member named for the Lead Product
// Manager, which is what status says without this.
func (s *Store) DocumentRunsAnswering(workItemID string) ([]State, error) {
	id := strings.TrimSpace(workItemID)
	if id == "" {
		return nil, errors.New("a work item is required to find the documents that answer it")
	}
	states, err := s.indexed("answering "+id, func(entry runIndexEntry) bool { return slices.Contains(entry.Answers, id) },
		func(unreadableRun) bool { return false },
		func(state State) bool {
			return state.Document != nil && slices.Contains(state.Document.AnsweredItems(), id)
		})
	if err != nil {
		return nil, err
	}
	NewestFirst(states)
	return states, nil
}
