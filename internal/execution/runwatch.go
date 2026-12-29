package execution

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"syscall"
	"time"
)

// One run may not use up the machine's processes
// (docs/designs/stopping-a-runaway-command.md). While a session or a check of a
// run is going, the harness counts what each run holds, and when a run passes
// its limit it stops the command that holds the most, and everything that
// command started, at once.
//
// It is the one place a process is stopped while a session or check of its own
// run is still going, and only for a run that is over its limit. Every other
// stop is runprocesses.go's.
//
// Nothing here starts a program, because it works exactly when none may be
// startable: the table it reads through (watchTable) has none of the readings
// that run lsof on macOS.

// RunProcessLimit is the most processes one run may hold on this machine:
// configured, or an eighth of what the machine allows one user where that is
// zero, and never more than a quarter of it. Where the machine sets no limit,
// or it could not be read (machine is zero), configured is used as it is and
// defaultRunProcessLimit stands for none.
func RunProcessLimit(configured, machine int) int {
	if machine <= 0 {
		if configured > 0 {
			return configured
		}
		return defaultRunProcessLimit
	}
	limit := configured
	if limit <= 0 {
		limit = machine / 8
	}
	return max(min(limit, machine/4), 1)
}

// defaultRunProcessLimit is one run's limit on a machine that sets none.
const defaultRunProcessLimit = 2000

// UserProcessLimit is the most processes this machine allows one user, and
// zero where it sets no limit or it could not be read.
func UserProcessLimit() int { return userProcessLimit() }

// How the watch paces itself, and how a stop does.
const (
	watchEvery     = time.Second
	watchFullEvery = 5 * time.Second
	// watchRise is how far the user's count rises before a full reading is made
	// at once.
	watchRise = 200
	// pauseRounds is how often a stop reads the list again for processes that
	// appeared while it was pausing.
	pauseRounds = 20
	// goneWithin is how long a stop looks for what it killed to be gone.
	goneWithin = 5 * time.Second
	// passesBeforeEnd is how many times one session may take its run past the
	// limit: at the last of them the session is ended.
	passesBeforeEnd = 3
)

// ProcessWatch asks for a session's or a check's processes to be counted for
// its run while it is going, and stopped if the run passes its limit.
type ProcessWatch struct {
	// RunID is the run the command is started for, and Limit the configured
	// limit, zero where none is (RunProcessLimit).
	RunID string
	Limit int
	// Whose says what the command is, for the record: the role's name for a
	// session, and StoppedCheck for a check.
	Whose string
	// Check is a check, which is one command and is stopped whole. Text is the
	// check as it is configured.
	Check bool
	Text  string
	// OwnPrograms are the programs the provider's adapter names as the
	// session's own. The process the harness started is always one of them.
	OwnPrograms []string
	// EndOnStop is a session that cannot be told what was stopped while it goes
	// on, so it is ended the first time.
	EndOnStop bool
	// Stopped is given each stop, and Crowded the machine nearing its limit
	// with no run over its own. Both are optional, and both are called from the
	// goroutine running Run, as the output observer is.
	Stopped func(ProcessStop)
	Crowded func(ProcessCrowding)
}

// watchTable is the machine's processes as the watch reads them. It is apart
// from processTable so that nothing here can reach a reading that starts a
// program.
type watchTable interface {
	// list is the processes of the user the harness runs as.
	list() ([]processEntry, error)
	// brief is the same without reading any process's environment, which is
	// what makes it cheap enough for every second.
	brief() ([]processEntry, error)
	// arguments is what a process was started with, its program first, and nil
	// where it cannot be read.
	arguments(pid int) []string
}

// runWatch watches every session and check this process has going. There is
// one for the whole process (watch), and a test makes its own.
type runWatch struct {
	table        watchTable
	signal       func(pid int, signal syscall.Signal) error
	machineLimit func() int
	every        time.Duration
	fullEvery    time.Duration
	goneWithin   time.Duration

	// mu holds the sessions and checks being watched. passing is held by a
	// reading and by the stop it leads to, so a command that ends waits for a
	// stop in progress to say what it did.
	mu      sync.Mutex
	watched []*watchedProcess
	running bool
	due     bool

	passing   sync.Mutex
	lastTotal int
	lastFull  time.Time
	crowded   map[string]bool
}

// watch is this process's own.
var watch = &runWatch{}

// watchedProcess is one session or check being watched.
type watchedProcess struct {
	ProcessWatch
	pid   int
	start string

	mu      sync.Mutex
	replied bool
	passes  int
	pending []watchNotice
	ready   chan struct{}
}

// watchNotice is what the watch has to say to the goroutine running a command:
// a stop, with whether the command itself is to be ended, or a crowded machine.
type watchNotice struct {
	stop  *ProcessStop
	end   bool
	crowd *ProcessCrowding
}

// add starts watching a command that has just been started.
func (w *runWatch) add(request ProcessWatch, started StartedProcess) *watchedProcess {
	process := &watchedProcess{ProcessWatch: request, pid: started.PID, ready: make(chan struct{}, 1)}
	if entries, err := w.reads().brief(); err == nil {
		for _, entry := range entries {
			if entry.PID == started.PID {
				process.start = entry.Start
				break
			}
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.watched = append(w.watched, process)
	if !w.running {
		w.running = true
		go w.run()
	}
	return process
}

// end stops watching a command. When it returns, a stop that was in progress
// has finished and its notice is waiting in process.
func (w *runWatch) end(process *watchedProcess) {
	w.mu.Lock()
	for index, one := range w.watched {
		if one == process {
			w.watched = append(w.watched[:index:index], w.watched[index+1:]...)
			break
		}
	}
	w.mu.Unlock()
	w.passing.Lock()
	defer w.passing.Unlock()
}

// afterReply says a session has written its last reply, so everything it left
// is stopped at once if its run is over the limit. It has the next look be a
// full reading.
func (w *runWatch) afterReply(process *watchedProcess) {
	process.mu.Lock()
	process.replied = true
	process.mu.Unlock()
	w.mu.Lock()
	w.due = true
	w.mu.Unlock()
}

// run looks once a second for as long as anything is being watched.
func (w *runWatch) run() {
	ticker := time.NewTicker(orDefault(w.every, watchEvery))
	defer ticker.Stop()
	for range ticker.C {
		w.mu.Lock()
		if len(w.watched) == 0 {
			w.running = false
			w.mu.Unlock()
			return
		}
		w.mu.Unlock()
		w.look()
	}
}

// look counts the user's processes, and makes a full reading where one is due
// or the count has risen by watchRise since the last.
func (w *runWatch) look() {
	w.passing.Lock()
	defer w.passing.Unlock()
	w.mu.Lock()
	due := w.due
	w.due = false
	w.mu.Unlock()
	if !due && time.Since(w.lastFull) < orDefault(w.fullEvery, watchFullEvery) {
		entries, err := w.reads().brief()
		if err != nil || processCount(entries) < w.lastTotal+watchRise {
			return
		}
	}
	w.read()
}

// read makes a full reading and stops what it finds over its limit. passing is
// held.
func (w *runWatch) read() {
	reading, err := w.reading()
	if err != nil {
		return
	}
	w.lastFull, w.lastTotal = time.Now(), reading.total
	machine := w.machine()
	anyOver := false
	for _, run := range reading.runs {
		if reading.held[run] > reading.limit(run, machine) {
			anyOver = true
			w.stop(run, reading, machine)
		}
	}
	short := MachineReading{Processes: reading.total, ProcessLimit: machine}.ShortOfProcesses()
	if !short {
		w.crowded = nil
	}
	if !short || anyOver {
		return
	}
	if w.crowded == nil {
		w.crowded = map[string]bool{}
	}
	for _, run := range reading.runs {
		if !w.crowded[run] {
			w.crowded[run] = true
			crowd := ProcessCrowding{UserTotal: reading.total, UserLimit: machine, Held: reading.held[run], Limit: reading.limit(run, machine)}
			reading.watches[run][0].tell(watchNotice{crowd: &crowd})
		}
	}
}

// stop stops the commands of a run over its limit, the one holding the most
// first, until the run would hold no more than half its limit, and tells each
// session and check whose command it was.
func (w *runWatch) stop(run string, reading watchReading, machine int) {
	limit, held := reading.limit(run, machine), reading.held[run]
	commands := reading.commands(run)
	// What a session left after its last reply is all stopped.
	afterReply := map[*watchedProcess]bool{}
	for _, process := range reading.watches[run] {
		afterReply[process] = process.hasReplied()
	}
	var chosen []*runCommand
	remaining := held
	for _, command := range commands {
		if remaining > limit/2 || afterReply[command.of] {
			chosen = append(chosen, command)
			remaining -= command.count
		}
	}
	stops := map[*watchedProcess]*ProcessStop{}
	for _, command := range chosen {
		stop := stops[command.of]
		if stop != nil {
			stop.OtherCommands++
			continue
		}
		stops[command.of] = &ProcessStop{
			Whose: command.of.Whose, Command: w.textOf(command), Held: command.count, Programs: command.programs(),
			AfterReply: afterReply[command.of],
		}
	}
	var left []LeftProcess
	if len(chosen) > 0 {
		left = w.stopCommands(run, reading, chosen)
	}
	stillOver := false
	if after, err := w.reading(); err == nil {
		stillOver = after.held[run] > limit
		// The next rise is measured from what is left now.
		w.lastTotal = after.total
	}
	for _, process := range reading.watches[run] {
		stop := stops[process]
		if stop == nil {
			// A run still over with nothing more to stop is over on its sessions'
			// own programs, so the sessions are what is ended.
			if !stillOver {
				continue
			}
			stop = &ProcessStop{Whose: process.Whose, AfterReply: afterReply[process]}
		}
		process.passes++
		stop.At, stop.RunHeld, stop.Limit, stop.UserTotal, stop.Left = time.Now().UTC(), held, limit, reading.total, left
		left = nil
		switch {
		case process.Check, stop.AfterReply:
			stop.Ended = EndedWithIt
		case stillOver:
			stop.Ended = EndedStillOver
		case process.EndOnStop:
			stop.Ended = EndedNotTold
		case process.passes >= passesBeforeEnd:
			stop.Ended = EndedThirdTime
		}
		process.tell(watchNotice{stop: stop, end: stop.Ended != ""})
	}
}

// stopCommands pauses every process of the commands, reads the list again and
// pauses what appeared in between until nothing new does, kills them all, and
// returns what is still running after that. The list is read again before every
// round of signals, and a number whose process started at another time than the
// one that was read is left alone.
func (w *runWatch) stopCommands(run string, first watchReading, commands []*runCommand) []LeftProcess {
	targets := map[int]processEntry{}
	keys := map[string]bool{}
	orphans := false
	take := func(entry processEntry) {
		targets[entry.PID] = entry
		// What a target's group is left with when its parents have ended is
		// the target's command still.
		keys[groupKey(entry.Group)] = true
	}
	for _, command := range commands {
		keys[command.key] = true
		orphans = orphans || command.orphans
		for _, member := range command.members {
			if !member.Gone {
				take(member)
			}
		}
	}
	refused := map[int]string{}
	paused := map[int]bool{}
	for range pauseRounds {
		now, err := w.reading()
		if err != nil {
			break
		}
		for _, command := range now.commands(run) {
			for _, member := range command.members {
				known, listed := first.byPID[member.PID]
				appeared := !listed || known.Start != member.Start
				mine := keys[command.key] || now.descendsFrom(member, targets) ||
					command.orphans && (keys[groupKey(member.Group)] || orphans && appeared)
				if mine && !member.Gone {
					take(member)
				}
			}
		}
		found := false
		for pid, target := range targets {
			if paused[pid] || !now.stillRuns(target) {
				continue
			}
			paused[pid], found = true, true
			if err := w.sends(pid, pauseSignal); err != nil && !errors.Is(err, syscall.ESRCH) {
				refused[pid] = signalRefusal(err)
			}
		}
		if !found {
			break
		}
	}
	killed := map[int]bool{}
	deadline := time.Now().Add(orDefault(w.goneWithin, goneWithin))
	for {
		entries, err := w.reads().brief()
		if err == nil {
			now := newWatchReading(entries, nil)
			for pid, target := range targets {
				if !now.stillRuns(target) {
					delete(targets, pid)
					continue
				}
				if killed[pid] {
					continue
				}
				killed[pid] = true
				if err := w.sends(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
					refused[pid] = signalRefusal(err)
				}
			}
		}
		if len(targets) == 0 || !time.Now().Before(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	left := make([]LeftProcess, 0, len(targets))
	for pid, target := range targets {
		why := "the harness could not stop it: it was still running after the kill signal"
		if refusal := refused[pid]; refusal != "" {
			why = "the harness could not stop it: " + refusal
		}
		left = append(left, LeftProcess{PID: pid, Command: target.Command, Why: why})
	}
	sort.Slice(left, func(i, j int) bool { return left[i].PID < left[j].PID })
	return left[:min(len(left), maxStopLeft)]
}

// maxStopLeft bounds how many processes one stop names as still running.
const maxStopLeft = 20

func (w *runWatch) reads() watchTable {
	if w.table != nil {
		return w.table
	}
	return systemProcessTable{}
}

func (w *runWatch) sends(pid int, signal syscall.Signal) error {
	if w.signal != nil {
		return w.signal(pid, signal)
	}
	return sendSignal(pid, signal)
}

func (w *runWatch) machine() int {
	if w.machineLimit != nil {
		return w.machineLimit()
	}
	return userProcessLimit()
}

func (w *runWatch) reading() (watchReading, error) {
	entries, err := w.reads().list()
	if err != nil {
		return watchReading{}, err
	}
	w.mu.Lock()
	watched := append([]*watchedProcess(nil), w.watched...)
	w.mu.Unlock()
	return newWatchReading(entries, watched), nil
}

// textOf is the command as it was typed, as nearly as it can be read.
func (w *runWatch) textOf(command *runCommand) string {
	if command.of.Check {
		return command.of.Text
	}
	if text := commandText(w.reads().arguments(command.top.PID)); text != "" {
		return text
	}
	return command.top.Command
}

func orDefault(span, otherwise time.Duration) time.Duration {
	if span > 0 {
		return span
	}
	return otherwise
}

func (p *watchedProcess) hasReplied() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.replied
}

func (p *watchedProcess) tell(notice watchNotice) {
	p.mu.Lock()
	p.pending = append(p.pending, notice)
	p.mu.Unlock()
	select {
	case p.ready <- struct{}{}:
	default:
	}
}

func (p *watchedProcess) notices() []watchNotice {
	p.mu.Lock()
	defer p.mu.Unlock()
	taken := p.pending
	p.pending = nil
	return taken
}

// watchedCommand is the watch as the runner of one command sees it. The zero
// value is a command that is not watched.
type watchedCommand struct {
	watch   *runWatch
	process *watchedProcess
	request ProcessWatch
	mask    Redactor
}

// startWatch watches a command that has just been started, where it asks for it.
func (r OSProcessRunner) startWatch(command Command, process *exec.Cmd) watchedCommand {
	if command.Watch == nil || command.Watch.RunID == "" {
		return watchedCommand{}
	}
	watching := r.watch
	if watching == nil {
		watching = watch
	}
	return watchedCommand{
		watch: watching, request: *command.Watch, mask: command.Redactor,
		process: watching.add(*command.Watch, StartedProcess{PID: process.Process.Pid, ProcessGroup: processGroupOf(process)}),
	}
}

func (c watchedCommand) ready() <-chan struct{} {
	if c.process == nil {
		return nil
	}
	return c.process.ready
}

func (c watchedCommand) afterReply() {
	if c.process != nil {
		c.watch.afterReply(c.process)
	}
}

func (c watchedCommand) end() {
	if c.process != nil {
		c.watch.end(c.process)
	}
}

// take puts what the watch has to say on the result and hands it to the
// caller, and reports whether the command is to be ended with it.
func (c watchedCommand) take(result *ProcessResult) bool {
	if c.process == nil {
		return false
	}
	ends := false
	for _, notice := range c.process.notices() {
		if notice.crowd != nil && c.request.Crowded != nil {
			c.request.Crowded(*notice.crowd)
		}
		if notice.stop == nil {
			continue
		}
		stop := notice.stop.masked(c.mask)
		result.Stops = append(result.Stops, stop)
		ends = ends || notice.end
		if c.request.Stopped != nil {
			c.request.Stopped(stop)
		}
	}
	return ends
}

// watchReading is one full reading, with whose each process is.
type watchReading struct {
	byPID    map[int]processEntry
	excluded map[int]bool
	total    int
	// runs is every run with something watched, in the order it was started,
	// watches what is watched for each, and held how much each holds.
	runs    []string
	watches map[string][]*watchedProcess
	held    map[string]int
	signs   runSigns
	groups  map[int]*watchedProcess
}

func newWatchReading(entries []processEntry, watched []*watchedProcess) watchReading {
	r := watchReading{
		byPID: make(map[int]processEntry, len(entries)), excluded: ownLineage(entries), total: processCount(entries),
		watches: map[string][]*watchedProcess{}, held: map[string]int{},
		signs: runSigns{groups: map[int]string{}}, groups: map[int]*watchedProcess{},
	}
	for _, entry := range entries {
		r.byPID[entry.PID] = entry
	}
	for _, process := range watched {
		if len(r.watches[process.RunID]) == 0 {
			r.runs = append(r.runs, process.RunID)
		}
		r.watches[process.RunID] = append(r.watches[process.RunID], process)
		// The harness makes the group, and its number is its leader's. A leader
		// that started at another time is a process that was handed the number
		// after the whole group had ended.
		if leader, runs := r.byPID[process.pid]; runs && leader.Start != process.start {
			continue
		}
		r.groups[process.pid], r.signs.groups[process.pid] = process, process.RunID
	}
	for _, entry := range entries {
		if run, found := r.runOf(entry); found && len(r.watches[run]) > 0 {
			r.held[run] += entry.count()
		}
	}
	return r
}

// limit is the run's own limit on this machine.
func (r watchReading) limit(run string, machine int) int {
	return RunProcessLimit(r.watches[run][0].Limit, machine)
}

// runOf is the run a process belongs to. The harness's own process, those it
// descends from, and process 1 belong to none.
func (r watchReading) runOf(entry processEntry) (string, bool) {
	if entry.PID <= 1 || r.excluded[entry.PID] {
		return "", false
	}
	return r.signs.runOf(r.byPID, entry)
}

// stillRuns reports a process still running under the number and start time it
// was read with.
func (r watchReading) stillRuns(entry processEntry) bool {
	now, listed := r.byPID[entry.PID]
	return listed && !now.Gone && now.Start == entry.Start
}

func (r watchReading) descendsFrom(entry processEntry, targets map[int]processEntry) bool {
	for range len(r.byPID) {
		parent, listed := r.byPID[entry.Parent]
		if !listed || parent.PID <= 1 {
			return false
		}
		if target, targeted := targets[parent.PID]; targeted && target.Start == parent.Start {
			return true
		}
		entry = parent
	}
	return false
}

// runCommand is one command of a run with everything it started. key names it
// from one reading to the next, top is its highest running process, and orphans
// says its processes' parents have all ended.
type runCommand struct {
	key     string
	of      *watchedProcess
	top     processEntry
	orphans bool
	members []processEntry
	count   int
}

// leftoverKey is the command made of the processes whose parents have ended and
// which share a group with nothing else.
const leftoverKey = "leftover"

func groupKey(group int) string { return fmt.Sprintf("group %d", group) }

// commands is the run's commands, the one holding the most first. A session's
// own programs are in none of them, and a check is one command with its first
// process in it.
func (r watchReading) commands(run string) []*runCommand {
	found := map[string]*runCommand{}
	for _, entry := range r.byPID {
		if of, runs := r.runOf(entry); !runs || of != run {
			continue
		}
		of := r.watchOf(run, entry)
		if !of.Check && r.sessionsOwn(entry) {
			continue
		}
		top, orphan := entry, false
		key := fmt.Sprintf("check %d", of.pid)
		if !of.Check {
			top, orphan = r.top(run, entry)
			key = groupKey(top.Group)
			// A command that shares its session's group is known by its highest
			// process while that process runs under the session.
			if r.groups[top.Group] != nil && !orphan {
				key = fmt.Sprintf("process %d", top.PID)
			}
		}
		command := found[key]
		if command == nil {
			command = &runCommand{key: key, of: of, top: top, orphans: orphan}
			found[key] = command
		}
		// A process still under its session says better what the command was
		// than one whose parents have ended, and an older one than a younger.
		if command.orphans && !orphan || command.orphans == orphan && top.PID < command.top.PID {
			command.top = top
		}
		command.orphans = command.orphans && orphan
		command.members = append(command.members, entry)
		command.count += entry.count()
	}
	var leftover *runCommand
	commands := make([]*runCommand, 0, len(found))
	for _, command := range found {
		if !command.orphans || len(command.members) > 1 {
			commands = append(commands, command)
			continue
		}
		if leftover == nil {
			leftover = command
			leftover.key = leftoverKey
			commands = append(commands, leftover)
			continue
		}
		if command.top.PID < leftover.top.PID {
			leftover.top = command.top
		}
		leftover.members = append(leftover.members, command.members...)
		leftover.count += command.count
	}
	sort.Slice(commands, func(i, j int) bool {
		if commands[i].count != commands[j].count {
			return commands[i].count > commands[j].count
		}
		return commands[i].top.PID < commands[j].top.PID
	})
	return commands
}

// watchOf is the session or check a process belongs to: the one whose first
// process it descends from or whose group it is in, and where neither says, the
// run's session, or its check where it has no session going.
func (r watchReading) watchOf(run string, entry processEntry) *watchedProcess {
	for range len(r.byPID) {
		if process := r.groups[entry.Group]; process != nil && process.RunID == run {
			return process
		}
		parent, listed := r.byPID[entry.Parent]
		if !listed {
			break
		}
		entry = parent
	}
	for _, process := range r.watches[run] {
		if !process.Check {
			return process
		}
	}
	return r.watches[run][0]
}

// top is the process's highest running ancestor in the run that is not one of
// its session's own programs, and whether the parents of that one have ended.
func (r watchReading) top(run string, entry processEntry) (processEntry, bool) {
	for range len(r.byPID) {
		parent, listed := r.byPID[entry.Parent]
		if !listed || parent.Gone {
			return entry, true
		}
		if of, runs := r.runOf(parent); !runs || of != run {
			return entry, true
		}
		if r.sessionsOwn(parent) {
			return entry, false
		}
		entry = parent
	}
	return entry, true
}

// sessionsOwn reports one of a session's own programs: the process the harness
// started, or one below it in the same group, in an unbroken line, whose
// program the adapter names as its own.
func (r watchReading) sessionsOwn(entry processEntry) bool {
	process := r.groups[entry.Group]
	if process == nil || process.Check {
		return false
	}
	for range len(r.byPID) {
		if entry.PID == process.pid {
			return true
		}
		if entry.Group != process.pid || !namesProgram(process.OwnPrograms, entry.Command) {
			return false
		}
		parent, listed := r.byPID[entry.Parent]
		if !listed {
			return false
		}
		entry = parent
	}
	return false
}

// kernelNameLength is how much of a program's name Linux keeps.
const kernelNameLength = 15

func namesProgram(names []string, program string) bool {
	for _, name := range names {
		if name != "" && (name == program || len(name) > kernelNameLength && name[:kernelNameLength] == program) {
			return true
		}
	}
	return false
}

// programs is the three most common programs of the command.
func (c *runCommand) programs() []ProgramCount {
	counts := map[string]int{}
	for _, member := range c.members {
		counts[member.Command] += member.count()
	}
	programs := make([]ProgramCount, 0, len(counts))
	for name, count := range counts {
		programs = append(programs, ProgramCount{Name: name, Count: count})
	}
	sort.Slice(programs, func(i, j int) bool {
		if programs[i].Count != programs[j].Count {
			return programs[i].Count > programs[j].Count
		}
		return programs[i].Name < programs[j].Name
	})
	return programs[:min(len(programs), maxStopPrograms)]
}

const maxStopPrograms = 3

// SessionPrograms is the names a provider's own programs may run under: those
// the adapter names, and the file its executable is or links to, since a
// provider installs each version under its number.
func SessionPrograms(executable string, names ...string) []string {
	path := executable
	if found, err := exec.LookPath(executable); err == nil {
		path = found
	}
	names = append(append([]string(nil), names...), filepath.Base(path))
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		names = append(names, filepath.Base(resolved))
	}
	return names
}
