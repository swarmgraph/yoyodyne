package orchestrator

// Offering the documents a conversation holds back, without waiting for its
// writer's next message (docs/designs/confirming-waiting-documents.md).
//
// A document a role writes is confirmed in the message that wrote it. One that
// something holds back — an earlier revision or another copy still publishing,
// a hold until a work item closes, a full set of waiting places, or a hold
// after returned runs that has since been released — is looked at again only
// by the conversation's document step, which runs at the start of its writer's
// next message. So each pull offers those writes: it takes the conversation's
// existing hold, without waiting for it, opens the conversation with no call to
// the provider, runs the same document step a message starts with, saves the
// conversation, and puts the hold down. A write the step confirms starts its
// run, or joins the documents waiting for a free landing, exactly as it would
// at a message. Nothing new is recorded: the write on the conversation's record
// is the record.
//
// Each conversation is offered at most once every documentOfferInterval, timed
// in this session's memory alone, so a restart offers each at its first pull.

import (
	"context"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// documentOfferInterval is the least time between two offers of one
// conversation's waiting writes, which bounds what an offer costs: a write held
// until a work item closes costs one read of that item per offer.
const documentOfferInterval = 5 * time.Minute

// ScheduleOffers is the conversations whose writes a pull offers, and the way it
// offers one. It is optional, and a pull wired without it offers nothing: a
// held-back write is then looked at again only at its writer's next message.
type ScheduleOffers interface {
	// Waiting names the conversations whose saved record holds a write that is
	// neither decided nor confirmed, read without taking any conversation's
	// hold.
	Waiting() ([]runstate.ConversationIdentity, error)
	// Offer takes the named conversation's hold without waiting for it, runs its
	// document step with no call to the provider, saves it, and puts the hold
	// down. It reports false, with no error, where a turn holds the
	// conversation: that turn's own message runs the same step.
	Offer(ctx context.Context, conversation runstate.ConversationIdentity) (bool, error)
}

// documentOffers is the offers a session has in flight, each in a goroutine of
// its own because a write the step confirms is published by its reviewed run
// before the step returns. They are collected at the top of every pull and
// waited out when the session ends, like the intake query runs. A document
// landing run an offer starts is counted among the session's pass
// publications, so a restart onto a new build waits for it rather than
// stopping it, and past the drain bound no offer starts a new one
// (passPublications).
type documentOffers struct {
	inFlight map[runstate.ConversationIdentity]bool
	// offered is when each conversation was last offered by this session, kept
	// in memory only.
	offered map[runstate.ConversationIdentity]time.Time
	done    chan documentOfferDone
	ctx     context.Context
	cancel  context.CancelFunc
}

type documentOfferDone struct {
	conversation runstate.ConversationIdentity
	offered      bool
	err          error
}

func newDocumentOffers(ctx context.Context, publications *passPublications) *documentOffers {
	offerCtx, cancel := context.WithCancel(withPassPublications(ctx, publications))
	return &documentOffers{
		inFlight: map[runstate.ConversationIdentity]bool{},
		offered:  map[runstate.ConversationIdentity]time.Time{},
		done:     make(chan documentOfferDone, 16),
		ctx:      offerCtx,
		cancel:   cancel,
	}
}

// idle reports whether no offer is in flight.
func (o *documentOffers) idle() bool {
	return o == nil || len(o.inFlight) == 0
}

// startDocumentOffers offers the waiting writes of every conversation that
// holds one, has no offer in flight, and was not offered in the last
// documentOfferInterval.
func (s Scheduler) startDocumentOffers(schedule *Schedule, offers ScheduleOffers, running *documentOffers) {
	waiting, err := offers.Waiting()
	if err != nil {
		schedule.DocumentOfferProblem = fmt.Sprintf("the conversations' saved records could not be read, so no held-back document was offered: %v", err)
		return
	}
	now := s.now()
	for _, conversation := range waiting {
		if running.inFlight[conversation] {
			continue
		}
		if last, seen := running.offered[conversation]; seen && now.Sub(last) < documentOfferInterval {
			continue
		}
		running.inFlight[conversation] = true
		running.offered[conversation] = now
		go func(conversation runstate.ConversationIdentity) {
			offered, err := offers.Offer(running.ctx, conversation)
			running.done <- documentOfferDone{conversation: conversation, offered: offered, err: err}
		}(conversation)
	}
}

// collectDocumentOffers takes every offer that has ended, and with block waits
// for every one still in flight.
func collectDocumentOffers(schedule *Schedule, running *documentOffers, block bool) {
	for len(running.inFlight) > 0 {
		var done documentOfferDone
		if block {
			done = <-running.done
		} else {
			select {
			case done = <-running.done:
			default:
				return
			}
		}
		delete(running.inFlight, done.conversation)
		if !done.offered && done.err == nil {
			// A turn held it, and that turn's message runs the same step. Nothing
			// was opened, so the spacing is not spent: the conversation is offered
			// again at the next pull.
			delete(running.offered, done.conversation)
			continue
		}
		schedule.DocumentOfferProblem = ""
		if done.err != nil {
			schedule.DocumentOfferProblem = fmt.Sprintf("the documents held back in conversation %s were not offered: %v", done.conversation, done.err)
			continue
		}
		schedule.DocumentOffers++
	}
}
