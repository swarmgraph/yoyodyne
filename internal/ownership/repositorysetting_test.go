package ownership

import (
	"errors"
	"strings"
	"testing"
)

const mergeQueueReading = `read from the forge at 09:12 PDT on October 21, 2026: branch protection on main (the default branch): on, requiring the checks "build"; ruleset "main merge queue" (active) applies to main with the rules merge_queue, pull_request; the forge's merge queue is required on main`

func readingWorld(reads *int) StepWorld {
	return StepWorld{RepositorySettings: func() (string, error) {
		*reads++
		return mergeQueueReading, nil
	}}
}

// Report 9ddf6ca6 asked the operator to confirm that main requires GitHub's
// merge queue, which the harness can read for itself.
func TestAConfirmOnlyRepositorySettingAskIsRefusedWithTheReading(t *testing.T) {
	t.Parallel()
	for _, step := range []string{
		"Please confirm that main requires GitHub's merge queue.",
		"Check whether the default branch requires the build check.",
		"Does main require the merge queue?",
		"Tell us whether auto-merge is allowed on the repository.",
	} {
		reads := 0
		err := CheckOperatorStep(OperatorRepositorySetting, step, nil, readingWorld(&reads))
		if err == nil {
			t.Errorf("%q was let stand, want it refused as asking only to confirm", step)
			continue
		}
		if !strings.Contains(err.Error(), `ruleset "main merge queue" (active)`) || !strings.Contains(err.Error(), "ask him for the change itself") {
			t.Errorf("%q refused as %q, want the refusal to carry the reading and say to ask for the change", step, err)
		}
		if reads != 1 {
			t.Errorf("%q read the forge %d times, want once", step, reads)
		}
	}
}

func TestARepositorySettingChangeAskCarriesTheReadValue(t *testing.T) {
	t.Parallel()
	step := "Remove the merge_queue rule from the \"main merge queue\" ruleset on main, so the harness can merge its pull requests again."
	reads := 0
	world := readingWorld(&reads)
	if err := CheckOperatorStep(OperatorRepositorySetting, step, nil, world); err != nil {
		t.Fatalf("a change ask was refused: %v", err)
	}
	if reads != 0 {
		t.Fatalf("checking a change ask read the forge %d times, want none", reads)
	}
	recorded := WithRepositoryReading(OperatorRepositorySetting, step, world)
	if !strings.HasPrefix(recorded, step) || !strings.Contains(recorded, RepositoryReadingHeading+", "+mergeQueueReading) {
		t.Fatalf("recorded as %q, want the ask followed by the reading", recorded)
	}
	if again := WithRepositoryReading(OperatorRepositorySetting, recorded, world); again != recorded {
		t.Fatalf("a request already carrying a reading was given a second: %q", again)
	}
	if other := WithRepositoryReading(OperatorCredential, step, world); other != step {
		t.Fatalf("a request under another reason was changed: %q", other)
	}
}

func TestARepositorySettingAskTheHarnessCannotReadStands(t *testing.T) {
	t.Parallel()
	world := StepWorld{RepositorySettings: func() (string, error) { return "", errors.New("ask the forge: HTTP 502") }}
	step := "Confirm that main requires the merge queue."
	if err := CheckOperatorStep(OperatorRepositorySetting, step, nil, world); err != nil {
		t.Fatalf("a confirm ask the harness could not check was refused: %v", err)
	}
	if recorded := WithRepositoryReading(OperatorRepositorySetting, step, world); !strings.Contains(recorded, "could not read them") || !strings.Contains(recorded, "HTTP 502") {
		t.Fatalf("recorded as %q, want it to say the settings could not be read and why", recorded)
	}
	if err := CheckOperatorStep(OperatorRepositorySetting, step, nil, StepWorld{}); err != nil {
		t.Fatalf("a world with no forge refused: %v", err)
	}
}

func TestConfirmOnly(t *testing.T) {
	t.Parallel()
	for step, want := range map[string]bool{
		"Confirm that main requires the merge queue.":                           true,
		"Is the build check required on main?":                                  true,
		"Enable auto-merge in the repository's settings.":                       false,
		"Turn off the merge queue on main; confirm once done.":                  false,
		"Give the harness's token the right to close pull requests.":            false,
		"Main requires the merge queue, which the harness's token cannot lift.": false,
	} {
		if got := ConfirmOnly(step); got != want {
			t.Errorf("ConfirmOnly(%q) = %t, want %t", step, got, want)
		}
	}
}
