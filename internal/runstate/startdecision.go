package runstate

// The development manager's decision to start one ready item directly, when the
// scheduler's pull of ready work fails (docs/designs/starting-an-item-directly.md).
//
// It is kept on the item's own triage record, through that record's one way of
// saving, rather than in a file of its own: the standing decision is the record
// that a start is still owed, and nothing else holds it. It is kept apart from
// the decisions about runs (TriageCounters.Decisions) because it answers no
// stop, and every reader of those reads each one as about a run.
//
// One stands per item, and a later one replaces it. It is settled in place, by
// the harness: when the start is claimed just before the run starts, which is
// what keeps one decision from starting two runs; when a refusal that will not
// pass by itself is found; or when another route started the item first.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// startDecisionKeyPrefix is what a start decision's key opens with, followed by
// the item it starts. No run identifier opens with it, so the key never names a
// stop.
const startDecisionKeyPrefix = "start:"

// StartDecisionKey is the key a start decision on one item is recorded under.
func StartDecisionKey(workItemID string) string {
	return startDecisionKeyPrefix + strings.TrimSpace(workItemID)
}

// StartDecisionItem is the item a start decision's key names, and whether the
// key is one.
func StartDecisionItem(key string) (string, bool) {
	item, keyed := strings.CutPrefix(strings.TrimSpace(key), startDecisionKeyPrefix)
	item = strings.TrimSpace(item)
	return item, keyed && item != ""
}

// How a start decision was settled.
const (
	// StartSettledStarted is the start claimed for the run it began.
	StartSettledStarted = "started"
	// StartSettledRefused is a refusal that will not pass by itself: the item
	// closed, parked, carried in a role's conversation, or labelled needs-design.
	StartSettledRefused = "refused"
	// StartSettledStartedElsewhere is another route, such as the ordinary pull,
	// having started the item after the decision was recorded.
	StartSettledStartedElsewhere = "started-elsewhere"
)

// StartSettlement is what became of one start decision.
type StartSettlement struct {
	How string `json:"how"`
	// RunID is the run that started the item: the one this decision started, or
	// the one another route did. It is empty on a refusal, and on a start claimed
	// whose run is not on record yet.
	RunID     string    `json:"run_id,omitempty"`
	Reason    string    `json:"reason"`
	SettledAt time.Time `json:"settled_at"`
}

// StartDecision is a start decision and what became of it.
type StartDecision struct {
	TriageDecision
	Settled *StartSettlement `json:"settled,omitempty"`
}

// Standing reports a start decision nothing has settled yet.
func (d StartDecision) Standing() bool { return d.Settled == nil }

func (d StartDecision) validate(workItemID string) error {
	var problems []error
	if d.Decision != TriageDecisionStart {
		problems = append(problems, fmt.Errorf("the start decision is recorded as %q", d.Decision))
	}
	if err := d.TriageDecision.Validate(); err != nil {
		problems = append(problems, err)
	}
	if item, _ := StartDecisionItem(d.RunID); workItemID != "" && item != strings.TrimSpace(workItemID) {
		problems = append(problems, fmt.Errorf("the start decision is keyed %q on the record of %s", d.RunID, workItemID))
	}
	if settled := d.Settled; settled != nil {
		switch settled.How {
		case StartSettledStarted, StartSettledRefused, StartSettledStartedElsewhere:
		default:
			problems = append(problems, fmt.Errorf("%q is not how a start decision is settled", settled.How))
		}
		if strings.TrimSpace(settled.Reason) == "" {
			problems = append(problems, errors.New("a settled start decision says why"))
		}
		if len(settled.Reason) > MaxTriageDecisionReasonBytes {
			problems = append(problems, fmt.Errorf("the settlement reason is %d bytes, limit is %d", len(settled.Reason), MaxTriageDecisionReasonBytes))
		}
		if settled.RunID != "" && !ValidRunID(settled.RunID) {
			problems = append(problems, fmt.Errorf("%q is not a run identifier", settled.RunID))
		}
		if settled.SettledAt.IsZero() {
			problems = append(problems, errors.New("a settled start decision says when"))
		}
	}
	return errors.Join(problems...)
}

// StandingStart is one standing start decision and the item it starts.
type StandingStart struct {
	WorkItemID string
	Decision   StartDecision
}

// StartLimitError refuses a start decision past the number that may stand at
// once, which is the number of developer slots, naming the ones that stand.
type StartLimitError struct {
	Limit    int
	Standing []string
}

func (e StartLimitError) Error() string {
	return fmt.Sprintf("%d start decision(s) already stand (%s), and at most as many may stand at once as the project has developer slots, which is %d; a start decision is a way round a failing pull of ready work, not a second backlog, so wait for one of those to start or be settled",
		len(e.Standing), strings.Join(e.Standing, ", "), e.Limit)
}

// ErrStartNotStanding is a claim or settlement of a start decision that is no
// longer the one standing: carried out already, settled, or replaced.
var ErrStartNotStanding = errors.New("the start decision is no longer standing")

// StandingStarts is every standing start decision, oldest first. A record that
// cannot be read fails the whole reading, because a decision nobody could read
// is not one nobody made.
func (s *TriageStore) StandingStarts() ([]StandingStart, error) {
	all, err := s.All()
	if err != nil {
		return nil, err
	}
	var standing []StandingStart
	for _, counters := range all {
		if counters.Start != nil && counters.Start.Standing() {
			standing = append(standing, StandingStart{WorkItemID: counters.WorkItemID, Decision: *counters.Start})
		}
	}
	slices.SortStableFunc(standing, func(a, b StandingStart) int {
		return a.Decision.DecidedAt.Compare(b.Decision.DecidedAt)
	})
	return standing, nil
}

// RecordStartDecision records a start decision on one item, in place of any
// earlier one, and refuses it where limit start decisions on other items stand
// already. What refuses a start because of the item itself is the caller's to
// ask first; this holds the record and the limit.
//
// The limit is counted from every item's record and the decision written under
// this item's lock alone, so two decisions recorded at the same moment on two
// items can both pass a count that leaves room for one. Either still starts
// only into a free slot, so what that costs is one more decision standing than
// the limit allows, not one more run.
func (s *TriageStore) RecordStartDecision(ctx context.Context, workItemID string, decision TriageDecision, at time.Time, limit int) (TriageCounters, error) {
	id := strings.TrimSpace(workItemID)
	when := at
	if when.IsZero() {
		when = time.Now()
	}
	decision.Decision = TriageDecisionStart
	decision.RunID = StartDecisionKey(id)
	prepared, err := prepareTriageDecision(decision, when)
	if err != nil {
		return TriageCounters{}, err
	}
	standing, err := s.StandingStarts()
	if err != nil {
		return TriageCounters{}, fmt.Errorf("read the start decisions already standing: %w", err)
	}
	var others []string
	for _, start := range standing {
		if start.WorkItemID != id {
			others = append(others, start.WorkItemID)
		}
	}
	if limit < 1 {
		limit = 1
	}
	if len(others) >= limit {
		return TriageCounters{}, StartLimitError{Limit: limit, Standing: others}
	}
	return s.update(ctx, id, when, func(counters *TriageCounters) error {
		counters.Start = &StartDecision{TriageDecision: prepared}
		return nil
	})
}

// ClaimStart settles the standing start decision on one item as started, before
// the run it starts is begun, and refuses one that is not the decision recorded
// at decidedAt or is settled already. It is the one write that lets the
// decision start a run, so two passes carrying out the same decision start one.
func (s *TriageStore) ClaimStart(ctx context.Context, workItemID string, decidedAt, at time.Time) (StartDecision, error) {
	return s.settleStart(ctx, workItemID, decidedAt, StartSettlement{
		How:       StartSettledStarted,
		Reason:    "carried out: the harness claimed it to start the item's run",
		SettledAt: at,
	})
}

// SettleStart settles the standing start decision on one item otherwise than by
// starting it: a refusal that will not pass by itself, or another route having
// started the item first.
func (s *TriageStore) SettleStart(ctx context.Context, workItemID string, decidedAt time.Time, settlement StartSettlement) (StartDecision, error) {
	return s.settleStart(ctx, workItemID, decidedAt, settlement)
}

func (s *TriageStore) settleStart(ctx context.Context, workItemID string, decidedAt time.Time, settlement StartSettlement) (StartDecision, error) {
	if settlement.SettledAt.IsZero() {
		settlement.SettledAt = time.Now()
	}
	settlement.SettledAt = settlement.SettledAt.UTC()
	settlement.Reason = strings.TrimSpace(settlement.Reason)
	var settled StartDecision
	_, err := s.update(ctx, workItemID, settlement.SettledAt, func(counters *TriageCounters) error {
		start := counters.Start
		if start == nil || !start.Standing() || !start.DecidedAt.Equal(decidedAt.UTC()) {
			return ErrStartNotStanding
		}
		recorded := settlement
		start.Settled = &recorded
		settled = *start
		return nil
	})
	if err != nil {
		return StartDecision{}, err
	}
	return settled, nil
}

// RecordStartRun names the run a claimed start decision began, once it is on
// record. A decision that was not claimed for a run, or already names one, is
// left as it is.
func (s *TriageStore) RecordStartRun(ctx context.Context, workItemID string, decidedAt time.Time, runID string, at time.Time) error {
	_, err := s.update(ctx, workItemID, at, func(counters *TriageCounters) error {
		start := counters.Start
		if start == nil || start.Settled == nil || start.Settled.How != StartSettledStarted ||
			!start.DecidedAt.Equal(decidedAt.UTC()) || start.Settled.RunID != "" {
			return errNoTriageChange
		}
		start.Settled.RunID = strings.TrimSpace(runID)
		return nil
	})
	return err
}

// ReleaseStart gives back a start claimed for a run that never began — the
// pipeline refused or paused it before it reserved a slot — so the decision
// stands again and the next pass carries it out. A start whose run is on record,
// or that was settled any other way, is left as it is.
func (s *TriageStore) ReleaseStart(ctx context.Context, workItemID string, decidedAt, at time.Time) error {
	_, err := s.update(ctx, workItemID, at, func(counters *TriageCounters) error {
		start := counters.Start
		if start == nil || start.Settled == nil || start.Settled.How != StartSettledStarted ||
			!start.DecidedAt.Equal(decidedAt.UTC()) || start.Settled.RunID != "" {
			return errNoTriageChange
		}
		start.Settled = nil
		return nil
	})
	return err
}
