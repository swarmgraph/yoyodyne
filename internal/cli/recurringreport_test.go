package cli

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

type reportRecoveryBackend struct {
	replies     []string
	requests    []backendapi.RunRequest
	interrupted bool
	failure     *backendapi.RunResult
}

func (b *reportRecoveryBackend) Run(_ context.Context, request backendapi.RunRequest) (backendapi.RunResult, error) {
	b.requests = append(b.requests, request)
	index := len(b.requests) - 1
	if index >= len(b.replies) {
		return backendapi.RunResult{}, errors.New("unexpected provider invocation")
	}
	if b.interrupted && index == 1 {
		event, err := execution.NewEvent(request.RunID, request.LastSequence+1, time.Now(), execution.EventAgentMessage, "provider.claude-code", map[string]any{"text": b.replies[index]})
		if err != nil {
			return backendapi.RunResult{}, err
		}
		if err := request.EventSink(event); err != nil {
			return backendapi.RunResult{}, err
		}
		return backendapi.RunResult{LastEvent: event.Sequence, FinalText: b.replies[index]}, errors.New("the provider closed the stream")
	}
	if b.failure != nil {
		if request.EventSink != nil {
			for i, text := range []string{strings.Repeat("old output\n", 600), "last cause: password=secret-value"} {
				event, _ := execution.NewEvent(request.RunID, request.LastSequence+uint64(i)+1, time.Now(), execution.EventProcessOutput, "test", map[string]string{"text": text})
				if err := request.EventSink(event); err != nil {
					return backendapi.RunResult{}, err
				}
			}
		}
		return *b.failure, nil
	}
	if b.replies[index] == "" {
		return backendapi.RunResult{}, errors.New("report request refused")
	}
	return backendapi.RunResult{Backend: domain.BackendClaudeCode, SessionID: "session", FinalText: b.replies[index], CostUSD: 0.12, CostReported: true}, nil
}

const recoveredReport = "```yoyodyne-sweep\n" + `{"status":"complete","summary":"recorded the ruling","findings":[{"issue":"checks wait at review","disposition":"left","detail":"the ruling is in memory"}]}` + "\n```"
const rememberedRuling = "Recorded the ruling.\n```yoyodyne-memory\n" + `{"memories":[{"action":"remember","memory":"review-wait","summary":"What review-wait holds","text":"The checks wait at review until the provider answers."}]}` + "\n```"

type reportRecoveryPass struct {
	trigger       orchestrator.Trigger
	backend       *reportRecoveryBackend
	sweeps        *runstate.SweepStore
	conversations *runstate.ConversationStore
	memories      *runstate.MemoryStore
	reports       *runstate.ReportStore
	clock         *steppedClock
}

func newReportRecoveryPass(t *testing.T, replies ...string) *reportRecoveryPass {
	return newReportRecoveryPassWithOptions(t, nil, replies...)
}

func newReportRecoveryPassWithOptions(t *testing.T, configure func(*chat.Options), replies ...string) *reportRecoveryPass {
	t.Helper()
	root := t.TempDir()
	conversations, err := runstate.NewConversationStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	memories, err := runstate.NewMemoryStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	sweeps, err := runstate.NewSweepStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	reports, err := runstate.NewReportStore(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	b := &reportRecoveryBackend{replies: replies}
	clock := &steppedClock{at: time.Date(2026, 10, 4, 18, 0, 0, 0, time.UTC)}
	open := func(ctx context.Context, _ func() context.Context, role domain.AgentRole, agent, _ string, recovery orchestrator.RecurringTurnOptions) (*chat.Session, *runstate.ConversationHold, *runstate.SweepConversationReplacement, error) {
		if agent == "" {
			agent = string(role)
		}
		identity := runstate.ConversationIdentity{Agent: agent, Role: role}
		hold, err := conversations.Claim(ctx, identity)
		if err != nil {
			return nil, nil, nil, err
		}
		replacement, err := recurringReplacement(conversations, identity, recovery)
		if err != nil {
			hold.Release()
			return nil, nil, nil, err
		}
		options := chat.Options{
			Role: role, Agent: agent, Backend: b, Store: conversations, Hold: hold,
			RedactValues: []string{"secret-value"},
			Fresh:        replacement != nil, Model: "gpt-6-astra", Provider: domain.BackendClaudeCode,
			AccountAlias: config.DefaultAccountAlias, Repository: filepath.Join(root, "repository"),
			ProductID: "example", RepositoryID: "example", Memories: memories, Reports: reports,
			Briefing: chat.Briefing{Text: "A fresh briefing for the product.", GatheredAt: clock.Now()},
		}
		if configure != nil {
			configure(&options)
		}
		session, err := chat.Open(options)
		if err != nil {
			hold.Release()
			return nil, nil, nil, err
		}
		if replacement != nil {
			replacement.TookOver = session.TookOver()
		}
		return session, hold, replacement, nil
	}
	trigger := orchestrator.Trigger{
		Tasks:  map[string]config.RecurringTask{"architect-pass": {Role: domain.RoleArchitect, Every: config.Duration(time.Hour), Enabled: true, MaxTurns: 1, Prompt: "review the product"}},
		Claims: sweeps, Reports: sweeps, Roles: roleConversation{open: open}, Clock: clock,
		RecordFailures: func(ctx context.Context) error {
			return sweeps.RecordPassFailures(ctx, reports, report.Attribution{RepositoryID: "example"}, "factory-watch")
		},
	}
	return &reportRecoveryPass{trigger, b, sweeps, conversations, memories, reports, clock}
}

func (p *reportRecoveryPass) fire(t *testing.T) runstate.Sweep {
	t.Helper()
	if fired, err := p.trigger.Fire(context.Background()); err != nil || len(fired.Fired) != 1 {
		t.Fatalf("Fire() = %+v, %v", fired, err)
	}
	passes, unread, err := p.sweeps.List()
	if err != nil || len(unread) > 0 || len(passes) == 0 {
		t.Fatalf("List() = %+v, %+v, %v", passes, unread, err)
	}
	p.clock.at = p.clock.at.Add(time.Hour)
	return passes[len(passes)-1]
}

func TestMissingRecurringReportIsRecoveredWithoutRepeatingTheWork(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, rememberedRuling, recoveredReport)
	pass := p.fire(t)
	if pass.Failed || pass.MissingReport || !pass.ReportRetried || pass.ReportRequests != 1 || pass.Turns != 1 || pass.Result == nil || len(pass.Result.Findings) != 1 || pass.Untraced {
		t.Fatalf("pass = %+v, want one completed pass with its finding and trace", pass)
	}
	if math.Abs(pass.CostUSD-0.24) > 1e-9 || len(pass.Saved) != 1 || pass.Saved[0].Revision != 1 {
		t.Fatalf("lost cost or first reply's write: %+v", pass)
	}
	memories, _, err := p.memories.Live("architect")
	if err != nil || len(memories) != 1 || len(memories[0].Revisions) != 1 {
		t.Fatalf("memory = %+v, %v; work was repeated", memories, err)
	}
	requests := p.backend.requests
	if len(requests) != 2 || requests[1].SessionID == "" || !strings.Contains(requests[1].Prompt, "Reply with the block alone") || !strings.Contains(requests[1].Prompt, "Do not repeat any action") || !strings.Contains(requests[1].Prompt, "```yoyodyne-sweep") {
		t.Fatalf("report request = %+v", requests)
	}
	passes, _, _ := p.sweeps.List()
	if len(passes) != 1 {
		t.Fatalf("recorded %d passes for one firing", len(passes))
	}
}

func TestMissingRecurringReportTwiceFailsThePass(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, rememberedRuling, "Still prose.")
	pass := p.fire(t)
	if !pass.Failed || !pass.MissingReport || !pass.ReportRetried || !pass.Unfinished() || pass.Result != nil || len(p.backend.requests) != 2 || pass.Turns != 1 || pass.Ended != runstate.PassEndNoReport {
		t.Fatalf("pass = %+v, want failed with unrecorded findings after exactly one request", pass)
	}
	if !strings.Contains(renderSweep(pass), "FAILED PASS") || !strings.Contains(renderSweep(pass), "findings remain unrecorded") {
		t.Fatalf("listing hides the failure: %s", renderSweep(pass))
	}
	if !strings.Contains(pass.Problem, "which stand and were not undone") {
		t.Fatalf("listing hides the first reply's saved write: %s", renderSweep(pass))
	}
}

func TestThreeMissingRecurringReportsOpenAFreshConversationWithMemory(t *testing.T) {
	t.Parallel()
	// The first pass saves a memory, which starts the count from none, so the
	// three that replace the conversation are the ones after it.
	p := newReportRecoveryPass(t, rememberedRuling, "No block.", "Prose.", "No block.", "Prose.", "No block.", "Prose.", "No block.", recoveredReport, recoveredReport)
	p.fire(t)
	var old string
	for i := 0; i < 3; i++ {
		pass := p.fire(t)
		if !pass.Failed || pass.ConversationReplacement != nil {
			t.Fatalf("pass %d = %+v", i, pass)
		}
		if i == 0 {
			old = pass.ConversationID
		}
		if pass.ConversationID != old {
			t.Fatal("replaced the conversation before the bound")
		}
	}
	filed, err := p.reports.List()
	if err != nil || len(filed) != 1 {
		t.Fatalf("repeated-failure finding = %+v, %v", filed, err)
	}
	pass := p.fire(t)
	if pass.Failed || pass.ConversationID == old || pass.ConversationReplacement == nil || pass.ConversationReplacement.Previous != old || !strings.Contains(pass.ConversationReplacement.Reason, "3 consecutive passes") {
		t.Fatalf("the pass after three = %+v, want recorded replacement", pass)
	}
	fresh := p.backend.requests[8]
	if fresh.SessionID != "" || !strings.Contains(fresh.Prompt, "A fresh briefing") || !strings.Contains(fresh.Prompt, "- review-wait: What review-wait holds [") {
		t.Fatalf("fresh conversation lacks briefing or memory: %+v", fresh)
	}
	if events, err := p.conversations.LoadEvents(old); err != nil || len(events) == 0 {
		t.Fatalf("lost old conversation's durable events: %d, %v", len(events), err)
	}
	if next := p.fire(t); next.ConversationReplacement != nil || next.ConversationID != pass.ConversationID {
		t.Fatalf("successful report did not reset misses: %+v", next)
	}
	if handled, err := p.reports.Handlings(); err != nil || len(handled) != 1 {
		t.Fatalf("success did not clear failure finding: %+v, %v", handled, err)
	}
}

// What a pass kept decides whether it counts toward replacing its conversation:
// a valid closing report on an earlier turn, or anything published or recorded,
// keeps it out of the count and starts the count again from none.
func TestAPassThatKeptItsWorkStartsTheCountTowardReplacementAgain(t *testing.T) {
	t.Parallel()
	more := "```yoyodyne-sweep\n" + `{"status":"more","summary":"one ruling recorded"}` + "\n```"
	filed := "Filed it.\n```yoyodyne-report\n" + `{"reports":[{"severity":"note","message":"The design is ready. Its submission is waiting."}]}` + "\n```"
	for name, kept := range map[string][]string{
		"a report on an earlier turn and none on the last": {more, "Prose.", "No block."},
		"no report but a memory saved":                     {rememberedRuling, "No block."},
		"no report but a report filed for another role":    {filed, "No block."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			empty := []string{"Prose.", "No block."}
			replies := slices.Concat(empty, empty, kept, empty, empty, empty, []string{recoveredReport})
			p := newReportRecoveryPass(t, replies...)
			task := p.trigger.Tasks["architect-pass"]
			task.MaxTurns = 2
			p.trigger.Tasks["architect-pass"] = task
			var old string
			// Two passes that kept nothing, the one that kept something, then three
			// that kept nothing: the first five stay well under the bound between
			// them, and only the last three together reach it.
			for i := range 6 {
				pass := p.fire(t)
				if i == 0 {
					old = pass.ConversationID
				}
				if pass.ConversationID != old || pass.ConversationReplacement != nil {
					t.Fatalf("pass %d replaced the conversation: %+v", i+1, pass)
				}
				if kept := i == 2; pass.KeptItsWork() != kept || !pass.MissingReport {
					t.Fatalf("pass %d: kept its work = %v, missing its last report = %v: %+v", i+1, pass.KeptItsWork(), pass.MissingReport, pass)
				}
			}
			if next := p.fire(t); next.ConversationReplacement == nil || next.ConversationReplacement.Previous != old {
				t.Fatalf("three passes in a row that kept nothing did not replace the conversation: %+v", next)
			}
		})
	}
}

// A pass that replaces its conversation records what the new one took over, and
// the listing says it under the replacement; one with nothing to take over adds
// nothing.
func TestTheListingSaysWhatAReplacedConversationHandedOn(t *testing.T) {
	t.Parallel()
	for name, holds := range map[string]bool{"a question unanswered": true, "nothing unfinished": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newReportRecoveryPass(t, "Prose.", "No block.", recoveredReport)
			p.trigger.MissingReportLimit = 1
			p.fire(t)
			identity := runstate.ConversationIdentity{Agent: "architect", Role: domain.RoleArchitect}
			if holds {
				hold, err := p.conversations.Claim(context.Background(), identity)
				if err != nil {
					t.Fatal(err)
				}
				held, err := p.conversations.Load(identity)
				if err != nil {
					t.Fatal(err)
				}
				held.PendingConcerns = append(held.PendingConcerns, runstate.PendingConcern{ID: "c1.1", Turn: 1, Kind: "gap", Subject: "Which exporter comes first", Detail: "Two are wanted.", Question: "Which comes first?"})
				if err := p.conversations.Save(held); err != nil {
					t.Fatal(err)
				}
				if err := hold.Release(); err != nil {
					t.Fatal(err)
				}
			}
			pass := p.fire(t)
			if pass.ConversationReplacement == nil {
				t.Fatalf("pass = %+v, want its conversation replaced", pass)
			}
			said := renderSweep(pass)
			if got := pass.ConversationReplacement.TookOver != "" && strings.Contains(said, "1 question waiting for an answer (Which exporter comes first)"); got != holds {
				t.Fatalf("told %q in:\n%s\nwant what was taken over said: %v", pass.ConversationReplacement.TookOver, said, holds)
			}
			if !holds && pass.ConversationReplacement.TookOver != "" {
				t.Fatalf("said %q where nothing was taken over", pass.ConversationReplacement.TookOver)
			}
		})
	}
}

func TestRecurringReportAlreadyPresentIsNeverRequestedAgain(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, recoveredReport)
	pass := p.fire(t)
	if pass.ReportRetried || pass.Failed || pass.Turns != 1 || len(p.backend.requests) != 1 {
		t.Fatalf("pass = %+v; unnecessary report request", pass)
	}
}

const moreToDo = "```yoyodyne-sweep\n" + `{"status":"more","summary":"one finding kept","findings":[{"issue":"an import against the boundary","disposition":"left","detail":"kept in the lane report"}]}` + "\n```"

// turnsOf sets how many turns the pass may take.
func (p *reportRecoveryPass) turnsOf(turns int) {
	task := p.trigger.Tasks["architect-pass"]
	task.MaxTurns = turns
	p.trigger.Tasks["architect-pass"] = task
}

// A turn that leaves its report out is asked for it once, each time one does,
// and a pass with more to do goes on to its turn limit; the asking is none of
// its turns.
func TestAPassAskedForItsReportInTwoTurnsGoesOnToItsTenth(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, moreToDo, "Prose.", moreToDo, moreToDo, moreToDo, "More prose.", moreToDo, moreToDo, moreToDo, moreToDo, moreToDo, moreToDo)
	p.turnsOf(10)
	pass := p.fire(t)
	if len(p.backend.requests) != 12 || pass.Turns != 10 || pass.ReportRequests != 2 || pass.MissingReport || pass.Failed || pass.Ended != runstate.PassEndTurnLimit {
		t.Fatalf("requests = %d, pass = %+v; want ten turns and two requests for a report", len(p.backend.requests), pass)
	}
	said := renderSweep(pass)
	for _, want := range []string{"10 turn(s)", "asked for a missing closing report 2 time(s)", "ended because it had used all its turns and still had more to do"} {
		if !strings.Contains(said, want) {
			t.Errorf("the listing does not say %q:\n%s", want, said)
		}
	}
}

// One turn without its report, even when asked, does not end a pass whose last
// report said there was more to do, and the turn after is told to report what
// it found; two in a row end it with the last account kept.
func TestTwoTurnsInARowWithoutAReportEndThePassWithTheLastAccountKept(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, moreToDo, "Prose.", "Still prose.", moreToDo, "Prose.", "Still prose.", "Prose again.", "And again.", moreToDo)
	p.turnsOf(10)
	pass := p.fire(t)
	requests := p.backend.requests
	if len(requests) != 8 || pass.Turns != 5 || pass.ReportRequests != 3 || pass.Ended != runstate.PassEndTwoUnreported {
		t.Fatalf("requests = %d, pass = %+v; want it ended at its fifth turn, asked three times", len(requests), pass)
	}
	if follow := requests[1].Prompt; !strings.Contains(follow, "End this turn with its closing account") || !strings.Contains(follow, "```yoyodyne-sweep") {
		t.Fatalf("the follow-up turn was not told its closing account again: %s", follow)
	}
	if !strings.Contains(requests[3].Prompt, "Your last turn gave no closing report, even when asked") {
		t.Fatalf("the turn after the omission was not told of it: %s", requests[3].Prompt)
	}
	if pass.Failed || !pass.MissingReport || pass.Unfinished() || pass.Result == nil || pass.Result.Summary != "one finding kept" || pass.Result.Status != sweep.StatusMore {
		t.Fatalf("pass = %+v, want the last account kept, partial", pass)
	}
	if !strings.Contains(pass.Problem, "keeps the account its earlier turns gave") || !strings.Contains(renderSweep(pass), "kept the account its earlier turns gave") {
		t.Fatalf("the record hides the omitted account: %s", renderSweep(pass))
	}
}

// The next pass starts at once and opens with why the last one ended, what was
// carried out for it, and the last reply it gave.
func TestTheNextPassOpensWithTheLastOnesWorkReplyAndEnding(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, rememberedRuling+"\n"+moreToDo, recoveredReport)
	p.fire(t)
	p.clock.at = p.clock.at.Add(-59 * time.Minute)
	next := p.fire(t)
	if next.QuickStart == nil || next.ConversationReplacement != nil {
		t.Fatalf("next pass = %+v, want it started a minute later, in the same conversation", next)
	}
	opening := p.backend.requests[len(p.backend.requests)-1].Prompt
	for _, want := range []string{"# Your last pass", "This pass started without the usual wait because", "It ended because " + runstate.PassEndTurnLimit.Describe(), "saved: ", "review-wait", "What your previous recurring turn said", "Recorded the ruling."} {
		if !strings.Contains(opening, want) {
			t.Errorf("the next pass does not open with %q:\n%s", want, opening)
		}
	}
	passes, _, err := p.sweeps.List()
	if err != nil || len(passes) != 2 || passes[0].NextStartedQuickly == nil {
		t.Fatalf("List() = %+v, %v; want the first pass to say the next started quickly", passes, err)
	}
	if first, second := renderSweep(passes[0]), renderSweep(passes[1]); !strings.Contains(first, "the role's next pass started without the usual wait, at ") || !strings.Contains(second, "started without the usual wait, because ") || !strings.Contains(second, "(1 of at most 3 in a row)") {
		t.Fatalf("the listing hides the quick start:\n%s\n%s", second, first)
	}
}

// A pass in a conversation that replaced the last one's opens with why the last
// pass ended and the last reply it gave too.
func TestAPassInAReplacedConversationOpensWithTheLastReplyAndEnding(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, "Looked at the ruling.", "No block.", recoveredReport)
	p.trigger.MissingReportLimit = 1
	p.fire(t)
	next := p.fire(t)
	if next.ConversationReplacement == nil {
		t.Fatalf("next pass = %+v, want a new conversation", next)
	}
	opening := p.backend.requests[len(p.backend.requests)-1].Prompt
	for _, want := range []string{"# Your last pass", "It ended because " + runstate.PassEndNoReport.Describe(), "What your previous recurring turn said", "No block."} {
		if !strings.Contains(opening, want) {
			t.Errorf("the first pass in a new conversation does not open with %q:\n%s", want, opening)
		}
	}
}

// A follow-up turn that gives no account, and whose one request for it then
// fails at the provider, leaves the pass with the account its first turn gave,
// recorded as partial, exactly as a follow-up that answers the request without
// an account does.
func TestAFollowUpWhoseReportRequestTheProviderFailsKeepsTheEarlierAccount(t *testing.T) {
	t.Parallel()
	more := "```yoyodyne-sweep\n" + `{"status":"more","summary":"one finding kept","findings":[{"issue":"an import against the boundary","disposition":"left","detail":"kept in the lane report"}]}` + "\n```"
	p := newReportRecoveryPass(t, more, "Prose about the rest.", "")
	task := p.trigger.Tasks["architect-pass"]
	task.MaxTurns = 3
	p.trigger.Tasks["architect-pass"] = task
	pass := p.fire(t)
	if len(p.backend.requests) != 3 {
		t.Fatalf("requests = %d, want the first turn, the follow-up, and its one request", len(p.backend.requests))
	}
	if pass.Failed || !pass.ReportRetried || pass.Unfinished() {
		t.Fatalf("pass = %+v, want kept rather than failed", pass)
	}
	if pass.Result == nil || pass.Result.Summary != "one finding kept" || pass.Result.Status != sweep.StatusMore {
		t.Fatalf("result = %+v, want the first turn's account, partial", pass.Result)
	}
	if !strings.Contains(pass.Problem, "the request for the missing closing report failed") || !strings.Contains(pass.Problem, "keeps the account its earlier turns gave and is recorded as partial rather than failed") {
		t.Fatalf("problem = %q, want the failed request and the kept account said", pass.Problem)
	}
	if strings.Contains(renderSweep(pass), "FAILED PASS") {
		t.Fatalf("the listing calls a kept pass failed: %s", renderSweep(pass))
	}
}

// A pass stopped for a restart says so in the listing, and that it is tried
// again on the new build.
func TestTheListingSaysAPassWasStoppedForARestart(t *testing.T) {
	t.Parallel()
	kept := runstate.Sweep{Task: "architect-pass", Role: domain.RoleArchitect, Turns: 1, StoppedForRestart: true, Result: &sweep.Result{Status: sweep.StatusMore, Summary: "one finding"}}
	if said := renderSweep(kept); !strings.Contains(said, "restart into a new build; it kept the account its earlier turns gave and is tried again on the new build") || strings.Contains(said, "FAILED PASS") {
		t.Fatalf("listing = %s", said)
	}
	missed := runstate.Sweep{Task: "architect-pass", Role: domain.RoleArchitect, Turns: 1, StoppedForRestart: true, Missed: &runstate.MissedPass{Trigger: runstate.PassTriggerSchedule, How: runstate.MissCancelled}}
	if said := renderSweep(missed); !strings.Contains(said, "before any turn gave its account; it is tried again on the new build") || strings.Contains(said, "FAILED PASS") {
		t.Fatalf("listing = %s", said)
	}
}

func TestReportRequestFailureKeepsTheFirstReplysCostAndWrites(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, rememberedRuling, "")
	pass := p.fire(t)
	if !pass.Failed || pass.NotStarted != "" || pass.Turns != 1 || len(pass.Saved) != 1 || math.Abs(pass.CostUSD-0.12) > 1e-9 || !pass.ReportRetried {
		t.Fatalf("lost preceding reply on recovery failure: %+v", pass)
	}
}

func TestReportRequestFailureKeepsTheDocketDeliveredByTheFirstReply(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, rememberedRuling, "")
	docket, _, _, _ := docketPassFixture(t, 26, 1, &docketPassRole{})
	p.trigger.Tasks = docket.Tasks
	p.trigger.Docket = docket.Docket
	pass := p.fire(t)
	if !pass.Failed || pass.Docket == nil || pass.Docket.Delivered != 25 || len(pass.Docket.Undelivered) != 1 || pass.Turns != 1 {
		t.Fatalf("report request failure lost the preceding reply's delivery: %+v", pass)
	}
}

func TestAProgramManagerMissingItsReportUsesTheSameRecoveryAndFreshConversation(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, "Prose.", "No report.", recoveredReport)
	p.trigger.Tasks = nil
	p.trigger.Instances = map[string]config.AgentConfig{"factory-watch": {Role: domain.RoleProgramManager, Triggers: config.Triggers{Every: config.Duration(time.Hour)}}}
	p.trigger.MissingReportLimit = 1
	failed := p.fire(t)
	if !failed.Failed || !failed.MissingReport || failed.Agent != "factory-watch" {
		t.Fatalf("instance pass = %+v", failed)
	}
	recovered := p.fire(t)
	if recovered.Failed || recovered.ConversationReplacement == nil || recovered.ConversationID == failed.ConversationID || recovered.Agent != "factory-watch" {
		t.Fatalf("recovered instance = %+v", recovered)
	}
}

func TestMissingReportCountFollowsTheRoleAcrossTasks(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, "Prose.", "No report.", recoveredReport)
	p.trigger.MissingReportLimit = 1
	first := p.fire(t)
	task := p.trigger.Tasks["architect-pass"]
	p.trigger.Tasks = map[string]config.RecurringTask{"another-look": task}
	next := p.fire(t)
	if next.ConversationReplacement == nil || next.ConversationReplacement.Previous != first.ConversationID {
		t.Fatalf("renaming the task lost the role's consecutive misses: %+v", next)
	}
}

func TestAnExternallyReplacedConversationIsReusedAfterMissingReports(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, "Prose.", "No report.", recoveredReport)
	p.trigger.MissingReportLimit = 1
	first := p.fire(t)
	identity := runstate.ConversationIdentity{Agent: "architect", Role: domain.RoleArchitect}
	hold, err := p.conversations.Claim(context.Background(), identity)
	if err != nil {
		t.Fatal(err)
	}
	// Open and save the new conversation as an operator would, without another
	// provider invocation. The stale pass count must not replace it again.
	current, err := p.conversations.Load(identity)
	if err != nil {
		t.Fatal(err)
	}
	current.ConversationID, err = runstate.NewConversationID()
	if err != nil {
		t.Fatal(err)
	}
	current.ProviderSessionID = ""
	if err := p.conversations.Save(current); err != nil {
		t.Fatal(err)
	}
	if err := hold.Release(); err != nil {
		t.Fatal(err)
	}
	next := p.fire(t)
	if next.ConversationReplacement != nil || next.ConversationID != current.ConversationID || next.ConversationID == first.ConversationID {
		t.Fatalf("replaced a conversation the operator already replaced: %+v", next)
	}
}

// Only Show is permitted by these replies; embedding the interface makes any
// unexpected tracker operation fail the test rather than hiding it.
type documentPassTracker struct {
	chat.Tracker
	reads []string
}

// List is the listing a report is recorded against, to find the work items it
// names; this tracker holds none.
func (t *documentPassTracker) List(context.Context, string) ([]beads.WorkItem, error) {
	return nil, nil
}

func (t *documentPassTracker) Show(_ context.Context, id string) (beads.WorkItem, error) {
	t.reads = append(t.reads, id)
	return beads.WorkItem{ID: id, Title: "Inspect document recovery", Status: "open"}, nil
}

func TestARecurringDocumentRefusalKeepsTheOtherActionsAndDoesNotFailThePass(t *testing.T) {
	t.Parallel()
	tracker := &documentPassTracker{}
	// The third design is refused for being filed outside the designs home.
	document := func(id string) string {
		directory := "docs/designs"
		if id == "refused-design" {
			directory = "docs/product"
		}
		return artifact.WriteFence + "\n" + `{"documents":[{"action":"create","id":"` + id + `","kind":"design","title":"` + id + `","directory":"` + directory + `","body":"# Design","reason":"record the design"}]}` + "\n```\n"
	}
	p := newReportRecoveryPassWithOptions(t, func(o *chat.Options) {
		if err := os.MkdirAll(o.Repository, 0o755); err != nil {
			t.Fatal(err)
		}
		o.Documents = artifact.StoreFor(o.Repository, config.Product{Specifications: config.DefaultSpecifications, Designs: config.DefaultDesigns, Decisions: config.DefaultDecisions, Invariants: config.DefaultInvariants})
		o.Tracker = tracker
	}, document("first-design")+recoveredReport, document("second-design")+recoveredReport,
		document("refused-design")+rememberedRuling+"\n```yoyodyne-tracker\n"+`{"actions":[{"action":"read","id":"example-1"}]}`+"\n```\n```yoyodyne-report\n"+`{"reports":[{"severity":"note","message":"The design is ready. Its submission is waiting."}]}`+"\n```\n", recoveredReport)
	for i := 0; i < 2; i++ {
		seed := p.fire(t)
		if seed.Failed || seed.Result == nil || len(p.backend.requests) != i+1 {
			t.Fatalf("seed pass %d = %+v; requests = %+v", i, seed, p.backend.requests)
		}
	}
	pass := p.fire(t)
	if pass.Failed || pass.Result == nil || pass.Result.Status != "complete" || len(pass.Saved) != 1 || pass.ReportsFiled != 1 {
		t.Fatalf("pass = %+v", pass)
	}
	if len(tracker.reads) != 1 || tracker.reads[0] != "example-1" {
		t.Fatalf("tracker reads = %v", tracker.reads)
	}
	if len(p.backend.requests) != 4 {
		t.Fatalf("requests = %d", len(p.backend.requests))
	}
	prompt := p.backend.requests[3].Prompt
	for _, want := range []string{"Document submission refused", "docs/product", "document-1.1", "first-design", "document-2.1", "second-design", "example-1", "review-wait"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("refusal prompt lacks %q: %s", want, prompt)
		}
	}
	memories, _, err := p.memories.Live("architect")
	if err != nil || len(memories) != 1 {
		t.Fatalf("memories = %+v, %v", memories, err)
	}
	// Both waiting documents remain undecided in the durable conversation.
	state, err := p.conversations.Load(runstate.ConversationIdentity{Agent: "architect", Role: domain.RoleArchitect})
	if err != nil || len(state.PendingWrites) != 2 {
		t.Fatalf("waiting documents = %+v, %v", state.PendingWrites, err)
	}
	for i, id := range []string{"first-design", "second-design"} {
		write := state.PendingWrites[i]
		if write.Artifact != id || write.Body != "# Design" || write.Action != "create" {
			t.Fatalf("waiting document changed: %+v", write)
		}
		path := filepath.Join(p.backend.requests[0].WorkingDirectory, "docs", "designs", id+".md")
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("a waiting document was written: %s, %v", path, err)
		}
	}
}

func TestARecurringInterruptedReplyStillFailsAndKeepsItsSavedWrites(t *testing.T) {
	t.Parallel()
	more := "```yoyodyne-sweep\n" + `{"status":"more","summary":"saved the ruling"}` + "\n```"
	p := newReportRecoveryPass(t, rememberedRuling+more, "The next ruling begins, because")
	p.backend.interrupted = true
	task := p.trigger.Tasks["architect-pass"]
	task.MaxTurns = 2
	p.trigger.Tasks["architect-pass"] = task
	pass := p.fire(t)
	if !pass.Failed || len(pass.Saved) != 1 || !strings.Contains(pass.Problem, "the provider closed the stream") {
		t.Fatalf("pass = %+v", pass)
	}
	events, err := p.conversations.LoadEvents(pass.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range events {
		if event.Type == execution.EventAgentMessage && strings.Contains(string(event.Payload), "The next ruling begins, because") {
			found = true
		}
	}
	if !found {
		t.Fatal("the partial reply was not saved")
	}
}

func TestARecurringDocumentOwnershipRefusalKeepsTheOtherActionsAndDoesNotFailThePass(t *testing.T) {
	t.Parallel()
	tracker := &documentPassTracker{}
	answer := artifact.WriteFence + "\n" + `{"documents":[{"action":"create","id":"refused-goals","kind":"goals","title":"Goals","directory":"docs/product","body":"# Goals","reason":"record the goals"}]}` + "\n```\n" +
		rememberedRuling + "\n```yoyodyne-tracker\n" + `{"actions":[{"action":"read","id":"example-1"}]}` + "\n```\n```yoyodyne-report\n" + `{"reports":[{"severity":"note","message":"The goals belong to the product manager. The design work continues."}]}` + "\n```\n"
	p := newReportRecoveryPassWithOptions(t, func(o *chat.Options) {
		if err := os.MkdirAll(o.Repository, 0o755); err != nil {
			t.Fatal(err)
		}
		o.Documents = artifact.StoreFor(o.Repository, config.Product{Specifications: config.DefaultSpecifications, Designs: config.DefaultDesigns, Decisions: config.DefaultDecisions, Invariants: config.DefaultInvariants})
		o.Tracker = tracker
	}, answer, recoveredReport)
	pass := p.fire(t)
	if pass.Failed || pass.Result == nil || pass.Result.Status != "complete" || len(pass.Saved) != 1 || pass.ReportsFiled != 1 {
		t.Fatalf("pass = %+v", pass)
	}
	if len(tracker.reads) != 1 || tracker.reads[0] != "example-1" {
		t.Fatalf("tracker reads = %v", tracker.reads)
	}
	if len(p.backend.requests) != 2 {
		t.Fatalf("requests = %d", len(p.backend.requests))
	}
	prompt := p.backend.requests[1].Prompt
	for _, want := range []string{"Document submission refused", "only the role that owns", "example-1", "review-wait"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("refusal prompt lacks %q: %s", want, prompt)
		}
	}
	memories, _, err := p.memories.Live("architect")
	if err != nil || len(memories) != 1 {
		t.Fatalf("memories = %+v, %v", memories, err)
	}
	state, err := p.conversations.Load(runstate.ConversationIdentity{Agent: "architect", Role: domain.RoleArchitect})
	if err != nil || len(state.PendingWrites) != 0 {
		t.Fatalf("waiting documents = %+v, %v", state.PendingWrites, err)
	}
	events, err := p.conversations.LoadEvents(pass.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if event.Type == execution.EventDocumentDrafted {
			t.Fatalf("refused document was recorded: %+v", event)
		}
	}
	path := filepath.Join(p.backend.requests[0].WorkingDirectory, "docs", "product", "refused-goals.md")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("refused document was written: %s, %v", path, err)
	}
}

func TestFailedRolePassFindingCarriesPrintedOutputAndNamesAnotherOwner(t *testing.T) {
	for _, tc := range []struct {
		role                domain.AgentRole
		agent, want, absent string
	}{
		{domain.RoleArchitect, "", "the development manager resolves the cause", ""},
		{domain.RoleDevelopmentManager, "", "factory-flow program manager factory-watch must answer", "the development manager resolves"},
		{domain.RoleProgramManager, "factory-watch", "Lead Product Manager must answer", "the development manager resolves"},
	} {
		t.Run(string(tc.role), func(t *testing.T) {
			p := newReportRecoveryPass(t, "fail", "fail", "fail")
			p.backend.failure = &backendapi.RunResult{Backend: domain.BackendClaudeCode, IsError: true, StopReason: "process_exit_1", FinalText: "session printed this", Process: execution.ProcessResult{Stdout: strings.Repeat("old output\n", 600), Stderr: "last cause: password=secret-value"}}
			task := p.trigger.Tasks["architect-pass"]
			task.Role = tc.role
			p.trigger.Tasks = map[string]config.RecurringTask{"architect-pass": task}
			// The task's agent binding is configured through the trigger's agent selector.
			if tc.agent != "" {
				p.trigger.Tasks = nil
				p.trigger.Instances = map[string]config.AgentConfig{tc.agent: {Role: domain.RoleProgramManager, Triggers: config.Triggers{Every: config.Duration(time.Hour)}}}
			}
			for i := 0; i < 3; i++ {
				pass := p.fire(t)
				if !pass.Failed || !strings.Contains(pass.FailureOutput, "earlier output omitted") || !strings.Contains(pass.FailureOutput, "last cause") || strings.Contains(pass.FailureOutput, "secret-value") || len(pass.FailureOutput) > 4096 {
					t.Fatalf("failed pass = %+v", pass)
				}
			}
			findings, err := p.reports.List()
			if err != nil || len(findings) != 1 {
				t.Fatalf("findings = %+v, %v", findings, err)
			}
			message := findings[0].Message
			if !strings.Contains(message, tc.want) || (tc.absent != "" && strings.Contains(message, tc.absent)) || !strings.Contains(message, "last cause") || !strings.Contains(message, "retaining the last 2560 bytes") {
				t.Fatalf("finding = %s", message)
			}
		})
	}
}

func TestFailedRolePassFindingKeepsTheTerminalDiagnosticAfterPrintedOutput(t *testing.T) {
	p := newReportRecoveryPass(t, "fail", "fail", "fail")
	const diagnostic = "terminal cause: session refused secret-value"
	p.backend.failure = &backendapi.RunResult{Backend: domain.BackendClaudeCode, IsError: true, StopReason: "process_exit_1", FinalText: diagnostic}
	for i := 0; i < 3; i++ {
		pass := p.fire(t)
		if !strings.Contains(pass.FailureOutput, "last cause:") || !strings.Contains(pass.FailureOutput, "terminal cause: session refused") || !strings.Contains(pass.FailureOutput, "earlier output omitted") || strings.Contains(pass.FailureOutput, "secret-value") || len(pass.FailureOutput) > runstate.MaxSweepTextBytes {
			t.Fatalf("saved failure output = %q", pass.FailureOutput)
		}
	}
	findings, err := p.reports.List()
	if err != nil || len(findings) != 1 {
		t.Fatalf("findings = %+v, %v", findings, err)
	}
	if !strings.Contains(findings[0].Message, "terminal cause: session refused") || strings.Contains(findings[0].Message, "secret-value") {
		t.Fatalf("finding = %s", findings[0].Message)
	}
}

// settledWithoutAssumptions is an account the harness refuses for its shape: a
// ruling listed under "settled" that writes down no assumptions.
const settledWithoutAssumptions = "Ruled on it.\n```yoyodyne-sweep\n" + `{"status":"complete","summary":"ruled on the waiting item","settled":[{"item":"x-1","decision":"the checks wait at review"}]}` + "\n```"

const settledWithAssumptions = "```yoyodyne-sweep\n" + `{"status":"complete","summary":"ruled on the waiting item","settled":[{"item":"x-1","decision":"the checks wait at review","assumptions":["the provider answers within the turn"]}]}` + "\n```"

// An account refused for a missing field is handed back with the refusal's
// reason in the same pass, and the corrected account is the one recorded.
func TestARefusedRecurringReportIsCorrectedOnceInTheSamePass(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, settledWithoutAssumptions, settledWithAssumptions)
	pass := p.fire(t)
	requests := p.backend.requests
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want the work and one correction", len(requests))
	}
	correction := requests[1].Prompt
	for _, want := range []string{"refused the closing report block", "a decision writes down the assumptions it made", "only request to correct it", "Do not repeat any action", `"assumptions"`, "at least one entry in \"assumptions\""} {
		if !strings.Contains(correction, want) {
			t.Errorf("the correction request does not say %q:\n%s", want, correction)
		}
	}
	if requests[1].SessionID == "" {
		t.Error("the correction was not asked in the same session as the work")
	}
	if pass.Failed || pass.Unfinished() || pass.Turns != 2 || pass.Result == nil {
		t.Fatalf("pass = %+v, want one completed pass with the corrected account", pass)
	}
	if settled, found := pass.Result.SettledItem("x-1"); !found || len(settled.Assumptions) != 1 {
		t.Fatalf("settled = %+v, %v, want the corrected ruling", settled, found)
	}
	if math.Abs(pass.CostUSD-0.24) > 1e-9 {
		t.Errorf("cost = %v, want both replies' cost", pass.CostUSD)
	}
	if !strings.Contains(pass.Problem, "first closing report was refused because") || !strings.Contains(pass.Problem, "assumptions") {
		t.Errorf("the record does not say the first account was refused and why: %s", pass.Problem)
	}
}

// A corrected account that is still refused fails the pass, with the reason
// recorded, after exactly one request to correct it.
func TestARecurringReportStillRefusedAfterItsCorrectionFailsWithTheReason(t *testing.T) {
	t.Parallel()
	p := newReportRecoveryPass(t, settledWithoutAssumptions, settledWithoutAssumptions)
	pass := p.fire(t)
	if len(p.backend.requests) != 2 {
		t.Fatalf("requests = %d, want the work and exactly one correction", len(p.backend.requests))
	}
	if !pass.Failed || pass.Result != nil || pass.Turns != 2 {
		t.Fatalf("pass = %+v, want failed with no account", pass)
	}
	for _, want := range []string{"refused because", "a decision writes down the assumptions it made", "one request to correct it"} {
		if !strings.Contains(pass.Problem, want) {
			t.Errorf("the record does not say %q: %s", want, pass.Problem)
		}
	}
	if !strings.Contains(renderSweep(pass), "FAILED PASS") {
		t.Errorf("listing hides the failure: %s", renderSweep(pass))
	}
}

// A pass asks for a correction at most once, however many of its turns give a
// refused account.
func TestARecurringPassAsksForACorrectionAtMostOnceAcrossWorkTurns(t *testing.T) {
	t.Parallel()
	more := "```yoyodyne-sweep\n" + `{"status":"more","summary":"one ruling recorded"}` + "\n```"
	refused := strings.Replace(settledWithoutAssumptions, `"complete"`, `"more"`, 1)
	p := newReportRecoveryPass(t, refused, more, settledWithoutAssumptions, more)
	task := p.trigger.Tasks["architect-pass"]
	task.MaxTurns = 3
	p.trigger.Tasks["architect-pass"] = task
	pass := p.fire(t)
	if len(p.backend.requests) != 4 {
		t.Fatalf("requests = %d, want three work turns and one correction", len(p.backend.requests))
	}
	if pass.Failed || pass.Result == nil || pass.Result.Summary != "one ruling recorded" {
		t.Fatalf("pass = %+v, want the corrected account kept as partial", pass)
	}
}

// A pass whose reply carries an unreadable block beside the rest of its work,
// and two sweep blocks, keeps everything else it did: the memory is recorded,
// the last sweep block is the account, the record names the refused block
// beside what the pass decided, and the next pass opens with both told to it.
func TestAPassWithARefusedBlockAndTwoSweepBlocksKeepsItsWorkAndIsToldNextTime(t *testing.T) {
	t.Parallel()

	first := rememberedRuling + "\n\n```yoyodyne-health\nnot json\n```\n\n" +
		"```yoyodyne-sweep\n" + `{"status":"more","summary":"halfway"}` + "\n```\n\n" + recoveredReport
	p := newReportRecoveryPass(t, first, recoveredReport)

	pass := p.fire(t)
	if pass.Failed || pass.Result == nil || pass.Result.Summary != "recorded the ruling" {
		t.Fatalf("first pass = %+v, want the last sweep block recorded as the account", pass)
	}
	if !strings.Contains(pass.Problem, "more than one sweep block") || !strings.Contains(pass.Problem, "health read block was refused") {
		t.Fatalf("first pass problem = %q, want the extra sweep block and the refused question named", pass.Problem)
	}
	memories, _, err := p.memories.Live("architect")
	if err != nil || len(memories) != 1 {
		t.Fatalf("memories = %+v, %v; want the memory written beside the refused block", memories, err)
	}

	p.fire(t)
	if len(p.backend.requests) != 2 {
		t.Fatalf("requests = %d, want one per pass", len(p.backend.requests))
	}
	next := p.backend.requests[1].Prompt
	if !strings.Contains(next, "carried more than one sweep block") || !strings.Contains(next, "A block in your last reply was refused") {
		t.Fatalf("second pass prompt does not tell the role what its last reply lost:\n%s", next)
	}
}
