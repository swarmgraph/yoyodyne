package cli

// `yoyo workflow draw` draws the roles this project configures, the model each
// runs on, and who hands work to whom, from the configuration file as it is now
// (docs/designs/workflow-diagrams.md). It prints what it draws and writes
// nothing.

import (
	"flag"
	"fmt"
	"io"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/workflow/drawing"
)

func runWorkflow(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printWorkflowUsage(stdout)
		return 0
	}
	if args[0] != "draw" {
		fmt.Fprintf(stderr, "unknown workflow command %q\n\n", args[0])
		printWorkflowUsage(stderr)
		return 2
	}
	return drawWorkflow(args[1:], stdout, stderr)
}

func drawWorkflow(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("workflow draw", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	format := flags.String("format", "text", "text, or svg for the picture")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	draw, known := map[string]func(readmodel.WorkflowPicture) string{"text": drawing.Text, "svg": drawing.SVG}[*format]
	if !known || len(positional) > 0 {
		fmt.Fprintln(stderr, "workflow draw takes no argument, and --format is text or svg")
		printWorkflowUsage(stderr)
		return 2
	}
	resolved, err := loadConfiguration(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := io.WriteString(stdout, draw(readmodel.ReadWorkflowPicture(resolved.Config, chat.MayGive))); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func printWorkflowUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo workflow draw [--format <text|svg>] [--config <path>]

Draws the roles this project configures, the model each runs on, how a change
lands, and who hands work to whom, from the configuration file as it is now. It
changes nothing. An agent the configuration names other models for says "and
others, not shown yet".

Options:
  --format  text (the default) prints an outline in words; svg prints the
            picture, to send to a file: yoyo workflow draw --format svg > workflow.svg
  --config  the configuration file (default: the nearest project configuration)`)
}
