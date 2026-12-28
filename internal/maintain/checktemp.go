package maintain

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The temporary folders step (docs/designs/low-disk-space.md, section 5). Each
// check the harness starts is given a temporary folder of its own and removes it
// as it ends (internal/checks, checktemp.go); a check killed with the harness,
// or a folder that could not be removed, leaves one behind. Test runs also
// leave the Go command's own build folders in the temporary folders they were
// given. This step removes both:
//
//   - each folder under checks.CheckTemporaryFolder in the harness's temporary
//     folder whose run or check is not going. A run's folder is judged by the
//     run's lease, as the leftovers step judges a run, and held while it is
//     removed so nothing of the run starts meanwhile; a merge queue candidate's
//     by its queue's worker lease, held the same way; a check of the main branch
//     by whether this process's run of main's checks is under way, and, because
//     that check's name says nothing of which factory ran it, only once nothing
//     in it has changed for the age below as well; the live sandbox checks'
//     (sandboxchecks.go) by that age alone. A folder whose run or queue
//     cannot be found or read is left, with the reason;
//   - in the harness's temporary folder and each provider session's temporary
//     folder the harness knows, each Go build folder (goBuildFolder) in which
//     nothing has changed for execution.temp_leftover_age_hours. A test binary
//     runs from such a folder without changing it for as long as the test runs,
//     so the age, which configuration loading holds to twice the longest check
//     time limit, is what keeps one a running check uses safe. Which processes
//     have a folder open is not asked: on macOS an ordinary process cannot
//     reliably see that.
//
// Every removal goes through the pinned temporary folder it is in, so nothing
// outside it is removed and a link is removed as a link. The step says each
// folder removed, the space freed, and each folder left with why. A pass cut
// short by a restart leaves what it had not reached for the next.

// StepTemporaryFolders is the step that clears what checks left in the
// harness's temporary folders.
const StepTemporaryFolders = "temporary-folders"

// goBuildFolder is the name of the Go command's temporary build work folder.
// Only names of build tools the harness already sets up for go on this list.
var goBuildFolder = regexp.MustCompile(`^go-build[0-9]+$`)

// TemporaryFolderRuns finds the runs a check's folder may belong to, and takes
// a run's lease where nothing holds it. It is satisfied by *runstate.Store.
type TemporaryFolderRuns interface {
	RunIDsBeginning(prefix string) ([]string, error)
	TryIdleRun(runID string) (*runstate.Lease, bool, error)
}

// TemporaryFolderQueues finds the merge queue entry a candidate's check folder
// belongs to, and takes its queue's worker lease. It is satisfied by
// *runstate.MergeQueueStore.
type TemporaryFolderQueues interface {
	Keys() ([]runstate.MergeQueueKey, error)
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
	LeaseWorker(ctx context.Context, key runstate.MergeQueueKey) (*runstate.Lease, bool, error)
}

// TemporaryFolders clears what checks left in the harness's temporary folders.
type TemporaryFolders struct {
	// Root is the harness's temporary folder; empty is the system's.
	Root string
	// SessionFolders are the provider sessions' temporary folders the harness
	// knows (ProviderSessionTemporaryFolders); one that is not there is passed
	// over.
	SessionFolders []string
	Runs           TemporaryFolderRuns
	Queues         TemporaryFolderQueues
	// MainCheck is this process's run of main's checks, where one is wired.
	MainCheck Underway
	// Age is execution.temp_leftover_age_hours as a duration.
	Age time.Duration
	Now func() time.Time
}

// ProviderSessionTemporaryFolders are the temporary folders the providers the
// harness starts give their sessions, which the Go command makes its build
// folders in: Claude Code's sandbox gives each session TMPDIR as
// /tmp/claude-<user id>. Codex sessions use the system temporary folder, which
// is the harness's own.
func ProviderSessionTemporaryFolders(uid int) []string {
	return []string{filepath.Join("/tmp", fmt.Sprintf("claude-%d", uid))}
}

// folderOutcome is one folder the step looked at.
type folderOutcome struct {
	path  string
	bytes int64
	why   string
}

// Clear removes what checks left and says so as a step of the pass.
func (t *TemporaryFolders) Clear(ctx context.Context) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepTemporaryFolders}
	if t == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no clearing of the harness's temporary folders is wired, so what checks left there stays"
		return step
	}
	var removed, left []folderOutcome
	var problems []string
	temporary, err := checks.HarnessTemporaryFolder(t.Root)
	if err != nil {
		problems = append(problems, err.Error())
	} else {
		r, l, p := t.clearCheckFolders(ctx, temporary)
		removed, left, problems = append(removed, r...), append(left, l...), append(problems, p...)
	}
	folders := []string{}
	if temporary != "" {
		folders = append(folders, temporary)
	}
	seen := map[string]bool{temporary: true}
	for _, folder := range t.SessionFolders {
		resolved, err := filepath.EvalSymlinks(folder)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("the session temporary folder %s could not be found: %v", folder, err))
			continue
		}
		if !seen[resolved] {
			seen[resolved] = true
			folders = append(folders, resolved)
		}
	}
	for _, folder := range folders {
		r, l, p := t.clearGoBuildFolders(folder)
		removed, left, problems = append(removed, r...), append(left, l...), append(problems, p...)
	}

	var said []string
	if len(removed) > 0 {
		var freed int64
		paths := make([]string, 0, len(removed))
		for _, folder := range removed {
			freed += folder.bytes
			paths = append(paths, fmt.Sprintf("%s (%s)", folder.path, sayGiB(folder.bytes)))
		}
		said = append(said, fmt.Sprintf("removed %d folder(s) checks left, freeing %s: %s", len(removed), sayGiB(freed), strings.Join(paths, ", ")))
	}
	if len(left) > 0 {
		lines := make([]string, 0, len(left))
		for _, folder := range left {
			lines = append(lines, fmt.Sprintf("%s, because %s", folder.path, folder.why))
		}
		said = append(said, fmt.Sprintf("left %d: %s", len(left), strings.Join(lines, "; ")))
	}
	if len(problems) > 0 {
		said = append(said, strings.Join(problems, "; "))
	}
	switch {
	case len(problems) > 0:
		step.Outcome = runstate.StepFailed
	case len(said) == 0:
		step.Outcome = runstate.StepSkipped
		said = append(said, "no folder a check left is in the harness's temporary folders")
	default:
		step.Outcome = runstate.StepRan
	}
	step.Detail = strings.Join(said, "; ")
	return step
}

// clearCheckFolders removes each check's own folder whose run or check is not
// going, and says why it left each other one.
func (t *TemporaryFolders) clearCheckFolders(ctx context.Context, temporary string) (removed, left []folderOutcome, problems []string) {
	root, err := repowrite.OpenPinnedRoot(temporary)
	if err != nil {
		return nil, nil, []string{fmt.Sprintf("the harness's temporary folder %s could not be opened: %v", temporary, err)}
	}
	defer root.Close()
	parent, err := root.OpenDirectory(checks.CheckTemporaryFolder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, []string{fmt.Sprintf("%s in the harness's temporary folder could not be opened: %v", filepath.Join(temporary, checks.CheckTemporaryFolder), err)}
	}
	defer parent.Close()
	entries, err := parent.ReadDirectory(".")
	if err != nil {
		return nil, nil, []string{fmt.Sprintf("%s could not be listed: %v", parent.Path(), err)}
	}
	for _, entry := range entries {
		path := filepath.Join(parent.Path(), entry.Name())
		release, why := t.checkFolderIdle(ctx, entry.Name(), path)
		if release == nil {
			left = append(left, folderOutcome{path: path, why: why})
			continue
		}
		bytes := folderBytes(path)
		err := parent.RemoveAll(entry.Name())
		release()
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s could not be removed: %v", path, err))
			continue
		}
		removed = append(removed, folderOutcome{path: path, bytes: bytes})
	}
	return removed, left, problems
}

// checkFolderIdle judges one check folder by the run or check its name begins
// with. Where nothing of it is going it returns what lets go of what it holds
// once the folder is removed; otherwise nil and why the folder is left.
func (t *TemporaryFolders) checkFolderIdle(ctx context.Context, name, path string) (func(), string) {
	if len(name) < checks.CheckFolderIDLength {
		return nil, "its name is shorter than any run or check record id this harness names a check's folder with"
	}
	id := name[:checks.CheckFolderIDLength]
	switch {
	case strings.HasPrefix(id, "run-"):
		return t.runIdle(id)
	case strings.HasPrefix(id, "mqe-"):
		return t.queueIdle(ctx, id)
	case id == checks.CheckFolderID(SandboxCheckFolder):
		// The step that makes it runs after this one, on the same goroutine, so
		// one still in use is another factory's.
		if changed, ok := lastChanged(path); !ok || t.now().Sub(changed) < t.age() {
			return nil, fmt.Sprintf("it is a throwaway repository of the live sandbox checks, which may be another factory's on this machine, and something in it changed within %s", t.age())
		}
		return func() {}, ""
	case strings.HasPrefix(id, "main-check-"):
		if t.MainCheck != nil {
			if underway := t.MainCheck.Underway(); underway != "" {
				return nil, "this harness's run of the checks on the main branch is under way"
			}
		}
		if changed, ok := lastChanged(path); !ok || t.now().Sub(changed) < t.age() {
			return nil, fmt.Sprintf("it is a check of a main branch, which may be another factory's on this machine, and something in it changed within %s", t.age())
		}
		return func() {}, ""
	}
	return nil, fmt.Sprintf("%q is the beginning of no run, merge queue entry, check of the main branch or sandbox check this harness names a check's folder for", id)
}

func (t *TemporaryFolders) runIdle(id string) (func(), string) {
	if t.Runs == nil {
		return nil, "no run store is wired, so whether its run is going cannot be read"
	}
	runIDs, err := t.Runs.RunIDsBeginning(id)
	if err != nil {
		return nil, fmt.Sprintf("the records of the runs whose id begins %s could not be read: %v", id, err)
	}
	if len(runIDs) == 0 {
		return nil, fmt.Sprintf("no run of this product has an id beginning %s, so it may be another factory's run on this machine", id)
	}
	var held []*runstate.Lease
	release := func() {
		for _, lease := range held {
			_ = lease.Release()
		}
	}
	for _, runID := range runIDs {
		lease, free, err := t.Runs.TryIdleRun(runID)
		if err != nil {
			release()
			return nil, fmt.Sprintf("whether anything holds run %s could not be read: %v", runID, err)
		}
		if !free {
			release()
			return nil, fmt.Sprintf("run %s is going: something holds its lease", runID)
		}
		held = append(held, lease)
	}
	return release, ""
}

func (t *TemporaryFolders) queueIdle(ctx context.Context, id string) (func(), string) {
	if t.Queues == nil {
		return nil, "no merge queue store is wired, so whether its candidate's checks are going cannot be read"
	}
	keys, err := t.Queues.Keys()
	if err != nil {
		return nil, fmt.Sprintf("the merge queues could not be listed: %v", err)
	}
	for _, key := range keys {
		entries, err := t.Queues.Entries(key)
		if err != nil {
			return nil, fmt.Sprintf("the merge queue for %s could not be read: %v", key.TargetBranch, err)
		}
		for _, entry := range entries {
			if !strings.HasPrefix(entry.EntryID, id) {
				continue
			}
			lease, free, err := t.Queues.LeaseWorker(ctx, key)
			if err != nil {
				return nil, fmt.Sprintf("whether the merge queue for %s is working could not be read: %v", key.TargetBranch, err)
			}
			if !free {
				return nil, fmt.Sprintf("the merge queue for %s is working: something holds its worker lease", key.TargetBranch)
			}
			return func() { _ = lease.Release() }, ""
		}
	}
	return nil, fmt.Sprintf("no merge queue entry of this product has an id beginning %s, so it may be another factory's on this machine", id)
}

// clearGoBuildFolders removes each Go build folder in folder in which nothing
// has changed for the age.
func (t *TemporaryFolders) clearGoBuildFolders(folder string) (removed, left []folderOutcome, problems []string) {
	root, err := repowrite.OpenPinnedRoot(folder)
	if err != nil {
		return nil, nil, []string{fmt.Sprintf("the temporary folder %s could not be opened: %v", folder, err)}
	}
	defer root.Close()
	entries, err := root.ReadDirectory(".")
	if err != nil {
		return nil, nil, []string{fmt.Sprintf("the temporary folder %s could not be listed: %v", folder, err)}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		if !goBuildFolder.MatchString(entry.Name()) || !entry.IsDir() {
			continue
		}
		path := filepath.Join(folder, entry.Name())
		changed, ok := lastChanged(path)
		if !ok {
			left = append(left, folderOutcome{path: path, why: "when anything in it last changed could not be read"})
			continue
		}
		if since := t.now().Sub(changed); since < t.age() {
			left = append(left, folderOutcome{path: path, why: fmt.Sprintf("something in it changed %s ago, within %s", since.Round(time.Minute), t.age())})
			continue
		}
		bytes := folderBytes(path)
		if err := root.RemoveAll(entry.Name()); err != nil {
			problems = append(problems, fmt.Sprintf("%s could not be removed: %v", path, err))
			continue
		}
		removed = append(removed, folderOutcome{path: path, bytes: bytes})
	}
	return removed, left, problems
}

// lastChanged is the latest time anything in a folder, the folder included,
// was changed, with links read as links. ok is false where the folder could
// not be read.
func lastChanged(path string) (time.Time, bool) {
	var latest time.Time
	err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(latest) {
			latest = info.ModTime()
		}
		return nil
	})
	return latest, err == nil
}

// folderBytes is how much the files in a folder hold, links read as links; what
// cannot be read counts nothing.
func folderBytes(path string) int64 {
	var total int64
	_ = filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}

func (t *TemporaryFolders) age() time.Duration {
	if t.Age > 0 {
		return t.Age
	}
	return time.Duration(config.DefaultTempLeftoverAgeHours) * time.Hour
}

func (t *TemporaryFolders) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// clearTemporaryFolders is the pass's step: the clearing where one is wired.
func (p *Pass) clearTemporaryFolders(ctx context.Context) runstate.SweepStep {
	step := p.TemporaryFolders.Clear(ctx)
	if step.Outcome == runstate.StepRan || step.Outcome == runstate.StepFailed {
		// The step's detail is cut to a bound; the log keeps every folder.
		p.log("maintenance: %s: %s", StepTemporaryFolders, step.Detail)
	}
	return step
}
