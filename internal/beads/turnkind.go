package beads

import (
	"context"
	"strings"
	"sync"
	"time"
)

// What a tracker call is for, where that changes its place in the line
// (turns.go).
//
// A person who sent a message waits for every reading its turn makes, while a
// reading that only refreshes a page or a status picture is made again a moment
// later whatever becomes of it. So a reading for a person's turn goes ahead of
// the page readings waiting in the line, and of nothing else: a write, and
// every call that says nothing of what it is for, keeps its place. A page
// reading is passed over for at most pageReadingPassedFor, counted from when a
// person's reading first goes ahead of it, and then keeps its place. The
// readings of one picture, made under one ForPageRefresh, share that time, so a
// picture that reads the tracker several times is not held back afresh by each
// and still finishes while a conversation is busy. Once it is used up, the rest
// of the picture's readings keep their place from when they join the line. The
// next picture, made under a ForPageRefresh of its own, starts afresh.

// turnKind is what a call is for. A greater kind is answered no later than a
// smaller one, so a call may be answered from another's reading of the same
// listing only where that reading's kind is no smaller than its own.
type turnKind int

const (
	turnPage     turnKind = -1
	turnOrdinary turnKind = 0
	turnPerson   turnKind = 1
)

// pageReadingPassedFor is how long a page's reading may be passed over.
const pageReadingPassedFor = 30 * time.Second

const (
	turnPageMark   = "-page"
	turnPersonMark = "-person"
)

// mark is what a ticket's name says of its kind; an ordinary call's says
// nothing, as every ticket from before there were kinds says nothing.
func (k turnKind) mark() string {
	switch k {
	case turnPage:
		return turnPageMark
	case turnPerson:
		return turnPersonMark
	}
	return ""
}

// kindOfTurn is the kind the ticket named name says it is.
func kindOfTurn(name string) turnKind {
	switch name = strings.TrimSuffix(name, turnSuffix); {
	case strings.HasSuffix(name, turnPageMark):
		return turnPage
	case strings.HasSuffix(name, turnPersonMark):
		return turnPerson
	}
	return turnOrdinary
}

type turnKindKey struct{}

type passedOverKey struct{}

// passedOver is how long the page readings sharing it have been passed over.
// Time two of them are passed over at once counts once.
type passedOver struct {
	mu      sync.Mutex
	spent   time.Duration
	waiting int
	since   time.Time
}

func (p *passedOver) begin() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.waiting == 0 {
		p.since = time.Now()
	}
	p.waiting++
}

func (p *passedOver) end() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.waiting--; p.waiting == 0 {
		p.spent += time.Since(p.since)
	}
}

func (p *passedOver) total() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.waiting > 0 {
		return p.spent + time.Since(p.since)
	}
	return p.spent
}

// usedUp reports that the readings sharing it may be passed over no more.
func (p *passedOver) usedUp() bool { return p.total() >= pageReadingPassedFor }

// passedOverOf is what the reading made under ctx counts its time passed over
// in: its picture's, or one of its own.
func passedOverOf(ctx context.Context) *passedOver {
	if shared, ok := ctx.Value(passedOverKey{}).(*passedOver); ok {
		return shared
	}
	return &passedOver{}
}

// ForPersonsTurn is ctx saying the tracker readings made under it are ones a
// person's message to a role waits for. It stands whatever the client or an
// outer context says of pages.
func ForPersonsTurn(ctx context.Context) context.Context {
	return context.WithValue(ctx, turnKindKey{}, turnPerson)
}

// ForPageRefresh is ctx saying the tracker readings made under it only refresh
// a page or a status picture, and are one picture's. A context that already says
// what its readings are for stays as it is.
func ForPageRefresh(ctx context.Context) context.Context {
	if ctx.Value(turnKindKey{}) != nil {
		return ctx
	}
	ctx = context.WithValue(ctx, passedOverKey{}, &passedOver{})
	return context.WithValue(ctx, turnKindKey{}, turnPage)
}

// OnePicture is ctx for the readings that together make one picture: where this
// client's readings only refresh pages (RefreshesPages), they share one
// picture's time to be passed over rather than each having its own.
func (c Client) OnePicture(ctx context.Context) context.Context {
	if !c.RefreshesPages {
		return ctx
	}
	return ForPageRefresh(ctx)
}

// kindOf is the kind of the call made under ctx with verb. Only a reading is
// ever anything but ordinary.
func (c Client) kindOf(ctx context.Context, verb string) turnKind {
	if !readsOnly(verb) {
		return turnOrdinary
	}
	if kind, said := ctx.Value(turnKindKey{}).(turnKind); said {
		return kind
	}
	if c.RefreshesPages {
		return turnPage
	}
	return turnOrdinary
}
