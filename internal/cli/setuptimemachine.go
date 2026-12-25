package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doctor"
	"github.com/mason-bryant/yoyodyne/internal/timemachine"
)

// ensureTimeMachineExclusions keeps the folders the factory fills and empties
// every hour out of Time Machine, so its local snapshots do not hold on to
// every file the factory deletes (docs/designs/low-disk-space.md, section 6).
// Where the machine has no tmutil there is nothing to keep them out of, and
// the step is left out of the walk entirely.
//
// Marking a folder needs no administrator password, and nothing else depends
// on it, so a folder tmutil refuses is said and the walk goes on. A folder that
// is not there yet is left for the walk after a run has made it: marking is
// kept on the folder itself, so creating one here only to mark it would put
// folders in place before what owns them has made them.
func (s *setup) ensureTimeMachineExclusions(ctx context.Context, resolved config.Resolved) setupStep {
	tool := timemachine.Tool{Runner: s.runner, LookPath: s.lookPath}
	if _, present := tool.Present(); !present {
		return setupStep{}
	}
	// Held to the checkout's marker as every command that opens the state
	// root is; a root that disagrees with it leaves out the folders under it,
	// and the state finding of the diagnosis says why.
	stateRoot, _ := readProductStateRoot(resolved, s.getenv, s.homeDir, s.goos)
	temporary := os.TempDir()
	if s.temporaryDirectory != nil {
		temporary = s.temporaryDirectory()
	}

	var already, wanted, absent []timemachine.Folder
	for _, folder := range doctor.TimeMachineFolders(resolved, stateRoot, temporary) {
		if info, err := os.Stat(folder.Path); err != nil || !info.IsDir() {
			absent = append(absent, folder)
			continue
		}
		if kept, err := tool.Excluded(ctx, folder.Path); err == nil && kept {
			already = append(already, folder)
			continue
		}
		wanted = append(wanted, folder)
	}
	later := ""
	if len(absent) > 0 {
		later = "not there yet, and excluded by the next yoyo setup once a run has made them: " + describeFolders(absent)
	}

	if len(wanted) == 0 {
		if len(already) == 0 {
			return setupStep{
				Step:    stepTimeMachine,
				Status:  setupSkipped,
				Summary: "none of the folders the factory fills and empties is there yet, so none was excluded from Time Machine",
				Detail:  later,
				Remedy:  s.setupCommand(),
			}
		}
		return setupStep{
			Step:    stepTimeMachine,
			Status:  setupAlready,
			Summary: "the folders the factory fills and empties are already excluded from Time Machine",
			Detail:  joinDetail(describeFolders(already), later),
		}
	}

	remedy := "tmutil addexclusion " + quotedFolders(wanted)
	question := fmt.Sprintf("Exclude %s from Time Machine? The factory writes and deletes many gigabytes an hour there, and each local snapshot keeps what it deleted for about a day", describeFolders(wanted))
	if !s.ask.confirm(question, true) {
		return setupStep{
			Step:    stepTimeMachine,
			Status:  setupSkipped,
			Summary: "Time Machine still keeps " + describeFolders(wanted),
			Detail:  later,
			Remedy:  remedy,
		}
	}
	var marked, refused []timemachine.Folder
	var reasons []string
	for _, folder := range wanted {
		if err := tool.Exclude(ctx, folder.Path); err != nil {
			refused = append(refused, folder)
			reasons = append(reasons, fmt.Sprintf("%s: %v", folder.Path, err))
			continue
		}
		marked = append(marked, folder)
	}
	if len(refused) > 0 {
		summary := "tmutil would not exclude " + describeFolders(refused) + " from Time Machine"
		if len(marked) > 0 {
			summary = "excluded " + describeFolders(marked) + " from Time Machine; " + summary
		}
		return setupStep{
			Step:    stepTimeMachine,
			Status:  setupHandedOff,
			Summary: summary,
			Detail:  joinDetail(strings.Join(reasons, "; "), later),
			Remedy:  "tmutil addexclusion " + quotedFolders(refused),
		}
	}
	return setupStep{
		Step:    stepTimeMachine,
		Status:  setupDone,
		Summary: "excluded " + describeFolders(marked) + " from Time Machine",
		Detail:  later,
	}
}

func describeFolders(folders []timemachine.Folder) string {
	named := make([]string, 0, len(folders))
	for _, folder := range folders {
		named = append(named, fmt.Sprintf("%s (%s)", folder.What, folder.Path))
	}
	return strings.Join(named, ", ")
}

func quotedFolders(folders []timemachine.Folder) string {
	quoted := make([]string, 0, len(folders))
	for _, folder := range folders {
		quoted = append(quoted, shellQuote(folder.Path))
	}
	return strings.Join(quoted, " ")
}

func joinDetail(parts ...string) string {
	var kept []string
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "; ")
}
