package diskspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAPlaceThatCannotBeReadIsNamed(t *testing.T) {
	reading := Read([]Place{{Name: "the repository", Path: ""}})
	if len(reading.Disks) != 0 || len(reading.Problems) != 1 || !strings.Contains(reading.Problems[0], "the repository") {
		t.Fatalf("reading = %+v, want the place named as not read", reading)
	}
}

func TestLowestIsTheDiskWithLeastFree(t *testing.T) {
	reading := Reading{Disks: []Disk{{Places: []string{"a"}, Free: 50}, {Places: []string{"b"}, Free: 10}, {Places: []string{"c"}, Free: 30}}}
	if disk, ok := reading.Lowest(); !ok || disk.Holds() != "b" {
		t.Fatalf("Lowest() = %+v, %v", disk, ok)
	}
	if _, ok := (Reading{}).Lowest(); ok {
		t.Fatal("an empty reading has a lowest disk")
	}
}

// A measurement adds up the files under the folder without following a link,
// reads an absent folder as nothing, and one given no time is a lower bound.
func TestMeasureAddsUpFilesAndStopsAtItsLimit(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "big"), make([]byte, 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, size := range map[string]int{"one": 100, "a/two": 20, "a/b/three": 3} {
		if err := os.WriteFile(filepath.Join(root, name), make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	measured, err := Measure(context.Background(), root, time.Minute)
	if err != nil || measured.Bytes != 123 || measured.Stopped || measured.Absent {
		t.Fatalf("Measure() = %+v, %v; want 123 bytes, whole", measured, err)
	}
	measured, err = Measure(context.Background(), filepath.Join(root, "missing"), time.Minute)
	if err != nil || !measured.Absent || measured.Bytes != 0 {
		t.Fatalf("Measure(missing) = %+v, %v; want absent", measured, err)
	}
	measured, err = Measure(context.Background(), root, 0)
	if err != nil || !measured.Stopped {
		t.Fatalf("Measure(no time) = %+v, %v; want it stopped", measured, err)
	}
}
