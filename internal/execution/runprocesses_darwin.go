package execution

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

// systemProcessTable reads macOS's processes from the kernel: the process list
// from kern.proc.all, and each process's starting arguments and environment
// from its kern.procargs2 record.
type systemProcessTable struct{}

func (systemProcessTable) list() ([]processEntry, error) { return darwinProcesses(true) }

// brief reads the kernel's process list alone.
func (systemProcessTable) brief() ([]processEntry, error) { return darwinProcesses(false) }

func (systemProcessTable) arguments(pid int) []string {
	_, arguments, _ := darwinStartingArguments(pid)
	return arguments
}

func darwinProcesses(environments bool) ([]processEntry, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	uid := uint32(os.Getuid())
	entries := make([]processEntry, 0, len(procs))
	for _, proc := range procs {
		if proc.Eproc.Ucred.Uid != uid {
			continue
		}
		pid := int(proc.Proc.P_pid)
		entry := processEntry{
			PID:    pid,
			Parent: int(proc.Eproc.Ppid),
			Group:  int(proc.Eproc.Pgid),
			Start:  fmt.Sprintf("%d.%06d", proc.Proc.P_starttime.Sec, proc.Proc.P_starttime.Usec),
			Gone:   proc.Proc.P_stat == darwinZombie,
		}
		if environments {
			entry.Command, _, entry.Environment = darwinStartingArguments(pid)
		}
		if entry.Command == "" {
			entry.Command = unix.ByteSliceToString(proc.Proc.P_comm[:])
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// darwinZombie is the kernel's SZOMB: a process that has exited and waits to be
// reaped.
const darwinZombie = 5

// darwinStartingArguments reads a process's kern.procargs2 record: the number
// of arguments, the executable's path, the arguments, and then the environment
// it started with. A record that cannot be read gives no environment, which
// makes the process nobody's run's.
func darwinStartingArguments(pid int) (string, []string, []string) {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(raw) < 4 {
		return "", nil, nil
	}
	argc := int(binary.LittleEndian.Uint32(raw[:4]))
	rest := raw[4:]
	end := bytes.IndexByte(rest, 0)
	if end < 0 {
		return "", nil, nil
	}
	command := filepath.Base(string(rest[:end]))
	rest = rest[end:]
	for len(rest) > 0 && rest[0] == 0 {
		rest = rest[1:]
	}
	fields := bytes.Split(rest, []byte{0})
	if len(fields) < argc {
		return command, nil, nil
	}
	arguments := make([]string, 0, argc)
	for _, field := range fields[:argc] {
		arguments = append(arguments, string(field))
	}
	// Read, even if empty: nil is kept for a record that could not be read.
	environment := []string{}
	for _, field := range fields[argc:] {
		if len(field) == 0 {
			break
		}
		environment = append(environment, string(field))
	}
	return command, arguments, environment
}

func (systemProcessTable) workingDirectories(pids []int) map[int]string {
	return lsofWorkingDirectories(pids)
}

func (systemProcessTable) holding(paths []string) map[int]bool {
	return lsofHolding(paths)
}

func (systemProcessTable) listening(pid int) []string {
	return lsofListening(pid)
}

// connections reads every established TCP socket and every socket file lsof
// can see, and finds each live local connection's other end among them.
func (systemProcessTable) connections() (map[int][]localConnection, error) {
	tcp, err := lsofOutput("pfdn", "-iTCP", "-sTCP:ESTABLISHED")
	if err != nil {
		return nil, err
	}
	sockets, err := lsofOutput("pfdn", "-U")
	if err != nil {
		return nil, err
	}
	return lsofConnections(tcp, sockets), nil
}

func sendSignal(pid int, signal syscall.Signal) error {
	return syscall.Kill(pid, signal)
}

// pauseSignal has a process stop where it is until it is killed or continued.
const pauseSignal = syscall.SIGSTOP
