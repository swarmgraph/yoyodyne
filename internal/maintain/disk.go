package maintain

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// StepDisk measures how much of the disk the factory's own folders hold
// (docs/designs/low-disk-space.md, section 1), so the warning for low disk
// space can say how much of what fills the disk is the factory's.
const StepDisk = "disk"

const (
	// DiskMeasureEvery is the least time between two measurements. Each walks
	// every file in the run checkouts and scratch folders, so it is not taken
	// on every pass.
	DiskMeasureEvery = time.Hour
	// DiskMeasureLimit is how long one folder's measurement may take before it
	// stops and records what it found as a lower bound.
	DiskMeasureLimit = 30 * time.Second
)

// DiskMeasurements is the record of the latest figures. It is satisfied by
// *runstate.DiskMeasurementStore.
type DiskMeasurements interface {
	Read() (runstate.DiskMeasurements, error)
	Record([]runstate.DiskFigure) error
}

// measureDisk is the step: once DiskMeasureEvery has passed since the latest
// figures, each of the factory's folders is measured for at most
// DiskMeasureLimit, the tracker's store is read for its size, the shared build
// cache's size is taken from its latest trim, and all of it is recorded with
// the time each was taken. It runs off the supervisor's goroutine.
func (p *Pass) measureDisk(ctx context.Context) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepDisk}
	if p.Disk == nil {
		step.Outcome, step.Detail = runstate.StepSkipped, "no record of how much of the disk the factory holds is wired, so it is not measured"
		return step
	}
	now := p.now()
	if recorded, err := p.Disk.Read(); err == nil {
		if latest := recorded.Latest(); !latest.IsZero() && now.Sub(latest) < DiskMeasureEvery {
			step.Outcome = runstate.StepSkipped
			step.Detail = fmt.Sprintf("what the factory holds on the disk was measured at %s, and is measured again from %s", local(latest), local(latest.Add(DiskMeasureEvery)))
			return step
		}
	}
	limit := p.DiskMeasureLimit
	if limit <= 0 {
		limit = DiskMeasureLimit
	}
	var figures []runstate.DiskFigure
	for _, folder := range p.DiskFolders {
		figure := runstate.DiskFigure{Name: folder.Name, Path: folder.Path, MeasuredAt: p.now()}
		measured, err := diskspace.Measure(ctx, folder.Path, limit)
		figure.Bytes, figure.LowerBound = measured.Bytes, measured.Stopped
		if err != nil {
			figure.Problem = err.Error()
		}
		figures = append(figures, figure)
	}
	if p.Tracker != nil {
		figure := runstate.DiskFigure{Name: "tracker store", MeasuredAt: p.now()}
		path, size, err := p.Tracker.StoreSize()
		figure.Path, figure.Bytes = path, size
		if err != nil {
			figure.Problem = err.Error()
		}
		figures = append(figures, figure)
	}
	if p.BuildCache != nil {
		if size, at, known := p.BuildCache.Size(); known {
			figures = append(figures, runstate.DiskFigure{Name: "build cache", Bytes: size, MeasuredAt: at})
		}
	}
	said := make([]string, 0, len(figures))
	for _, figure := range figures {
		said = append(said, figure.Says())
	}
	if err := p.Disk.Record(figures); err != nil {
		step.Outcome, step.Detail = runstate.StepFailed, fmt.Sprintf("what the factory holds on the disk was measured and could not be recorded, so the health check goes on saying the earlier figures: %v; it found %s", err, strings.Join(said, "; "))
		return step
	}
	step.Outcome = runstate.StepRan
	step.Detail = "measured what the factory holds on the disk: " + strings.Join(said, "; ")
	return step
}
