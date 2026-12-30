package readmodel

// A recurring task whose firings keep failing before their first turn.
//
// From 06:39Z on 2026-09-26 every development manager sweep was refused before
// its first turn — "operator message is 47768 bytes, limit is 32768", six times
// in a row — and every triage decision those sweeps would have made waited a
// day. Nothing said so anywhere a person reads: the sweep log held a line per
// firing reading like a partial pass, and the operator's assistant found it by
// reading the log.
//
// A firing like that is not the provider's wait, which the outage and capacity
// records already say; it is the harness refusing its own message, or unable
// to open the conversation or assemble the turn, and it does not end by
// waiting. So from the second such firing in a row it is an entry on the
// attention line, read from the sweep log alone — the firings record their own
// cause, and this counts them.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// FailingTaskThreshold is how many firings in a row have to fail before their
// first turn before the task is said to be failing. One is a firing that
// failed; two is a task that will go on failing, which is the thing a person
// has to be told.
const FailingTaskThreshold = 2

// FailingTask is a task whose firings have failed repeatedly: which task, the
// latest cause, how many in a row, and since when. ProductPass marks the broader
// finding that waits for a successful pass, with its watching and resolving roles.
type FailingTask struct {
	ProductPass bool                   `json:"product_pass,omitempty"`
	Ownership   *ownership.PassFailure `json:"ownership,omitempty"`
	ReportID    string                 `json:"report_id,omitempty"`
	// RefusedStart marks the scheduled document pass refused its start, read
	// from the record of document checks rather than the sweep log.
	RefusedStart bool `json:"refused_start,omitempty"`
	// RefusedLanding marks the weekly header landing of that pass refused, read
	// from the same record; the pass itself went on to its checks.
	RefusedLanding bool             `json:"refused_landing,omitempty"`
	Task           string           `json:"task"`
	Role           domain.AgentRole `json:"role"`
	// Cause is the latest failed firing's, which is the one standing now.
	Cause runstate.PreTurnCause `json:"cause"`
	// Problem is what the latest failed firing's record says stopped it, which
	// carries the refusal's own words.
	Problem string `json:"problem"`
	// FailureOutput is the bounded, redacted end of what the latest failed
	// session printed, where it printed anything.
	FailureOutput string `json:"failure_output,omitempty"`
	// WentWrong is a product pass's latest failure in ordinary words, which the
	// line about it leads with ahead of the record's own.
	WentWrong string `json:"went_wrong,omitempty"`
	// Failures is how many firings in a row failed before their first turn,
	// counted back to the last firing that took one.
	Failures int `json:"failures"`
	// FirstAt is the first of those firings, RaisedAt the one that made it an
	// entry — the FailingTaskThreshold'th — and LatestAt the most recent.
	FirstAt  time.Time `json:"first_at"`
	RaisedAt time.Time `json:"raised_at"`
	LatestAt time.Time `json:"latest_at"`
}

// Says is the failure as a sentence: the task, what failed, and how many
// times.
func (f FailingTask) Says() string {
	if f.ProductPass {
		return (runstate.PassFailure{Task: f.Task, Failures: f.Failures, FirstAt: f.FirstAt, WentWrong: f.WentWrong, Problem: f.Problem, FailureOutput: f.FailureOutput}).Says()
	}
	if f.RefusedStart {
		return fmt.Sprintf("the scheduled %s was refused its start %d times in a row since %s: %s",
			f.Task, f.Failures, localMoment(f.FirstAt), singleLine(f.Problem, maxRefusalBytes))
	}
	if f.RefusedLanding {
		return fmt.Sprintf("the %s, which the scheduled %s makes, was refused or failed %d times in a row since %s: %s",
			f.Task, doccheck.PassName, f.Failures, localMoment(f.FirstAt), singleLine(f.Problem, maxRefusalBytes))
	}
	return fmt.Sprintf("the recurring task %s has failed before its first turn %d times in a row since %s: %s; latest: %s",
		f.Task, f.Failures, localMoment(f.FirstAt), f.Cause.Describe(), singleLine(f.Problem, maxRefusalBytes))
}

// Mark identifies one standing failure across readings: the task and the
// first firing of the run. A later firing that fails the same way is the same
// failure; one after a firing that took a turn is a new one.
func (f FailingTask) Mark() string {
	return f.Task + "@" + f.FirstAt.UTC().Format(time.RFC3339Nano)
}

// FailingTasksOf reads the recurring tasks that are failing before their first
// turn, from the sweep log: for each task, the firings since the last one that
// took a turn, counting those that recorded a pre-turn cause. A firing the
// provider refused, or that the outage wait recorded, neither counts nor ends
// the run — it asked nothing either way — and only a firing that took a turn
// ends it. The result is in task name order.
func FailingTasksOf(passes []runstate.Sweep) []FailingTask {
	byTask := map[string][]runstate.Sweep{}
	for _, pass := range passes {
		byTask[pass.Task] = append(byTask[pass.Task], pass)
	}
	var failing []FailingTask
	for task, recorded := range byTask {
		sort.SliceStable(recorded, func(first, second int) bool {
			return recorded[first].StartedAt.Before(recorded[second].StartedAt)
		})
		var run []runstate.Sweep
		for _, pass := range recorded {
			switch {
			case pass.Turns > 0:
				run = nil
			case pass.NotStarted != "":
				run = append(run, pass)
			}
		}
		if len(run) < FailingTaskThreshold {
			continue
		}
		latest := run[len(run)-1]
		failing = append(failing, FailingTask{
			Task:     task,
			Role:     latest.Role,
			Cause:    latest.NotStarted,
			Problem:  strings.TrimSpace(latest.Problem),
			Failures: len(run),
			FirstAt:  run[0].StartedAt,
			RaisedAt: run[FailingTaskThreshold-1].StartedAt,
			LatestAt: latest.StartedAt,
		})
	}
	sort.Slice(failing, func(first, second int) bool { return failing[first].Task < failing[second].Task })
	return failing
}

// ReadFailingTasks reads the sweep log and derives the failing tasks from it.
// A reading with no log wired says nothing; a log that cannot be read says so
// rather than reporting no task failing.
func ReadFailingTasks(sources Sources) ([]FailingTask, string) {
	if sources.Passes == nil {
		return nil, ""
	}
	passes, _, err := sources.Passes.List()
	return FailingTasksRead(passes, err)
}

// FailingTasksRead is ReadFailingTasks from one listing of the sweep log and
// the error that listing ended on, for a reader that keeps what it derived
// from the log between its passes.
func FailingTasksRead(passes []runstate.Sweep, err error) ([]FailingTask, string) {
	if err != nil && len(passes) == 0 {
		return nil, fmt.Sprintf("the recurring tasks' firings could not be read: %v", err)
	}
	var problem string
	if err != nil {
		problem = fmt.Sprintf("the recurring tasks' firings could only be read in part: %v", err)
	}
	return FailingTasksOf(passes), problem
}

// DocumentPassStarts is the tries to start the scheduled document pass refused
// since it last started, and the passes that went on without their weekly header
// landing. It is satisfied by doccheck.Record.
type DocumentPassStarts interface {
	RefusedStarts() ([]doccheck.PassStart, error)
	RefusedLandings() ([]doccheck.PassStart, error)
}

// ReadRefusedDocumentPass is the scheduled document pass refused its start
// FailingTaskThreshold times in a row or more, and nil otherwise. It ends once
// the pass starts.
func ReadRefusedDocumentPass(sources Sources) (*FailingTask, string) {
	if sources.DocumentPassStarts == nil {
		return nil, ""
	}
	refused, err := sources.DocumentPassStarts.RefusedStarts()
	if err != nil {
		return nil, fmt.Sprintf("whether the scheduled document pass could start could not be read: %v", err)
	}
	if len(refused) < FailingTaskThreshold {
		return nil, ""
	}
	latest := refused[len(refused)-1]
	return &FailingTask{RefusedStart: true, Task: doccheck.PassName, Problem: latest.Refused, Failures: len(refused),
		FirstAt: refused[0].At, RaisedAt: refused[FailingTaskThreshold-1].At, LatestAt: latest.At}, ""
}

// headerLandingTask is what a refused weekly header landing is listed under.
const headerLandingTask = "weekly header landing"

// ReadRefusedHeaderLanding is the scheduled document pass's weekly header
// landing refused or failed FailingTaskThreshold times in a row or more, and
// nil otherwise. It ends once a pass runs without that.
func ReadRefusedHeaderLanding(sources Sources) (*FailingTask, string) {
	if sources.DocumentPassStarts == nil {
		return nil, ""
	}
	refused, err := sources.DocumentPassStarts.RefusedLandings()
	if err != nil {
		return nil, fmt.Sprintf("whether the weekly header landing was refused could not be read: %v", err)
	}
	if len(refused) < FailingTaskThreshold {
		return nil, ""
	}
	latest := refused[len(refused)-1]
	return &FailingTask{RefusedLanding: true, Task: headerLandingTask, Problem: latest.LandingRefused, Failures: len(refused),
		FirstAt: refused[0].At, RaisedAt: refused[FailingTaskThreshold-1].At, LatestAt: latest.At}, ""
}

// FailingTaskAttention is a task failing before its first turn, as the
// attention line carries it, with its owner the ownership registry's: the
// factory's recorded ownership of a product pass where there is one, and the
// harness's otherwise, whether it refused what it composed for the pass or the
// conversation would not open.
func FailingTaskAttention(failing FailingTask) Attention {
	return resolved(Attention{Kind: AttentionFailingTask, ID: failing.Task, FailingTask: &failing})
}
