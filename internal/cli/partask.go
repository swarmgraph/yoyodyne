package cli

// `yoyo part ask`: the director asking this factory for its part of a change
// that spans products (docs/designs/director.md, section 7). The director
// writes the whole request and holds it to the report store's limit; this
// files it as one report addressed to this factory's Lead Product Manager,
// attributed to the director's change, and answers the report's id so the
// director can read her handling of it back with `yoyo reports --json`.

import (
	"flag"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

var partAskChange = regexp.MustCompile(`^change-[a-f0-9]{16}$`)

type partAskOutput struct {
	ReportID string `json:"report_id,omitempty"`
	Error    string `json:"error,omitempty"`
}

func runPart(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printPartUsage(stdout)
		return 0
	}
	switch args[0] {
	case "ask":
		return partAsk(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown yoyo part command %q\n\n", args[0])
		printPartUsage(stderr)
		return 2
	}
}

func partAsk(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("part ask", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	change := flags.String("change", "", "the director's change this request is for")
	message := flags.String("message", "", "the request, as the director wrote it")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	fail := func(err error) int {
		if *jsonOutput {
			if code := writeJSON(stdout, stderr, partAskOutput{Error: err.Error()}); code != 0 {
				return code
			}
			return 1
		}
		fmt.Fprintln(stderr, err)
		return 1
	}
	switch {
	case len(positional) != 0:
		fmt.Fprintln(stderr, "yoyo part ask takes no positional arguments")
		return 2
	case !partAskChange.MatchString(strings.TrimSpace(*change)):
		return fail(fmt.Errorf("--change %q does not name one of the director's changes", *change))
	case strings.TrimSpace(*message) == "":
		return fail(fmt.Errorf("--message is required"))
	case len(strings.TrimSpace(*message)) > director.MaxRequestBytes:
		return fail(fmt.Errorf("the request is %d bytes, over the %d a report may carry", len(strings.TrimSpace(*message)), director.MaxRequestBytes))
	}
	parts, err := buildComponents(*configPath)
	if err != nil {
		return fail(err)
	}
	collected, err := report.Collect([]report.Entry{{
		Severity: report.SeverityWarning,
		For:      domain.RoleProductManager,
		Message:  *message,
	}}, report.Attribution{
		Role:         report.HarnessReporter,
		RunID:        director.PartAskRun + strings.TrimSpace(*change),
		ProductID:    parts.config.Product.ID,
		RepositoryID: string(parts.config.Product.RepositoryID),
	}, time.Now())
	if err != nil {
		return fail(err)
	}
	if err := parts.reports.Append(collected[0]); err != nil {
		return fail(err)
	}
	if *jsonOutput {
		return writeJSON(stdout, stderr, partAskOutput{ReportID: collected[0].ID})
	}
	fmt.Fprintf(stdout, "filed %s for the Lead Product Manager\n", collected[0].ID)
	return 0
}

func printPartUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo part ask --change <change> --message <request> [--json] [--config <path>]

Files the director's request for this factory's part of a change that spans
products, as one report addressed to this factory's Lead Product Manager. The
director runs it, through this factory's own binary; it is not for typing by
hand. The request is the director's words, at most 4 KiB, and carries the
purpose, this factory's part, the interface it needs, and which parts in
other factories come first. The report's id is printed, and the director
reads her handling of it back with yoyo reports --json.

Options:
  --change <change>   the director's change, as change-<16 hex digits>
  --message <text>    the request, as the director wrote it
  --config <path>     configuration file (default: the nearest .yoyodyne/config.yaml)
  --json              emit machine-readable JSON`)
}
