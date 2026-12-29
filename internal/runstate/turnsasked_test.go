package runstate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// turnsLog writes a conversation's log for the readings of turns, one event at
// a time, so a test can stop between any two of them.
type turnsLog struct {
	t        *testing.T
	path     string
	id       string
	sequence uint64
}

func newTurnsLog(t *testing.T, directory, name string) *turnsLog {
	id := keptLogID(name)
	return &turnsLog{t: t, path: filepath.Join(directory, id+".events.jsonl"), id: id}
}

// add appends one event, and returns the bytes it took in the log. Unless
// whole, the line is written without its newline, as an append still under
// way leaves it; the next add finishes it first.
func (l *turnsLog) add(eventType execution.EventType, text string) int64 {
	l.t.Helper()
	l.sequence++
	var payload any
	if text != "" {
		payload = map[string]string{"text": text}
	}
	event, err := execution.NewEvent(l.id, l.sequence, time.Date(2026, 12, 27, 18, 0, int(l.sequence), 0, time.UTC), eventType, "test", payload)
	if err != nil {
		l.t.Fatal(err)
	}
	encoded, err := encodeEvent(event)
	if err != nil {
		l.t.Fatal(err)
	}
	l.write(encoded)
	return int64(len(encoded))
}

func (l *turnsLog) write(data []byte) {
	l.t.Helper()
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		l.t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.Write(data); err != nil {
		l.t.Fatal(err)
	}
}

// turn appends one turn of the kind the index picks, so a log of many turns
// holds every shape a turn takes: no page message; a page message answered; a
// reply written before the page message in the same turn; a failure with no
// reply after it; a failure the role spoke after; a turn holding two page
// messages; and tool output nothing reads. Each reply carries a kilobyte, so
// a log of a thousand turns passes the size a reading is kept on disk from.
func (l *turnsLog) turn(index int) int64 {
	padding := strings.Repeat("x", 1000)
	page := func(n int) string { return "PAGE " + string(rune('a'+n%26)) }
	var written int64
	switch index % 7 {
	case 0:
		written += l.add(execution.EventOperatorMessage, "an ordinary message")
		written += l.add(execution.EventAgentMessage, "reply "+padding)
	case 1:
		written += l.add(execution.EventOperatorMessage, page(index))
		written += l.add(execution.EventAgentMessage, "looking "+padding)
		written += l.add(execution.EventAgentMessage, "answer "+padding)
	case 2:
		written += l.add(execution.EventAgentMessage, "said first "+padding)
		written += l.add(execution.EventOperatorMessage, page(index))
	case 3:
		written += l.add(execution.EventOperatorMessage, page(index))
		written += l.add(execution.EventAgentMessage, "never finished "+padding)
		written += l.add(execution.EventRunFailed, "")
	case 4:
		written += l.add(execution.EventOperatorMessage, page(index))
		written += l.add(execution.EventRunFailed, "")
		written += l.add(execution.EventAgentMessage, "after the failure "+padding)
	case 5:
		written += l.add(execution.EventOperatorMessage, page(index))
		written += l.add(execution.EventOperatorMessage, page(index+1))
		written += l.add(execution.EventAgentMessage, "both "+padding)
	case 6:
		written += l.add(execution.EventProcessOutput, padding)
		written += l.add(execution.EventAgentMessage, "tools "+padding)
	}
	return written + l.add(execution.EventRunCompleted, "")
}

func fromTestPage(event execution.Event) bool {
	var payload struct {
		Text string `json:"text"`
	}
	return json.Unmarshal(event.Payload, &payload) == nil && strings.HasPrefix(payload.Text, "PAGE ")
}

// wholeTurns is the reading of turns from the whole log, keeping nothing.
func wholeTurns(t *testing.T, path, id string) []execution.Event {
	t.Helper()
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	events, skipped, _, _, _, err := scanTurnsAsked(file, logCursor{}, false, id, fromTestPage, openTurn{})
	if err != nil || len(skipped) != 0 {
		t.Fatalf("reading the log whole: %v, %v", skipped, err)
	}
	return events
}

// askTurns asks one process's kept readings for the turns, holds the answer
// to reading the log whole, and returns how many bytes of the log the reading
// took from disk for it.
func askTurns(t *testing.T, kept *keptReadings, log *turnsLog, saved string) int64 {
	t.Helper()
	before := int64(0)
	if reading := turnsReadingOf(kept, log.path); reading != nil {
		before = reading.read
	}
	events, skipped, err := kept.turnsAsked(log.path, saved, log.id, "test page", fromTestPage)
	if err != nil || len(skipped) != 0 {
		t.Fatalf("the kept reading: %v, %v", skipped, err)
	}
	if whole := wholeTurns(t, log.path, log.id); !reflect.DeepEqual(events, whole) {
		t.Fatalf("the kept reading answered %d events, where reading the log whole answers %d", len(events), len(whole))
	}
	reading := turnsReadingOf(kept, log.path)
	if reading == nil {
		return 0
	}
	return reading.read - before
}

func turnsReadingOf(kept *keptReadings, path string) *keptEventReading {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	return kept.readings[path+"\x00turns asked 3: test page"]
}

// A reading of turns asked for again reads only what was appended since, with
// the answer reading the whole log gives, wherever the steps fall: between
// turns, inside a turn that holds a page message and ends in a later step,
// and on a line still being written. Asked again as the log grows, each
// request reads what one turn added and nothing more, however long the log.
func TestAReadingOfTurnsInStepsReadsOnlyWhatWasAppendedAndAnswersAsTheWholeLog(t *testing.T) {
	log := newTurnsLog(t, t.TempDir(), "turns")
	kept := newKeptReadings(time.Hour, 64<<20, time.Now, nil)
	if read := askTurns(t, kept, log, ""); read != 0 {
		t.Fatalf("a log not yet written read %d bytes", read)
	}

	// A turn held open across a step: the page message and a reply first, its
	// end in the next step, and the reply shown once it does.
	appended := log.add(execution.EventOperatorMessage, "PAGE open")
	appended += log.add(execution.EventAgentMessage, "an answer still being written")
	if read := askTurns(t, kept, log, ""); read != appended {
		t.Fatalf("the first request read %d bytes of the %d written", read, appended)
	}
	if open := turnsReadingOf(kept, log.path).open; !open.Asked {
		t.Fatalf("the open turn is not kept: %+v", open)
	}
	appended = log.add(execution.EventRunCompleted, "")
	if read := askTurns(t, kept, log, ""); read != appended {
		t.Fatalf("the turn's end read %d bytes, not the %d appended", read, appended)
	}
	events, _, _ := kept.turnsAsked(log.path, "", log.id, "test page", fromTestPage)
	if len(events) != 3 || events[1].Type != execution.EventAgentMessage {
		t.Fatalf("the open turn's reply is not shown once it ends: %+v", events)
	}

	// A line still being written is read as it stands and not kept.
	event, err := execution.NewEvent(log.id, 99999, time.Now(), execution.EventOperatorMessage, "test", map[string]string{"text": "PAGE torn"})
	if err != nil {
		t.Fatal(err)
	}
	torn, err := encodeEvent(event)
	if err != nil {
		t.Fatal(err)
	}
	log.write(torn[:len(torn)-1])
	if read := askTurns(t, kept, log, ""); read != 0 {
		t.Fatalf("a line still being written was kept: %d bytes read", read)
	}
	log.write(torn[len(torn)-1:])
	if read := askTurns(t, kept, log, ""); read != int64(len(torn)) {
		t.Fatalf("the finished line read %d bytes, not %d", read, len(torn))
	}
	log.add(execution.EventRunCompleted, "")

	for index := 0; index < 700; index++ {
		appended := log.turn(index)
		if index%50 != 49 {
			continue
		}
		if read := askTurns(t, kept, log, ""); read <= 0 {
			t.Fatalf("after turn %d nothing was read", index)
		}
		if read := askTurns(t, kept, log, ""); read != 0 {
			t.Fatalf("asked again with nothing appended, after turn %d, it read %d bytes", index, read)
		}
		appended = log.turn(index + 1)
		if read := askTurns(t, kept, log, ""); read != appended {
			t.Fatalf("after turn %d one more turn of %d bytes read %d", index+1, appended, read)
		}
	}
	reading := turnsReadingOf(kept, log.path)
	info, err := os.Stat(log.path)
	if err != nil {
		t.Fatal(err)
	}
	if reading.read != info.Size() {
		t.Fatalf("the log of %d bytes was read %d times over in all", info.Size(), reading.read)
	}
	// What is kept is what the thread is read from and nothing else: the
	// lines of the events the reading answers, and no reply to a message that
	// is not the page's.
	events, _, _ = kept.turnsAsked(log.path, "", log.id, "test page", fromTestPage)
	var shown int64
	for _, event := range events {
		encoded, err := encodeEvent(event)
		if err != nil {
			t.Fatal(err)
		}
		shown += int64(len(encoded)) - 1
	}
	if reading.lineBytes != shown {
		t.Fatalf("the reading keeps %d bytes, where what it answers takes %d", reading.lineBytes, shown)
	}
	for _, event := range events {
		if strings.Contains(string(event.Payload), "reply x") || strings.Contains(string(event.Payload), "an ordinary message") {
			t.Fatalf("the reading keeps a message that is not the page's, or a reply to one: %s", event.Payload)
		}
	}
	if reading.lineBytes >= info.Size() {
		t.Fatalf("the reading keeps %d of the log's %d bytes", reading.lineBytes, info.Size())
	}
}

// A new process takes up the reading of turns another process kept on disk,
// open turn included, reads only what was appended since, and answers as the
// whole log does; a log replaced since is read from its start.
func TestANewProcessTakesUpTheSavedReadingOfTurns(t *testing.T) {
	directory := t.TempDir()
	saved := filepath.Join(directory, "kept-readings", "conversations")
	log := newTurnsLog(t, directory, "restart")
	for index := 0; index < 1200; index++ {
		log.turn(index)
	}
	log.add(execution.EventOperatorMessage, "PAGE across the restart")
	log.add(execution.EventAgentMessage, "an answer begun before the restart")
	newProcess := func() *keptReadings { return newKeptReadings(time.Hour, 64<<20, time.Now, nil) }

	info, err := os.Stat(log.path)
	if err != nil {
		t.Fatal(err)
	}
	if read := askTurns(t, newProcess(), log, saved); read != info.Size() {
		t.Fatalf("the first process read %d of the log's %d bytes", read, info.Size())
	}

	restarted := newProcess()
	if read := askTurns(t, restarted, log, saved); read != 0 {
		t.Fatalf("the restarted process read %d bytes of a log the saved reading already holds", read)
	}
	if open := turnsReadingOf(restarted, log.path).open; !open.Asked {
		t.Fatalf("the open turn did not survive the restart: %+v", open)
	}
	appended := log.add(execution.EventRunCompleted, "")
	if read := askTurns(t, restarted, log, saved); read != appended {
		t.Fatalf("after the restart the turn's end read %d bytes, not %d", read, appended)
	}
	events, _, _ := restarted.turnsAsked(log.path, saved, log.id, "test page", fromTestPage)
	if last := events[len(events)-2]; last.Type != execution.EventAgentMessage || !strings.Contains(string(last.Payload), "begun before the restart") {
		t.Fatalf("the reply begun before the restart is not shown once its turn ends: %+v", last)
	}

	// A log replaced by another file is not answered from the copy kept of the
	// one it replaced.
	if err := os.Remove(log.path); err != nil {
		t.Fatal(err)
	}
	replaced := newTurnsLog(t, directory, "restart")
	for index := 0; index < 3; index++ {
		replaced.turn(index + 1)
	}
	askTurns(t, newProcess(), replaced, saved)
}

// An answer to a page message is kept across every turn it takes, each reply
// as it is recorded, and the next message that is not the page's is kept as
// a mark with nothing of what it said, so a reader knows the answer ended.
func TestAReadingOfTurnsKeepsEveryTurnOfAnAnswerAndMarksWhereItEnds(t *testing.T) {
	log := newTurnsLog(t, t.TempDir(), "answer")
	kept := newKeptReadings(time.Hour, 64<<20, time.Now, nil)
	log.add(execution.EventOperatorMessage, "PAGE question")
	log.add(execution.EventAgentMessage, "first part")
	log.add(execution.EventRunCompleted, "")
	log.add(execution.EventAgentMessage, "second part")
	askTurns(t, kept, log, "")
	log.add(execution.EventRunCompleted, "")
	log.add(execution.EventAgentMessage, "third part")
	log.add(execution.EventRunCompleted, "")
	log.add(execution.EventOperatorMessage, "a pass's own message")
	log.add(execution.EventAgentMessage, "not the page's")
	// A line saying a message went unanswered is kept wherever it stands.
	log.add(execution.EventMessageUnanswered, "the first page message")
	log.add(execution.EventRunCompleted, "")
	// The page's message tried again: the answer after it is the page's.
	log.add(execution.EventMessageTriedAgain, "PAGE question")
	log.add(execution.EventAgentMessage, "answered at last")
	log.add(execution.EventRunCompleted, "")
	log.add(execution.EventOperatorMessage, "another pass's")
	askTurns(t, kept, log, "")
	events, _, err := kept.turnsAsked(log.path, "", log.id, "test page", fromTestPage)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, event := range events {
		got = append(got, string(event.Type)+" "+string(event.Payload))
	}
	want := []string{
		`operator.message {"text":"PAGE question"}`, `agent.message {"text":"first part"}`, "run.completed ",
		`agent.message {"text":"second part"}`, "run.completed ", `agent.message {"text":"third part"}`, "run.completed ",
		"operator.message ", `message.unanswered {"text":"the first page message"}`,
		`operator.message {"text":"PAGE question"}`, `agent.message {"text":"answered at last"}`, "run.completed ", "operator.message ",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the reading keeps\n%q\nwant\n%q", got, want)
	}
	if turnsReadingOf(kept, log.path).open.Asked {
		t.Fatal("the answer ended at the pass's message, but the reading still keeps what follows")
	}
}
