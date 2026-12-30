package cli

// What the supervisor tells the Lead Product Manager about agreed passages
// (docs/designs/verification-made-real.md, rulings 7 and 8): the passages a
// failing check on main is evidence for, which the report of the failure names,
// and each passage that was missed, reported once for each wording of it.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// checkedPassages answers the checks on main with the agreed passages the
// checks that failed are evidence for (maincheck.Check.Passages).
func checkedPassages(configPath string) func(ctx context.Context, commit string, failed []string) ([]string, error) {
	return func(ctx context.Context, commit string, failed []string) ([]string, error) {
		loaded, err := loadDocumentMap(configPath)
		if err != nil {
			return nil, err
		}
		found, err := readmodel.PassagesOfChecks(ctx, readmodel.TreeLines(loaded.documents), commit, failed, loaded.git.ShowAll)
		var passages []string
		for _, passage := range found {
			says := passage.Says
			if len(failed) > 1 {
				says += fmt.Sprintf(", by %q", passage.Check)
			}
			passages = append(passages, says)
		}
		return passages, err
	}
}

// missedPassageRun opens the run identifier of the report of a missed passage,
// and missedPassageFinding names what it found: one passage at one wording.
const missedPassageRun = "missed-passage:"

func missedPassageFinding(missed readmodel.MissedPassage) string {
	return fmt.Sprintf("%s%s:%s:%d", missedPassageRun, missed.Document, missed.Passage, missed.Changed)
}

// missedPassageReports is what each round of document checks does after them:
// it files one warning for each missed passage not reported before at its
// present wording (doccheck.Watch.After).
func missedPassageReports(configPath string, reports *runstate.ReportStore, product config.Product, log func(format string, args ...any)) func(ctx context.Context, head string) {
	reader := &readmodel.PassagesWithWork{}
	say := func(format string, args ...any) {
		if log != nil {
			log(doccheck.Name+": "+format, args...)
		}
	}
	return func(ctx context.Context, head string) {
		loaded, err := loadDocumentMap(configPath)
		if err != nil {
			say("could not look for missed passages: %v", err)
			return
		}
		missed, err := reader.Missed(ctx, readmodel.MissedPassageSources{
			Tree: readmodel.TreeLines(loaded.documents), Commit: head, Now: time.Now(),
			Files: loaded.git.ShowAll, Landings: loaded.git.Landings, Read: loaded.git.Show,
			Items: func(ctx context.Context) ([]beads.WorkItem, error) {
				return readmodel.ReadEveryWorkItem(ctx, standingSources(configPath))
			},
			Verification: dashboardReader{configPath: configPath}.VerificationRecords(),
		})
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			say("could not tell of every agreed passage whether it was missed, and looks again at the next round: %v", err)
		}
		filed, err := reportMissedPassages(reports, missed, product, time.Now())
		if err != nil {
			say("could not report every missed passage, and tries again at the next round: %v", err)
		}
		if filed > 0 {
			say("reported %d missed passage(s) to the Lead Product Manager", filed)
		}
	}
}

// reportMissedPassages files a warning for each missed passage the reports hold
// none for at its present wording, handled or not, and says how many it filed.
func reportMissedPassages(reports *runstate.ReportStore, missed []readmodel.MissedPassage, product config.Product, at time.Time) (int, error) {
	if len(missed) == 0 {
		return 0, nil
	}
	standing, _, err := reports.Scan()
	if err != nil {
		return 0, err
	}
	filed := 0
	for _, passage := range missed {
		finding := missedPassageFinding(passage)
		if slices.ContainsFunc(standing, func(each report.Report) bool { return each.Finding == finding }) {
			continue
		}
		id, err := report.NewID()
		if err != nil {
			return filed, err
		}
		const asks = " Admit the work that corrects it, or link the work that already does. This is reported once for each wording of the passage, and the document's page lists it under Conflicts until it is settled."
		if err := reports.Append(report.Report{
			SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter, RunID: finding, Finding: finding,
			Build: buildinfo.Commit(), ProductID: product.ID, RepositoryID: string(product.RepositoryID),
			Severity: report.SeverityWarning, For: domain.RoleProductManager,
			Message: oneline.Fold(passage.Says, report.MaxMessageBytes-len(asks)-len(oneline.Marker)) + asks, RecordedAt: at.UTC(),
		}); err != nil {
			return filed, err
		}
		filed++
	}
	return filed, nil
}
