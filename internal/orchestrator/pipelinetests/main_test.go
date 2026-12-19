package pipelinetests

import (
	"os"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend/codex/codextest"
)

// TestMain gives every test here an empty Codex home of its own, so a Codex
// invocation that names no provider home never reads or links the home of
// whoever runs the suite (codextest).
func TestMain(m *testing.M) {
	os.Exit(codextest.Run(m.Run, os.Stderr))
}
