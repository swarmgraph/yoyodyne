package execution

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Whether this machine has room to start another program: how many processes
// the user the harness runs as has, against the most the machine allows one
// user, and whether the operating system says memory is short. Both are read
// from the operating system's own records and no program is started to read
// them, because the reading is made exactly when programs cannot be started.
// What a check's failure on a machine short of either means is decided in
// internal/checks (machineshort.go).

// MachineReading is one reading of the machine. A figure that could not be read
// is left at zero and says nothing: it is never a sign of shortage.
type MachineReading struct {
	At time.Time `json:"at"`
	// Processes is how many processes the user has, and ProcessLimit the most
	// the machine allows one user. On Linux both count threads, which is what
	// its limit counts.
	Processes    int `json:"processes,omitempty"`
	ProcessLimit int `json:"process_limit,omitempty"`
	// Held is how many of Processes belonged to the check the reading was made
	// for (CheckProcesses), and zero for a reading made for none.
	Held int `json:"held,omitempty"`
	// MemoryShort is the operating system saying memory is short: macOS's
	// memory pressure level at critical, or less than a twentieth of memory
	// available on Linux.
	MemoryShort bool `json:"memory_short,omitempty"`
}

// ShortOfProcesses reports the user at or past four fifths of the machine's
// limit for one user.
func (r MachineReading) ShortOfProcesses() bool {
	return r.ProcessLimit > 0 && r.Processes*5 >= r.ProcessLimit*4
}

// Short reports a machine short of processes or of memory.
func (r MachineReading) Short() bool { return r.ShortOfProcesses() || r.MemoryShort }

// FilledByCheck reports a machine short of processes more than half of which
// belonged to the check itself. A shortage of memory is never said to be the
// check's, because no reading says whose memory it is.
func (r MachineReading) FilledByCheck() bool {
	return r.ShortOfProcesses() && r.Held*2 > r.Processes
}

// Says is the reading in words, as a phrase.
func (r MachineReading) Says() string {
	var parts []string
	if r.ProcessLimit > 0 {
		parts = append(parts, fmt.Sprintf("%d processes of the %d the machine allows one user", r.Processes, r.ProcessLimit))
	}
	if r.MemoryShort {
		parts = append(parts, "memory reported short by the operating system")
	}
	if len(parts) == 0 {
		return "no shortage that could be read"
	}
	return strings.Join(parts, " and ")
}

// CheckProcesses names the processes that belong to one check: its process
// group, and, for a check started with a run's identifier, every process
// carrying that identifier. What any of those started belongs to it too.
type CheckProcesses struct {
	RunID        string
	ProcessGroup int
}

// Machine reads this machine. The zero value reads the real one.
type Machine struct {
	// processes stands in for the machine's process list in a test.
	processes processTable
}

// Read reads the machine for a check, or for nobody where of is the zero
// value.
func (m Machine) Read(of CheckProcesses) MachineReading {
	reading := MachineReading{At: time.Now().UTC(), MemoryShort: memoryShort()}
	table := m.processes
	if table == nil {
		table = systemProcessTable{}
	}
	entries, err := table.list()
	if err != nil {
		return reading
	}
	reading.ProcessLimit = userProcessLimit()
	reading.Processes = processCount(entries)
	reading.Held = of.heldAmong(newProcessTree(entries))
	return reading
}

// count is what a process counts toward the machine's limit: one, or as many
// as it has threads where the limit counts those.
func (e processEntry) count() int { return max(e.Threads, 1) }

func processCount(entries []processEntry) int {
	total := 0
	for _, entry := range entries {
		total += entry.count()
	}
	return total
}

// heldAmong is how many of the listed processes are the check's, or were
// started by a process of the check.
func (c CheckProcesses) heldAmong(tree *processTree) int {
	if c.RunID == "" && c.ProcessGroup <= 0 {
		return 0
	}
	signs := runSigns{groups: map[int]string{}}
	if c.ProcessGroup > 0 {
		signs.groups[c.ProcessGroup] = c.RunID
	}
	held := 0
	for pid, run := range signs.runs(tree) {
		if run == c.RunID {
			held += tree.byPID[pid].count()
		}
	}
	return held
}

// processTree is one reading's processes in an order that has each after its
// parent. What a process takes from those above it is worked out once in that
// order and kept, never by climbing from each process: a runaway command can be
// one chain thousands long, and climbing it from every process would take longer
// than the command takes to use up the machine.
type processTree struct {
	byPID map[int]processEntry
	order []processEntry
	// followed counts the parents looked up, so that a test can hold the work to
	// the number of processes.
	followed int
}

func newProcessTree(entries []processEntry) *processTree {
	t := &processTree{byPID: make(map[int]processEntry, len(entries)), order: make([]processEntry, 0, len(entries))}
	for _, entry := range entries {
		t.byPID[entry.PID] = entry
	}
	placed := make(map[int]bool, len(entries))
	var climbed []processEntry
	for _, entry := range t.byPID {
		climbed = climbed[:0]
		// A loop of parents, which a list read while numbers are handed on can
		// show, ends at the first process met twice.
		for listed := true; listed && !placed[entry.PID]; entry, listed = t.parent(entry) {
			placed[entry.PID] = true
			climbed = append(climbed, entry)
		}
		for index := len(climbed) - 1; index >= 0; index-- {
			t.order = append(t.order, climbed[index])
		}
	}
	return t
}

func (t *processTree) parent(entry processEntry) (processEntry, bool) {
	t.followed++
	parent, listed := t.byPID[entry.Parent]
	return parent, listed
}

// below is every process with one of targets running above it.
func (t *processTree) below(targets map[int]processEntry) map[int]bool {
	below := map[int]bool{}
	for _, entry := range t.order {
		parent, listed := t.parent(entry)
		if !listed || parent.PID <= 1 {
			continue
		}
		target, targeted := targets[parent.PID]
		if targeted && target.Start == parent.Start || below[parent.PID] {
			below[entry.PID] = true
		}
	}
	return below
}

// runSigns says whose run each process of one reading is, which is the one way
// the harness counts: for a check on a short machine above, and for a run
// against its limit (runwatch.go). groups is the process groups the harness
// made, each with its run, empty for a check of no run.
type runSigns struct {
	groups map[int]string
}

// runs is each process's run, named by the nearest sign, on the process itself
// or on the running processes above it. One with no sign is left out. An
// identifier says more than a group, so a process of another run is never
// counted for the one whose group it is in; a group made for no run is known by
// the group alone, because a harness started inside a run passes that run's
// identifier on.
func (s runSigns) runs(tree *processTree) map[int]string {
	runs := make(map[int]string, len(tree.order))
	for _, entry := range tree.order {
		if entry.PID <= 1 {
			continue
		}
		run, grouped := s.groups[entry.Group]
		if id, carries := runIdentityIn(entry.Environment); carries && (!grouped || run != "") {
			runs[entry.PID] = id
			continue
		}
		if grouped {
			runs[entry.PID] = run
			continue
		}
		if parent, listed := tree.parent(entry); listed {
			if above, signed := runs[parent.PID]; signed {
				runs[entry.PID] = above
			}
		}
	}
	return runs
}

// trialProgram is the small program started to find out whether programs start
// at all, and trialStartLimit how long it is given.
const (
	trialProgram    = "/bin/sh"
	trialStartLimit = 10 * time.Second
)

// TrialStart starts a small program and waits for it, and returns why it could
// not be.
func (m Machine) TrialStart(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, trialStartLimit)
	defer cancel()
	if err := exec.CommandContext(ctx, trialProgram, "-c", ":").Run(); err != nil {
		return errors.Join(errors.New("a small program could not be started"), err)
	}
	return nil
}
