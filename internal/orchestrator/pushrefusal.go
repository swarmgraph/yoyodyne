package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/recovery"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A push the forge refuses for what the change carries — GitHub's push
// protection finding a secret, a file over its size limit — goes back to the
// run's developer as a repair round, with the forge's own words, rather than
// ending the run. Nothing about the forge or the harness's login answers that
// refusal; a different change does. Every other refusal keeps what it did
// before: a credential the forge turned away is the harness's identity stop, a
// network that dropped is waited out, and a protected branch or a moved one
// stops the run without charging the developer anything.
//
// The refusal reaches the developer the way a failed check does: the push
// records it on the run (runstate.PushRefusal), and the next round's checks
// hand it back first (refusedPushFailure in checkRoundChecks), so the repair
// loop charges one repair attempt for it and a spent budget ends the run as a
// failing check does. Before the repaired change is pushed, the branch is
// rebuilt as one commit onto the last commit the remote accepted
// (rebuildPastRefusedPush), because the forge reads every commit a push brings
// and the refused one would carry the secret again.
//
// Only a developer's change is handed back. A run of the harness's own, such as
// a document's publication, has no developer to repair it, and stops as before.

// refusedForContent is publishAttempt's error for a push the forge refused for
// what the change carries, once the refusal is recorded on the run. The
// developer's own publish after an attempt, and the owed publish before a
// review, pass over it and the round's checks hand it back; every other caller
// stops on it as it would on any refused push.
type refusedForContent struct{ err error }

func (e refusedForContent) Error() string { return e.err.Error() }
func (e refusedForContent) Unwrap() error { return e.err }

// handedToDeveloper reports a refusal the round's checks will hand back.
func handedToDeveloper(err error) bool {
	var refused refusedForContent
	return errors.As(err, &refused)
}

// pushRefusalCommand is what a refused push is named as where a failed check's
// command would be.
const pushRefusalCommand = "push to the forge"

// handsBackRefusedPush reports whether a refusal for the content would be
// handed to this run's developer.
func (a *activeRun) handsBackRefusedPush() bool {
	return !a.state.HarnessAuthored()
}

// pushedOnto is the commit the remote branch last accepted from this run, or
// the run's base where it accepted none: what a rebuilt push is made onto.
func (a *activeRun) pushedOnto(branch string) string {
	if pr := a.state.PullRequest; pr != nil && pr.Branch == branch && pr.HeadCommit != "" {
		return pr.HeadCommit
	}
	return a.worktree.BaseCommit
}

// recordRefusedPush records on the run's copy a push the forge refused for
// what the change carries, and reports whether it was that. Any other failure
// records nothing and is the caller's to answer as it always was.
//
// It is written with the run's next save, as the commit commitAttempt records
// is: the repair attempt the refusal is handed back as saves it, and so does
// the ending of a run that stops on it instead. A process that stops before
// then pushes the same commit again and is refused again, which records it
// again.
func (a *activeRun) recordRefusedPush(pushErr error, commit, branch string) bool {
	if pushErr == nil || !a.handsBackRefusedPush() || !recovery.ContentRefusedDetail(pushErr.Error()) {
		return false
	}
	if commit == "" {
		commit = a.state.HarnessCommit
	}
	now := a.pipeline.clock().Now()
	a.state.PushRefusal = &runstate.PushRefusal{
		Commit: commit,
		Branch: branch,
		Onto:   a.pushedOnto(branch),
		Says:   boundedHead(pushErr.Error(), runstate.MaxPushRefusalBytes),
		At:     now.UTC(),
	}
	a.state.UpdatedAt = now
	return true
}

// refusedPushFailure is the refusal recorded on the run's current commit as a
// failed check, the first time it is asked for. It is marked handed back here
// and saved with the repair attempt the loop spends on it, so a process that
// stops before then hands it back again.
func (a *activeRun) refusedPushFailure() (checkFailure, bool) {
	if !a.state.PushRefusalOwed() {
		return checkFailure{}, false
	}
	refusal := a.state.PushRefusal
	refusal.HandedBack = true
	return checkFailure{
		result: checks.Result{
			Command:       pushRefusalCommand,
			Process:       execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1},
			FailureOutput: refusal.Says,
		},
		refusedPush: true,
	}, true
}

// rebuildPastRefusedPush rebuilds the branch as one commit onto the commit the
// remote last accepted, once the developer has repaired a change whose push
// the forge refused, and does nothing otherwise. The rebuilt commit carries the
// same files, so the change the checks and the reviewer judge is the one the
// developer left.
func (a *activeRun) rebuildPastRefusedPush(ctx context.Context) error {
	if !a.state.PushRebuildOwed() {
		return nil
	}
	refusal := a.state.PushRefusal
	rebuilt, err := a.pipeline.Worktrees.RebuildOnto(ctx, a.worktree, refusal.Onto, attemptMessage(a.item, a.outcome))
	if err != nil {
		return stoppedBy(runstate.StopPublish, fmt.Errorf("rebuild the repaired change onto %s, the last commit the forge accepted, so the commit it refused is not pushed again: %w", refusal.Onto, err))
	}
	// Recorded on the run's copy the moment it exists, as commitAttempt records
	// its commit, and written with the record the push that follows saves.
	a.recordHarnessCommit(rebuilt)
	refusal.Rebuilt = rebuilt
	a.state.UpdatedAt = a.pipeline.clock().Now()
	return nil
}

// refusedPushRepairOpening is how the repair prompt opens for a push the forge
// refused for what the change carries.
func refusedPushRepairOpening(attempt, limit int) string {
	return fmt.Sprintf("The forge refused to accept the push of your change because of something the change contains, such as a secret or a file larger than it accepts. This is repair attempt %d of %d. Continue the change already in your worktree instead of starting over, and remove what the forge names below.\n\n"+
		"If what it names is test data, keep the test and build the value at run time from pieces, so that no secret-shaped string is written out whole in any file. The harness pushes your repaired change as one new commit, so the commit the forge refused is never sent to it again.\n\n", attempt, limit)
}

// boundedHead keeps the first bytes of a value within a limit, cut on a rune
// boundary. A forge's refusal says what it found first and how to resolve it
// last, so the start is what is kept.
func boundedHead(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}
