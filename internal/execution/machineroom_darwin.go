package execution

import "golang.org/x/sys/unix"

// darwinMemoryCritical is kern.memorystatus_vm_pressure_level at its worst:
// 1 is normal, 2 a warning, 4 critical. The count of free pages is not read,
// because macOS keeps it low on a machine with memory to spare.
const darwinMemoryCritical = 4

func memoryShort() bool {
	level, err := unix.SysctlUint32("kern.memorystatus_vm_pressure_level")
	return err == nil && level == darwinMemoryCritical
}

// userProcessLimit is the most processes one user may have, or the harness's
// own limit where that is lower, because a check inherits it. Zero is a limit
// that could not be read.
func userProcessLimit() int {
	most, err := unix.SysctlUint32("kern.maxprocperuid")
	if err != nil {
		return 0
	}
	var own unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NPROC, &own); err == nil && own.Cur > 0 && own.Cur < uint64(most) {
		return int(own.Cur)
	}
	return int(most)
}
