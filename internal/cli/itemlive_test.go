package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/itemlive"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// landedFacts says every item landed, and reads a person's record from the
// factory's own store as the command does.
type landedFacts struct{ recorded recordedLiveFacts }

func (f landedFacts) Landed(context.Context, string) (itemlive.Landing, bool, error) {
	return itemlive.Landing{Commit: "abc123", Branch: "main"}, true, nil
}

func (f landedFacts) PersonRecorded(id string) (runstate.HumanAct, bool, error) {
	return f.recorded.PersonRecorded(id)
}

func readItemLive(t *testing.T, configPath, id string) itemLiveOutput {
	t.Helper()
	stdout, stderr, code := runCLI(t, "item", "live", id, "--json", "--config", configPath)
	if code != 0 {
		t.Fatalf("item live %s code = %d, stderr = %q, stdout = %q", id, code, stderr, stdout)
	}
	var output itemLiveOutput
	if err := json.Unmarshal([]byte(stdout), &output); err != nil {
		t.Fatalf("item live --json = %q: %v", stdout, err)
	}
	return output
}

// A factory with no release setting needs a person's record: an item with
// nothing landed is not landed, a landed one is not live until a person records
// it live with `yoyo gate record live`, and then it is.
func TestItemLiveInAFactoryWithNoSettingNeedsAPersonsRecord(t *testing.T) {
	// Not parallel: the state root and the facts the command reads are set here.
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	configPath := writeConfig(t, validConfig)

	nothing := readItemLive(t, configPath, "yoyodyne-nothing")
	if nothing.Answer != runstate.LiveNotLanded || nothing.Words != "not landed" || nothing.Release != "person" || nothing.JudgedAt.IsZero() {
		t.Fatalf("an item with no runs = %#v", nothing)
	}

	original := itemLiveFacts
	itemLiveFacts = func(parts components) itemlive.Facts { return landedFacts{recorded: recordedLiveFacts{parts: parts}} }
	t.Cleanup(func() { itemLiveFacts = original })

	waiting := readItemLive(t, configPath, "yoyodyne-landed")
	if waiting.Answer != runstate.LiveLandedNotLive || waiting.Commit != "abc123" || !strings.Contains(waiting.Detail, "yoyo gate record live --for yoyodyne-landed") {
		t.Fatalf("a landed item nobody recorded = %#v", waiting)
	}
	if again := readItemLive(t, configPath, "yoyodyne-landed"); !again.Kept || again.Answer != waiting.Answer {
		t.Fatalf("a second reading at once = %#v, want the kept answer", again)
	}

	if _, stderr, code := runCLI(t, "gate", "record", itemlive.PersonStep, "--for", "yoyodyne-recorded", "--by", "Mason",
		"--did", "saw the new build serving", "--config", configPath); code != 0 {
		t.Fatalf("gate record code = %d, stderr = %q", code, stderr)
	}
	live := readItemLive(t, configPath, "yoyodyne-recorded")
	if live.Answer != runstate.LiveLive || !strings.Contains(live.Detail, "Mason recorded it live") {
		t.Fatalf("an item a person recorded live = %#v", live)
	}

	stdout, _, code := runCLI(t, "item", "live", "yoyodyne-recorded", "--config", configPath)
	if code != 0 || !strings.Contains(stdout, "yoyodyne-recorded: live") || !strings.Contains(stdout, "names no release setting") {
		t.Fatalf("item live = %q, code %d", stdout, code)
	}
}
