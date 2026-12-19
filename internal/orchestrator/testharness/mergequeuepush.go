package testharness

import (
	"context"
	"sync"
	"testing"
)

// PushingLander is the fixture's lander with the candidate push replaced by
// what a test says, once per call; nil pushes for real.
type PushingLander struct {
	*StoppingLander
	Mu     sync.Mutex
	Pushes int
	Push   func(ctx context.Context, branch, candidate, expected string) error
}

func (l *PushingLander) PublishQueueCandidate(ctx context.Context, branch, candidate, expected string) error {
	l.Mu.Lock()
	push := l.Push
	if expected != candidate {
		l.Pushes++
	}
	l.Mu.Unlock()
	if push != nil {
		return push(ctx, branch, candidate, expected)
	}
	return l.StoppingLander.PublishQueueCandidate(ctx, branch, candidate, expected)
}

func (l *PushingLander) Set(push func(ctx context.Context, branch, candidate, expected string) error) {
	l.Mu.Lock()
	defer l.Mu.Unlock()
	l.Push = push
}

func (l *PushingLander) Count() int {
	l.Mu.Lock()
	defer l.Mu.Unlock()
	return l.Pushes
}

func PushingFixture(t *testing.T) (*PromotionFixture, *PushingLander) {
	t.Helper()
	f := NewPromotionFixture(t, LandProtected)
	lander := &PushingLander{StoppingLander: f.Lander}
	f.Promoter.Lander = lander
	return f, lander
}
