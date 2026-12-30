package beads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func TestExportCleanupKeepsYoungAndLiveFilesAndRemovesAbandonedOnes(t *testing.T) {
	t.Parallel()
	repository := exportRepository(t)
	now := time.Now().UTC()
	old := now.Add(-ExportTemporaryAge - time.Second)
	dead := temporaryExport(t, repository, ".~issues.jsonl.1", old)
	partial := temporaryExport(t, repository, ".~interactions.jsonl.2", old)
	live := temporaryExport(t, repository, ".~issues.jsonl.3", old)
	snapshot := temporaryExport(t, repository, ".yoyo-write-SNAPSHOT.tmp", old)
	liveSnapshot := temporaryExport(t, repository, ".yoyo-write-LIVE.tmp", old)
	boundary := temporaryExport(t, repository, ".~issues.jsonl.4", now.Add(-ExportTemporaryAge))
	young := temporaryExport(t, repository, ".~issues.jsonl.5", now.Add(-time.Hour))
	future := temporaryExport(t, repository, ".~issues.jsonl.6", now.Add(time.Hour))
	unrelated := temporaryExport(t, repository, ".~issues.jsonl.not-bd", old)
	link := filepath.Join(repository, ".beads", ".~issues.jsonl.7")
	if err := os.Symlink(dead, link); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(repository, ".beads", ".~issues.jsonl.8")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	runner := &exportCleanupRunner{output: lsofIdentity(t, live) + lsofIdentity(t, liveSnapshot)}
	cleaned, err := CleanExportTemporaries(context.Background(), repository, runner, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(cleaned.Removed) != 3 || len(cleaned.Kept) != 2 {
		t.Fatalf("cleanup = %+v", cleaned)
	}
	for _, path := range []string{dead, partial, snapshot} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("abandoned file %s remains: %v", path, err)
		}
	}
	for _, path := range []string{live, liveSnapshot, boundary, young, future, unrelated, link, directory} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("protected file %s was removed: %v", path, err)
		}
	}
	for _, removed := range cleaned.Removed {
		if removed.Bytes != int64(len("partial export\n")) || !removed.ModifiedAt.Equal(old) {
			t.Fatalf("removal lacks its size and age: %+v", removed)
		}
	}
}

func TestExportCleanupKeepsEverythingWhenOpenFilesCannotBeEstablished(t *testing.T) {
	t.Parallel()
	for name, runner := range map[string]*exportCleanupRunner{
		"timed out":     {result: execution.ProcessResult{Status: execution.ProcessTimedOut}},
		"permission":    {result: execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "permission denied"}},
		"truncated":     {result: execution.ProcessResult{Status: execution.ProcessSucceeded, OutputTruncation: "cut"}},
		"malformed":     {output: "p123\x00\nf3\x00i1\x00\n"},
		"empty success": {result: execution.ProcessResult{Status: execution.ProcessSucceeded}},
	} {
		t.Run(name, func(t *testing.T) {
			repository := exportRepository(t)
			now := time.Now()
			path := temporaryExport(t, repository, ".~issues.jsonl.1", now.Add(-2*ExportTemporaryAge))
			cleaned, err := CleanExportTemporaries(context.Background(), repository, runner, now)
			if err == nil || len(cleaned.Removed) != 0 {
				t.Fatalf("cleanup = %+v, %v; want no removal", cleaned, err)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatal("a file with unknown holders was removed")
			}
		})
	}
}

// While a network drive is mounted, lsof warns about it on every call, whatever
// it is asked, unless it is given -w.
func TestExportCleanupIsNotStoppedByAWarningAboutAnotherDrive(t *testing.T) {
	t.Parallel()
	repository := resolvedExportRepository(t)
	now := time.Now()
	held := temporaryExport(t, repository, ".~issues.jsonl.1", now.Add(-2*ExportTemporaryAge))
	unused := temporaryExport(t, repository, ".~issues.jsonl.2", now.Add(-2*ExportTemporaryAge))
	runner := &exportCleanupRunner{
		output:  lsofIdentity(t, held),
		warning: "lsof: WARNING: can't stat() smbfs file system /Volumes/Backup\n      Output information may be incomplete.\n",
	}
	cleaned, err := CleanExportTemporaries(context.Background(), repository, runner, now)
	if err != nil || len(cleaned.Removed) != 1 || cleaned.Removed[0].Path != unused || len(cleaned.Kept) != 1 || cleaned.Kept[0] != held {
		t.Fatalf("cleanup = %+v, %v; want the unused file removed and the held one kept", cleaned, err)
	}
	if _, err := os.Stat(unused); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the unused file remains: %v", err)
	}
	if _, err := os.Stat(held); err != nil {
		t.Fatalf("the held file was removed: %v", err)
	}
}

// Real programs stand in for an lsof that is missing, not allowed to run, or
// killed, and the real lsof is given a file it cannot look at: -w must not hide
// that last one.
func TestExportCleanupKeepsEverythingWhenLsofReallyFails(t *testing.T) {
	t.Parallel()
	program := func(t *testing.T, mode os.FileMode, script string) string {
		path := filepath.Join(t.TempDir(), "lsof")
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for name, tc := range map[string]struct {
		instead func(t *testing.T) string
		vanish  bool
		says    string
	}{
		"missing":                   {instead: func(t *testing.T) string { return filepath.Join(t.TempDir(), "lsof") }, says: "no such file or directory"},
		"refused":                   {instead: func(t *testing.T) string { return program(t, 0o600, "exit 1") }, says: "permission denied"},
		"killed":                    {instead: func(t *testing.T) string { return program(t, 0o700, "kill -9 $$") }, says: "lsof could not check every export temporary"},
		"a file it was asked about": {vanish: true, says: "status error on"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repository := exportRepository(t)
			now := time.Now()
			kept := temporaryExport(t, repository, ".~issues.jsonl.1", now.Add(-2*ExportTemporaryAge))
			runner := &substitutedLsof{}
			if tc.instead != nil {
				runner.program = tc.instead(t)
			}
			if tc.vanish {
				if _, err := exec.LookPath("lsof"); err != nil {
					t.Skipf("SKIPPED, not passed: lsof is unavailable: %v", err)
				}
				runner.vanish = temporaryExport(t, repository, ".~issues.jsonl.2", now.Add(-2*ExportTemporaryAge))
			}
			cleaned, err := CleanExportTemporaries(context.Background(), repository, runner, now)
			if err == nil || !strings.Contains(err.Error(), tc.says) || len(cleaned.Removed) != 0 {
				t.Fatalf("cleanup = %+v, %v; want no removal and an error saying %q", cleaned, err, tc.says)
			}
			if _, err := os.Stat(kept); err != nil {
				t.Fatalf("a file with unknown holders was removed: %v", err)
			}
		})
	}
}

// A backlog too long for one command line is asked about in several calls, and
// a file held in any of them is kept.
func TestExportCleanupAsksAboutALargeBacklogInParts(t *testing.T) {
	t.Parallel()
	repository := resolvedExportRepository(t)
	now := time.Now()
	var held string
	for i := range exportsPerInspection + 1 {
		held = temporaryExport(t, repository, fmt.Sprintf(".~issues.jsonl.%04d", i), now.Add(-2*ExportTemporaryAge))
	}
	runner := &exportCleanupRunner{result: noOpenExports(), heldPath: held, output: lsofIdentity(t, held)}
	cleaned, err := CleanExportTemporaries(context.Background(), repository, runner, now)
	if err != nil || runner.calls != 2 || len(cleaned.Removed) != exportsPerInspection || len(cleaned.Kept) != 1 || cleaned.Kept[0] != held {
		t.Fatalf("cleanup in %d calls removed %d and kept %v, %v", runner.calls, len(cleaned.Removed), cleaned.Kept, err)
	}
}

func TestExportCleanupKeepsAFileReplacedDuringInspection(t *testing.T) {
	t.Parallel()
	repository := exportRepository(t)
	now := time.Now()
	path := temporaryExport(t, repository, ".~issues.jsonl.1", now.Add(-2*ExportTemporaryAge))
	runner := &exportCleanupRunner{result: noOpenExports(), inspect: func() {
		if err := os.Rename(path, path+".saved"); err != nil {
			t.Fatal(err)
		}
		temporaryExport(t, repository, ".~issues.jsonl.1", now.Add(-2*ExportTemporaryAge))
	}}
	cleaned, err := CleanExportTemporaries(context.Background(), repository, runner, now)
	if err != nil || len(cleaned.Removed) != 0 || len(cleaned.Kept) != 1 {
		t.Fatalf("replacement cleanup = %+v, %v", cleaned, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("the replacement file was removed")
	}
}

func TestExportCleanupRefusesADirectoryReplacedDuringInspection(t *testing.T) {
	t.Parallel()
	repository, outside := exportRepository(t), exportRepository(t)
	now := time.Now()
	old := now.Add(-2 * ExportTemporaryAge)
	temporaryExport(t, repository, ".~issues.jsonl.1", old)
	out := temporaryExport(t, outside, ".~issues.jsonl.1", old)
	runner := &exportCleanupRunner{result: noOpenExports(), inspect: func() {
		if err := os.Rename(filepath.Join(repository, ".beads"), filepath.Join(repository, "saved")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(outside, ".beads"), filepath.Join(repository, ".beads")); err != nil {
			t.Fatal(err)
		}
	}}
	cleaned, err := CleanExportTemporaries(context.Background(), repository, runner, now)
	if err == nil || len(cleaned.Removed) != 0 {
		t.Fatalf("changed directory cleanup = %+v, %v", cleaned, err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal("cleanup escaped the held directory")
	}
}

func TestExportCleanupRecognizesARealOpenFileThroughAHardLink(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skipf("SKIPPED, not passed: lsof is unavailable: %v", err)
	}
	repository := exportRepository(t)
	now := time.Now()
	live := temporaryExport(t, repository, ".~issues.jsonl.1", now.Add(-2*ExportTemporaryAge))
	dead := temporaryExport(t, repository, ".~issues.jsonl.2", now.Add(-2*ExportTemporaryAge))
	alias := filepath.Join(t.TempDir(), "held-through-another-name")
	if err := os.Link(live, alias); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(alias)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	cleaned, err := CleanExportTemporaries(context.Background(), repository, execution.OSProcessRunner{}, now)
	if err != nil || len(cleaned.Removed) != 1 || len(cleaned.Kept) != 1 {
		t.Fatalf("real open-file cleanup = %+v, %v", cleaned, err)
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatal("the live file was removed")
	}
	if _, err := os.Stat(dead); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the abandoned file was kept")
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	// Once the holder is gone, the same old temporary can be removed.
	cleaned, err = CleanExportTemporaries(context.Background(), repository, execution.OSProcessRunner{}, now)
	if err != nil || len(cleaned.Removed) != 1 {
		t.Fatalf("closed file cleanup = %+v, %v", cleaned, err)
	}
}

// resolvedExportRepository is an export repository named by the path the
// cleanup reports, with no symlink such as macOS's /tmp left in it.
func resolvedExportRepository(t *testing.T) string {
	t.Helper()
	repository, err := filepath.EvalSymlinks(exportRepository(t))
	if err != nil {
		t.Fatal(err)
	}
	return repository
}

func temporaryExport(t *testing.T, repository, name string, at time.Time) string {
	t.Helper()
	path := filepath.Join(repository, ".beads", name)
	if err := os.WriteFile(path, []byte("partial export\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	return path
}

func lsofIdentity(t *testing.T, path string) string {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	identity, ok := exportIdentity(info)
	if !ok {
		t.Skip("this platform cannot identify open files")
	}
	return fmt.Sprintf("p123\x00\nf3r\x00D0x%x\x00i%d\x00\n", identity.device, identity.inode)
}

func noOpenExports() execution.ProcessResult {
	return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1}
}

// substitutedLsof runs program in lsof's place where one is named, and removes
// the file at vanish, where one is named, just before lsof looks.
type substitutedLsof struct{ program, vanish string }

func (r *substitutedLsof) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if r.program != "" {
		command.Name = r.program
	}
	if r.vanish != "" {
		if err := os.Remove(r.vanish); err != nil {
			return execution.ProcessResult{}, err
		}
	}
	return execution.OSProcessRunner{}.Run(ctx, command, observer)
}

type exportCleanupRunner struct {
	output string
	result execution.ProcessResult
	// warning is what lsof says beside its answer unless it is given -w.
	warning string
	// heldPath, where set, limits output to the call that names this file.
	heldPath string
	calls    int
	inspect  func()
}

func (r *exportCleanupRunner) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	if command.Name != "lsof" || !strings.Contains(strings.Join(command.Args, " "), "-F0fDi") {
		return execution.ProcessResult{}, errors.New("unexpected open-file inspection")
	}
	if r.inspect != nil {
		r.inspect()
	}
	r.calls++
	if r.output != "" && (r.heldPath == "" || slices.Contains(command.Args, r.heldPath)) {
		result := execution.ProcessResult{Status: execution.ProcessSucceeded}
		if !slices.Contains(command.Args, "-w") {
			result.Stderr = r.warning
		}
		_, err := io.WriteString(command.RawStdout, r.output)
		return result, err
	}
	return r.result, nil
}
