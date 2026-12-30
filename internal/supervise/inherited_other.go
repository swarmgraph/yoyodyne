//go:build !(darwin || linux)

package supervise

// CollectInherited has nothing to do where the children of a process cannot be
// listed.
func CollectInherited() error { return nil }
