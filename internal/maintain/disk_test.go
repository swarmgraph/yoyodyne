package maintain

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The disk step measures each folder and records it with its time, leaves the
// figures alone for an hour, and measures again after that.
func TestTheDiskStepMeasuresAtMostOnceAnHour(t *testing.T) {
	checkouts := t.TempDir()
	if err := os.WriteFile(filepath.Join(checkouts, "file"), make([]byte, 2<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := runstate.NewDiskMeasurementStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 25, 14, 5, 0, 0, time.UTC)
	pass := &Pass{
		Disk: store,
		DiskFolders: []diskspace.Place{
			{Name: "run checkouts", Path: checkouts},
			{Name: "run temporary folders", Path: filepath.Join(checkouts, "not-made")},
		},
		Now: func() time.Time { return now },
	}

	step := pass.measureDisk(context.Background())
	if step.Name != StepDisk || step.Outcome != runstate.StepRan || !strings.Contains(step.Detail, "run checkouts 2 MB, measured at") || !strings.Contains(step.Detail, "run temporary folders 0 bytes") {
		t.Fatalf("first step = %+v", step)
	}
	recorded, err := store.Read()
	if err != nil || len(recorded.Figures) != 2 || recorded.Figures[0].Bytes != 2<<20 || !recorded.Figures[0].MeasuredAt.Equal(now) {
		t.Fatalf("recorded = %+v, %v", recorded, err)
	}

	now = now.Add(59 * time.Minute)
	if step := pass.measureDisk(context.Background()); step.Outcome != runstate.StepSkipped || !strings.Contains(step.Detail, "is measured again from") {
		t.Fatalf("step within the hour = %+v", step)
	}

	now = now.Add(time.Minute)
	if err := os.WriteFile(filepath.Join(checkouts, "more"), make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if step := pass.measureDisk(context.Background()); step.Outcome != runstate.StepRan || !strings.Contains(step.Detail, "run checkouts 3 MB") {
		t.Fatalf("step after the hour = %+v", step)
	}
}

// A measurement that reaches its time limit is recorded as a lower bound that
// says so.
func TestADiskMeasurementPastItsLimitIsALowerBound(t *testing.T) {
	store, err := runstate.NewDiskMeasurementStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	pass := &Pass{
		Disk:             store,
		DiskFolders:      []diskspace.Place{{Name: "scratch folders", Path: t.TempDir()}},
		DiskMeasureLimit: time.Nanosecond,
	}
	step := pass.measureDisk(context.Background())
	if step.Outcome != runstate.StepRan || !strings.Contains(step.Detail, "scratch folders at least 0 bytes (the measurement stopped at its time limit)") {
		t.Fatalf("step = %+v", step)
	}
	recorded, _ := store.Read()
	if len(recorded.Figures) != 1 || !recorded.Figures[0].LowerBound {
		t.Fatalf("recorded = %+v, want a lower bound", recorded)
	}
}

func TestTheDiskStepSaysWhenNothingIsWired(t *testing.T) {
	if step := (&Pass{}).measureDisk(context.Background()); step.Outcome != runstate.StepSkipped || !strings.Contains(step.Detail, "not measured") {
		t.Fatalf("step = %+v", step)
	}
}

// The shared build cache's figure is its latest trim's, with that trim's time.
func TestTheDiskStepRecordsTheBuildCacheFromItsTrim(t *testing.T) {
	stateRoot := t.TempDir()
	cache, _ := execution.GoBuildCacheDirectory(stateRoot)
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "entry"), make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	trimmedAt := time.Date(2026, 12, 25, 13, 0, 0, 0, time.UTC)
	buildCache := &BuildCache{StateRoot: stateRoot, Limit: 1 << 40, Now: func() time.Time { return trimmedAt }}
	if _, _, known := buildCache.Size(); known {
		t.Fatal("the cache's size is known before any trim")
	}
	buildCache.Trim(context.Background())
	store, err := runstate.NewDiskMeasurementStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	pass := &Pass{Disk: store, BuildCache: buildCache, Now: func() time.Time { return trimmedAt.Add(time.Minute) }}
	if step := pass.measureDisk(context.Background()); !strings.Contains(step.Detail, "build cache 1 MB, measured at") {
		t.Fatalf("step = %+v", step)
	}
	recorded, _ := store.Read()
	if len(recorded.Figures) != 1 || !recorded.Figures[0].MeasuredAt.Equal(trimmedAt) {
		t.Fatalf("recorded = %+v, want the trim's time", recorded)
	}
}
