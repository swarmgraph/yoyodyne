package chat

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runrecover"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Each request block that took effect is one line, an earlier round's kept
// where a later one replaced its outcome on the reply, and a line never passes
// the bound a pass's record holds it to.
func TestAReplyNotesEachRequestThatTookEffect(t *testing.T) {
	t.Parallel()

	var reply Reply
	reply.noteRecoveries(RecoveryRound{Results: []runrecover.Result{
		{Run: "run-applied", Action: runstate.RecoverWait, Outcome: runrecover.Applied},
		{Run: "run-repeat", Action: runstate.RecoverWait, Outcome: runrecover.Applied, Repeat: true},
		{Run: "run-refused", Action: runstate.RecoverWait, Outcome: runrecover.Refused},
		{Run: "run-unknown", Action: runstate.RecoverWait, Outcome: runrecover.Unknown},
	}})
	reply.noteMCPCalls(MCPRound{Calls: []MCPCall{{Tool: "chat.search"}, {Tool: "chat.send", acted: true}}})
	for _, took := range []bool{true, false} {
		reply.noteConfigWrite(ConfigWriteOutcome{Ask: ConfigWriteAsk{Key: "execution.work_poll", Item: "yoyodyne-1"}, Checked: took})
		reply.noteRestart(RestartOutcome{Ask: RestartAsk{Part: "dashboard"}, Recorded: took})
		reply.notePassRequest(PassRequestOutcome{Ask: PassAsk{Agent: "reliability-pm"}, Recorded: took})
		reply.noteLandedDefect(LandedDefectOutcome{Ask: LandedDefectAsk{Run: "run-landed"}, Recorded: took})
		reply.noteObserved(ObservedOutcome{Ask: ObservedAsk{By: strings.Repeat("é", runstate.MaxSweepActBytes)}, Recorded: took})
	}
	reply.noteStopCauses(StopCauseOutcome{Counted: 2, Noted: 1})
	reply.noteStopCauses(StopCauseOutcome{Already: 2})

	want := []string{"run-applied", "chat.send", "execution.work_poll", "dashboard", "reliability-pm", "run-landed", "by hand", "2 stopped run(s)", "1 correction(s)"}
	if len(reply.CarriedOut) != len(want) {
		t.Fatalf("CarriedOut = %q, want one line for each of %q", reply.CarriedOut, want)
	}
	for i, line := range reply.CarriedOut {
		if !strings.Contains(line, want[i]) || len(line) > runstate.MaxSweepActBytes {
			t.Errorf("line %d = %q (%d bytes), want it to name %q within the bound", i, line, len(line), want[i])
		}
	}
}

// A recovery carried out in a message is on its reply.
func TestARecoveryIsNotedOnTheReplyThatMadeIt(t *testing.T) {
	t.Parallel()

	options, _, _ := runToolOptions(t, domain.BackendClaudeCode, domain.RoleDevelopmentManager, recoverRequest, "The wait is recorded.")
	options.RunRecoverer = &fixedRecoverer{}
	reply, err := openTestSession(t, options).Send(context.Background(), "Put run-1a2b3c4d on a dependency wait.")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{`recovery decision "wait" on run run-1a2b3c4d`}; !slices.Equal(reply.CarriedOut, want) {
		t.Fatalf("CarriedOut = %q, want %q", reply.CarriedOut, want)
	}
}
