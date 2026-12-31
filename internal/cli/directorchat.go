package cli

// The AI director (docs/designs/director.md, section 9): `yoyo director chat`,
// the watch's turns, and the one provider call each round of a turn makes.
// That call goes through the provider adapter the factories use, in the
// launch that holds no tools, no MCP servers, no resumed session and nothing
// named beside its prompt, in an empty folder made for the one call. The
// adapter asks the budget before the provider starts, and what the call cost
// is read by the same metering every factory's calls use; it is kept in
// director/turns.jsonl, beside no factory's cost log, because the director is
// no factory's work.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/adapters"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/spend"
)

// directorCallLimit bounds one provider call of a turn.
const directorCallLimit = 10 * time.Minute

// directorTurnLease is held through every turn, so the operator's message and
// the watch's turn never run at once.
const directorTurnLease = "turn.lease"

// directorTurnWait is how long a turn waits for another to finish.
var directorTurnWait = 45 * time.Minute

// newDirectorSpeak is the provider call, a variable so a test can answer in
// its place.
var newDirectorSpeak = directorSpeak

// directorChat puts one message to the AI director and prints what it said.
// The turn is run here, holding the turn lease, rather than handed to the
// watch: a message left in a file for the watch would be one more record of
// waiting work.
func directorChat(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("director chat", flag.ContinueOnError)
	flags.SetOutput(stderr)
	message := flags.String("message", "", "what to say to the AI director")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON: what it said and what the turn spent")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	text := strings.TrimSpace(strings.Join(append([]string{*message}, positional...), " "))
	if text == "" {
		fmt.Fprintln(stderr, "director chat needs something to say: yoyo director chat --message \"...\"")
		return 2
	}
	reader, err := directorReaderFor("yoyo director chat")
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	listing, err := reader.Projects(ctx)
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	record, err := directorTurn(ctx, reader, listing.Home, text, nil)
	if err != nil && record.Calls == 0 {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	if *jsonOutput {
		return writeJSON(stdout, stderr, map[string]any{"said": record.Said, "turn": record})
	}
	for _, said := range record.Said {
		fmt.Fprintln(stdout, said)
	}
	if len(record.Said) == 0 {
		fmt.Fprintln(stdout, "The AI director said nothing to you this turn.")
	}
	fmt.Fprintf(stdout, "\nThis turn made %s on %s, costing $%.2f%s.\n", director.Calls(record.Calls, "provider call"), record.Model, record.CostUSD, unpriced(record.Unpriced))
	if err != nil {
		fmt.Fprintf(stderr, "director chat: %v\n", err)
		return 1
	}
	return 0
}

func unpriced(count int) string {
	if count == 0 {
		return ""
	}
	return fmt.Sprintf(", besides %s whose cost was not reported", director.Calls(count, "call"))
}

// directorTurn runs one turn of the AI director under the turn lease, on the
// model director/config.yaml names.
func directorTurn(ctx context.Context, reader director.Reader, home, message string, events []string) (director.TurnRecord, error) {
	config, err := director.LoadConfig(home)
	if err != nil {
		return director.TurnRecord{}, err
	}
	lease, err := directorTurnHold(ctx, home)
	if err != nil {
		return director.TurnRecord{}, err
	}
	defer lease.Release()
	ai := director.AI{Reader: reader, Home: home, Model: config.Model, Speak: newDirectorSpeak(home), Paused: directorPaused(home)}
	return ai.Turn(ctx, message, events)
}

// directorAccount is the account alias the AI director's calls are made and
// recorded under: the machine's own provider home, which a configuration
// names no budget for.
const directorAccount = "default"

// directorPaused reads the operator's pause, kept at the top of the machine
// home as every factory's provider calls read it, and answers the budget's
// words for it while it stands. It is asked before every provider call of a
// turn, so a pause placed during a turn stops the turn's next call.
func directorPaused(home string) func() (string, error) {
	return func() (string, error) {
		pause, err := directorPause(home)()
		if err != nil || !pause.Held {
			return "", err
		}
		return budget.PausedError{Pause: pause}.Error(), nil
	}
}

// directorPause reads that pause as the budget asks for it.
func directorPause(home string) budget.PauseReader {
	return func() (budget.Pause, error) {
		store, err := runstate.NewOperatorHoldStore(home)
		if err != nil {
			return budget.Pause{}, err
		}
		return runstate.PauseOf(store)()
	}
}

func directorTurnHold(ctx context.Context, home string) (*runstate.Lease, error) {
	path := filepath.Join(home, director.DirectoryName, directorTurnLease)
	deadline := time.Now().Add(directorTurnWait)
	for {
		lease, held, err := runstate.TryLeasePath(path, "director turn")
		if err != nil || held {
			return lease, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("another turn of the AI director has run for over %s, so this one was not started", directorTurnWait)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// directorWaker wakes the AI director from the watch.
func directorWaker(reader director.Reader, home string, log io.Writer) *director.Waker {
	logf := func(format string, args ...any) {
		fmt.Fprintf(log, "director watch: %s\n", fmt.Sprintf(format, args...))
	}
	return &director.Waker{
		Log: logf,
		Turn: func(ctx context.Context, events []string) error {
			record, err := directorTurn(ctx, reader, home, "", events)
			if errors.Is(err, director.ErrPaused) {
				logf("the AI director's turn for %s waits for the operator's pause to be lifted: %v", director.Calls(len(events), "event"), err)
				return err
			}
			if err != nil {
				logf("the AI director's turn for %s failed: %v", director.Calls(len(events), "event"), err)
				return err
			}
			logf("the AI director took a turn for %s: %s, $%.2f", director.Calls(len(events), "event"), director.Calls(record.Calls, "provider call"), record.CostUSD)
			return nil
		},
	}
}

// directorSpeak makes one provider call through the Claude Code adapter, on
// the machine's own provider account.
func directorSpeak(home string) director.Speak {
	return func(ctx context.Context, call director.Call) (director.Spoken, error) {
		registry, err := backend.NewRegistry(nil)
		if err != nil {
			return director.Spoken{}, err
		}
		descriptor, _ := registry.Lookup(domain.BackendClaudeCode)
		adapter, built := adapters.For(descriptor, domain.BackendClaudeCode, execution.OSProcessRunner{}, "")
		if !built {
			return director.Spoken{}, errors.New("this build launches no Claude Code adapter")
		}
		if claude, ok := adapter.(claudecode.Backend); ok {
			claude.StateRoot = home
			adapter = claude
		}
		root, err := repowrite.NewRoot(home)
		if err != nil {
			return director.Spoken{}, err
		}
		folder := director.DirectoryName + "/sessions/" + call.ID
		directory, err := root.MakeDirectory(folder, 0o700)
		if err != nil {
			return director.Spoken{}, fmt.Errorf("make the AI director's empty folder: %w", err)
		}
		defer func() { _, _ = root.RemoveDirectory(folder) }()
		var line *runstate.Spend
		watched := &directorToolUse{}
		metered := spend.Metered{
			Provider:    adapter,
			ToolUse:     watched,
			Recorded:    func(recorded runstate.Spend) { line = &recorded },
			Attribution: spend.Attribution{Backend: domain.BackendClaudeCode, AccountAlias: directorAccount},
		}
		result, err := metered.Run(ctx, backend.RunRequest{
			RunID:            call.ID,
			MessageReader:    true,
			WorkingDirectory: directory,
			Prompt:           call.Prompt,
			SystemPrompt:     call.System,
			Model:            call.Model,
			Timeout:          directorCallLimit,
			IdleTimeout:      directorCallLimit,
			AccountAlias:     directorAccount,
			// No account budget is configured for the director, so the budget
			// is asked with none; it still refuses a call it was not asked about.
			AskBudget: budget.AskFor(nil, directorPause(home)),
			EventSink: func(execution.Event) error { return nil },
		})
		spoken := director.Spoken{Text: result.FinalText, ProviderTools: watched.tools,
			Backend: string(domain.BackendClaudeCode), Account: directorAccount, ServedModel: result.ResolvedModel}
		if line != nil && line.Known() {
			spoken.CostUSD, spoken.CostKnown = line.AmountUSD, true
		}
		// The director is no product, so it keeps no product's record of usage
		// limits: an exhausted limit is said in the turn's error, which the turn
		// records on its line of director/turns.jsonl for `yoyo director status`,
		// and the watch tells the operator as the factories pause on it too.
		if limit := result.UsageLimit; limit != nil && (err != nil || result.IsError) {
			resets := "no reset time was given"
			if !limit.ResetsAt.IsZero() {
				resets = "it resets at " + limit.ResetsAt.In(time.Local).Format("2006-01-02 15:04 MST")
			}
			return spoken, fmt.Errorf("the provider account is out of usage (%s), so the AI director was not answered; %s", limit.Kind, resets)
		}
		if paused := budget.PausedBy(err); paused != nil {
			// The pause came on after the turn read it: the turn is not started,
			// and its events are kept for the next.
			return spoken, fmt.Errorf("%w: %w", director.ErrPaused, *paused)
		}
		if err == nil && result.IsError {
			err = errors.New("the session ended in an error: " + oneline.Fold(result.DescribeFailure(), 300))
		}
		return spoken, err
	}
}

// directorToolUse notes every tool call the AI director's session showed. It
// was launched with no tools, so any call is unexpected; the turn records it
// on its line of director/turns.jsonl. It decides nothing about the call.
type directorToolUse struct{ tools []string }

func (d *directorToolUse) ObserveToolUse(_ spend.Attribution, _ backend.RunRequest, result backend.RunResult) {
	for _, call := range result.ToolCalls {
		d.tools = append(d.tools, call.Tool)
	}
}
