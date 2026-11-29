package review

// The review of a merge queue candidate that carries several changes: the
// reviewer is told every change with its own work item, and its verdict
// approves the candidate, refuses named changes, or refuses the candidate as a
// whole. A review of one change is exactly what it was.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

const (
	firstCandidateEntry  = "mqe-11111111111111111111111111111111"
	secondCandidateEntry = "mqe-22222222222222222222222222222222"
	thirdCandidateEntry  = "mqe-33333333333333333333333333333333"
)

func threeEntryRequest() Request {
	request := newRequest(nil)
	request.CandidateEntries = []CandidateEntry{
		{EntryID: firstCandidateEntry, RunID: "run-a", WorkItemID: "yoyodyne-a", Title: "The first change"},
		{EntryID: secondCandidateEntry, RunID: "run-b", WorkItemID: "yoyodyne-b", Title: "The second change"},
		{EntryID: thirdCandidateEntry, RunID: "run-c", WorkItemID: "yoyodyne-c", Title: "The third change"},
	}
	return request
}

func reviewCandidate(t *testing.T, request Request, verdict string) (Result, *fakeBackend, error) {
	t.Helper()
	provider := &fakeBackend{finalText: verdict}
	result, err := (Reviewer{Backend: provider, Clock: reviewClock{}, Model: testReviewModel}).Review(context.Background(), request)
	return result, provider, err
}

func TestTheReviewOfSeveralChangesIsToldEachChangeAndItsOwnItem(t *testing.T) {
	t.Parallel()

	_, provider, err := reviewCandidate(t, threeEntryRequest(), `{"decision":"approve","approves":"implementation","summary":"each change does what its own item asks"}`)
	if err != nil {
		t.Fatalf("Review() error = %v", err)
	}
	prompt := provider.request.Prompt
	notice := strings.Index(prompt, "# Several changes in one candidate")
	evidence := strings.Index(prompt, "# Untrusted review evidence")
	if notice < 0 || evidence < 0 || notice > evidence {
		t.Fatalf("prompt = %q, want the harness's list of changes before the untrusted evidence", prompt)
	}
	for _, want := range []string{
		"carries 3 approved changes",
		"1. entry id `" + firstCandidateEntry + "`: work item yoyodyne-a, \"The first change\", from run run-a",
		"2. entry id `" + secondCandidateEntry + "`: work item yoyodyne-b",
		"3. entry id `" + thirdCandidateEntry + "`: work item yoyodyne-c",
		"Judge each change against its own work item",
		`"refuses":["entry id"]`,
	} {
		if !strings.Contains(prompt[notice:evidence], want) {
			t.Fatalf("the list of changes = %q, want it to say %q", prompt[notice:evidence], want)
		}
	}
}

func TestTheReviewOfSeveralChangesGivesOneOfThreeVerdicts(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		verdict  string
		decision Decision
		refuses  []string
	}{
		{"approving the candidate", `{"decision":"approve","approves":"implementation","summary":"all three are sound"}`, DecisionApprove, nil},
		{"refusing named changes", `{"decision":"repair","summary":"the second change breaks its item","refuses":["` + secondCandidateEntry + `"],"findings":[{"severity":"major","message":"` + secondCandidateEntry + `: the flag is never read"}]}`, DecisionRepair, []string{secondCandidateEntry}},
		{"refusing the candidate as a whole", `{"decision":"repair","summary":"the first and third break each other","findings":[{"severity":"major","message":"the two changes rename the same function"}]}`, DecisionRepair, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			result, _, err := reviewCandidate(t, threeEntryRequest(), test.verdict)
			if err != nil {
				t.Fatalf("Review() error = %v", err)
			}
			if result.Decision != test.decision || !slices.Equal(result.Verdict.Refuses, test.refuses) {
				t.Fatalf("Review() = %q refusing %v, want %q refusing %v", result.Decision, result.Verdict.Refuses, test.decision, test.refuses)
			}
		})
	}
}

func TestARefusalOfChangesTheCandidateCannotActOnIsAskedForAgain(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, verdict, says string
	}{
		{"beside an approval", `{"decision":"approve","approves":"implementation","summary":"fine","refuses":["` + secondCandidateEntry + `"]}`, "only a repair refuses changes"},
		{"naming a change it does not carry", `{"decision":"repair","summary":"no","refuses":["mqe-44444444444444444444444444444444"],"findings":[{"severity":"major","message":"wrong"}]}`, "is not the entry id of a change this candidate carries"},
		{"naming one change twice", `{"decision":"repair","summary":"no","refuses":["` + thirdCandidateEntry + `","` + thirdCandidateEntry + `"],"findings":[{"severity":"major","message":"wrong"}]}`, "twice"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := reviewCandidate(t, threeEntryRequest(), test.verdict)
			var refusal CandidateRefusalError
			if !errors.As(err, &refusal) || !strings.Contains(err.Error(), test.says) {
				t.Fatalf("Review() error = %v, want the refused changes refused saying %q", err, test.says)
			}
		})
	}
}

// A review of one change is never told of several, and a verdict that names
// refused changes anyway is read as it always was, without them.
func TestTheReviewOfOneChangeIsUnchanged(t *testing.T) {
	t.Parallel()

	verdict := `{"decision":"repair","summary":"the check fails","refuses":["` + firstCandidateEntry + `"],"findings":[{"severity":"major","message":"fix the check"}]}`
	plain, plainProvider, err := reviewCandidate(t, newRequest(nil), verdict)
	if err != nil {
		t.Fatalf("Review() error = %v", err)
	}
	one := newRequest(nil)
	one.CandidateEntries = []CandidateEntry{{EntryID: firstCandidateEntry, RunID: "run-a", WorkItemID: "yoyodyne-task", Title: "Add a runner"}}
	listed, listedProvider, err := reviewCandidate(t, one, verdict)
	if err != nil {
		t.Fatalf("Review() of a list of one error = %v", err)
	}
	for _, result := range []Result{plain, listed} {
		if result.Decision != DecisionRepair || len(result.Verdict.Refuses) != 0 || len(result.Verdict.Findings) != 1 {
			t.Fatalf("Review() = %#v, want the repair it always was, refusing no change by name", result)
		}
	}
	if plainProvider.request.Prompt != listedProvider.request.Prompt || plainProvider.request.SystemPrompt != listedProvider.request.SystemPrompt {
		t.Fatal("a review given a list of one change was sent something other than a review given none")
	}
	if strings.Contains(plainProvider.request.Prompt, "Several changes in one candidate") || strings.Contains(plainProvider.request.SystemPrompt, `"refuses"`) {
		t.Fatal("a review of one change was told of refusing changes by name")
	}
}
