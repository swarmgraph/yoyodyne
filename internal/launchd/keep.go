package launchd

// Keeping the product's agent written: the decision the supervisor's
// maintenance pass takes on every pass, under the design for the launch agent
// kept by the supervisor (docs/designs/launch-agent-kept-by-the-supervisor.md).
// It decides whether to write the agent, compares the file on disk with the
// one wanted, and writes it through Agent.Install. It runs launchctl only to
// read which jobs are turned off: launchd reads every file in the launch agents
// folder at login, so the written file starts the factory at the next login,
// and loading or unloading the job from the supervisor gains nothing (the
// design's section "When the supervisor writes it" says why).

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MaxWritesADay is how many times the agent is written in 24 hours before the
// pass stops writing it: something that keeps removing the file is not fought
// at every pass.
const MaxWritesADay = 3

// KeepOutcome is what one keeping came to.
type KeepOutcome string

const (
	// KeepSkipped is a condition for writing that did not hold.
	KeepSkipped KeepOutcome = "skipped"
	// KeepLeft is a file on disk that is left as it is.
	KeepLeft KeepOutcome = "left"
	// KeepWrote is the file written.
	KeepWrote KeepOutcome = "wrote"
	// KeepFailed is a write, or a read the decision needed, that failed.
	KeepFailed KeepOutcome = "failed"
)

// The reasons a keeping gives, one for each way it can end.
const (
	KeepNotMacOS         = "not-macos"
	KeepServicesOff      = "services-off"
	KeepTurnedOff        = "turned-off"
	KeepDeclined         = "declined"
	KeepTemporaryFolder  = "temporary-folder"
	KeepWriteLimit       = "write-limit"
	KeepAlreadyWanted    = "already-wanted"
	KeepOtherCheckout    = "other-checkout"
	KeepMissing          = "missing"
	KeepMissingProgram   = "missing-program"
	KeepMissingOtherConf = "missing-other-configuration"
	KeepStale            = "stale"
	KeepUnreadable       = "unreadable"
	KeepDisabledUnread   = "disabled-unread"
	KeepNoHome           = "no-home"
	KeepWriteFailed      = "write-failed"
)

// KeepRequest is what the decision is given.
type KeepRequest struct {
	// Agent is the product's agent, Wanted the spec it should hold, and Config
	// the configuration file this supervisor reads.
	Agent  *Agent
	Wanted Spec
	Config string
	// GOOS is the system the supervisor runs on, and ServicesOn whether the
	// configuration's services section turns any service on.
	GOOS       string
	ServicesOn bool
	// Declined is a person's decline, where one is recorded, and WritesADay how
	// many writes were made in the 24 hours before now.
	Declined   bool
	WritesADay int
	// TemporaryFolders are the folders a configuration or binary under which is
	// never made to start at login; nil is TemporaryFolders().
	TemporaryFolders []string
	// Exists reports whether a file is there; nil reads the disk.
	Exists func(path string) bool
}

// Kept is what the decision came to.
type Kept struct {
	Outcome KeepOutcome
	// Reason is one of the Keep reasons above, and Says the same in words.
	Reason string
	Says   string
	// Previous is what the file on disk named before a write replaced it, in
	// words, and empty for a write of a missing file.
	Previous string
	// Path is the file, and Program and Config what the wanted agent names.
	Path    string
	Program string
	Config  string
}

// TemporaryFolders are the system temporary folder and the usual names for
// it on macOS. A scratch project or a test build is not made to start at every
// login.
func TemporaryFolders() []string {
	folders := []string{"/tmp", "/private/tmp", "/var/folders", "/private/var/folders"}
	if system := os.TempDir(); system != "" {
		folders = append(folders, system)
	}
	return folders
}

// Keep decides whether the product's agent is written, and writes it where it
// should be. The conditions are checked in the design's order; the limit of
// MaxWritesADay is checked only once a write is found to be needed, so a file
// already as wanted is reported as left alone rather than as held back.
func Keep(ctx context.Context, request KeepRequest) Kept {
	kept := Kept{Program: request.Wanted.Program, Config: request.Config}
	if request.Agent != nil {
		kept.Path = request.Agent.Path
	}
	skip := func(reason, says string) Kept {
		kept.Outcome, kept.Reason, kept.Says = KeepSkipped, reason, says
		return kept
	}
	fail := func(reason, says string) Kept {
		kept.Outcome, kept.Reason, kept.Says = KeepFailed, reason, says
		return kept
	}
	if request.GOOS != "darwin" {
		return skip(KeepNotMacOS, "this system has no launchd, so nothing starts the product at login on it")
	}
	if !request.ServicesOn {
		return skip(KeepServicesOff, "the configuration's services section turns no service on, so the launch agent is not written")
	}
	if request.Agent == nil || request.Agent.Path == "" {
		return fail(KeepNoHome, "the home directory could not be resolved, so where the launch agent would be is not known")
	}
	disabled, err := request.Agent.Disabled(ctx)
	if err != nil {
		return fail(KeepDisabledUnread, fmt.Sprintf("whether launchd has turned the launch agent %s off could not be read, so it was not written: %v", request.Agent.Label, err))
	}
	if disabled {
		return skip(KeepTurnedOff, fmt.Sprintf("launchd lists the launch agent %s as turned off, so it is left off", request.Agent.Label))
	}
	if request.Declined {
		return skip(KeepDeclined, "a person declined the launch agent in `yoyo setup`, so the supervisor does not write it; `yoyo setup --launch-agent` changes that")
	}
	folders := request.TemporaryFolders
	if folders == nil {
		folders = TemporaryFolders()
	}
	for _, named := range []struct{ what, path string }{{"configuration", request.Config}, {"binary", request.Wanted.Program}} {
		if folder, under := underAny(named.path, folders); under {
			return skip(KeepTemporaryFolder, fmt.Sprintf("the %s %s is under the temporary folder %s, so this product is not made to start at every login; `yoyo setup --launch-agent` makes it start anyway", named.what, named.path, folder))
		}
	}
	exists := request.Exists
	if exists == nil {
		exists = func(path string) bool {
			_, err := os.Stat(path)
			return err == nil
		}
	}

	wanted := Render(request.Wanted)
	installed, found, err := request.Agent.Installed()
	if err != nil {
		return fail(KeepUnreadable, fmt.Sprintf("the launch agent at %s could not be read, so it was not written: %v", request.Agent.Path, err))
	}
	reason, says := KeepMissing, "it was missing"
	if found {
		if Same(installed, wanted) {
			kept.Outcome, kept.Reason = KeepLeft, KeepAlreadyWanted
			kept.Says = fmt.Sprintf("the launch agent at %s is the one wanted, so it is left as it is", request.Agent.Path)
			return kept
		}
		reason, says, kept.Previous = stale(installed, request.Config, request.Wanted.Program, exists)
		if reason == KeepOtherCheckout {
			kept.Outcome, kept.Reason = KeepLeft, KeepOtherCheckout
			kept.Says = fmt.Sprintf("the launch agent at %s starts another checkout of this product, %s, which exists, so it is left as it is", request.Agent.Path, kept.Previous)
			return kept
		}
	}
	if request.WritesADay >= MaxWritesADay {
		return skip(KeepWriteLimit, fmt.Sprintf("the launch agent has been put back %d times in the last 24 hours and keeps going missing or changing; something on this machine is removing it, so it is not written again until 24 hours after the first of those writes", request.WritesADay))
	}
	if err := request.Agent.Install(wanted); err != nil {
		return fail(KeepWriteFailed, fmt.Sprintf("the supervisor could not write the launch agent at %s: %v", request.Agent.Path, err))
	}
	kept.Outcome, kept.Reason = KeepWrote, reason
	kept.Says = fmt.Sprintf("wrote the launch agent %s at %s, because %s; it runs %s for %s, and starts the product at the next login", request.Agent.Label, request.Agent.Path, says, request.Wanted.Program, request.Config)
	return kept
}

// stale reads what an installed agent that is not the one wanted names, and
// says why it is replaced, or that it is another checkout's and is left. Its
// last answer is what the old file named, in words.
func stale(installed []byte, config, program string, exists func(string) bool) (reason, says, previous string) {
	args, err := ProgramArguments(installed)
	if err != nil {
		return KeepStale, "it could not be read as a launch agent (" + err.Error() + ")", "nothing that could be read"
	}
	oldProgram := args[0]
	oldConfig := ""
	for index := 1; index+1 < len(args); index++ {
		if args[index] == "--config" {
			oldConfig = args[index+1]
			break
		}
	}
	previous = "the program " + oldProgram
	if oldConfig != "" {
		previous += " with the configuration " + oldConfig
	}
	if !exists(oldProgram) {
		return KeepMissingProgram, "it named the program " + oldProgram + ", which does not exist", previous
	}
	if oldConfig != config {
		if oldConfig != "" && exists(oldConfig) {
			return KeepOtherCheckout, "", oldConfig
		}
		if oldConfig == "" {
			return KeepMissingOtherConf, "it named no configuration file", previous
		}
		return KeepMissingOtherConf, "it named the configuration " + oldConfig + ", which no longer exists", previous
	}
	if oldProgram != program {
		return KeepStale, "it named the binary " + oldProgram + " rather than " + program, previous
	}
	return KeepStale, "it differed from the one wanted, such as in its log or its working directory", previous
}

// underAny reports the folder a path is under, where it is under one.
func underAny(path string, folders []string) (string, bool) {
	if path == "" {
		return "", false
	}
	clean := filepath.Clean(path)
	for _, folder := range folders {
		if folder == "" {
			continue
		}
		folder = filepath.Clean(folder)
		if clean == folder || strings.HasPrefix(clean, strings.TrimSuffix(folder, string(filepath.Separator))+string(filepath.Separator)) {
			return folder, true
		}
	}
	return "", false
}
