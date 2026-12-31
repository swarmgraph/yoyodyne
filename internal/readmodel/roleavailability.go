package readmodel

// Whether each management role is unavailable, since when, and why, worked out
// from the harness's own records and asking no provider anything:
// docs/designs/forward-progress.md, point 4, "When the development manager
// counts as unavailable". The same test is read for every management role and
// shown for each; only the development manager's answer is meant to let the
// harness act on its own, and nothing here acts.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// OverdueAtLeast is the least time a pass may stand overdue before its role is
// unavailable, however short its interval.
const OverdueAtLeast = time.Hour

// FailedPassesInARow is how many of a role's latest passes have to end without
// completing before the role is unavailable.
const FailedPassesInARow = 3

// ManagedRole is one management role as this reading needs it, from the
// configuration: the role, the agent its passes run as, and its scheduled
// interval. A program manager has one entry for each instance, named by its
// agent. Every is zero for a role no scheduled pass wakes.
type ManagedRole struct {
	Role  domain.AgentRole
	Agent string
	Every time.Duration
}

// UnavailableReason is which of the design's three reasons holds.
type UnavailableReason string

const (
	// UnavailableOverdue is a pass overdue: on the clock while epic mode is off,
	// or by an event owed to the role while it is on.
	UnavailableOverdue UnavailableReason = "pass-overdue"
	// UnavailableNoEndpoint is every provider endpoint the role's conversation
	// may use refused, by a usage limit, an exhausted endpoint or a lapsed login.
	UnavailableNoEndpoint UnavailableReason = "no-usable-endpoint"
	// UnavailablePassesFailing is the role's last three passes each ending
	// without completing.
	UnavailablePassesFailing UnavailableReason = "passes-not-completing"
)

// UnavailableBecause is one reason that holds, since when, and in plain words.
type UnavailableBecause struct {
	Reason UnavailableReason `json:"reason"`
	Since  time.Time         `json:"since"`
	Says   string            `json:"says"`
}

// RoleAvailability is one management role's answer. Since and Reason are the
// earliest of the reasons that hold; Because lists all of them.
type RoleAvailability struct {
	Role        domain.AgentRole     `json:"role"`
	Agent       string               `json:"agent,omitempty"`
	Unavailable bool                 `json:"unavailable"`
	Since       time.Time            `json:"since,omitzero"`
	Reason      UnavailableReason    `json:"reason,omitempty"`
	Because     []UnavailableBecause `json:"because,omitempty"`
	Says        string               `json:"says"`
	// LastReadAt is when this was read, where it is an earlier reading's
	// (KeptSections).
	LastReadAt *time.Time `json:"last_read_at,omitempty"`
}

// RoleAvailabilityInputs is everything the decision reads. Owed and Paced are
// the epic events owed now (EpicWakeEvents) and the pacing record's copy of
// each, which says when it was first seen; both are read only while EpicMode
// is on. Refusals are the usage-limit log, Evidence what lifts a refusal, and
// Outage the provider outage standing, where one is.
type RoleAvailabilityInputs struct {
	Roles             []ManagedRole
	Endpoints         []AgentEndpoint
	Passes            []runstate.Sweep
	EpicMode          bool
	Owed              []epicwake.Event
	Paced             map[string]epicwake.Kept
	Refusals          []runstate.UsageLimitExhaustion
	Evidence          CapacityEvidence
	UnknownResetPause time.Duration
	Outage            *runstate.ProviderOutage
	Now               time.Time
}

// epicWoken is whether a role's passes start on epic events while epic mode is
// on. The program manager's stay on the clock.
func epicWoken(role domain.AgentRole) bool {
	for _, woken := range epicwake.Roles {
		if woken == role {
			return true
		}
	}
	return false
}

// RoleAvailabilityOf decides, for each role, whether it is unavailable. It
// reads only what it is handed and asks no provider anything, so it answers
// the same while every provider refuses every call.
//
// A pass completed is a recorded pass that is not Unfinished. A firing skipped
// because nothing had changed since the last completed pass is the schedule
// keeping time with nothing owed, so it counts against the clock as a pass on
// time, and is neither a completed pass nor one that failed. A pass stopped
// part-way for a restart into a new build is not a pass that failed either.
// A role is available again from the moment one of its passes completes: a
// reason whose start is before the latest completed pass's end no longer
// holds.
func RoleAvailabilityOf(in RoleAvailabilityInputs) []RoleAvailability {
	answers := make([]RoleAvailability, 0, len(in.Roles))
	for _, role := range in.Roles {
		answers = append(answers, roleAvailability(in, role))
	}
	return answers
}

func roleAvailability(in RoleAvailabilityInputs, role ManagedRole) RoleAvailability {
	var passes []runstate.Sweep
	for _, pass := range in.Passes {
		if pass.Role != role.Role {
			continue
		}
		if role.Role == domain.RoleProgramManager && pass.Agent != role.Agent {
			continue
		}
		passes = append(passes, pass)
	}
	sort.SliceStable(passes, func(i, j int) bool { return passes[i].StartedAt.Before(passes[j].StartedAt) })
	var completed, onTime time.Time
	for _, pass := range passes {
		switch {
		case pass.IsSkip():
			onTime = latest(onTime, passEnd(pass))
		case !pass.Unfinished():
			completed = latest(completed, passEnd(pass))
		}
	}
	answer := RoleAvailability{Role: role.Role, Agent: role.Agent}
	keep := func(because UnavailableBecause, holds bool) {
		if holds && !because.Since.After(in.Now) && because.Since.After(completed) {
			answer.Because = append(answer.Because, because)
		}
	}
	keep(overdue(in, role, passes, completed, latest(completed, onTime)))
	keep(noEndpoint(in, role))
	keep(failingPasses(passes))
	if len(answer.Because) == 0 {
		answer.Says = fmt.Sprintf("the %s is available", roleNamed(role))
		return answer
	}
	sort.SliceStable(answer.Because, func(i, j int) bool { return answer.Because[i].Since.Before(answer.Because[j].Since) })
	first := answer.Because[0]
	answer.Unavailable, answer.Since, answer.Reason = true, first.Since, first.Reason
	said := make([]string, 0, len(answer.Because))
	for _, because := range answer.Because {
		said = append(said, because.Says)
	}
	answer.Says = fmt.Sprintf("the %s has been unavailable since %s: %s", roleNamed(role), localMoment(first.Since), strings.Join(said, "; and "))
	return answer
}

// overdue is the first reason. While epic mode is on and the role's passes
// start on events, the clock starts at the oldest event owed to the role that
// was first seen after its last completed pass; a role owed nothing is not
// overdue. Otherwise it starts at the role's last pass on time, or at its
// first recorded pass where none has been, and a role with no scheduled pass
// or no pass recorded at all has no clock to be late against.
func overdue(in RoleAvailabilityInputs, role ManagedRole, passes []runstate.Sweep, completed, onTime time.Time) (UnavailableBecause, bool) {
	bound := max(2*role.Every, OverdueAtLeast)
	if in.EpicMode && epicWoken(role.Role) {
		var oldest *epicwake.Event
		var seen time.Time
		for index, event := range in.Owed {
			if event.Role != role.Role {
				continue
			}
			first := in.Now
			if kept, found := in.Paced[event.Key]; found && !kept.Seen.IsZero() {
				first = kept.Seen
			}
			if !first.After(completed) {
				continue
			}
			if oldest == nil || first.Before(seen) {
				oldest, seen = &in.Owed[index], first
			}
		}
		if oldest == nil {
			return UnavailableBecause{}, false
		}
		return UnavailableBecause{Reason: UnavailableOverdue, Since: seen.Add(bound), Says: fmt.Sprintf(
			"its pass is overdue: an event owed to it has waited since %s with no pass of it completing (%s)",
			localMoment(seen), singleLine(oldest.Says, maxRefusalBytes))}, true
	}
	if role.Every <= 0 || len(passes) == 0 {
		return UnavailableBecause{}, false
	}
	from := onTime
	if from.IsZero() {
		from = passes[0].StartedAt
	}
	since := from.Add(bound)
	if in.Now.Before(since) {
		return UnavailableBecause{}, false
	}
	return UnavailableBecause{Reason: UnavailableOverdue, Since: since, Says: fmt.Sprintf(
		"its pass is overdue: it is due every %s, and none has completed since %s", role.Every, localMoment(from))}, true
}

// noEndpoint is the second reason, read through the same reading of the
// usage-limit log that says the provider is holding every role at once, here
// for this role's agent alone: its model and the alternate it fails over to.
// A refusal with a reset time is a usage limit, and one with none an exhausted
// endpoint. A login the provider says has lapsed holds the role where every
// provider its agent may be served by is the one refusing it.
func noEndpoint(in RoleAvailabilityInputs, role ManagedRole) (UnavailableBecause, bool) {
	var endpoint *AgentEndpoint
	for index := range in.Endpoints {
		if in.Endpoints[index].Name == role.Agent && role.Agent != "" {
			endpoint = &in.Endpoints[index]
		}
	}
	if endpoint == nil {
		return UnavailableBecause{}, false
	}
	if outage := in.Outage; outage != nil && outage.Cause == domain.ProviderUnauthenticated {
		// An alternate on another provider is still there to serve the role,
		// unless the outage names no provider and so may be every one.
		otherProvider := strings.TrimSpace(endpoint.Alternate) != "" && endpoint.AlternateProvider != "" && endpoint.AlternateProvider != endpoint.Provider
		if outage.Provider == "" || (outage.Provider == endpoint.Provider && !otherProvider) {
			return UnavailableBecause{Reason: UnavailableNoEndpoint, Since: outage.Since, Says: fmt.Sprintf(
				"no provider endpoint its conversation may use can be used, because the login to %s has lapsed", providerNamed(outage.Provider))}, true
		}
	}
	hold := ReadCapacityHold([]AgentEndpoint{*endpoint}, nil, in.Refusals, in.Now, in.UnknownResetPause, in.Evidence)
	if !hold.Holding {
		return UnavailableBecause{}, false
	}
	says := "no provider endpoint its conversation may use can be used, because the provider named no time its refusal lifts (an exhausted endpoint)"
	if !hold.ResetsAt.IsZero() {
		says = fmt.Sprintf("no provider endpoint its conversation may use can be used, because of the provider's usage limit, which lifts at %s", localMoment(hold.ResetsAt))
	}
	return UnavailableBecause{Reason: UnavailableNoEndpoint, Since: hold.Since, Says: says}, true
}

// failingPasses is the third reason: the role's last three passes, leaving out
// skipped firings and passes stopped for a restart, each ended without
// completing. It holds from the end of the third.
func failingPasses(passes []runstate.Sweep) (UnavailableBecause, bool) {
	var counted []runstate.Sweep
	for _, pass := range passes {
		if !pass.IsSkip() && !pass.StoppedForRestart {
			counted = append(counted, pass)
		}
	}
	if len(counted) < FailedPassesInARow {
		return UnavailableBecause{}, false
	}
	last := counted[len(counted)-FailedPassesInARow:]
	for _, pass := range last {
		if !pass.Unfinished() {
			return UnavailableBecause{}, false
		}
	}
	return UnavailableBecause{Reason: UnavailablePassesFailing, Since: passEnd(last[len(last)-1]), Says: fmt.Sprintf(
		"its last %d passes each ended without completing, the first at %s", FailedPassesInARow, localMoment(last[0].StartedAt))}, true
}

func passEnd(pass runstate.Sweep) time.Time {
	if pass.EndedAt.IsZero() {
		return pass.StartedAt
	}
	return pass.EndedAt
}

func latest(first, second time.Time) time.Time {
	if second.After(first) {
		return second
	}
	return first
}

func roleNamed(role ManagedRole) string {
	if role.Role == domain.RoleProgramManager && role.Agent != "" {
		return fmt.Sprintf("%s (%s)", role.Role.Title(), role.Agent)
	}
	return role.Role.Title()
}

func providerNamed(provider domain.Backend) string {
	if provider == "" {
		return "the provider"
	}
	return string(provider)
}

// ReadRoleAvailability reads the records the decision needs and decides it.
// The epic scope is the one the standing already read. A record that cannot
// be read is said as the problem, and the roles are still decided from the
// rest; a reading with no roles configured says nothing.
func ReadRoleAvailability(sources Sources, scope EpicScope, now time.Time) ([]RoleAvailability, string) {
	if len(sources.ManagementRoles) == 0 {
		return nil, ""
	}
	in := RoleAvailabilityInputs{Roles: sources.ManagementRoles, Endpoints: sources.Agents, EpicMode: scope.On,
		Owed: scope.Events, Paced: scope.Paced, UnknownResetPause: sources.UnknownResetPause, Now: now}
	var problem string
	if sources.Passes == nil {
		problem = "the recurring passes are not wired to this reading, so whether a role's passes are overdue or failing is not known"
	} else if passes, _, err := sources.Passes.List(); err != nil {
		problem = fmt.Sprintf("the recurring passes could not be read whole: %v", err)
		in.Passes = passes
	} else {
		in.Passes = passes
	}
	if sources.UsageLimits != nil {
		refusals, err := sources.UsageLimits.List()
		if err != nil {
			problem = joinProblems(problem, fmt.Sprintf("what the provider has refused could not be read: %v", err))
		}
		in.Refusals = refusals
		evidence, evidenceProblem := CapacityEvidenceOf(sources)
		in.Evidence = evidence
		problem = joinProblems(problem, evidenceProblem)
	}
	if sources.ProviderOutages != nil {
		outage, standing, err := sources.ProviderOutages.Standing()
		if err != nil {
			problem = joinProblems(problem, fmt.Sprintf("whether a provider login has lapsed could not be read: %v", err))
		} else if standing {
			in.Outage = &outage
		}
	}
	return RoleAvailabilityOf(in), problem
}

// UnavailableRoles is the roles of a reading that are unavailable.
func UnavailableRoles(roles []RoleAvailability) []RoleAvailability {
	var unavailable []RoleAvailability
	for _, role := range roles {
		if role.Unavailable {
			unavailable = append(unavailable, role)
		}
	}
	return unavailable
}

// RenderRoleAvailability is the block `yoyo status` prints under the four
// lines: each management role that is unavailable, and nothing where none is
// and every record was read.
func (s Standing) RenderRoleAvailability() string {
	unavailable := UnavailableRoles(s.RoleAvailability)
	if len(unavailable) == 0 && s.RoleAvailabilityProblem == "" {
		return ""
	}
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "Management roles unavailable (%d):\n", len(unavailable))
	for _, role := range unavailable {
		fmt.Fprintf(&rendered, "  %s\n", role.Says)
	}
	if s.RoleAvailabilityProblem != "" {
		rendered.WriteString(partialRead + s.RoleAvailabilityProblem + "\n")
	}
	return rendered.String()
}
