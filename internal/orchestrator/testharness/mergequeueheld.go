package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/publish"
)

// HeldForge answers whether each branch requires the forge's own merge queue.
type HeldForge map[string]bool

func (f HeldForge) QueueCapabilities(_ context.Context, branch string) (publish.QueueCapabilities, error) {
	observed := publish.QueueCapabilities{Forge: "github", TargetBranch: branch, ObservedAt: time.Now(), Protected: true}
	if f[branch] {
		observed.QueueAvailable, observed.QueueRequired = true, true
	}
	return observed, nil
}
