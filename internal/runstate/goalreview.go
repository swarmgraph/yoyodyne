package runstate

// The record of the unmet-goal reviews (docs/designs/unmet-goal-review.md).
//
// Two things are kept, because the next review needs both. Each review is
// recorded as it starts — when, why, the goals it goes through and their
// fingerprints, the goals it found unchanged and since when, and the items the
// operator raised on purpose — and what became of it once its pass is over.
// And, for each goal, the fingerprint and start time of the last review that
// went through it and completed, which is what the next review compares
// against. A review whose pass did not complete leaves that second half alone,
// so a goal nobody actually went through is never said to be unchanged since.
//
// Recording the daily review is also what makes it once a day: the record is
// locked across every Yoyodyne process, and a second daily review for a day
// already recorded is refused, so two sessions pulling at 09:00 start one. A
// review started because developers had nothing to start is made once for its
// stretch of idleness the same way: it is recorded with when the stretch began,
// and a second for the same stretch is refused, whether the first started a
// pass or found every goal unchanged and started none. The warning that a
// stretch went on an hour past its limit with no review finished is recorded
// as the stretch it was filed for, so it too is filed once.
//
// A review goes through two passes in turn: the architect's, which writes one
// entry for each goal it goes through, and the Lead Product Manager's, which is
// handed those entries. The record says which stage a review is at, and what the
// architect's pass came to, so the second pass is started once, by whichever
// process reaches it first, after the first ends or an hour has passed.
//
// The record is read at every pull, so only the newest few finished reviews
// keep what they said in full; older ones keep when they ran and what became of
// them (MaxGoalReviewsInFull).
//
// It lives under the state root beside the other passes' bookkeeping, never in
// the repository: it is the harness's record, not anything a person edits.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goalreview"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// GoalReviewsSchemaVersion is the shape of the stored record.
const GoalReviewsSchemaVersion = 1

// MaxGoalReviewsKept bounds how many reviews the record keeps, newest last. The
// record is read at every pull, and each review carries its report.
const MaxGoalReviewsKept = 30

// MaxGoalReviewsInFull is how many of the newest finished reviews keep their
// report, their goals and the architect's entries. An older finished review
// keeps when it ran, why, and what became of it, and is marked trimmed, so the
// record read at every pull stays small however many goals and items a review
// read. A review not yet finished is always kept in full, because finishing it
// reads its goals.
const MaxGoalReviewsInFull = 3

// GoalReviewArchitectWait is how long the Lead Product Manager's pass waits on
// the architect's before it goes on without her account
// (docs/designs/unmet-goal-review.md, section 2).
const GoalReviewArchitectWait = time.Hour

const (
	goalReviewsDirectory = "product-manager"
	goalReviewsFile      = "goal-reviews.json"
	goalReviewsLockFile  = ".goal-reviews.lock"
)

// The triggers of a review.
const (
	// GoalReviewDaily is the review that runs once a day.
	GoalReviewDaily = "daily"
	// GoalReviewIdle is the review started because developer slots had nothing
	// to start for as long as the configured limit.
	GoalReviewIdle = "idle"
)

// What became of a review.
const (
	// GoalReviewWaitingOnArchitect is a review whose architect's pass has been
	// started and whose Lead Product Manager's pass has not.
	GoalReviewWaitingOnArchitect = "waiting on the architect"
	// GoalReviewStarted is a review whose Lead Product Manager's pass has been
	// started and has not finished.
	GoalReviewStarted = "started"
	// GoalReviewCompleted is a review whose pass completed.
	GoalReviewCompleted = "completed"
	// GoalReviewNothingChanged is a review in which every goal was unchanged,
	// so no pass was started and no provider call was spent.
	GoalReviewNothingChanged = "nothing changed"
	// GoalReviewNotCompleted is a review whose pass did not complete.
	GoalReviewNotCompleted = "not completed"
)

// GoalReviewNothingChangedReason is what a review that started no pass says
// about why.
const GoalReviewNothingChangedReason = "It started no pass and spent no provider call, because every goal is unchanged since a review last went through it."

// ErrGoalReviewRecorded is what recording a daily review for a day that
// already has one, or an idle review for a stretch that already has one,
// unwraps to.
var ErrGoalReviewRecorded = errors.New("a daily review is already recorded for that day")

// ErrGoalReviewLeadStarted is what starting the Lead Product Manager's pass of
// a review that is no longer waiting on the architect unwraps to: another
// process started it first.
var ErrGoalReviewLeadStarted = errors.New("the review's Lead Product Manager's pass has already been started")

// GoalReviewed is what the last completed review that went through a goal
// read, and when that review started.
type GoalReviewed struct {
	Fingerprint string    `json:"fingerprint"`
	ReviewedAt  time.Time `json:"reviewed_at"`
	// ArchitectEntry is the architect's last entry for the goal, which the
	// next review's fingerprint reads.
	ArchitectEntry string `json:"architect_entry,omitempty"`
}

// GoalReviewEntry is one goal in one review.
type GoalReviewEntry struct {
	Goal        string `json:"goal"`
	Fingerprint string `json:"fingerprint"`
	// Basis is the fingerprint without the architect's entry, which her entry
	// written during the review is folded into as it completes.
	Basis string `json:"basis,omitempty"`
	// Since is, on an unchanged goal, when the review that last went through it
	// started.
	Since time.Time `json:"since,omitempty"`
}

// GoalArchitectEntry is the architect's entry for one goal, in words.
type GoalArchitectEntry struct {
	Goal  string `json:"goal"`
	Entry string `json:"entry"`
}

// GoalReviewArchitect is the architect's pass of one review.
type GoalReviewArchitect struct {
	// Task is the recurring task of hers the pass was taken as.
	Task      string    `json:"task"`
	StartedAt time.Time `json:"started_at"`
	// Outcome is GoalReviewStarted, GoalReviewCompleted, or
	// GoalReviewNotCompleted.
	Outcome    string    `json:"outcome"`
	Problem    string    `json:"problem,omitempty"`
	FinishedAt time.Time `json:"finished_at,omitempty"`
	// Entries are her entries for the goals the review goes through, in the
	// order her account gave them.
	Entries []GoalArchitectEntry `json:"entries,omitempty"`
}

// Running reports an architect's pass that has started and not ended.
func (a *GoalReviewArchitect) Running() bool {
	return a != nil && a.Outcome == GoalReviewStarted
}

// GoalReview is one review.
type GoalReview struct {
	Trigger string `json:"trigger"`
	// Day is the operator's local day a daily review is for.
	Day string `json:"day,omitempty"`
	// IdleSince is, on a review started because developers had nothing to
	// start, when that stretch of idleness began. One stretch has one review.
	IdleSince time.Time `json:"idle_since,omitzero"`
	// Reason is why the review ran, and, where it started no pass, why not.
	Reason    string    `json:"reason,omitempty"`
	StartedAt time.Time `json:"started_at"`
	// GoneThrough is the goals the review's pass goes through: every goal
	// changed since a review last went through it.
	GoneThrough []GoalReviewEntry `json:"gone_through,omitempty"`
	// Unchanged is the goals said in one line and not gone through again.
	Unchanged []GoalReviewEntry `json:"unchanged,omitempty"`
	// Raised is the open items carrying the label the operator's raising puts
	// on an item.
	Raised []string `json:"raised,omitempty"`
	// Report is what the review said, as its pass was handed it or, where no
	// pass was needed, as it stands.
	Report string `json:"report,omitempty"`
	// Architect is the architect's pass, which goes first, and nil where no
	// recurring task of hers is configured.
	Architect *GoalReviewArchitect `json:"architect,omitempty"`
	// LeadStartedAt is when the Lead Product Manager's pass was started.
	LeadStartedAt time.Time `json:"lead_started_at,omitempty"`
	// WithoutArchitect is the goals her pass went through without an entry
	// from the architect.
	WithoutArchitect []string  `json:"without_architect,omitempty"`
	Outcome          string    `json:"outcome"`
	Problem          string    `json:"problem,omitempty"`
	FinishedAt       time.Time `json:"finished_at,omitempty"`
	// WarnedAt is when the warning that the review could not run was filed.
	// One review files it once.
	WarnedAt time.Time `json:"warned_at,omitempty"`
	// Trimmed marks an older review whose report, goals, and entries have been
	// dropped; see MaxGoalReviewsInFull.
	Trimmed bool `json:"trimmed,omitempty"`
}

// Finished reports a review whose passes are over, or that needed none.
func (r GoalReview) Finished() bool {
	return r.Outcome != GoalReviewStarted && r.Outcome != GoalReviewWaitingOnArchitect
}

// LeadDue reports whether the Lead Product Manager's pass of a review waiting
// on the architect may start at now: once the architect's pass has ended, or
// GoalReviewArchitectWait after the review started.
func (r GoalReview) LeadDue(now time.Time) bool {
	if r.Outcome != GoalReviewWaitingOnArchitect {
		return false
	}
	return !r.Architect.Running() || !now.Before(r.StartedAt.Add(GoalReviewArchitectWait))
}

// ArchitectEntry is the architect's entry for a goal in this review.
func (r GoalReview) ArchitectEntry(goal string) (string, bool) {
	if r.Architect == nil {
		return "", false
	}
	for _, entry := range r.Architect.Entries {
		if entry.Goal == goal {
			return entry.Entry, true
		}
	}
	return "", false
}

// GoalReviews is the record.
type GoalReviews struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	// Goals is, by goal reference, the last completed review that went through
	// each goal.
	Goals map[string]GoalReviewed `json:"goals,omitempty"`
	// Reviews is the most recent reviews, oldest first.
	Reviews []GoalReview `json:"reviews,omitempty"`
	// IdleWarned is the start of the stretch of idleness for which the warning
	// that no review finished an hour past its limit was last filed.
	IdleWarned time.Time `json:"idle_warned,omitzero"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Daily is the daily review recorded for a day, if any.
func (r GoalReviews) Daily(day string) (GoalReview, bool) {
	for index := len(r.Reviews) - 1; index >= 0; index-- {
		if review := r.Reviews[index]; review.Trigger == GoalReviewDaily && review.Day == day {
			return review, true
		}
	}
	return GoalReview{}, false
}

// Idle is the review started for the stretch of idleness that began at since,
// if any.
func (r GoalReviews) Idle(since time.Time) (GoalReview, bool) {
	for index := len(r.Reviews) - 1; index >= 0; index-- {
		if review := r.Reviews[index]; review.Trigger == GoalReviewIdle && review.IdleSince.Equal(since) {
			return review, true
		}
	}
	return GoalReview{}, false
}

// FinishedSince reports a review that went through its goals, or found every
// one unchanged, and finished at or after at.
func (r GoalReviews) FinishedSince(at time.Time) bool {
	for _, review := range r.Reviews {
		if (review.Outcome == GoalReviewCompleted || review.Outcome == GoalReviewNothingChanged) && !review.FinishedAt.Before(at) {
			return true
		}
	}
	return false
}

// Last is the most recent review, if any.
func (r GoalReviews) Last() (GoalReview, bool) {
	if len(r.Reviews) == 0 {
		return GoalReview{}, false
	}
	return r.Reviews[len(r.Reviews)-1], true
}

// Validate reports every contract violation in the record at once.
func (r GoalReviews) Validate() error {
	var problems []error
	if r.SchemaVersion != GoalReviewsSchemaVersion {
		problems = append(problems, fmt.Errorf("goal review record schema version %d is not supported", r.SchemaVersion))
	}
	if err := domain.ValidateIdentifier("product id", string(r.ProductID)); err != nil {
		problems = append(problems, err)
	}
	for goal, reviewed := range r.Goals {
		if strings.TrimSpace(goal) == "" || reviewed.Fingerprint == "" || reviewed.ReviewedAt.IsZero() {
			problems = append(problems, fmt.Errorf("goal %q must be recorded with a fingerprint and the time of the review that went through it", goal))
		}
	}
	for index, review := range r.Reviews {
		if review.Trigger == "" || review.StartedAt.IsZero() || review.Outcome == "" {
			problems = append(problems, fmt.Errorf("reviews[%d] must say why it ran, when it started, and what became of it", index))
		}
		if review.Trigger == GoalReviewDaily && review.Day == "" {
			problems = append(problems, fmt.Errorf("reviews[%d] is a daily review with no day", index))
		}
		if review.Trigger == GoalReviewIdle && review.IdleSince.IsZero() {
			problems = append(problems, fmt.Errorf("reviews[%d] was started by idle developers and does not say when they began to be idle", index))
		}
		if architect := review.Architect; architect != nil && (architect.Task == "" || architect.Outcome == "") {
			problems = append(problems, fmt.Errorf("reviews[%d] has an architect's pass that does not say which task it was or what became of it", index))
		}
	}
	if len(r.Reviews) > MaxGoalReviewsKept {
		problems = append(problems, fmt.Errorf("%d reviews recorded, limit is %d", len(r.Reviews), MaxGoalReviewsKept))
	}
	if r.UpdatedAt.IsZero() {
		problems = append(problems, errors.New("updated_at is required"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("invalid goal review record: %w", err)
	}
	return nil
}

// GoalReviewStore keeps the record for one product.
type GoalReviewStore struct {
	root      string
	productID domain.ProductID
}

// NewGoalReviewStore opens the record kept under a state root.
func NewGoalReviewStore(root string, productID domain.ProductID) (*GoalReviewStore, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("state root must be an absolute path")
	}
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	return &GoalReviewStore{root: home.ProductDirectory(root, string(productID)), productID: productID}, nil
}

// GoalReviews is the record for this run store's product.
func (s *Store) GoalReviews() *GoalReviewStore {
	return &GoalReviewStore{root: filepath.Dir(s.root), productID: s.productID}
}

// Path names the record, so a failure can say where it is.
func (s *GoalReviewStore) Path() string {
	return filepath.Join(s.root, goalReviewsDirectory, goalReviewsFile)
}

// Load reads the record. No record is the ordinary answer before the first
// review; one that cannot be read is a failure, because reading past it as
// empty would go through every goal again and could start a second review on a
// day that has one.
func (s *GoalReviewStore) Load() (GoalReviews, bool, error) {
	stored, err := os.ReadFile(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return GoalReviews{}, false, nil
	}
	if err != nil {
		return GoalReviews{}, false, fmt.Errorf("read the goal review record: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimSpace(stored)))
	decoder.DisallowUnknownFields()
	var record GoalReviews
	if err := decoder.Decode(&record); err != nil {
		return GoalReviews{}, false, fmt.Errorf("decode the goal review record at %s: %w", s.Path(), err)
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return GoalReviews{}, false, fmt.Errorf("decode the goal review record at %s: %w", s.Path(), err)
	}
	if err := record.Validate(); err != nil {
		return GoalReviews{}, false, err
	}
	if record.ProductID != s.productID {
		return GoalReviews{}, false, fmt.Errorf("the goal review record at %s belongs to product %q, not %q", s.Path(), record.ProductID, s.productID)
	}
	return record, true, nil
}

// Begin records a review as it starts. A daily review for a day that already
// has one, and a review for a stretch of idleness that already has one, are
// refused with ErrGoalReviewRecorded. A review with no goal to go through needs
// no pass, so it is recorded as finished, with nothing changed, and its reason
// says it started none and why. Goals no longer read are dropped from the
// per-goal record.
func (s *GoalReviewStore) Begin(ctx context.Context, review GoalReview, goals []string) (GoalReviews, error) {
	return s.update(ctx, review.StartedAt, func(record *GoalReviews) error {
		switch review.Trigger {
		case GoalReviewDaily:
			if _, found := record.Daily(review.Day); found {
				return fmt.Errorf("%w: %s", ErrGoalReviewRecorded, review.Day)
			}
		case GoalReviewIdle:
			review.IdleSince = review.IdleSince.UTC()
			if _, found := record.Idle(review.IdleSince); found {
				return fmt.Errorf("%w: the stretch of idleness from %s", ErrGoalReviewRecorded, review.IdleSince.Format(time.RFC3339))
			}
		}
		review.StartedAt = review.StartedAt.UTC()
		review.Outcome = GoalReviewStarted
		switch {
		case len(review.GoneThrough) == 0:
			review.Outcome = GoalReviewNothingChanged
			review.FinishedAt = review.StartedAt
			review.Architect = nil
			review.Reason = boundedSweepText(strings.TrimSpace(strings.TrimSpace(review.Reason) + " " + GoalReviewNothingChangedReason))
		case review.Architect != nil:
			review.Outcome = GoalReviewWaitingOnArchitect
			review.Architect.Outcome = GoalReviewStarted
			review.Architect.StartedAt = review.Architect.StartedAt.UTC()
		}
		// A review still waiting on the architect when the next one starts never
		// reached its second pass, and is said so rather than left waiting.
		for index := range record.Reviews {
			if earlier := &record.Reviews[index]; earlier.Outcome == GoalReviewWaitingOnArchitect {
				earlier.Outcome = GoalReviewNotCompleted
				earlier.Problem = "the next review started before the Lead Product Manager's pass of this one did"
				earlier.FinishedAt = review.StartedAt
			}
		}
		record.Reviews = append(record.Reviews, review)
		if extra := len(record.Reviews) - MaxGoalReviewsKept; extra > 0 {
			record.Reviews = append([]GoalReview(nil), record.Reviews[extra:]...)
		}
		current := make(map[string]bool, len(goals))
		for _, goal := range goals {
			current[goal] = true
		}
		for goal := range record.Goals {
			if !current[goal] {
				delete(record.Goals, goal)
			}
		}
		return nil
	})
}

// Finish records what became of the review that started at startedAt. A
// review whose pass completed records each goal it went through as gone
// through at its start, with the fingerprint it read; one that did not records
// why, and leaves the goals as they were.
func (s *GoalReviewStore) Finish(ctx context.Context, startedAt time.Time, completed bool, problem string, at time.Time) (GoalReviews, error) {
	return s.update(ctx, at, func(record *GoalReviews) error {
		for index := len(record.Reviews) - 1; index >= 0; index-- {
			review := &record.Reviews[index]
			if !review.StartedAt.Equal(startedAt.UTC()) {
				continue
			}
			review.FinishedAt = at.UTC()
			if !completed {
				review.Outcome = GoalReviewNotCompleted
				review.Problem = boundedSweepText(problem)
				return nil
			}
			review.Outcome = GoalReviewCompleted
			if record.Goals == nil {
				record.Goals = map[string]GoalReviewed{}
			}
			for _, entry := range review.GoneThrough {
				// The architect's entry from this review stands where she wrote
				// one; otherwise the one the review's fingerprint already read.
				reviewed := GoalReviewed{Fingerprint: entry.Fingerprint, ReviewedAt: review.StartedAt, ArchitectEntry: record.Goals[entry.Goal].ArchitectEntry}
				if written, found := review.ArchitectEntry(entry.Goal); found && entry.Basis != "" {
					reviewed.ArchitectEntry = written
					reviewed.Fingerprint = goalreview.WithEntry(entry.Basis, written)
				}
				record.Goals[entry.Goal] = reviewed
			}
			return nil
		}
		return fmt.Errorf("no review that started at %s is recorded", startedAt.UTC().Format(time.RFC3339))
	})
}

// ArchitectDone records what the architect's pass of the review that started
// at startedAt came to, with her entries for its goals.
func (s *GoalReviewStore) ArchitectDone(ctx context.Context, startedAt time.Time, completed bool, problem string, entries []GoalArchitectEntry, at time.Time) (GoalReviews, error) {
	return s.update(ctx, at, func(record *GoalReviews) error {
		review, err := record.started(startedAt)
		if err != nil {
			return err
		}
		if review.Architect == nil {
			return fmt.Errorf("the review that started at %s has no architect's pass", startedAt.UTC().Format(time.RFC3339))
		}
		review.Architect.FinishedAt = at.UTC()
		review.Architect.Entries = entries
		review.Architect.Outcome = GoalReviewCompleted
		if !completed {
			review.Architect.Outcome = GoalReviewNotCompleted
			review.Architect.Problem = boundedSweepText(problem)
		}
		return nil
	})
}

// Lead records the Lead Product Manager's pass of the review that started at
// startedAt as started, with the goals it goes through without an entry from
// the architect. A review no longer waiting on the architect is refused with
// ErrGoalReviewLeadStarted, which is what makes the pass start once across
// every process.
func (s *GoalReviewStore) Lead(ctx context.Context, startedAt time.Time, without []string, at time.Time) (GoalReviews, error) {
	return s.update(ctx, at, func(record *GoalReviews) error {
		review, err := record.started(startedAt)
		if err != nil {
			return err
		}
		if review.Outcome != GoalReviewWaitingOnArchitect {
			return fmt.Errorf("%w: the review that started at %s is %s", ErrGoalReviewLeadStarted, startedAt.UTC().Format(time.RFC3339), review.Outcome)
		}
		review.Outcome = GoalReviewStarted
		review.LeadStartedAt = at.UTC()
		review.WithoutArchitect = without
		return nil
	})
}

// Warned records that the warning that the review could not run was filed,
// and reports false where it already had been, so it is filed once.
func (s *GoalReviewStore) Warned(ctx context.Context, startedAt time.Time, at time.Time) (bool, error) {
	first := false
	_, err := s.update(ctx, at, func(record *GoalReviews) error {
		review, err := record.started(startedAt)
		if err != nil {
			return err
		}
		if review.WarnedAt.IsZero() {
			review.WarnedAt, first = at.UTC(), true
		}
		return nil
	})
	return first, err
}

// IdleWarned records that the warning that developers stayed idle an hour past
// the limit with no review finished was filed for the stretch that began at
// since, and reports false where it already had been, so it is filed once for
// a stretch.
func (s *GoalReviewStore) IdleWarned(ctx context.Context, since time.Time, at time.Time) (bool, error) {
	first := false
	_, err := s.update(ctx, at, func(record *GoalReviews) error {
		if !record.IdleWarned.Equal(since.UTC()) {
			record.IdleWarned, first = since.UTC(), true
		}
		return nil
	})
	return first, err
}

// started is the review that started at startedAt.
func (r *GoalReviews) started(startedAt time.Time) (*GoalReview, error) {
	for index := len(r.Reviews) - 1; index >= 0; index-- {
		if r.Reviews[index].StartedAt.Equal(startedAt.UTC()) {
			return &r.Reviews[index], nil
		}
	}
	return nil, fmt.Errorf("no review that started at %s is recorded", startedAt.UTC().Format(time.RFC3339))
}

// trim drops what older finished reviews said, keeping the newest
// MaxGoalReviewsInFull finished ones and every unfinished one in full.
func (r *GoalReviews) trim() {
	full := 0
	for index := len(r.Reviews) - 1; index >= 0; index-- {
		review := &r.Reviews[index]
		if !review.Finished() || review.Trimmed {
			continue
		}
		if full < MaxGoalReviewsInFull {
			full++
			continue
		}
		review.Report, review.GoneThrough, review.Unchanged, review.Raised, review.WithoutArchitect = "", nil, nil, nil, nil
		if review.Architect != nil {
			review.Architect.Entries = nil
		}
		review.Trimmed = true
	}
}

func (s *GoalReviewStore) update(ctx context.Context, at time.Time, change func(*GoalReviews) error) (GoalReviews, error) {
	release, err := s.lock(ctx)
	if err != nil {
		return GoalReviews{}, err
	}
	defer release()

	record, _, err := s.Load()
	if err != nil {
		return GoalReviews{}, err
	}
	if err := change(&record); err != nil {
		return GoalReviews{}, err
	}
	if len(record.Goals) == 0 {
		record.Goals = nil
	}
	record.trim()
	if at.IsZero() {
		at = time.Now()
	}
	record.SchemaVersion = GoalReviewsSchemaVersion
	record.ProductID = s.productID
	record.UpdatedAt = at.UTC()
	if err := record.Validate(); err != nil {
		return GoalReviews{}, err
	}
	encoded, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return GoalReviews{}, fmt.Errorf("encode the goal review record: %w", err)
	}
	confined, err := repowrite.NewRoot(s.root)
	if err != nil {
		return GoalReviews{}, fmt.Errorf("resolve the product's state directory: %w", err)
	}
	if _, err := confined.WriteFile(filepath.Join(goalReviewsDirectory, goalReviewsFile), append(encoded, '\n')); err != nil {
		return GoalReviews{}, fmt.Errorf("record the goal review: %w", err)
	}
	return record, nil
}

// lock serializes the read-modify-write of the record across every Yoyodyne
// process.
func (s *GoalReviewStore) lock(ctx context.Context) (func(), error) {
	directory := filepath.Join(s.root, goalReviewsDirectory)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("create the goal review record's directory: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(directory, goalReviewsLockFile), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the goal review record's lock: %w", err)
	}
	if err := lockStateFile(ctx, file); err != nil {
		file.Close()
		return nil, fmt.Errorf("lock the goal review record: %w", err)
	}
	return func() { _ = releaseStateFile(file) }, nil
}
