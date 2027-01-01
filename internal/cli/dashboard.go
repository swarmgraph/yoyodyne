package cli

// Serving the read model to a browser on this machine.
//
// `yoyo dashboard` is the standalone command the dashboard design
// (docs/designs/dashboard-design.md, under "How it runs") calls for: a process
// of its own that reads the same durable records `yoyo status` reads and
// projects them at a loopback port, for as long as it is left running. It is a
// projection — it owns no state, and restarting it changes nothing about the
// harness — so it is started and stopped freely, by a person or by the
// product's supervisor (dashboardchild.go), which starts it with --start-id.
// The one thing it takes besides reads is the operator's own approve, decline,
// answer, and ask on what waits on his decision, from a person who bound a token of
// their own, carried out by the verbs' own code (dashboardacts.go). It writes
// two records as it starts, never on a request: when each program manager
// instance was first seen in the configuration, which a never-woken instance's
// stale reading is measured from, and its own build and the configuration keys
// that build reads.
//
// What it prints when it starts is the whole of what an operator needs: the
// URL, and beside it where the token every request for the read model has to
// carry comes from. Where the configuration's services.dashboard.token is
// `generated`, that is the token itself, printed once by a dashboard started
// by hand and never by one the supervisor started, whose output goes to a log;
// either writes it to the token file `yoyo dashboard token` reads. Where it names
// `keychain` or `file`, the token is read from that file in the services
// folder and is never printed —
// what is printed is where it was read from, so the same token serves across a
// restart and nobody pastes a fresh one. The token is never put in the URL,
// where it would reach a browser history and every log a proxy keeps, and
// never in a cookie, which on 127.0.0.1 is sent to every port of 127.0.0.1;
// the page asks for it and keeps it in the browser's local storage, scoped to
// this port and shared by the browser's tabs and windows.

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func serveDashboard(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "token" {
		return printDashboardToken(ctx, args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "address" {
		return printDashboardAddress(ctx, args[1:], stdout, stderr)
	}
	flags := flag.NewFlagSet("dashboard", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	port := flags.Int("port", 0, "the loopback port to serve on (default: one the operating system chooses)")
	startID := flags.String("start-id", "", "the start identity the product's supervisor hands a dashboard it starts")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "dashboard does not accept positional arguments")
		printDashboardUsage(stderr)
		return 2
	}
	supervised := *startID != ""
	if supervised && !runstate.ValidDashboardStartID(*startID) {
		fmt.Fprintf(stderr, "dashboard: --start-id %q is not a start identity the supervisor makes\n", *startID)
		return 2
	}
	if supervised && *port <= 0 {
		fmt.Fprintln(stderr, "dashboard: a supervised dashboard serves on the configured port, and --port names none")
		return 2
	}

	// The records are opened once before anything is bound, so a configuration
	// that does not resolve refuses at the terminal rather than at the first
	// request. They are opened again on every request after that, because a
	// dashboard left running for a week must not go on serving a state root
	// that has since stopped being readable.
	reader := dashboardReader{configPath: *configPath, checkLaunches: &readmodel.CheckLaunchMemo{}, kept: &readmodel.KeptReadings{}, log: stderr}
	if err := reader.ready(); err != nil {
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
	productID := resolved.Config.Product.ID
	// When each program manager instance was first seen, recorded as the
	// dashboard starts and never on a request, so a new one the scheduler never
	// wakes still reads stale.
	observeProgramManagers(resolved.Config, stateRoot, time.Now())
	// And which configuration keys this build reads, so a later landing that
	// adds one this build does not know is named against this process rather
	// than shown as the decoder's error on every page.
	// The port, the address, and the token source are read once, here, and held
	// for as long as it serves; recording what it started with is what lets the
	// supervisor see one change and replace it with a dashboard on the new
	// value. A dashboard started by hand serves on the port it was given, and
	// binds loopback, rather than the configured ones, so only its token source
	// is the configuration's. Whether the page carries the summary is held either
	// way, because the page is served from it. Who it accepts is not held: it is
	// re-read while it serves (dashboardaccess.go).
	held := map[string]string{
		config.SettingDashboardToken:       string(resolved.Config.Services.Dashboard.Token),
		config.SettingDashboardHideSummary: strconv.FormatBool(resolved.Config.Services.Dashboard.HideSummary),
	}
	bind := config.DefaultDashboardBind
	// Whom it serves is held from its start too. Only a dashboard the
	// supervisor starts serves the one dashboard: one started by hand is a
	// person's own page, and two dashboards publishing one secret would leave
	// the one dashboard holding the wrong one.
	serve := resolved.Config.Services.Dashboard.EffectiveServe()
	if !supervised {
		serve = config.DashboardServeOwn
	}
	if supervised {
		held[config.SettingDashboardServe] = string(serve)
		bind = strings.TrimSpace(resolved.Config.Services.Dashboard.Bind)
		// A bind outside loopback is refused before anything is recorded or
		// bound: the dashboard listens only on this machine.
		if err := dashboard.LoopbackBind(bind); err != nil {
			fmt.Fprintf(stderr, "dashboard: %v\n", err)
			return 1
		}
		held[config.SettingDashboardPort] = strconv.Itoa(*port)
		held[config.SettingDashboardBind] = bind
	}
	recordConfigReaderHolding(resolved, string(config.ServiceDashboard), held, stderr)
	// Every way out of this command, the early refusals below included, waits
	// for the readings to stop (cpuuse.go).
	stopCPUUse := recordCPUUse(ctx, resolved, string(config.ServiceDashboard), stderr)
	defer stopCPUUse()
	records, err := runstate.NewDashboardStore(stateRoot, productID)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	// The token is read before anything is bound, so a store that does not hold
	// it refuses at the terminal with the command that stores it rather than
	// serving under a token nobody has.
	source := dashboardTokenSourceFor(resolved.Config.Services.Dashboard.Token, supervised, serve)
	stores := dashboardTokenStores(stateRoot)
	server, announcement, err := dashboardServer(ctx, source, productID, stores, reader)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	// The operator's own decisions, taken from the page by a person who bound a
	// token of their own and carried out by the verbs' own code. A person whose
	// token cannot be read is said here and left unbound, so the page goes on
	// reading and refuses that person's acts with the reason.
	actor := newDashboardActor(ctx, *configPath, stderr)
	server.SetActor(actor)
	server.SetThreads(dashboardThreads{configPath: *configPath})
	// While the state is being moved to the new home, every act is refused
	// with a message saying so; the pages go on reading.
	if moving, err := runstate.NewMovingStore(stateRoot); err == nil {
		server.SetMoving(func() (string, bool, error) {
			record, underway, err := moving.Underway()
			return record.Says(), underway, err
		})
	}
	server.HideSummary(resolved.Config.Services.Dashboard.HideSummary)
	var url, readyURL, machineSecret string
	var machinePort int
	switch {
	case supervised && serve.ServesOwn():
		url, err = server.ListenSharedOn(bind, *port)
	case !supervised:
		url, err = server.Listen(*port)
	}
	// Serving its own page, the supervisor confirms it with the shared token on
	// a readiness port of its own. Serving the one dashboard alone, it has no
	// shared token to confirm with, and is confirmed on the one dashboard's port
	// with the secret instead (docs/designs/one-dashboard.md, section 5).
	bySecret := supervised && !serve.ServesOwn()
	if err == nil && supervised && !bySecret {
		readyURL, err = server.ListenReadiness()
	}
	// The port for the one dashboard is one the operating system chooses on
	// 127.0.0.1, told to no browser, and its secret is made here, at this
	// start, and published beside the token before the dashboard is recorded,
	// so a recorded port always has its secret beside it.
	var machineReceipt runstate.DashboardTokenReceipt
	var secretProblem string
	if err == nil && serve.ServesMachine() {
		machinePort, machineSecret, err = server.ListenMachine()
		if err == nil {
			var publishErr error
			// A secret that cannot be published safely is the file owner's to
			// settle, as an unsafe token is: the dashboard records why and serves
			// nothing, and the supervisor leaves it down rather than trying again.
			if machineReceipt, publishErr = records.PublishMachineSecret(machineSecret); publishErr != nil {
				secretProblem = publishErr.Error()
				fmt.Fprintf(stderr, "the one dashboard's secret could not be published: %v\n", publishErr)
			}
		}
	}
	if err == nil && bySecret {
		server.ConfirmBySecret()
		readyURL = fmt.Sprintf("http://127.0.0.1:%d/", machinePort)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer func() {
		if err := records.WithdrawToken(machineReceipt); err != nil {
			fmt.Fprintf(stderr, "the one dashboard's secret %s could not be removed: %v\n", records.MachineSecretPath(), err)
		}
	}()
	// Who it accepts, read now and again every dashboardAccessEvery for as long
	// as it serves, so a person bound or a token stored after it started is
	// accepted without a restart, and one taken away is refused.
	access := &dashboardAccess{configPath: *configPath, stores: stores, productID: productID, source: source, supervised: supervised}
	reading := access.applyConfig(ctx, server, resolved.Config)

	access.changed(reading)
	if !supervised {
		if *startID, err = runstate.NewDashboardStartID(); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	build := buildinfo.Commit()
	server.Identify(*startID, build)
	// Serving the one dashboard alone, it has no port of its own, and its record
	// names the one dashboard's port as the one it serves on, with no address a
	// browser is pointed at.
	instancePort := server.Port()
	if instancePort == 0 {
		instancePort = machinePort
	}
	instance := runstate.DashboardInstance{
		StartID:   *startID,
		PID:       os.Getpid(),
		Build:     build,
		StartedAt: time.Now().UTC(),
		URL:       url,
		Port:      instancePort,
		ReadyURL:  readyURL,
		// Zero where it does not serve the one dashboard.
		MachinePort:   machinePort,
		ReadyBySecret: bySecret,
		SecretProblem: secretProblem,
		Supervised:    supervised,
		// What it could not apply of who it accepts, kept current as it re-reads.
		AccessProblems: reading.problems,
	}
	// Serving the one dashboard alone, it publishes no shared token: nothing
	// reads one, and keeping a credential nothing uses on disk is what that
	// setting exists to end.
	receipt, published := runstate.DashboardTokenReceipt{}, false
	if !bySecret {
		receipt, published = publishDashboardToken(records, source, server, supervised, &instance, stderr)
	}
	// The record is rewritten as the dashboard becomes ready and as what it
	// could not apply changes, which happen on two goroutines.
	var recording sync.Mutex
	if supervised {
		server.Supervise(*startID, build, func() {
			recording.Lock()
			defer recording.Unlock()
			instance.ReadyAt = time.Now().UTC()
			if err := records.Update(instance); err != nil {
				fmt.Fprintf(stderr, "the dashboard is ready and could not record that it is: %v\n", err)
			}
		})
		if problem := instance.Unsafe(); problem != "" {
			server.Block(problem)
		}
	} else {
		instance.ReadyAt = instance.StartedAt
	}
	lease, err := records.Register(instance)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer func() {
		// A clean stop takes the token file with it, where it is still the one
		// this dashboard published, and then its own record.
		if err := records.WithdrawToken(receipt); err != nil {
			fmt.Fprintf(stderr, "the token file %s could not be removed: %v\n", records.TokenPath(), err)
		}
		if err := records.Unregister(lease, *startID); err != nil {
			fmt.Fprintf(stderr, "the dashboard's record could not be removed: %v\n", err)
		}
	}()

	// Messages from document pages that a dashboard before this one accepted and
	// did not send are sent from here on.
	go actor.keepSending()

	if serve.ServesOwn() {
		fmt.Fprintf(stdout, "dashboard for %s serving at %s\n", productID, url)
	} else {
		fmt.Fprintf(stdout, "dashboard for %s serving the one dashboard alone, as services.dashboard.serve is %q, and no page of its own\n", productID, serve)
	}
	if machinePort > 0 {
		fmt.Fprintf(stdout, "it serves the one dashboard on a loopback port no browser is told, answering only the secret it made at this start, which is in %s; `yoyo dashboard address --json` gives both\n", records.MachineSecretPath())
	} else if configured := resolved.Config.Services.Dashboard.EffectiveServe(); configured.ServesMachine() && !supervised {
		fmt.Fprintf(stdout, "services.dashboard.serve is %q, and only the dashboard the product's supervisor starts serves the one dashboard; this one serves its own page alone\n", configured)
	}
	if source != resolved.Config.Services.Dashboard.Token {
		fmt.Fprintf(stdout, "it serves the one dashboard alone, so it neither reads nor needs the token services.dashboard.token keeps in the %s\n", resolved.Config.Services.Dashboard.Token)
	}
	if supervised {
		// Its output goes to a log, so it says where the token is and never what.
		if bySecret {
			fmt.Fprintf(stdout, "started by the product's supervisor as %s; it serves its health answer alone until the supervisor confirms it with the one dashboard's secret, and publishes no shared token\n", *startID)
		} else {
			fmt.Fprintf(stdout, "started by the product's supervisor as %s; it serves its health answer alone until the supervisor confirms it with its token\n", *startID)
		}
		if published {
			fmt.Fprintf(stdout, "the token is in %s, readable by its owner alone, and `yoyo dashboard token` prints it for a person\n", records.TokenPath())
		}
		if source != config.DashboardTokenGenerated {
			fmt.Fprintln(stdout, announcement[0])
		}
	} else {
		for _, line := range announcement {
			fmt.Fprintln(stdout, line)
		}
	}
	// Who may act from the page is said either way: it names where each
	// person's token is read from and never the token.
	for _, line := range reading.lines {
		fmt.Fprintln(stdout, line)
	}
	fmt.Fprintf(stdout, "who it accepts is read again every %s, so a person bound or a token stored, changed, or removed is applied without a restart\n", dashboardAccessEvery)
	// The re-reading stops before the record is removed, however the dashboard
	// stops, so nothing writes the record of a dashboard that has gone.
	watching, stopWatching := context.WithCancel(ctx)
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		access.watch(watching, server, stdout, func(problems []string) {
			recording.Lock()
			defer recording.Unlock()
			instance.AccessProblems = problems
			if err := records.Update(instance); err != nil {
				fmt.Fprintf(stderr, "the dashboard could not record what it could not apply of who it accepts: %v\n", err)
			}
		})
	}()
	defer func() {
		stopWatching()
		<-watched
	}()
	if !supervised {
		if published {
			fmt.Fprintf(stdout, "it is also in %s while this dashboard runs, and `yoyo dashboard token` prints it\n", records.TokenPath())
		}
	}

	if err := server.Serve(ctx); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "dashboard stopped")
	return 0
}

// dashboardTokenSourceFor is where a dashboard's shared token comes from.
// A dashboard the supervisor starts serving the one dashboard alone has no
// page of its own and publishes no shared token, so nothing would use a
// stored one: it neither reads nor requires the token services.dashboard.token
// names, and makes one of its own that no request is ever asked for, so an
// empty or missing store cannot stop it starting
// (docs/designs/one-dashboard.md, section 5). Serving its own page, or both,
// it reads the configured store exactly as it always has.
func dashboardTokenSourceFor(configured config.DashboardTokenSource, supervised bool, serve config.DashboardServe) config.DashboardTokenSource {
	if supervised && !serve.ServesOwn() {
		return config.DashboardTokenGenerated
	}
	return configured
}

// publishDashboardToken writes a generated token to the token file, which is
// what lets a person read it from a dashboard whose output goes to a log. A
// configured token is never written there. A dashboard started by hand
// publishes only where no supervised dashboard is serving, so the file goes on
// holding the product's dashboard's token; its own is on its terminal. A
// supervised dashboard that could not publish it safely records why, and is
// held to serving nothing (dashboardchild.go).
func publishDashboardToken(records *runstate.DashboardStore, source config.DashboardTokenSource, server *dashboard.Server, supervised bool, instance *runstate.DashboardInstance, stderr io.Writer) (runstate.DashboardTokenReceipt, bool) {
	if source != config.DashboardTokenGenerated {
		return runstate.DashboardTokenReceipt{}, false
	}
	if !supervised && supervisedDashboardServing(records) {
		fmt.Fprintf(stderr, "the product's supervised dashboard is serving and its token is the one in %s, so this dashboard's token is printed here and not written there\n", records.TokenPath())
		return runstate.DashboardTokenReceipt{}, false
	}
	receipt, err := records.PublishToken(server.Token())
	if err != nil {
		instance.TokenProblem = err.Error()
		fmt.Fprintf(stderr, "the token could not be published: %v\n", err)
		return runstate.DashboardTokenReceipt{}, false
	}
	instance.TokenPublished = true
	return receipt, true
}

// supervisedDashboardServing reports whether the dashboard the supervisor last
// started is still serving.
func supervisedDashboardServing(records *runstate.DashboardStore) bool {
	start, found, err := records.Start()
	if err != nil || !found {
		return false
	}
	look, found, err := records.Instance(start.StartID)
	return err == nil && found && look.Live && look.Instance.Supervised
}

// printDashboardToken is `yoyo dashboard token`: the token the product's
// dashboard generated and published, printed for a person. It is refused to a
// process the harness launched for a role, and it prints nothing for a token
// the configuration supplies, which the person stored themselves and whose
// store it names instead.
func printDashboardToken(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("dashboard token", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "dashboard token does not accept positional arguments")
		return 2
	}
	if err := refusedToAgentProcess("yoyo dashboard token", "reading the dashboard's token is a person's"); err != nil {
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
	productID := resolved.Config.Product.ID
	if source := resolved.Config.Services.Dashboard.Token; source != config.DashboardTokenGenerated {
		where := "the file " + dashboard.TokenFile(stateRoot, productID)
		if source == config.DashboardTokenKeychain {
			where = "the file " + runstate.HarnessSecretFile(stateRoot, dashboard.TokenSecret(productID))
		}
		fmt.Fprintf(stderr, "services.dashboard.token is %q, so the dashboard serves the token stored in %s, which this command does not print\n", source, where)
		return 1
	}
	records, err := runstate.NewDashboardStore(stateRoot, productID)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	token, err := records.ReadToken()
	if err != nil {
		fmt.Fprintln(stderr, err)
		if errors.Is(err, runstate.ErrNoDashboardToken) {
			fmt.Fprintln(stderr, "no dashboard is serving a generated token for this product; `yoyo start` starts the product's, and `yoyo status` says how it stands")
		}
		return 1
	}
	fmt.Fprintln(stdout, token)
	return 0
}

// dashboardTokenStores is where a supplied token is read from on this machine:
// for `keychain`, the token's file in the services folder under the name its
// keychain entry had in earlier builds (runstate.HarnessSecrets), and for
// `file`, the file in the dashboard's folder there.
func dashboardTokenStores(stateRoot string) dashboard.TokenStores {
	return dashboard.TokenStores{Platform: runtime.GOOS, StateRoot: stateRoot, Keychain: runstate.SecretFiles{Root: stateRoot}}
}

// dashboardHeaderLine is said whichever way the token came, because it is
// about how the token is presented rather than where it came from.
const dashboardHeaderLine = "the page asks for the token and keeps it in this browser's local storage for the dashboard's address, shared by its tabs and windows; a tool sends it as `Authorization: Bearer <token>` to /api/standing, /api/summary?since=today or ?since=week, /api/throughput, /api/spend, /api/backlog, /api/work-items, /api/delivery, /api/accomplishment, /api/documents, /api/workflow, /api/items/<work-item-id>, /api/program-managers/<agent>, and /api/session, and a person's own token posts the operator's approve, decline, answer, judgment, and ask to /api/acts/decide and /api/acts/ask"

// dashboardServer makes the server under the token the entry names, and says
// what the command prints about it. Under `generated` the server makes its own
// and the lines carry it, once, because the terminal is the one place it is
// readable; under `keychain` or `file` the token is read from that store and
// the lines say where it was read from and never what it is, so that a
// terminal's scrollback holds nothing that outlives the process. A store that
// does not hold the token is a refusal carrying the command that stores it —
// the command `yoyo doctor` prints under service:dashboard, from the same
// function — rather than a dashboard serving under a token it invented.
func dashboardServer(ctx context.Context, source config.DashboardTokenSource, productID domain.ProductID, stores dashboard.TokenStores, reader dashboard.Reader) (*dashboard.Server, []string, error) {
	if source == config.DashboardTokenGenerated {
		server, err := dashboard.New(string(productID), reader)
		if err != nil {
			return nil, nil, err
		}
		return server, []string{
			"token: " + server.Token(),
			dashboardHeaderLine,
			"a restarted dashboard prints a new one; stop with ctrl-c",
		}, nil
	}
	supplied, err := stores.Read(ctx, source, productID)
	if err != nil {
		return nil, nil, err
	}
	server, err := dashboard.NewWithToken(string(productID), reader, supplied.Value)
	if err != nil {
		return nil, nil, err
	}
	return server, []string{
		fmt.Sprintf("the token was read from %s, as services.dashboard.token names, and is not printed", supplied.Origin),
		dashboardHeaderLine,
		"it outlives a restart: a restarted dashboard reads the same one; stop with ctrl-c",
	}, nil
}

// dashboardReader is the read model as the dashboard is handed it, over the
// same records and the same wiring `yoyo status` reads: the four lines are one
// derivation, and a dashboard that assembled its own would be the second
// surface the read model exists to prevent.
type dashboardReader struct {
	configPath string
	// checkLaunches keeps what each finished run's event log said about its
	// heavy checks between the delivery readings, which are taken every
	// minute (readmodel.CheckLaunchMemo). Nil reads every log every time.
	checkLaunches *readmodel.CheckLaunchMemo
	// kept is what the standing, built every ten seconds, keeps of the run
	// records, the sweep log and the cost log between its builds
	// (readmodel.KeptReadings). Nil reads every record every time.
	kept *readmodel.KeptReadings
	// log is the dashboard's own log, which once an hour at most is told how
	// many run records kept holds whole and how many as stamps
	// (readmodel.KeptReadings.SayHolding). Nil says nothing.
	log io.Writer
}

// ready opens what the reading needs and closes nothing else: the configuration,
// the state root, and the run store that every other record sits beside. A
// failure here is the state being unreadable, which the verb refuses to start
// on and the read model is refused on afterwards.
func (r dashboardReader) ready() error {
	resolved, err := loadConfiguration(r.configPath)
	if err != nil {
		return err
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		return err
	}
	if _, err := runstate.NewStore(stateRoot, resolved.Config.Product.ID); err != nil {
		return err
	}
	return nil
}

// Standing is the four lines and everything the model carries beside them. What
// a source that could not be read costs is said inside the answer, line by
// line, exactly as the terminal says it; what refuses the whole answer is the
// state being unreadable at all.
func (r dashboardReader) Standing(ctx context.Context) (readmodel.Standing, error) {
	ctx = beads.ForPageRefresh(ctx)
	if err := r.ready(); err != nil {
		return readmodel.Standing{}, err
	}
	standing := readmodel.ReadStanding(ctx, r.kept.Over(standingSources(r.configPath)))
	r.kept.SayHolding(r.log, time.Now())
	return standing, nil
}

// The readers the throughput and the work item are handed are the terminal's
// own stores and client, held here to the model's interfaces so the
// substitution of a second pricing or a second tracker would not compile:
// *runstate.StreamStore is what reportSpend prices `yoyo status --spend` from,
// through its Spend method; *runstate.Store is what `yoyo status` reads each
// run's Outcome from and, through History, what `yoyo status <item>` lists the
// item's runs with; and beads.Client is the one tracker every role reads.
var (
	_ readmodel.Ledger      = (*runstate.StreamStore)(nil)
	_ readmodel.Runs        = (*runstate.Store)(nil)
	_ readmodel.Histories   = (*runstate.Store)(nil)
	_ readmodel.ItemTracker = beads.Client{}
)

// WorkItem is one work item whole — the tracker's own fields, and the run the
// harness last made for it as `yoyo status <item>` lists it — for the card the
// page opens on an item. It is read from the same tracker client and the same
// run store the standing is read from, one item at a time, when the card is
// opened: the page never reads the tracker, and this is the projection it reads
// instead.
func (r dashboardReader) WorkItem(ctx context.Context, id string) (readmodel.WorkItem, error) {
	ctx = beads.ForPageRefresh(ctx)
	if err := r.ready(); err != nil {
		return readmodel.WorkItem{}, err
	}
	sources, err := workItemSources(r.configPath)
	if err != nil {
		return readmodel.WorkItem{}, err
	}
	return readmodel.ReadWorkItem(ctx, sources, id)
}

// ProgramManagerReport is one program manager instance and its current lane
// report, for the card the page opens on the report. It is read from the same
// sources the standing is, through the instance's one query, so the card and
// the standing's line for the instance — and `yoyo status` — cannot disagree
// about its status.
func (r dashboardReader) ProgramManagerReport(ctx context.Context, agent string) (readmodel.ProgramManagerReport, error) {
	if err := r.ready(); err != nil {
		return readmodel.ProgramManagerReport{}, err
	}
	return readmodel.ReadProgramManagerReport(standingSources(r.configPath), agent)
}

// Backlog is every work item the tracker holds, open and closed, for the
// backlog page. It is read from the same sources the standing is, through the
// queue derivation the standing's not-startable line is worded from, so the page
// and `yoyo status` cannot disagree about whether an item is ready.
func (r dashboardReader) Backlog(ctx context.Context) (readmodel.Backlog, error) {
	ctx = beads.ForPageRefresh(ctx)
	if err := r.ready(); err != nil {
		return readmodel.Backlog{}, err
	}
	return readmodel.ReadBacklog(ctx, standingSources(r.configPath)), nil
}

// DesignDocuments is every document that covers code and where it stands
// against the target branch, for the Design Documents page. It is read from
// the same documents and the same repository `yoyo document behind` reads, so
// the page and the command cannot disagree. The configuration is read afresh
// each time, so a changed editor is used at the next reading.
func (r dashboardReader) DesignDocuments(ctx context.Context) (readmodel.DesignDocuments, error) {
	ctx = beads.ForPageRefresh(ctx)
	resolved, err := loadConfiguration(r.configPath)
	if err != nil {
		return readmodel.DesignDocuments{}, err
	}
	loaded, err := loadDocumentMap(r.configPath)
	if err != nil {
		return readmodel.DesignDocuments{}, err
	}
	loaded = loaded.withMarks(ctx)
	sources := readmodel.DesignDocumentSources{
		MarksProblem: loaded.marksProblem,
		Documents:    func() ([]doccoverage.Document, error) { return loaded.documents, nil },
		MarkRefused:  loaded.markRefused,
		Checks:       func() (map[string]doccoverage.CheckResult, error) { return loaded.checks, nil },
		Git:          loaded.git,
		// Code no part description covers is due a part description, and is
		// counted on the same list.
		CodeFolders:   loaded.codeFolders,
		DocumentHomes: loaded.homes,
		Editor:        resolved.Config.Services.Dashboard.Editor,
		Remote:        resolved.Config.Execution.Remote,
		Budget:        loaded.budget,
		UpkeepRoom:    loaded.upkeepRoom,
		// The page draws the document tree, and says which documents due can
		// be worked now by the open epics `yoyo document due` reads.
		Tree:  true,
		Scope: documentDueScope(loaded.configPath),
	}
	// A state root that cannot be resolved costs the Open links, which the
	// reading says, and nothing else.
	if stateRoot, err := productStateRoot(resolved); err == nil {
		sources.StateRoot = stateRoot
		product := resolved.Config.Product.ID
		sources.Held = func() ([]readmodel.HeldDocument, error) { return readmodel.ReadHeldDocuments(stateRoot, product) }
		// Each document's stage is read from the revisions the roles'
		// conversations keep waiting, less those the documents as the checkout
		// holds them show have landed.
		sources.Conversations = func() ([]runstate.Conversation, error) {
			store, err := runstate.NewConversationStore(stateRoot, product)
			if err != nil {
				return nil, err
			}
			return store.Recorded()
		}
		sources.Landed = loaded.artifacts.Find
		if repository, err := resolvePath(config.ProjectDirectory(resolved.Path), resolved.Config.Product.Repository); err == nil {
			sources.Confirmations = documentConfirmations(repository, resolved.Config)
		}
	}
	return readmodel.ReadDesignDocuments(ctx, sources)
}

// DocumentText is one file as the target branch holds it at commit, read from
// the repository's Git objects rather than its checkout, for the dashboard's
// page for one document.
func (r dashboardReader) DocumentText(ctx context.Context, commit, path string) ([]byte, error) {
	git, err := r.repositoryGit()
	if err != nil {
		return nil, err
	}
	return git.Show(ctx, commit, path)
}

// DocumentLandings is the changes to one file that landed on the target branch
// up to commit, for the same page's Changes view.
func (r dashboardReader) DocumentLandings(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error) {
	git, err := r.repositoryGit()
	if err != nil {
		return nil, err
	}
	return git.Landings(ctx, commit, path, limit)
}

// WaitingOverlaps is the changes to one document no branch holds yet, and the
// open work they overlap, by the check a role's pass is handed
// (orchestrator.AllDocumentOverlaps). The tracker is listed only where a change
// waits.
func (r dashboardReader) WaitingOverlaps(ctx context.Context, document string) (readmodel.WaitingOverlaps, error) {
	ctx = beads.ForPageRefresh(ctx)
	waiting, err := r.waitingChanges(document)
	if err != nil {
		return readmodel.WaitingOverlaps{}, err
	}
	overlaps, err := waitingOverlaps(ctx, document, waiting.writes, chatTracker(execution.OSProcessRunner{}, waiting.repository))
	if waiting.proposedUnread != nil {
		overlaps.ChangesProblem = waiting.proposedUnread.Error()
	}
	overlaps.Changes = append(overlaps.Changes, waiting.proposed...)
	return overlaps, err
}

// WaitingChanges is the same changes without the work they overlap, so the
// tracker is not read. What could be read comes back beside an error.
func (r dashboardReader) WaitingChanges(_ context.Context, document string) ([]readmodel.WaitingChange, error) {
	waiting, err := r.waitingChanges(document)
	if err != nil {
		return nil, err
	}
	return append(waitingRevisions(document, waiting.writes), waiting.proposed...), waiting.proposedUnread
}

// documentsWaiting is every document no branch holds yet, as every role's
// conversation keeps them, and the changes proposed to one document, or why
// those could not be read.
type documentsWaiting struct {
	repository     string
	writes         []runstate.PendingWrite
	proposed       []readmodel.WaitingChange
	proposedUnread error
}

func (r dashboardReader) waitingChanges(document string) (documentsWaiting, error) {
	resolved, err := loadConfiguration(r.configPath)
	if err != nil {
		return documentsWaiting{}, err
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		return documentsWaiting{}, err
	}
	waiting := documentsWaiting{}
	if waiting.repository, err = resolvePath(config.ProjectDirectory(resolved.Path), resolved.Config.Product.Repository); err != nil {
		return documentsWaiting{}, err
	}
	store, err := runstate.NewConversationStore(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		return documentsWaiting{}, err
	}
	if waiting.writes, err = (unpublishedDocuments{store: store, landed: artifactStore(waiting.repository, resolved.Config.Product)}).Unpublished(); err != nil {
		return documentsWaiting{}, err
	}
	var records []amendment.Record
	proposals, unread := runstate.NewAmendmentStore(stateRoot, resolved.Config.Product.ID)
	if unread == nil {
		records, unread = proposals.List()
	}
	waiting.proposed, waiting.proposedUnread = proposedChanges(document, records, waiting.writes), unread
	return waiting, nil
}

// WorkItemTitles is every work item's title as the tracker holds it now.
func (r dashboardReader) WorkItemTitles(ctx context.Context) (*readmodel.WorkItemTitles, error) {
	ctx = beads.ForPageRefresh(ctx)
	return readmodel.ReadWorkItemTitles(ctx, standingSources(r.configPath))
}

// WorkflowPicture is the reading `yoyo workflow draw` draws, for the dashboard's
// Workflow page.
func (r dashboardReader) WorkflowPicture(context.Context) (readmodel.WorkflowPicture, error) {
	return readWorkflowPicture(r.configPath)
}

// DeliveryRecords is the tracker, the epics the operator named, the recorded
// goals, the merge queues and the merge commits, each read when it is asked for.
func (r dashboardReader) DeliveryRecords() readmodel.DeliveryRecords {
	sources := sync.OnceValue(func() readmodel.Sources { return standingSources(r.configPath) })
	return readmodel.DeliveryRecords{
		Items: func(ctx context.Context) ([]beads.WorkItem, error) {
			return readmodel.ReadEveryWorkItem(beads.ForPageRefresh(ctx), sources())
		},
		Epics: func() ([]readmodel.EpicItems, error) {
			if sources().Epics == nil {
				return nil, errors.New("the epics could not be read: the state root could not be resolved")
			}
			return readmodel.NamedEpicItems(sources().Epics)
		},
		Goals: func() (goal.Set, error) {
			resolved, err := loadConfiguration(r.configPath)
			if err != nil {
				return goal.Set{}, err
			}
			repository, err := resolvePath(config.ProjectDirectory(resolved.Path), resolved.Config.Product.Repository)
			if err != nil {
				return goal.Set{}, fmt.Errorf("resolve product repository: %w", err)
			}
			return loadGoals(repository, resolved.Config.Product)
		},
		Queues: func() (readmodel.MergeQueues, error) {
			if sources().MergeQueues == nil {
				return nil, errors.New("the merge queues' records could not be opened")
			}
			return sources().MergeQueues, nil
		},
		Merges: func(ctx context.Context, commit string, limit int) ([]doccoverage.Merge, int, error) {
			git, err := r.repositoryGit()
			if err != nil {
				return nil, 0, err
			}
			return git.Merges(ctx, commit, limit)
		},
	}
}

// VerificationRecords is the recorded checks on main and the checks the
// configuration declares for it, the record of document checks with the
// judgments and observations in it, the reviewer's approvals, and the target
// branch's history, each read when it is asked for.
func (r dashboardReader) VerificationRecords() readmodel.VerificationRecords {
	approvals := passageApprovals(func() readmodel.Sources { return standingSources(r.configPath) })
	return readmodel.VerificationRecords{
		MainChecks: func() (readmodel.RecordedMainChecks, error) {
			resolved, err := loadConfiguration(r.configPath)
			if err != nil {
				return readmodel.RecordedMainChecks{}, err
			}
			recorded := readmodel.RecordedMainChecks{Here: resolved.Config.MainChecks, Forge: resolved.Config.MainForgeChecks}
			stateRoot, err := productStateRoot(resolved)
			if err != nil {
				return recorded, err
			}
			store, err := runstate.NewMainCheckStore(stateRoot, resolved.Config.Product.ID)
			if err != nil {
				return recorded, err
			}
			recorded.Runs, err = store.List()
			return recorded, err
		},
		AtOrAfter: func(ctx context.Context, given, commit string) (bool, error) {
			git, err := r.repositoryGit()
			if err != nil {
				return false, err
			}
			return git.OnBranch(ctx, given, commit)
		},
		DocumentChecks: func() (map[string]doccoverage.CheckResult, error) {
			resolved, err := loadConfiguration(r.configPath)
			if err != nil {
				return nil, err
			}
			stateRoot, err := productStateRoot(resolved)
			if err != nil {
				return nil, err
			}
			return latestDocumentChecks(resolved, stateRoot, nil)
		},
		Results: func() ([]doccheck.EvidenceResult, error) { return evidenceResults(r.configPath) },
		Approvals: func(ctx context.Context, passage goal.ServedPassage) ([]readmodel.PassageApproval, error) {
			return approvals(beads.ForPageRefresh(ctx), passage)
		},
	}
}

// waitingOverlaps is WaitingOverlaps over the writes and the tracker it reads.
func waitingOverlaps(ctx context.Context, document string, writes []runstate.PendingWrite, tracker orchestrator.RecurringOpenWork) (readmodel.WaitingOverlaps, error) {
	writes = writesTo(document, writes)
	found := readmodel.WaitingOverlaps{Waiting: len(writes), Changes: waitingRevisions(document, writes)}
	if len(writes) == 0 {
		return found, nil
	}
	var err error
	found.Work, err = orchestrator.OverlappedByWrite(ctx, tracker, writes...)
	return found, err
}

func writesTo(document string, writes []runstate.PendingWrite) []runstate.PendingWrite {
	var to []runstate.PendingWrite
	for _, write := range writes {
		if strings.TrimSpace(write.Artifact) == document {
			to = append(to, write)
		}
	}
	return to
}

func waitingRevisions(document string, writes []runstate.PendingWrite) []readmodel.WaitingChange {
	var changes []readmodel.WaitingChange
	for _, write := range writesTo(document, writes) {
		owner, _ := artifact.Owner(artifact.Kind(cmp.Or(write.DocumentKind, write.Kind)))
		changes = append(changes, readmodel.WaitingRevision(write, owner.Title()))
	}
	return changes
}

// proposedChanges is each proposed change to one document, undecided or
// approved, that no waiting write is already carrying into it.
func proposedChanges(document string, records []amendment.Record, writes []runstate.PendingWrite) []readmodel.WaitingChange {
	waiting := amendment.Pending(records)
	for _, approved := range amendment.Unlanded(records) {
		waiting = append(waiting, approved.Proposal)
	}
	var changes []readmodel.WaitingChange
	for _, proposal := range waiting {
		carried := slices.ContainsFunc(writes, func(write runstate.PendingWrite) bool { return slices.Contains(write.Carries, proposal.ID) })
		if proposal.Artifact == document && !carried {
			changes = append(changes, readmodel.WaitingChange{ID: proposal.ID, By: proposal.Role.Title(), At: proposal.RaisedAt,
				Impact: proposal.Impact, Text: proposal.Change, Why: proposal.Why})
		}
	}
	return changes
}

// repositoryGit reads the product's repository, as configured now.
func (r dashboardReader) repositoryGit() (doccoverage.Git, error) {
	resolved, err := loadConfiguration(r.configPath)
	if err != nil {
		return doccoverage.Git{}, err
	}
	repository, err := resolvePath(config.ProjectDirectory(resolved.Path), resolved.Config.Product.Repository)
	if err != nil {
		return doccoverage.Git{}, fmt.Errorf("resolve product repository: %w", err)
	}
	return doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository}, nil
}

// workItemSources opens the tracker and the run store one work item is read
// from. The tracker not resolving refuses the reading, because the item is the
// tracker's; the state root not resolving or the run store not opening costs
// the run beside it, and the reading says which under run_problem, as the
// throughput's runs_problem does.
func workItemSources(configPath string) (readmodel.WorkItemSources, error) {
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		return readmodel.WorkItemSources{}, err
	}
	repository, err := resolvePath(config.ProjectDirectory(resolved.Path), resolved.Config.Product.Repository)
	if err != nil {
		return readmodel.WorkItemSources{}, fmt.Errorf("resolve product repository: %w", err)
	}
	tracker := beads.Client{Runner: execution.OSProcessRunner{}, Dir: repository}
	sources := readmodel.WorkItemSources{
		Tracker:        tracker,
		Items:          tracker,
		TrackerTimeout: chatTrackerTimeout,
		Configured:     configuredRouting(resolved),
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		sources.RunsProblem = fmt.Sprintf("the state root could not be resolved: %v", err)
		return sources, nil
	}
	if store, err := runstate.NewStore(stateRoot, resolved.Config.Product.ID); err != nil {
		sources.RunsProblem = err.Error()
	} else {
		sources.Runs = store
		sources.Gates = store
		// The repository, so the card says what a finished run left from a look
		// rather than from the run's removal flags.
		sources.Remains = standingRemains(resolved)
		// The recurring passes, so the card says when a pass last considered
		// an item waiting in a role's conversation.
		sources.Passes = store.Sweeps()
	}
	return sources, nil
}

// Throughput is what landed over the model's two windows.
// readmodel.ReadThroughput derives nothing of its own about endings: it
// classifies each run by runstate.State.Outcome, the word `yoyo status` prints
// for it. So a figure on the page is a figure the terminal prints.
func (r dashboardReader) Throughput(ctx context.Context) (readmodel.Throughput, error) {
	ctx = beads.ForPageRefresh(ctx)
	if err := r.ready(); err != nil {
		return readmodel.Throughput{}, err
	}
	stateRoot, productID, err := r.stateRoot()
	if err != nil {
		return readmodel.Throughput{}, err
	}
	reading := readmodel.ReadThroughput(ctx, throughputSources(stateRoot, productID))
	if err := reading.Unread(); err != nil {
		return readmodel.Throughput{}, err
	}
	// The landed items are named from the tracker as the reading is made, as
	// every item the page shows is; a tracker that cannot be listed marks them.
	readmodel.Step(ctx, "naming the landed items from the tracker")
	titles, _ := readmodel.ReadWorkItemTitles(ctx, standingSources(r.configPath))
	reading.NameWorkItems(titles)
	return reading, nil
}

// Spend is what the harness spent over the last twenty-four hours and the last
// seven local days, and what each of the last thirty days cost.
// readmodel.ReadSpend derives nothing of its own about money: it calls
// (*runstate.StreamStore).Spend once — the one call
// internal/cli/statusstream.go's reportSpend makes to price
// `yoyo status --spend` — and adds the rows up by runstate.SpendTotals, the
// summation the terminal prints its own total and split from. So a figure on
// the page is a figure the terminal prints, and the two cannot disagree about
// what the last week cost.
func (r dashboardReader) Spend(ctx context.Context) (readmodel.Spend, error) {
	if err := r.ready(); err != nil {
		return readmodel.Spend{}, err
	}
	stateRoot, productID, err := r.stateRoot()
	if err != nil {
		return readmodel.Spend{}, err
	}
	reading := readmodel.ReadSpend(ctx, spendSources(stateRoot, productID))
	return reading, reading.Unread()
}

// Accomplishment is what the spend of the current week and the three before it
// accomplished. readmodel.ReadAccomplishment is the one reading `yoyo status
// --spend --from` prints, read here over its default range from the same
// stores (accomplishmentSources), so the page and the terminal cannot disagree
// about what a pass led to.
func (r dashboardReader) Accomplishment(ctx context.Context) (readmodel.Accomplishment, error) {
	ctx = beads.ForPageRefresh(ctx)
	if err := r.ready(); err != nil {
		return readmodel.Accomplishment{}, err
	}
	stateRoot, productID, err := r.stateRoot()
	if err != nil {
		return readmodel.Accomplishment{}, err
	}
	reading := readmodel.ReadAccomplishment(ctx, accomplishmentSources(r.configPath, stateRoot, productID), readmodel.AccomplishmentRange{})
	return reading, reading.Unread()
}

// Delivery is the factory's delivery measures, day by day and week by week in
// the operator's local zone (operatorZone). readmodel.ReadDelivery counts a merge exactly where the
// throughput counts a landing, and the hand steps per change by
// readmodel.CountInterventions, the count `yoyo intervention` prints.
func (r dashboardReader) Delivery(ctx context.Context) (readmodel.Delivery, error) {
	ctx = beads.ForPageRefresh(ctx)
	if err := r.ready(); err != nil {
		return readmodel.Delivery{}, err
	}
	resolved, err := loadConfiguration(r.configPath)
	if err != nil {
		return readmodel.Delivery{}, err
	}
	sources := deliverySources(resolved)
	sources.CheckLaunches = r.checkLaunches
	reading := readmodel.ReadDelivery(ctx, sources)
	return reading, reading.Unread()
}

// deliverySources opens every record the delivery measures are read from. A
// store that will not open costs the measures read from it, and the reason
// travels with the gap.
//
// The days and weeks are counted in the operator's local zone (operatorZone),
// which the delivery page names. The tracker is told the zone its writers ran
// bd in, which is a different question: this repository's are in
// Pacific time, and a dependency stamp bd wrote in a writer's wall clock is
// corrected in that zone rather than in whichever zone the dashboard happens to
// run in (beads.Client.WriterZone). No delivery measure is read from a
// dependency stamp: the listing is usually read out of the shared reading,
// which another status reading's client may have made without the zone.
func deliverySources(resolved config.Resolved) readmodel.DeliverySources {
	zone := readmodel.DeliveryZone()
	sources := readmodel.DeliverySources{TrackerTimeout: chatTrackerTimeout, Zone: operatorZone(), HeavyChecks: resolved.Config.Execution.HeavyChecks}
	roots, err := resolveRoots(resolved)
	if err != nil {
		problem := fmt.Sprintf("the product's directories could not be resolved: %v", err)
		sources.TrackerProblem, sources.RunsProblem, sources.UsageProblem = problem, problem, problem
		sources.HandStepsProblem, sources.PassesProblem, sources.StallsProblem = problem, problem, problem
		sources.FactoryStallsProblem, sources.RevertsProblem = problem, problem
		return sources
	}
	productID := resolved.Config.Product.ID
	sources.Tracker = beads.Client{Runner: execution.OSProcessRunner{}, Dir: roots.repository, WriterZone: zone}
	// The one reading of the tracker every status reading on the machine
	// shares, so the delivery measures do not hold the tracker's store for a
	// listing of every item of their own (runstate, trackerreading.go).
	if store, err := runstate.NewTrackerReadingStore(roots.stateRoot, productID); err == nil {
		sources.TrackerReadings = store
	}
	if worktrees, err := gitworktree.New(gitworktree.Options{
		Runner:         execution.OSProcessRunner{},
		RepositoryRoot: roots.repository,
		WorktreeRoot:   roots.worktreeRoot,
		Remote:         resolved.Config.Execution.Remote,
	}); err != nil {
		sources.RevertsProblem = err.Error()
	} else {
		sources.Reverts = worktrees
	}
	if store, err := runstate.NewStore(roots.stateRoot, productID); err != nil {
		sources.RunsProblem, sources.PassesProblem = err.Error(), err.Error()
	} else {
		sources.Runs = store
		sources.Passes = store.Sweeps()
	}
	if store, err := runstate.NewSpendStore(roots.stateRoot, productID); err != nil {
		sources.UsageProblem = err.Error()
	} else {
		sources.Usage = store
	}
	if store, err := runstate.NewInterventionStore(roots.stateRoot, productID); err != nil {
		sources.HandStepsProblem = err.Error()
	} else {
		sources.HandSteps = store
	}
	if store, err := runstate.NewStallStore(roots.stateRoot, productID); err != nil {
		sources.StallsProblem = err.Error()
	} else {
		sources.Stalls = store
	}
	if store, err := runstate.NewFactoryStallStore(roots.stateRoot, productID); err != nil {
		sources.FactoryStallsProblem = err.Error()
	} else {
		sources.FactoryStalls = store
	}
	return sources
}

// stateRoot is the state root and the product the readings are taken over.
// Neither resolving refuses the whole reading, because there is nothing to
// project without them.
func (r dashboardReader) stateRoot() (string, domain.ProductID, error) {
	resolved, err := loadConfiguration(r.configPath)
	if err != nil {
		return "", "", err
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		return "", "", err
	}
	return stateRoot, resolved.Config.Product.ID, nil
}

// throughputSources opens the run store the throughput is read from. It failing
// to open costs the reading its endings, and the reason travels with the gap:
// the reading says "could not be opened: <why>" under runs_problem, which is
// what the page's error state shows, rather than that nothing was wired.
func throughputSources(stateRoot string, productID domain.ProductID) readmodel.ThroughputSources {
	sources := readmodel.ThroughputSources{}
	if store, err := runstate.NewStore(stateRoot, productID); err != nil {
		sources.RunsProblem = err.Error()
	} else {
		sources.Runs = store
	}
	return sources
}

// spendSources opens the stream store the spend is priced from, and carries the
// reason it could not be opened the same way.
func spendSources(stateRoot string, productID domain.ProductID) readmodel.SpendSources {
	sources := readmodel.SpendSources{}
	if store, err := runstate.NewStreamStore(stateRoot, productID); err != nil {
		sources.LedgerProblem = err.Error()
	} else {
		sources.Ledger = store
	}
	if calls, err := runstate.NewSpendStore(stateRoot, productID); err != nil {
		sources.CallsProblem = err.Error()
	} else {
		sources.Calls = calls
	}
	return sources
}

func printDashboardUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo dashboard [options]
       yoyo dashboard token [--config <path>]
       yoyo dashboard address [--config <path>] [--json]

Serves the read model -- the same four lines and capacity state `+"`yoyo status`"+`
reads, what the harness is spending, and what landed -- to a browser on this
machine, at a loopback port, until stopped, as a page of nine sections: what
waits on you, with the step you can take on each; the summary of what landed,
what is moving, what is blocked, and what it cost; the runs and conversations
in flight; where admitted work stands; what waits on a decision somebody else
has to make; the problems -- what is broken, stalled, or degraded, with work
held on provider capacity among them; the spend, with each account's usage;
what finished; and the program managers. The reports not yet handled, the
merge queues, your interventions, and the MCP calls are shown in their places
only where there are any. It prints the URL and, beside it,
where the token every request for the read model has to carry as
`+"`Authorization: Bearer <token>`"+` comes from: with services.dashboard.token at its
`+"`generated`"+` default, the token itself, once, and a restart makes a new one; with
it set to `+"`keychain`"+` or `+"`file`"+`, the token is read from the file
<state root>/services/secrets/yoyo-dashboard.<product id> or the file
<state root>/services/dashboard-<product id>/dashboard.token, both in the harness's
services folder, which no session the harness starts can read; it is never
printed, and the same one serves after a restart. A store that does not hold the token refuses to
start with the command that stores it, the one `+"`yoyo doctor`"+` prints. The page
asks for the token and keeps it in the browser's local storage, scoped to this
port and shared by its tabs and windows, and never in a URL or a cookie. It serves
the read model as JSON behind the token -- the four lines and the capacity state
at /api/standing, the summary of what landed, what is in progress, what is
blocked, what needs you, and what it cost, counted from today or over the last
seven days, at /api/summary?since=today or ?since=week, what landed over today
and the last seven days at /api/throughput, what was spent over the last 24 hours and the last seven local
days with a line for each of the last thirty at /api/spend, the factory's
delivery measures for each of the last thirty days and thirteen weeks in this
machine's time zone at /api/delivery, which the delivery page at /delivery charts, what the spend of the current week and the three before
it accomplished at /api/accomplishment -- the reading `+"`yoyo status --spend --from`"+`
prints, rebuilt every fifteen minutes -- and one work item
whole -- its tracker fields and the run last made for it -- at
/api/items/<work-item-id>, which is what the page's card on an item reads,
and one program manager instance with its current lane report at
/api/program-managers/<agent>, which is what the page's report card reads,
and every work item the tracker holds, open and closed, with when it was filed
and closed, its priority, labels, who does it, whether it is ready or waiting,
and who filed it, at /api/backlog, which the backlog page at /backlog charts,
and every work item with the one state it is in at /api/work-items, which the
page at / lists as its work items, and which /work-items leads to, and the
picture `+"`yoyo workflow draw`"+` draws at /api/workflow, which the Workflow page at
/workflow shows with the steps `+"`yoyo workflow draw run`"+` draws; the page
shells at /, /backlog, /delivery, and /workflow and their own script and style are
static text with nothing of the read model in them, served to the browser before
it has a token. Everything else is refused: a request for the read model with no
token or the wrong one, a Host or Origin that is not the address it bound, and
durable state it cannot read each get a refusal and never part of an answer.

What the attention line names as the operator's and a verb approves or
declines is put to him on the page one at a time, with Approve, Decline, and a
way to ask the role that raised it first. Today that is the documents waiting
for his approval -- the brief, the goals, the non-goals, and the operating
rules -- and the changes proposed to the brief or the goals that the line names
as his. Each decision is recorded exactly as its own verb at the command line records
it: `+"`yoyo amendment approve`"+` or `+"`decline`"+` for a proposed change, and the
conversation's `+"`approve document-...`"+` or `+"`decline document-...`"+` message for a
document. Asking decides nothing. Only a person acts: the token printed or read
above reads only, and the operator -- for now the one person holding own-intent
-- binds a token of their own under operators.<name>.dashboard_token --
`+"`keychain`"+`, the file <state root>/services/secrets/yoyo-dashboard.<product id>.<name>,
or `+"`file`"+`, <state root>/services/dashboard-<product id>/dashboard.<name>.token, which
the dashboard creates with a fresh token where it is not there and never replaces --
and acts only where they hold the grant: own-intent for a document or proposed work, and
decide-amendments for a proposed change, with own-intent beside it for a change
to a document the Lead Product Manager owns. Every other act is refused.

It is a projection. It owns no state, and restarting it changes nothing about
the harness.

With services.dashboard.enabled, `+"`yoyo start`"+` starts it as a part of the product
on services.dashboard.port, and `+"`yoyo stop`"+` stops it. A dashboard the product
starts prints no token: a generated one is written to
<state root>/services/dashboard-<product id>/token, readable by its owner
alone and by no session the harness starts, and the dashboard serves nothing but /api/health until the supervisor has
made a request carrying that token. One started by hand writes the same file
unless the product's dashboard is running.

`+"`yoyo dashboard token`"+` prints the generated token of the dashboard that is
running, for a person; it is refused from a process the harness started for a
role, and prints nothing for a token the configuration names a store for.

With services.dashboard.serve set to `+"`machine`"+` or `+"`both`"+`, the dashboard the
product starts also serves the one dashboard every factory on this machine is
shown through: on a loopback port the operating system chooses and no browser
is told, answering only requests carrying, as their bearer token, the secret it
made at that start, kept beside its token in
<state root>/services/dashboard-<product id>/machine-secret. Under `+"`machine`"+` it
serves no page of its own and publishes no shared token, and the supervisor
confirms it with that secret on that port instead. A name in the X-Yoyodyne-Person header, which only
the one dashboard sets, is believed only beside that secret and acts only for
a person this project's operators settings name, with the grant the decision
needs; the act is recorded as theirs, through the one dashboard.
`+"`yoyo dashboard address --json`"+` gives the port, the secret, the build and when it
started, or why it is not serving the one dashboard; it is refused from a
process the harness started for a role.

Options:
  --config <path>    configuration file (default: the nearest .yoyodyne/config.yaml)
  --port <n>         the loopback port to serve on (default: one the operating system chooses)
  --start-id <id>    the start identity the product's supervisor hands a dashboard it starts`)
}
