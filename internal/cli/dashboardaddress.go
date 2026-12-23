package cli

// `yoyo dashboard address`: where this factory's dashboard serves the one
// dashboard, and the secret that opens it (docs/designs/one-dashboard.md,
// section 2).
//
// The one dashboard runs this in each factory, through the director's one way
// of reaching a factory, and keeps the answer in memory only. It names the
// loopback port the supervised dashboard listens on for the one dashboard, the
// secret that dashboard made when it started, its build, and when it started;
// or that this factory's dashboard is not serving the one dashboard, and why.
// The secret is read from the dashboard's folder under the services folder,
// where the dashboard published it, so the command is refused to every
// process the harness launched for a role, as `yoyo dashboard token` is.
//
// Acts taken through the one dashboard are recorded here too, on this
// factory's own record of the operator's hand steps, naming the person, the
// namespace they were known by and that the act came through the one
// dashboard (noteActThroughMachine).

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/intervention"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// dashboardAddress is the command's answer.
type dashboardAddress struct {
	Product string `json:"product"`
	// Serving is whether the dashboard serves the one dashboard; Why says why
	// it does not, where it does not.
	Serving bool   `json:"serving"`
	Why     string `json:"why,omitempty"`
	// Port is the loopback port on 127.0.0.1, and Secret what a request there
	// carries as its bearer token.
	Port      int       `json:"port,omitempty"`
	Secret    string    `json:"secret,omitempty"`
	Build     string    `json:"build,omitempty"`
	StartedAt time.Time `json:"started_at,omitzero"`
	// Ready is whether the supervisor has confirmed the dashboard, before
	// which it answers nothing but its health.
	Ready bool `json:"ready"`
}

func printDashboardAddress(_ context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("dashboard address", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	jsonOutput := flags.Bool("json", false, "print the answer as JSON, with the secret")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "dashboard address does not accept positional arguments")
		return 2
	}
	if err := refusedToAgentProcess("yoyo dashboard address", "reading the secret the one dashboard uses is a person's or the one dashboard's"); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	resolved, err := loadConfiguration(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	records, err := runstate.NewDashboardStore(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	answer := readDashboardAddress(records, resolved.Config.Services.Dashboard)
	answer.Product = string(resolved.Config.Product.ID)
	if *jsonOutput {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(answer); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if !answer.Serving {
		fmt.Fprintf(stdout, "the dashboard for %s is not serving the one dashboard: %s\n", answer.Product, answer.Why)
		return 0
	}
	ready := "ready"
	if !answer.Ready {
		ready = "not confirmed by the supervisor yet"
	}
	fmt.Fprintf(stdout, "the dashboard for %s serves the one dashboard on 127.0.0.1:%d, %s; it was started at %s from build %s\n",
		answer.Product, answer.Port, ready, answer.StartedAt.Local().Format("2006-01-02 15:04 MST"), answer.Build)
	fmt.Fprintf(stdout, "its secret is in %s, readable by its owner alone, and --json prints it\n", records.MachineSecretPath())
	return 0
}

// readDashboardAddress is the latest dashboard the supervisor started that
// serves the one dashboard, with the secret it published; or why there is none.
func readDashboardAddress(records *runstate.DashboardStore, entry config.DashboardService) dashboardAddress {
	started, err := records.StartedBySupervisor()
	var latest *runstate.DashboardInstance
	for index := range started {
		instance := started[index]
		if instance.MachinePort > 0 && (latest == nil || instance.StartedAt.After(latest.StartedAt)) {
			latest = &instance
		}
	}
	if latest == nil {
		why := "no dashboard the product's supervisor started is serving it; `yoyo start` starts the product's, and `yoyo status` says how it stands"
		// Whom it serves is the effective setting, the default included
		// (config.DashboardService.EffectiveServe), so an unstated serve is
		// never named as though the project had chosen it.
		serve := entry.EffectiveServe()
		switch {
		case !serve.ServesMachine() && entry.ServeStated:
			why = fmt.Sprintf("services.dashboard.serve is %q, so the dashboard serves its own page only; set it to %q or %q to serve the one dashboard", serve, config.DashboardServeMachine, config.DashboardServeBoth)
		case !serve.ServesMachine():
			why = fmt.Sprintf("services.dashboard.serve is not stated, and the director does not run the one dashboard for this machine home, so the dashboard serves its own page only by default; `yoyo director start` starts the one dashboard, or set serve to %q or %q", config.DashboardServeMachine, config.DashboardServeBoth)
		case err != nil:
			why = "the dashboard's records could not be read: " + err.Error()
		case len(started) > 0:
			why = "the dashboard the supervisor started is a build or a start that does not serve the one dashboard; it serves it once the supervisor starts it again"
		}
		if entry.ServeTakenFromDirector() {
			why += "; services.dashboard.serve is not stated, so it is machine by default while the director runs the one dashboard for this machine home"
		}
		return dashboardAddress{Why: why}
	}
	secret, err := records.ReadMachineSecret()
	if err != nil {
		return dashboardAddress{Why: err.Error()}
	}
	return dashboardAddress{
		Serving:   true,
		Port:      latest.MachinePort,
		Secret:    secret,
		Build:     latest.Build,
		StartedAt: latest.StartedAt,
		Ready:     !latest.ReadyAt.IsZero(),
	}
}

// noteActThroughMachine records an act taken through the one dashboard on
// this factory's record of the operator's hand steps: who took it, by which
// namespace they were known, and that it came through the one dashboard. It
// is recorded whatever started the dashboard, because the act was a named
// person's and not the harness's own; an act on the dashboard's own port is
// recorded as the verb that carries it out records it, and not here.
func noteActThroughMachine(ctx context.Context, configPath string, stderr io.Writer, kind intervention.Kind, subject, said string) {
	acting, ok := dashboard.ActingFrom(ctx)
	if !ok || !acting.ThroughMachine {
		return
	}
	step := handStep{kind: kind, subject: subject, said: said}
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		unrecordedHandStep(stderr, step, err)
		return
	}
	store, err := interventionStoreOf(resolved)
	if err != nil {
		unrecordedHandStep(stderr, step, err)
		return
	}
	id, err := intervention.NewID()
	if err != nil {
		unrecordedHandStep(stderr, step, err)
		return
	}
	now := time.Now().UTC()
	event := intervention.Event{
		SchemaVersion: intervention.SchemaVersion,
		ID:            id,
		ProductID:     resolved.Config.Product.ID,
		Kind:          kind,
		At:            now,
		Subject:       subject,
		Said:          fmt.Sprintf("%s, as %s, known by the %s namespace, through the one dashboard", said, acting.Person, acting.Namespace),
		Via:           acting.Via(),
		By:            acting.Person,
		RecordedAt:    now,
	}
	if err := store.Record(event); err != nil {
		unrecordedHandStep(stderr, step, err)
	}
}
