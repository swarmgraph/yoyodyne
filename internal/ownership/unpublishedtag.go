package ownership

// Who moves a release tag GitHub holds no published release for, as a closed
// vocabulary (docs/designs/unpublished-release-tags.md, section 4). The release
// step of the maintenance pass works out which cause stands for each tag and
// records it; every surface asks here who moves it.

// KindUnpublishedTag is a pushed release tag with no published release. The
// tag is the ID.
const KindUnpublishedTag Kind = "unpublished-release-tag"

// UnpublishedTagCause is why a release tag has no published release, in the
// terms that decide who acts next.
type UnpublishedTagCause string

const (
	// UnpublishedTagRerunDue is a release run that was cancelled, timed out, or
	// is stuck past its limit on its first attempt, which the harness runs
	// again once.
	UnpublishedTagRerunDue UnpublishedTagCause = "run-again-due"
	// UnpublishedTagRerunGoing is the harness's one run again still going.
	UnpublishedTagRerunGoing UnpublishedTagCause = "run-again-going"
	// UnpublishedTagFailed is a release run that failed, or that ended
	// successfully without a release being published, so running it again
	// would meet the same fault.
	UnpublishedTagFailed UnpublishedTagCause = "failed"
	// UnpublishedTagRerunFailed is a run that was already run again and still
	// ended, or stuck, without publishing.
	UnpublishedTagRerunFailed UnpublishedTagCause = "run-again-failed"
	// UnpublishedTagNoRun is a tag GitHub holds no release run for at all.
	UnpublishedTagNoRun UnpublishedTagCause = "no-run"
	// UnpublishedTagRerunRefused is GitHub refusing the run again because the
	// harness's token may not run workflows on the repository.
	UnpublishedTagRerunRefused UnpublishedTagCause = "run-again-refused"
)

// UnpublishedTagCauses is the whole vocabulary.
func UnpublishedTagCauses() []UnpublishedTagCause {
	return []UnpublishedTagCause{UnpublishedTagRerunDue, UnpublishedTagRerunGoing, UnpublishedTagFailed,
		UnpublishedTagRerunFailed, UnpublishedTagNoRun, UnpublishedTagRerunRefused}
}

// Valid reports a cause of the vocabulary.
func (c UnpublishedTagCause) Valid() bool {
	for _, known := range UnpublishedTagCauses() {
		if c == known {
			return true
		}
	}
	return false
}

// ResolveUnpublishedTag is who moves an unpublished tag of one cause.
func ResolveUnpublishedTag(cause UnpublishedTagCause) Answer {
	return Resolve(KindUnpublishedTag, Record{UnpublishedTag: cause})
}

// unpublishedTagRule is who moves an unpublished release tag. The harness owns
// it while its one run again is due or going. The Lead Product Manager owns it
// once that is spent, or where running again would not help: she decides on a
// replacement version, and admits the workflow's fix first where the workflow
// is what is broken. The operator is named only where GitHub refused the run
// again for the token's access, which is a repository setting only a person
// can change.
func unpublishedTagRule(r Record) (Answer, bool) {
	const replace = "decide on a replacement version, as any release is decided, admitting the release workflow's fix first where the workflow is what is broken, and record the decision with a note on the old version's release item"
	switch r.UnpublishedTag {
	case UnpublishedTagRerunDue:
		return owned(MoverHarness, "nothing: the release step asks GitHub to run the release workflow again, once, on its next pass", "")
	case UnpublishedTagRerunGoing:
		return owned(MoverHarness, "nothing: the release workflow is running again, and the notice clears once it publishes the release", "")
	case UnpublishedTagFailed, UnpublishedTagRerunFailed, UnpublishedTagNoRun:
		return owned(MoverProductManager, replace, "")
	case UnpublishedTagRerunRefused:
		return operator(OperatorRepositorySetting, "give the harness's GitHub token permission to run Actions workflows on the repository; the release step then runs the release workflow again by itself", "")
	}
	return Answer{}, false
}
