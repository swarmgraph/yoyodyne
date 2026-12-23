package director

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// statusAnswer is the part of a factory's `yoyo status --json` answer the
// state is judged from. It is read leniently, by field name, because the
// factory may run a different build from the director's: a field this build
// does not know is ignored, and one the factory's build does not carry is
// absent rather than an error.
type statusAnswer struct {
	Error         string    `json:"error"`
	Standing      *standing `json:"standing"`
	StandingBrief string    `json:"standing_brief"`
}

type standing struct {
	Services *struct {
		SupervisorRunning bool `json:"supervisor_running"`
		Record            struct {
			Children []struct {
				Service string              `json:"service"`
				State   runstate.ChildState `json:"state"`
				Reason  string              `json:"reason"`
			} `json:"children"`
		} `json:"record"`
	} `json:"services"`
	ServicesProblem string `json:"services_problem"`
	StartsStopped   *struct {
		Stall struct {
			Reason ownership.StallReason `json:"reason"`
			Says   string                `json:"says"`
		} `json:"stall"`
	} `json:"starts_stopped"`
	ProviderOutage  json.RawMessage `json:"provider_outage"`
	CapacityHold    json.RawMessage `json:"capacity_hold"`
	NeedsHuman      []attention     `json:"needs_human"`
	FactoryProblems []attention     `json:"factory_problems"`
	Running         []any           `json:"running"`
	RunningProblem  string          `json:"running_problem"`
	Working         []any           `json:"working"`
	WorkingProblem  string          `json:"working_problem"`
}

type attention struct {
	Kind ownership.Kind `json:"kind"`
	ID   string         `json:"id"`
}

// The values the state is judged from are compared through the types and
// constants that own them: an attention entry's kind (ownership.Kind) and the
// switch a hold entry names (readmodel.HoldOperator, readmodel.HoldCapacity),
// a stall's reason (ownership.StallReason), and a part's state
// (runstate.ChildState). Each is a plain string in the answer, so another
// build's answer decodes into them, and a value this build does not know is
// simply one nothing here matches.

// StateOf reads a factory's `yoyo status --json` answer and says which state it
// is in, what that was judged from, and the factory's four lines in brief as
// it printed them. An answer that cannot be read, that carries an error, or
// that carries no standing is an error, and the caller shows the factory as
// not readable: a factory is never shown as healthy on a reading that did not
// say so.
func StateOf(out []byte) (State, string, string, error) {
	var answer statusAnswer
	if err := json.Unmarshal(out, &answer); err != nil {
		return "", "", "", fmt.Errorf("its status answer could not be read: %v", err)
	}
	if answer.Error != "" {
		return "", "", "", fmt.Errorf("its status command said: %s", answer.Error)
	}
	s := answer.Standing
	if s == nil {
		return "", "", "", errors.New("its status answer says nothing about where the factory stands")
	}
	brief := answer.StandingBrief
	if brief == "" {
		brief = "(this factory's build does not give its status lines in brief; `yoyo status` in it prints them)\n"
	}
	if s.Services == nil {
		problem := s.ServicesProblem
		if problem == "" {
			problem = "its status says nothing about its supervisor"
		}
		return "", "", "", fmt.Errorf("whether its supervisor is running could not be read: %s", problem)
	}
	if !s.Services.SupervisorRunning {
		return Stopped, "no supervisor is running for it", brief, nil
	}
	if why := pausedBecause(s); why != "" {
		return Paused, why, brief, nil
	}
	if why := stuckBecause(s); why != "" {
		return Stuck, why, brief, nil
	}
	if s.RunningProblem != "" || s.WorkingProblem != "" {
		return "", "", "", fmt.Errorf("whether it is working could not be read: %s", strings.TrimSpace(s.RunningProblem+" "+s.WorkingProblem))
	}
	if len(s.Running) > 0 || len(s.Working) > 0 {
		return Working, "its Running or Working line names something", brief, nil
	}
	return Idle, "its Running and Working lines both say nothing", brief, nil
}

// attentionEntries is every entry the reading names as needing somebody,
// whoever's move it is.
func (s *standing) attentionEntries() []attention {
	return append(append([]attention{}, s.NeedsHuman...), s.FactoryProblems...)
}

// What a factory paused on its provider was judged from. Every factory on
// the machine pauses this way at once when the provider login lapses, so the
// watch tells the operator about all of them in one message (alerts.go).
const (
	WhyProviderAway       = "paused on its provider, which is answering nobody: not logged in, or not reachable"
	WhyProviderOutOfUsage = "paused on its provider, which is out of usage"
)

func pausedBecause(s *standing) string {
	var stall ownership.StallReason
	if s.StartsStopped != nil {
		stall = s.StartsStopped.Stall.Reason
	}
	for _, entry := range s.attentionEntries() {
		if entry.Kind == ownership.KindHold && entry.ID == readmodel.HoldOperator {
			return "the operator's pause is set"
		}
	}
	if stall == ownership.StallOperatorHold {
		return "the operator's pause is set"
	}
	if hasValue(s.ProviderOutage) || stall == ownership.StallProviderAway {
		return WhyProviderAway
	}
	for _, entry := range s.attentionEntries() {
		if entry.Kind == ownership.KindOutage {
			return WhyProviderAway
		}
	}
	if hasValue(s.CapacityHold) || stall == ownership.StallProviderWindow {
		return WhyProviderOutOfUsage
	}
	for _, entry := range s.attentionEntries() {
		if entry.Kind == ownership.KindHold && entry.ID == readmodel.HoldCapacity {
			return WhyProviderOutOfUsage
		}
	}
	return ""
}

func stuckBecause(s *standing) string {
	for _, entry := range s.attentionEntries() {
		if entry.Kind == ownership.KindFactoryStall {
			return "its own reading says nothing has moved"
		}
	}
	if s.StartsStopped != nil && s.StartsStopped.Stall.Reason == ownership.StallDrainOverrun {
		return "moving onto a new build has run past its limit"
	}
	for _, child := range s.Services.Record.Children {
		if child.State == runstate.ChildDegraded {
			why := "its supervisor has left " + child.Service + " down"
			if child.Reason != "" {
				why += ": " + child.Reason
			}
			return why
		}
	}
	for _, entry := range s.attentionEntries() {
		if entry.Kind == ownership.KindDegradedService {
			return "its supervisor has left " + entry.ID + " down"
		}
	}
	return ""
}

func hasValue(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed != "" && trimmed != "null"
}
