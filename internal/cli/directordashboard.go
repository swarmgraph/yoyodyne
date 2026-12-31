package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/machinedash"
	"github.com/mason-bryant/yoyodyne/internal/redeploy"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/slack"
)

// `yoyo director dashboard` serves the one dashboard: one page at one local
// address for every factory the director covers (docs/designs/one-dashboard.md,
// build piece 1), and `yoyo director dashboard token` prints its token for a
// person. Each reading is the director's own, the one `yoyo director status`
// makes, and for the document trees page the one `yoyo director documents
// --json` makes, taken afresh for each request a page makes. A factory's own
// pages, and the operator's acts on them, are forwarded to that factory's own
// dashboard, found through its own `yoyo dashboard address --json`
// (build piece 5); a person's own token is bound under dashboard.people in the
// director's configuration, read as the dashboard starts and again every ten
// seconds while it serves (machinedash.FollowPeople).

func directorDashboard(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "token" {
		return directorDashboardToken(ctx, args[1:], stdout, stderr)
	}
	flags := flag.NewFlagSet("director dashboard", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printDirectorDashboardUsage(stderr) }
	port := flags.Int("port", machinedash.DefaultPort, "the loopback port to serve on; 0 lets the operating system choose")
	bind := flags.String("bind", machinedash.DefaultBind, "the loopback address to serve on")
	launched := flags.Bool("launched", false, "started by its launch agent: print no token, and move onto a new build by exiting for the agent to start it again")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "director dashboard does not accept positional arguments")
		printDirectorDashboardUsage(stderr)
		return 2
	}
	// It prints its token, so a process the harness launched for a role is
	// refused it, as it is the token command.
	if err := refusedToAgentProcess("yoyo director dashboard", "starting the one dashboard prints its token, which is a person's"); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	reader, err := directorReaderFor("yoyo director dashboard")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	home, err := directorHome(ctx, reader)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	token, err := machinedash.NewToken()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	read := func(ctx context.Context) (director.Report, error) { return reader.Status(ctx, director.LoadConfig) }
	documents := func(ctx context.Context) (director.DocumentsReport, error) {
		return reader.Documents(ctx, director.LoadConfig, true)
	}
	server, err := machinedash.New(read, documents, token, time.Local)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	config, err := director.LoadConfig(home)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	moveDirectorKeychainSecrets(ctx, home, config.Dashboard, stdout)
	keychain := directorKeychain(home)
	people, problems := machinedash.ReadPeople(ctx, home, config.Dashboard, keychain, token)
	server.BindPeople(people)
	server.Reach(machinedash.Reaching{Reader: reader, Load: director.LoadConfig})
	address, err := server.Listen(*bind, *port)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	receipt, err := machinedash.PublishToken(home, token)
	if err != nil {
		fmt.Fprintf(stderr, "the one dashboard's token could not be published, so it does not serve: %v\n", err)
		return 1
	}
	defer func() {
		if err := receipt.Withdraw(); err != nil {
			fmt.Fprintf(stderr, "the one dashboard's token file %s could not be removed: %v\n", machinedash.TokenPath(home), err)
		}
	}()
	fmt.Fprintln(stdout, "the one dashboard, for every factory the director covers: "+address)
	// Started by its launch agent, its output goes to a log in the machine
	// home, which is outside the services folder, so the token is not printed.
	if *launched {
		fmt.Fprintf(stdout, "started by its launch agent; the token is in %s and is not printed, and `yoyo director dashboard token` prints it for a person\n", machinedash.TokenPath(home))
	} else {
		fmt.Fprintln(stdout, "token: "+token)
	}
	for _, person := range people {
		fmt.Fprintf(stdout, "%s's own token is bound, and what they ask of a factory carries their name there\n", person.Name)
	}
	for _, problem := range problems {
		fmt.Fprintln(stderr, problem)
	}
	if len(people) == 0 {
		fmt.Fprintln(stdout, "nobody is bound to a token of their own under dashboard.people, so every approve, decline, answer and ask is refused by the factory it reaches")
	}
	fmt.Fprintln(stdout, "dashboard.people is read again every ten seconds, so a person bound there later, or a token stored later, is accepted without a restart")
	fmt.Fprintln(stdout, "the page asks for the token once and keeps it in this browser for this address; `yoyo director dashboard token` prints it again")
	fmt.Fprintln(stdout, "a restarted dashboard makes a new one; stop with ctrl-c")
	serving, stopServing := context.WithCancel(ctx)
	defer stopServing()
	// It ends with the serving, and is waited for so nothing it says comes
	// after the command has returned.
	followed := make(chan struct{})
	defer func() {
		stopServing()
		<-followed
	}()
	go func() {
		defer close(followed)
		server.FollowPeople(serving, machinedash.PeopleInterval, func(ctx context.Context) ([]machinedash.Person, []string, error) {
			return machinedash.ReadBound(ctx, home, keychain, token)
		}, problems, func(line string, problem bool) {
			if problem {
				fmt.Fprintln(stderr, line)
				return
			}
			fmt.Fprintln(stdout, line)
		})
	}()
	moved := make(chan struct{})
	if *launched {
		go followNewBuild(serving, stopServing, moved, stderr)
	}
	if err := server.Serve(serving); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	select {
	case <-moved:
		// Exits unsuccessfully, which is what has its launch agent start it
		// again, from the binary written over this one.
		fmt.Fprintln(stderr, "the one dashboard stopped to take up the build written over it; its launch agent starts it again")
		return 1
	default:
	}
	return 0
}

// directorLoginKeychain is the login keychain a person's own token for the one
// dashboard is moved out of, where an earlier build kept it there; nil off
// macOS. A variable so a test can put its own in place, or none.
var directorLoginKeychain = func() runstate.Keychain {
	if runtime.GOOS != "darwin" {
		return nil
	}
	return slack.Keychain{Runner: execution.OSProcessRunner{}}
}

// moveDirectorKeychainSecrets moves each bound person's token an earlier build
// kept in the login keychain into its file in the machine home's services
// folder, as the one dashboard starts and before it reads them, and says what
// it moved (runstate.MoveFromKeychain).
func moveDirectorKeychainSecrets(ctx context.Context, home string, config director.DashboardConfig, stdout io.Writer) {
	keychain := directorLoginKeychain()
	if keychain == nil || len(config.People) == 0 {
		return
	}
	secrets, err := runstate.NewHarnessSecrets(home)
	if err != nil {
		fmt.Fprintf(stdout, "the tokens earlier builds kept in the login keychain were not moved, because the services folder could not be found: %v\n", err)
		return
	}
	names := make([]string, 0, len(config.People))
	for name := range config.People {
		names = append(names, machinedash.PersonSecret(name))
	}
	sort.Strings(names)
	for _, line := range runstate.DescribeKeychainMoves(runstate.MoveFromKeychain(ctx, keychain, secrets, names)) {
		fmt.Fprintln(stdout, line)
	}
}

// directorKeychain is where a person's own token for the one dashboard is read
// from where their entry names `keychain`: its file in the machine home's
// services folder, where earlier builds used the login keychain
// (runstate.HarnessSecrets). A variable so a test can put its own in place.
var directorKeychain = func(home string) machinedash.SecretReader {
	return runstate.SecretFiles{Root: home}
}

// followNewBuild is how a launched one dashboard moves onto a new build the
// way the watch does: it reads, as often as the watch reads, whether the
// binary it runs from has been written over, and when it has, closes moved
// and stops the serving. Where which binary this is cannot be read, it says so
// once and stays on its build.
func followNewBuild(ctx context.Context, stop context.CancelFunc, moved chan<- struct{}, stderr io.Writer) {
	self, err := directorRunning()
	if err != nil {
		if !errors.Is(err, redeploy.ErrUnsupported) {
			fmt.Fprintf(stderr, "which binary the one dashboard runs from could not be read, so it will not move onto a new build by itself: %v\n", err)
		}
		return
	}
	ticker := time.NewTicker(directorInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if replaced, err := self.Replaced(); err == nil && replaced {
			close(moved)
			stop()
			return
		}
	}
}

func directorDashboardToken(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("director dashboard token", flag.ContinueOnError)
	flags.SetOutput(stderr)
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "director dashboard token does not accept positional arguments")
		return 2
	}
	if err := refusedToAgentProcess("yoyo director dashboard token", "reading the one dashboard's token is a person's"); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	reader, err := directorReaderFor("yoyo director dashboard token")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	home, err := directorHome(ctx, reader)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	token, err := machinedash.ReadToken(home)
	if err != nil {
		fmt.Fprintf(stderr, "%v; `yoyo director dashboard` publishes one as it starts\n", err)
		return 1
	}
	fmt.Fprintln(stdout, token)
	return 0
}

func printDirectorDashboardUsage(writer io.Writer) {
	fmt.Fprintln(writer, strings.TrimSpace(`
Usage: yoyo director dashboard [--port N] [--bind ADDRESS] [--launched]
       yoyo director dashboard token

Serves one page, on this machine only, for every factory the director covers.
A bar at the top of every page holds one menu: All factories first, then each
factory with its state as `+"`yoyo director status`"+` judges it. The All factories
page shows one block per factory: its state, its four status lines in brief as
it prints them, how many decisions wait on you there, when it was read, and a
link to its page. The Document trees page shows every factory's document tree,
each from that factory's own answer to `+"`yoyo director documents --json`"+`, with
the reason where one could not be read, and each document links to that
factory's own page for it. Every factory is read afresh each time a page asks,
every 30 seconds while a page is open, or every five minutes on the Document
trees page, and nothing read is kept.

A factory's own pages open under /factories/<name>/, drawn by that factory's
own dashboard: each request is sent on to the port its
`+"`yoyo dashboard address --json`"+` names, with its secret in place of your token
and, for a person's own token, that person's name. Each has 30 seconds. A
factory whose build does not know that command, or whose dashboard does not
serve the one dashboard, has pages saying so and naming `+"`yoyo dashboard`"+`.

It makes a token at each start, prints it here, and publishes it to
director-dashboard/token under the machine's services folder, where
`+"`yoyo director dashboard token`"+` reads it; that command is refused to a process
the harness launched for a role. The page asks for the token once and sends it
in the Authorization header. The shared token reads every page and acts on
none. A person's own token is bound by name under dashboard.people in the
director's configuration, as `+"`token: keychain`"+` (the file
services/secrets/yoyo-director-dashboard.<name> under the machine home) or `+"`token: file`"+`
(person.<name>.token in the same folder); for now only the operator may be
bound. It reads dashboard.people again every ten seconds while it serves, so
a person bound later, or a token stored later, is accepted without a restart.

options:
  --port N          the loopback port to serve on (default 8760; 0 lets the
                    operating system choose)
  --bind ADDRESS    the loopback address to serve on (default 127.0.0.1); any
                    address that is not loopback is refused
  --launched        how its launch agent starts it: no token is printed, and
                    it exits to be started again when its binary is written
                    over

On macOS `+"`yoyo director start`"+` keeps it running through a launch agent of its
own, from the same binary as the director's watch, and `+"`yoyo director stop`"+`
stops it and removes that agent.`))
}
