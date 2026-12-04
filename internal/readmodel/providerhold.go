package readmodel

// The two holds the harness places on one provider's roles when its installed
// CLI will not run what those roles are launched with: developers held on the
// launch settings (runstate.NewLaunchSettingsHoldStore), and reviewers and
// reading architects held on the guard in front of their tools
// (runstate.NewReadingGuardHoldStore). Both are recorded once for the product
// and lift by themselves once a check finds the CLI fixed, so neither is a
// decision anybody has to make; but while one stands a whole class of work
// waits, and a person reading `yoyo status`, the dashboard, or the factory
// health check has to be able to see that without having read the one
// critical report the hold filed when it opened. So each is an entry on the
// attention line and a factory problem, said in the sentence the hold's own
// record states it in.

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// providerHolds is what the two hold records say, as one reading found them.
type providerHolds struct {
	entries []Attention
	problem string
}

// readProviderHolds reads both records. A source that is not wired says
// nothing either way, as an optional source does; one that cannot be read is
// said as a problem rather than as no hold.
func readProviderHolds(sources Sources) providerHolds {
	var read providerHolds
	for _, held := range []struct {
		id     string
		source LaunchSettingsHolds
		names  string
	}{
		{HoldLaunchSettings, sources.LaunchSettingsHolds, "whether developers are held on their provider's launch settings"},
		{HoldReadingGuard, sources.ReadingGuardHolds, "whether reviewers and reading architects are held on their provider's guard"},
	} {
		if held.source == nil {
			continue
		}
		hold, standing, err := held.source.Standing()
		if err != nil {
			read.problem = joinProblems(read.problem, fmt.Sprintf("%s could not be read: %v", held.names, err))
			continue
		}
		if standing {
			read.entries = append(read.entries, providerHoldAttention(held.id, hold))
		}
	}
	return read
}

// providerHoldAttention is one provider hold as the attention line carries it.
func providerHoldAttention(id string, hold runstate.LaunchSettingsHold) Attention {
	return resolved(Attention{Kind: AttentionHold, ID: id, ProviderHold: &hold})
}

// providerHoldSwitch is the ownership registry's name for the hold an entry's
// ID names.
func providerHoldSwitch(id string) ownership.HoldSwitch {
	if id == HoldReadingGuard {
		return ownership.ReadingGuardHold
	}
	return ownership.LaunchSettingsHold
}

// providerHoldWhat is the hold in the sentence its record states it in: which
// provider, what is waiting, why, and since when.
func providerHoldWhat(id string, hold runstate.LaunchSettingsHold) string {
	if id == HoldReadingGuard {
		return hold.SaysReading()
	}
	return hold.Says()
}

// providerHoldWhose is whose move it is and what lifts the hold.
func providerHoldWhose(id string, mover Mover) string {
	if id == HoldReadingGuard {
		return mover.Possessive() + " — it lifts by itself once a reviewer or reading architect starts on that provider, which is the check finding the guard in force again, or once a new harness build replaces it; " +
			"what a person does is fix the installed CLI or the machine's policy, and nothing is released by hand. Developers carry on meanwhile"
	}
	return mover.Possessive() + " — it lifts by itself once a check finds the settings in force again, at the first dispatch after the probe interval, or on a new harness build; " +
		"what a person does is fix the installed CLI or the machine's policy, and nothing is released by hand. Developers on other providers carry on meanwhile"
}
