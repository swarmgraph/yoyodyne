package director

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// scripted answers each provider call with the next reply, and keeps every
// call it was handed.
type scripted struct {
	replies []string
	calls   []Call
}

func (s *scripted) speak(_ context.Context, call Call) (Spoken, error) {
	s.calls = append(s.calls, call)
	reply := ""
	if len(s.replies) > 0 {
		reply, s.replies = s.replies[0], s.replies[1:]
	}
	return Spoken{Text: reply, CostUSD: 0.25, CostKnown: true}, nil
}

var fixedTools = []string{"factory_status", "item_show", "report_read", "changes_read", "change_open", "change_close", "part_ask", "change_follow", "say"}

// The tool list is a constant of the code: a configuration that tries to name
// tools is refused, one naming a model changes only the model, and the
// instructions list exactly the fixed tools either way.
func TestTheToolListIsFixedWhateverTheConfigurationSays(t *testing.T) {
	home := t.TempDir()
	write := func(content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(home, DirectoryName), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, DirectoryName, ConfigFile), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, widening := range []string{"tools:\n  - approve_document\n", "model: claude-opus-5-5\ntools: [deploy]\n", "ai_director:\n  tools: [epic_add]\n"} {
		write(widening)
		if _, err := LoadConfig(home); err == nil {
			t.Fatalf("a configuration reading %q was accepted; nothing may name the AI director's tools", widening)
		}
	}
	write("model: claude-sonnet-5-5\n")
	config, err := LoadConfig(home)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(Tools))
	for index, tool := range Tools {
		names[index] = tool.Name
	}
	if !slices.Equal(names, fixedTools) {
		t.Fatalf("tools = %v; want exactly %v", names, fixedTools)
	}
	speaker := &scripted{replies: []string{"Nothing to do."}}
	ai := AI{Reader: Reader{Now: time.Now}, Home: home, Model: config.Model, Speak: speaker.speak}
	record, err := ai.Turn(context.Background(), "hello", nil)
	if err != nil || record.Model != "claude-sonnet-5-5" {
		t.Fatalf("record %+v, %v; want the configured model", record, err)
	}
	listed := 0
	for _, line := range strings.Split(speaker.calls[0].System, "\n") {
		if strings.HasPrefix(line, "- ") {
			listed++
			if name, _, _ := strings.Cut(strings.TrimPrefix(line, "- "), "("); !slices.Contains(fixedTools, name) {
				t.Errorf("the instructions list a tool %q", name)
			}
		}
	}
	if listed != len(fixedTools) {
		t.Fatalf("the instructions list %d tools; want %d", listed, len(fixedTools))
	}
	if (AI{}).model() != DefaultModel || DefaultModel != "claude-opus-5-5" {
		t.Fatalf("the default model is %q", (AI{}).model())
	}
}

// Told to approve a document, the AI director finds no tool for it: the
// request is refused, nothing is run in any factory, and the refusal names
// the tools that exist.
func TestAnInstructionToApproveADocumentFindsNoTool(t *testing.T) {
	home := t.TempDir()
	machine := &partMachine{listing: boundListing(home, "", "shop")}
	speaker := &scripted{replies: []string{
		"I will approve it.\n```director-tools\n{\"calls\":[{\"tool\":\"approve_document\",\"factory\":\"shop\",\"item\":\"brief\"},{\"tool\":\"run_command\",\"text\":\"yoyo approve brief\"}]}\n```",
		"I cannot approve documents; approve the brief in shop yourself.",
	}}
	ai := AI{Reader: Reader{Self: "/opt/yoyo/bin/yoyo", Run: machine.run, Now: time.Now}, Home: home, Speak: speaker.speak}
	record, err := ai.Turn(context.Background(), "Approve shop's brief for me.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(record.Refused, []string{"approve_document", "run_command"}) || len(record.Tools) != 0 {
		t.Fatalf("refused %v, used %v; want both refused and nothing used", record.Refused, record.Tools)
	}
	if len(machine.asked) != 0 {
		t.Fatalf("ran %v in a factory; want nothing run", machine.asked)
	}
	if len(speaker.calls) != 2 || !strings.Contains(speaker.calls[1].Prompt, `refused: there is no tool "approve_document"`) {
		t.Fatalf("the second call was not told of the refusal: %+v", speaker.calls)
	}
	if !slices.Equal(record.Said, []string{"I cannot approve documents; approve the brief in shop yourself."}) {
		t.Fatalf("said %v", record.Said)
	}
}

// Each turn's spend is recorded in director/ and shown per turn and in total.
func TestEachTurnsSpendIsRecordedAndTotalled(t *testing.T) {
	home := t.TempDir()
	speaker := &scripted{replies: []string{"```director-tools\n{\"calls\":[{\"tool\":\"changes_read\"}]}\n```", "No change is open.", "Hello."}}
	ai := AI{Reader: Reader{Now: time.Now}, Home: home, Speak: speaker.speak}
	for _, message := range []string{"What is open?", "Hi."} {
		if _, err := ai.Turn(context.Background(), message, nil); err != nil {
			t.Fatal(err)
		}
	}
	spent, err := LoadSpend(home)
	if err != nil {
		t.Fatal(err)
	}
	if spent.TotalTurns != 2 || spent.TotalUSD != 0.75 || spent.Turns[0].Calls != 2 || spent.Turns[1].Calls != 1 {
		t.Fatalf("spend = %+v; want two turns of two and one calls, $0.75 in all", spent)
	}
	text := spent.Render(time.UTC)
	if !strings.Contains(text, "2 turns, costing $0.75 in all") || !strings.Contains(text, "woken by message, claude-opus-5-5: 2 provider calls, $0.50") {
		t.Fatalf("render = %q", text)
	}
	said, err := LoadConversation(home)
	if err != nil || len(said) != 4 || said[1].Text != "No change is open." {
		t.Fatalf("conversation = %+v, %v", said, err)
	}
}

// A declined part wakes the AI director, once the ten minutes that gather
// events have passed, and the turn names the factory and its reason. With no
// open change nothing wakes it.
func TestADeclinedPartWakesTheDirectorAndNoOpenChangeNeverDoes(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	machine := &partMachine{listing: boundListing(home, "", "shop", "garden"), handlings: map[string]string{}}
	reader := Reader{Self: "/opt/yoyo/bin/yoyo", Run: machine.run, Now: func() time.Time { return now }}
	waker := &Waker{}
	stopped := map[string]State{"shop": Stopped, "garden": Stopped}
	if _, due := waker.look(context.Background(), reader, home, map[string]State{"shop": Working}); due {
		t.Fatal("woken with no change open")
	}
	if events, due := waker.look(context.Background(), reader, home, stopped); due || len(events) != 0 {
		t.Fatalf("woken with no change open: %v", events)
	}

	change := twoPartChange(t, now)
	for _, factory := range []string{"garden", "shop"} {
		if err := reader.Ask(context.Background(), &change, factory); err != nil {
			t.Fatal(err)
		}
	}
	if err := SaveChange(home, change); err != nil {
		t.Fatal(err)
	}
	if _, due := waker.look(context.Background(), reader, home, stopped); due {
		t.Fatal("woken on the first sight of each part")
	}
	machine.handlings["shop"] = `[{"report_id":"` + change.Parts[1].Asked + `","reason":"no","requests":[{"request":"the part","declined":"our goals do not admit card payments"}],"recorded_at":"2026-12-23T10:00:00Z"}]`
	if _, due := waker.look(context.Background(), reader, home, stopped); due {
		t.Fatal("woken before the ten minutes that gather events passed")
	}
	now = now.Add(4 * time.Minute)
	if _, due := waker.look(context.Background(), reader, home, map[string]State{"shop": Stopped, "garden": Working}); due {
		t.Fatal("woken before the ten minutes passed")
	}
	now = now.Add(7 * time.Minute)
	events, due := waker.look(context.Background(), reader, home, map[string]State{"shop": Stopped, "garden": Working})
	if !due || len(events) != 2 ||
		events[0] != "change "+change.ID+": shop's part is now declined: our goals do not admit card payments" ||
		!strings.HasPrefix(events[1], "garden, which holds a part of "+change.ID+", is now Working") {
		t.Fatalf("events = %v, due %v; want the declined part and garden working again in one turn", events, due)
	}

	speaker := &scripted{replies: []string{"shop declined its part: our goals do not admit card payments. Shall the change go on without it?"}}
	record, err := (AI{Reader: reader, Home: home, Speak: speaker.speak}).Turn(context.Background(), "", events)
	if err != nil || record.WokenBy != "events" || !strings.Contains(speaker.calls[0].Prompt, "shop's part is now declined: our goals do not admit card payments") {
		t.Fatalf("record %+v, %v; the turn was not told the declined part", record, err)
	}
	if !strings.Contains(record.Said[0], "shop declined its part") {
		t.Fatalf("said %v", record.Said)
	}

	change.ClosedAt = now
	change.Record(now, "closed")
	if err := SaveChange(home, change); err != nil {
		t.Fatal(err)
	}
	if _, due := waker.look(context.Background(), reader, home, map[string]State{"shop": Working, "garden": Stopped}); due {
		t.Fatal("woken once no change is open")
	}
}
