package timemachine

import (
	"golang.org/x/sys/unix"
)

// MountPoint is where the disk holding path is mounted, which is how
// `tmutil listlocalsnapshotdates` is told which disk to read.
func MountPoint(path string) (string, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return "", err
	}
	return unix.ByteSliceToString(stat.Mntonname[:]), nil
}
