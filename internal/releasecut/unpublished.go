package releasecut

// Finding a release tag GitHub holds no published release for, on every
// maintenance pass, under either setting of approvals.releases
// (docs/designs/unpublished-release-tags.md). The step lists the remote's
// release tags, looks at those newer than the newest published release, at
// most MaxReleaseTagsLooked of them, newest first, and asks GitHub of each
// whether its release workflow ran and how it ended. A first attempt that was
// cancelled, timed out, or is stuck past UnpublishedAfter is run again once:
// GitHub's own attempt number is what keeps it to once, so nothing is
// remembered here. What it found is recorded on the step itself
// (runstate.ReleaseTagReading), which every surface reads from the newest
// pass, and a warning report is filed when a tag first counts as unpublished
// and again when its owner changes, and a note when it clears. A question
// GitHub did not answer decides nothing about its tag.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// UnpublishedAfter is how long a release run may go on, or a tag go without
// one, before the tag counts as unpublished. It is four times the release job's
// own limit of 30 minutes, and longer than the checks it waits on and that job
// together, so a run still going after it is stuck rather than slow. It is
// held in code, as docs/decisions/limits-held-in-code.md says limits of this
// kind are.
const UnpublishedAfter = 2 * time.Hour

// releaseTagShape is a release tag, spelled as scripts/cut-release.sh and
// scripts/release-notes.sh spell it.
var releaseTagShape = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// tagNoticeRun is what an unpublished tag's reports carry as their run, so the
// step finds the ones it filed for a tag by asking the report pile.
const tagNoticeRun = "release-tag:"

// ReleaseForge is what the step asks GitHub. It is satisfied by publish.GitHub.
type ReleaseForge interface {
	RemoteTags(ctx context.Context) ([]publish.RemoteTag, error)
	PublishedReleases(ctx context.Context) (map[string]bool, error)
	ReleaseRuns(ctx context.Context, commit string) ([]publish.ReleaseRun, error)
	TagDate(ctx context.Context, tag publish.RemoteTag) (time.Time, error)
	RunReleaseAgain(ctx context.Context, run publish.ReleaseRun) error
}

// ReportPile is the report pile as the step reads it, to know which notices it
// has already filed. It is satisfied by *runstate.ReportStore.
type ReportPile interface {
	List() ([]report.Report, error)
}

// readTags is the step's reading of the release tags, and what it says about
// them on the step's detail. It reads nothing where no forge is wired.
func (c *Cutter) readTags(ctx context.Context) (*runstate.ReleaseTagReading, string) {
	if c.Forge == nil {
		return nil, ""
	}
	now := c.now()
	reading := &runstate.ReleaseTagReading{ReadAt: now.UTC()}
	tags, err := c.Forge.RemoteTags(ctx)
	if err != nil {
		reading.Problem = oneline.Fold(fmt.Sprintf("the tags on %s could not be listed: %v", c.remote(), err), maxDetailBytes)
		return reading, "whether every release tag was published is not known on this pass: " + reading.Problem
	}
	published, err := c.Forge.PublishedReleases(ctx)
	if err != nil {
		reading.Problem = oneline.Fold(fmt.Sprintf("GitHub's releases could not be read: %v", err), maxDetailBytes)
		return reading, "whether every release tag was published is not known on this pass: " + reading.Problem
	}
	newest, candidates := tagsToLookAt(tags, published)
	reading.NewestPublished = newest
	paused := c.paused()
	for _, tag := range candidates {
		found, why := c.lookAt(ctx, tag, now, paused)
		if why != "" {
			reading.Unanswered = append(reading.Unanswered, runstate.UnansweredReleaseTag{Tag: tag.Name, Why: oneline.Fold(why, maxDetailBytes)})
			continue
		}
		reading.Looked = append(reading.Looked, tag.Name)
		if found != nil {
			found.InstallGives = newest
			reading.Unpublished = append(reading.Unpublished, *found)
		}
	}
	said := c.tell(reading, tags, published)
	return reading, strings.Join(append([]string{summarizeTags(reading)}, said...), "; ")
}

// tagsToLookAt is the newest release tag with a published release, and the
// release tags newer than it, newest first, at most MaxReleaseTagsLooked.
func tagsToLookAt(tags []publish.RemoteTag, published map[string]bool) (string, []publish.RemoteTag) {
	var shaped []publish.RemoteTag
	for _, tag := range tags {
		if releaseTagShape.MatchString(tag.Name) {
			shaped = append(shaped, tag)
		}
	}
	sort.SliceStable(shaped, func(i, j int) bool { return newerVersion(shaped[i].Name, shaped[j].Name) })
	var candidates []publish.RemoteTag
	for _, tag := range shaped {
		if published[tag.Name] {
			return tag.Name, candidates
		}
		if len(candidates) < runstate.MaxReleaseTagsLooked {
			candidates = append(candidates, tag)
		}
	}
	return "", candidates
}

func newerVersion(a, b string) bool {
	x, y := semver(a), semver(b)
	for k := range x {
		if x[k] != y[k] {
			return x[k] > y[k]
		}
	}
	return false
}

// lookAt asks GitHub about one tag with no published release, and returns it
// where it counts as unpublished, or why GitHub could not be asked.
func (c *Cutter) lookAt(ctx context.Context, tag publish.RemoteTag, now time.Time, paused bool) (*runstate.UnpublishedReleaseTag, string) {
	runs, err := c.Forge.ReleaseRuns(ctx, tag.Commit)
	if err != nil {
		return nil, err.Error()
	}
	pushed, dateErr := c.Forge.TagDate(ctx, tag)
	if len(runs) == 0 {
		if dateErr != nil {
			return nil, dateErr.Error()
		}
		if now.Sub(pushed) < UnpublishedAfter {
			return nil, ""
		}
		return &runstate.UnpublishedReleaseTag{Tag: tag.Name, Commit: tag.Commit, PushedAt: pushed.UTC(), Cause: ownership.UnpublishedTagNoRun}, ""
	}
	run := runs[0]
	cause, again := judgeRun(run, now)
	if cause == "" {
		return nil, ""
	}
	found := &runstate.UnpublishedReleaseTag{Tag: tag.Name, Commit: tag.Commit, Cause: cause, Run: &runstate.ReleaseTagRun{
		ID: run.ID, Status: run.Status, Conclusion: run.Conclusion, Attempt: run.Attempt,
		CreatedAt: run.CreatedAt.UTC(), UpdatedAt: run.UpdatedAt.UTC(),
	}}
	if dateErr == nil {
		found.PushedAt = pushed.UTC()
	}
	if !again {
		return found, ""
	}
	if paused {
		found.Asked = "has not asked GitHub to run it again while the operator's pause stands"
		return found, ""
	}
	found.AskedAt = now.UTC()
	err = c.Forge.RunReleaseAgain(ctx, run)
	switch {
	case errors.Is(err, publish.ErrForgeAccessRefused):
		found.Cause = ownership.UnpublishedTagRerunRefused
		found.Asked = "asked GitHub to run it again, and GitHub refused because the harness's token may not run workflows on the repository"
	case err != nil:
		found.Asked = "asked GitHub to run it again, and it did not, so it asks again on the next pass: " + oneline.Fold(err.Error(), maxDetailBytes)
	default:
		found.Cause = ownership.UnpublishedTagRerunGoing
		found.Asked = "asked GitHub to run it again"
	}
	return found, ""
}

// judgeRun is what a tag's newest release run, with no release published,
// says: the cause where the tag counts as unpublished, empty where it does
// not yet, and whether the harness runs it again. Only a first attempt is run
// again, so GitHub's attempt number keeps the harness to one run again.
func judgeRun(run publish.ReleaseRun, now time.Time) (ownership.UnpublishedTagCause, bool) {
	first := run.Attempt <= 1
	if !run.Ended() {
		started := run.StartedAt
		if started.IsZero() {
			started = run.CreatedAt
		}
		switch {
		case now.Sub(started) < UnpublishedAfter && first:
			return "", false
		case now.Sub(started) < UnpublishedAfter:
			return ownership.UnpublishedTagRerunGoing, false
		case first:
			return ownership.UnpublishedTagRerunDue, true
		}
		return ownership.UnpublishedTagRerunFailed, false
	}
	switch strings.ToLower(run.Conclusion) {
	case "cancelled", "timed_out":
		if first {
			return ownership.UnpublishedTagRerunDue, true
		}
		return ownership.UnpublishedTagRerunFailed, false
	}
	if first {
		return ownership.UnpublishedTagFailed, false
	}
	return ownership.UnpublishedTagRerunFailed, false
}

// paused reports the operator's pause placed, which holds the run again; a
// pause that cannot be read is treated as placed.
func (c *Cutter) paused() bool {
	if c.Holds == nil {
		return false
	}
	_, held, err := c.Holds.Held()
	return held || err != nil
}

// tell files a warning when a tag first counts as unpublished and again when
// its owner changes, and a note when a notice clears, knowing which it has
// filed by asking the report pile. It returns what went wrong, for the step's
// detail.
func (c *Cutter) tell(reading *runstate.ReleaseTagReading, tags []publish.RemoteTag, published map[string]bool) []string {
	pile, ok := c.Reports.(ReportPile)
	if !ok {
		if len(reading.Unpublished) == 0 {
			return nil
		}
		return []string{"no report pile is wired that can be read, so nobody was told of an unpublished release tag"}
	}
	filed, err := pile.List()
	if err != nil {
		return []string{fmt.Sprintf("the report pile could not be read, so nobody was told of a change to an unpublished release tag on this pass: %v", err)}
	}
	latest := map[string]report.Report{}
	for _, filedReport := range filed {
		tag, _, ok := strings.Cut(strings.TrimPrefix(filedReport.RunID, tagNoticeRun), "@")
		if !ok || !strings.HasPrefix(filedReport.RunID, tagNoticeRun) || filedReport.ProductID != c.Product {
			continue
		}
		if earlier, seen := latest[tag]; !seen || !filedReport.RecordedAt.Before(earlier.RecordedAt) {
			latest[tag] = filedReport
		}
	}
	var problems []string
	standing := map[string]bool{}
	for _, tag := range reading.Unpublished {
		standing[tag.Tag] = true
		answer := ownership.ResolveUnpublishedTag(tag.Cause)
		run := tagNoticeRun + tag.Tag + "@" + string(answer.Owner)
		if earlier, seen := latest[tag.Tag]; seen && earlier.RunID == run {
			continue
		}
		if err := c.fileTagReport(run, report.SeverityWarning, tagNotice(tag, answer), addressed(answer.Owner)); err != nil {
			problems = append(problems, fmt.Sprintf("nobody was told %s is unpublished, and the next pass tries again: %v", tag.Tag, err))
		}
	}
	unanswered := map[string]bool{}
	for _, tag := range reading.Unanswered {
		unanswered[tag.Tag] = true
	}
	looked := map[string]bool{}
	for _, tag := range reading.Looked {
		looked[tag] = true
	}
	onRemote := map[string]bool{}
	for _, tag := range tags {
		onRemote[tag.Name] = true
	}
	names := make([]string, 0, len(latest))
	for tag := range latest {
		names = append(names, tag)
	}
	sort.Strings(names)
	for _, tag := range names {
		if strings.HasSuffix(latest[tag].RunID, "@cleared") || standing[tag] || unanswered[tag] {
			continue
		}
		var why string
		switch {
		case published[tag]:
			why = "its release is published"
		case !onRemote[tag]:
			why = "the tag is no longer on " + c.remote()
		case looked[tag]:
			why = "GitHub now holds a release run for it that has not yet run past its time"
		default:
			why = fmt.Sprintf("a newer version, %s, has a published release", reading.NewestPublished)
		}
		message := fmt.Sprintf("The %s tag no longer counts as unpublished: %s.", tag, why)
		if err := c.fileTagReport(tagNoticeRun+tag+"@cleared", report.SeverityNote, message, ""); err != nil {
			problems = append(problems, fmt.Sprintf("nobody was told the notice on %s cleared, and the next pass tries again: %v", tag, err))
		}
	}
	return problems
}

// tagNotice is the warning for one unpublished tag: what happened, and what
// its owner has to do. A notice naming the operator opens with his reason.
func tagNotice(tag runstate.UnpublishedReleaseTag, answer ownership.Answer) string {
	said := tag.Says()
	switch {
	case answer.Owner.IsOperator():
		return string(answer.Reason) + ": " + answer.Remedy + ". " + said
	case answer.Owner == ownership.MoverHarness:
		// The harness's remedies open with "nothing: ", which the lead-in
		// already says.
		return said + " Nothing is asked of anybody yet: " + strings.TrimPrefix(answer.Remedy, "nothing: ") + "."
	}
	return said + " The Lead Product Manager has to " + answer.Remedy + "."
}

// addressed is the role a notice is for, and empty where its owner is not a
// role a report can be addressed to.
func addressed(owner ownership.Mover) domain.AgentRole {
	role := domain.AgentRole(owner)
	for _, known := range report.Addressees() {
		if role == known {
			return role
		}
	}
	return ""
}

func (c *Cutter) fileTagReport(run string, severity report.Severity, message string, role domain.AgentRole) error {
	id, err := report.NewID()
	if err != nil {
		return err
	}
	return c.Reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter, For: role,
		RunID: run, Build: c.Build, ProductID: c.Product, RepositoryID: c.RepositoryID, Severity: severity,
		Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: c.now().UTC(),
	})
}

// summarizeTags is the reading in a line, for the step's detail.
func summarizeTags(reading *runstate.ReleaseTagReading) string {
	var parts []string
	if len(reading.Unpublished) == 0 {
		parts = append(parts, "every release tag newer than the newest published release is published or still inside its time")
	}
	for _, tag := range reading.Unpublished {
		parts = append(parts, fmt.Sprintf("%s has no published release: %s", tag.Tag, plainCause(tag.Cause)))
	}
	for _, tag := range reading.Unanswered {
		parts = append(parts, fmt.Sprintf("GitHub did not answer about %s, so nothing is decided about it on this pass: %s", tag.Tag, tag.Why))
	}
	return strings.Join(parts, "; ")
}

// plainCause is a cause in words, for the step's detail.
func plainCause(cause ownership.UnpublishedTagCause) string {
	switch cause {
	case ownership.UnpublishedTagRerunDue:
		return "its release workflow is to be run again by the harness"
	case ownership.UnpublishedTagRerunGoing:
		return "its release workflow is running again"
	case ownership.UnpublishedTagFailed:
		return "its release workflow failed, so the Lead Product Manager decides on a replacement version"
	case ownership.UnpublishedTagRerunFailed:
		return "its release workflow was run again and still did not publish it, so the Lead Product Manager decides on a replacement version"
	case ownership.UnpublishedTagNoRun:
		return "GitHub holds no run of its release workflow, so the Lead Product Manager decides on a replacement version"
	case ownership.UnpublishedTagRerunRefused:
		return "GitHub refused to run its release workflow again because the harness's token may not run workflows"
	}
	return "for a reason this harness does not name"
}
