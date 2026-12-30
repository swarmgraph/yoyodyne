package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// keptStandingFor is how long the epic events reuse one status picture before
// building it again, whatever else has happened. The decision record
// reading-epic-events-between-changes says why five minutes.
const keptStandingFor = 5 * time.Minute

// keptStanding is the status picture (readmodel.ReadStanding) a scheduler keeps
// in its memory for the epic events and the check of the whole epic, so an idle
// pull does not read every run record again (decision record
// reading-epic-events-between-changes). It lives as long as the scheduler
// process, across pulls, and nowhere else: a restart starts with none.
//
// The epic events reuse it until the first pull after any of: keptStandingFor
// passing since it was built; the unhandled reports changing, which is a report
// filed or handled; a pass or a developer run this scheduler started ending
// (ended); or the record of the epics the operator named changing. The check of
// the whole epic reuses it only where it was built at the same pull, so one pull
// never builds it twice and the check otherwise reads it fresh.
//
// A nil *keptStanding keeps nothing: every read builds the picture, which is how
// a command that is not the scheduler, and every test that does not ask, reads it.
type keptStanding struct {
	// read builds the picture, and is readmodel.ReadStanding where nil. A test
	// counts it.
	read func(ctx context.Context, sources readmodel.Sources) readmodel.Standing
	// now is time.Now where nil.
	now func() time.Time
	// readings is what building the picture keeps between builds: what each open
	// epic with a spending limit has cost, so a build decodes only the lines
	// added to the cost log since the last one. The picture carries no other
	// epic's cost, which neither the epic events nor the check of the whole epic
	// reads (readmodel.KeptReadings.OverEpicLimits).
	readings readmodel.KeptReadings
	// log is where what readings holds is said, at most once an hour, and may
	// be nil (readmodel.KeptReadings.SayHolding).
	log io.Writer

	// pulls counts the pulls opened, and ends the runs and passes this scheduler
	// started that have ended. Both are written from the scheduler's goroutine
	// and read from whatever goroutine reads the picture.
	pulls atomic.Uint64
	ends  atomic.Uint64

	mu sync.Mutex
	// built is whether standing holds a picture, and the rest say what it was
	// built under.
	built      bool
	standing   readmodel.Standing
	builtAt    time.Time
	builtPull  uint64
	builtEnds  uint64
	builtKey   string
	configPath string

	// factories is the session's checks of items held behind an item in
	// another factory, built once and kept for every pull it opens.
	factoriesOnce sync.Once
	factories     *orchestrator.OtherFactoryChecks
}

func newKeptStanding(log io.Writer) *keptStanding { return &keptStanding{log: log} }

// otherFactoryChecks is the session's checks of items held behind an item in
// another factory. A pull opened with no kept picture gets checks of its own,
// which have answered nothing yet, so an item with the marker stays held.
func (k *keptStanding) otherFactoryChecks() *orchestrator.OtherFactoryChecks {
	if k == nil {
		return newOtherFactoryChecks()
	}
	k.factoriesOnce.Do(func() { k.factories = newOtherFactoryChecks() })
	return k.factories
}

// newOtherFactoryChecks asks another factory through the director's one way of
// reaching a factory, with the binary its launch agent names.
func newOtherFactoryChecks() *orchestrator.OtherFactoryChecks {
	return orchestrator.NewOtherFactoryChecks(func(ctx context.Context, factory, item string) director.Live {
		reader, err := newDirectorReader()
		if err != nil {
			return director.Live{Why: factory + " cannot be asked whether " + item + " is live: " + err.Error()}
		}
		return reader.AskLive(ctx, factory, item)
	}, nil, 0)
}

// pulled marks a new pull, which is what "built at this pull" is counted by.
func (k *keptStanding) pulled() {
	if k != nil {
		k.pulls.Add(1)
	}
}

// ended marks a pass or a developer run this scheduler started as ended, so the
// epic events build the picture again at the next pull.
func (k *keptStanding) ended() {
	if k != nil {
		k.ends.Add(1)
	}
}

// forEvents is the picture the epic events read. key says what the reports and
// the named epics were when it is asked (standingKey); a picture built under
// another key, another configuration, before a run or pass ended, or longer ago
// than keptStandingFor is built again.
func (k *keptStanding) forEvents(ctx context.Context, configPath, key string) readmodel.Standing {
	if k == nil {
		return readmodel.ReadStanding(ctx, standingSources(configPath))
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.clock()
	if k.built && k.configPath == configPath && k.builtKey == key && k.builtEnds == k.ends.Load() &&
		now.Sub(k.builtAt) < keptStandingFor && !now.Before(k.builtAt) {
		return k.standing
	}
	return k.build(ctx, configPath, key, now)
}

// forCheck is the picture the check of the whole epic reads: the one built at
// this pull where there is one, and a fresh one otherwise, which the epic events
// may then reuse under key.
func (k *keptStanding) forCheck(ctx context.Context, configPath, key string) readmodel.Standing {
	if k == nil {
		return readmodel.ReadStanding(ctx, standingSources(configPath))
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.built && k.configPath == configPath && k.builtPull == k.pulls.Load() {
		return k.standing
	}
	return k.build(ctx, configPath, key, k.clock())
}

func (k *keptStanding) build(ctx context.Context, configPath, key string, now time.Time) readmodel.Standing {
	// What is counted is read before the picture, so a run or pass that ends while
	// it is built builds it again at the next pull rather than being missed.
	pull, ends := k.pulls.Load(), k.ends.Load()
	read := k.read
	if read == nil {
		read = readmodel.ReadStanding
	}
	standing := read(ctx, k.readings.OverEpicLimits(standingSources(configPath)))
	if whole, stamps := k.readings.RunRecordsHeld(); whole+stamps > 0 {
		k.readings.SayHolding(k.log, now)
	}
	// A picture the context cut short is not kept.
	if ctx.Err() != nil {
		k.built = false
		return standing
	}
	k.built, k.standing, k.builtAt, k.builtPull, k.builtEnds, k.builtKey, k.configPath = true, standing, now, pull, ends, key, configPath
	return standing
}

func (k *keptStanding) clock() time.Time {
	if k.now != nil {
		return k.now()
	}
	return time.Now()
}

// standingKey is what the kept picture is compared on besides time and the runs
// and passes that ended: the record of the named epics, and which reports have
// been filed and handled. Each is already read at every pull, and comparing them
// costs nothing next to building the picture.
func standingKey(record epicscope.Record, reports []report.Report, handlings []report.Handling) string {
	sum := sha256.New()
	// The record's own encoding: an epic named or ended, a member added or taken
	// out, a budget or an answer about a held document all change it.
	if encoded, err := json.Marshal(struct {
		Record    epicscope.Record
		Documents []epicscope.DocumentAnswer
	}{record, record.Documents}); err == nil {
		sum.Write(encoded)
	} else {
		// Something that cannot be encoded is never the same as anything.
		sum.Write([]byte(time.Now().String()))
	}
	sum.Write([]byte{0})
	for _, filed := range reports {
		sum.Write([]byte(filed.ID))
		sum.Write([]byte{0})
	}
	sum.Write([]byte{1})
	for _, handling := range handlings {
		sum.Write([]byte(handling.ReportID))
		sum.Write([]byte(handling.RecordedAt.UTC().Format(time.RFC3339Nano)))
		sum.Write([]byte{0})
	}
	return hex.EncodeToString(sum.Sum(nil))
}
