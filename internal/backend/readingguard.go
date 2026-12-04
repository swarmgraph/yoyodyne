package backend

import "errors"

// ReadingGuardRefusal is a reviewer's or reading architect's session an adapter
// did not start because the installed provider would not run the guard that
// keeps the session's shell to Git and its reads inside its checkout. The
// adapter's own error implements it, so a caller that does not import the
// adapter can tell this refusal from any other failure.
//
// It matters to a caller because the cause is the provider's installation and
// not the work: a CLI upgrade or a machine policy that turns hooks off refuses
// every reading session alike, so a caller that treated each refusal as a
// failed review would fail every review separately. The callers hold reading
// sessions on that provider once for the product instead
// (runstate.ReadingGuardHoldStore).
type ReadingGuardRefusal interface {
	error
	// ReadingGuardFinding is what the check found: the provider's version and
	// each reason the guard was not in force. A check that could not be made at
	// all names nothing, and is not this refusal.
	ReadingGuardFinding() LaunchSettingsCheck
}

// ReadingGuardRefused reports an error that is, or wraps, a reading session the
// adapter refused because the guard was found not in force, and what the check
// found. A check that could not be made at all — the CLI did not answer in
// time — is not reported: it says nothing about the guard, and is left to fail
// as any other failure to start does.
func ReadingGuardRefused(err error) (LaunchSettingsCheck, bool) {
	var refused ReadingGuardRefusal
	if !errors.As(err, &refused) {
		return LaunchSettingsCheck{}, false
	}
	found := refused.ReadingGuardFinding()
	if found.InForce() {
		return LaunchSettingsCheck{}, false
	}
	return found, true
}
