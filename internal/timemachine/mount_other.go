//go:build !darwin

package timemachine

// MountPoint answers the root on a system other than macOS. Only macOS has
// tmutil, so nothing here asks it about snapshots except a test standing a
// script in for tmutil, and that test is handed the root, the disk tmutil
// itself reads when it is given none.
func MountPoint(string) (string, error) {
	return "/", nil
}
