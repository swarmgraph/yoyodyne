// Package director reads every factory on this machine — every project the
// machine home lists, each a Yoyodyne harness working on its own product — and
// says in one place how each of them stands, which decisions wait on the
// operator in each, and what each one's document tree holds
// (docs/designs/director.md, sections 1, 2, 4 and 13).
//
// It acts on a factory only through that factory's own commands. It lists the
// factories with `yoyo project list --json`, and runs each factory's own
// commands, `yoyo status --json` and `yoyo document tree`, from the binary the
// factory's supervisor runs from, so the reader and the records it reads were
// built together. Reach and Command, in reach.go, are the one way a factory is
// reached. No code here opens a factory's state directory, its tracker store,
// or its tracker server: every fact shown about a factory is one the factory's
// own read model produced, and what this package adds is only what it learned
// about the machine, such as which factories it could not read.
package director

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// DirectoryName is the director's own directory at the top of the machine
// home, beside projects/, because no single project owns it.
const DirectoryName = "director"

// ConfigFile is the director's configuration, under DirectoryName.
const ConfigFile = "config.yaml"

// ReadLimit is how long one factory's status command may take before the
// factory is shown as not readable. It is a few minutes because a healthy
// factory with a long history can spend well over a minute of processor time
// answering `yoyo status --json`, and a slow answer is not a fault
// (docs/designs/director.md, section 12).
const ReadLimit = 5 * time.Minute

// TreeReadLimit is how long one factory's `yoyo document tree` may take
// before its tree is shown as not readable. It is the same few minutes as a
// status read: the tree check reads the history folder from Git, and a factory
// slow to answer its status is slow to answer this too.
const TreeReadLimit = ReadLimit

// StillEvery is how long a factory's read runs before the reader says it is
// still being read, and how often it says so again while the read goes on.
// The other factories are read meanwhile.
const StillEvery = 30 * time.Second

// ReadsAtOnce is how many factories are read at the same time.
const ReadsAtOnce = 4

// State is how one factory stands, as the director shows it. A factory is in
// exactly one, judged in the order the constants are declared.
type State string

const (
	// NotReadable is a factory whose status command failed, ran past
	// ReadLimit, or answered with something that could not be read.
	NotReadable State = "not_readable"
	// EarlierHome is a factory still kept in the earlier home, under
	// products/, whose repository nothing outside its records names, so there
	// is nowhere to run its status command from. It is not a fault in the
	// factory, and `yoyo home migrate` is what moves it. A factory kept there
	// whose repository is named is read like any other, in its true state.
	EarlierHome State = "earlier_home"
	// Stopped is a factory with no supervisor running.
	Stopped State = "stopped"
	// Paused is a factory the operator paused, or one paused on its provider:
	// not logged in, the provider answering nobody, or out of usage.
	Paused State = "paused"
	// Stuck is a factory whose own reading says nothing has moved, or whose
	// supervisor has left one of its parts down.
	Stuck State = "stuck"
	// Working is a factory whose Running or Working line names something.
	Working State = "working"
	// Idle is a factory whose Running and Working lines both say nothing.
	Idle State = "idle"
)

// Words is the state as the director prints it.
func (s State) Words() string {
	switch s {
	case NotReadable:
		return "Not readable"
	case EarlierHome:
		return "Kept in the earlier home"
	case Stopped:
		return "Stopped"
	case Paused:
		return "Paused"
	case Stuck:
		return "Stuck"
	case Working:
		return "Working"
	case Idle:
		return "Idle"
	}
	return string(s)
}

// Config is the director's configuration. LeaveOut names projects, by id,
// the director does not cover; every other listed project is covered.
// SlackWebhook is a Slack incoming webhook the watch also posts each alert
// to. It is the operator's credential, kept only in this file, so it is never
// written out anywhere else or shown.
type Config struct {
	LeaveOut     []string `yaml:"leave_out" json:"leave_out,omitempty"`
	SlackWebhook string   `yaml:"slack_webhook" json:"-"`
	// Model is the model the AI director runs on, and DefaultModel where it
	// is left out. It chooses a model and nothing else: no key here names a
	// tool, so the AI director's tools are the same whatever this file says.
	Model string `yaml:"model" json:"model,omitempty"`
	// Dashboard is the one dashboard's settings (internal/machinedash), which
	// reads them; the director itself reads nothing in it.
	Dashboard DashboardConfig `yaml:"dashboard" json:"dashboard,omitzero"`
}

// DashboardConfig is the one dashboard's part of the director's
// configuration. People binds a person's own token by name: each entry says
// which store holds the token, `keychain` or `file`, and never the token.
type DashboardConfig struct {
	People map[string]DashboardPerson `yaml:"people" json:"people,omitempty"`
}

// DashboardPerson is one person bound to a token of their own.
type DashboardPerson struct {
	Token string `yaml:"token" json:"token"`
}

// LoadConfig reads the director's configuration from the machine home. A home
// with no director configuration is covered whole.
func LoadConfig(home string) (Config, error) {
	path := filepath.Join(home, DirectoryName, ConfigFile)
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("the director's configuration %s could not be read: %w", path, err)
	}
	var config Config
	decoder := yaml.NewDecoder(strings.NewReader(string(content)))
	decoder.KnownFields(true)
	// An empty file is a configuration that leaves nothing out.
	if err := decoder.Decode(&config); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("the director's configuration %s could not be read: %w", path, err)
	}
	return config, nil
}

// Project is one project as `yoyo project list --json` names it.
type Project struct {
	ID            string `json:"id"`
	Directory     string `json:"directory"`
	Bound         bool   `json:"bound"`
	Present       bool   `json:"present"`
	Configuration string `json:"configuration,omitempty"`
	Problem       string `json:"problem,omitempty"`
	Binding       *struct {
		Repository string `json:"repository"`
	} `json:"binding,omitempty"`
	// Earlier is a project still kept in the earlier home, under products/,
	// and EarlierRepository the repository a worktree kept for it there names,
	// where one does. A listing from a build that predates either leaves it
	// out.
	Earlier           bool   `json:"earlier_layout,omitempty"`
	EarlierRepository string `json:"earlier_repository,omitempty"`
}

// Repository is the checkout the project is bound to, or for a project kept
// in the earlier home the repository its worktrees name, and empty where
// nothing names one.
func (p Project) Repository() string {
	if p.Binding == nil {
		return p.EarlierRepository
	}
	return p.Binding.Repository
}

// MigrateCommand moves a home kept the earlier way into the machine home. It
// is the home package's command of that name, written out here because the
// director imports nothing that reads a factory's records; a test holds the
// two to the same words.
const MigrateCommand = "yoyo home migrate"

// WhyEarlierHome is what a factory kept in the earlier home, with nothing
// naming its repository, is shown with by `yoyo director status`, and
// WhyEarlierHomeTree what its document tree is shown with by `yoyo director
// documents`.
var (
	WhyEarlierHome     = whyEarlierHome("its status command")
	WhyEarlierHomeTree = whyEarlierHome("its document tree command")
)

func whyEarlierHome(command string) string {
	return "it is still kept in the earlier home, under products/, and nothing outside its records names its repository, " +
		"so there is nowhere to run " + command + " from; this is not a fault in the factory. " +
		"`" + MigrateCommand + "` moves it into the machine home, where it is read like any other"
}

// Listing is what `yoyo project list --json` answers.
type Listing struct {
	Home     string    `json:"home"`
	Projects []Project `json:"projects"`
	Error    string    `json:"error,omitempty"`
}

// Run runs one command with a time limit and answers what it printed on its
// standard output. An error says the command failed, ran out of time, or
// could not be started, in words that can be shown as they are.
type Run func(ctx context.Context, name string, args []string, dir string, limit time.Duration) ([]byte, error)

// Located is the binary a factory's supervisor runs from, and the
// configuration it reads, as the factory's launch agent names them, with the
// path of the launch agent that named them.
type Located struct {
	Agent  string
	Binary string
	Config string
}

// Locate finds which binary a factory's supervisor runs from. Found is false
// where nothing names one, and the reader then uses its own binary and says so.
type Locate func(projectID string) (located Located, found bool, err error)

// Reader reads the factories.
type Reader struct {
	// Self is the binary the director runs as, which lists the projects and
	// reads any factory whose own binary nothing names.
	Self   string
	Run    Run
	Locate Locate
	Now    func() time.Time
	// OnBehalfOf names who this reader's factory commands are for, such as
	// WatchCaller or "yoyo director status", and is handed to each factory
	// command in OnBehalfOfVariable by Command. Empty, nothing is handed.
	OnBehalfOf string
	// Limit, TreeLimit and AtOnce are ReadLimit, TreeReadLimit and
	// ReadsAtOnce where left zero.
	Limit     time.Duration
	TreeLimit time.Duration
	AtOnce    int
	// Still, where set, is told which factories are still being read once a
	// read has run StillEvery, and again every StillEvery while any goes on,
	// so a command waiting on a slow factory says so rather than going quiet.
	// StillAfter is StillEvery where left zero.
	Still      func(still []Slow)
	StillAfter time.Duration
	// LiveLimit is how long AskLive gives another factory to answer, and is
	// ItemLiveLimit where left zero.
	LiveLimit time.Duration
}

// Slow is one factory whose read is still running, and since when.
type Slow struct {
	ID    string
	Since time.Time
}

// Factory is one factory as the director shows it.
type Factory struct {
	ID string `json:"id"`
	// State is how it stands, and StateSays the same in words.
	State     State  `json:"state"`
	StateSays string `json:"state_says"`
	// Why is what the state was judged from, and for a factory not readable,
	// the error.
	Why string `json:"why,omitempty"`
	// Brief is the factory's four status lines in brief, exactly as the
	// factory printed them.
	Brief  string    `json:"brief,omitempty"`
	ReadAt time.Time `json:"read_at"`
	// Binary is the binary the factory was read with, and BinaryFrom where
	// that binary was named: the factory's launch agent, or the director's own
	// binary where nothing named the factory's.
	Binary     string `json:"binary,omitempty"`
	BinaryFrom string `json:"binary_from,omitempty"`
	// Directory is where the factory's commands were run from: the checkout
	// it is bound to, or the directory of its configuration. Like Binary it is
	// shown, never kept.
	Directory string `json:"directory,omitempty"`
	// Status is the factory's whole `yoyo status --json` answer.
	Status json.RawMessage `json:"status,omitempty"`
}

// Where a factory's binary was named.
const (
	FromLaunchAgent = "the factory's launch agent"
	FromDirector    = "the director's own binary: this factory has no launch agent"
)

// Report is everything `yoyo director status` shows.
type Report struct {
	Home string `json:"home"`
	// WatchRunning is whether the director's watch is running, and Watch says
	// in words where the factories below were read from.
	WatchRunning bool   `json:"watch_running"`
	Watch        string `json:"watch"`
	// WatchPID is the process holding the watch's lease, and WatchStarted
	// when it took it, where the watch is running.
	WatchPID     int       `json:"watch_pid,omitempty"`
	WatchStarted time.Time `json:"watch_started,omitzero"`
	// LeftOut is each listed project the configuration leaves out.
	LeftOut   []string  `json:"left_out,omitempty"`
	Factories []Factory `json:"factories"`
	// AIDirector is what the AI director's turns spent, each of the latest
	// and in total, where it could be read.
	AIDirector *Spend `json:"ai_director,omitempty"`
}

// WatchNotRunning is what the report says where the director's watch is not
// running, and so every factory was read by the command itself.
const WatchNotRunning = "The director's watch is not running, so every factory was read just now, once."

// WatchRunning and ReadJustNow are what the report says where the watch is
// running: the watch keeps no copy of its readings, so the command still
// reads every factory itself.
const (
	WatchRunning = "The director's watch is running. " + ReadJustNow
	ReadJustNow  = "Every factory below was read just now, by this command."
)

// Projects lists the projects through `yoyo project list --json`.
func (r Reader) Projects(ctx context.Context) (Listing, error) {
	out, err := r.Run(ctx, r.Self, []string{"project", "list", "--json"}, "", r.limit())
	var listing Listing
	if len(out) > 0 {
		if decodeErr := json.Unmarshal(out, &listing); decodeErr != nil && err == nil {
			err = fmt.Errorf("its answer could not be read: %v", decodeErr)
		}
	}
	if listing.Error != "" {
		err = errors.New(listing.Error)
	}
	if err != nil {
		return Listing{}, fmt.Errorf("the projects on this machine could not be listed with `yoyo project list --json`: %w", err)
	}
	return listing, nil
}

// Status lists the projects, leaves out those the configuration names, and
// reads every other one. The watch is not running, so every factory is read
// here, once.
func (r Reader) Status(ctx context.Context, load func(home string) (Config, error)) (Report, error) {
	listing, err := r.Projects(ctx)
	if err != nil {
		return Report{}, err
	}
	config, err := load(listing.Home)
	if err != nil {
		return Report{}, err
	}
	report := Report{Home: listing.Home, Watch: WatchNotRunning}
	var covered []Project
	covered, report.LeftOut = Cover(listing, config)
	report.Factories = r.ReadAll(ctx, covered)
	return report, nil
}

// Cover splits the listed projects into those the director covers and the ids
// of those its configuration leaves out.
func Cover(listing Listing, config Config) (covered []Project, leftOut []string) {
	for _, project := range listing.Projects {
		if slices.Contains(config.LeaveOut, project.ID) {
			leftOut = append(leftOut, project.ID)
			continue
		}
		covered = append(covered, project)
	}
	return covered, leftOut
}

// ReadAll reads every project, at most AtOnce at a time, and answers them in
// the order given.
func (r Reader) ReadAll(ctx context.Context, projects []Project) []Factory {
	read := make([]Factory, len(projects))
	r.each(ids(projects), func(index int) { read[index] = r.Read(ctx, projects[index]) })
	return read
}

func ids(projects []Project) []string {
	listed := make([]string, len(projects))
	for index, project := range projects {
		listed[index] = project.ID
	}
	return listed
}

// Read reads one factory through its own status command, reached the one way
// Reach says.
func (r Reader) Read(ctx context.Context, project Project) Factory {
	factory := Factory{ID: project.ID}
	notReadable := func(why string) Factory {
		factory.State, factory.StateSays, factory.Why = NotReadable, NotReadable.Words(), why
		factory.ReadAt = r.now()
		return factory
	}
	reached, unreachable := r.Reach(project)
	factory.Binary, factory.BinaryFrom, factory.Directory = reached.Binary, reached.BinaryFrom, reached.Directory
	if reached.EarlierHome {
		factory.State, factory.StateSays, factory.Why = EarlierHome, EarlierHome.Words(), WhyEarlierHome
		factory.ReadAt = r.now()
		return factory
	}
	if unreachable != "" {
		return notReadable(unreachable)
	}
	out, runErr := r.Command(ctx, reached, r.limit(), "status", "--json")
	factory.ReadAt = r.now()
	if len(out) > 0 && json.Valid(out) {
		factory.Status = json.RawMessage(out)
	}
	if runErr != nil {
		why := "its status command failed: " + runErr.Error()
		if said := statusError(out); said != "" {
			why += ": " + said
		}
		return notReadable(why)
	}
	state, why, brief, err := StateOf(out)
	if err != nil {
		return notReadable(err.Error())
	}
	factory.State, factory.StateSays, factory.Why, factory.Brief = state, state.Words(), why, brief
	return factory
}

func (r Reader) limit() time.Duration {
	if r.Limit > 0 {
		return r.Limit
	}
	return ReadLimit
}

func (r Reader) treeLimit() time.Duration {
	if r.TreeLimit > 0 {
		return r.TreeLimit
	}
	return TreeReadLimit
}

func (r Reader) stillAfter() time.Duration {
	if r.StillAfter > 0 {
		return r.StillAfter
	}
	return StillEvery
}

func (r Reader) atOnce() int {
	if r.AtOnce > 0 {
		return r.AtOnce
	}
	return ReadsAtOnce
}

func (r Reader) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// statusError is the error a status command's JSON answer carries, where it
// carries one.
func statusError(out []byte) string {
	var answer struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(out, &answer) != nil {
		return ""
	}
	return answer.Error
}
