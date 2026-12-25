package runstate

import (
	"strings"
	"testing"
	"time"
)

// The latest figures are read back as recorded, with their times, and no
// record reads as no figures.
func TestDiskMeasurementsAreReadBackAsRecorded(t *testing.T) {
	store, err := NewDiskMeasurementStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	none, err := store.Read()
	if err != nil || len(none.Figures) != 0 || !none.Latest().IsZero() {
		t.Fatalf("Read() before any measurement = %+v, %v", none, err)
	}
	at := time.Date(2026, 12, 25, 14, 5, 0, 0, time.UTC)
	figures := []DiskFigure{
		{Name: "run checkouts", Path: "/state/worktrees", Bytes: 64 << 30, MeasuredAt: at},
		{Name: "scratch folders", Path: "/state/scratch", Bytes: 9 << 30, MeasuredAt: at.Add(time.Minute), LowerBound: true},
	}
	if err := store.Record(figures); err != nil {
		t.Fatal(err)
	}
	read, err := store.Read()
	if err != nil || len(read.Figures) != 2 || !read.Latest().Equal(at.Add(time.Minute)) {
		t.Fatalf("Read() = %+v, %v", read, err)
	}
	if said := read.Figures[0].Says(); !strings.HasPrefix(said, "run checkouts 64.0 GB, measured at ") {
		t.Fatalf("Says() = %q", said)
	}
	if said := read.Figures[1].Says(); !strings.Contains(said, "at least 9.0 GB (the measurement stopped at its time limit)") {
		t.Fatalf("a lower bound says %q", said)
	}
	other, err := NewDiskMeasurementStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	if read, _ := other.Read(); len(read.Figures) != 0 {
		t.Fatalf("another state directory reads %+v", read)
	}
}

func TestSayDiskBytes(t *testing.T) {
	for size, want := range map[int64]string{12: "12 bytes", 3 << 20: "3 MB", 31 << 30: "31.0 GB"} {
		if got := SayDiskBytes(size); got != want {
			t.Fatalf("SayDiskBytes(%d) = %q, want %q", size, got, want)
		}
	}
}
