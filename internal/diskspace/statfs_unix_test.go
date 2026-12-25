//go:build darwin || linux

package diskspace

import (
	"os"
	"path/filepath"
	"testing"
)

// Places on one file system are read once, as one disk naming all of them, and
// a place not made yet is read at the folder above it.
func TestPlacesOnOneFileSystemAreOneDisk(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	reading := Read([]Place{
		{Name: "the state directory", Path: filepath.Join(root, "state")},
		{Name: "the repository", Path: root},
		{Name: "the temporary folder", Path: filepath.Join(root, "not", "made", "yet")},
	})
	if len(reading.Problems) != 0 || len(reading.Disks) != 1 {
		t.Fatalf("reading = %+v, want one disk and no problems", reading)
	}
	disk, _ := reading.Lowest()
	if got := disk.Holds(); got != "the state directory, the repository and the temporary folder" {
		t.Fatalf("Holds() = %q", got)
	}
	if disk.Free <= 0 {
		t.Fatalf("free = %d, want the disk's free space", disk.Free)
	}
}
