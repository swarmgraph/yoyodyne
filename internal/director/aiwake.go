package director

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// Waking the AI director (docs/designs/director.md, section 9). The watch
// notices, after each reading, a part of an open change whose state changed —
// admitted, declined, landed, live, or its live check failed — and a factory
// holding a part of an open change entering or leaving a state the watch
// alerts on. Events within WakeWindow of the first are put to the AI director
// in one turn. With no open change nothing is noticed and it is never woken;
// an operator's message is a turn `yoyo director chat` runs itself.
//
// What was last seen is held in the watch's memory only, so nothing waits in a
// file: a restarted watch sees every part afresh and wakes on what changes
// after that.

// WakeWindow is how long after the first event the turn that answers it
// starts, so events within it make one turn.
const WakeWindow = 10 * time.Minute

// Waker notices events for the AI director and starts its turns, one at a
// time and never in the watch's reading itself, so a slow turn or a slow part
// read holds back nothing the watch tells.
type Waker struct {
	// Turn runs one turn for the events gathered. A turn the operator's pause
	// refused (ErrPaused) has its events kept for the next.
	Turn   func(ctx context.Context, events []string) error
	Window time.Duration
	Log    func(format string, args ...any)

	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	busy    bool
	group   sync.WaitGroup
	seen    map[string]string
	alerted map[string]bool
	pending []string
	first   time.Time
}

// Notice starts, in the background, one look at the open changes after a
// reading, unless the last one is still going.
func (w *Waker) Notice(ctx context.Context, reader Reader, home string, alerts Alerts) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.busy {
		return
	}
	w.busy = true
	if w.ctx == nil {
		w.ctx, w.cancel = context.WithCancel(ctx)
	}
	ctx = w.ctx
	told := map[string]State{}
	for id, entry := range alerts.Factories {
		told[id] = entry.Told
	}
	w.group.Add(1)
	go func() {
		defer w.group.Done()
		events, due := w.look(ctx, reader, home, told)
		if due && w.Turn != nil && errors.Is(w.Turn(ctx, events), ErrPaused) {
			// Kept for the turn after the pause is lifted, ahead of anything
			// gathered since.
			w.mu.Lock()
			if len(w.pending) == 0 {
				w.first = reader.now()
			}
			w.pending = append(events, w.pending...)
			w.mu.Unlock()
		}
		w.mu.Lock()
		w.busy = false
		w.mu.Unlock()
	}()
}

// Stop ends the look and any turn still running, and waits for them.
func (w *Waker) Stop() {
	w.mu.Lock()
	if w.cancel != nil {
		w.cancel()
	}
	w.mu.Unlock()
	w.group.Wait()
}

// look follows every open change, gathers what changed, and answers the
// events gathered once a turn is due for them.
func (w *Waker) look(ctx context.Context, reader Reader, home string, told map[string]State) ([]string, bool) {
	changes, err := LoadChanges(home)
	if err != nil {
		w.logf("the change records could not be read for the AI director: %v", err)
		return nil, false
	}
	var events []string
	holders := map[string][]string{}
	seen := map[string]string{}
	for _, change := range changes {
		if !change.Open() {
			continue
		}
		states, changed := reader.Follow(ctx, &change)
		if changed {
			if err := SaveChange(home, change); err != nil {
				w.logf("%v", err)
			}
		}
		for index, part := range change.Parts {
			holders[part.Factory] = append(holders[part.Factory], change.ID)
			key := change.ID + "/" + part.Factory
			stage := stageOf(part, states[index])
			if stage == "" {
				stage = w.seen[key]
			}
			seen[key] = stage
			if before, known := w.seen[key]; known && before != stage && waking(stage) {
				event := fmt.Sprintf("change %s: %s's part is now %s", change.ID, part.Factory, stage)
				if stage == "declined" {
					event += ": " + part.Declined
				}
				events = append(events, event)
			}
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	alerted := map[string]bool{}
	for id, state := range told {
		alerted[id] = alerting(state)
		if before, known := w.alerted[id]; known && before != alerted[id] && len(holders[id]) > 0 {
			events = append(events, fmt.Sprintf("%s, which holds a part of %s, is now %s", id, strings.Join(holders[id], ", "), state.Words()))
		}
	}
	w.seen, w.alerted = seen, alerted
	if len(holders) == 0 {
		// No open change: nothing is gathered and nothing wakes it.
		w.pending = nil
		return nil, false
	}
	if len(events) > 0 && len(w.pending) == 0 {
		w.first = reader.now()
	}
	w.pending = append(w.pending, events...)
	if len(w.pending) == 0 || reader.now().Sub(w.first) < w.window() {
		return nil, false
	}
	due := w.pending
	w.pending = nil
	return due, true
}

// stageOf is where a part stands for waking, and empty where its factory could
// not say, which keeps the stage last seen.
func stageOf(part Part, state PartState) string {
	switch {
	case part.Declined != "":
		return "declined"
	case part.Admitted == "" && part.Asked != "":
		return "asked"
	case part.Admitted == "":
		return "not asked"
	}
	switch state.Answer {
	case "not_landed":
		return "admitted"
	case "landed_not_live":
		return "landed"
	case "live":
		return "live"
	case "check_failed":
		return "check failed"
	}
	return ""
}

func waking(stage string) bool {
	switch stage {
	case "admitted", "declined", "landed", "live", "check failed":
		return true
	}
	return false
}

func (w *Waker) window() time.Duration {
	if w.Window > 0 {
		return w.Window
	}
	return WakeWindow
}

func (w *Waker) logf(format string, args ...any) {
	if w.Log != nil {
		w.Log(format, args...)
	}
}

// appendLine appends one JSON line to a file under DirectoryName, through the
// confined writer.
func appendLine(home, name string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	root, err := repowrite.NewRoot(home)
	if err != nil {
		return err
	}
	file, err := root.OpenAppend(DirectoryName+"/"+name, 0o600, 0o700)
	if err != nil {
		return err
	}
	_, err = file.Write(append(encoded, '\n'))
	return errors.Join(err, file.Close())
}

func readLines[T any](home, name string) ([]T, error) {
	path := filepath.Join(home, DirectoryName, name)
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var lines []T
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	for scanner.Scan() {
		var line T
		// A line cut short by a write that was interrupted is skipped.
		if json.Unmarshal(scanner.Bytes(), &line) == nil {
			lines = append(lines, line)
		}
	}
	return lines, scanner.Err()
}

// LoadConversation reads the AI director's conversation, oldest first.
func LoadConversation(home string) ([]Said, error) {
	said, err := readLines[Said](home, ConversationFile)
	if err != nil {
		return nil, fmt.Errorf("the AI director's conversation could not be read: %w", err)
	}
	return said, nil
}

// Spend is what the AI director's turns spent, as `yoyo director status`
// shows it: the latest turns, and the total over every turn.
type Spend struct {
	Turns      []TurnRecord `json:"turns"`
	TotalTurns int          `json:"total_turns"`
	TotalUSD   float64      `json:"total_usd"`
	Unpriced   int          `json:"unpriced,omitempty"`
}

// ShownTurns is how many of the latest turns are shown.
const ShownTurns = 10

// LoadSpend reads what every turn spent.
func LoadSpend(home string) (Spend, error) {
	turns, err := readLines[TurnRecord](home, TurnsFile)
	if err != nil {
		return Spend{}, fmt.Errorf("what the AI director's turns spent could not be read: %w", err)
	}
	sort.SliceStable(turns, func(i, j int) bool { return turns[i].At.Before(turns[j].At) })
	spend := Spend{TotalTurns: len(turns)}
	for _, turn := range turns {
		spend.TotalUSD += turn.CostUSD
		spend.Unpriced += turn.Unpriced
	}
	if len(turns) > ShownTurns {
		turns = turns[len(turns)-ShownTurns:]
	}
	spend.Turns = turns
	return spend, nil
}

// Render is the spend as a person reads it, times in zone.
func (s Spend) Render(zone *time.Location) string {
	if s.TotalTurns == 0 {
		return "\nThe AI director has taken no turn.\n"
	}
	var text strings.Builder
	fmt.Fprintf(&text, "\nThe AI director has taken %s, costing $%.2f in all", Calls(s.TotalTurns, "turn"), s.TotalUSD)
	if s.Unpriced > 0 {
		fmt.Fprintf(&text, ", besides %s whose cost was not reported", Calls(s.Unpriced, "provider call"))
	}
	text.WriteString(". The latest:\n")
	for _, turn := range s.Turns {
		fmt.Fprintf(&text, "  %s, woken by %s, %s: %s, $%.2f", turn.At.In(zone).Format("2006-01-02 15:04 MST"), turn.WokenBy, turn.Model, Calls(turn.Calls, "provider call"), turn.CostUSD)
		if turn.Unpriced > 0 {
			fmt.Fprintf(&text, " and %d not priced", turn.Unpriced)
		}
		if turn.Problem != "" {
			text.WriteString("; " + oneLine(turn.Problem))
		}
		text.WriteString("\n")
	}
	return text.String()
}

// Calls is a count of things in words, such as "1 turn" or "3 provider calls".
func Calls(count int, thing string) string {
	return fmt.Sprintf("%d %s", count, plural(count, thing, thing+"s"))
}
