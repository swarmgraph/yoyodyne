package config

// The parts of the product, declared in one place.
//
// Slack, the dashboard, the scheduler, and the maintenance pass are parts of one
// product rather than independent small tools: the management-and-supervision
// design's supervision tree has one supervisor per product, and these are its
// children. What is declared here is which of them this product runs and, for
// the one that listens on a port, where. Nothing here starts anything — the
// supervisor command reads the section, and it is what starts and stops the
// enabled children together — so this section is the declaration and only the
// declaration, validated like every other key so a mistake is found when the
// file loads rather than on the day the product is started.
//
// It is configuration in the sense every other section is: it selects which
// registered parts run and narrows nothing else. A service enabled here holds
// exactly what that service holds when started by hand — a sink still reads
// its tokens from the store only its own launch looks at, a dashboard still
// refuses every request without its bearer token — and there is no key here
// that grants a capability, a tool, or an authority.

import (
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Services is what a product declares about its parts. Every service is present
// whether or not it is enabled, because the set of parts is the product's shape
// rather than a list it appends to: a service missing from the file is one at
// its default rather than one the product does not have.
type Services struct {
	// Slack is the reporting sink, the `yoyo slack` process that holds this
	// product's two tokens. Enabling it as a service requires reporting to be
	// switched on under the top-level `slack` section, because a sink started
	// for a project that reports nothing has nowhere to post and refuses to run.
	Slack Service `yaml:"slack" json:"slack"`
	// Dashboard is the read-only projection of the read model served to a
	// browser. It is the one service with more to say than a switch: the port it
	// serves on, the address it binds, the hosts a request may name, and where
	// its bearer token comes from.
	Dashboard DashboardService `yaml:"dashboard" json:"dashboard"`
	// Scheduler is the watch loop — `yoyo work --watch` — which reads the queue
	// and starts what is ready, for as long as the product is running.
	Scheduler Service `yaml:"scheduler" json:"scheduler"`
	// Maintenance is the periodic pass that keeps the installation converged:
	// reconciling interrupted runs, catching the checkout up, and the rest of
	// what the interim maintenance job did by hand. It is the supervisor's own
	// pass rather than a process of its own, and its one setting is how often.
	Maintenance MaintenanceService `yaml:"maintenance" json:"maintenance"`
}

// Service is a part of the product with nothing to say but whether it runs.
type Service struct {
	Enabled bool `yaml:"enabled" json:"enabled"`
}

// MaintenanceService is the periodic pass's entry: whether it runs, and its
// cadence. The cadence is measured from the last pass rather than against a
// wall-clock grid, as a recurring task's is, so a machine that slept through
// the night owes nobody the passes it missed.
type MaintenanceService struct {
	Enabled bool `yaml:"enabled" json:"enabled"`
	// Every is how often the pass runs. It has a floor rather than a ceiling:
	// every pass runs `yoyo reconcile`, which reads the tracker and asks the
	// forge about every unsettled publication, and a cadence of seconds would be
	// that load for nothing, since what the pass settles moves on the scale of
	// runs finishing.
	Every Duration `yaml:"every" json:"every"`
	// TrackerCleanup is when the pass cleans up the work tracker's store, and
	// for how long a cleanup may hold it.
	TrackerCleanup TrackerCleanup `yaml:"tracker_cleanup" json:"tracker_cleanup"`
	// TrackerLimits is the size the work tracker's store and the time its
	// listings are held to, which every pass checks.
	TrackerLimits TrackerLimits `yaml:"tracker_limits" json:"tracker_limits"`
}

// TrackerLimits is what every maintenance pass holds the live tracker store
// to: its size on disk, and how long the harness's own listings of open and
// ready work took over the hour before the pass. The pass reads both without
// asking the store anything — the size from the disk, the listing times from
// the log of calls every process keeps — and says in ordinary words, and warns
// the development manager, when either is past its bound. The listing bound is
// the limit the design on keeping the store small sets
// (docs/designs/tracker-store-size.md).
type TrackerLimits struct {
	// StoreMegabytes is the largest the store may be on disk.
	StoreMegabytes int `yaml:"store_megabytes" json:"store_megabytes"`
	// ListingSeconds is the longest a listing of open or ready work may take.
	ListingSeconds int `yaml:"listing_seconds" json:"listing_seconds"`
}

const (
	// DefaultTrackerStoreMegabytes is about the size at which listings of open
	// work began to run past their limit with nothing else holding the store.
	DefaultTrackerStoreMegabytes = 1024
	// MaxTrackerStoreMegabytes is far beyond any store the tracker answers in
	// time.
	MaxTrackerStoreMegabytes = 1 << 20
	// DefaultTrackerListingSeconds is the design's limit on a listing.
	DefaultTrackerListingSeconds = 10
	// MaxTrackerListingSeconds is the longest a tracker read is waited for, so
	// a bound past it could never be passed.
	MaxTrackerListingSeconds = 120
)

// DefaultTrackerLimits is the limits a project that says nothing gets.
func DefaultTrackerLimits() TrackerLimits {
	return TrackerLimits{StoreMegabytes: DefaultTrackerStoreMegabytes, ListingSeconds: DefaultTrackerListingSeconds}
}

// TrackerCleanup is when the maintenance pass cleans up the work tracker's
// store in the primary checkout: once the store has grown GrownMegabytes since
// the last cleanup left it, or Every has passed since that cleanup, whichever
// comes first. A store the harness has never cleaned up is cleaned up at the
// first pass. bd never reclaims the room its own changes leave behind, and
// every tracker call opens the whole store, so a store nobody cleans up makes
// every call slower and every wait behind bd's lock longer (internal/beads,
// cleanup.go).
//
// The growth is measured from what the last cleanup left rather than as a size
// the store may not pass, because a cleanup keeps the whole history: a store
// whose history alone outgrew a fixed size would be cleaned up on every pass
// and shrink by nothing.
type TrackerCleanup struct {
	// Every is the longest the store goes without a cleanup.
	Every Duration `yaml:"every" json:"every"`
	// GrownMegabytes is how much the store may grow past what the last cleanup
	// left before the next is due.
	GrownMegabytes int `yaml:"grown_megabytes" json:"grown_megabytes"`
	// MaxHold is the longest one cleanup holds the store. Every tracker call
	// waits behind it, so it is stopped when this runs out and the next pass
	// finishes the work; it has a ceiling well inside the limit a tracker call
	// is given, so a call that arrives the moment a cleanup starts still
	// answers inside its own.
	MaxHold Duration `yaml:"max_hold" json:"max_hold"`
}

const (
	// DefaultTrackerCleanupInterval is a day: the cleanup of a day's changes
	// takes a second or two, and the store never carries more than a day's
	// unreclaimed room.
	DefaultTrackerCleanupInterval = 24 * time.Hour
	// MinTrackerCleanupInterval is the shortest a project may set. A cleanup
	// holds the store every other call waits on, so a cadence of minutes would
	// be waits for nothing.
	MinTrackerCleanupInterval = time.Hour
	// DefaultTrackerCleanupGrownMegabytes is how much growth brings a cleanup
	// forward. The store in the primary checkout carried some 360 MB of
	// unreclaimed room after two months without one; a day of ordinary work
	// adds a few megabytes, so this is reached only by a day far busier than
	// usual.
	DefaultTrackerCleanupGrownMegabytes = 128
	// MaxTrackerCleanupGrownMegabytes bounds the growth a project may allow, at
	// a size whose cleanup no longer fits in any hold allowed below.
	MaxTrackerCleanupGrownMegabytes = 16 << 10
	// DefaultTrackerCleanupMaxHold is how long a cleanup may hold the store.
	// Cleaning up the 885 MB store took nine seconds.
	DefaultTrackerCleanupMaxHold = 15 * time.Second
	// MaxTrackerCleanupHold is the ceiling on that hold: well inside the time
	// limit a tracker call is given (beads.DefaultTimeout), so a call that
	// arrives the moment a cleanup starts still has most of its limit to answer
	// in once the cleanup is stopped.
	MaxTrackerCleanupHold = 20 * time.Second
)

// DefaultTrackerCleanup is the cleanup a project that says nothing gets.
func DefaultTrackerCleanup() TrackerCleanup {
	return TrackerCleanup{
		Every:          Duration(DefaultTrackerCleanupInterval),
		GrownMegabytes: DefaultTrackerCleanupGrownMegabytes,
		MaxHold:        Duration(DefaultTrackerCleanupMaxHold),
	}
}

const (
	// DefaultMaintenanceInterval is how often the pass runs when a project says
	// nothing. It is the cadence the interim maintenance job ran on, which was
	// long enough to settle a finished run promptly without reading the tracker
	// and the forge more than a few times an hour.
	DefaultMaintenanceInterval = 10 * time.Minute
	// MinMaintenanceInterval is the shortest cadence a project may set.
	MinMaintenanceInterval = time.Minute
	// MaintenanceTaskName is the name the pass records its passes under in the
	// sweep log, beside the recurring tasks. It is reserved: a recurring task
	// written under it would share the pass's cadence claim, so one is refused
	// when the configuration loads.
	MaintenanceTaskName = "maintenance"
	// BuildCacheTaskName is the name a trim of the shared build cache taken
	// outside the maintenance pass is recorded under, and BuildCacheWarningName
	// the claim that holds its warning to one a day. Both are reserved as
	// MaintenanceTaskName is.
	BuildCacheTaskName    = "build-cache"
	BuildCacheWarningName = "build-cache-warning"
)

// DashboardService is the dashboard's entry. The bind address and the allowed
// hosts are the web security conventions of the dashboard design
// (docs/designs/dashboard-design.md, under "Web security") made configuration:
// the defaults are loopback and the loopback Host, and a project that says
// nothing gets exactly the behaviour the standalone command had. A bind outside
// loopback loads where its token is stored, and the dashboard refuses to listen
// on it (dashboard.LoopbackBind): it listens only on this machine.
type DashboardService struct {
	Enabled bool `yaml:"enabled" json:"enabled"`
	// Port is the TCP port the dashboard serves on. It is a fixed number rather
	// than one the operating system chooses, because a supervised child that
	// came up on a different port after every restart is one nobody can
	// bookmark or reach from another device.
	Port int `yaml:"port" json:"port"`
	// Bind is the address the listener binds, as an IP literal. The default is
	// the IPv4 loopback address by name rather than "localhost", which on some
	// machines resolves to the IPv6 loopback first. An address that is not
	// loopback is refused when the dashboard starts.
	Bind string `yaml:"bind" json:"bind"`
	// AllowedHosts are the hosts, beyond the bound address itself, a request may
	// name in its Host header and Origin. Empty means the bound address alone —
	// with `localhost` beside it under the loopback default, which is what the
	// standalone command already accepted. A name is written here without a
	// port; the port is the one above.
	AllowedHosts []string `yaml:"allowed_hosts" json:"allowed_hosts"`
	// Token is where the bearer token every request has to carry comes from. It
	// is a reference and never the token: the configuration is committed, and a
	// secret in it would be a secret in the repository. `generated` is the
	// default and the loopback arrangement — a token made at each start and
	// printed once where the operator can read it — and it is refused for a bind
	// outside loopback, because a token printed to one terminal is unusable from
	// another device. `keychain` and `file` each name a file readable by its
	// owner alone in the harness's services folder, under a name that carries
	// the product; `keychain` keeps the name the login keychain entry had in
	// earlier builds, which moved it there.
	Token DashboardTokenSource `yaml:"token" json:"token"`
	// HideSummary leaves the owner summary, the section that opens the page,
	// out of the page altogether: no panel, heading, or request for it, and the
	// other sections in their own order. Unset, the page carries it as always.
	// Nothing behind the section changes — /api/summary still answers and
	// `yoyo status` still opens with the same summary — so switching it back on
	// is this one line.
	HideSummary bool `yaml:"hide_summary" json:"hide_summary"`
	// Editor is the editor the Design Documents page's Open links open a
	// document in: one of DashboardEditors, VS Code by default. The link opens
	// the harness's own reading copy of the target branch, never the project's
	// checkout, and the page reads it afresh on every request, so a change
	// needs no restart.
	Editor string `yaml:"editor" json:"editor"`
	// Serves is whom the dashboard serves: its own page on the port above
	// (`own`, the default), only the one dashboard every factory on the
	// machine is shown through (`machine`), or both at once (`both`), for the
	// change from one to the other (docs/designs/one-dashboard.md, section 5).
	// Serving the one dashboard adds a second loopback port the operating
	// system chooses, which no browser is told and which answers only the
	// secret the dashboard made as it started; it grants nothing the
	// dashboard's own page does not already hold. Only a dashboard the
	// supervisor starts serves the one dashboard.
	Serves DashboardServe `yaml:"serve" json:"serve"`
	// ServeStated is whether any layer of the configuration states serve. It
	// is not part of the configuration's serialized form, so it changes no
	// revision: it only says whether Serves is the project's answer or the
	// default, which EffectiveServe needs to know.
	ServeStated bool `yaml:"-" json:"-"`
}

// OneDashboardRuns reports whether the director on this machine runs the one
// dashboard for this machine home, which is what makes `machine` the default
// for a factory that states no serve (docs/designs/one-dashboard.md, section
// 5). The executable sets it as it starts (cmd/yoyo), to whether the one
// dashboard's launch agent is installed for the machine home this process
// resolves; nil, as in every test that does not set it, reads as no, so a
// configuration loaded anywhere else gets `own` exactly as before.
var OneDashboardRuns func() bool

// EffectiveServe is whom the dashboard serves: what the configuration states,
// and where it states nothing, `machine` while the director runs the one
// dashboard and `own` otherwise. Every reader of the setting asks this, so
// the dashboard, the supervisor comparing what it started with, and
// `yoyo doctor` give one answer.
func (d DashboardService) EffectiveServe() DashboardServe {
	if d.ServeTakenFromDirector() {
		return DashboardServeMachine
	}
	if d.Serves == "" {
		return DashboardServeOwn
	}
	return d.Serves
}

// ServeTakenFromDirector reports whether EffectiveServe is `machine` because
// the configuration states no serve and the director runs the one dashboard.
func (d DashboardService) ServeTakenFromDirector() bool {
	return !d.ServeStated && (d.Serves == "" || d.Serves == DashboardServeOwn) && OneDashboardRuns != nil && OneDashboardRuns()
}

// DashboardServe is whom a factory's dashboard serves.
type DashboardServe string

const (
	// DashboardServeOwn is the dashboard's own page on its own port, and
	// nothing for the one dashboard.
	DashboardServeOwn DashboardServe = "own"
	// DashboardServeMachine is the one dashboard alone: no port a browser is
	// pointed at.
	DashboardServeMachine DashboardServe = "machine"
	// DashboardServeBoth is the dashboard's own page and the one dashboard.
	DashboardServeBoth DashboardServe = "both"
)

// DashboardServes lists the choices, in the order a refusal names them.
var DashboardServes = []DashboardServe{DashboardServeOwn, DashboardServeMachine, DashboardServeBoth}

// ServesMachine reports whether the dashboard serves the one dashboard.
func (s DashboardServe) ServesMachine() bool {
	return s == DashboardServeMachine || s == DashboardServeBoth
}

// ServesOwn reports whether the dashboard serves its own page on its port.
func (s DashboardServe) ServesOwn() bool {
	return s != DashboardServeMachine
}

// DashboardEditors are the editors an Open link on the Design Documents page
// can be made for, each by the address it answers to for a file on this
// machine (internal/doccoverage, OpenURL).
var DashboardEditors = []string{DefaultDashboardEditor, "cursor"}

// DefaultDashboardEditor is the editor an Open link opens a document in where
// the project names none.
const DefaultDashboardEditor = "vscode"

// DashboardTokenSource is where the dashboard's bearer token is read from.
type DashboardTokenSource string

const (
	// DashboardTokenGenerated is a token made at each start and printed once,
	// which is what a loopback dashboard has always had.
	DashboardTokenGenerated DashboardTokenSource = "generated"
	// DashboardTokenKeychain is the file services/secrets/yoyo-dashboard.<product>
	// in the services folder, beside the two Slack tokens. Earlier builds kept it
	// in the macOS keychain, and the product's start moves it from there.
	DashboardTokenKeychain DashboardTokenSource = "keychain"
	// DashboardTokenFile is a file in the dashboard's folder in the services
	// folder, named for the product.
	DashboardTokenFile DashboardTokenSource = "file"
)

// DashboardTokenSources lists the sources a project may name, in the order a
// refusal names them.
var DashboardTokenSources = []DashboardTokenSource{DashboardTokenGenerated, DashboardTokenKeychain, DashboardTokenFile}

// Valid reports whether the source is one the harness has.
func (s DashboardTokenSource) Valid() bool {
	for _, known := range DashboardTokenSources {
		if s == known {
			return true
		}
	}
	return false
}

// ServiceName names one part of the product, which is how the services are
// listed and how a refusal names the one that was mistyped.
type ServiceName string

const (
	ServiceSlack       ServiceName = "slack"
	ServiceDashboard   ServiceName = "dashboard"
	ServiceScheduler   ServiceName = "scheduler"
	ServiceMaintenance ServiceName = "maintenance"
)

// ServiceNames is every service a product has, in the order the section is
// written and reported.
var ServiceNames = []ServiceName{ServiceSlack, ServiceDashboard, ServiceScheduler, ServiceMaintenance}

const (
	// DefaultDashboardPort is the port a dashboard serves on when nothing names
	// another. It is the one the operations guide has used as its example of a
	// port worth bookmarking since the standalone command existed.
	DefaultDashboardPort = 8765
	// DefaultDashboardBind is the loopback address, by number rather than by the
	// name "localhost", for the reason the standalone command binds it that way.
	DefaultDashboardBind = "127.0.0.1"
	// MaxAllowedHostBytes bounds one allowed host at what a host name may be.
	MaxAllowedHostBytes = 253
)

// DefaultServices is the shape a project that writes nothing gets, and what a
// configuration built by hand states to be validated as a loaded one is. The
// two services that need nothing outside the file — the scheduler and the
// maintenance pass, which are the harness's own loop and its self-maintenance
// — are on, because a product started with neither is a product that starts
// nothing. The two that need something outside it are off: Slack needs a
// workspace, an app, and two stored tokens, and the dashboard needs a port
// somebody means to open; each is switched on by the operator who arranged
// that, as reporting itself is.
func DefaultServices() Services {
	return Services{
		Slack: Service{Enabled: false},
		Dashboard: DashboardService{
			Editor:  DefaultDashboardEditor,
			Enabled: false,
			Port:    DefaultDashboardPort,
			Bind:    DefaultDashboardBind,
			// Empty and not nil, so the effective configuration reports the
			// bound address alone as `[]` rather than as a value that is missing.
			AllowedHosts: []string{},
			Token:        DashboardTokenGenerated,
			Serves:       DashboardServeOwn,
		},
		Scheduler:   Service{Enabled: true},
		Maintenance: MaintenanceService{Enabled: true, Every: Duration(DefaultMaintenanceInterval), TrackerCleanup: DefaultTrackerCleanup(), TrackerLimits: DefaultTrackerLimits()},
	}
}

// Enabled reports whether the named service is switched on. A name the product
// has no service for is off, which is the answer that starts nothing.
func (s Services) Enabled(name ServiceName) bool {
	switch name {
	case ServiceSlack:
		return s.Slack.Enabled
	case ServiceDashboard:
		return s.Dashboard.Enabled
	case ServiceScheduler:
		return s.Scheduler.Enabled
	case ServiceMaintenance:
		return s.Maintenance.Enabled
	}
	return false
}

// EnabledServices lists the services switched on, in the section's own order.
func (s Services) EnabledServices() []ServiceName {
	var enabled []ServiceName
	for _, name := range ServiceNames {
		if s.Enabled(name) {
			enabled = append(enabled, name)
		}
	}
	return enabled
}

// The settings a part reads once, as it starts, and holds for as long as it
// runs, by their key in the configuration. A change to one reaches the part only
// when it is started again, which is what the supervisor does when it finds one
// changed (internal/supervise/settings.go). What a running dashboard re-reads
// for itself — who it accepts: the people bound under operators, their tokens,
// its own stored token, and services.dashboard.allowed_hosts — is not among
// them, because a change to any of those is applied without a restart.
const (
	SettingDashboardPort  = "services.dashboard.port"
	SettingDashboardBind  = "services.dashboard.bind"
	SettingDashboardToken = "services.dashboard.token"
	// SettingDashboardHideSummary is read once as the dashboard starts, because
	// it decides the page the dashboard serves.
	SettingDashboardHideSummary = "services.dashboard.hide_summary"
	// SettingDashboardServe is read once as the dashboard starts, because it
	// decides which ports the dashboard listens on.
	SettingDashboardServe = "services.dashboard.serve"
)

// StartSettings is each setting the named part records as held from its start,
// with its value here as the part would read it. The dashboard binds its port
// and address and reads where its token comes from and whether its page carries
// the summary once, and records all four; one started by hand records only its
// token source and the summary, because it serves on the port it was given and
// binds loopback. The sink and the scheduler record none
// yet, so a change to a setting either holds from its start is not compared
// with anything.
func (s Services) StartSettings(name ServiceName) map[string]string {
	switch name {
	case ServiceDashboard:
		return map[string]string{
			SettingDashboardPort:        strconv.Itoa(s.Dashboard.Port),
			SettingDashboardBind:        strings.TrimSpace(s.Dashboard.Bind),
			SettingDashboardToken:       string(s.Dashboard.Token),
			SettingDashboardHideSummary: strconv.FormatBool(s.Dashboard.HideSummary),
			SettingDashboardServe:       string(s.Dashboard.EffectiveServe()),
		}
	}
	return nil
}

// Loopback reports whether the dashboard's bind address is a loopback address,
// which is the line between the default arrangement and the opt-in. An address
// that does not parse is not loopback; it is refused separately.
func (d DashboardService) Loopback() bool {
	ip := net.ParseIP(strings.TrimSpace(d.Bind))
	return ip != nil && ip.IsLoopback()
}

// allowedHostPattern is the shape of a host name: labels of letters, digits,
// and hyphens, joined by dots. An IP literal is accepted beside it. What it
// refuses is anything that is not a host — a scheme, a path, a port — because a
// request's Host header is compared against these exactly, and an entry with a
// port in it would match nothing the browser sends.
var allowedHostPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*$`)

// problems reports everything wrong with the services section at once. Every
// value is checked whether or not its service is enabled, for the reason the
// Slack section is: a typo found now is one an operator fixes now rather than
// on the day the service is switched on.
func (s Services) problems(reporting Slack) []string {
	var problems []string
	// A sink started for a project whose reporting is off reads a stream and then
	// discovers it has nowhere to post, which the Slack section already refuses
	// at the sink. Refusing the declaration here says so before anything is
	// started, and names both ways out.
	if s.Slack.Enabled && !reporting.Enabled {
		problems = append(problems, "services.slack is enabled and slack reporting is off; a sink started for a project that reports nothing has nowhere to post, so set slack.enabled and slack.channel, or set services.slack.enabled to false")
	}
	problems = append(problems, s.Dashboard.problems()...)
	return append(problems, s.Maintenance.problems()...)
}

func (m MaintenanceService) problems() []string {
	var problems []string
	if m.Every.Duration() < MinMaintenanceInterval {
		problems = append(problems, fmt.Sprintf("services.maintenance.every is %s, and the shortest interval allowed is %s: every pass reads the tracker and asks the forge about every unsettled publication, so a shorter interval is load rather than maintenance",
			m.Every, Duration(MinMaintenanceInterval)))
	}
	problems = append(problems, m.TrackerCleanup.problems()...)
	return append(problems, m.TrackerLimits.problems()...)
}

func (t TrackerLimits) problems() []string {
	var problems []string
	if t.StoreMegabytes < 1 || t.StoreMegabytes > MaxTrackerStoreMegabytes {
		problems = append(problems, fmt.Sprintf("services.maintenance.tracker_limits.store_megabytes is %d, and must be between 1 and %d",
			t.StoreMegabytes, MaxTrackerStoreMegabytes))
	}
	if t.ListingSeconds < 1 || t.ListingSeconds > MaxTrackerListingSeconds {
		problems = append(problems, fmt.Sprintf("services.maintenance.tracker_limits.listing_seconds is %d, and must be between 1 and %d: a tracker read is waited for at most %d seconds, so a bound past that could never be passed",
			t.ListingSeconds, MaxTrackerListingSeconds, MaxTrackerListingSeconds))
	}
	return problems
}

func (t TrackerCleanup) problems() []string {
	var problems []string
	if t.Every.Duration() < MinTrackerCleanupInterval {
		problems = append(problems, fmt.Sprintf("services.maintenance.tracker_cleanup.every is %s, and the shortest interval allowed is %s: a cleanup holds the tracker's store every other tracker call waits on, so a shorter interval is waiting for nothing",
			t.Every, Duration(MinTrackerCleanupInterval)))
	}
	if t.GrownMegabytes < 1 || t.GrownMegabytes > MaxTrackerCleanupGrownMegabytes {
		problems = append(problems, fmt.Sprintf("services.maintenance.tracker_cleanup.grown_megabytes is %d, and must be between 1 and %d",
			t.GrownMegabytes, MaxTrackerCleanupGrownMegabytes))
	}
	if hold := t.MaxHold.Duration(); hold < time.Second || hold > MaxTrackerCleanupHold {
		problems = append(problems, fmt.Sprintf("services.maintenance.tracker_cleanup.max_hold is %s, and must be between 1s and %s: every tracker call waits while a cleanup holds the store, and a hold longer than that leaves a call that arrives as it starts too little of its own time limit to answer in",
			t.MaxHold, Duration(MaxTrackerCleanupHold)))
	}
	return problems
}

func (d DashboardService) problems() []string {
	var problems []string
	if d.Port < 1 || d.Port > 65535 {
		problems = append(problems, fmt.Sprintf("services.dashboard.port %d must be between 1 and 65535", d.Port))
	}
	bind := strings.TrimSpace(d.Bind)
	ip := net.ParseIP(bind)
	switch {
	case bind == "":
		problems = append(problems, fmt.Sprintf("services.dashboard.bind is required; %s is the loopback default", DefaultDashboardBind))
	case ip == nil:
		problems = append(problems, fmt.Sprintf("services.dashboard.bind %q must be an IP address, such as %s for loopback or the address of the interface another device reaches this machine on", d.Bind, DefaultDashboardBind))
	}
	if !slices.Contains(DashboardEditors, strings.TrimSpace(d.Editor)) {
		problems = append(problems, fmt.Sprintf("services.dashboard.editor %q is not an editor the Design Documents page can open a document in; the editors are %s", d.Editor, strings.Join(DashboardEditors, ", ")))
	}
	if !slices.Contains(DashboardServes, d.Serves) {
		names := make([]string, 0, len(DashboardServes))
		for _, serve := range DashboardServes {
			names = append(names, string(serve))
		}
		problems = append(problems, fmt.Sprintf("services.dashboard.serve %q is not one the dashboard has; it is %s", d.Serves, strings.Join(names, ", ")))
	}
	if !d.Token.Valid() {
		problems = append(problems, fmt.Sprintf("services.dashboard.token %q is not a token source the harness has; the sources are %s", d.Token, describeTokenSources()))
	}
	// The opt-in and its condition. A generated token is printed to the terminal
	// the dashboard started in, which is the one place a browser on another
	// device cannot read, so a bind that another device can reach has to name
	// where its token is stored instead. Refused at load, with the reason: a
	// dashboard that came up on the network and printed its token to nobody
	// would be an opt-in that silently failed to be one.
	if ip != nil && !ip.IsLoopback() && d.Token == DashboardTokenGenerated {
		problems = append(problems, fmt.Sprintf("services.dashboard binds %s, which is not a loopback address, and its token is %q; a token generated at each start is printed to one terminal and unusable from another device, so set services.dashboard.token to %q or %q, or bind %s",
			bind, DashboardTokenGenerated, DashboardTokenKeychain, DashboardTokenFile, DefaultDashboardBind))
	}
	seen := make(map[string]struct{}, len(d.AllowedHosts))
	for index, host := range d.AllowedHosts {
		trimmed := strings.TrimSpace(host)
		switch {
		case trimmed == "":
			problems = append(problems, fmt.Sprintf("services.dashboard.allowed_hosts entry %d is empty", index))
			continue
		case len(trimmed) > MaxAllowedHostBytes:
			problems = append(problems, fmt.Sprintf("services.dashboard.allowed_hosts entry %d is %d bytes, limit is %d", index, len(trimmed), MaxAllowedHostBytes))
			continue
		case net.ParseIP(trimmed) == nil && !allowedHostPattern.MatchString(trimmed):
			problems = append(problems, fmt.Sprintf("services.dashboard.allowed_hosts %q must be a host name or an IP address, without a scheme, a port, or a path", host))
			continue
		}
		folded := strings.ToLower(trimmed)
		if _, duplicate := seen[folded]; duplicate {
			problems = append(problems, fmt.Sprintf("services.dashboard.allowed_hosts names %q twice", host))
			continue
		}
		seen[folded] = struct{}{}
	}
	return problems
}

// describeTokenSources lists the sources the way a refusal reads them back.
func describeTokenSources() string {
	named := make([]string, 0, len(DashboardTokenSources))
	for _, source := range DashboardTokenSources {
		named = append(named, fmt.Sprintf("%q", source))
	}
	return strings.Join(named, ", ")
}

// describeServiceNames lists the services, for a refusal of a name that is not
// one of them.
func describeServiceNames() string {
	named := make([]string, 0, len(ServiceNames))
	for _, name := range ServiceNames {
		named = append(named, fmt.Sprintf("%q", name))
	}
	return strings.Join(named, ", ")
}

// knownService reports whether a name is one of the four.
func knownService(name string) bool {
	for _, service := range ServiceNames {
		if name == string(service) {
			return true
		}
	}
	return false
}
