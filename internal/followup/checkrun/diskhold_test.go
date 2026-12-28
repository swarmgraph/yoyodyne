package checkrun

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

func diskReading(free int64) func(diskspace.Place) diskspace.Reading {
	return func(place diskspace.Place) diskspace.Reading {
		return diskspace.Reading{Disks: []diskspace.Disk{{Places: []string{place.Name}, Free: free, Key: place.Key}}}
	}
}

// The check for enough space free passes at the warning level, not at the
// level below which new work is held, and says why it could not run for a
// folder it does not read.
func TestTheDiskSpaceCheckPassesOnlyAtTheWarningLevel(t *testing.T) {
	t.Parallel()
	check := EnvironmentCheck(followup.EnvironmentDiskSpaceFree, diskspace.KeyState)
	if err := check.Validate(); err != nil {
		t.Fatalf("the disk space check is refused: %v", err)
	}
	folders := []diskspace.Place{{Name: diskspace.NameOfKey(diskspace.KeyState), Path: t.TempDir(), Key: diskspace.KeyState}}
	for _, test := range []struct {
		free   int64
		passed bool
	}{
		{10 << 30, false}, // under the hold level
		{25 << 30, false}, // above the hold level, under the warning level
		{40 << 30, true},  // at the warning level
		{90 << 30, true},
	} {
		environment := Environment{DiskFolders: folders, DiskLevel: 40 << 30, DiskFree: diskReading(test.free)}
		found := environment.Evaluate(context.Background(), followup.FollowUp{Check: check})
		if found.Passed != test.passed || found.CouldNotRun != "" || !strings.Contains(found.Detail, "the state directory") {
			t.Errorf("with %d GiB free: %+v, want passed %t with the folder named", test.free>>30, found, test.passed)
		}
	}
	unknown := Environment{DiskFolders: folders, DiskLevel: 40 << 30, DiskFree: diskReading(90 << 30)}.
		Evaluate(context.Background(), followup.FollowUp{Check: EnvironmentCheck(followup.EnvironmentDiskSpaceFree, "elsewhere")})
	if unknown.Passed || unknown.CouldNotRun == "" {
		t.Errorf("a folder the harness does not read = %+v, want a check that could not run", unknown)
	}
}

// The hold stands for as long as its follow-up is open, so a process that has
// just started reads it back: the development manager's, priority 0 deadlines,
// a hold the harness may lift. Once the follow-up ends, it no longer stands.
func TestTheDiskHoldIsReadFromItsOpenFollowUp(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	if _, standing, err := ReadDiskHold(store); standing || err != nil {
		t.Fatalf("an empty store reads a hold: %t, %v", standing, err)
	}
	now := time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)
	hold := HoldID(HoldLowDiskSpace, diskspace.KeyState)
	written, err := store.Add(HoldFollowUp(hold, EnvironmentCheck(followup.EnvironmentDiskSpaceFree, diskspace.KeyState), nil, now))
	if err != nil {
		t.Fatal(err)
	}
	if written.Owner != ownership.MoverDevelopmentManager || written.OwnerReason != "" || !written.BackToOwnerAt.Equal(now.Add(time.Hour)) || !written.ToManagerAt.Equal(now.Add(4*time.Hour)) {
		t.Fatalf("follow-up = %+v, want the development manager's with priority 0 deadlines", written)
	}
	if !HarnessMayLift(hold) {
		t.Fatalf("HarnessMayLift(%q) = false, want the harness able to lift it", hold)
	}
	read, standing, err := ReadDiskHold(store)
	if err != nil || !standing || read.FollowUp != written.ID || read.Key != diskspace.KeyState || !strings.Contains(read.Says(), "the state directory") {
		t.Fatalf("ReadDiskHold = %+v, %t, %v; want the hold read back from its follow-up", read, standing, err)
	}
	if _, err := store.Close(written.ID, followup.ClosedByOwner, "space freed by hand", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, standing, _ := ReadDiskHold(store); standing {
		t.Fatal("the hold still stands once its follow-up was closed")
	}
}
