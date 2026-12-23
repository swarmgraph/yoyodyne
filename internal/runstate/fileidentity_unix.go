//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package runstate

import (
	"io/fs"
	"syscall"
)

// identityOf is the device and file number of a stamped file, which is what
// os.SameFile compares here, so a stamp kept on disk can be compared with one
// taken by a later process (savedrunrecords.go).
func identityOf(info fs.FileInfo) (device, inode uint64, ok bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	return uint64(stat.Dev), uint64(stat.Ino), true
}
