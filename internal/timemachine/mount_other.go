//go:build !darwin

package timemachine

import "errors"

// MountPoint is not read off a system that has no Time Machine.
func MountPoint(string) (string, error) {
	return "", errors.New("only macOS has Time Machine's local snapshots")
}
