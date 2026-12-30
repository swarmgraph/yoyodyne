// Package releasecut is the harness cutting a release the Lead Product Manager
// decided: the release step of the supervisor's maintenance pass, under
// approvals.releases: automatic.
//
// The authority is the release-tag ruling in docs/designs/v1-harness-design.md
// (The release tag): the decision is the Lead Product Manager's recorded act,
// the release item she admitted; the notes and their readiness stamp land
// through that item's own reviewed run; and the cut is this pass and nothing
// else — never an agent, a conversation, or a developer run. So this prepares
// nothing and writes nothing to main. It finds a decided release whose tag is
// not on origin, reads the release's notes as origin's default branch holds
// them, and cuts at the commit those notes name: a release covers everything
// up to a named commit and is tagged there, with the notes landing on main
// afterwards, so notes that wait in review never claim work that landed while
// they waited (the Lead Product Manager's decision of 2026-11-19). It runs
// every gate a person's cut runs (scripts/cut-release.sh, in its automatic
// mode, in a worktree of its own at the named commit, handed main's notes),
// except a check GitHub has already passed on that commit (github.go),
// and pushes the tag under the harness's identity. Notes that are missing,
// older than the decision, naming no commit or one main does not hold, naming
// a commit that could not publish them (publishesNotes), or carrying a stale
// stamp refuse the cut and hand the release back to the Lead Product Manager,
// once for each version of the notes. A check that fails refuses the cut with
// the failures it named, and what the checks printed is kept (output.go). The
// release workflow publishes the page
// from the same notes on main (scripts/release-body.sh). A release item the
// Lead Product Manager has parked is neither cut nor written on, and a cut
// recorded for it waits until she releases it. A release the run that landed
// its notes left open for its tag is not parked in that sense: under either
// setting this step closes it once the remote holds the tag, and under human
// says once that the cut is the operator's (owed.go).
//
// Interrupted publication follows the architect's ruling on release-tag
// recovery (Settle interrupted release-tag publication, yoyodyne-ifd.436.2.1):
// the cut records its intent — version, commit, the stamp's verdict and
// definition and the notes' digest, the gates, who cut — before any tag
// exists, and creating, pushing and confirming the tag are each safe to
// repeat from that record. A later pass reads one of five states and acts on
// it: no tag anywhere (the same intent is tried again while origin's default
// branch still holds its commit and the notes there still name it; otherwise
// it is stale, and the next cut runs the gates again), a local tag origin does not have (pushed), origin holding
// the tag on the intent's commit after a push nobody saw land (adopted),
// origin or this repository holding the tag on some other commit (held for
// the Lead Product Manager to choose a new version, with nothing moved or
// deleted), and origin not answering (waited out, counted). The third pass
// that cannot confirm the push holds the cut for her too.
//
// What it does not decide is retried on the machinery that already exists:
// the pass's own cadence is the only retry interval, a commit whose gates were
// red is not cut again until origin's default branch moves, and the operator's
// pause stops it while the intake hold does not, because a cut selects no work.
package releasecut

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// StepName is the step's name on the maintenance pass's record.
const StepName = "release"

const (
	// CutTimeout bounds each thing the cut launches here, from when it launches:
	// all of the gates at once, which a person's cut runs in about forty
	// minutes, or one check GitHub gave no result for.
	CutTimeout = 2 * time.Hour
	// gitTimeout bounds one Git command, and pushTimeout one that reaches the
	// remote.
	gitTimeout  = 2 * time.Minute
	pushTimeout = 5 * time.Minute
	// MaxUnconfirmedTurns is how many passes may try to publish a tag without
	// reading it back from origin before the cut is held for the Lead Product
	// Manager, per the recovery ruling.
	MaxUnconfirmedTurns = 3
	// preparationExit is how scripts/cut-release.sh says, in its automatic
	// mode, that the notes or their stamp are not ready: the release item's run
	// has preparing still to do.
	preparationExit = 3
	maxDetailBytes  = 1 << 10
)

// The gates a person's cut holds, in the order scripts/cut-release.sh runs
// them, which a cut's intent records as passed. wholeChecks are the ones the
// list of GitHub's checks can stand in for, and listedGates what the script
// runs in their place where the commit carries that list.
var (
	gatesBefore = []string{
		"HEAD at the commit the notes name, which origin's default branch holds, with a clean tree",
		"the release's notes",
		"release readiness, matching the notes' stamp",
	}
	wholeChecks  = []string{"the getting-started walkthrough", "make check"}
	listedGates  = []string{"the macOS tests", "the tests GitHub's machines skip"}
	releaseBuild = "the release build"
)

// gatesOf names the gates a passed cut ran here.
func gatesOf(plan checkPlan) []string {
	ran := append([]string(nil), gatesBefore...)
	if !plan.listed {
		ran = append(ran, wholeChecks...)
		return append(ran, releaseBuild)
	}
	ran = append(append(ran, listedGates...), releaseBuild)
	for _, check := range plan.here {
		ran = append(ran, check.says())
	}
	return ran
}

// Tracker is the work the cut reads and the release item it writes on. It is
// satisfied by beads.Client. It appends notes, and the one status it writes is
// the close of a release held open only for its tag, once the remote holds the
// tag (owed.go).
type Tracker interface {
	List(ctx context.Context, status string) ([]beads.WorkItem, error)
	Show(ctx context.Context, id string) (beads.WorkItem, error)
	RecordOutcome(ctx context.Context, id, notes string) (beads.WorkItem, error)
	Complete(ctx context.Context, id, reason string) (beads.WorkItem, error)
}

// Cuts is the record of the cuts. It is satisfied by *runstate.ReleaseCutStore.
type Cuts interface {
	List() ([]runstate.ReleaseCut, error)
	Put(runstate.ReleaseCut) error
}

// Reports is the collected pile the channel reads. It is satisfied by
// *runstate.ReportStore.
type Reports interface {
	Append(report.Report) error
}

// Holds is the operator's pause. It is satisfied by *runstate.OperatorHoldStore.
type Holds interface {
	Held() (runstate.OperatorHold, bool, error)
}

// Cutter cuts the decided releases of one product.
type Cutter struct {
	Product      domain.ProductID
	RepositoryID string
	// Build is the harness revision the cut runs under, for the reports it
	// files.
	Build string
	// Mode is approvals.releases.
	Mode domain.ApprovalMode
	// Repository is the primary checkout, whose refs the tag is written into.
	Repository string
	// Remote is execution.remote.
	Remote string
	// WorkRoot is where the cut's own worktree is made, outside the
	// repository and outside the run worktrees.
	WorkRoot string
	// Environ is what the gates are run with.
	Environ []string
	// RedactValues are the secrets masked in what is kept and quoted of a
	// failed cut's output, beside those recognized by their shape.
	RedactValues []string
	// CutBy says who cut, on the intent: the pass and its process.
	CutBy  string
	Runner execution.ProcessRunner

	Tracker Tracker
	Cuts    Cuts
	Reports Reports
	Holds   Holds
	// Forge is what the step asks GitHub about the release tags with no
	// published release (unpublished.go), and nil where nothing is wired, which
	// reads none.
	Forge ReleaseForge
	// GitHub is what the cut asks for the results of the checks the tagged
	// commit's list gives to GitHub (github.go), and nil runs every check here.
	GitHub CheckResults
	// Turns is the machine's line for heavy checks, which everything the cut
	// runs here waits in, and nil where the project names no heavy check.
	Turns Turns
	Now   func() time.Time
}

// Pass is the release step of one maintenance pass: the release tags with no
// published release are read first, under either setting (unpublished.go),
// and then a decided release is cut, or its cut said to be a person's.
func (c *Cutter) Pass(ctx context.Context) runstate.SweepStep {
	reading, said := c.readTags(ctx)
	step := c.cutPass(ctx)
	step.ReleaseTags = reading
	switch {
	case said == "":
	case strings.TrimSpace(step.Detail) == "":
		step.Detail = said
	default:
		step.Detail = prefixed(said, step.Detail)
	}
	return step
}

// cutPass cuts a decided release under approvals.releases: automatic, and
// otherwise closes what a person's cut owes (humanPass).
func (c *Cutter) cutPass(ctx context.Context) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepName}
	if c.Mode != domain.ApprovalAutomatic {
		return c.humanPass(ctx)
	}
	if c.Runner == nil || c.Tracker == nil || c.Cuts == nil {
		return failed(step, "the release cut is not wired with a process runner, the tracker, and its record, so nothing is cut")
	}
	cuts, err := c.Cuts.List()
	if err != nil {
		return failed(step, fmt.Sprintf("the record of release cuts could not be read, so nothing is cut: %v", err))
	}
	// Whether a release item is parked is read before anything is said or
	// tagged: a parked release is the Lead Product Manager's to release, so the
	// pass neither tags for it nor writes on it until she does.
	items, err := c.Tracker.List(ctx, "")
	if err != nil {
		return failed(step, fmt.Sprintf("the tracker could not be read, so whether a release is parked is not known and nothing is cut: %v", err))
	}
	parked := parkedReleases(items)
	settled, unsettled := c.settleOwed(ctx, items)
	owed := strings.Join(append(append(settled, unsettled...), nonEmpty(c.announceOwed(ctx, cuts, parked))...), "; ")
	if c.Holds != nil {
		hold, held, err := c.Holds.Held()
		if err != nil {
			return failed(step, prefixed(owed, fmt.Sprintf("whether the operator's pause is placed could not be read, so nothing is cut: %v", err)))
		}
		if held {
			return skipped(step, prefixed(owed, fmt.Sprintf("the operator's pause has been placed since %s, so no release is cut while it stands", local(hold.HeldAt))))
		}
	}
	for _, cut := range cuts {
		if cut.State == runstate.ReleaseCutIntent {
			if reason, held := parked[cut.WorkItemID]; held {
				// The intent is left as it stands, so the cut is finished from its
				// record once the item is released.
				return skipped(step, prefixed(owed, fmt.Sprintf("%s is parked, so its recorded cut on %s is not finished and nothing is written on it until the Lead Product Manager releases it from parking: %s",
					cut.Version, short(cut.Commit), oneline.Fold(reason, maxDetailBytes))))
			}
			outcome := c.recover(ctx, cut)
			outcome.Detail = prefixed(owed, outcome.Detail)
			return outcome
		}
	}
	outcome := c.next(ctx, cuts, items)
	outcome.Detail = prefixed(owed, outcome.Detail)
	return outcome
}

// parkedReleases is the parked items, by id, with the reason each is parked.
// Every item is read, not only the decided releases, so a cut recorded for an
// item whose title or origin has since changed is still held while it is
// parked. A release parked only because its tag is owed is not among them: the
// tag is what this pass is for (owed.go).
func parkedReleases(items []beads.WorkItem) map[string]string {
	parked := map[string]string{}
	for _, item := range items {
		if heldBack(item) {
			parked[item.ID] = item.Parking.Reason()
		}
	}
	return parked
}

// decided is one release the Lead Product Manager decided.
type decided struct {
	item    beads.WorkItem
	version string
	order   [3]int
}

// releaseTitle is how a release item names its version: "Cut v0.6.0: ...", as
// every release item the Lead Product Manager's sweep admits is titled.
var releaseTitle = regexp.MustCompile(`^Cut (?:release )?(v[0-9]+\.[0-9]+\.[0-9]+)\b`)

// Decided is the releases the Lead Product Manager has decided and nobody has
// closed, lowest version first: an unfinished item titled for a version, that
// she admitted.
func Decided(items []beads.WorkItem) []beads.WorkItem {
	var found []decided
	for _, item := range items {
		if version, ok := decidedVersion(item); ok {
			found = append(found, decided{item: item, version: version, order: semver(version)})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		for k := range found[i].order {
			if found[i].order[k] != found[j].order[k] {
				return found[i].order[k] < found[j].order[k]
			}
		}
		return false
	})
	releases := make([]beads.WorkItem, 0, len(found))
	for _, release := range found {
		releases = append(releases, release.item)
	}
	return releases
}

func decidedVersion(item beads.WorkItem) (string, bool) {
	if item.Status == "closed" || item.Origin.AdmittedBy != domain.RoleProductManager {
		return "", false
	}
	match := releaseTitle.FindStringSubmatch(strings.TrimSpace(item.Title))
	if match == nil {
		return "", false
	}
	return match[1], true
}

func semver(version string) [3]int {
	var parts [3]int
	for index, part := range strings.SplitN(strings.TrimPrefix(version, "v"), ".", 3) {
		parts[index], _ = strconv.Atoi(part)
	}
	return parts
}

// next finds the release to cut and cuts it.
func (c *Cutter) next(ctx context.Context, cuts []runstate.ReleaseCut, items []beads.WorkItem) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepName}
	releases := Decided(items)
	if len(releases) == 0 {
		return skipped(step, "no release the Lead Product Manager decided is waiting to be cut")
	}
	// One a day is the release schedule the operator delegated, as the Lead
	// Product Manager's sweep is told it ("Never cut more than one a day") and
	// as a release item's own done condition states it. The design's ruling
	// has the harness cut under that schedule, so the cut holds to it too
	// rather than relying on the admissions alone.
	for _, cut := range cuts {
		if cut.State == runstate.ReleaseCutPushed && sameDay(cut.UpdatedAt, c.now()) {
			return skipped(step, fmt.Sprintf("%s was cut today, at %s, and no more than one release is cut a day", cut.Version, local(cut.UpdatedAt)))
		}
	}
	var passedOver []string
	for _, item := range releases {
		version, _ := decidedVersion(item)
		if heldBack(item) {
			passedOver = append(passedOver, parkedSays(version, item))
			continue
		}
		if reason := standing(cuts, version); reason != "" {
			passedOver = append(passedOver, version+" "+reason)
			continue
		}
		commit, present, err := c.remoteTag(ctx, version)
		if err != nil {
			return skipped(step, fmt.Sprintf("whether origin holds %s could not be read, so it is not cut on this pass: %v", version, err))
		}
		if present {
			passedOver = append(passedOver, fmt.Sprintf("%s is already on origin, at %s", version, short(commit)))
			continue
		}
		local, err := c.localTag(ctx, version)
		if err != nil {
			return failed(step, fmt.Sprintf("whether this repository holds %s could not be read: %v", version, err))
		}
		if local != "" {
			passedOver = append(passedOver, fmt.Sprintf("%s is tagged in this repository at %s but not on origin, by a cut that was not the harness's, so it is left for whoever made it", version, short(local)))
			continue
		}
		return c.cut(ctx, cuts, item, version)
	}
	return skipped(step, "nothing to cut: "+strings.Join(passedOver, "; "))
}

// standing says why a version is not cut again, where its record says one.
func standing(cuts []runstate.ReleaseCut, version string) string {
	for _, cut := range cuts {
		if cut.Version != version {
			continue
		}
		switch cut.State {
		case runstate.ReleaseCutPushed:
			return fmt.Sprintf("was pushed by the harness at %s, and its item is closed by this pass where its notes' run left it open for the tag, and otherwise by the Lead Product Manager", local(cut.UpdatedAt))
		case runstate.ReleaseCutBlocked:
			return "is held for the Lead Product Manager to choose a new version: " + cut.Detail
		}
	}
	return ""
}

// cut reads the release's notes as origin's default branch holds them, runs
// the gates on the commit they name and, where they pass, records the intent
// and publishes the tag.
func (c *Cutter) cut(ctx context.Context, cuts []runstate.ReleaseCut, item beads.WorkItem, version string) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepName}
	branch := c.defaultBranch(ctx)
	head, err := c.remoteHead(ctx, branch)
	if err != nil {
		return skipped(step, fmt.Sprintf("where origin/%s is could not be read, so %s is not cut on this pass: %v", branch, version, err))
	}
	for _, cut := range cuts {
		if cut.Version == version && cut.ReadAtMain() == head && cut.State != runstate.ReleaseCutStale && !cut.AwaitingGitHub {
			return skipped(step, fmt.Sprintf("%s was refused when origin/%s held %s, which it still does, and is tried again once it moves: %s", version, branch, short(head), cut.Detail))
		}
	}
	notes := NotesPath(version)
	refused := runstate.ReleaseCut{
		SchemaVersion: runstate.ReleaseCutSchemaVersion, ProductID: c.Product, Version: version,
		WorkItemID: item.ID, Commit: head, MainCommit: head, State: runstate.ReleaseCutRefused, CutBy: c.CutBy,
		RecordedAt: c.now().UTC(), UpdatedAt: c.now().UTC(),
	}
	digest, present, err := c.blob(ctx, head, notes)
	if err != nil {
		return failed(step, fmt.Sprintf("whether %s is on origin/%s could not be read: %v", notes, branch, err))
	}
	if !present {
		return c.handBack(ctx, cuts, refused, "", fmt.Sprintf("%s is not on origin/%s at %s", notes, branch, short(head)))
	}
	if !item.CreatedAt.IsZero() {
		landed, err := c.committedAt(ctx, head, notes)
		if err != nil {
			return failed(step, fmt.Sprintf("when %s last changed could not be read: %v", notes, err))
		}
		if landed.Before(item.CreatedAt) {
			return c.handBack(ctx, cuts, refused, digest, fmt.Sprintf("%s on origin/%s last changed %s, before the release was decided at %s, so it is not this release's preparation",
				notes, branch, local(landed), local(item.CreatedAt)))
		}
	}
	text, err := c.git(ctx, c.Repository, gitTimeout, "show", head+":"+notes)
	if err != nil {
		return failed(step, fmt.Sprintf("%s on origin/%s could not be read: %v", notes, branch, err))
	}
	commit, why, err := c.namedOnMain(ctx, text, head, notes, branch)
	if err != nil {
		return failed(step, err.Error())
	}
	if why != "" {
		return c.handBack(ctx, cuts, refused, digest, why)
	}
	refused.Commit = commit
	why, err = c.publishesNotes(ctx, version, commit)
	if err != nil {
		return failed(step, err.Error())
	}
	if why != "" {
		return c.handBack(ctx, cuts, refused, digest, fmt.Sprintf("%s on origin/%s names commit %s, but %s", notes, branch, short(commit), why))
	}

	plan, waiting := c.askGitHub(ctx, cuts, &refused, branch)
	if waiting != nil {
		return *waiting
	}

	result, output, cleared, err := c.gates(ctx, version, commit, text, plan)
	if errors.Is(err, errPaused) {
		return skipped(step, fmt.Sprintf("%s was not cut on this pass, because %v%s", version, err, cleared.after("; ")))
	}
	if err != nil {
		return failed(step, fmt.Sprintf("the gates for %s at %s could not be run: %v%s", version, short(commit), err, cleared.after("; ")))
	}
	switch {
	case preparation(result):
		return c.handBack(ctx, cuts, refused, digest, output.mask.Redact(lastWords(result))+cleared.after("; "))
	case result.Status != execution.ProcessSucceeded:
		// What was cleared comes ahead of the first ": ", which sameRefusal
		// compares after: what the checks said is the refusal, and the same red
		// gate is the same one whatever had to be cleared around it.
		// When it was tried and where the output is kept go ahead of it for the
		// same reason.
		around := oneline.Fold(cleared.after("; "), maxDetailBytes)
		ahead := strings.ReplaceAll(fmt.Sprintf("the release checks for %s at %s did not pass when tried at %s, so no tag was written; %s%s",
			version, short(commit), local(refused.RecordedAt), output.where, around), ": ", ", ")
		said := refusal(result)
		if said == "" {
			said = ended(result)
		}
		refused.Detail = runstate.BoundReleaseCutText(ahead + ": " + oneline.Fold(output.mask.Redact(said), maxDetailBytes) + output.failure())
		// A red gate goes on the release item, once for each thing it says, and
		// not to the channel: it is the pass's to try again, not anybody's to act on.
		refused.Reported = true
		refused.Noted = notedBefore(cuts, version, func(cut runstate.ReleaseCut) bool { return !cut.Preparation && sameRefusal(cut.Detail, refused.Detail) })
		return c.record(ctx, refused, runstate.StepRan, refused.Detail)
	}
	checked := checkedCommit(result.Stdout)
	if checked != commit {
		return failed(step, fmt.Sprintf("the gates for %s passed on %q, not on %s, which its notes on origin/%s name; nothing was tagged%s", version, checked, short(commit), branch, cleared.after("; ")))
	}
	verdict, definition, err := Stamp(text)
	if err != nil {
		return failed(step, fmt.Sprintf("the readiness stamp in %s at %s could not be read after its gate passed: %v", notes, short(head), err))
	}
	intent := refused
	intent.State = runstate.ReleaseCutIntent
	intent.ReadinessVerdict, intent.ReadinessDefinition, intent.NotesDigest = verdict, definition, digest
	intent.Gates = gatesOf(plan)
	intent.Detail = fmt.Sprintf("every gate passed on %s; the tag has not been written yet", short(commit))
	if err := c.Cuts.Put(intent); err != nil {
		return failed(step, fmt.Sprintf("the gates for %s passed, but the intent to cut it could not be recorded, so no tag was written: %v", version, err))
	}
	return c.publish(ctx, intent)
}

// recover finishes a cut whose intent is recorded, from the state the tag is
// found in.
func (c *Cutter) recover(ctx context.Context, intent runstate.ReleaseCut) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepName}
	remote, present, err := c.remoteTag(ctx, intent.Version)
	if err != nil {
		return c.unconfirmed(ctx, intent, fmt.Sprintf("origin could not be read for %s: %v", intent.Version, err))
	}
	if present && remote == intent.Commit {
		return c.confirmed(ctx, intent, fmt.Sprintf("origin already holds %s on %s, so the push an earlier pass made landed", intent.Version, short(intent.Commit)))
	}
	if present {
		return c.block(ctx, intent, fmt.Sprintf("origin holds %s on %s, not on %s, which the cut checked", intent.Version, short(remote), short(intent.Commit)))
	}
	local, err := c.localTag(ctx, intent.Version)
	if err != nil {
		return failed(step, fmt.Sprintf("whether this repository holds %s could not be read: %v", intent.Version, err))
	}
	if local == "" {
		// No tag anywhere: an intent recorded before the commit's ability to
		// publish its notes was checked is checked now, before a tag is written.
		why, err := c.publishesNotes(ctx, intent.Version, intent.Commit)
		if err != nil {
			return c.unconfirmed(ctx, intent, err.Error())
		}
		if why != "" {
			intent.State = runstate.ReleaseCutStale
			intent.Detail = runstate.BoundReleaseCutText(fmt.Sprintf("no tag was written for %s at %s, because %s; the next pass cuts it afresh from the notes on main",
				intent.Version, short(intent.Commit), why))
			intent.UpdatedAt = c.now().UTC()
			return c.record(ctx, intent, runstate.StepRan, intent.Detail)
		}
		// The release checks still describe what would be tagged only while origin's
		// default branch holds the commit they ran on and the notes there still
		// name it.
		branch := c.defaultBranch(ctx)
		head, err := c.remoteHead(ctx, branch)
		if err != nil {
			return c.unconfirmed(ctx, intent, fmt.Sprintf("where origin/%s is could not be read: %v", branch, err))
		}
		if head != intent.ReadAtMain() {
			notes := NotesPath(intent.Version)
			why := ""
			text, err := c.git(ctx, c.Repository, gitTimeout, "show", head+":"+notes)
			if err != nil {
				why = fmt.Sprintf("%s could not be read on origin/%s at %s", notes, branch, short(head))
			} else {
				named, refusal, err := c.namedOnMain(ctx, text, head, notes, branch)
				switch {
				case err != nil:
					return c.unconfirmed(ctx, intent, err.Error())
				case refusal != "":
					why = refusal
				case named != intent.Commit:
					why = fmt.Sprintf("%s on origin/%s now names %s", notes, branch, short(named))
				}
			}
			if why != "" {
				intent.State = runstate.ReleaseCutStale
				intent.Detail = runstate.BoundReleaseCutText(fmt.Sprintf("no tag was written for %s at %s, and %s, so the gates no longer describe what would be tagged; the next pass cuts it afresh",
					intent.Version, short(intent.Commit), why))
				intent.UpdatedAt = c.now().UTC()
				return c.record(ctx, intent, runstate.StepRan, intent.Detail)
			}
		}
	}
	return c.publish(ctx, intent)
}

// NotesPath is where a release's notes live in the repository.
func NotesPath(version string) string { return "docs/releases/" + version + ".md" }

// namedLine is how a release's notes name the commit the release covers and is
// tagged at: "up to and including commit `<whole object name>`", as
// docs/releases/README.md asks the notes to say it. scripts/release-body.sh
// reads the same words.
var namedLine = regexp.MustCompile("up to and including commit `([0-9a-f]{40}(?:[0-9a-f]{24})?)`")

// NamedCommit reads the commit a release's notes name. Notes that name none,
// or name two different commits, are refused with the reason.
func NamedCommit(notes string) (string, error) {
	found := ""
	for _, match := range namedLine.FindAllStringSubmatch(notes, -1) {
		if found != "" && match[1] != found {
			return "", fmt.Errorf("they name two commits, %s and %s, and a release is tagged at one", short(found), short(match[1]))
		}
		found = match[1]
	}
	if found == "" {
		return "", errors.New("they name no commit for the tag; the notes say which commit the release covers in the words \"up to and including commit `<the commit's whole name>`\"")
	}
	return found, nil
}

// namedOnMain reads the commit the notes at head name, and whether origin's
// default branch holds it. A refusal over the notes comes back as why, said
// plainly; err is a Git command that could not answer.
func (c *Cutter) namedOnMain(ctx context.Context, text, head, notes, branch string) (commit, why string, err error) {
	commit, refusal := NamedCommit(text)
	if refusal != nil {
		return "", fmt.Sprintf("%s on origin/%s does not say where to tag: %v", notes, branch, refusal), nil
	}
	if _, err := c.git(ctx, c.Repository, gitTimeout, "cat-file", "-e", commit+"^{commit}"); err != nil {
		return "", fmt.Sprintf("%s on origin/%s names commit %s, which is not on origin/%s", notes, branch, short(commit), branch), nil
	}
	result, err := c.Runner.Run(ctx, execution.Command{
		Name: "git", Args: []string{"merge-base", "--is-ancestor", commit, head},
		Dir: c.Repository, Env: execution.GitEnvironment(nil), Timeout: gitTimeout,
	}, nil)
	if err != nil {
		return "", "", fmt.Errorf("whether origin/%s holds %s could not be read: %w", branch, short(commit), err)
	}
	switch {
	case result.Status == execution.ProcessSucceeded:
		return commit, "", nil
	case result.Status == execution.ProcessFailed && result.ExitCode == 1:
		return "", fmt.Sprintf("%s on origin/%s names commit %s, which is not on origin/%s", notes, branch, short(commit), branch), nil
	}
	return "", "", fmt.Errorf("whether origin/%s holds %s could not be read: the ancestry check %s", branch, short(commit), describe(result))
}

// The release page is composed by the release workflow as the tagged commit
// carries it (.github/workflows/release.yml, a tag push runs the workflow file
// of the tag's own commit), from the notes that commit's own tree holds or,
// where it holds none, from the notes on the default branch that name it. That
// second source is the variable below: scripts/release-body.sh reads the
// default branch's notes only where it reads it, and the workflow names the
// branch to read only where it sets it. A commit from before both carry it
// would publish its release with no notes, because the notes always land after
// the commit they name.
const (
	releaseBodyScript   = "scripts/release-body.sh"
	releaseWorkflow     = ".github/workflows/release.yml"
	notesFromMainMarker = "RELEASE_NOTES_FROM"
)

// publishesNotes says why a tag on commit would publish its release without
// its notes, or nothing where it would carry them: the commit's own tree holds
// the notes, or its release workflow and its release-body script both read them
// from the default branch. err is a Git command that could not answer.
func (c *Cutter) publishesNotes(ctx context.Context, version, commit string) (string, error) {
	_, present, err := c.blob(ctx, commit, NotesPath(version))
	if err != nil {
		return "", fmt.Errorf("whether commit %s carries %s could not be read: %w", short(commit), NotesPath(version), err)
	}
	if present {
		return "", nil
	}
	var missing []string
	for _, path := range []string{releaseWorkflow, releaseBodyScript} {
		_, held, err := c.blob(ctx, commit, path)
		if err != nil {
			return "", fmt.Errorf("whether commit %s carries %s could not be read: %w", short(commit), path, err)
		}
		if !held {
			missing = append(missing, path+" is not there")
			continue
		}
		text, err := c.git(ctx, c.Repository, gitTimeout, "show", commit+":"+path)
		if err != nil {
			return "", fmt.Errorf("%s at commit %s could not be read: %w", path, short(commit), err)
		}
		if !strings.Contains(text, notesFromMainMarker) {
			missing = append(missing, path+" there does not read notes from main")
		}
	}
	if len(missing) == 0 {
		return "", nil
	}
	return fmt.Sprintf("a release tagged there would be published without its notes: that commit does not carry %s, and %s. Notes for this release have to name a commit that can publish them",
		NotesPath(version), strings.Join(missing, ", and ")), nil
}

// publish writes the tag where it is not, pushes it, and reads it back. Each
// step is safe to repeat.
func (c *Cutter) publish(ctx context.Context, intent runstate.ReleaseCut) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepName}
	local, err := c.localTag(ctx, intent.Version)
	if err != nil {
		return failed(step, fmt.Sprintf("whether this repository holds %s could not be read: %v", intent.Version, err))
	}
	switch {
	case local == "":
		if err := c.tag(ctx, intent.Version, intent.Commit); err != nil {
			return c.unconfirmed(ctx, intent, fmt.Sprintf("the tag %s could not be written on %s: %v", intent.Version, short(intent.Commit), err))
		}
	case local != intent.Commit:
		return c.block(ctx, intent, fmt.Sprintf("this repository holds %s on %s, not on %s, which the cut checked", intent.Version, short(local), short(intent.Commit)))
	}
	pushErr := c.push(ctx, intent.Version)
	remote, present, err := c.remoteTag(ctx, intent.Version)
	switch {
	case err != nil:
		return c.unconfirmed(ctx, intent, fmt.Sprintf("%s was pushed%s, and origin could not be read back to confirm it: %v", intent.Version, failure(pushErr), err))
	case present && remote == intent.Commit:
		return c.confirmed(ctx, intent, fmt.Sprintf("pushed %s on %s", intent.Version, short(intent.Commit)))
	case present:
		return c.block(ctx, intent, fmt.Sprintf("origin holds %s on %s, not on %s, which the cut checked", intent.Version, short(remote), short(intent.Commit)))
	default:
		return c.unconfirmed(ctx, intent, fmt.Sprintf("%s was pushed%s, and origin does not hold it", intent.Version, failure(pushErr)))
	}
}

// unconfirmed counts one more pass that could not confirm the tag, and holds
// the cut for the Lead Product Manager at the bound.
func (c *Cutter) unconfirmed(ctx context.Context, intent runstate.ReleaseCut, why string) runstate.SweepStep {
	intent.UnconfirmedTurns++
	if intent.UnconfirmedTurns >= MaxUnconfirmedTurns {
		return c.block(ctx, intent, fmt.Sprintf("%d passes could not confirm %s on origin; the last said: %s", intent.UnconfirmedTurns, intent.Version, why))
	}
	intent.Detail = runstate.BoundReleaseCutText(fmt.Sprintf("%s; tried again on the next pass (%d of %d)", why, intent.UnconfirmedTurns, MaxUnconfirmedTurns))
	intent.UpdatedAt = c.now().UTC()
	return c.record(ctx, intent, runstate.StepRan, intent.Detail)
}

// block holds the cut for the Lead Product Manager. Nothing is moved or
// deleted: a tag of the version on another commit is somebody's, and choosing
// a new version is hers.
func (c *Cutter) block(ctx context.Context, intent runstate.ReleaseCut, why string) runstate.SweepStep {
	intent.State = runstate.ReleaseCutBlocked
	intent.Detail = runstate.BoundReleaseCutText(why + "; nothing was moved or deleted, and the release waits on the Lead Product Manager to choose a new version")
	intent.UpdatedAt = c.now().UTC()
	intent.Noted, intent.Reported = false, false
	return c.announced(ctx, intent)
}

// confirmed records the tag on origin and says so.
func (c *Cutter) confirmed(ctx context.Context, intent runstate.ReleaseCut, why string) runstate.SweepStep {
	intent.State = runstate.ReleaseCutPushed
	intent.Detail = runstate.BoundReleaseCutText(why)
	intent.UpdatedAt = c.now().UTC()
	intent.Noted, intent.Reported = false, false
	return c.announced(ctx, intent)
}

// handBack refuses a cut over its preparation and returns the release to the
// Lead Product Manager, once for each version of the notes.
func (c *Cutter) handBack(ctx context.Context, cuts []runstate.ReleaseCut, refused runstate.ReleaseCut, digest, why string) runstate.SweepStep {
	refused.Preparation = true
	refused.NotesDigest = digest
	refused.Detail = runstate.BoundReleaseCutText(fmt.Sprintf("%s was not cut and nothing was written: %s", refused.Version, why))
	told := notedBefore(cuts, refused.Version, func(cut runstate.ReleaseCut) bool {
		return cut.Preparation && cut.NotesDigest == digest && cut.Reported
	})
	refused.Noted, refused.Reported = told, told
	if told {
		return c.record(ctx, refused, runstate.StepRan, refused.Detail+"; the Lead Product Manager was already handed these notes back")
	}
	return c.announced(ctx, refused)
}

// announced records a cut and writes its note and report.
func (c *Cutter) announced(ctx context.Context, cut runstate.ReleaseCut) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepName}
	if err := c.Cuts.Put(cut); err != nil {
		return failed(step, fmt.Sprintf("%s; and that could not be recorded: %v", cut.Detail, err))
	}
	cut, problem := c.announce(ctx, cut)
	if problem != "" {
		return failed(step, cut.Detail+"; "+problem)
	}
	return ran(step, cut.Detail)
}

// record stores a cut and reports it as the step's outcome.
func (c *Cutter) record(ctx context.Context, cut runstate.ReleaseCut, outcome runstate.SweepStepOutcome, detail string) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepName}
	if err := c.Cuts.Put(cut); err != nil {
		return failed(step, fmt.Sprintf("%s; and that could not be recorded: %v", detail, err))
	}
	// A refusal goes on the release item; an intent still being published, or
	// one gone stale, is the pass's own business and says nothing until it
	// settles.
	if cut.State == runstate.ReleaseCutRefused && (!cut.Noted || !cut.Reported) {
		if _, problem := c.announce(ctx, cut); problem != "" {
			return failed(step, detail+"; "+problem)
		}
	}
	step.Outcome, step.Detail = outcome, detail
	return step
}

// announceOwed writes what earlier passes recorded and could not say, except on
// a parked release, which is said once the item is released.
func (c *Cutter) announceOwed(ctx context.Context, cuts []runstate.ReleaseCut, parked map[string]string) string {
	var problems []string
	for _, cut := range cuts {
		if cut.State == runstate.ReleaseCutIntent || cut.State == runstate.ReleaseCutStale || (cut.Noted && cut.Reported) {
			continue
		}
		if _, held := parked[cut.WorkItemID]; held {
			continue
		}
		if _, problem := c.announce(ctx, cut); problem != "" {
			problems = append(problems, problem)
		}
	}
	return strings.Join(problems, "; ")
}

// announce writes a cut's note on its release item and its report, each once,
// and records which were written.
func (c *Cutter) announce(ctx context.Context, cut runstate.ReleaseCut) (runstate.ReleaseCut, string) {
	var problems []string
	if !cut.Noted {
		if _, err := c.Tracker.RecordOutcome(ctx, cut.WorkItemID, c.note(cut)); err != nil {
			problems = append(problems, fmt.Sprintf("the note on %s could not be written, and is tried again on the next pass: %v", cut.WorkItemID, err))
		} else {
			cut.Noted = true
		}
	}
	if !cut.Reported {
		if err := c.report(cut); err != nil {
			problems = append(problems, fmt.Sprintf("the report could not be filed, and is tried again on the next pass: %v", err))
		} else {
			cut.Reported = true
		}
	}
	if err := c.Cuts.Put(cut); err != nil {
		problems = append(problems, fmt.Sprintf("what was said about %s could not be recorded: %v", cut.Version, err))
	}
	return cut, strings.Join(problems, "; ")
}

// note is what the release item is told.
func (c *Cutter) note(cut runstate.ReleaseCut) string {
	switch {
	case cut.State == runstate.ReleaseCutPushed:
		return fmt.Sprintf("The harness cut %s and pushed its tag to %s at %s, under its own identity, on commit %s. Every release check passed on that commit first. Run here: %s.%s The notes' readiness stamp ended in %s, pinned to %s, and matched a fresh reading. Cut by %s. This is the evidence this item's done condition asks for; the release step closes this item on its next pass where the run that landed its notes left it open for the tag, and otherwise the Lead Product Manager closes it.",
			cut.Version, c.remote(), local(cut.UpdatedAt), cut.Commit, strings.Join(cut.Gates, "; "), acceptedSays(cut.GitHubResults), orNone(cut.ReadinessVerdict), orNone(cut.ReadinessDefinition), orNone(cut.CutBy))
	case cut.State == runstate.ReleaseCutBlocked:
		return fmt.Sprintf("The harness did not finish cutting %s, and the release is held for the Lead Product Manager: %s.", cut.Version, cut.Detail)
	case cut.Preparation:
		return fmt.Sprintf("The harness did not cut %s, because its preparation is not on main: %s. This release's reviewed run drafts and curates docs/releases/%s.md, stamps it with yoyo conformance --notes --from-export, and lands both through review; the harness then cuts it on its next maintenance pass. It is handed back to the Lead Product Manager for that run.",
			cut.Version, cut.Detail, cut.Version)
	case len(cut.GitHubFailed) > 0:
		return fmt.Sprintf("The harness did not cut %s: %s. It asks GitHub again on every maintenance pass, and goes on once GitHub shows them passing on the same commit; it never runs them here to overrule GitHub.", cut.Version, cut.Detail)
	default:
		return fmt.Sprintf("The harness did not cut %s: %s. It tries again once main moves past %s.", cut.Version, cut.Detail, short(cut.ReadAtMain()))
	}
}

// report files the warning the channel says.
func (c *Cutter) report(cut runstate.ReleaseCut) error {
	if c.Reports == nil {
		return errors.New("no report pile is wired")
	}
	var message string
	switch {
	case cut.State == runstate.ReleaseCutPushed:
		message = fmt.Sprintf("The harness cut %s and pushed its tag to %s on %s, after every release check passed. The release workflow publishes it from that tag, and the release step closes %s where the run that landed its notes left it open for the tag.",
			cut.Version, c.remote(), short(cut.Commit), cut.WorkItemID)
	case cut.State == runstate.ReleaseCutBlocked:
		message = fmt.Sprintf("The harness stopped cutting %s: %s. The Lead Product Manager has to choose what happens to the release on %s.",
			cut.Version, cut.Detail, cut.WorkItemID)
	default:
		message = fmt.Sprintf("The harness did not cut %s: %s. The release item %s needs its reviewed run to land the notes and their readiness stamp before the harness can cut it.",
			cut.Version, cut.Detail, cut.WorkItemID)
	}
	id, err := report.NewID()
	if err != nil {
		return err
	}
	return c.Reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter,
		RunID: "release-cut:" + cut.Key(), WorkItemID: cut.WorkItemID, Build: c.Build,
		ProductID: c.Product, RepositoryID: c.RepositoryID, Severity: report.SeverityWarning,
		Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: c.now().UTC(),
	})
}

// gates runs scripts/cut-release.sh in its automatic mode, and then each check
// the plan leaves to be run here, through the same script, in a worktree of
// the cut's own detached at commit, handed the notes as origin's default
// branch holds them: the commit they name is older than the notes, so its own
// tree does not carry them. The notes are written beside the worktree rather
// than in it, so its tree stays the commit's. Both are removed afterwards
// however the gates ended, and what that cleared is returned beside how they
// ended so a failed cut can say it. What checks that failed printed is kept
// beside the worktree, and is not removed with it.
func (c *Cutter) gates(ctx context.Context, version, commit, notes string, plan checkPlan) (result execution.ProcessResult, output *cutOutput, cleared clearing, err error) {
	output = &cutOutput{mask: execution.NewRedactor(c.RedactValues...).WithSecretShapes()}
	if err := os.MkdirAll(c.WorkRoot, 0o700); err != nil {
		return result, output, cleared, fmt.Errorf("create %s: %w", c.WorkRoot, err)
	}
	// The directory is resolved once and then held, so the notes land in it
	// whatever replaces the path afterwards.
	resolved, err := filepath.EvalSymlinks(c.WorkRoot)
	if err != nil {
		return result, output, cleared, fmt.Errorf("resolve %s: %w", c.WorkRoot, err)
	}
	root, err := repowrite.OpenPinnedRoot(resolved)
	if err != nil {
		return result, output, cleared, fmt.Errorf("open %s: %w", c.WorkRoot, err)
	}
	defer root.Close()
	notesName := version + ".notes.md"
	if err := root.WriteFile(notesName, []byte(notes), 0o600, false); err != nil {
		return result, output, cleared, fmt.Errorf("write the notes the gates read beside the cut's worktree: %w", err)
	}
	defer func() { _ = root.Remove(notesName) }()
	path := filepath.Join(c.WorkRoot, version)
	// Whatever an interrupted or failed cut left at the path is removed before
	// this one is made; it holds nothing but a checkout of a commit and what the
	// gates built.
	if cleared = c.clearCheckout(ctx, root, version); cleared.err != nil {
		return result, output, cleared, errors.New("no checkout was made")
	}
	// Making the checkout can fail or time out part way and leave a folder too,
	// so the clearing covers it as well as the gates.
	defer func() {
		last := c.clearCheckout(context.WithoutCancel(ctx), root, version)
		cleared = clearing{removed: append(cleared.removed, last.removed...), err: last.err}
	}()
	if _, err := c.git(ctx, c.Repository, gitTimeout, "worktree", "add", "--detach", path, commit); err != nil {
		return result, output, cleared, err
	}
	environ := execution.ForgeEnvironment(c.Environ)
	environ = append(environ,
		"YOYODYNE_RELEASE_CUT=automatic",
		"YOYODYNE_RELEASE_NOTES="+filepath.Join(resolved, notesName),
		// Never BEADS_DIR: the script's other steps would inherit it, and the
		// walkthrough's bd init and bd create would reach the live tracker.
		// The script turns this into BEADS_DIR for the readiness check alone.
		// A commit whose script does not read it needs nothing: bd run in a
		// linked worktree finds the primary checkout's store by itself. The
		// allowlist above keeps every inherited BEADS_ and BD_ name out.
		"YOYODYNE_RELEASE_BEADS_DIR="+filepath.Join(c.Repository, ".beads"),
	)
	line := waitInLine{left: TurnWait}
	launch := func(turnFor string, settings ...string) error {
		result, err = c.takeTurn(ctx, &line, version, commit, turnFor, execution.Command{
			Name:    "bash",
			Args:    []string{filepath.Join(path, "scripts", "cut-release.sh"), version},
			Dir:     path,
			Env:     append(append([]string(nil), environ...), settings...),
			Timeout: CutTimeout,
		}, output.observe)
		return err
	}
	if !plan.listed {
		err = launch("scripts/cut-release.sh " + version)
	} else {
		err = launch("scripts/cut-release.sh "+version, "YOYODYNE_RELEASE_CHECKS=listed")
		for _, check := range plan.here {
			// Each says which commit it ran on, as the script does, and nothing
			// follows one that did not pass on the commit being cut.
			if err != nil || result.Status != execution.ProcessSucceeded || checkedCommit(result.Stdout) != commit {
				break
			}
			output.checks = append(output.checks, check.command)
			err = launch(check.command, "YOYODYNE_RELEASE_CHECK="+check.command)
		}
	}
	if err == nil && result.Status != execution.ProcessSucceeded && !preparation(result) {
		output.where = "what they printed is kept in " + filepath.Join(c.WorkRoot, outputName(version))
		if err := output.keep(root, version, commit, c.now()); err != nil {
			output.where = fmt.Sprintf("what they printed could not be kept, because %v", err)
		}
	}
	return result, output, cleared, err
}

// clearing is what clearing a cut's checkout removed, and why its path is not
// clear where it is not.
type clearing struct {
	removed []string
	err     error
}

// after says what was cleared, following separator, or nothing where there was
// nothing to clear.
func (d clearing) after(separator string) string {
	said := ""
	if len(d.removed) > 0 {
		said = separator + "the harness removed " + strings.Join(d.removed, " and ")
		if d.err == nil {
			said += ", so the next pass starts clean"
		}
	}
	if d.err != nil {
		said += fmt.Sprintf("%sthe harness could not clear its checkout folder, because %v", separator, d.err)
	}
	return said
}

// clearCheckout leaves nothing at the cut's checkout for version, the folder
// of that name in the held directory release checkouts are made in, and says
// what it removed. A worktree Git knows is removed through Git. A folder Git
// does not know as a worktree, as a checkout that timed out part way leaves, is
// removed from inside the held directory, so nothing outside it is reached. A
// name that is not one entry of that directory, a link, or a worktree Git still
// lists after removing it is refused and named rather than deleted.
func (c *Cutter) clearCheckout(ctx context.Context, root *repowrite.PinnedRoot, version string) clearing {
	path := filepath.Join(c.WorkRoot, version)
	if version == "" || version == "." || version == ".." || strings.ContainsAny(version, `/\`) {
		return clearing{err: fmt.Errorf("%s lies outside %s, the folder release checkouts are made in, so nothing there was removed", path, c.WorkRoot)}
	}
	info, err := root.Lstat(version)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return clearing{err: fmt.Errorf("read %s: %w", path, err)}
	}
	if !missing && info.Mode()&fs.ModeSymlink != 0 {
		return clearing{err: fmt.Errorf("%s is a link, not a folder the harness made, so the harness removed nothing there and cannot cut %s while it is in the way", path, version)}
	}
	// A "worktree add" that was killed leaves its worktree locked. Git will not
	// prune a locked entry, nor remove one whose folder or .git file is already
	// gone, so the lock goes first whatever is left of the folder.
	_, _ = c.git(ctx, c.Repository, gitTimeout, "worktree", "unlock", path)
	var cleared clearing
	if !missing {
		if _, err := c.git(ctx, c.Repository, gitTimeout, "worktree", "remove", "--force", "--force", path); err == nil {
			cleared.removed = append(cleared.removed, "the checkout "+path)
		}
	}
	_, _ = c.git(ctx, c.Repository, gitTimeout, "worktree", "prune")
	exists, err := root.Exists(version)
	if err != nil {
		cleared.err = fmt.Errorf("read %s: %w", path, err)
		return cleared
	}
	if !exists {
		return cleared
	}
	known, err := c.knownWorktree(ctx, filepath.Join(root.Path(), version))
	switch {
	case err != nil:
		cleared.err = fmt.Errorf("Git did not say whether it knows %s as a checkout, so the folder was left: %w", path, err)
	case known:
		cleared.err = fmt.Errorf("%s is a checkout Git knows and would not remove, so the folder was left", path)
	default:
		if err := root.RemoveAll(version); err != nil {
			cleared.err = fmt.Errorf("the leftover folder %s could not be removed: %w", path, err)
		} else {
			cleared.removed = append(cleared.removed, "the leftover folder "+path)
		}
	}
	return cleared
}

// knownWorktree reports whether Git lists a worktree at path, which is the
// held directory's real path joined with one name.
func (c *Cutter) knownWorktree(ctx context.Context, path string) (bool, error) {
	out, err := c.git(ctx, c.Repository, gitTimeout, "worktree", "list", "--porcelain")
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(out, "\n") {
		listed, found := strings.CutPrefix(line, "worktree ")
		if !found {
			continue
		}
		if real, err := filepath.EvalSymlinks(listed); err == nil {
			listed = real
		}
		if filepath.Clean(listed) == path {
			return true, nil
		}
	}
	return false, nil
}

func (c *Cutter) tag(ctx context.Context, version, commit string) error {
	name, email := gitworktree.HarnessIdentity()
	_, err := c.run(ctx, c.Repository, gitTimeout, append(execution.GitEnvironment(nil),
		"GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL="+email),
		"git", "-c", "user.name="+name, "-c", "user.email="+email, "tag", "-a", version, "-m", version, commit)
	return err
}

func (c *Cutter) push(ctx context.Context, version string) error {
	ref := "refs/tags/" + version
	_, err := c.run(ctx, c.Repository, pushTimeout, execution.ForgeEnvironment(nil), "git", "push", "--quiet", c.remote(), ref+":"+ref)
	return err
}

// remoteTag reads the commit origin's tag of a version names, and whether it
// has one at all.
func (c *Cutter) remoteTag(ctx context.Context, version string) (string, bool, error) {
	ref := "refs/tags/" + version
	out, err := c.run(ctx, c.Repository, pushTimeout, execution.ForgeEnvironment(nil), "git", "ls-remote", c.remote(), ref, ref+"^{}")
	if err != nil {
		return "", false, err
	}
	var direct, peeled string
	for _, line := range strings.Split(out, "\n") {
		object, name, found := strings.Cut(strings.TrimSpace(line), "\t")
		if !found {
			continue
		}
		switch name {
		case ref:
			direct = object
		case ref + "^{}":
			peeled = object
		}
	}
	if peeled != "" {
		return peeled, true, nil
	}
	return direct, direct != "", nil
}

// remoteHead reads the commit origin's branch is at, and fetches it so it is
// here to check out.
func (c *Cutter) remoteHead(ctx context.Context, branch string) (string, error) {
	ref := "refs/heads/" + branch
	out, err := c.run(ctx, c.Repository, pushTimeout, execution.ForgeEnvironment(nil), "git", "ls-remote", c.remote(), ref)
	if err != nil {
		return "", err
	}
	object, _, found := strings.Cut(strings.TrimSpace(out), "\t")
	if !found || object == "" {
		return "", fmt.Errorf("%s has no branch %s", c.remote(), branch)
	}
	if _, err := c.run(ctx, c.Repository, pushTimeout, execution.ForgeEnvironment(nil), "git", "fetch", "--quiet", c.remote(), ref); err != nil {
		return "", err
	}
	if _, err := c.git(ctx, c.Repository, gitTimeout, "cat-file", "-e", object+"^{commit}"); err != nil {
		return "", fmt.Errorf("origin/%s is at %s, which the fetch did not bring here", branch, object)
	}
	return object, nil
}

func (c *Cutter) defaultBranch(ctx context.Context) string {
	out, err := c.git(ctx, c.Repository, gitTimeout, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+c.remote()+"/HEAD")
	if branch := strings.TrimPrefix(strings.TrimSpace(out), c.remote()+"/"); err == nil && branch != "" {
		return branch
	}
	return "main"
}

func (c *Cutter) localTag(ctx context.Context, version string) (string, error) {
	result, err := c.Runner.Run(ctx, execution.Command{
		Name: "git", Args: []string{"rev-parse", "-q", "--verify", "refs/tags/" + version + "^{commit}"},
		Dir: c.Repository, Env: execution.GitEnvironment(nil), Timeout: gitTimeout,
	}, nil)
	if err != nil {
		return "", err
	}
	switch {
	case result.Status == execution.ProcessSucceeded:
		return strings.TrimSpace(result.Stdout), nil
	case result.Status == execution.ProcessFailed && result.ExitCode == 1 && strings.TrimSpace(result.Stderr) == "":
		return "", nil
	}
	return "", fmt.Errorf("git rev-parse %s", describe(result))
}

// blob reads the Git object name of a file at a commit, and whether it is
// there.
func (c *Cutter) blob(ctx context.Context, commit, path string) (string, bool, error) {
	result, err := c.Runner.Run(ctx, execution.Command{
		Name: "git", Args: []string{"rev-parse", "-q", "--verify", commit + ":" + path},
		Dir: c.Repository, Env: execution.GitEnvironment(nil), Timeout: gitTimeout,
	}, nil)
	if err != nil {
		return "", false, err
	}
	if result.Status == execution.ProcessSucceeded {
		return strings.TrimSpace(result.Stdout), true, nil
	}
	if result.Status == execution.ProcessFailed {
		return "", false, nil
	}
	return "", false, fmt.Errorf("git rev-parse %s", describe(result))
}

func (c *Cutter) committedAt(ctx context.Context, commit, path string) (time.Time, error) {
	out, err := c.git(ctx, c.Repository, gitTimeout, "log", "-1", "--format=%cI", commit, "--", path)
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339, strings.TrimSpace(out))
}

// The two lines of a readiness section the cut's gate compares, as
// internal/cli/conformance.go renders them and scripts/cut-release.sh reads
// them.
var (
	stampVerdict    = regexp.MustCompile("ended in \\*\\*([^*]+)\\*\\*")
	stampDefinition = regexp.MustCompile("Pinned to `([^`]+)`")
)

const (
	readinessBegin = "<!-- yoyodyne:release-readiness -->"
	readinessEnd   = "<!-- /yoyodyne:release-readiness -->"
)

// Stamp reads the verdict and definition a release's notes record in their
// readiness section.
func Stamp(notes string) (string, string, error) {
	start := strings.Index(notes, readinessBegin)
	if start == -1 {
		return "", "", errors.New("the notes carry no readiness section")
	}
	stop := strings.Index(notes[start:], readinessEnd)
	if stop == -1 {
		return "", "", errors.New("the notes open a readiness section and never close it")
	}
	section := notes[start : start+stop]
	verdict := stampVerdict.FindStringSubmatch(section)
	if verdict == nil {
		return "", "", errors.New("the readiness section carries no verdict")
	}
	definition := ""
	if pinned := stampDefinition.FindStringSubmatch(section); pinned != nil {
		definition = pinned[1]
	}
	return verdict[1], definition, nil
}

var checkedLine = regexp.MustCompile(`(?m)^checked commit: ([0-9a-f]{40,64})$`)

func checkedCommit(stdout string) string {
	if match := checkedLine.FindStringSubmatch(stdout); match != nil {
		return match[1]
	}
	return ""
}

// git runs one Git command in dir and returns its output, or an error saying
// how it ended.
func (c *Cutter) git(ctx context.Context, dir string, timeout time.Duration, args ...string) (string, error) {
	return c.run(ctx, dir, timeout, execution.GitEnvironment(nil), "git", args...)
}

func (c *Cutter) run(ctx context.Context, dir string, timeout time.Duration, env []string, name string, args ...string) (string, error) {
	result, err := c.Runner.Run(ctx, execution.Command{Name: name, Args: args, Dir: dir, Env: env, Timeout: timeout}, nil)
	if err != nil {
		return "", err
	}
	if result.Status != execution.ProcessSucceeded {
		return result.Stdout, fmt.Errorf("%s %s %s", name, firstWord(args), describe(result))
	}
	return result.Stdout, nil
}

func (c *Cutter) remote() string {
	if c.Remote != "" {
		return c.Remote
	}
	return "origin"
}

func (c *Cutter) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// notedBefore reports whether an earlier record of the version already said
// what this one would.
func notedBefore(cuts []runstate.ReleaseCut, version string, same func(runstate.ReleaseCut) bool) bool {
	for _, cut := range cuts {
		if cut.Version == version && cut.State == runstate.ReleaseCutRefused && cut.Noted && same(cut) {
			return true
		}
	}
	return false
}

// sameRefusal compares two refusals by what they say after the commit, so the
// same failed check at two commits, or at two times, is said once.
func sameRefusal(a, b string) bool {
	_, afterA, _ := strings.Cut(a, ": ")
	_, afterB, _ := strings.Cut(b, ": ")
	return comparableText(afterA) == comparableText(afterB)
}

func describe(result execution.ProcessResult) string {
	said := strings.TrimSpace(result.Stderr)
	if said == "" {
		said = strings.TrimSpace(result.Stdout)
	}
	ended := fmt.Sprintf("ended %s, exit %d", result.Status, result.ExitCode)
	if said == "" {
		return ended
	}
	return ended + ": " + oneline.Fold(said, maxDetailBytes)
}

// preparation reports a refusal over the release's notes or their stamp.
func preparation(result execution.ProcessResult) bool {
	return result.Status == execution.ProcessFailed && result.ExitCode == preparationExit
}

// lastWords is how the gates ended in a line: the script's own last refusal
// where it made one, and otherwise the end of what it said.
func lastWords(result execution.ProcessResult) string {
	if said := refusal(result); said != "" {
		return said
	}
	return describe(result)
}

// refusal is the script's own last refusal, or nothing where it made none.
func refusal(result execution.ProcessResult) string {
	for _, stream := range []string{result.Stderr, result.Stdout} {
		lines := strings.Split(strings.TrimSpace(stream), "\n")
		for index := len(lines) - 1; index >= 0; index-- {
			if line := strings.TrimSpace(lines[index]); strings.HasPrefix(line, "cut-release: ") {
				return strings.TrimPrefix(line, "cut-release: ")
			}
		}
	}
	return ""
}

func failure(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf(" (the push said: %v)", err)
}

func firstWord(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

// humanPass is the step under approvals.releases: human. A person cuts the
// release, so nothing is run or tagged; what the pass still does is close each
// release held open for its tag once the remote holds it, and say once on each
// still owed that the cut is the operator's (owed.go).
func (c *Cutter) humanPass(ctx context.Context) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepName}
	const human = "approvals.releases is human, so a release the Lead Product Manager decided is cut by a person with make release"
	if c.Runner == nil || c.Tracker == nil {
		return skipped(step, human)
	}
	items, err := c.Tracker.List(ctx, "")
	if err != nil {
		return failed(step, fmt.Sprintf("%s; the tracker could not be read, so no release held open for its tag was closed: %v", human, err))
	}
	settled, problems := c.settleOwed(ctx, items)
	switch {
	case len(problems) > 0:
		return failed(step, prefixed(strings.Join(append(settled, problems...), "; "), human))
	case len(settled) > 0:
		return ran(step, prefixed(strings.Join(settled, "; "), human))
	}
	return skipped(step, human)
}

func nonEmpty(text string) []string {
	if text == "" {
		return nil
	}
	return []string{text}
}

func prefixed(owed, detail string) string {
	if owed == "" {
		return detail
	}
	return detail + "; and " + owed
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.In(time.Local).Date()
	by, bm, bd := b.In(time.Local).Date()
	return ay == by && am == bm && ad == bd
}

// local is a moment in the operator's local time, with the zone named.
func local(at time.Time) string { return at.In(time.Local).Format("2006-01-02 15:04 MST") }

func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

func orNone(text string) string {
	if strings.TrimSpace(text) == "" {
		return "nothing recorded"
	}
	return text
}

func skipped(step runstate.SweepStep, detail string) runstate.SweepStep {
	step.Outcome, step.Detail = runstate.StepSkipped, detail
	return step
}

func ran(step runstate.SweepStep, detail string) runstate.SweepStep {
	step.Outcome, step.Detail = runstate.StepRan, detail
	return step
}

func failed(step runstate.SweepStep, detail string) runstate.SweepStep {
	step.Outcome, step.Detail = runstate.StepFailed, detail
	return step
}
