package chat

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runrecover"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// What a reply's own request blocks had carried out, beside its tracker
// actions, documents, memories, reports and admissions, which the reply already
// counts. Each is noted as its round carries it out rather than read off the
// reply at the end: a restart, a pass request, a defect after landing, a hand
// step and the post-mortems each keep only the message's last outcome, so an
// earlier round's would be lost. Only what took effect is noted. A refusal, a
// repeat that did nothing again, and a recovery whose result is unknown are not;
// nor is a question, a proposal or a concern, which waits on somebody's answer.

// noteCarriedOut adds one thing carried out, as a short line that names what it
// was done to.
func (r *Reply) noteCarriedOut(format string, args ...any) {
	r.CarriedOut = append(r.CarriedOut, oneline.Bound(fmt.Sprintf(format, args...), runstate.MaxSweepActBytes))
}

func (r *Reply) noteRecoveries(round RecoveryRound) {
	for _, result := range round.Results {
		if result.Outcome == runrecover.Applied && !result.Repeat {
			r.noteCarriedOut("recovery decision %q on run %s", result.Action, result.Run)
		}
	}
}

func (r *Reply) noteMCPCalls(round MCPRound) {
	for _, call := range round.Calls {
		if call.acted {
			r.noteCarriedOut("outside tool call %s", call.Tool)
		}
	}
}

func (r *Reply) noteConfigWrite(outcome ConfigWriteOutcome) {
	if outcome.Checked {
		r.noteCarriedOut("request to change the configuration key %s, for work item %s", outcome.Ask.Key, outcome.Ask.Item)
	}
}

func (r *Reply) noteRestart(outcome RestartOutcome) {
	if outcome.Recorded {
		r.noteCarriedOut("request to restart %s", outcome.Ask.Part)
	}
}

func (r *Reply) notePassRequest(outcome PassRequestOutcome) {
	if outcome.Recorded {
		r.noteCarriedOut("request for a pass of %s", outcome.Ask.Agent)
	}
}

func (r *Reply) noteProposedAmendments(outcomes []ProposedAmendment) {
	for _, outcome := range outcomes {
		if outcome.Recorded {
			r.noteCarriedOut("change to %s proposed as %s", outcome.Artifact, outcome.ID)
		}
	}
}

func (r *Reply) noteLandedDefect(outcome LandedDefectOutcome) {
	if outcome.Recorded {
		r.noteCarriedOut("defect after landing recorded on run %s", outcome.Ask.Run)
	}
}

func (r *Reply) noteObserved(outcome ObservedOutcome) {
	if outcome.Recorded {
		r.noteCarriedOut("step taken by hand written down, by %s", outcome.Ask.By)
	}
}

// noteStopCauses leaves out the reports the post-mortems filed, which are
// counted with the reply's other reports.
func (r *Reply) noteStopCauses(outcome StopCauseOutcome) {
	if outcome.Counted > 0 {
		r.noteCarriedOut("%d stopped run(s) counted against their causes", outcome.Counted)
	}
	if outcome.Noted > 0 {
		r.noteCarriedOut("%d correction(s) noted against post-mortem reports", outcome.Noted)
	}
}
