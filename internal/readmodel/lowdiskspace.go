package readmodel

// Low disk space, said while the disk with least free space among those the
// factory uses has less free than execution.disk_low_free_gib
// (docs/designs/low-disk-space.md, sections 1 and 3).
//
// Free space is read afresh by every reading, which is one call for each disk
// and reads no files. What the factory holds of the disk is not walked here:
// the maintenance pass measures it at most once an hour and this says its
// latest figures with their times. The condition keeps no record of its own
// and clears itself on the first reading at or above the level. Its owner is
// the ownership registry's (ownership.KindLowDiskSpace).

import (
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// DiskSpaceReader reads free space on each disk the factory uses. It is
// satisfied by a reader over diskspace.Read with the factory's folders.
type DiskSpaceReader interface {
	Read() diskspace.Reading
}

// DiskMeasurementRecord is the maintenance pass's latest figures for what the
// factory holds. It is satisfied by *runstate.DiskMeasurementStore.
type DiskMeasurementRecord interface {
	Read() (runstate.DiskMeasurements, error)
}

// LocalSnapshotReader says, in words, how many local Time Machine snapshots
// the disk holding a folder has and from when the oldest is
// (docs/designs/low-disk-space.md, section 1). It answers "" where the machine
// has no Time Machine to ask, so nothing is said about snapshots there. It is
// satisfied by a reader over internal/timemachine in the command line.
type LocalSnapshotReader interface {
	LocalSnapshots(folder string) string
}

// LowDiskSpace is the disk under the warning level, its free space, the level,
// the factory's latest recorded figures, and the disk's local snapshots where
// the machine has Time Machine.
type LowDiskSpace struct {
	Disk      diskspace.Disk        `json:"disk"`
	Level     int64                 `json:"level_bytes"`
	Figures   []runstate.DiskFigure `json:"figures,omitempty"`
	Measured  string                `json:"measured,omitempty"`
	Snapshots string                `json:"snapshots,omitempty"`
}

// Says is the condition in plain words: the disk, its free space, the level,
// what the factory holds of it with when each figure was taken, and its local
// snapshots where they were read.
func (l LowDiskSpace) Says() string {
	said := l.saysHeld()
	if l.Snapshots != "" {
		said += "; " + l.Snapshots
	}
	return said
}

func (l LowDiskSpace) saysHeld() string {
	said := fmt.Sprintf("low disk space: the disk holding %s has %s free, under the %s warning level (execution.disk_low_free_gib)",
		l.Disk.Holds(), runstate.SayDiskBytes(l.Disk.Free), runstate.SayDiskBytes(l.Level))
	switch {
	case l.Measured != "":
		return said + "; " + l.Measured
	case len(l.Figures) == 0:
		return said + "; what the factory holds of it has not been measured yet: the maintenance pass measures it once an hour"
	}
	var total int64
	lower := false
	parts := make([]string, 0, len(l.Figures))
	for _, figure := range l.Figures {
		parts = append(parts, figure.Says())
		if figure.Problem == "" {
			total += figure.Bytes
		}
		lower = lower || figure.LowerBound || figure.Problem != ""
	}
	holds := runstate.SayDiskBytes(total)
	if lower {
		holds = "at least " + holds
	}
	return fmt.Sprintf("%s; the factory holds %s of what is recorded: %s", said, holds, strings.Join(parts, "; "))
}

// ReadLowDiskSpace reads free space and, where the disk with least of it is
// under the level, the factory's latest figures. A reading with no reader wired
// says nothing; a disk that could not be read says so rather than reporting it
// as having room.
func ReadLowDiskSpace(sources Sources) (*LowDiskSpace, string) {
	if sources.DiskSpace == nil || sources.DiskLowFree <= 0 {
		return nil, ""
	}
	reading := sources.DiskSpace.Read()
	problem := strings.Join(reading.Problems, "; ")
	disk, found := reading.Lowest()
	if !found || disk.Free >= sources.DiskLowFree {
		return nil, problem
	}
	low := &LowDiskSpace{Disk: disk, Level: sources.DiskLowFree}
	if sources.DiskMeasurements == nil {
		low.Measured = "what the factory holds of it is not read here"
	} else if recorded, err := sources.DiskMeasurements.Read(); err != nil {
		low.Measured = fmt.Sprintf("what the factory holds of it could not be read: %v", err)
	} else {
		low.Figures = recorded.Figures
	}
	if sources.LocalSnapshots != nil && disk.At != "" {
		low.Snapshots = sources.LocalSnapshots.LocalSnapshots(disk.At)
	}
	return low, problem
}

// lowDiskSpaceAttention is the condition as the attention line carries it. The
// disk, named by the folders it holds, is the ID, so the same disk low on two
// readings is one condition.
func lowDiskSpaceAttention(low LowDiskSpace) Attention {
	return resolved(Attention{
		Kind:         AttentionLowDiskSpace,
		ID:           low.Disk.Holds(),
		LowDiskSpace: &low,
	})
}
