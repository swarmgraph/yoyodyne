package beads

import (
	"context"
	"strings"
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
// person's reading first goes ahead of it, and then keeps its place, so pages
// still refresh while a conversation is busy.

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

// ForPersonsTurn is ctx saying the tracker readings made under it are ones a
// person's message to a role waits for. It stands whatever the client or an
// outer context says of pages.
func ForPersonsTurn(ctx context.Context) context.Context {
	return context.WithValue(ctx, turnKindKey{}, turnPerson)
}

// ForPageRefresh is ctx saying the tracker readings made under it only refresh
// a page or a status picture. A context that is already a person's turn stays
// one.
func ForPageRefresh(ctx context.Context) context.Context {
	if ctx.Value(turnKindKey{}) == turnPerson {
		return ctx
	}
	return context.WithValue(ctx, turnKindKey{}, turnPage)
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

func (c Client) pagePassedFor() time.Duration {
	if c.passedFor > 0 {
		return c.passedFor
	}
	return pageReadingPassedFor
}
