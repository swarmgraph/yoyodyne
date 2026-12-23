package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/machinedash"
)

// `yoyo director dashboard` serves the one dashboard: one page at one local
// address for every factory the director covers (docs/designs/one-dashboard.md,
// build piece 1), and `yoyo director dashboard token` prints its token for a
// person. Each reading is the director's own, the one `yoyo director status`
// makes, and for the document trees page the one `yoyo director documents
// --json` makes, taken afresh for each request a page makes.

func directorDashboard(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "token" {
		return directorDashboardToken(ctx, args[1:], stdout, stderr)
	}
	flags := flag.NewFlagSet("director dashboard", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printDirectorDashboardUsage(stderr) }
	port := flags.Int("port", machinedash.DefaultPort, "the loopback port to serve on; 0 lets the operating system choose")
	bind := flags.String("bind", machinedash.DefaultBind, "the loopback address to serve on")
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
	reader, err := newDirectorReader()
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
	fmt.Fprintln(stdout, "token: "+token)
	fmt.Fprintln(stdout, "the page asks for the token once and keeps it in this browser for this address; `yoyo director dashboard token` prints it again")
	fmt.Fprintln(stdout, "a restarted dashboard makes a new one; stop with ctrl-c")
	if err := server.Serve(ctx); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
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
	reader, err := newDirectorReader()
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
Usage: yoyo director dashboard [--port N] [--bind ADDRESS]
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

It makes a token at each start, prints it here, and publishes it to
director-dashboard/token under the machine's services folder, where
`+"`yoyo director dashboard token`"+` reads it; that command is refused to a process
the harness launched for a role. The page asks for the token once and sends it
in the Authorization header.

options:
  --port N          the loopback port to serve on (default 8760; 0 lets the
                    operating system choose)
  --bind ADDRESS    the loopback address to serve on (default 127.0.0.1); any
                    address that is not loopback is refused`))
}
