package config

import "fmt"

// execution.disk_low_free_gib and execution.disk_hold_free_gib: the free space,
// on the disk with least of it among those the factory uses, below which the
// health check warns, and below which new work is to be held
// (docs/designs/low-disk-space.md, section 2). Both change when the harness
// says or does something and grant nothing; the development manager sets them,
// and their bounds are held here.

const (
	// DefaultDiskLowFreeGiB is the design's warning level.
	DefaultDiskLowFreeGiB = 40
	// DefaultDiskHoldFreeGiB is the design's level for holding new work.
	DefaultDiskHoldFreeGiB = 20
	// MinDiskHoldFreeGiB and MaxDiskHoldFreeGiB bound the hold level: under 2
	// GiB a checkout or a check fails before anything is held, and past 500 the
	// factory would hold work on a disk with room for weeks of it.
	MinDiskHoldFreeGiB = 2
	MaxDiskHoldFreeGiB = 500
	// MinDiskLevelGapGiB is how far the warning level must sit above the hold
	// level, so a warning is always said before work is held, and
	// MaxDiskLowFreeGiB the highest warning level.
	MinDiskLevelGapGiB = 5
	MaxDiskLowFreeGiB  = 2000
)

// DiskLowFreeGiBInForce is execution.disk_low_free_gib, with zero read as the
// default.
func (e Execution) DiskLowFreeGiBInForce() int {
	if e.DiskLowFreeGiB == 0 {
		return DefaultDiskLowFreeGiB
	}
	return e.DiskLowFreeGiB
}

// DiskHoldFreeGiBInForce is execution.disk_hold_free_gib, with zero read as the
// default.
func (e Execution) DiskHoldFreeGiBInForce() int {
	if e.DiskHoldFreeGiB == 0 {
		return DefaultDiskHoldFreeGiB
	}
	return e.DiskHoldFreeGiB
}

// DiskLowFreeBytes is the warning level in bytes.
func (e Execution) DiskLowFreeBytes() int64 { return int64(e.DiskLowFreeGiBInForce()) << 30 }

// diskSpaceProblems refuses a hold level outside its bounds, and a warning level
// over its highest or less than MinDiskLevelGapGiB above the hold level in
// force. Each is judged on the value in force, so a project that sets only one
// of the two is held against the other's default.
func diskSpaceProblems(c Config) []string {
	var problems []string
	hold, low := c.Execution.DiskHoldFreeGiBInForce(), c.Execution.DiskLowFreeGiBInForce()
	if hold < MinDiskHoldFreeGiB || hold > MaxDiskHoldFreeGiB {
		problems = append(problems, fmt.Sprintf("execution.disk_hold_free_gib is %d, and the free space below which new work is held must be at least %d and at most %d GiB", hold, MinDiskHoldFreeGiB, MaxDiskHoldFreeGiB))
	}
	if low > MaxDiskLowFreeGiB {
		problems = append(problems, fmt.Sprintf("execution.disk_low_free_gib is %d, and the free space below which low disk space is warned of must be at most %d GiB", low, MaxDiskLowFreeGiB))
	} else if low < hold+MinDiskLevelGapGiB {
		problems = append(problems, fmt.Sprintf("execution.disk_low_free_gib is %d, and the free space below which low disk space is warned of must be at least %d GiB more than execution.disk_hold_free_gib, which is %d", low, MinDiskLevelGapGiB, hold))
	}
	return problems
}

// DiskHoldFreeBytes is the level for holding new work in bytes.
func (e Execution) DiskHoldFreeBytes() int64 { return int64(e.DiskHoldFreeGiBInForce()) << 30 }
