package cli

// `yoyo workflow draw` draws the roles this project configures, the model each
// runs on, and who hands work to whom, and `yoyo workflow draw run` the steps of
// a run, both from the configuration file as it is now
// (docs/designs/workflow-diagrams.md). It prints what it draws and writes
// nothing.

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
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
	narrow := flags.Bool("narrow", false, "draw the svg in one column")
	path := flags.String("path", "", "draw only the arrows of one path")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	draws := map[string]func(readmodel.WorkflowPicture) string{"text": drawing.Text, "svg": drawing.SVG, "narrow": drawing.NarrowSVG}
	ofSteps := slices.Equal(positional, []string{"run"})
	if ofSteps {
		draws = map[string]func(readmodel.WorkflowPicture) string{
			"text":   func(p readmodel.WorkflowPicture) string { return drawing.StepsText(p.Steps) },
			"svg":    func(p readmodel.WorkflowPicture) string { return drawing.StepsSVG(p.Steps) },
			"narrow": func(p readmodel.WorkflowPicture) string { return drawing.StepsNarrowSVG(p.Steps) },
		}
	}
	if *format != "text" && *format != "svg" || len(positional) > 0 && !ofSteps || ofSteps && *path != "" || *narrow && *format != "svg" {
		fmt.Fprintln(stderr, "workflow draw takes no argument but run, --format is text or svg, --narrow goes with --format svg, and --path does not go with run")
		printWorkflowUsage(stderr)
		return 2
	}
	draw := draws[*format]
	if *narrow {
		draw = draws["narrow"]
	}
	picture, err := readWorkflowPicture(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *path != "" {
		along, says, offered := drawing.Along(picture, *path)
		if !offered {
			fmt.Fprintf(stderr, "this configuration has no path named %q; it has: %s\n", *path, strings.Join(drawing.Offered(picture), ", "))
			return 2
		}
		offer := drawing.Offered(picture)
		at := slices.IndexFunc(offer, func(name string) bool { return strings.EqualFold(name, strings.TrimSpace(*path)) })
		picture = along
		picture.Notes = append([]string{"Path: " + offer[at] + ". " + says}, picture.Notes...)
	}
	if _, err := io.WriteString(stdout, draw(picture)); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// readWorkflowPicture is the one reading the command and the dashboard's page
// both draw, from the configuration file as it is now.
func readWorkflowPicture(configPath string) (readmodel.WorkflowPicture, error) {
	path, err := configurationPath(configPath)
	if err != nil {
		return readmodel.WorkflowPicture{}, err
	}
	loaded, unread, err := config.LoadForDrawing(path, readRoleActivations)
	if err != nil {
		return readmodel.WorkflowPicture{}, err
	}
	picture := readmodel.ReadWorkflowPicture(loaded, unread, chat.MayGive)
	picture.Steps = readmodel.ReadRunSteps(loaded, unread, orchestrator.DeliverySteps(loaded, path), chat.MayGive)
	return picture, nil
}

func printWorkflowUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo workflow draw [run] [--format <text|svg>] [--narrow] [--path <name>] [--config <path>]

Draws the roles this project configures, the model each runs on, how a change
lands, and who hands work to whom, from the configuration file as it is now. It
changes nothing. An agent the configuration names other models for says "and
others, not shown yet".

With run, it draws the steps of a run instead: what each step does, who does it,
how many checks it runs, how a change lands, and where each outcome goes.

Options:
  --format  text (the default) prints an outline in words; svg prints the
            picture, to send to a file: yoyo workflow draw --format svg > workflow.svg
  --narrow  with --format svg, the picture in one column, for a narrow window
  --path    only the arrows of one path, such as Delivery, Repair or "Stopped
            work", with every box (default: every arrow); not with run
  --config  the configuration file (default: the nearest project configuration)`)
}
