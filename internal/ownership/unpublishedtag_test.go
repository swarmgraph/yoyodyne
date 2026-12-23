package ownership

import "testing"

// An unpublished release tag is the harness's while its one run again is due
// or going, the Lead Product Manager's once that is spent or would not help,
// and the operator's only where GitHub refused the run again for the token's
// access, under repository-setting.
func TestAnUnpublishedTagNamesTheOperatorOnlyForARefusedRunAgain(t *testing.T) {
	t.Parallel()
	want := map[UnpublishedTagCause]Mover{
		UnpublishedTagRerunDue:     MoverHarness,
		UnpublishedTagRerunGoing:   MoverHarness,
		UnpublishedTagFailed:       MoverProductManager,
		UnpublishedTagRerunFailed:  MoverProductManager,
		UnpublishedTagNoRun:        MoverProductManager,
		UnpublishedTagRerunRefused: MoverOperator,
	}
	if len(want) != len(UnpublishedTagCauses()) {
		t.Fatalf("the test covers %d causes and the vocabulary has %d", len(want), len(UnpublishedTagCauses()))
	}
	for _, cause := range UnpublishedTagCauses() {
		got := ResolveUnpublishedTag(cause)
		if got.Owner != want[cause] || got.Remedy == "" {
			t.Errorf("%s: ResolveUnpublishedTag = %+v, want owner %s with a remedy", cause, got, want[cause])
		}
		if got.Owner.IsOperator() != (cause == UnpublishedTagRerunRefused) {
			t.Errorf("%s: names the operator = %v", cause, got.Owner.IsOperator())
		}
		if got.Owner.IsOperator() && got.Reason != OperatorRepositorySetting {
			t.Errorf("%s: reason = %q, want %q", cause, got.Reason, OperatorRepositorySetting)
		}
	}
	if got := ResolveUnpublishedTag("something-nobody-named"); got.Owner != MoverProductManager {
		t.Errorf("an unknown cause resolved to %+v, want the Lead Product Manager to classify it", got)
	}
}
