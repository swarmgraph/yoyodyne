package cli

// `yoyo document builds` prints the work items that name a document not wholly
// built and do not say whether they build it
// (docs/designs/what-is-built-and-what-is-wanted.md, ruling 15), and those that
// do not say whether they count as an epic
// (docs/designs/epics-nobody-has-named.md, ruling 2). The Lead Product Manager's
// pass is handed the same list.

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

func unansweredBuilds(parts components) readmodel.UnansweredBuildsSources {
	tracker := chatTracker(parts.runner, parts.repository)
	return readmodel.UnansweredBuildsSources{
		Items:     withTrackerRecords(tracker, parts.trackerListings, parts.trackerSlowCalls),
		Documents: artifactStore(parts.repository, parts.config.Product).Load,
		Marks:     documentMarks(parts.configPath),
		Epics: func(ctx context.Context) (maystart.Scope, error) {
			return conversationEpicDocuments(parts, tracker).DocumentScope(ctx, domain.RoleProductManager, false)
		},
		Named: readmodel.NewEpicRecords(parts.stateRoot, parts.config.Product.ID).Named,
	}
}

func runDocumentBuilds(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("document builds", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	parsed, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(parsed) != 0 {
		fmt.Fprintf(stderr, "document builds takes no arguments, and was given %d\n", len(parsed))
		printDocumentUsage(stderr)
		return 2
	}
	parts, err := buildComponents(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return documentBuilds(ctx, unansweredBuilds(parts), *jsonOutput, stdout, stderr)
}

func documentBuilds(ctx context.Context, sources readmodel.UnansweredBuildsSources, jsonOutput bool, stdout, stderr io.Writer) int {
	list, problem, err := sources.Read(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if jsonOutput {
		return writeJSON(stdout, stderr, struct {
			Items   []readmodel.UnansweredBuild `json:"items"`
			Left    int                         `json:"left"`
			Problem string                      `json:"problem,omitempty"`
		}{
			Items: append([]readmodel.UnansweredBuild{}, list[:min(len(list), readmodel.MaxUnansweredBuildsShown)]...),
			Left:  max(len(list)-readmodel.MaxUnansweredBuildsShown, 0), Problem: problem,
		})
	}
	if len(list) == 0 {
		fmt.Fprintln(stdout, "Every work item that names a document still to be built says whether it builds it, and every one with a document's work under it says whether it counts as an epic.")
	} else {
		fmt.Fprintf(stdout, "%s to settle, for the Lead Product Manager. Each names a document marked proposed or partly built and does not say whether it builds it, or has a document's work under it and does not say whether it counts as an epic:\n%s",
			plural(len(list), "work item", "work items"), readmodel.RenderUnansweredBuilds(list))
	}
	if problem != "" {
		fmt.Fprintln(stdout, problem)
	}
	return 0
}
