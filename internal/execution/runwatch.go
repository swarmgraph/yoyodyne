package execution

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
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
	// Record is the file the run's record is kept in, which the harness's check
	// before a developer's shell command reads for a stop the developer has not
	// been told of (RunRecordVariable). Empty is a session with no such check.
	Record string
	// Told is called when the session's own output shows it was told of the stop
	// with this number. again says it was told of it before, in a refusal it had
	// already seen when it sent the command refused now. A stop it returns is
	// what the session is then ended with.
	Told func(number int, again bool) *ProcessStop

	ending *ProcessStop
}

// SessionTold is for an adapter whose session's output shows a command refused
// for a stop (RefusedForStop). It is called while that line is observed, and
// the runner ends the session after the line where Told asks for that.
func (w *ProcessWatch) SessionTold(number int, again bool) {
	if w == nil || w.Told == nil {
		return
	}
	if stop := w.Told(number, again); stop != nil {
		w.ending = stop
	}
}

// takeEnding is the stop SessionTold left for the runner to end the session
// with, once.
func (w *ProcessWatch) takeEnding() *ProcessStop {
	if w == nil {
		return nil
	}
	stop := w.ending
	w.ending = nil
	return stop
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
	lineage      func([]processEntry) map[int]bool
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
	if after, err := w.reading(reading.watched...); err == nil {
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
// pauses what appeared in between until nothing new does, and kills them all.
// It then looks again, because a process part way through starting another when
// it was paused still finishes starting it, and that one is listed only
// afterwards; once those it killed are gone, every process they started is
// listed. It returns what is still running at the end. The list is read again
// before every round of signals, and a number whose process started at another
// time than the one that was read is left alone.
func (w *runWatch) stopCommands(run string, first watchReading, commands []*runCommand) []LeftProcess {
	stopping := &stoppedCommands{run: run, first: first, targets: map[int]processEntry{}, keys: map[string]bool{}, groups: map[int]bool{}}
	for _, command := range commands {
		stopping.keys[command.key] = true
		stopping.orphans = stopping.orphans || command.orphans
		for _, member := range command.members {
			stopping.take(member)
		}
	}
	targets := stopping.targets
	refused := map[int]string{}
	var deadline time.Time
	for {
		paused := map[int]bool{}
		for range pauseRounds {
			now, err := w.reading(first.watched...)
			if err != nil {
				break
			}
			stopping.find(now)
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
		if len(targets) == 0 {
			break
		}
		if deadline.IsZero() {
			deadline = time.Now().Add(orDefault(w.goneWithin, goneWithin))
		}
		killed := map[int]bool{}
		for {
			// What was killed is always looked at once more, however late it is.
			last := !time.Now().Before(deadline)
			entries, err := w.reads().brief()
			if err == nil {
				now := newWatchReading(entries, nil, nil)
				for pid, target := range targets {
					if !now.stillRuns(target) {
						delete(targets, pid)
						continue
					}
					if killed[pid] {
						continue
					}
					killed[pid], last = true, false
					if err := w.sends(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
						refused[pid] = signalRefusal(err)
					}
				}
			}
			if len(targets) == 0 || last {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if !time.Now().Before(deadline) {
			break
		}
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

// stoppedCommands is the commands of a run being stopped: the processes still
// to be stopped, and what tells one of theirs in a later reading.
type stoppedCommands struct {
	run     string
	first   watchReading
	targets map[int]processEntry
	// keys names the commands, and the group each of their processes is in:
	// what a group is left with when its parents have ended is the command's
	// still. orphans says one of them was made of such processes.
	keys    map[string]bool
	groups  map[int]bool
	orphans bool
}

func (s *stoppedCommands) take(entry processEntry) {
	if entry.Gone {
		return
	}
	s.targets[entry.PID] = entry
	s.keys[groupKey(entry.Group)] = true
	// A group that holds a session, or the harness itself, is not the command's
	// alone.
	if s.first.groups[entry.Group] == nil && !s.first.harnessGroups[entry.Group] {
		s.groups[entry.Group] = true
	}
}

// find takes every process of the commands in a new reading.
func (s *stoppedCommands) find(now watchReading) {
	for _, command := range now.commands(s.run) {
		for _, member := range command.members {
			known, listed := s.first.tree.byPID[member.PID]
			appeared := !listed || known.Start != member.Start
			if s.keys[command.key] || command.orphans && (s.keys[groupKey(member.Group)] || s.orphans && appeared) {
				s.take(member)
			}
		}
	}
	// One that carries no sign, its parent ended, is known by the command's own
	// group: macOS withholds the environment of the shells a command is made of.
	for _, entry := range now.tree.order {
		if s.groups[entry.Group] && now.unsigned(entry) {
			s.take(entry)
		}
	}
	below := now.tree.below(s.targets)
	for _, entry := range now.tree.order {
		if place, placed := now.placed[entry.PID]; below[entry.PID] && (now.unsigned(entry) || placed && place.run == s.run) {
			s.take(entry)
		}
	}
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

// reading is a full reading for everything being watched now, and for all of
// still, which a stop gives as what was watched when it began. A session or
// check that has ended since is what its late children belong to.
func (w *runWatch) reading(still ...*watchedProcess) (watchReading, error) {
	entries, err := w.reads().list()
	if err != nil {
		return watchReading{}, err
	}
	w.mu.Lock()
	watched := append([]*watchedProcess(nil), still...)
	for _, process := range w.watched {
		if !slices.Contains(still, process) {
			watched = append(watched, process)
		}
	}
	w.mu.Unlock()
	lineage := w.lineage
	if lineage == nil {
		lineage = ownLineage
	}
	return newWatchReading(entries, watched, lineage(entries)), nil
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
	if !command.watched() {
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
	tree  *processTree
	total int
	// watched is the sessions and checks the reading was made for.
	watched []*watchedProcess
	// runs is every run with something watched, in the order it was started,
	// watches what is watched for each, and held how much each holds.
	runs    []string
	watches map[string][]*watchedProcess
	held    map[string]int
	// groups is what is watched, by the process group the harness made for it.
	groups map[int]*watchedProcess
	// placed is where each process that belongs to a run stands in it.
	placed map[int]processPlace
	// excluded is the harness's own process and those it descends from, and
	// harnessGroups the groups they are in.
	excluded      map[int]bool
	harnessGroups map[int]bool
}

// processPlace is where a process stands in its run: the session or check it
// belongs to, whether it is one of its session's own programs, its highest
// running ancestor in the run that is not one, and whether the parents of that
// ancestor have ended.
type processPlace struct {
	run    string
	of     *watchedProcess
	own    bool
	top    processEntry
	orphan bool
}

func newWatchReading(entries []processEntry, watched []*watchedProcess, excluded map[int]bool) watchReading {
	r := watchReading{
		tree: newProcessTree(entries), total: processCount(entries), watched: watched,
		watches: map[string][]*watchedProcess{}, held: map[string]int{},
		groups: map[int]*watchedProcess{}, excluded: excluded, harnessGroups: map[int]bool{},
	}
	for pid := range r.excluded {
		if entry, listed := r.tree.byPID[pid]; listed {
			r.harnessGroups[entry.Group] = true
		}
	}
	signs := runSigns{groups: map[int]string{}}
	for _, process := range watched {
		if len(r.watches[process.RunID]) == 0 {
			r.runs = append(r.runs, process.RunID)
		}
		r.watches[process.RunID] = append(r.watches[process.RunID], process)
		// The harness makes the group, and its number is its leader's. A leader
		// that started at another time is a process that was handed the number
		// after the whole group had ended.
		if leader, runs := r.tree.byPID[process.pid]; runs && leader.Start != process.start {
			continue
		}
		r.groups[process.pid], signs.groups[process.pid] = process, process.RunID
	}
	r.place(signs.runs(r.tree))
	for pid, place := range r.placed {
		if len(r.watches[place.run]) > 0 {
			r.held[place.run] += r.tree.byPID[pid].count()
		}
	}
	return r
}

// place works out where every process stands in its run, each from where its
// parent does. The harness's own process and those it descends from belong to no
// run.
func (r *watchReading) place(runs map[int]string) {
	r.placed = make(map[int]processPlace, len(runs))
	own := map[int]bool{}
	// nearest is, for each process, what is watched of each run whose group it
	// or the closest process above it is in. One that adds nothing shares its
	// parent's.
	nearest := make(map[int]map[string]*watchedProcess, len(r.tree.order))
	for _, entry := range r.tree.order {
		parent, listed := r.tree.parent(entry)
		var above map[string]*watchedProcess
		if listed {
			above = nearest[parent.PID]
		}
		leads := r.groups[entry.Group]
		if leads != nil && above[leads.RunID] != leads {
			with := map[string]*watchedProcess{leads.RunID: leads}
			for run, process := range above {
				if run != leads.RunID {
					with[run] = process
				}
			}
			above = with
		}
		nearest[entry.PID] = above
		// One of a session's own programs is the process the harness started, or
		// one below it in the same group, in an unbroken line, whose program the
		// adapter names as its own.
		own[entry.PID] = leads != nil && !leads.Check && (entry.PID == leads.pid ||
			namesProgram(leads.OwnPrograms, entry.Command) && listed &&
				(parent.PID == leads.pid || parent.Group == entry.Group && own[parent.PID]))

		run, signed := runs[entry.PID]
		if !signed || r.excluded[entry.PID] {
			continue
		}
		place := processPlace{run: run, of: above[run], own: own[entry.PID], top: entry, orphan: true}
		if place.of == nil {
			place.of = r.sessionOf(run)
		}
		if over, placed := r.placed[parent.PID]; listed && !parent.Gone && placed && over.run == run {
			if over.own {
				place.orphan = false
			} else {
				place.top, place.orphan = over.top, over.orphan
			}
		}
		r.placed[entry.PID] = place
	}
}

// unsigned reports a process that no sign says is any run's, and that is not
// the harness's own or one it descends from.
func (r watchReading) unsigned(entry processEntry) bool {
	_, placed := r.placed[entry.PID]
	return !placed && !r.excluded[entry.PID] && entry.PID > 1
}

// sessionOf is what a process of the run belongs to where neither its group nor
// those above it say: the run's session, or its check where it has no session
// going, and nil where nothing of the run is watched.
func (r *watchReading) sessionOf(run string) *watchedProcess {
	for _, process := range r.watches[run] {
		if !process.Check {
			return process
		}
	}
	if len(r.watches[run]) == 0 {
		return nil
	}
	return r.watches[run][0]
}

// limit is the run's own limit on this machine.
func (r watchReading) limit(run string, machine int) int {
	return RunProcessLimit(r.watches[run][0].Limit, machine)
}

// stillRuns reports a process still running under the number and start time it
// was read with.
func (r watchReading) stillRuns(entry processEntry) bool {
	now, listed := r.tree.byPID[entry.PID]
	return listed && !now.Gone && now.Start == entry.Start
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
	for pid, place := range r.placed {
		if place.run != run || !place.of.Check && place.own {
			continue
		}
		entry, of := r.tree.byPID[pid], place.of
		top, orphan := entry, false
		key := fmt.Sprintf("check %d", of.pid)
		if !of.Check {
			top, orphan = place.top, place.orphan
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
