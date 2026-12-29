package execution

import (
	"math"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func memoryShort() bool {
	raw, err := os.ReadFile("/proc/meminfo")
	return err == nil && linuxMemoryShort(string(raw))
}

// linuxMemoryShort reports less than a twentieth of memory available, from the
// text of /proc/meminfo.
func linuxMemoryShort(meminfo string) bool {
	figures := map[string]uint64{}
	for _, line := range strings.Split(meminfo, "\n") {
		name, rest, _ := strings.Cut(line, ":")
		if fields := strings.Fields(rest); len(fields) > 0 {
			if value, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
				figures[name] = value
			}
		}
	}
	available, read := figures["MemAvailable"]
	return read && figures["MemTotal"] > 0 && available < figures["MemTotal"]/20
}

// userProcessLimit is the most processes the harness's user may have, which a
// check inherits. Zero is no limit, or one that could not be read.
func userProcessLimit() int {
	var own unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NPROC, &own); err != nil || own.Cur > math.MaxInt32 {
		return 0
	}
	return int(own.Cur)
}
