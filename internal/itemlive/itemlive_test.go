package itemlive

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type fakeFacts struct {
	landed   bool
	recorded bool
	err      error
}

func (f fakeFacts) Landed(context.Context, string) (Landing, bool, error) {
	if !f.landed {
		return Landing{}, false, f.err
	}
	return Landing{Commit: "abc123", Branch: "main"}, true, f.err
}

func (f fakeFacts) PersonRecorded(id string) (runstate.HumanAct, bool, error) {
	if !f.recorded {
		return runstate.HumanAct{}, false, nil
	}
	return runstate.HumanAct{Subject: id, Gate: PersonStep, Person: "Mason", Statement: "saw it serving", RecordedAt: time.Now()}, true, nil
}

func checkSaying(outcome checks.LiveCheckOutcome, calls *int) LiveCheck {
	return func(_ context.Context, commit string) checks.LiveCheckResult {
		*calls++
		if commit != "abc123" {
			return checks.LiveCheckResult{Outcome: checks.LiveCheckFailed, Detail: "asked about " + commit}
		}
		return checks.LiveCheckResult{Outcome: outcome, Detail: "exit code 2"}
	}
}

// Every answer under each of the three settings, and a factory with no setting
// needing a person's record.
func TestEveryAnswerUnderEachSetting(t *testing.T) {
	t.Parallel()

	liveCheck := config.Release{By: config.ReleaseLiveCheck, LiveCheck: []string{"scripts/is-live"}}
	for name, test := range map[string]struct {
		release config.Release
		facts   fakeFacts
		check   checks.LiveCheckOutcome
		want    string
		says    string
		checked int
	}{
		"live check, not landed":    {release: liveCheck, want: runstate.LiveNotLanded},
		"live check, not yet":       {release: liveCheck, facts: fakeFacts{landed: true}, check: checks.LiveCheckNotYet, want: runstate.LiveLandedNotLive, checked: 1},
		"live check, live":          {release: liveCheck, facts: fakeFacts{landed: true}, check: checks.LiveCheckLive, want: runstate.LiveLive, checked: 1},
		"live check, failed":        {release: liveCheck, facts: fakeFacts{landed: true}, check: checks.LiveCheckFailed, want: runstate.LiveCheckFailed, says: "exit code 2", checked: 1},
		"person, not landed":        {release: config.Release{By: config.ReleasePerson}, facts: fakeFacts{recorded: true}, want: runstate.LiveNotLanded},
		"person, not recorded":      {release: config.Release{By: config.ReleasePerson}, facts: fakeFacts{landed: true}, want: runstate.LiveLandedNotLive, says: "yoyo gate record live --for item-1"},
		"person, recorded":          {release: config.Release{By: config.ReleasePerson}, facts: fakeFacts{landed: true, recorded: true}, want: runstate.LiveLive, says: "Mason recorded it live"},
		"merged, not landed":        {release: config.Release{By: config.ReleaseMerged}, want: runstate.LiveNotLanded},
		"merged, landed":            {release: config.Release{By: config.ReleaseMerged}, facts: fakeFacts{landed: true}, want: runstate.LiveLive},
		"no setting, not landed":    {want: runstate.LiveNotLanded},
		"no setting, landed":        {facts: fakeFacts{landed: true}, want: runstate.LiveLandedNotLive, says: "needs a person to record"},
		"no setting, recorded live": {facts: fakeFacts{landed: true, recorded: true}, want: runstate.LiveLive},
	} {
		calls := 0
		answer, err := Judge(context.Background(), test.release, "item-1", test.facts, checkSaying(test.check, &calls), time.Now())
		if err != nil {
			t.Errorf("%s: Judge() error = %v", name, err)
			continue
		}
		if answer.Answer != test.want || !strings.Contains(answer.Detail, test.says) || calls != test.checked {
			t.Errorf("%s: answer = %#v after %d checks, want %s saying %q after %d", name, answer, calls, test.want, test.says, test.checked)
		}
		if landed := test.want != runstate.LiveNotLanded; landed != (answer.Commit == "abc123") || answer.JudgedAt.IsZero() {
			t.Errorf("%s: commit %q judged at %s", name, answer.Commit, answer.JudgedAt)
		}
	}
}

// A landing that cannot be read is no answer, so nothing waiting on the item is
// let go on a guess.
func TestAnUnreadableLandingIsNoAnswer(t *testing.T) {
	t.Parallel()

	_, err := Judge(context.Background(), config.Release{By: config.ReleaseMerged}, "item-1", fakeFacts{err: errors.New("the repository is gone")}, nil, time.Now())
	if err == nil || !strings.Contains(err.Error(), "the repository is gone") {
		t.Fatalf("Judge() error = %v", err)
	}
}

func TestTheKeptSettingNamesTheCommand(t *testing.T) {
	t.Parallel()

	if got := Setting(config.Release{}); got != config.ReleasePerson {
		t.Fatalf("Setting() with none = %q", got)
	}
	if got := Setting(config.Release{By: config.ReleaseLiveCheck, LiveCheck: []string{"a", "b"}}); got != "live_check: a b" {
		t.Fatalf("Setting() = %q", got)
	}
}
