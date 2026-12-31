// Package epiccheck makes the check of the whole epic for one naming: it asks the
// one decision, gives the project's declared checks' results on the commit it
// reads, reserves the call in the epic's progress before it is made, and keeps the
// answer a reviewer session that did none of the work gave for each thing the
// description asks. docs/designs/epic-mode-design.md states the rule, in
// section 6 (piece 10).
package epiccheck

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Progress is what is written. It is satisfied by the store of internal/epicprogress.
type Progress interface {
	CallWhileOpen(naming epicprogress.Naming, id, purpose string, lookUp func() (string, epicprogress.Looked, error), send func() (string, error)) (string, error)
	Checked(naming epicprogress.Naming, check epicprogress.Check) (epicprogress.Check, error)
	Refused(naming epicprogress.Naming, id, why string) error
}

// Request is one check, for the session that makes it: what it is told to do, and
// what it is given.
type Request struct {
	ID     string
	Naming epicprogress.Naming
	Commit string
	System string
	Prompt string
}

// Member is one member of the epic as the session is given it. Change is the
// commit its change landed as, or the approved head handed over, and is empty for
// a member done with no change. Review is what its reviewer decided and said.
// Sessions are every developer and reviewer session of its runs. Delivered is
// set for a member counted done by a tie to the item whose landed change did its
// work, and that change is then read as the member's. NoFile is set for a member
// counted done because its close recorded that its work changes no file.
type Member struct {
	WorkItemID string
	Title      string
	Change     string
	Review     string
	Sessions   []string
	Delivered  *Delivered
	NoFile     *NoFile
}

// NoFile is a member whose work changes no file as the check is given it: the
// role that finished it in its own conversation and the reason it gave, where the
// item's notes hold one, and the role that closed it with the reason recorded.
// Whether the work was done is judged from these, because no commit holds it.
type NoFile struct {
	FinishedBy domain.AgentRole
	Finished   string
	ClosedBy   domain.AgentRole
	Reason     string
}

// Delivered is a member's tie as the check is given it: the item that delivered
// it, that item's landed change, and the reason the role closing the member gave.
// That the change did the member's work is that role's judgment, which this check
// is the one to test (docs/designs/epic-mode-design.md, section 4, "When a
// member is done").
type Delivered struct {
	By       string
	Commit   string
	Document string
	Reason   string
}

// Given is what one check reads. Epic is the operator's record of the naming,
// Entry what is kept of its progress, and Commits the target branch at the one
// commit recorded, or each approved head where changes were handed over. Titles
// names the items the operator took out. Again is a check made again on new
// approved heads after a change handed over was repaired (Entry.Repaired), which
// is not a round of correction. Environments is every environment's check and
// test that passed where the harness runs them, in the runs of the members and of
// the items taken out (EnvironmentsPassed), which is what shows a step a person
// takes to set one up was taken.
type Given struct {
	Epic         epicscope.Epic
	Entry        epicprogress.Entry
	Members      []Member
	Commits      []string
	HandedOver   bool
	Titles       map[string]string
	Again        bool
	Environments []Environment
}

// Checker makes checks of the whole epic.
type Checker struct {
	Progress Progress
	// MayStart asks the one decision on what may start (internal/maystart). It is
	// never asked about the epic's budget: a check that is owed is made past it.
	MayStart func(maystart.Start) maystart.Decision
	// LookUp finds what became of a check that was reserved and has no result kept:
	// its recorded answer, that it was never sent, or that nothing can tell.
	LookUp func(id string) (string, epicprogress.Looked, error)
	// Judge makes the call in a new reviewer session that is never resumed and may
	// write nothing, and answers what was recorded (Recorded).
	Judge func(ctx context.Context, request Request) (string, error)
	// Commands is the project's configured checks, run whole. Queued is every merge
	// queue candidate that landed as the commit it was checked on, Recorded every
	// run of the scheduled check of the target branch, and RunChecks runs the commands
	// whole on one commit in a checkout of its own, under the limits every check
	// runs under.
	Commands  []string
	Queued    func() ([]Queued, error)
	Recorded  func() ([]runstate.MainCheckRun, error)
	RunChecks func(ctx context.Context, commit string, commands []string) ([]runstate.MainCheckResult, error)
	// TestPaths, Changed and Show say whether an environment's test that passed on
	// one commit stands for the commit the check reads (stands): TestPaths names,
	// by environment, the paths file of the path check that runs the same command
	// as its test, which is what that test covers; Changed is every file that
	// differs between two commits; and Show is a file as a commit holds it.
	TestPaths map[string]string
	Changed   func(ctx context.Context, from, to string) ([]string, error)
	Show      func(ctx context.Context, commit, file string) ([]byte, error)
	// TestEnvironment runs the environment named name's install steps and then
	// its test on commit, in a checkout of its own, the way a developer run runs
	// them and under the same limits, and answers how the test ended and the end
	// of what it printed (testsOwed). Only the caller's stop is an error.
	TestEnvironment func(ctx context.Context, commit, name string) (runstate.MainCheckResult, string, error)
	// Holds answers whether head holds commit in its history. It is how the check
	// confirms the commit it reads holds every member's landed change before it
	// judges anything (Absent).
	Holds func(ctx context.Context, commit, head string) (bool, error)
}

// Missing is a member's landed change that the commit a check would read does
// not hold.
type Missing struct {
	WorkItemID string
	Change     string
	Read       string
}

// ErrChangesMissing is a check of the whole epic not made because the commit it
// would read does not hold every member's landed change. Judged there, the check
// would report the work of the members it lacks as missing when it has landed.
var ErrChangesMissing = errors.New("the commit the check of the whole epic would read does not hold every member's landed change, so the epic is not judged on it")

// Absent is each member's landed change the commits given does not hold: the
// member's own change, or the tied item's for a member counted done by a tie. A
// member done with no change has none to hold. Where changes were handed over,
// each commit read is a member's own approved head, so nothing is asked. holds
// is Checker.Holds; where it is nil nothing can confirm the commit, which is an
// error.
func Absent(ctx context.Context, holds func(ctx context.Context, commit, head string) (bool, error), given Given) ([]Missing, error) {
	if given.HandedOver {
		return nil, nil
	}
	var missing []Missing
	for _, member := range given.Members {
		change := member.Change
		if member.Delivered != nil {
			change = member.Delivered.Commit
		}
		if strings.TrimSpace(change) == "" {
			continue
		}
		for _, read := range given.Commits {
			if holds == nil {
				return nil, fmt.Errorf("nothing here can tell whether commit %s holds the landed change of %s", read, member.WorkItemID)
			}
			held, err := holds(ctx, change, read)
			if err != nil {
				return nil, fmt.Errorf("whether commit %s holds the landed change of %s, commit %s, could not be told: %w", read, member.WorkItemID, change, err)
			}
			if !held {
				missing = append(missing, Missing{WorkItemID: member.WorkItemID, Change: change, Read: read})
			}
		}
	}
	return missing, nil
}

// missingError names each change missing, in ErrChangesMissing's words.
func missingError(missing []Missing) error {
	said := make([]string, 0, len(missing))
	for _, absent := range missing {
		said = append(said, fmt.Sprintf("commit %s does not hold the landed change of %s, commit %s", absent.Read, absent.WorkItemID, absent.Change))
	}
	return fmt.Errorf("%w: %s", ErrChangesMissing, strings.Join(said, "; "))
}

// recorded is a session's answer, as it is kept with the reservation, and the
// session that gave it.
type recorded struct {
	Findings []epicprogress.Finding `json:"findings"`
	Session  string                 `json:"session"`
}

// Recorded is what is kept of a session's answer: the findings its final text
// gives, and the session. A text with no findings that can be read is an error,
// so nothing is kept.
func Recorded(finalText, session string) (string, error) {
	var said recorded
	from, to := strings.Index(finalText, "{"), strings.LastIndex(finalText, "}")
	if from < 0 || to < from || json.Unmarshal([]byte(finalText[from:to+1]), &said) != nil || len(said.Findings) == 0 {
		return "", errors.New("the checking session's answer could not be read")
	}
	if strings.TrimSpace(session) == "" {
		return "", errors.New("the checking session is not known")
	}
	encoded, err := json.Marshal(recorded{Findings: said.Findings, Session: session})
	return string(encoded), err
}

// Check makes the check with the identifier id of the naming. Where the decision
// does not let it start, nothing is run, called or kept, and the decision says
// why. A check already made under id is answered from what was kept, and one
// reserved and not answered is looked up before anything is sent again. An answer
// from a session that wrote or reviewed a member, or judged a piece that joined,
// is refused and nothing is kept of it but why: the check then waits for the
// development manager's handling of the report about it, and is made once more
// under the same identifier after it (epicprogress.Store.Refused).
func (c Checker) Check(ctx context.Context, naming epicprogress.Naming, id string, given Given) (epicprogress.Check, maystart.Decision, error) {
	decision := c.MayStart(maystart.CheckOfTheEpic(naming))
	if !decision.MayStart() {
		return epicprogress.Check{}, decision, nil
	}
	if c.Judge == nil || c.LookUp == nil {
		return epicprogress.Check{}, decision, errors.New("no reviewer session is given to make the check of the whole epic")
	}
	if len(given.Commits) == 0 || given.Epic.WorkItemID != naming.WorkItemID {
		return epicprogress.Check{}, decision, errors.New("the check of the whole epic needs the epic and the commit it reads")
	}
	// Before anything is reserved, run or sent, so a commit lacking a member's
	// change leaves nothing under way and the next try reads the target again.
	missing, err := Absent(ctx, c.Holds, given)
	if err != nil {
		return epicprogress.Check{}, decision, err
	}
	if len(missing) > 0 {
		return epicprogress.Check{}, decision, missingError(missing)
	}
	var results []Results
	for _, commit := range given.Commits {
		found, err := c.results(ctx, naming, id, commit)
		if err != nil {
			return epicprogress.Check{}, decision, err
		}
		results = append(results, found)
	}
	ran, err := c.testsOwed(ctx, naming, id, given.Environments, given.Commits)
	if err != nil {
		return epicprogress.Check{}, decision, err
	}
	environments := c.standing(ctx, latestEnvironments(given.Environments), given.Commits)
	commit := strings.Join(given.Commits, " ")
	says, err := c.Progress.CallWhileOpen(naming, id, fmt.Sprintf("%s %s at commit %s", epicprogress.CheckFor, naming.WorkItemID, commit),
		func() (string, epicprogress.Looked, error) { return c.LookUp(id) },
		func() (string, error) {
			return c.Judge(ctx, Request{ID: id, Naming: naming, Commit: commit, System: system, Prompt: prompt(given, results, environments, ran)})
		})
	if err != nil {
		return epicprogress.Check{}, decision, err
	}
	// An answer refused here, or by Checked, is written as refused, so the check
	// waits for the development manager rather than being made again under a new
	// identifier with the same inputs (epicprogress.Store.Refused).
	refuse := func(why error) (epicprogress.Check, maystart.Decision, error) {
		return epicprogress.Check{}, decision, errors.Join(fmt.Errorf("%w: %w", epicprogress.ErrAnswerRefused, why), c.Progress.Refused(naming, id, why.Error()))
	}
	var answer recorded
	decoder := json.NewDecoder(bytes.NewReader([]byte(says)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil {
		return refuse(fmt.Errorf("the recorded answer of check %s could not be read: %w", id, err))
	}
	if answer.Session == "" || slices.Contains(Worked(given), answer.Session) {
		return refuse(fmt.Errorf("the session %q that answered check %s is not one that did none of the epic's work, so its answer is not kept", answer.Session, id))
	}
	check, err := c.Progress.Checked(naming, epicprogress.Check{ID: id, Commit: commit, Findings: answer.Findings, Again: given.Again, Outputs: keptOutputs(results, ran)})
	return check, decision, err
}

// Worked is every session that wrote or reviewed a member, or judged a piece that
// may join: none of them may make the check.
func Worked(given Given) []string {
	var sessions []string
	for _, member := range given.Members {
		sessions = append(sessions, member.Sessions...)
	}
	for _, joined := range given.Entry.Joined {
		sessions = append(sessions, joined.Session)
	}
	for _, piece := range given.Entry.Pieces {
		if piece.Outcome != nil {
			sessions = append(sessions, piece.Outcome.Session)
		}
	}
	return slices.DeleteFunc(sessions, func(session string) bool { return strings.TrimSpace(session) == "" })
}
