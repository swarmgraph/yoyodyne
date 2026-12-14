package runstate

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// terminal is a provider's terminal event as the adapters write it: the
// session, the figure it reported (a running total for a resumed session), the
// usage, and the models it named. A nil cost is a provider that reported none.
func terminal(t *testing.T, store *Store, runID string, sequence uint64, role domain.AgentRole, session string, cost *float64, models ...string) {
	t.Helper()
	payload := map[string]any{
		"role": string(role), "session_id": session,
		"usage": map[string]any{"input_tokens": 100, "output_tokens": 10},
	}
	if cost != nil {
		payload["total_cost_usd"] = *cost
		payload["cost_reported"] = true
	} else {
		payload["cost_reported"] = false
	}
	if len(models) > 0 {
		usage := map[string]any{}
		for _, model := range models {
			usage[model] = map[string]any{"inputTokens": 100}
		}
		payload["model_usage"] = usage
	}
	appendEvent(t, store, runID, sequence, execution.EventRunCompleted, payload)
}

func dollars(value float64) *float64 { return &value }

func acceptUsage(operation, attempt, reference string) func(*RunRouting) (bool, error) {
	return func(r *RunRouting) (bool, error) {
		recorded, ok := r.Operation(operation)
		if !ok {
			return false, errors.New("no operation")
		}
		held, _ := recorded.attempt(attempt)
		_, changed, err := r.AcceptResult(AttemptResult{Operation: operation, Attempt: attempt, Candidate: recorded.Candidate, Ending: *held.Ended, Usage: reference})
		return changed, err
	}
}

// A developer operation whose primary reached its usage limit and whose
// alternate served it: each attempt says the endpoint it asked for and the one
// the provider reported, a repeated and a cumulative usage report and a late
// one from the source attempt are each counted once, an alternate that reported
// no cost and no model is unknown rather than free, and what no attempt names
// is kept apart. The attempts and the rest add up to the run's own price.
func TestRoutingAttributesUsageToTheAttemptsThatServedAcrossASwitch(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	state := routedRun(t, store)
	run := state.RunID
	// An invocation from before routing was recorded names no attempt.
	terminal(t, store, run, 1, domain.RoleDeveloper, "session-old", dollars(1.0), "claude-opus-4")
	// The primary's invocation, and a second terminal to it carrying the
	// session's running total.
	terminal(t, store, run, 2, domain.RoleDeveloper, "session-dev", dollars(2.0), "claude-opus-4")
	appendEvent(t, store, run, 3, execution.EventProcessOutput, map[string]any{"anomaly": execution.DuplicateTerminalAnomaly, "session_id": "session-dev", "total_cost_usd": 2.5})
	// The alternate reported neither a cost nor a model.
	terminal(t, store, run, 4, domain.RoleDeveloper, "codex-thread", nil)
	// A late report from the primary's session, its running total again.
	terminal(t, store, run, 5, domain.RoleDeveloper, "session-dev", dollars(3.0), "claude-opus-4")
	for _, step := range []func(*RunRouting) (bool, error){
		openDevelop("op-1"),
		prepare("op-1", "att-1"),
		launched("op-1", "att-1"),
		end("op-1", "att-1", UsageLimitClassification, TerminationConfirmed),
		acceptUsage("op-1", "att-1", "events/"+run+"/2-3"),
		acceptUsage("op-1", "att-1", "events/"+run+"/2-3"),
		planSwitch("op-1", "sw-1", "att-1", "att-2"),
		func(r *RunRouting) (bool, error) { return r.ReconcileSource("op-1", "sw-1", routingAt) },
		prepare("op-1", "att-2"),
		launched("op-1", "att-2"),
		end("op-1", "att-2", "served", TerminationConfirmed),
		acceptUsage("op-1", "att-2", "events/"+run+"/4-4"),
		acceptUsage("op-1", "att-1", "events/"+run+"/5-5"),
	} {
		state = route(t, store, state, step)
	}

	view := store.RoutingOf(state, nil)
	if !view.Recorded || view.Slot != 2 || view.Developer == nil || view.Developer.Primary.Provider != domain.BackendClaudeCode {
		t.Fatalf("view = %+v, want slot 2 pinned to Claude Code first", view)
	}
	operation := view.Operations[0]
	if operation.Switch == nil || operation.Switch.PrimarySkipped || operation.Switch.SourceAttempt != "att-1" || operation.Selected != EndpointAlternate {
		t.Fatalf("switch = %+v, want a switch from attempt att-1", operation.Switch)
	}
	primary, alternate := operation.Attempts[0], operation.Attempts[1]
	if primary.Usage.Calls != 2 || !near(primary.Usage.CostUSD, 3.0) || primary.Usage.Unknown != "" {
		t.Fatalf("primary usage = %+v, want $2.00 + $0.50 duplicate + $0.50 late, two calls", primary.Usage)
	}
	if !primary.ModelDiffers || primary.ServedModels[0] != "claude-opus-4" || primary.Requested.Model != "opus" {
		t.Fatalf("primary = %+v, want the reported model told apart from the requested one", primary)
	}
	if alternate.Requested.Provider != domain.BackendCodex || alternate.Served == nil || alternate.Served.Provider != domain.BackendCodex {
		t.Fatalf("alternate = %+v, want it asked for and served on Codex", alternate)
	}
	if !alternate.ModelUnknown || alternate.Usage.Tokens.NoCost != 1 || !strings.Contains(alternate.Usage.CostText, "no cost reported") {
		t.Fatalf("alternate = %+v, want its model unknown and its cost unpriced rather than zero", alternate)
	}
	if view.Unattributed == nil || !near(view.Unattributed.CostUSD, 1.0) {
		t.Fatalf("unattributed = %+v, want the invocation no attempt names", view.Unattributed)
	}
	price := store.priceRun(state)
	if total := operation.Usage.CostUSD + view.Unattributed.CostUSD; !near(total, price.CostUSD) || operation.Usage.Calls+view.Unattributed.Calls != price.Invocations {
		t.Fatalf("attempts and the rest = $%v over %d, run price = $%v over %d", total, operation.Usage.Calls+view.Unattributed.Calls, price.CostUSD, price.Invocations)
	}
	says := strings.Join(view.Says, "\n")
	for _, want := range []string{"developer slot 2", "switched from its primary to its alternate after attempt att-1", "the provider named no model", "where opus was asked for", "invocations no attempt names"} {
		if !strings.Contains(says, want) {
			t.Errorf("the lines do not say %q:\n%s", want, says)
		}
	}
	// Nothing about the execution or the provider's sessions is shown.
	encoded, _ := json.Marshal(view)
	for _, secret := range []string{"session-dev", "codex-thread", "test-host", "launcher-test", holdName("att-1")} {
		if strings.Contains(string(encoded), secret) {
			t.Errorf("the view carries %q", secret)
		}
	}
}

// A primary known to be limited before launch is skipped: no primary attempt
// is shown, nothing is charged to it, and the lines say it was skipped.
func TestRoutingSaysAPrimarySkippedBeforeInvocationCostNothing(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	state := routedRun(t, store)
	for _, step := range []func(*RunRouting) (bool, error){
		openDevelop("op-1"),
		planSwitch("op-1", "sw-1", "", "att-1"),
		prepare("op-1", "att-1"),
	} {
		state = route(t, store, state, step)
	}
	view := store.RoutingOf(state, nil)
	operation := view.Operations[0]
	if operation.Switch == nil || !operation.Switch.PrimarySkipped || len(operation.Attempts) != 1 || operation.Attempts[0].Choice != EndpointAlternate {
		t.Fatalf("operation = %+v, want only the alternate's attempt", operation)
	}
	if operation.Usage.Calls != 0 || operation.Usage.Unknown != "" || operation.Attempts[0].Served != nil {
		t.Fatalf("usage = %+v, want nothing spent by an attempt never launched", operation.Usage)
	}
	if says := strings.Join(view.Says, "\n"); !strings.Contains(says, "skipped before any invocation") || !strings.Contains(says, "never launched") {
		t.Fatalf("the lines do not say the primary was skipped:\n%s", says)
	}
	// The alternate is limited too, so both endpoints are unavailable: the
	// operation waits on the alternate it committed to, and says until when.
	reset := routingAt.Add(3 * time.Hour)
	state = route(t, store, state, func(r *RunRouting) (bool, error) {
		return r.SetWaiting("op-1", OperationWait{Reason: "the alternate's plan is at its limit", Endpoint: EndpointAlternate, ResetAt: &reset, Since: routingAt})
	})
	waiting := store.RoutingOf(state, nil)
	if says := strings.Join(waiting.Says, "\n"); !strings.Contains(says, "waiting on the alternate endpoint since "+localMoment(routingAt)) || !strings.Contains(says, "reset as "+localMoment(reset)) {
		t.Fatalf("the lines do not say the wait:\n%s", says)
	}
}

// The reviewer's pair runs the other way round, Codex first: its own snapshot
// and operation are shown, a switch to Claude Code counts the usage on the
// attempt that served, and a launched attempt with no usage report is unknown.
func TestRoutingShowsTheReviewersOwnPairInTheOtherDirection(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	state := routedRun(t, store)
	pair := developerPair(1, "cfg-0123abcd")
	pair.Slot, pair.Role = 0, domain.RoleReviewer
	reviewer := RoutingSnapshotOf(pair, RoutingClaimed, routingAt)
	terminal(t, store, state.RunID, 1, domain.RoleReviewer, "review-session", dollars(0.75), "claude-opus-4")
	for _, step := range []func(*RunRouting) (bool, error){
		func(r *RunRouting) (bool, error) { return r.RecordSnapshot(reviewer) },
		func(r *RunRouting) (bool, error) {
			return r.OpenOperation(OperationRequest{ID: "op-review", Kind: OperationReview, Candidate: strings.Repeat("a", 40), Budget: OperationBudget{ReviewRounds: intPointer(3)}}, routingAt)
		},
		prepare("op-review", "att-1"),
		launched("op-review", "att-1"),
		end("op-review", "att-1", UsageLimitClassification, TerminationConfirmed),
		planSwitch("op-review", "sw-1", "att-1", "att-2"),
		func(r *RunRouting) (bool, error) { return r.ReconcileSource("op-review", "sw-1", routingAt) },
		prepare("op-review", "att-2"),
		launched("op-review", "att-2"),
		end("op-review", "att-2", "served", TerminationConfirmed),
		acceptUsage("op-review", "att-2", "events/"+state.RunID+"/1-1"),
	} {
		state = route(t, store, state, step)
	}
	view := store.RoutingOf(state, nil)
	if view.Reviewer == nil || view.Reviewer.Primary.Provider != domain.BackendCodex || view.Reviewer.Alternate.Provider != domain.BackendClaudeCode {
		t.Fatalf("reviewer = %+v, want Codex first and Claude Code second", view.Reviewer)
	}
	operation := view.Operations[0]
	if operation.Role != domain.RoleReviewer {
		t.Fatalf("operation = %+v, want the reviewer's", operation)
	}
	if first := operation.Attempts[0]; first.Usage.Unknown == "" || !strings.Contains(first.Usage.CostText, "unknown") {
		t.Fatalf("the source attempt's usage = %+v, want it unknown rather than zero", first.Usage)
	}
	if second := operation.Attempts[1]; !near(second.Usage.CostUSD, 0.75) || !second.ModelDiffers || second.Served.Provider != domain.BackendClaudeCode {
		t.Fatalf("the serving attempt = %+v", second)
	}
	if !strings.HasPrefix(operation.Usage.CostText, "at least") {
		t.Fatalf("the operation's total = %q, want it marked as a lower bound", operation.Usage.CostText)
	}
}

// A same-provider pair switches the model alone, and that is shown as a switch
// like any other.
func TestRoutingShowsASwitchOfModelOnTheSameProvider(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	state := testState(t, StatusRunning)
	if err := store.Create(state); err != nil {
		t.Fatal(err)
	}
	state, err := store.ClaimSlot(context.Background(), state, 2, 4, routingAt)
	if err != nil {
		t.Fatal(err)
	}
	pair := developerPair(2, "cfg-0123abcd")
	sonnet := routedEndpoint(domain.BackendClaudeCode, "default", "sonnet")
	pair.Alternate = &sonnet
	state = route(t, store, state, func(r *RunRouting) (bool, error) {
		return r.RecordSnapshot(RoutingSnapshotOf(pair, RoutingClaimed, routingAt))
	})
	for _, step := range []func(*RunRouting) (bool, error){
		openDevelop("op-1"),
		planSwitch("op-1", "sw-1", "", "att-1"),
		prepare("op-1", "att-1"),
	} {
		state = route(t, store, state, step)
	}
	view := store.RoutingOf(state, nil)
	attempt := view.Operations[0].Attempts[0]
	if attempt.Requested.Provider != domain.BackendClaudeCode || attempt.Requested.Model != "sonnet" {
		t.Fatalf("attempt = %+v, want the alternate model on the same provider", attempt)
	}
}

// A run recorded before routing says its routing is unknown, and today's
// configuration is never asked to fill it in.
func TestRoutingOfARunRecordedBeforeRoutingIsUnknownWhateverTheConfigurationSays(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	state := testState(t, StatusSucceeded)
	asked := false
	view := store.RoutingOf(state, func(domain.AgentRole, int, []string) (RoutingSnapshot, error) {
		asked = true
		return developerSnapshot(2, "cfg-new"), nil
	})
	if view.Recorded || view.Unknown == "" || view.Developer != nil || asked {
		t.Fatalf("view = %+v, asked = %v; want unknown routing and no configuration read", view, asked)
	}
}

// A configuration changed since the run was pinned is shown as configured now,
// beside the pinned pair, and changes nothing the run recorded.
func TestRoutingShowsAChangedConfigurationBesideThePinnedPair(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	state := routedRun(t, store)
	same := store.RoutingOf(state, func(domain.AgentRole, int, []string) (RoutingSnapshot, error) {
		return developerSnapshot(2, "cfg-0123abcd"), nil
	})
	if c := same.Developer.Configured; c == nil || !c.SameAsPinned {
		t.Fatalf("configured = %+v, want the same pair", c)
	}
	changed := store.RoutingOf(state, func(domain.AgentRole, int, []string) (RoutingSnapshot, error) {
		return RoutingSnapshotOf(developerPair(1, "cfg-new"), RoutingClaimed, routingAt), nil
	})
	if c := changed.Developer.Configured; c == nil || c.SameAsPinned || c.Primary.Provider != domain.BackendCodex {
		t.Fatalf("configured = %+v, want the changed pair", c)
	}
	if changed.Developer.Primary.Provider != domain.BackendClaudeCode || changed.Developer.ConfigRevision != "cfg-0123abcd" {
		t.Fatalf("pinned = %+v, want the pair the run recorded", changed.Developer)
	}
	if says := strings.Join(changed.Says, "\n"); !strings.Contains(says, "configured now, for new runs only: codex") {
		t.Fatalf("the lines do not say the changed configuration:\n%s", says)
	}
	failed := store.RoutingOf(state, func(domain.AgentRole, int, []string) (RoutingSnapshot, error) {
		return RoutingSnapshot{}, errors.New("slot 2 is beyond the configured developers")
	})
	if c := failed.Developer.Configured; c == nil || c.Problem == "" {
		t.Fatalf("configured = %+v, want the problem said", c)
	}
}

// A run whose event log is gone keeps its routing and says every launched
// attempt's usage is unknown.
func TestRoutingWithNoEventLogSaysUsageIsUnknown(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	state := routedRun(t, store)
	for _, step := range []func(*RunRouting) (bool, error){
		openDevelop("op-1"), prepare("op-1", "att-1"), launched("op-1", "att-1"),
	} {
		state = route(t, store, state, step)
	}
	view := store.RoutingOf(state, nil)
	if view.UsageProblem == "" || view.Operations[0].Attempts[0].Usage.Unknown == "" {
		t.Fatalf("view = %+v, want usage unknown", view)
	}
}

// History carries the routing only where it was asked for.
func TestHistoryCarriesRoutingOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	store := newTestStore(t)
	state := routedRun(t, store)
	plain, err := store.History(RunQuery{WorkItemID: state.WorkItemID})
	if err != nil || plain.Runs[0].Routing != nil {
		t.Fatalf("History() = %+v, %v; want no routing", plain.Runs, err)
	}
	routed, err := store.History(RunQuery{WorkItemID: state.WorkItemID, Routing: true})
	if err != nil || routed.Runs[0].Routing == nil || routed.Runs[0].Routing.Slot != 2 {
		t.Fatalf("History() = %+v, %v; want the routing", routed.Runs, err)
	}
}
