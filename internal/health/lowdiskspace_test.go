package health

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type fakeDiskSpace struct{ free int64 }

func (f fakeDiskSpace) Read() diskspace.Reading {
	return diskspace.Reading{Disks: []diskspace.Disk{{Places: []string{"the state directory", "the repository"}, Free: f.free}}}
}

type fakeDiskFigures struct{}

func (fakeDiskFigures) Read() (runstate.DiskMeasurements, error) {
	return runstate.DiskMeasurements{Figures: []runstate.DiskFigure{{Name: "run checkouts", Bytes: 64 << 30, MeasuredAt: observedAt}}}, nil
}

// Under the warning level the health check lists low disk space as an
// actionable condition the development manager owns, with the factory's
// figures and their times; back at the level it lists nothing.
func TestTheHealthCheckListsLowDiskSpaceUnderTheLevel(t *testing.T) {
	t.Parallel()
	observe := func(free int64) Observation {
		observer, _ := whole(t)
		reading := readmodel.ReadStanding(context.Background(), readmodel.Sources{
			DiskSpace: fakeDiskSpace{free: free}, DiskLowFree: 40 << 30, DiskMeasurements: fakeDiskFigures{},
		})
		observer = withStanding(observer, readmodel.Standing{ObservedAt: observedAt, FactoryProblems: reading.FactoryProblems})
		return observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	}

	low := find(t, observe(31<<30), "yoyodyne/-/factory-problem:low-disk-space:the state directory and the repository")
	if !low.Actionable || low.Owner != ownership.MoverDevelopmentManager || low.Classification != ClassFactoryProblem {
		t.Fatalf("condition = %+v, want an actionable factory problem the development manager owns", low)
	}
	if !strings.Contains(low.Says, "31.0 GB free, under the 40.0 GB warning level") ||
		!strings.Contains(low.Says, "run checkouts 64.0 GB, measured at "+observedAt.Local().Format("2006-01-02 15:04 MST")) {
		t.Fatalf("says = %q, want the disk, the level, and the figures with their times", low.Says)
	}
	for _, anomaly := range observe(40 << 30).Anomalies {
		if strings.Contains(anomaly.Key, "low-disk-space") {
			t.Fatalf("at the level the condition is still listed: %+v", anomaly)
		}
	}
}
