//go:build darwin || linux

package diskspace

import "syscall"

// fileSystem is the device the path is on, which tells one file system from
// another, and the space free on it for an ordinary user: the blocks available
// to a process without the system's privileges, not every free block.
func fileSystem(path string) (uint64, int64, error) {
	var stat syscall.Stat_t
	if err := syscall.Stat(path, &stat); err != nil {
		return 0, 0, err
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return 0, 0, err
	}
	return uint64(stat.Dev), int64(fs.Bavail) * int64(fs.Bsize), nil
}
