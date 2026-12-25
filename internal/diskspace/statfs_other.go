//go:build !(darwin || linux)

package diskspace

// fileSystem is not read on a system this package has no call for; each place
// is then named as not read rather than as having no space.
func fileSystem(string) (uint64, int64, error) { return 0, 0, errNotRead }
