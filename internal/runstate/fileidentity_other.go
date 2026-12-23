//go:build !(darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd)

package runstate

import "io/fs"

// identityOf has no file number to give on a platform without one, so no stamp
// is kept on disk there and every record is decoded from its own file.
func identityOf(fs.FileInfo) (device, inode uint64, ok bool) { return 0, 0, false }
