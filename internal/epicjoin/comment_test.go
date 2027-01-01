package epicjoin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

func changeRequest() Comment {
	return Comment{Member: member, PullRequest: 7, ID: "PRR_1", Author: "a-person", Body: "Handle the empty list too.", At: namedAt.Add(time.Hour)}
}

func (b *bench) judgeComment(comment Comment) (Verdict, error) {
	b.t.Helper()
	return b.joiner().JudgeComment(context.Background(), comment)
}

func (b *bench) commentQuestions() []report.Report {
	b.t.Helper()
	listed, err := b.reports().List()
	b.must(err)
	var questions []report.Report
	for _, reported := range listed {
		if strings.HasPrefix(reported.RunID, "epic-comment:") {
			questions = append(questions, reported)
		}
	}
	return questions
}

// The forge's identifier is written before the judgment is reserved, and the same
// comment read again, by a process that has just started, makes no second call.
func TestAChangeRequestIsJudgedOnceBeforeItsRepair(t *testing.T) {
	t.Parallel()
	for answer, want := range map[string]Verdict{"inside": Repair, "outside": AskedAboutScope, "cannot tell": AskedAboutScope} {
		t.Run(answer, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			b.says(answer)
			for range 3 {
				verdict, err := b.judgeComment(changeRequest())
				if err != nil || verdict != want {
					t.Fatalf("the verdict is %v, %v; want %v", verdict, err, want)
				}
			}
			if len(b.requests) != 1 || !strings.Contains(b.requests[0].Prompt, "Handle the empty list too.") || !strings.Contains(b.requests[0].Prompt, "as it read when named") {
				t.Fatalf("%d calls were made: %+v", len(b.requests), b.requests)
			}
			entry := b.entry()
			kept, found := entry.Comment("PRR_1")
			reserved, made := entry.Reservation(kept.Judgment)
			if !found || kept.Member != member || kept.PullRequest != 7 || kept.Outcome == nil || !made || kept.Judgment != b.requests[0].ID || !reserved.At.After(kept.At.Add(-1)) {
				t.Fatalf("the comment is kept as %+v, its judgment reserved as %+v", kept, reserved)
			}
			questions := b.commentQuestions()
			if want == Repair && len(questions) != 0 {
				t.Errorf("a comment judged inside filed %+v", questions)
			}
			if want == AskedAboutScope && (len(questions) != 1 || questions[0].ID != kept.Question || questions[0].For != domain.RoleProductManager ||
				questions[0].DuringEpic != epic || !strings.Contains(questions[0].Message, "No repair was started")) {
				t.Errorf("the questions are %+v, want one to the Lead Product Manager naming %s", questions, kept.Question)
			}
		})
	}
}

// A stop between writing the comment and the call, and one between the call and
// writing its answer, both make one call.
func TestAJudgmentStoppedPartWayIsLookedUpAndNotSentAgain(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.unread = os.ErrPermission // the call is reserved and refused before it is sent
	if verdict, _ := b.judgeComment(changeRequest()); verdict != Later || len(b.requests) != 0 {
		t.Fatalf("the verdict is %v after %d calls, want later and none", verdict, len(b.requests))
	}
	b.unread = nil
	if verdict, err := b.judgeComment(changeRequest()); verdict != Repair || err != nil || len(b.requests) != 1 {
		t.Fatalf("the verdict is %v, %v after %d calls", verdict, err, len(b.requests))
	}
}

// A comment on an item in no open epic, or with epic mode off, is not judged:
// nothing is called and nothing is kept.
func TestACommentOutsideTheNamedEpicsIsNotJudged(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	outside := changeRequest()
	outside.Member = "yoyodyne-outside"
	if verdict, err := b.judgeComment(outside); verdict != NotJudged || err != nil {
		t.Errorf("an item outside is %v, %v", verdict, err)
	}
	_, err := b.operator().TurnOff()
	b.must(err)
	if verdict, err := b.judgeComment(changeRequest()); verdict != NotJudged || err != nil {
		t.Errorf("with epic mode off it is %v, %v", verdict, err)
	}
	if len(b.requests) != 0 || len(b.entry().Comments) != 0 {
		t.Errorf("%d calls were made and %+v kept", len(b.requests), b.entry().Comments)
	}
}

// With the naming ended, or its progress unreadable, no call is made and nothing
// is kept, with epic mode on and off.
func TestACommentIsNotJudgedForANamingEndedOrUnreadable(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"ended", "unreadable"} {
		for _, off := range []bool{false, true} {
			b := newBench(t)
			progress := filepath.Join(home.ProductDirectory(b.root, product), "epic-progress.json")
			switch how {
			case "ended":
				_, err := b.operator().End(epic, "", b.now)
				b.must(err)
			case "unreadable":
				b.must(os.WriteFile(progress, []byte("{"), 0o600))
			}
			if off {
				_, err := b.operator().TurnOff()
				b.must(err)
			}
			verdict, _ := b.judgeComment(changeRequest())
			if how == "unreadable" && !off && verdict != Later || verdict == Repair || verdict == AskedAboutScope {
				t.Errorf("%s, epic mode off %t: the verdict is %v", how, off, verdict)
			}
			content, err := os.ReadFile(progress)
			if len(b.requests) != 0 || how == "ended" && !os.IsNotExist(err) || how == "unreadable" && string(content) != "{" {
				t.Errorf("%s, epic mode off %t: %d calls were made and the progress reads %q, %v", how, off, len(b.requests), content, err)
			}
		}
	}
}

// What the judging session answers is kept with the epic's progress, and an
// answer of outside starts nothing that names the repair.
func TestACommentKeptInsideSaysWhatBecameOfIt(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	_, err := b.judgeComment(changeRequest())
	b.must(err)
	kept, _ := b.entry().Comment("PRR_1")
	if kept.Outcome.Answer != epicprogress.AnswerInside || !strings.Contains(kept.Became, "pull request #7") {
		t.Errorf("it is kept as %+v", kept)
	}
}

func TestAnAnswerAboutACommentThatCannotBeReadIsCannotTell(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{"yes", `{"answer":"yes","why":"it does"}`, `{"answer":"inside"}`} {
		b := newBench(t)
		b.answer = answer
		if verdict, err := b.judgeComment(changeRequest()); verdict != AskedAboutScope || err != nil {
			t.Errorf("%s: the verdict is %v, %v", answer, verdict, err)
		}
		if kept, _ := b.entry().Comment("PRR_1"); kept.Outcome == nil || kept.Outcome.Answer != epicprogress.AnswerCannotTell {
			t.Errorf("%s: it is kept as %+v", answer, kept.Outcome)
		}
	}
}

func TestTheJudgingSessionIsGivenTheCopyAndWhatWasTakenOut(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.items = append(b.items, beads.WorkItem{ID: epic, Status: "open", Description: "edited since"}, beads.WorkItem{ID: "yoyodyne-ep.2", Title: "The one taken out", Status: "open"})
	_, err := b.operator().Remove(epic, "yoyodyne-ep.2", "we do not need the second part", b.now)
	b.must(err)
	_, err = b.judgeComment(changeRequest())
	b.must(err)
	asked := b.requests[0]
	for _, want := range []string{"as it read when named", "yoyodyne-ep.2", "The one taken out", "we do not need the second part"} {
		if !strings.Contains(asked.Prompt, want) {
			t.Errorf("the prompt does not say %q:\n%s", want, asked.Prompt)
		}
	}
	if strings.Contains(asked.Prompt, "edited since") || !asked.Permission.Granted() {
		t.Error("it was given the description as it reads now, or nothing permitted the call")
	}
}

// cutOff stops the process at a step of the one call.
type cutOff struct {
	Log
	at execution.EventType
}

func (c cutOff) AppendEvent(event execution.Event) error {
	if event.Type == c.at && event.Source == source {
		return errors.New("the process stopped")
	}
	return c.Log.AppendEvent(event)
}

func TestACommentsCallIsLookedUpAfterARestartBeforeItIsMadeAgain(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		at          execution.EventType
		sent, calls int
		verdict     Verdict
	}{
		"reserved and never sent":           {at: execution.EventReviewStarted, sent: 0, calls: 1, verdict: Repair},
		"sent and nothing shows the answer": {at: execution.EventReviewCompleted, sent: 1, calls: 1, verdict: Later},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			stopped := b.joiner()
			stopped.Log = cutOff{stopped.Log, test.at}
			if verdict, err := stopped.JudgeComment(context.Background(), changeRequest()); verdict != Later || err == nil || len(b.requests) != test.sent {
				t.Fatalf("stopped, the verdict is %v, %v after %d calls", verdict, err, len(b.requests))
			}
			for range 2 {
				if verdict, err := b.judgeComment(changeRequest()); verdict != test.verdict || len(b.requests) != test.calls {
					t.Errorf("the verdict is %v, %v after %d calls; want %v after %d", verdict, err, len(b.requests), test.verdict, test.calls)
				}
			}
		})
	}
}

// A session that did not complete answered nothing. After several the development
// manager decides. A refusal costs nothing, so a long one never uses up what may fail.
func TestASessionThatFailedIsNotAnAnswerAndARefusalIsNotAFailure(t *testing.T) {
	t.Parallel()
	ended := func(status execution.ProcessStatus) backend.RunResult {
		return backend.RunResult{IsError: true, SessionID: "session-x", Process: execution.ProcessResult{Status: status}}
	}
	for name, test := range map[string]struct {
		result backend.RunResult
		err    error
		counts bool
	}{
		"stalled":           {result: ended(execution.ProcessStalled), counts: true},
		"timed out":         {result: ended(execution.ProcessTimedOut), counts: true},
		"model unavailable": {result: backend.RunResult{IsError: true, SessionID: "session-x", ModelUnavailable: &backend.ModelUnavailable{}}, counts: true},
		"process failed":    {result: backend.RunResult{SessionID: "session-x"}, err: errors.New("exit status 1"), counts: true},
		"refused":           {result: backend.RunResult{UsageLimit: &backend.UsageLimit{}, IsError: true, SessionID: "session-x"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			fails := func(times int) {
				t.Helper()
				b.failed, b.err = &test.result, test.err
				for range times {
					if verdict, err := b.judgeComment(changeRequest()); verdict != Later || err == nil {
						t.Fatalf("a session that failed answers %v, %v", verdict, err)
					}
				}
				b.failed, b.err = nil, nil
			}
			fails(maxFailures - 1)
			again := newBench(t)
			fails(4)
			verdict, err := b.judgeComment(changeRequest())
			kept, _ := b.entry().Comment("PRR_1")
			reserved, _ := b.entry().Reservation(kept.Judgment)
			if !test.counts {
				if verdict != Repair || err != nil || len(b.requests) != maxFailures+4 || b.requests[0].ID != kept.Judgment || b.requests[1].LastSequence <= b.requests[0].LastSequence {
					t.Errorf("after refusals the verdict is %v, %v over %d calls", verdict, err, len(b.requests))
				}
				return
			}
			if verdict != Later || len(b.requests) != maxFailures || kept.Outcome != nil || reserved.Result == nil || !reserved.Result.Unknown || reserved.Result.Says != "6 sessions ended without answering" {
				t.Errorf("the verdict is %v after %d calls, and the reservation %+v", verdict, len(b.requests), reserved.Result)
			}
			// One failure is made again and answers.
			b = again
			fails(1)
			if verdict, err := b.judgeComment(changeRequest()); verdict != Repair || err != nil || len(b.requests) != 2 {
				t.Errorf("made again, the verdict is %v, %v after %d calls", verdict, err, len(b.requests))
			}
		})
	}
}
