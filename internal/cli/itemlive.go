package cli

// `yoyo item live`: whether one work item's landed change is live, judged the
// way this factory's release setting says (docs/designs/director.md, section
// 8). The director and another factory's pick read it with --json.

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/itemlive"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// itemLiveTimeout bounds reading whether the item landed, which asks the
// repository whether each recorded commit is on its target branch.
const itemLiveTimeout = 2 * time.Minute

// itemLiveOutput is what --json carries.
type itemLiveOutput struct {
	WorkItemID string `json:"work_item_id,omitempty"`
	// Answer is not_landed, landed_not_live, live or check_failed.
	Answer string `json:"answer,omitempty"`
	// Words is the answer as a person reads it.
	Words string `json:"words,omitempty"`
	// Release is the setting it was judged under.
	Release  string    `json:"release,omitempty"`
	Commit   string    `json:"commit,omitempty"`
	JudgedAt time.Time `json:"judged_at,omitzero"`
	Detail   string    `json:"detail,omitempty"`
	// Kept says the answer is the one kept from an earlier reading, younger
	// than five minutes, rather than judged for this one.
	Kept  bool   `json:"kept,omitempty"`
	Error string `json:"error,omitempty"`
}

// itemLiveFacts is what the command judges from. It is a variable so a test can
// stand in for the run records and the repository.
var itemLiveFacts = func(parts components) itemlive.Facts { return recordedLiveFacts{parts: parts} }

// recordedLiveFacts reads the facts from this factory's own records: the item's
// landed change as epic status reads it, and the act a person recorded.
type recordedLiveFacts struct{ parts components }

func (f recordedLiveFacts) Landed(ctx context.Context, workItemID string) (itemlive.Landing, bool, error) {
	landings := readmodel.ItemLandings{Sources: func() readmodel.Sources { return standingSources(f.parts.configPath) }}
	change, landed, err := landings.LandedChange(ctx, beads.WorkItem{ID: workItemID})
	if err != nil || !landed {
		return itemlive.Landing{}, false, err
	}
	return itemlive.Landing{Commit: change.Commit, Branch: change.Branch}, true, nil
}

func (f recordedLiveFacts) PersonRecorded(workItemID string) (runstate.HumanAct, bool, error) {
	return f.parts.store.HumanAct(workItemID, itemlive.PersonStep)
}

func runItem(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printItemUsage(stdout)
		return 0
	}
	switch args[0] {
	case "live":
		return itemLive(ctx, args[1:], stdout, stderr)
	case "show":
		return itemShow(ctx, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown yoyo item command %q\n\n", args[0])
		printItemUsage(stderr)
		return 2
	}
}

func itemLive(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("item live", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 1 || strings.TrimSpace(positional[0]) == "" {
		fmt.Fprintln(stderr, "yoyo item live takes exactly one work item")
		printItemUsage(stderr)
		return 2
	}
	id := strings.TrimSpace(positional[0])
	fail := func(err error) int {
		if *jsonOutput {
			if code := writeJSON(stdout, stderr, itemLiveOutput{WorkItemID: id, Error: err.Error()}); code != 0 {
				return code
			}
			return 1
		}
		fmt.Fprintln(stderr, err)
		return 1
	}

	parts, err := buildComponents(*configPath)
	if err != nil {
		return fail(err)
	}
	kept, err := runstate.NewLiveAnswerStore(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return fail(err)
	}
	release := parts.config.Release
	check := func(ctx context.Context, commit string) checks.LiveCheckResult {
		return checks.RunLiveCheck(ctx, parts.runner, checks.LiveCheck{Command: release.LiveCheck, Repository: parts.repository, Commit: commit})
	}
	ctx, cancel := context.WithTimeout(ctx, itemLiveTimeout)
	defer cancel()
	answer, fromKept, err := kept.Answer(ctx, id, itemlive.Setting(release), itemlive.KeptFor, time.Now,
		func(ctx context.Context) (runstate.LiveAnswer, error) {
			return itemlive.Judge(ctx, release, id, itemLiveFacts(parts), check, time.Now())
		})
	if err != nil {
		return fail(err)
	}

	if *jsonOutput {
		return writeJSON(stdout, stderr, itemLiveOutput{WorkItemID: answer.WorkItemID, Answer: answer.Answer, Words: itemlive.Words(answer.Answer),
			Release: answer.Release, Commit: answer.Commit, JudgedAt: answer.JudgedAt, Detail: answer.Detail, Kept: fromKept})
	}
	fmt.Fprintf(stdout, "%s: %s\n", answer.WorkItemID, itemlive.Words(answer.Answer))
	if answer.Commit != "" {
		fmt.Fprintf(stdout, "    commit: %s\n", answer.Commit)
	}
	judged := answer.JudgedAt.Local().Format("2006-01-02 15:04 MST")
	if fromKept {
		judged += ", kept from an earlier reading; an answer is judged again once it is five minutes old"
	}
	fmt.Fprintf(stdout, "    judged: %s\n", judged)
	fmt.Fprintf(stdout, "    how this factory tells: %s\n", releaseWords(release))
	if answer.Detail != "" {
		fmt.Fprintf(stdout, "    why: %s\n", answer.Detail)
	}
	return 0
}

func releaseWords(release config.Release) string {
	switch release.InForce() {
	case config.ReleaseLiveCheck:
		return "it runs its live check, " + strings.Join(release.LiveCheck, " ")
	case config.ReleaseMerged:
		return "a change is live once it lands on the target branch"
	}
	if strings.TrimSpace(release.By) == "" {
		return "a person records the change live; this factory names no release setting, which counts as that"
	}
	return "a person records the change live"
}

func printItemUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo item live <item> [--json] [--config <path>]
       yoyo item show <item> [--json] [--config <path>]

show prints one work item's title, status and description as this factory's
tracker holds it. The director reads it to see that an item admitted for a
part of a change is held behind the parts that come first.

live says whether a work item's change is live, in one of four answers: not
landed, landed and not live, live, or the live check failed. It names the
landed commit and when the answer was judged.

How a landed change is told to be live is this factory's release setting:

  release:
    by: live_check
    live_check: [scripts/is-live, --service, api]

  live_check  the command is run without a shell, from a temporary folder,
              with the landed commit as YOYO_COMMIT. Exit 0 is live, 1 is not
              yet, and anything else, or running past 60 seconds, is a failed
              check. A program named by a relative path is found in the
              repository.
  person      a person records the change live, naming the item:
                yoyo gate record live --for <item> --did "what you saw"
  merged      landing on the target branch is enough.

A factory with no release setting counts as person.

The last answer for each item is kept for five minutes, so several readers
asking at once run the check once; a person's record or a new deployment is
seen once the kept answer is that old.

Options:
  --config <path>   configuration file (default: the nearest .yoyodyne/config.yaml)
  --json            emit machine-readable JSON`)
}

// itemShowOutput is what `yoyo item show --json` carries.
type itemShowOutput struct {
	WorkItemID  string `json:"work_item_id,omitempty"`
	Title       string `json:"title,omitempty"`
	Status      string `json:"status,omitempty"`
	Description string `json:"description,omitempty"`
	Error       string `json:"error,omitempty"`
}

// itemShow prints one work item, read through the harness's tracker client.
func itemShow(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("item show", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 1 || strings.TrimSpace(positional[0]) == "" {
		fmt.Fprintln(stderr, "yoyo item show takes exactly one work item")
		printItemUsage(stderr)
		return 2
	}
	id := strings.TrimSpace(positional[0])
	fail := func(err error) int {
		if *jsonOutput {
			if code := writeJSON(stdout, stderr, itemShowOutput{WorkItemID: id, Error: err.Error()}); code != 0 {
				return code
			}
			return 1
		}
		fmt.Fprintln(stderr, err)
		return 1
	}
	parts, err := buildComponents(*configPath)
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(ctx, itemLiveTimeout)
	defer cancel()
	item, err := itemShowRead(ctx, parts, id)
	if err != nil {
		return fail(err)
	}
	if *jsonOutput {
		return writeJSON(stdout, stderr, itemShowOutput{WorkItemID: item.ID, Title: item.Title, Status: item.Status, Description: item.Description})
	}
	fmt.Fprintf(stdout, "%s: %s\n    status: %s\n\n%s\n", item.ID, item.Title, item.Status, strings.TrimSpace(item.Description))
	return 0
}

// itemShowRead reads the item. It is a variable so a test can stand in for the
// tracker.
var itemShowRead = func(ctx context.Context, parts components, id string) (beads.WorkItem, error) {
	return parts.tracker().Show(ctx, id)
}
