package runstate

// What a run's routing record says, for a person: which endpoint pair the run
// was pinned to, what the configuration says now, which endpoint each
// invocation attempt asked for and which one served it, every switch and wait,
// and what each attempt cost.
//
// It is derived from the run's own record and its own event log and from
// nothing else, so a run recorded before routing existed says its routing is
// unknown rather than borrowing today's configuration. The configuration as it
// stands now is read only by the caller, is shown beside the pinned pair under
// its own name, and never fills in a fact the record does not hold.
//
// The cost of each attempt is read off the event log by the same walk that
// prices the whole run (scanEventSpend): each terminal is priced against its
// session's running total in the order the log holds them, and a second
// terminal to one invocation adds to that invocation. So the attempts' costs,
// with what no attempt names, add up to exactly the run's price, and a usage
// report recorded twice, or late, is still counted once.

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/cost/costevent"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// RoutingView is a run's routing as every surface shows it. Says is the same
// facts in the words `yoyo status <item>` prints and the dashboard's item card
// shows, so the two cannot word them differently.
type RoutingView struct {
	// Recorded is false for a run whose record carries no routing at all, and
	// Unknown then says so: which slot and which endpoints served it are not
	// known, and nothing here supplies them.
	Recorded bool   `json:"recorded"`
	Unknown  string `json:"unknown,omitempty"`
	// Slot is the developer slot the run holds, and zero where none is
	// recorded. SlotMoved is its last move, as SlotMoveSays words it.
	Slot      int    `json:"slot,omitempty"`
	SlotMoved string `json:"slot_moved,omitempty"`
	// Migrated is a run whose routing was established after it began, so its
	// earlier history is unknown rather than empty.
	Migrated   bool            `json:"migrated,omitempty"`
	Developer  *PinnedRouting  `json:"developer,omitempty"`
	Reviewer   *PinnedRouting  `json:"reviewer,omitempty"`
	Operations []OperationView `json:"operations,omitempty"`
	// Unattributed is what the run's log records being spent by invocations no
	// attempt names, such as every invocation of a run recorded before routing.
	// It is absent where there were none.
	Unattributed *UsageView `json:"unattributed,omitempty"`
	// UsageProblem is why the event log could not be read for what each attempt
	// cost; every attempt's usage is then unknown.
	UsageProblem string   `json:"usage_problem,omitempty"`
	Says         []string `json:"says"`
}

// EndpointView is one endpoint in the words a person reads it: the provider,
// the model, the account alias, and the effort asked for. The account alias is
// the configured name of an account, never a credential or the provider's own
// account identifier.
type EndpointView struct {
	Provider     domain.Backend `json:"provider"`
	Model        string         `json:"model"`
	ModelVersion string         `json:"model_version,omitempty"`
	AccountAlias string         `json:"account_alias"`
	Effort       string         `json:"effort,omitempty"`
}

func endpointView(e RoutedEndpoint) EndpointView {
	return EndpointView{Provider: e.Provider, Model: e.Model, ModelVersion: e.ModelVersion, AccountAlias: e.AccountAlias, Effort: e.Effort}
}

// Says names the endpoint in a sentence.
func (e EndpointView) Says() string {
	says := fmt.Sprintf("%s model %s", e.Provider, e.Model)
	if e.Effort != "" {
		says += " at " + e.Effort + " effort"
	}
	return says + " on account " + e.AccountAlias
}

// PinnedRouting is the pair one role of the run was pinned to, and beside it,
// under its own name, the pair the configuration gives that role now.
type PinnedRouting struct {
	Role            domain.AgentRole `json:"role"`
	Primary         EndpointView     `json:"primary"`
	Alternate       *EndpointView    `json:"alternate,omitempty"`
	FallbackEnabled bool             `json:"fallback_enabled"`
	Explicit        bool             `json:"explicit"`
	ConfigRevision  string           `json:"config_revision,omitempty"`
	RecordedAt      time.Time        `json:"recorded_at"`
	// Configured is the pair the configuration gives this role now, set only
	// where the caller read the configuration. It is the published setting and
	// not evidence that any invocation used it.
	Configured *ConfiguredRouting `json:"configured,omitempty"`
}

// ConfiguredRouting is the pair the configuration gives a role now, and
// whether it is the pair the run was pinned to. Problem is why it could not be
// resolved, with nothing else set.
type ConfiguredRouting struct {
	Primary         EndpointView  `json:"primary"`
	Alternate       *EndpointView `json:"alternate,omitempty"`
	FallbackEnabled bool          `json:"fallback_enabled"`
	ConfigRevision  string        `json:"config_revision,omitempty"`
	SameAsPinned    bool          `json:"same_as_pinned"`
	Problem         string        `json:"problem,omitempty"`
}

// ConfiguredPair resolves the pair the configuration gives a role of a run
// now: the developer's for the slot and labels given, or the reviewer's. A
// caller that reads no configuration passes none, and the view then says
// nothing about it.
type ConfiguredPair func(role domain.AgentRole, slot int, labels []string) (RoutingSnapshot, error)

// OperationView is one logical operation: a piece of development, a repair,
// or a review judgment.
type OperationView struct {
	ID       string           `json:"id"`
	Kind     OperationKind    `json:"kind"`
	Role     domain.AgentRole `json:"role"`
	Selected EndpointChoice   `json:"selected"`
	// HistoryUnknown is an operation established for work already under way,
	// whose earlier attempts and spend are not known.
	HistoryUnknown bool        `json:"history_unknown,omitempty"`
	Switch         *SwitchView `json:"switch,omitempty"`
	// Waiting is what the operation waits on now, and Reconciling a launch the
	// harness is still settling; each is empty where there is none.
	Waiting     string        `json:"waiting,omitempty"`
	Reconciling string        `json:"reconciling,omitempty"`
	Completed   string        `json:"completed,omitempty"`
	Attempts    []AttemptView `json:"attempts"`
	Usage       UsageView     `json:"usage"`
}

// SwitchView is the operation's one switch to its alternate. PrimarySkipped is
// a primary known to be limited before anything was launched on it, so no
// primary attempt was made and none cost anything.
type SwitchView struct {
	From           EndpointChoice     `json:"from"`
	To             EndpointChoice     `json:"to"`
	Trigger        SwitchTrigger      `json:"trigger"`
	PrimarySkipped bool               `json:"primary_skipped"`
	SourceAttempt  string             `json:"source_attempt,omitempty"`
	Evidence       string             `json:"evidence,omitempty"`
	Progress       TransitionProgress `json:"progress"`
}

// AttemptView is one invocation attempt: the endpoint it asked for, the one
// that served it as far as the record and the provider say, and its usage.
type AttemptView struct {
	ID          string         `json:"id"`
	Predecessor string         `json:"predecessor,omitempty"`
	Choice      EndpointChoice `json:"choice"`
	Requested   EndpointView   `json:"requested"`
	// Served is the provider and account the attempt was launched on, and
	// ServedModels the models the provider reported serving it. ModelUnknown is
	// a provider that reported none, and ModelDiffers one whose report does not
	// name the model as it was asked for, such as an alias the provider
	// reported under its full name: both are shown, and neither is corrected.
	Served       *EndpointView `json:"served,omitempty"`
	ServedModels []string      `json:"served_models,omitempty"`
	ModelUnknown bool          `json:"model_unknown,omitempty"`
	ModelDiffers bool          `json:"model_differs,omitempty"`
	State        AttemptState  `json:"state"`
	Mode         SessionMode   `json:"mode,omitempty"`
	LaunchedAt   *time.Time    `json:"launched_at,omitempty"`
	EndedAt      *time.Time    `json:"ended_at,omitempty"`
	Ending       string        `json:"ending,omitempty"`
	Usage        UsageView     `json:"usage"`
}

// UsageView is what some invocations cost, by the provider's report. Unknown
// is why it is not known at all, and the figures are then not a total of
// anything; CostText otherwise says the cost with what is missing from it.
type UsageView struct {
	Calls    int        `json:"calls"`
	CostUSD  float64    `json:"cost_usd"`
	Tokens   TokenUsage `json:"tokens"`
	CostText string     `json:"cost_text"`
	Unknown  string     `json:"unknown,omitempty"`
}

func (u *UsageView) add(cost float64, tokens TokenUsage) {
	u.Calls++
	u.CostUSD += cost
	u.Tokens.Merge(tokens)
}

func (u *UsageView) merge(other UsageView) {
	u.Calls += other.Calls
	u.CostUSD += other.CostUSD
	u.Tokens.Merge(other.Tokens)
	if other.Unknown != "" && u.Unknown == "" {
		u.Unknown = "the usage of at least one attempt is unknown, so this is at least what was spent"
	}
}

func (u *UsageView) settle() {
	switch {
	case u.Calls == 0 && u.Unknown != "":
		u.CostText = "unknown: " + u.Unknown
	case u.Unknown != "":
		u.CostText = "at least " + u.Tokens.CostText(u.CostUSD) + " (" + u.Unknown + ")"
	default:
		u.CostText = u.Tokens.CostText(u.CostUSD)
	}
}

// usageRange is the stretch of the run's event log one usage reference names.
type usageRange struct {
	first, last uint64
}

// parseUsageRange reads a usage reference the run's own attempts write,
// "events/<run>/<first>-<last>", and reports false for any other.
func parseUsageRange(runID, reference string) (usageRange, bool) {
	rest, ok := strings.CutPrefix(reference, "events/"+runID+"/")
	if !ok {
		return usageRange{}, false
	}
	from, to, ok := strings.Cut(rest, "-")
	if !ok {
		return usageRange{}, false
	}
	first, err := strconv.ParseUint(from, 10, 64)
	if err != nil {
		return usageRange{}, false
	}
	last, err := strconv.ParseUint(to, 10, 64)
	if err != nil || last < first {
		return usageRange{}, false
	}
	return usageRange{first: first, last: last}, true
}

// attemptSpend is what the log recorded for each attempt, keyed by attempt
// id, and for invocations no attempt names.
type attemptSpend struct {
	attempts     map[string]*UsageView
	models       map[string][]string
	unattributed UsageView
}

type rangeOwner struct {
	attempt string
	span    usageRange
}

// scanAttemptSpend walks the run's event log once, pricing each terminal by
// the rule scanEventSpend prices it, and puts it on the first attempt whose
// usage range holds its sequence. A second terminal to an invocation goes with
// its own range where one holds it and otherwise with the terminal before it.
func scanAttemptSpend(path string, owners []rangeOwner) (attemptSpend, error) {
	spent := attemptSpend{attempts: map[string]*UsageView{}, models: map[string][]string{}}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return spent, errors.New("the event log is no longer recorded, so what each attempt cost cannot be read")
	}
	if err != nil {
		return spent, fmt.Errorf("open the event log: %w", err)
	}
	defer file.Close()
	var (
		costs    SessionCosts
		evidence costevent.Reader
		session  string
		previous string
		seen     bool
	)
	owner := func(sequence uint64) (string, bool) {
		for _, candidate := range owners {
			if sequence >= candidate.span.first && sequence <= candidate.span.last {
				return candidate.attempt, true
			}
		}
		return "", false
	}
	bucket := func(attempt string) *UsageView {
		if attempt == "" {
			return &spent.unattributed
		}
		if spent.attempts[attempt] == nil {
			spent.attempts[attempt] = &UsageView{}
		}
		return spent.attempts[attempt]
	}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), maxEncodedEventBytes)
	for scanner.Scan() {
		event, ok := evidence.Read(scanner.Bytes())
		if !ok {
			continue
		}
		if event.DuplicateTerminal() {
			cost := costs.Own(event.Session(session), event.Payload.TotalCostUSD)
			attempt, found := owner(event.Sequence)
			if !found && seen {
				attempt = previous
			}
			bucket(attempt).CostUSD += cost
			continue
		}
		if !event.Terminal() {
			continue
		}
		session = event.Payload.SessionID
		cost := costs.Own(session, event.Payload.TotalCostUSD)
		attempt, _ := owner(event.Sequence)
		previous, seen = attempt, true
		bucket(attempt).add(cost, eventTokens(event))
		if attempt != "" {
			for _, model := range event.ReportedModels() {
				if !containsString(spent.models[attempt], model) {
					spent.models[attempt] = append(spent.models[attempt], model)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return spent, fmt.Errorf("read the event log: %w", err)
	}
	if missing := evidence.Missing(); missing != "" {
		for _, usage := range spent.attempts {
			usage.Unknown = missing
		}
		spent.unattributed.Unknown = missing
	}
	return spent, nil
}

// RoutingOf derives the view of one run's routing. configured, where given,
// is asked for the pair each pinned role is configured with now.
func (s *Store) RoutingOf(state State, configured ConfiguredPair) RoutingView {
	if state.Routing == nil {
		view := RoutingView{Unknown: "this run recorded no routing, so which developer slot and which endpoints served it are not known"}
		view.Says = []string{"routing: " + view.Unknown}
		return view
	}
	routing := state.Routing
	view := RoutingView{Recorded: true, SlotMoved: state.SlotMoveSays()}
	if routing.Slot != nil {
		view.Slot = routing.Slot.Number
		view.Migrated = routing.Slot.Origin == RoutingMigrated
	}
	pin := func(snapshot *RoutingSnapshot) *PinnedRouting {
		if snapshot == nil {
			return nil
		}
		if snapshot.Origin == RoutingMigrated {
			view.Migrated = true
		}
		pinned := &PinnedRouting{
			Role: snapshot.Role, Primary: endpointView(snapshot.Primary), FallbackEnabled: snapshot.FallbackEnabled,
			Explicit: snapshot.Explicit, ConfigRevision: snapshot.ConfigRevision, RecordedAt: snapshot.RecordedAt,
		}
		if snapshot.Alternate != nil {
			alternate := endpointView(*snapshot.Alternate)
			pinned.Alternate = &alternate
		}
		if configured != nil {
			now, err := configured(snapshot.Role, snapshot.Slot, state.WorkItemLabels)
			if err != nil {
				pinned.Configured = &ConfiguredRouting{Problem: err.Error()}
			} else {
				pinned.Configured = &ConfiguredRouting{
					Primary: endpointView(now.Primary), FallbackEnabled: now.FallbackEnabled,
					ConfigRevision: now.ConfigRevision, SameAsPinned: now.contentDigest() == snapshot.contentDigest(),
				}
				if now.Alternate != nil {
					alternate := endpointView(*now.Alternate)
					pinned.Configured.Alternate = &alternate
				}
			}
		}
		return pinned
	}
	view.Developer = pin(routing.Developer)
	view.Reviewer = pin(routing.Reviewer)

	var owners []rangeOwner
	for _, operation := range routing.Operations {
		for _, attempt := range operation.Attempts {
			for _, reference := range attempt.Usage {
				if span, ok := parseUsageRange(state.RunID, reference); ok {
					owners = append(owners, rangeOwner{attempt: attempt.ID, span: span})
				}
			}
		}
	}
	spent := attemptSpend{attempts: map[string]*UsageView{}, models: map[string][]string{}}
	if path, err := s.eventPath(state.RunID); err != nil {
		view.UsageProblem = err.Error()
	} else if spent, err = scanAttemptSpend(path, owners); err != nil {
		view.UsageProblem = err.Error()
	}
	for _, operation := range routing.Operations {
		view.Operations = append(view.Operations, operationView(operation, spent, view.UsageProblem))
	}
	if spent.unattributed.Calls > 0 || spent.unattributed.CostUSD != 0 {
		unattributed := spent.unattributed
		unattributed.settle()
		view.Unattributed = &unattributed
	}
	view.Says = view.says()
	return view
}

func operationView(operation RoutedOperation, spent attemptSpend, usageProblem string) OperationView {
	view := OperationView{
		ID: operation.ID, Kind: operation.Kind, Role: operation.Role, Selected: operation.Selected,
		HistoryUnknown: operation.HistoryUnknown, Attempts: []AttemptView{},
	}
	if operation.HistoryUnknown {
		view.Usage.Unknown = "this operation was under way before its routing was recorded, so what it spent before then is not known"
	}
	if sw := operation.Switch; sw != nil {
		view.Switch = &SwitchView{
			From: sw.From, To: sw.To, Trigger: sw.Trigger, PrimarySkipped: sw.SourceAttempt == "",
			SourceAttempt: sw.SourceAttempt, Evidence: oneLine(sw.Evidence, 200), Progress: sw.Progress,
		}
	}
	if wait := operation.Waiting; wait != nil {
		view.Waiting = fmt.Sprintf("waiting on the %s endpoint since %s: %s", wait.Endpoint, localMoment(wait.Since), oneLine(wait.Reason, 200))
		if wait.ResetAt != nil {
			view.Waiting += "; the provider named its reset as " + localMoment(*wait.ResetAt)
		} else if wait.NextCheck != nil {
			view.Waiting += "; no reset is known, and it is checked again at " + localMoment(*wait.NextCheck)
		}
	}
	if reconciling := operation.Reconciling; reconciling != nil {
		view.Reconciling = fmt.Sprintf("settling a launch since %s: %s", localMoment(reconciling.Since), oneLine(reconciling.Reason, 200))
	}
	if done := operation.Completed; done != nil {
		view.Completed = fmt.Sprintf("%s at %s", done.Outcome, localMoment(done.At))
	}
	for _, attempt := range operation.Attempts {
		shown := AttemptView{
			ID: attempt.ID, Predecessor: attempt.Predecessor, Choice: attempt.Choice,
			Requested: endpointView(attempt.Endpoint), State: attempt.State, Mode: attempt.Mode, LaunchedAt: attempt.LaunchedAt,
		}
		if attempt.Ended != nil {
			at := attempt.Ended.At
			shown.EndedAt = &at
			shown.Ending = attempt.Ended.Classification
		}
		launched := attempt.LaunchedAt != nil
		if launched {
			served := endpointView(attempt.Endpoint)
			served.Model, served.ModelVersion = "", ""
			shown.Served = &served
			shown.ServedModels = spent.models[attempt.ID]
			shown.ModelUnknown = len(shown.ServedModels) == 0
			shown.ModelDiffers = !shown.ModelUnknown && !containsString(shown.ServedModels, attempt.Endpoint.Model)
		}
		switch {
		case !launched:
			// Never launched, so nothing was spent on it.
		case usageProblem != "":
			shown.Usage.Unknown = usageProblem
		case len(attempt.Usage) == 0:
			shown.Usage.Unknown = "the attempt recorded no usage report"
		case spent.attempts[attempt.ID] == nil:
			shown.Usage.Unknown = "the events its usage report names hold no invocation's cost"
		default:
			shown.Usage = *spent.attempts[attempt.ID]
		}
		shown.Usage.settle()
		view.Usage.merge(shown.Usage)
		view.Attempts = append(view.Attempts, shown)
	}
	view.Usage.settle()
	return view
}

// says is the view in lines a person reads, the same on every surface.
func (v RoutingView) says() []string {
	var lines []string
	head := "routing:"
	if v.Slot > 0 {
		head += fmt.Sprintf(" developer slot %d", v.Slot)
	} else {
		head += " no developer slot recorded"
	}
	if v.Migrated {
		head += "; routing recorded after the run began, so what came before is unknown"
	}
	lines = append(lines, head)
	if v.SlotMoved != "" {
		lines = append(lines, "  "+v.SlotMoved)
	}
	for _, pinned := range []*PinnedRouting{v.Developer, v.Reviewer} {
		if pinned == nil {
			continue
		}
		line := fmt.Sprintf("  %s pinned to %s", pinned.Role, pinned.Primary.Says())
		if pinned.Alternate != nil {
			line += ", alternate " + pinned.Alternate.Says()
			if !pinned.FallbackEnabled {
				line += " (fallback off)"
			}
		}
		if pinned.ConfigRevision != "" {
			line += ", from configuration " + pinned.ConfigRevision
		}
		lines = append(lines, line)
		if c := pinned.Configured; c != nil {
			switch {
			case c.Problem != "":
				lines = append(lines, "    configured now: could not be resolved: "+oneLine(c.Problem, 200))
			case c.SameAsPinned:
				lines = append(lines, "    configured now: the same pair (a published setting, not evidence of use)")
			default:
				now := "    configured now, for new runs only: " + c.Primary.Says()
				if c.Alternate != nil {
					now += ", alternate " + c.Alternate.Says()
				}
				lines = append(lines, now)
			}
		}
	}
	for _, operation := range v.Operations {
		line := fmt.Sprintf("  %s %s on its %s", operation.Kind, operation.ID, operation.Selected)
		if operation.Completed != "" {
			line += ", " + operation.Completed
		}
		lines = append(lines, line+", "+operation.Usage.CostText)
		if sw := operation.Switch; sw != nil {
			switched := fmt.Sprintf("    switched from its %s to its %s", sw.From, sw.To)
			if sw.PrimarySkipped {
				switched = fmt.Sprintf("    the %s was skipped before any invocation, because it was known to be usage-limited; its %s served instead", sw.From, sw.To)
			} else {
				switched += " after attempt " + sw.SourceAttempt + " reached a usage limit"
			}
			if sw.Evidence != "" {
				switched += ": " + sw.Evidence
			}
			lines = append(lines, switched)
		}
		if operation.Waiting != "" {
			lines = append(lines, "    "+operation.Waiting)
		}
		if operation.Reconciling != "" {
			lines = append(lines, "    "+operation.Reconciling)
		}
		for _, attempt := range operation.Attempts {
			line := fmt.Sprintf("    attempt %s on the %s: asked for %s", attempt.ID, attempt.Choice, attempt.Requested.Says())
			switch {
			case attempt.Served == nil:
				line += "; never launched"
			case attempt.ModelUnknown:
				line += "; served on " + string(attempt.Served.Provider) + ", the provider named no model"
			case attempt.ModelDiffers:
				line += "; served on " + string(attempt.Served.Provider) + ", the provider reporting model " + strings.Join(attempt.ServedModels, " and ") + " where " + attempt.Requested.Model + " was asked for"
			default:
				line += "; served on " + string(attempt.Served.Provider) + " by model " + strings.Join(attempt.ServedModels, " and ")
			}
			if attempt.Ending != "" {
				line += "; ended " + attempt.Ending
			}
			if attempt.Served != nil {
				line += "; " + attempt.Usage.CostText
			}
			lines = append(lines, line)
		}
	}
	if v.Unattributed != nil {
		lines = append(lines, "  invocations no attempt names: "+v.Unattributed.CostText)
	}
	if v.UsageProblem != "" {
		lines = append(lines, "  what each attempt cost is unknown: "+v.UsageProblem)
	}
	return lines
}

// localMoment is a moment as a person reads one, in this machine's zone with
// the zone named.
func localMoment(moment time.Time) string {
	return moment.Local().Format("2006-01-02 15:04 MST")
}

// oneLine folds text onto one line and bounds it.
func oneLine(text string, limit int) string {
	folded := strings.Join(strings.Fields(text), " ")
	if len(folded) > limit {
		folded = folded[:limit] + "…"
	}
	return folded
}
