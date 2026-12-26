package ownership

import (
	"fmt"
	"regexp"
	"strings"
)

// A request naming the operator for "repository-setting" is checked against
// what the harness can read of the repository's settings on the forge: a
// branch's protection, the rulesets that apply to it, and its merge settings
// (StepWorld.RepositorySettings). Asking a person for what the harness can read
// is a defect under the operator's rule, so a request that only asks him to
// confirm a setting is refused with what the harness read, and a request for a
// change is recorded with the setting's current value beside it
// (WithRepositoryReading), so he is asked for the change and can see what it
// changes.

// RepositoryReadingHeading opens the reading appended to a request, so a
// request that already carries one is not given a second.
const RepositoryReadingHeading = "What the harness read of the repository's settings"

var (
	// confirmWords are the words a request asks to be told something in.
	confirmWords = regexp.MustCompile(`(?i)\b(confirm|confirms|confirming|confirmation|verify|verifies|double-check|check (whether|that|if|on)|whether|find out|look up|let (me|us|her|him|them) know|tell (me|us|her|him|them) (whether|if|what|which))\b`)
	// questionForm is a sentence that asks whether something is so.
	questionForm = regexp.MustCompile(`(?i)(^|[.!?:;]\s+)(is|are|does|do|has|have|was|were)\b[^.!?]*\?`)
	// changeWords are the words a request asks for a setting to change in.
	// "require" and "allow" are left out: they describe a setting as often as
	// they ask for one ("confirm that main requires the merge queue").
	changeWords = regexp.MustCompile(`(?i)\b(enable|disable|turn (it |them |\w+ )?(on|off)|switch (it |them |\w+ )?(on|off)|add|remove|delete|change|set|grant|give|revoke|create|rename|raise|lower|edit|drop|take (it |them |\w+ )?out|replace)\b`)
)

// ConfirmOnly reports whether a request's words only ask to be told what a
// setting is, rather than for the setting to change.
func ConfirmOnly(step string) bool {
	if changeWords.MatchString(step) {
		return false
	}
	return confirmWords.MatchString(step) || questionForm.MatchString(step)
}

// checkRepositorySettingStep refuses a "repository-setting" request that only
// asks the operator to confirm a setting the harness read. Where the settings
// cannot be read the request is let stand, because a check that cannot look
// refuses nothing; the reading's absence is said where the request is recorded
// (WithRepositoryReading).
func checkRepositorySettingStep(step string, remedy *PersonOnlyRemedy, world StepWorld) error {
	if world.RepositorySettings == nil {
		return nil
	}
	texts := step
	if remedy != nil {
		texts = strings.Join([]string{step, remedy.Step}, " ")
	}
	if !ConfirmOnly(texts) {
		return nil
	}
	reading, err := world.RepositorySettings()
	if err != nil {
		return nil
	}
	return fmt.Errorf("it asks the operator only to confirm a repository setting, and the harness read the settings itself, so nothing waits on him: %s. Where a setting has to change, ask him for the change itself in ordinary words, and the setting's current value is shown to him beside it", reading)
}

// WithRepositoryReading is the words a "repository-setting" request is
// recorded with: its own, then what the harness read of the repository's
// settings, so the operator sees the current value beside the change he is
// asked for. Where the settings could not be read it says so and why. A request
// under any other reason, one already carrying a reading, and a world that
// cannot read the forge are returned as they are.
func WithRepositoryReading(reason OperatorReason, step string, world StepWorld) string {
	if reason != OperatorRepositorySetting || world.RepositorySettings == nil || strings.Contains(step, RepositoryReadingHeading) {
		return step
	}
	reading, err := world.RepositorySettings()
	if err != nil {
		return fmt.Sprintf("%s\n\n%s: it could not read them, so the current value is not shown (%s).", strings.TrimSpace(step), RepositoryReadingHeading, strings.Join(strings.Fields(err.Error()), " "))
	}
	return fmt.Sprintf("%s\n\n%s, %s.", strings.TrimSpace(step), RepositoryReadingHeading, reading)
}
