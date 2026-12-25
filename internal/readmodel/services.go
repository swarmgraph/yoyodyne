package readmodel

// The parts of the product, as the supervisor last saw them.
//
// The supervisor starts every enabled part and keeps it running, and a part
// that keeps failing is left down and reported as degraded — through the
// standing surfaces, the design says, rather than through a restart loop. This
// is where that reaches them: the supervisor's own record, read beside its
// lease, carried whole for the surfaces that read the model, and said on the
// attention line for each child the supervisor has given up on, because a
// part of the product that is down and is not coming back is waiting on a
// person whatever else the machine is doing.

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/supervise"
)

// Supervision is the product's supervisor as the read model asks about it:
// whether one is running, and what it last recorded about the children. It is
// satisfied by *runstate.SupervisionStore.
type Supervision interface {
	Running() (bool, error)
	Load() (runstate.Supervision, bool, error)
}

// AtLogin is what starts the product's supervisor when the operator logs in:
// on macOS, the launch agent `yoyo setup` installs. It answers whether one is
// installed for this checkout, whether the owner turned it off, and its label.
// It is satisfied in internal/cli, over internal/launchd.
type AtLogin interface {
	StartsAtLogin() (LoginStart, error)
}

// LoginStart is whether the supervisor starts when the operator logs in.
type LoginStart struct {
	Starts bool   `json:"starts"`
	Label  string `json:"label,omitempty"`
	// TurnedOff is the owner having turned the agent off on this machine with
	// `launchctl disable`, which launchd keeps across restarts. Nothing starts
	// the supervisor then either, and that is the owner's choice rather than a
	// setup left undone.
	TurnedOff bool `json:"turned_off,omitempty"`
	// Problem is why the answer could not be read; Starts and TurnedOff say
	// nothing where it is set.
	Problem string `json:"problem,omitempty"`
}

// LoginState is the answer in one word, for a reader that compares rather
// than reads: "starts", "turned off", "nothing starts", or "not read".
func (l LoginStart) LoginState() string {
	switch {
	case l.Problem != "":
		return LoginNotRead
	case l.Starts:
		return LoginStarts
	case l.TurnedOff:
		return LoginTurnedOff
	default:
		return LoginNothingStarts
	}
}

// The four answers LoginState gives.
const (
	LoginStarts        = "starts"
	LoginTurnedOff     = "turned off"
	LoginNothingStarts = "nothing starts"
	LoginNotRead       = "not read"
)

// Says is the answer in the words the `at login:` line prints, which the
// health observation hands the roles as well.
func (l LoginStart) Says() string {
	switch l.LoginState() {
	case LoginNotRead:
		return "whether anything starts the supervisor when you log in could not be read: " + l.Problem
	case LoginStarts:
		return fmt.Sprintf("the launch agent %s starts the supervisor when you log in, so a restart of the machine brings the product back by itself", l.Label)
	case LoginTurnedOff:
		return fmt.Sprintf("the launch agent %s is turned off on this machine (launchctl disable), so nothing starts the supervisor when you log in and after a restart the product stays down until `yoyo start`; `launchctl enable gui/$(id -u)/%s` and then `yoyo setup --launch-agent` turn it back on", l.Label, l.Label)
	default:
		return "nothing starts the supervisor when you log in, so after a restart of the machine the product stays down until `yoyo start`; `yoyo setup --launch-agent` installs the launch agent that starts it"
	}
}

// ConfigReaders is what the running parts of the product recorded about the
// configuration keys their builds read, compared against the file each reads,
// and which of the parts that recorded themselves are running. It is satisfied
// by *runstate.ConfigReaderStore.
type ConfigReaders interface {
	Mismatches() ([]runstate.ConfigMismatch, error)
	Running() ([]runstate.ConfigReader, error)
}

// SettingsDrifts is the running parts whose settings held from their start the
// configuration has since changed. It is satisfied by *runstate.ConfigReaderStore,
// and asked of the ConfigReaders source where that source answers it.
type SettingsDrifts interface {
	SettingsDrift() ([]runstate.SettingsDrift, error)
}

// ServiceSettings is a running part whose settings changed under it, and what
// becomes of it.
type ServiceSettings struct {
	runstate.SettingsDrift
	// Why is where restarting it on the new value stands, or why the supervisor
	// is not the one to.
	Why string `json:"why"`
	// Supervised is whether the copy is the one the supervisor started.
	Supervised bool `json:"supervised"`
	// onChildLine is a change the supervisor's own line for the part already
	// says, which the services section does not say twice.
	onChildLine bool
}

// Says is the part, the settings, and Why, in one line.
func (s ServiceSettings) Says() string {
	return s.SettingsDrift.Says() + "; " + s.Why
}

// Dashboards is the dashboard's own records, asked which running dashboards
// the supervisor started. It is satisfied by *runstate.DashboardStore.
type Dashboards interface {
	StartedBySupervisor() ([]runstate.DashboardInstance, error)
}

// readConfigMismatches is every running part that cannot read something in
// its configuration, and what could not be read of the records whole.
func readConfigMismatches(sources Sources) ([]runstate.ConfigMismatch, string) {
	if sources.ConfigReaders == nil {
		return nil, ""
	}
	mismatches, err := sources.ConfigReaders.Mismatches()
	if err != nil {
		return mismatches, fmt.Sprintf("whether every running part of the product can read the configuration could not be read whole: %v", err)
	}
	return mismatches, ""
}

// Services is the product's parts and its supervisor, as one reading.
type Services struct {
	// SupervisorRunning is the lease's answer, now, rather than anything the
	// record says about itself.
	SupervisorRunning bool `json:"supervisor_running"`
	// Recorded reports whether a supervisor has ever written the record; the
	// record below is meaningful only where it has.
	Recorded bool `json:"recorded"`
	// Record is what the supervisor last knew, in the supervisor's own type so
	// every surface reads one vocabulary of child states.
	Record       runstate.Supervision `json:"record"`
	Availability *WatchAvailability   `json:"availability,omitempty"`
	// Settings is each running part holding a setting from its start that the
	// configuration has since changed, and what becomes of it.
	Settings []ServiceSettings `json:"settings,omitempty"`
	// Copies is how many copies of each part the supervisor hosts are running,
	// and of the supervisor, each with its build; it is absent where nothing
	// recorded which copies run.
	Copies []ServiceCopies `json:"copies,omitempty"`
	// AtLogin is whether the supervisor starts when the operator logs in, and
	// is absent where that could not be asked.
	AtLogin *LoginStart `json:"at_login,omitempty"`
}

// readServices reads the supervisor's lease and record. A reading with no
// supervision wired says nothing rather than reporting every part off, for
// the reason every other optional source here does.
func readServices(sources Sources) (*Services, string) {
	if sources.Supervision == nil {
		return nil, ""
	}
	services := &Services{}
	var problem string
	running, err := sources.Supervision.Running()
	if err != nil {
		problem = joinProblems(problem, fmt.Sprintf("whether the product's supervisor is running could not be read: %v", err))
	}
	services.SupervisorRunning = running
	recorded, found, err := sources.Supervision.Load()
	if err != nil {
		problem = joinProblems(problem, fmt.Sprintf("the supervisor's record of the product's parts could not be read: %v", err))
		return services, problem
	}
	services.Recorded = found
	services.Record = recorded
	started := map[int]bool{}
	if sources.ConfigReaders != nil && sources.Dashboards != nil {
		instances, err := sources.Dashboards.StartedBySupervisor()
		if err != nil {
			problem = joinProblems(problem, fmt.Sprintf("which running dashboards the supervisor started could not be read whole: %v", err))
		}
		for _, instance := range instances {
			started[instance.PID] = true
		}
	}
	if found && sources.ConfigReaders != nil {
		readers, err := sources.ConfigReaders.Running()
		if err != nil {
			problem = joinProblems(problem, fmt.Sprintf("which copies of the product's parts are running could not be read whole: %v", err))
		}
		services.Copies = readServiceCopies(recorded, readers, started)
	}
	if drifts, ok := sources.ConfigReaders.(SettingsDrifts); ok {
		changed, err := drifts.SettingsDrift()
		if err != nil {
			problem = joinProblems(problem, fmt.Sprintf("whether a setting a running part holds from its start has changed could not be read whole: %v", err))
		}
		for _, drift := range changed {
			supervised := supervise.SupervisedCopy(drift, recorded, started)
			services.Settings = append(services.Settings, ServiceSettings{
				SettingsDrift: drift,
				Supervised:    supervised,
				Why:           supervise.SettingsDriftWhy(drift, running, recorded, supervised),
				onChildLine:   running && supervised && childSays(recorded, drift),
			})
		}
	}
	if sources.AtLogin != nil {
		login, err := sources.AtLogin.StartsAtLogin()
		if err != nil {
			problem = joinProblems(problem, fmt.Sprintf("whether the supervisor starts when you log in could not be read: %v", err))
			login = LoginStart{Label: login.Label, Problem: err.Error()}
		}
		services.AtLogin = &login
	}
	if sources.Machine != nil {
		availability := ReadWatchAvailability(sources)
		services.Availability = &availability
	}
	return services, problem
}

// childSays reports whether the supervisor's record of the part's copy says
// where applying a changed setting stands.
func childSays(record runstate.Supervision, drift runstate.SettingsDrift) bool {
	for _, child := range record.Children {
		if string(child.Service) == drift.Service && child.PID == drift.PID && child.Settings != "" {
			return true
		}
	}
	return false
}

// Attention is each child the supervisor has left down, as something waiting
// on a person: the supervisor's own record of it, carried whole, from which
// the line says the reason it was left down and what brings it back.
func (s *Services) Attention() []Attention {
	if s == nil || !s.Recorded {
		return nil
	}
	degraded := s.Record.Degraded()
	attention := make([]Attention, 0, len(degraded))
	for _, child := range degraded {
		attention = append(attention, degradedServiceAttention(child))
	}
	return attention
}

// CopiesAttention is each part with more than one copy running, which is a
// factory problem as well as attention.
func (s *Services) CopiesAttention() []Attention {
	if s == nil {
		return nil
	}
	var attention []Attention
	for _, copies := range s.Copies {
		if copies.Problem() {
			attention = append(attention, serviceCopiesAttention(copies))
		}
	}
	return attention
}

// RenderServices is the product's parts under the four lines, one line each,
// in the words `yoyo start` prints them in: how each stands, which build it is
// on and since when, and where a deploy is moving it. It is not a fifth line —
// a part left down is already on the attention line — and it is empty for a
// product no supervisor has ever run for, which is a product that does not use
// one rather than one whose parts are all off.
func (s Standing) RenderServices() string {
	services := s.Services
	if services == nil || (!services.Recorded && !services.SupervisorRunning) {
		if s.ServicesProblem == "" {
			return ""
		}
		return "Services:\n" + partialRead + s.ServicesProblem + "\n"
	}
	var rendered strings.Builder
	record := services.Record
	switch {
	case services.SupervisorRunning && services.Recorded:
		fmt.Fprintf(&rendered, "Services (supervisor running as pid %d", record.PID)
	case services.SupervisorRunning:
		rendered.WriteString("Services (supervisor running, and it has not recorded the parts yet")
	default:
		fmt.Fprintf(&rendered, "Services (no supervisor is running; `yoyo start` starts one; as it last recorded them at %s", localMoment(record.ObservedAt))
	}
	if record.Deployed != "" {
		fmt.Fprintf(&rendered, "; the binary on disk is build %s", shortRevision(record.Deployed))
		if !record.DeployedAt.IsZero() {
			fmt.Fprintf(&rendered, ", written at %s", localMoment(record.DeployedAt))
		}
	}
	rendered.WriteString("):\n")
	if services.SupervisorRunning && record.Build != "" && record.Deployed != "" && record.Build != record.Deployed {
		// The supervisor moves itself last, and nothing else on this list says
		// where it stands.
		if behind, past := services.SupervisorBehind(s.ObservedAt); past {
			fmt.Fprintf(&rendered, "  supervisor: %s\n", behind)
		} else {
			fmt.Fprintf(&rendered, "  supervisor: on build %s, behind the deployed %s", shortRevision(record.Build), shortRevision(record.Deployed))
			if !record.BehindSince.IsZero() {
				fmt.Fprintf(&rendered, " since %s, to be on it by %s", localMoment(record.BehindSince), localMoment(record.BehindBy))
			}
			if record.TakeUpWait != "" {
				fmt.Fprintf(&rendered, "; it moves onto it %s", record.TakeUpWait)
			}
			rendered.WriteString("\n")
		}
	}
	if services.Recorded && !record.StartedAt.IsZero() {
		// Said so that after a restart the operator can see whether the product
		// came back by itself, and when.
		started := "started"
		if !services.SupervisorRunning {
			started = "last started"
		}
		fmt.Fprintf(&rendered, "  supervisor: %s at %s", started, localMoment(record.StartedAt))
		if record.StartedBy != "" {
			fmt.Fprintf(&rendered, "; %s", record.StartedBy)
		}
		rendered.WriteString("\n")
	}
	// An answer that could not be read is said once, on the partial-read line
	// below, rather than here as well.
	if login := services.AtLogin; login != nil && login.Problem == "" {
		rendered.WriteString("  at login: " + login.Says() + "\n")
	}
	if availability := services.Availability; availability != nil {
		if !availability.LastSleep.IsZero() {
			fmt.Fprintf(&rendered, "  last machine sleep: %s\n", localMoment(availability.LastSleep))
		}
		if !availability.LastWake.IsZero() {
			fmt.Fprintf(&rendered, "  last machine wake: %s\n", localMoment(availability.LastWake))
		}
		if availability.LastGap > 0 {
			fmt.Fprintf(&rendered, "  last interval without the harness watching: %s\n", availability.LastGap.Round(time.Second))
		} else if availability.Observed {
			rendered.WriteString("  no interval without the harness watching has been recorded\n")
		}
		if availability.Problem != "" {
			fmt.Fprintf(&rendered, "  machine history incomplete: %s\n", availability.Problem)
		}
		if availability.ObservationProblem != "" {
			fmt.Fprintf(&rendered, "  scheduler observations incomplete: %s\n", availability.ObservationProblem)
		}
	}
	if services.Recorded {
		for _, child := range record.Children {
			fmt.Fprintf(&rendered, "  %s\n", supervise.DescribeChild(child))
		}
	}
	for _, copies := range services.Copies {
		if copies.Problem() {
			fmt.Fprintf(&rendered, "  %s\n", copies.Says())
		}
	}
	for _, settings := range services.Settings {
		if !settings.onChildLine {
			fmt.Fprintf(&rendered, "  %s\n", settings.Says())
		}
	}
	if s.ServicesProblem != "" {
		rendered.WriteString(partialRead + s.ServicesProblem + "\n")
	}
	return rendered.String()
}

func shortRevision(revision string) string {
	if len(revision) > 12 {
		return revision[:12]
	}
	return revision
}

// SchedulerMove is where the scheduler's move onto the newest installed build
// stands, as the supervisor's record has it: the build the scheduler runs, the
// build the rest of the product is on, since when the supervisor has recorded
// it behind, when it must be on the newest build (supervise.MoveLimit, counted
// from that first record), and what holds it past that. It is the one
// derivation every surface reads, so a scheduler moving within its limit and
// one held past it are told apart in one place.
type SchedulerMove struct {
	Build    string
	Deployed string
	Due      time.Time
	By       time.Time
	Held     string
	// Waiting is a scheduler behind and still within its limit: moving, as it
	// should. Overdue is one past its limit.
	Waiting bool
	Overdue bool
}

// SchedulerMove reads the scheduler's move from the record, and false where
// the record says nothing about one: the scheduler is on the newest installed
// build, or was recorded by a supervisor from before the record carried it.
// A scheduler down after a restart that failed is read too, so what holds its
// move is said.
func (s *Services) SchedulerMove(now time.Time) (SchedulerMove, bool) {
	if s == nil || !s.Recorded {
		return SchedulerMove{}, false
	}
	for _, child := range s.Record.Children {
		if child.Service != config.ServiceScheduler || child.MoveDue.IsZero() {
			continue
		}
		if child.State != runstate.ChildRunning && child.State != runstate.ChildDown {
			continue
		}
		move := SchedulerMove{Build: child.Build, Deployed: s.Record.Deployed, Due: child.MoveDue, By: child.MoveBy, Held: child.MoveHeld}
		move.Waiting = !move.By.IsZero() && now.Before(move.By)
		move.Overdue = !move.Waiting
		return move, true
	}
	return SchedulerMove{}, false
}

// Says is the scheduler held past its limit, in plain words: that it is still
// on the older build, since when, when it was to be on the newest, and what
// holds it.
func (m SchedulerMove) Says() string {
	said := fmt.Sprintf("the scheduler is still on the older build %s while the rest of the product is on the newest installed build %s, behind since %s",
		shortBuild(m.Build), shortBuild(m.Deployed), localMoment(m.Due))
	if !m.By.IsZero() {
		said += ", and it was to be on the newest build by " + localMoment(m.By)
	}
	if m.Held != "" {
		return said + "; held by " + m.Held
	}
	return said + "; nothing is recorded as holding it, and the supervisor restarts it into the newest build at its next look"
}

// Waits is the scheduler still within its limit, in plain words: that a newer
// build is installed and waiting for it, the build it is still on, since when,
// and the time it is to be on the newer one. Until that time passes it has not
// missed its move, and the sentence says so, so a reader of an old build does
// not take a move under way for a fault.
func (m SchedulerMove) Waits() string {
	said := fmt.Sprintf("a newer build, %s, is installed and waiting for the scheduler, which is still on build %s, behind since %s",
		shortBuild(m.Deployed), shortBuild(m.Build), localMoment(m.Due))
	if m.By.IsZero() {
		return said
	}
	return said + "; it is to be on the newer build by " + localMoment(m.By) + ", and has not missed its move before then"
}

// SupervisorBehind is the supervisor itself on a build other than the newest
// installed one past its limit (supervise.MoveLimit), and false where it is on
// it, still within its limit, or recorded by a supervisor from before the
// record carried the limit.
func (s *Services) SupervisorBehind(now time.Time) (string, bool) {
	if s == nil || !s.Recorded {
		return "", false
	}
	record := s.Record
	if record.BehindBy.IsZero() || record.Build == "" || record.Deployed == "" || record.Build == record.Deployed || now.Before(record.BehindBy) {
		return "", false
	}
	said := fmt.Sprintf("the supervisor is still on the older build %s while the newest installed build is %s, behind since %s, and it was to be on the newest build by %s",
		shortBuild(record.Build), shortBuild(record.Deployed), localMoment(record.BehindSince), localMoment(record.BehindBy))
	if record.TakeUpWait != "" {
		return said + "; it moves onto it " + record.TakeUpWait, true
	}
	return said, true
}

func shortBuild(build string) string {
	if len(build) > 12 {
		return build[:12]
	}
	return build
}
