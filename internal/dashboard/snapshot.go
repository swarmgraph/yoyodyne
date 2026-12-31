package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// The readings the pages poll — the standing, the throughput, the spend, and
// the delivery measures — are built in the background, once per interval, and every request is
// served the latest one with the moment it was taken. Until yoyodyne-ifd.432.16
// each request built its reading from scratch: the whole tracker listing and
// every run record for every poll of every tab, which at a load average of 117
// took 6.4 seconds a standing and, under heavier load, past the tracker's own
// thirty-second timeout, so the page hung or errored exactly when the harness
// was busiest. Now two tabs cost one build, a slow build costs a request
// nothing, and a build that fails leaves the last reading served with the
// failure named beside its age rather than a refusal.
//
// Every build has a deadline as well. A build that never returns records
// nothing by itself, so without one the page goes on serving the last reading
// for as long as the build runs, with only its age to say so. A build past its
// deadline is recorded as a failure naming the step it was
// on, the page says its reading failed, and the build's own end is still waited
// for before the next one starts, so a slow build never has a second one
// running beside it. What that build returns is set aside rather than served:
// it was told to stop, so it is not a whole reading.

const (
	// standingInterval is how long after one standing build ends the next
	// starts. It is the page's own ten-second clock, so a tab polling at its
	// ordinary rate is handed a reading at most one interval and one build old.
	standingInterval = 10 * time.Second
	// minuteInterval is the throughput's, the spend's, and the delivery
	// measures', which the pages ask for once a minute: the spend prices every
	// event log a month holds, and the delivery measures read every merged
	// change's.
	minuteInterval = time.Minute
	// accomplishmentInterval is what the spend accomplished, which reads the
	// whole spend log and every conversation's tracker actions and changes on
	// the scale of a pass rather than a poll.
	accomplishmentInterval = 15 * time.Minute
	// firstWait is how long a request waits for a reading no build has
	// finished yet, which is every request in the first build after the
	// dashboard starts. Past it the request is refused saying how long the
	// first build has been under way, and the page asks again, rather than
	// holding the request for however long the build takes.
	firstWait = 4 * time.Second
	// idleAfter is how long a reading goes on being built with nobody asking
	// for it. A dashboard nobody has open builds nothing past it, and the next
	// request is served the last reading with its age and starts the building
	// again. It is longer than the page's slowest backed-off poll, so an open
	// tab never lets the building lapse.
	idleAfter = 5 * time.Minute
	// readingDeadline is how long a build of a reading polled every minute may
	// take before it is recorded as failed. The standing's own deadline is the
	// read model's (readmodel.StandingDeadline).
	readingDeadline = 5 * time.Minute
	// accomplishmentDeadline is what the spend accomplished, which reads the
	// most and is taken least often.
	accomplishmentDeadline = 10 * time.Minute
)

// SnapshotAge is what every reading served from a snapshot carries beside it,
// under "snapshot": when it was taken, how old it was when served, how often it
// is taken, how long the latest build took, whether it is older than the
// builder's own schedule leaves it, and — where the latest build since failed —
// what the failure said and when. The page shows the age from it and says so
// plainly when the reading is stale.
type SnapshotAge struct {
	TakenAt         time.Time `json:"taken_at"`
	AgeSeconds      int64     `json:"age_seconds"`
	IntervalSeconds int64     `json:"interval_seconds"`
	// BuildSeconds is how long the latest build took, whether it succeeded or
	// failed. A reading that takes longer to build than its interval is never
	// younger than its build, however promptly it is rebuilt.
	BuildSeconds int64 `json:"build_seconds"`
	// Stale is the reading being older than two rounds of its builder's own
	// schedule — two intervals and two of the latest build's durations: a build
	// is stuck or failing, and what is shown is not what the harness is doing
	// now. A build that is only slow is not stale, because each reading is as
	// new as one build of it can be; its age says how old that is.
	Stale bool `json:"stale"`
	// Failure is what the latest build said when it failed, after this reading
	// was taken. It is empty when the latest build succeeded.
	Failure  string     `json:"failure,omitempty"`
	FailedAt *time.Time `json:"failed_at,omitempty"`
}

// health is the age as a summary made from the reading says it.
func (a SnapshotAge) health(what string) readmodel.SectionHealth {
	health := readmodel.SectionHealth{What: what, TakenAt: a.TakenAt, Failure: a.Failure}
	if a.FailedAt != nil {
		health.FailedAt = *a.FailedAt
	}
	return health
}

// snapshot is one reading kept for every request. Its builder runs on its own
// goroutine, started by the first request that asks and stopping itself once
// nobody has asked for idleAfter, or when the server stops — so the load it
// carries is bounded by itself rather than by a cleanup somebody has to reach.
type snapshot struct {
	build    func(context.Context) (any, error)
	interval time.Duration
	// deadline is how long one build may take before it is recorded as failed.
	deadline time.Duration
	idle     time.Duration
	now      func() time.Time
	// sleep waits the interval between builds, and says false where the
	// context ended first. It is a field so a test can hold the builder
	// between builds rather than waiting ten real seconds.
	sleep func(context.Context, time.Duration) bool
	// after starts the wait for a build's deadline, and returns what says it
	// has passed and what stops the wait. It is a field so a test can say when
	// a deadline passes rather than racing a real timer.
	after func(time.Duration) (<-chan time.Time, func() bool)
	// firstWait bounds a request's wait for the first build; see firstWait.
	firstWait time.Duration

	mu sync.Mutex
	// life is what a build runs under: the server's lifetime once Serve has
	// started, and until then a context nothing cancels, which the idle bound
	// still stops.
	life context.Context
	// encoded is the latest reading, encoded once when it was built rather than
	// once per request, and value the same reading as it was built, for the
	// owner summary, which is made from three readings rather than built on its
	// own; have is whether there is one at all.
	encoded  []byte
	value    any
	have     bool
	takenAt  time.Time
	failure  string
	failedAt time.Time
	// took is how long the latest build to end took, and buildingSince when
	// the build under way started, zero where none is.
	took          time.Duration
	buildingSince time.Time
	// attempted is closed once the first build has ended, either way. A
	// request before then waits for it, because there is nothing yet to serve.
	attempted chan struct{}
	running   bool
	askedAt   time.Time
	// loops counts the builders running, so a stopping server can wait for the
	// one it cancelled to end rather than leave it writing after the stop.
	loops sync.WaitGroup
}

func newSnapshot(interval, deadline time.Duration, build func(context.Context) (any, error)) *snapshot {
	return &snapshot{
		build:     build,
		interval:  interval,
		deadline:  deadline,
		idle:      idleAfter,
		now:       time.Now,
		sleep:     sleep,
		after:     after,
		firstWait: firstWait,
		life:      context.Background(),
		attempted: make(chan struct{}),
	}
}

// live sets the lifetime every later build runs under.
func (s *snapshot) live(ctx context.Context) {
	s.mu.Lock()
	s.life = ctx
	s.mu.Unlock()
}

// get is one request's reading: the latest one, encoded, with its age as of
// now. It never builds: it starts the builder where none is running, and waits
// only where no build has ever ended — for firstWait at most, and within the
// request's own context. Where the only builds there have been failed, the
// latest failure is the answer, as an error.
func (s *snapshot) get(ctx context.Context) ([]byte, SnapshotAge, error) {
	s.mu.Lock()
	s.askedAt = s.now()
	s.wake()
	attempted := s.attempted
	s.mu.Unlock()

	bound := time.NewTimer(s.firstWait)
	defer bound.Stop()
	select {
	case <-attempted:
	case <-bound.C:
		return nil, SnapshotAge{}, s.notYet()
	case <-ctx.Done():
		return nil, SnapshotAge{}, errors.New("the dashboard's first reading was still being taken when the request ended; the page asks again")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.have {
		return nil, SnapshotAge{}, errors.New(s.failure)
	}
	return s.encoded, s.age(), nil
}

// latest is the latest reading as it was built, waiting for a first build as
// get does, and refused as get refuses.
func (s *snapshot) latest(ctx context.Context) (any, error) {
	value, _, err := s.latestWithAge(ctx)
	return value, err
}

// latestWithAge is latest with the reading's age, for an answer that says when
// it is from a reading the latest build failed to replace.
func (s *snapshot) latestWithAge(ctx context.Context) (any, SnapshotAge, error) {
	if _, _, err := s.get(ctx); err != nil {
		return nil, SnapshotAge{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value, s.age(), nil
}

// age is the latest reading's age as of now. The caller holds mu.
func (s *snapshot) age() SnapshotAge {
	age := s.now().Sub(s.takenAt)
	if age < 0 {
		age = 0
	}
	// A build that ran past its deadline is not one the schedule allows for, so
	// it does not stretch how old a reading may be before it is stale.
	took := s.took
	if s.deadline > 0 && took > s.deadline {
		took = s.deadline
	}
	served := SnapshotAge{
		TakenAt:         s.takenAt.UTC(),
		AgeSeconds:      int64(age / time.Second),
		IntervalSeconds: int64(s.interval / time.Second),
		BuildSeconds:    int64(s.took / time.Second),
		Stale:           age > 2*(s.interval+took),
	}
	if s.failure != "" {
		failedAt := s.failedAt.UTC()
		served.Failure = s.failure
		served.FailedAt = &failedAt
	}
	return served
}

// start begins building now, ahead of any request, so the first request after
// the dashboard starts finds the first build already under way. Nobody asking
// still stops it after the idle bound.
func (s *snapshot) start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.askedAt = s.now()
	s.wake()
}

// wake starts the builder where none is running. The caller holds mu.
func (s *snapshot) wake() {
	if !s.running {
		s.running = true
		s.loops.Add(1)
		life := s.life // read under mu, because live may set it at any time
		go func() {
			defer s.loops.Done()
			s.loop(life)
		}()
	}
}

// settled waits for every builder to end, until the deadline. It is what a
// server calls once it has cancelled their lifetime, and it says whether they
// all ended in time.
func (s *snapshot) settled(deadline <-chan struct{}) bool {
	ended := make(chan struct{})
	go func() {
		s.loops.Wait()
		close(ended)
	}()
	select {
	case <-ended:
		return true
	case <-deadline:
		return false
	}
}

// notYet is the refusal of a request that waited firstWait for a first build
// still under way: how long it has been under way, so a slow first build reads
// as one rather than as a dashboard that is not answering.
func (s *snapshot) notYet() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buildingSince.IsZero() {
		return firstReadingUnderWay("the dashboard has not yet started its first reading; the page asks again")
	}
	under := s.now().Sub(s.buildingSince).Round(time.Second)
	return firstReadingUnderWay(fmt.Sprintf("the dashboard's first reading since it started has been under way for %s and is not finished yet; the page asks again", under))
}

// firstReadingUnderWay is the refusal of a reading whose first build has not
// ended yet. It is not a failure: nothing has gone wrong and the answer is
// simply not there yet, so the refusal says so in a field of its own
// (refuseReading), and a page shows it as a reading in progress and asks again
// by itself rather than as an error. errors.As finds it.
type firstReadingUnderWay string

func (reason firstReadingUnderWay) Error() string { return string(reason) }

// loop builds, waits an interval from the end of the build, and builds again,
// until nobody has asked for idle or its context ends. Waiting from the end
// rather than the start is what keeps a build slower than its interval from
// running back to back and becoming the load it was taken to relieve.
func (s *snapshot) loop(ctx context.Context) {
	for {
		s.take(ctx)
		if !s.sleep(ctx, s.interval) {
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
			return
		}
		s.mu.Lock()
		if s.now().Sub(s.askedAt) > s.idle {
			s.running = false
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
	}
}

// after is the real wait for a build's deadline.
func after(deadline time.Duration) (<-chan time.Time, func() bool) {
	timer := time.NewTimer(deadline)
	return timer.C, timer.Stop
}

// sleep is the real wait between builds.
func sleep(ctx context.Context, interval time.Duration) bool {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// take is one build, recorded. A success replaces the reading and clears any
// failure; a failure keeps the reading and records what it said. A build past
// its deadline is recorded as failed at the deadline, naming the step it was
// on, and its context is cancelled; take still waits for it to end, so the next
// build never starts beside it, and sets aside what it ends with.
func (s *snapshot) take(ctx context.Context) {
	started := s.now()
	s.mu.Lock()
	s.buildingSince = started
	s.mu.Unlock()
	buildCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	buildCtx, steps := readmodel.WithBuildSteps(buildCtx)
	type built struct {
		reading any
		err     error
	}
	ended := make(chan built, 1)
	go func() {
		reading, err := s.build(buildCtx)
		ended <- built{reading, err}
	}()
	var outcome built
	if s.deadline > 0 {
		passed, stopWait := s.after(s.deadline)
		select {
		case outcome = <-ended:
			stopWait()
		case <-passed:
			// The build is told to stop before anybody waiting is told it
			// failed, so whatever they do next finds its context ended.
			step := steps.Current()
			cancel()
			s.overdue(step)
			// What a build told to stop returns is not a reading: it is
			// whatever it had when it noticed, with the parts it did not reach
			// said as unreadable, or the stop itself as its error. So it is
			// waited for and set aside, the deadline's failure stands, and the
			// next build on schedule takes the next reading.
			<-ended
			s.mu.Lock()
			defer s.mu.Unlock()
			s.took = max(s.now().Sub(started), 0)
			s.buildingSince = time.Time{}
			return
		}
	} else {
		outcome = <-ended
	}
	reading, err := outcome.reading, outcome.err
	var encoded []byte
	if err == nil {
		encoded, err = encode(reading)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.took = s.now().Sub(started)
	if s.took < 0 {
		s.took = 0
	}
	s.buildingSince = time.Time{}
	if err != nil {
		s.failure = err.Error()
		s.failedAt = s.now()
	} else {
		s.encoded = encoded
		s.value = reading
		s.have = true
		s.takenAt = started
		s.failure = ""
		s.failedAt = time.Time{}
	}
	select {
	case <-s.attempted:
	default:
		close(s.attempted)
	}
}

// overdue records the build under way as failed for running past its deadline,
// keeping the reading it would have replaced, and lets a request waiting for a
// first reading stop waiting.
func (s *snapshot) overdue(step string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	where := "it did not say which step it was on"
	if step != "" {
		where = "it was " + step
	}
	s.failure = fmt.Sprintf("it had not finished after %s, the longest one reading is given, and %s", durationSaid(s.deadline), where)
	s.failedAt = s.now()
	select {
	case <-s.attempted:
	default:
		close(s.attempted)
	}
}

// durationSaid is a deadline in words: "2 minutes", "90 seconds".
func durationSaid(d time.Duration) string {
	switch {
	case d%time.Minute == 0 && d >= time.Minute:
		if d == time.Minute {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", int(d/time.Minute))
	case d >= time.Second:
		return fmt.Sprintf("%d seconds", int(d/time.Second))
	default:
		return fmt.Sprintf("%d milliseconds", int(d/time.Millisecond))
	}
}

// encode is a reading as the JSON object it is served as, with tags escaped as
// every answer's are.
func encode(reading any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(true)
	if err := encoder.Encode(reading); err != nil {
		return nil, err
	}
	encoded := bytes.TrimSpace(buffer.Bytes())
	if len(encoded) < 2 || encoded[0] != '{' {
		return nil, errors.New("the reading did not encode as a JSON object")
	}
	return encoded, nil
}

// withAge is the encoded reading with its age added as a "snapshot" member,
// first, so the reading's own fields are exactly what they were and a tool
// that read them before reads them unchanged.
func withAge(encoded []byte, age SnapshotAge) ([]byte, error) {
	meta, err := json.Marshal(age)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Grow(len(encoded) + len(meta) + 16)
	out.WriteString(`{"snapshot":`)
	out.Write(meta)
	rest := bytes.TrimSpace(encoded[1:])
	if len(rest) > 0 && rest[0] != '}' {
		out.WriteByte(',')
	}
	out.Write(rest)
	out.WriteByte('\n')
	return out.Bytes(), nil
}
