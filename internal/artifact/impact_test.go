package artifact

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The impact field as a short header writes it, on the changed line.
const impactHeader = "    impact:\n" +
	"        passages:\n" +
	"            - passage: p1.1\n" +
	"              answers:\n" +
	"                - document: queue\n" +
	"                  passage: p2.1\n" +
	"                  reason: dependent-weakened\n" +
	"                  why: The queue counts on one borrower.\n" +
	"                - item: yoyodyne-abc1\n" +
	"                  why: It builds the shelf and says nothing of lending.\n" +
	"        follows:\n" +
	"            - Two neighbours can borrow one tool.\n" +
	"        question:\n" +
	"            asks: May two neighbours hold one tool?\n" +
	"            reason: dependent-weakened\n" +
	"            unblocks: The work on the queue.\n"

func wantImpact() *Impact {
	return &Impact{
		Passages: []PassageImpact{{Passage: "p1.1", Answers: []ImpactAnswer{
			{Document: "queue", Passage: "p2.1", Reason: ImpactDependentWeakened, Why: "The queue counts on one borrower."},
			{Item: "yoyodyne-abc1", Why: "It builds the shelf and says nothing of lending."},
		}}},
		Follows:  []string{"Two neighbours can borrow one tool."},
		Question: &ImpactQuestion{Asks: "May two neighbours hold one tool?", Reason: ImpactDependentWeakened, Unblocks: "The work on the queue."},
	}
}

func requireImpact(t *testing.T, store Store, when string) {
	t.Helper()
	loaded := loadLending(t, store)
	header := headerOf(t, readFile(t, store, loaded.Path)) + "\n"
	changed, _ := loaded.ChangedRevision()
	if !strings.Contains(header, impactHeader) || !reflect.DeepEqual(changed.Impact, wantImpact()) {
		t.Errorf("%s: impact changed: %#v\n%s", when, changed.Impact, header)
	}
}

// A revision entry carrying the field is read, and written back as it was by
// every later write that keeps the entry: the fold of a long header, an
// approval, a placement, and the publication of one.
func TestARevisionEntryKeepsItsImpact(t *testing.T) {
	t.Parallel()

	entry := func(action, impact string) string {
		return "    - action: " + action + "\n      by: architect\n      at: 2026-08-17T12:00:00Z\n      reason: r\n" + impact
	}
	store, _ := outcomesStore(t, "revisions:\n"+entry("created", "")+entry("amended", "  "+strings.ReplaceAll(strings.TrimSuffix(impactHeader, "\n"), "\n", "\n  ")+"\n"))
	if _, err := store.Approve("lending", "approved in conversation", moment()); err != nil {
		t.Fatalf("Approve() error = %v", err)
	}
	requireImpact(t, store, "folded and approved")

	store, _ = outcomesStore(t, "revision: 1\nchanged:\n    action: amended\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\n"+impactHeader)
	built := BuiltProposed
	if _, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Built: &built, Reason: "placed"}, moment()); err != nil {
		t.Fatalf("Amend(built) error = %v", err)
	}
	requireImpact(t, store, "placed")
	confirmed, ok, err := store.PrepareConfirmation(domain.RoleArchitect, Write{Action: WriteRevise, ID: "lending", Body: outcomesBody, Built: BuiltPartly, Reason: "placed"},
		Policy{Designs: domain.ApprovalAutomatic}, "confirmed by the harness", moment())
	if err != nil || !ok {
		t.Fatalf("PrepareConfirmation() = %v, %v", ok, err)
	}
	write(t, store, designsHome+"/lending.md", confirmed.Content)
	requireImpact(t, store, "published")
}

// A write says what it affects, and the revision records it with each changed
// passage named by its identity. An entry for a passage the revision did not
// change is refused, and so is the field on a write that changes no text.
func TestARevisionRecordsTheAccountItsWriteGives(t *testing.T) {
	t.Parallel()

	store := lendingDecisions(t)
	const block = `{"documents":[{"action":"revise","id":"lending","body":"# Lending\n\n## Decision\n\n1. A tool is lent for ten days.\n2. A late tool costs a cake.\n3. A broken tool is mended by whoever broke it.\n","reason":"r",` +
		`"outcomes":[{"passage":"p0.1","outcome":"open","names":"architect"},{"passage":"decision/3","outcome":"open","names":"architect"}],` +
		`"impact":{"passages":[{"passage":"p0.1","answers":[{"item":"yoyodyne-abc1","why":"it holds"}]},{"passage":%q}],"follows":["Tools come back sooner."]}}]}`
	writes, err := DecodeWrites(fmt.Sprintf(block, "decision/3"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CheckWrite(domain.RoleArchitect, writes[0]); err != nil {
		t.Fatal(err)
	}
	confirmed, ok, err := store.PrepareConfirmation(domain.RoleArchitect, writes[0], Policy{Designs: domain.ApprovalAutomatic}, "confirmed by the harness", moment())
	if err != nil || !ok {
		t.Fatalf("PrepareConfirmation() = %v, %v; a revision with no question follows its kind's setting", ok, err)
	}
	write(t, store, designsHome+"/lending.md", confirmed.Content)
	changed, _ := loadLending(t, store).ChangedRevision()
	want := &Impact{Passages: []PassageImpact{{Passage: "p0.1", Answers: []ImpactAnswer{{Item: "yoyodyne-abc1", Why: "it holds"}}}, {Passage: "p1.1"}}, Follows: []string{"Tools come back sooner."}}
	if !reflect.DeepEqual(changed.Impact, want) {
		t.Fatalf("recorded %#v, want %#v", changed.Impact, want)
	}

	store = lendingDecisions(t)
	writes, err = DecodeWrites(fmt.Sprintf(block, "decision/2"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CheckWrite(domain.RoleArchitect, writes[0]); err == nil || !strings.Contains(err.Error(), "impact has an entry for decision/2, and this revision did not change") {
		t.Fatalf("CheckWrite() = %v", err)
	}
	retire := Write{Action: WriteRetire, ID: "lending", Reason: "r", Impact: &Impact{}}
	if err := retire.Validate(); err == nil || !strings.Contains(err.Error(), "refuses impact") {
		t.Fatalf("a retire with an account: %v", err)
	}
}

// lendingDecisions is a store holding one design with two agreed passages.
func lendingDecisions(t *testing.T) Store {
	t.Helper()
	store := newStore(t)
	store.KindHomes = map[Kind]string{KindDesign: designsHome}
	if _, err := store.Create(domain.RoleArchitect, Draft{ID: "lending", Kind: KindDesign, Title: "Lending", Directory: designsHome,
		Body: "# Lending\n\n## Decision\n\n1. A tool is lent for a week.\n2. A late tool costs a cake.\n", Reason: "first"}, moment()); err != nil {
		t.Fatal(err)
	}
	return store
}

// A revision with a question is confirmed by the operator's approval alone,
// whatever its kind's setting is, and one without follows the setting.
func TestARevisionWithAQuestionWaitsWhateverItsKindsSetting(t *testing.T) {
	t.Parallel()

	revision := Write{Action: WriteRevise, ID: "lending", Reason: "r", Body: "# Lending\n\n## Decision\n\n1. A tool is lent for ten days.\n2. A late tool costs a cake.\n",
		Outcomes: []PassageOutcome{{Passage: "p0.1", Outcome: OutcomeOpen, Names: "architect"}}, Impact: &Impact{Passages: []PassageImpact{{Passage: "p0.1"}}}}
	for _, setting := range []domain.ApprovalMode{domain.ApprovalAutomatic, domain.ApprovalHuman} {
		store := lendingDecisions(t)
		plain := revision
		if _, ok, err := store.PrepareConfirmation(domain.RoleArchitect, plain, Policy{Designs: setting}, "r", moment()); err != nil || ok != (setting == domain.ApprovalAutomatic) {
			t.Errorf("%s: no question: confirmed %v, %v", setting, ok, err)
		}
		asking := revision
		asking.Impact = &Impact{Passages: revision.Impact.Passages, Question: wantImpact().Question}
		if _, ok, err := store.PrepareConfirmation(domain.RoleArchitect, asking, Policy{Designs: setting}, "r", moment()); err != nil || ok {
			t.Errorf("%s: a question: confirmed %v, %v", setting, ok, err)
		}
		approved, err := store.PrepareApproval(domain.RoleArchitect, asking, "approved by the operator", moment())
		if err != nil || !strings.Contains(approved.Content, "May two neighbours hold one tool?") {
			t.Errorf("%s: approved: %v\n%s", setting, err, approved.Content)
		}
	}
}

// Every account a role writes is held to what it must say, each problem named.
func TestAnAccountThatSaysTooLittleOrTooMuchIsHandedBack(t *testing.T) {
	t.Parallel()

	const block = `{"documents":[{"action":"revise","id":"lending","body":"# Lending\n","reason":"r","intent":%q,"impact":{"passages":[{"passage":"p1.1","answers":[%s]}],"question":%s}}]}`
	const applies, asks = `{"item":"x","reason":"goals-admit"}`, `{"asks":"May it?","reason":"goals-admit","unblocks":"the work"}`
	if _, err := DecodeWrites(fmt.Sprintf(block, "fundamental", applies, asks)); err != nil {
		t.Fatalf("a whole account was refused: %v", err)
	}
	for name, test := range map[string]struct{ intent, answer, question, says string }{
		"a reason outside the four words": {"", `{"item":"x","reason":"too-big"}`, asks, `reason "too-big" must be one of`},
		"a reason with no question":       {"", applies, "null", `the reason "goals-admit" applies and has no question`},
		"no reason and no why":            {"", `{"item":"x"}`, "null", "must say in \"why\""},
		"a question with no reason":       {"", applies, `{"asks":"May it?","unblocks":"the work"}`, `question.reason ""`},
		"a question with no wording":      {"", applies, `{"reason":"goals-admit","unblocks":"the work"}`, "question.asks is required"},
		"a question unblocking nothing":   {"", applies, `{"asks":"May it?","reason":"goals-admit"}`, "question.unblocks is required"},
		"more than one question":          {"", applies, "[" + asks + "," + asks + "]", "asks more than one question"},
		"a question marked consistent":    {"consistent", applies, asks, "marked consistent with intent"},
	} {
		if _, err := DecodeWrites(fmt.Sprintf(block, test.intent, test.answer, test.question)); err == nil || !strings.Contains(err.Error(), test.says) {
			t.Errorf("%s: %v, want it to say %q", name, err, test.says)
		}
	}
}

// Each thing a change affects is answered once, however many changed passages
// share it. One passage with more than an account holds is answered for its
// first fifty and a line on the rest; several with that many are split.
func TestAnAccountAnswersForEverythingTheChangeAffects(t *testing.T) {
	t.Parallel()

	changed := func(id string, from, to int) AffectedPassage {
		passage := AffectedPassage{ChangedPassage: ChangedPassage{ID: id, Says: id + ", reworded"}}
		for n := from; n < to; n++ {
			passage.Dependents = append(passage.Dependents, ImpactDependent{Document: "rules", Passage: fmt.Sprintf("p0.%d", n), At: fmt.Sprintf("rules/%d", n), Says: fmt.Sprintf("rule %d", n)})
		}
		return passage
	}
	account := func(answers int, follows ...string) *Impact {
		entry := PassageImpact{Passage: "p1.1"}
		for n := range answers {
			entry.Answers = append(entry.Answers, ImpactAnswer{Document: "rules", Passage: fmt.Sprintf("rules/%d", n), Why: "it holds"})
		}
		return &Impact{Passages: []PassageImpact{entry, {Passage: "p1.2"}, {Passage: "p1.3"}}, Follows: follows}
	}
	shared := []AffectedPassage{changed("p1.1", 0, 1), changed("p1.2", 0, 1), changed("p1.3", 0, 1)}
	twice := account(1)
	twice.Passages[1].Answers = []ImpactAnswer{{Document: "rules", Passage: "p0.0", Why: "again"}}
	for name, test := range map[string]struct {
		account *Impact
		changed []AffectedPassage
		says    string
	}{
		"no account":                     {nil, shared[:1], "impact has no entry for these agreed passages, which this change edits in more than wording: p1.1, reworded"},
		"one answer for a shared one":    {account(1), shared, ""},
		"no answer for a shared one":     {account(0), shared, `does not answer for these 1, which this change affects: {"document":"rules","passage":"p0.0"}, rule 0`},
		"two answers for one":            {twice, shared, "answers 2 times"},
		"fifty of 51, and a line":        {account(50, "None applies to the rest: each names the count alone."), []AffectedPassage{changed("p1.1", 0, 51)}, ""},
		"fifty of 51, and no line":       {account(50), []AffectedPassage{changed("p1.1", 0, 51)}, `no line in "follows" for the 1`},
		"51 between several":             {account(50, "The rest hold."), []AffectedPassage{changed("p1.1", 0, 30), changed("p1.2", 25, 51)}, "split it into revisions"},
		"51 shared, one passage has all": {account(50, "The rest hold."), []AffectedPassage{changed("p1.1", 0, 51), changed("p1.2", 0, 20)}, ""},
	} {
		said := fmt.Sprint(test.account.AnswerProblems(test.changed))
		if test.says == "" && said != "[]" || !strings.Contains(said, test.says) {
			t.Errorf("%s: %s, want %q", name, said, test.says)
		}
	}
}

// A revision starts from the account of the proposed change it carries: its own
// answer is kept, what the proposer said of a passage left alone is not, and
// two different questions are refused.
func TestARevisionStartsFromTheAccountItCarries(t *testing.T) {
	t.Parallel()

	changed := []AffectedPassage{{ChangedPassage: ChangedPassage{ID: "p1.1", At: "rules/1"}, Dependents: []ImpactDependent{{Document: "rules", Passage: "p0.1", At: "rules/1"}, {Item: "yoyodyne-abc1"}}}}
	proposed := &Impact{Passages: []PassageImpact{{Passage: "rules/1", Answers: []ImpactAnswer{{Document: "rules", Passage: "rules/1", Why: "theirs"}, {Item: "yoyodyne-abc1", Why: "theirs"}}}, {Passage: "p9.9"}},
		Follows: []string{"It is shorter."}, Question: wantImpact().Question}
	own := &Impact{Passages: []PassageImpact{{Passage: "p1.1", Answers: []ImpactAnswer{{Document: "rules", Passage: "p0.1", Why: "ours"}}}}}
	joined, err := own.Carry(proposed, changed)
	want := &Impact{Passages: []PassageImpact{{Passage: "p1.1", Answers: []ImpactAnswer{{Document: "rules", Passage: "p0.1", Why: "ours"}, {Item: "yoyodyne-abc1", Why: "theirs"}}}},
		Follows: []string{"It is shorter."}, Question: wantImpact().Question}
	if err != nil || !reflect.DeepEqual(joined, want) {
		t.Fatalf("Carry() = %#v, %v", joined, err)
	}
	own.Question = &ImpactQuestion{Asks: "Something else?", Reason: ImpactGoalsAdmit, Unblocks: "x"}
	if _, err := own.Carry(proposed, changed); err == nil || !strings.Contains(err.Error(), "one at most") {
		t.Fatalf("two questions: %v", err)
	}
}

// An account outside its shape or size is refused, naming where it is wrong.
func TestAnUnusableImpactIsRefused(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("w", MaxReasonBytes+1)
	answers := func(count int) []PassageImpact {
		return []PassageImpact{{Passage: "p1.1", Answers: make([]ImpactAnswer, count)}}
	}
	full := answers(MaxImpactAnswers)
	for index := range full[0].Answers {
		full[0].Answers[index].Item = "yoyodyne-abc1"
	}
	if problems := (&Impact{Passages: full}).Problems(); len(problems) != 0 {
		t.Fatalf("an account at its bound was refused: %v", problems)
	}
	for want, account := range map[string]Impact{
		"passages[0].passage is required":               {Passages: []PassageImpact{{}}},
		"passages[0].answers[0] names no passage":       {Passages: answers(1)},
		`passages[0].answers[0].reason "other"`:         {Passages: []PassageImpact{{Passage: "p1.1", Answers: []ImpactAnswer{{Item: "x", Reason: "other"}}}}},
		"passages[0].answers[0].why is 1025 bytes":      {Passages: []PassageImpact{{Passage: "p1.1", Answers: []ImpactAnswer{{Item: "x", Why: long}}}}},
		"passages[0].answers[0].document is 1025 bytes": {Passages: []PassageImpact{{Passage: "p1.1", Answers: []ImpactAnswer{{Document: long}}}}},
		"answers for 51 passages and work items":        {Passages: answers(MaxImpactAnswers + 1)},
		"follows has 51 entries":                        {Follows: make([]string, MaxImpactAnswers+1)},
		"question.asks is required":                     {Question: &ImpactQuestion{Reason: ImpactGoalsAdmit}},
		`question.reason ""`:                            {Question: &ImpactQuestion{Asks: "May it?"}},
	} {
		if said := fmt.Sprint(account.Problems()); !strings.Contains(said, want) {
			t.Errorf("Problems() = %s, want it to say %s", said, want)
		}
	}
}
