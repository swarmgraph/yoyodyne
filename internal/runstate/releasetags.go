package runstate

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// MaxReleaseTagsLooked is the most release tags one pass looks at, newest
// first (docs/designs/unpublished-release-tags.md, section 1).
const MaxReleaseTagsLooked = 5

// ReleaseTagReading is what the release step of one maintenance pass found of
// the release tags newer than the newest published release. It is worked out
// again on every pass from GitHub and remembers nothing between passes; a
// surface reads the newest pass that carries one.
type ReleaseTagReading struct {
	ReadAt time.Time `json:"read_at"`
	// Problem says why nothing could be read on this pass, such as GitHub not
	// answering the list of releases. A reading with a problem decides nothing
	// about any tag.
	Problem string `json:"problem,omitempty"`
	// NewestPublished is the newest version with a published release, which
	// the install script and the download page give, and empty where there is
	// none.
	NewestPublished string `json:"newest_published,omitempty"`
	// Looked is every tag the step looked at and had its questions answered
	// for, published or not.
	Looked []string `json:"looked,omitempty"`
	// Unpublished is the tags among them that count as unpublished.
	Unpublished []UnpublishedReleaseTag `json:"unpublished,omitempty"`
	// Unanswered is the tags looked at whose questions GitHub did not answer,
	// each with why. Nothing is decided about them on this pass.
	Unanswered []UnansweredReleaseTag `json:"unanswered,omitempty"`
}

// UnansweredReleaseTag is one tag GitHub could not be asked about.
type UnansweredReleaseTag struct {
	Tag string `json:"tag"`
	Why string `json:"why"`
}

// UnpublishedReleaseTag is one release tag with no published release.
type UnpublishedReleaseTag struct {
	Tag    string `json:"tag"`
	Commit string `json:"commit"`
	// PushedAt is when the tag was made, and zero where GitHub did not say.
	PushedAt time.Time `json:"pushed_at,omitempty"`
	// Run is the release workflow's newest run for the tagged commit, and nil
	// where GitHub holds none.
	Run *ReleaseTagRun `json:"run,omitempty"`
	// Cause is what decides who acts next (ownership.UnpublishedTagCause).
	Cause ownership.UnpublishedTagCause `json:"cause"`
	// Asked is what the step asked of GitHub on this pass, in plain words, and
	// AskedAt when; both are empty where it asked nothing.
	Asked   string    `json:"asked,omitempty"`
	AskedAt time.Time `json:"asked_at,omitempty"`
	// InstallGives is the newest published version, which the install script
	// still gives while this tag is unpublished.
	InstallGives string `json:"install_gives,omitempty"`
}

// ReleaseTagRun is one run of the release workflow, as the step read it.
type ReleaseTagRun struct {
	ID         int64     `json:"id"`
	Status     string    `json:"status"`
	Conclusion string    `json:"conclusion,omitempty"`
	Attempt    int       `json:"attempt"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at,omitempty"`
}

// Validate refuses a reading that looks at more tags than a pass may, or a tag
// with no name or a cause outside the vocabulary.
func (r ReleaseTagReading) Validate() error {
	var problems []error
	if len(r.Looked)+len(r.Unanswered) > MaxReleaseTagsLooked {
		problems = append(problems, fmt.Errorf("%d release tags looked at in one pass, limit is %d", len(r.Looked)+len(r.Unanswered), MaxReleaseTagsLooked))
	}
	for _, tag := range r.Unpublished {
		if strings.TrimSpace(tag.Tag) == "" {
			problems = append(problems, errors.New("an unpublished release tag names no tag"))
		}
		if !tag.Cause.Valid() {
			problems = append(problems, fmt.Errorf("unpublished release tag %s has cause %q, which this harness does not name", tag.Tag, tag.Cause))
		}
	}
	if len(r.Problem) > MaxSweepTextBytes {
		problems = append(problems, fmt.Errorf("release tag reading problem is %d bytes, limit is %d", len(r.Problem), MaxSweepTextBytes))
	}
	return errors.Join(problems...)
}

// Says is the tag in plain words: when it was pushed, how its newest release
// run ended, what that leaves the install script giving, and what the harness
// asked of GitHub.
func (t UnpublishedReleaseTag) Says() string {
	var said strings.Builder
	said.WriteString("The " + t.Tag + " tag was pushed")
	if !t.PushedAt.IsZero() {
		said.WriteString(" at " + LocalStamp(t.PushedAt))
	}
	switch run := t.Run; {
	case run == nil:
		said.WriteString(", and GitHub holds no run of its release workflow")
	case !strings.EqualFold(run.Status, "completed"):
		fmt.Fprintf(&said, ", and its release workflow has not finished: it is %s, on attempt %d, started %s", plainRunState(run.Status), run.Attempt, LocalStamp(run.CreatedAt))
	default:
		fmt.Fprintf(&said, ", and its release workflow %s", plainConclusion(run.Conclusion))
		if !run.UpdatedAt.IsZero() {
			said.WriteString(" at " + LocalStamp(run.UpdatedAt))
		}
		if run.Attempt > 1 {
			fmt.Fprintf(&said, " on attempt %d", run.Attempt)
		}
	}
	said.WriteString(", so no release was published")
	if t.InstallGives != "" {
		said.WriteString(" and the install script still gives " + t.InstallGives)
	}
	said.WriteString(".")
	if t.Asked != "" {
		said.WriteString(" The harness " + t.Asked)
		if !t.AskedAt.IsZero() {
			said.WriteString(" at " + LocalStamp(t.AskedAt))
		}
		said.WriteString(".")
	}
	return said.String()
}

func plainConclusion(conclusion string) string {
	switch strings.ToLower(conclusion) {
	case "cancelled":
		return "was cancelled"
	case "timed_out":
		return "ran past its time limit"
	case "failure":
		return "failed"
	case "success":
		return "succeeded without publishing a release"
	case "":
		return "ended without saying how"
	}
	return "ended " + strings.ReplaceAll(strings.ToLower(conclusion), "_", " ")
}

func plainRunState(status string) string {
	switch strings.ToLower(status) {
	case "queued", "waiting", "pending", "requested":
		return "waiting to start"
	case "in_progress":
		return "running"
	}
	return strings.ReplaceAll(strings.ToLower(status), "_", " ")
}
