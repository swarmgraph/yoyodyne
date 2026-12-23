package readmodel

// A pushed release tag GitHub holds no published release for, read from the
// release step of the maintenance passes (docs/designs/unpublished-release-tags.md,
// section 5). The step works the reading out again on every pass, so the
// notice clears by itself once the release is published or the tag is gone.

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/releasecut"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxReleaseReadingsBack is how many earlier readings a tag GitHub did not
// answer about on the newest one is looked for in.
const maxReleaseReadingsBack = 50

// ReadUnpublishedTags is one entry per release tag with no published release,
// as the newest maintenance pass that read the tags found them. A tag GitHub
// did not answer about on that pass keeps what the newest earlier reading that
// did answer said of it, so a question that went unanswered neither raises nor
// clears a notice.
func ReadUnpublishedTags(sources Sources) ([]Attention, string) {
	if sources.Sweeps == nil {
		return nil, ""
	}
	recorded, _, err := sources.Sweeps.List()
	problem := ""
	if err != nil {
		problem = fmt.Sprintf("the maintenance passes' records could not be read to the end, so whether a release tag went unpublished may be older than shown: %v", err)
	}
	var entries []Attention
	for _, tag := range UnpublishedTags(recorded) {
		entries = append(entries, unpublishedTagAttention(tag))
	}
	return entries, problem
}

// UnpublishedTags derives the tags from the pass records, as
// ReadUnpublishedTags says.
func UnpublishedTags(recorded []runstate.Sweep) []runstate.UnpublishedReleaseTag {
	var readings []*runstate.ReleaseTagReading
	for index := len(recorded) - 1; index >= 0 && len(readings) < maxReleaseReadingsBack; index-- {
		pass := recorded[index]
		if pass.Task != config.MaintenanceTaskName || !pass.HarnessPass() {
			continue
		}
		for _, step := range pass.Steps {
			if step.Name == releasecut.StepName && step.ReleaseTags != nil && step.ReleaseTags.Problem == "" {
				readings = append(readings, step.ReleaseTags)
			}
		}
	}
	if len(readings) == 0 {
		return nil
	}
	newest := readings[0]
	var tags []runstate.UnpublishedReleaseTag
	tags = append(tags, newest.Unpublished...)
	for _, unanswered := range newest.Unanswered {
		for _, earlier := range readings[1:] {
			if found, decided := decidedIn(earlier, unanswered.Tag); decided {
				if found != nil {
					tags = append(tags, *found)
				}
				break
			}
		}
	}
	return tags
}

// decidedIn is what a reading decided about a tag: whether it answered about
// it at all, and the tag where it counted as unpublished.
func decidedIn(reading *runstate.ReleaseTagReading, tag string) (*runstate.UnpublishedReleaseTag, bool) {
	for index := range reading.Unpublished {
		if reading.Unpublished[index].Tag == tag {
			return &reading.Unpublished[index], true
		}
	}
	for _, looked := range reading.Looked {
		if looked == tag {
			return nil, true
		}
	}
	return nil, false
}

// unpublishedTagAttention is one tag as the attention line carries it. The tag
// is the ID.
func unpublishedTagAttention(tag runstate.UnpublishedReleaseTag) Attention {
	return resolved(Attention{
		Kind:           AttentionUnpublishedTag,
		ID:             tag.Tag,
		UnpublishedTag: &tag,
	})
}
