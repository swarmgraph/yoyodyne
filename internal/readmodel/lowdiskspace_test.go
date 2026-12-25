package readmodel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type fakeDiskSpace struct{ reading diskspace.Reading }

func (f fakeDiskSpace) Read() diskspace.Reading { return f.reading }

type fakeDiskMeasurements struct {
	record runstate.DiskMeasurements
	err    error
}

func (f fakeDiskMeasurements) Read() (runstate.DiskMeasurements, error) { return f.record, f.err }

func lowDiskEntries(entries []Attention) []Attention {
	var found []Attention
	for _, entry := range entries {
		if entry.Kind == AttentionLowDiskSpace {
			found = append(found, entry)
		}
	}
	return found
}

func diskSources(free int64, figures []runstate.DiskFigure) Sources {
	sources := quietSources()
	sources.DiskLowFree = 40 << 30
	sources.DiskSpace = fakeDiskSpace{reading: diskspace.Reading{Disks: []diskspace.Disk{
		{Places: []string{"the state directory", "the repository"}, Free: free},
		{Places: []string{"the temporary folder"}, Free: 300 << 30},
	}}}
	sources.DiskMeasurements = fakeDiskMeasurements{record: runstate.DiskMeasurements{Figures: figures}}
	return sources
}

// A reading under the warning level lists low disk space among the factory's
// problems and on the attention line, owned by the development manager, saying
// the disk, its free space, the level, and the factory's figures with their
// times; `yoyo status` prints it. A reading back at the level clears it.
func TestLowDiskSpaceIsSaidUnderTheLevelAndClearsAtIt(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 25, 14, 5, 0, 0, time.UTC)
	figures := []runstate.DiskFigure{
		{Name: "run checkouts", Bytes: 64 << 30, MeasuredAt: at},
		{Name: "tracker store", Bytes: 1 << 30, MeasuredAt: at.Add(time.Minute)},
		{Name: "scratch folders", Bytes: 9 << 30, MeasuredAt: at, LowerBound: true},
	}

	standing := ReadStanding(context.Background(), diskSources(31<<30, figures))
	problems, needs := lowDiskEntries(standing.FactoryProblems), lowDiskEntries(standing.NeedsHuman)
	if len(problems) != 1 || len(needs) != 1 {
		t.Fatalf("FactoryProblems = %+v, NeedsHuman = %+v, want low disk space once on each", standing.FactoryProblems, standing.NeedsHuman)
	}
	entry := needs[0]
	if entry.Mover != MoverDevelopmentManager || entry.Mover.IsOperator() {
		t.Fatalf("mover = %q, want the development manager", entry.Mover)
	}
	said := entry.What()
	for _, want := range []string{
		"low disk space: the disk holding the state directory and the repository has 31.0 GB free, under the 40.0 GB warning level",
		"the factory holds at least 74.0 GB of what is recorded",
		"run checkouts 64.0 GB, measured at " + at.Local().Format("2006-01-02 15:04 MST"),
		"tracker store 1.0 GB, measured at " + at.Add(time.Minute).Local().Format("2006-01-02 15:04 MST"),
		"scratch folders at least 9.0 GB (the measurement stopped at its time limit)",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("What() = %q, want it to say %q", said, want)
		}
	}
	if !strings.Contains(entry.Whose(), "maintenance pass") || !strings.Contains(entry.Whose(), "clears by itself") {
		t.Errorf("Whose() = %q, want her remedy and that it clears itself", entry.Whose())
	}
	if kind := problemKindOf(entry); kind != ProblemDegraded {
		t.Errorf("kind = %q, want degraded", kind)
	}
	if rendered := standing.Render(); !strings.Contains(rendered, "low disk space") || !strings.Contains(rendered, "31.0 GB free") {
		t.Errorf("status does not say it:\n%s", rendered)
	}

	for _, free := range []int64{40 << 30, 41 << 30} {
		standing = ReadStanding(context.Background(), diskSources(free, figures))
		if found := lowDiskEntries(standing.NeedsHuman); len(found) != 0 || len(lowDiskEntries(standing.FactoryProblems)) != 0 {
			t.Fatalf("free %d: low disk space still said: %+v", free, found)
		}
	}
}

// With nothing measured yet, or figures that cannot be read, the condition
// still says the disk and says why no figures follow; a disk that cannot be
// read is said rather than taken as having room.
func TestLowDiskSpaceSaysWhatIsMissing(t *testing.T) {
	t.Parallel()
	sources := diskSources(10<<30, nil)
	if said := lowDiskEntries(ReadStanding(context.Background(), sources).NeedsHuman); len(said) != 1 || !strings.Contains(said[0].What(), "has not been measured yet") {
		t.Fatalf("with nothing measured: %+v", said)
	}
	sources.DiskMeasurements = fakeDiskMeasurements{err: errors.New("decode disk measurement record: bad")}
	if said := lowDiskEntries(ReadStanding(context.Background(), sources).NeedsHuman); len(said) != 1 || !strings.Contains(said[0].What(), "could not be read: decode disk measurement record: bad") {
		t.Fatalf("with figures that cannot be read: %+v", said)
	}
	sources = quietSources()
	sources.DiskLowFree = 40 << 30
	sources.DiskSpace = fakeDiskSpace{reading: diskspace.Reading{Problems: []string{"free space on the disk holding the repository (/r) could not be read: denied"}}}
	standing := ReadStanding(context.Background(), sources)
	if len(lowDiskEntries(standing.FactoryProblems)) != 0 || !strings.Contains(standing.FactoryProblemsProblem, "could not be read: denied") {
		t.Fatalf("FactoryProblemsProblem = %q", standing.FactoryProblemsProblem)
	}
}

// fakeLocalSnapshots answers for the disk's local snapshots and remembers which
// folders it was asked about.
type fakeLocalSnapshots struct {
	said  string
	asked *[]string
}

func (f fakeLocalSnapshots) LocalSnapshots(folder string) string {
	*f.asked = append(*f.asked, folder)
	return f.said
}

// Where the machine has Time Machine, the condition says the low disk's local
// snapshots, asked of the folder the disk was read at; where it has none, the
// reader answers nothing and nothing is said about snapshots. A disk with room
// is never asked about.
func TestLowDiskSpaceSaysTheDisksLocalSnapshots(t *testing.T) {
	t.Parallel()
	var asked []string
	sources := diskSources(31<<30, nil)
	reading := sources.DiskSpace.(fakeDiskSpace).reading
	reading.Disks[0].At = "/state"
	sources.DiskSpace = fakeDiskSpace{reading: reading}
	sources.LocalSnapshots = fakeLocalSnapshots{said: "the disk at / has 6 local snapshots, the oldest from 13:00 PST on December 24, 2026", asked: &asked}
	said := lowDiskEntries(ReadStanding(context.Background(), sources).NeedsHuman)
	if len(said) != 1 || !strings.HasSuffix(said[0].What(), "; the disk at / has 6 local snapshots, the oldest from 13:00 PST on December 24, 2026") {
		t.Fatalf("with snapshots: %+v", said)
	}
	if len(asked) != 1 || asked[0] != "/state" {
		t.Fatalf("asked about %q, want the folder the low disk was read at", asked)
	}

	asked = nil
	sources.LocalSnapshots = fakeLocalSnapshots{asked: &asked}
	said = lowDiskEntries(ReadStanding(context.Background(), sources).NeedsHuman)
	if len(said) != 1 || strings.Contains(said[0].What(), "snapshot") || strings.HasSuffix(said[0].What(), "; ") {
		t.Fatalf("without Time Machine: %+v", said)
	}

	asked = nil
	roomy := diskSources(41<<30, nil)
	roomy.LocalSnapshots = fakeLocalSnapshots{said: "unused", asked: &asked}
	if found := lowDiskEntries(ReadStanding(context.Background(), roomy).NeedsHuman); len(found) != 0 || len(asked) != 0 {
		t.Fatalf("a disk with room: entries %+v, asked %q", found, asked)
	}
}
