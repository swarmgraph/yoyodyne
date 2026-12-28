package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// While the state is being moved to the new home, a command that would write
// state is refused before it runs, saying so and to try again after, and
// writes nothing; once the move has ended the same command runs.
func TestACommandThatWritesStateIsRefusedWhileTheStateIsBeingMoved(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YOYODYNE_STATE_HOME", home)
	store, err := runstate.NewMovingStore(home)
	if err != nil {
		t.Fatal(err)
	}
	if _, wrote, err := store.Write(context.Background(), runstate.MovingAbsentOrEnded(), func(current runstate.Moving, _ bool) runstate.Moving {
		current.Phase = runstate.MovingDraining
		current.CreatedBy = runstate.MovingSupervisor{ProductID: "yoyodyne", Process: 4242}
		current.CreatedAt = time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)
		current.DrainLimit = 2 * time.Hour
		return current
	}); err != nil || !wrote {
		t.Fatalf("begin the move: %v, %v", wrote, err)
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"pause"}, &stdout, &stderr, "test"); code != 1 {
		t.Fatalf("pause during the move exited %d, stdout %q, stderr %q; want it refused", code, stdout.String(), stderr.String())
	}
	said := stderr.String()
	if strings.Count(said, "being moved to the new home") != 1 || !strings.Contains(said, "process 4242") || !strings.Contains(said, "try again after the move") {
		t.Fatalf("stderr = %q; want it to say once that the state is being moved, who began the move, and to try again after", said)
	}
	if _, err := os.Stat(filepath.Join(home, "operator-hold.json")); !os.IsNotExist(err) {
		t.Fatalf("the operator's pause was written during the move: %v", err)
	}
	stderr.Reset()
	if code := Run([]string{"landing", "hold", "main", "--for", "30m", "--reason", "release"}, &stdout, &stderr, "test"); code != 1 || !strings.Contains(stderr.String(), "being moved to the new home") {
		t.Fatalf("landing hold during the move exited %d, stderr %q; want it refused", code, stderr.String())
	}

	// With the record ended, nothing is refused.
	ended := filepath.Join(home, runstate.MovingFileName)
	encoded, err := os.ReadFile(ended)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ended, bytes.Replace(encoded, []byte(`"draining"`), []byte(`"ended"`), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if refuseWhileMoving([]string{"pause"}, commandMoving(), &stderr) {
		t.Fatalf("pause after the move was refused: %q", stderr.String())
	}
}

// A command that only reads is never refused for the move, and every command
// the table names is one the command line dispatches.
func TestOnlyCommandsThatWriteStateAreRefusedForTheMove(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"status"}, {"landing", "--help"}, {"epic", "list"}, {"directive", "list"}, {"amendment", "show", "x"}, {"pause", "--help"}, {"chat"}, {"home", "migrate"},
		{"epic", "list"}, {"agent", "list"}, {"agent", "memory"}, {"cost"}, {"cost", "--record=false"}, {"tracker", "export"}, {"director", "status"},
		{"document", "due"}, {"document", "behind"}, {"goals", "check"},
		{"work", "--watch", "--config", "x"}} {
		if writesState(args) {
			t.Errorf("%q is counted as writing state", args)
		}
	}
	for _, args := range [][]string{{"pause"}, {"triage", "rerun", "x"}, {"epic", "add", "e", "i"}, {"amendment", "approve", "x"},
		{"epic", "budget", "e", "5"}, {"agent", "pass", "factory-flow"}, {"role", "activate", "x"}, {"cost", "--reprice"}, {"cost", "-record=true"},
		{"forge-check"}, {"mcp", "login", "slack"}, {"heavy-checks", "release", "x"},
		{"document", "check", "x"}, {"document", "update", "x"}, {"goals", "origins"},
		{"work"}, {"work", "--limit", "1"}, {"work", "--watch=false"}, {"reconcile"}} {
		if !writesState(args) {
			t.Errorf("%q is not counted as writing state", args)
		}
	}
	source, err := os.ReadFile("cli.go")
	if err != nil {
		t.Fatal(err)
	}
	commands := []string{}
	for command := range writingCommands {
		commands = append(commands, command)
	}
	for command := range writingFlags {
		commands = append(commands, command)
	}
	for _, command := range commands {
		if !strings.Contains(string(source), "case \""+command+"\":") {
			t.Errorf("the table names %q, which the command line does not dispatch", command)
		}
	}
}

// A command given with `yoyo chat --message` during the move is refused when
// it would record something, and answered when it only reads; a message on a
// side thread is refused even when it starts with a slash.
func TestACommandSentWithMessageIsRefusedDuringTheMoveUnlessItOnlyReads(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &capturingBackend{}
	prepared := testPreparedChat(t, root, provider)
	moving, err := runstate.NewMovingStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, wrote, err := moving.Write(context.Background(), runstate.MovingAbsentOrEnded(), func(current runstate.Moving, _ bool) runstate.Moving {
		current.Phase = runstate.MovingDraining
		current.CreatedBy = runstate.MovingSupervisor{ProductID: "yoyodyne", Process: 4242}
		current.CreatedAt = time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)
		current.DrainLimit = 2 * time.Hour
		return current
	}); err != nil || !wrote {
		t.Fatalf("begin the move: %v, %v", wrote, err)
	}
	prepared.parts.moving = moving

	// A message on a side thread is refused before anything is opened.
	var stdout, stderr strings.Builder
	if code := converseWith(context.Background(), prepared, conversationRequest{message: "/hold", sideThread: "side-1"}, strings.NewReader(""), &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "being moved to the new home") {
		t.Fatalf("a side thread message = %d, %q; want it refused", code, stderr.String())
	}

	intake, err := runstate.NewIntakeHoldStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	session, err := chat.Open(chat.Options{
		Role: domain.RoleProductManager, Agent: "product-manager", Backend: provider,
		Store: prepared.store, Model: "opus", Provider: domain.BackendClaudeCode,
		AccountAlias: config.DefaultAccountAlias, Repository: t.TempDir(),
		ProductID: "yoyodyne", RepositoryID: "yoyodyne",
		Briefing: chat.Briefing{Text: "the product is a harness", GatheredAt: time.Now().UTC()},
		Intake:   intake, Moving: moving,
	})
	if err != nil {
		t.Fatal(err)
	}
	send := func(message string) (int, string, string) {
		var stdout, stderr strings.Builder
		code := runChatMessage(context.Background(), session, domain.RoleProductManager, message, false, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	if code, _, stderr := send("/hold a reason"); code != 1 || !strings.Contains(stderr, "/hold was not carried out") {
		t.Fatalf("/hold = %d, %q; want it refused for the move", code, stderr)
	}
	if _, held, err := intake.Held(); err != nil || held {
		t.Fatalf("intake held = %v, %v; want nothing written during the move", held, err)
	}
	if code, stdout, stderr := send("/intake"); code != 0 || stdout == "" {
		t.Fatalf("/intake = %d, %q, %q; want it answered", code, stdout, stderr)
	}
	if provider.request.RunID != "" {
		t.Fatalf("a turn was taken during the move: %q", provider.request.RunID)
	}
}
