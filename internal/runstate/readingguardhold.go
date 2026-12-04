package runstate

// Reviewers and reading architects held on a provider that would not run the
// guard in front of their tools, recorded once for the product.
//
// A reading session — a reviewer, or an architect reading its checkout — is
// started only once the installed CLI is seen to run the guard that keeps its
// shell to Git and its reads inside its checkout
// (backend.ReadingGuardRefusal). What makes a CLI decline the guard — an
// upgrade that turns hooks off, a policy on the machine — declines it for every
// reading session alike. So the refusal is recorded here once, in a
// LaunchSettingsHold of its own file, rather than each review failing on its
// own: the first refusal opens the hold and files one critical report
// (ReadingGuardHoldReport), and every later refusal on the same provider,
// version and build only counts.
//
// A review waiting on the hold spends no repair attempt and is not recorded
// as a failure of the change; it asks again on the probe interval, and that
// asking is the check. The hold lifts the way the developer's launch settings
// hold does: a reading session on that provider that starts, which is the
// check finding the guard in force again, or a refusal on another harness
// build, which opens a hold of its own in its place. Nothing a person releases
// ends it, because there is nothing to decide: what a person does is fix the
// installation, and the next check finds that out.

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// SaysReading is the reading guard hold in the one sentence it is stated in:
// what is held, why, and what ends it.
func (h LaunchSettingsHold) SaysReading() string {
	return fmt.Sprintf("No reviewer or reading architect is started on %s: the installed CLI (%s) would not run the guard that keeps its shell to Git and its reads inside its checkout: %s. "+
		"Reviews and architect turns wait on this without spending a repair attempt, and the harness checks again by itself each time one asks again; held since %s",
		h.Provider, h.version(), strings.Join(h.NotInForce, "; "), h.Since.Local().Format("2006-01-02 15:04 MST"))
}

// ReadingGuardHoldReport is the one critical report the harness files when a
// reading guard hold opens, whichever process opened it. It is critical
// because a reviewer that started anyway would read outside its checkout and
// run more than Git, and because no change is reviewed on that provider until
// the cause is gone.
func ReadingGuardHoldReport(hold LaunchSettingsHold, build, repositoryID string, now time.Time) (report.Report, error) {
	message := fmt.Sprintf("%s. "+
		"A person has to look at what changed in the installed CLI or the machine's policy, or a change to the adapter has to land; developers carry on.",
		oneline.Fold(strings.TrimSuffix(hold.SaysReading(), "."), report.MaxMessageBytes*3/4))
	collected, err := report.Collect([]report.Entry{{Severity: report.SeverityCritical, Message: message}}, report.Attribution{
		Role:         report.HarnessReporter,
		RunID:        "reading-guard@" + hold.Since.UTC().Format(time.RFC3339),
		Build:        build,
		ProductID:    hold.ProductID,
		RepositoryID: repositoryID,
	}, now)
	if err != nil {
		return report.Report{}, fmt.Errorf("report that reading sessions on %s are held: %w", hold.Provider, err)
	}
	return collected[0], nil
}
