package exchange

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The role that asked closes an answered question from a conversation of its
// own, which need not be the one it asked from, and the reason it gives is the
// record of how it ended. The role that answered cannot close it.
func TestTheAskerClosesAnAnsweredQuestionFromItsOwnConversation(t *testing.T) {
	t.Parallel()

	store := &memoryExchanges{}
	conductor := newTestConductor(store, &scriptedVoice{answers: []string{"Both describe it."}}, nil, 10)
	asked, err := conductor.Put(context.Background(), Ask{Role: domain.RoleDevelopmentManager, Question: "do the proposals for yoyodyne-ihd7.7 describe what will be built?"},
		Party{Role: domain.RoleArchitect, Conversation: "chat-pass"})
	if err != nil || asked.AwaitsAnswer() {
		t.Fatalf("Put() = %+v, %v; want an answered question", asked, err)
	}

	if _, err := conductor.Put(context.Background(), Ask{Exchange: asked.ID, Settled: "settled: both landed"},
		Party{Role: domain.RoleDevelopmentManager, Conversation: "chat-dm"}); err == nil {
		t.Fatal("the role that answered closed the question")
	}
	closed, err := conductor.Put(context.Background(), Ask{Exchange: asked.ID, Settled: "both proposals describe it; nothing more to ask"},
		Party{Role: domain.RoleArchitect, Conversation: "chat-later"})
	if err != nil {
		t.Fatalf("Put() closing = %v", err)
	}
	if closed.Open() || closed.Outcome != OutcomeResolved || closed.Settled != "both proposals describe it; nothing more to ask" {
		t.Fatalf("closed = %+v, want it closed with the asker's reason", closed)
	}
}

// A question holds work only while it waits for its answer, read now or as it
// stood at a moment.
func TestAQuestionAwaitsAnAnswerOnlyUntilOneComesBack(t *testing.T) {
	t.Parallel()

	thread := open("exchange-"+strings.Repeat("a", 32), 3)
	if !thread.AwaitsAnswer() {
		t.Error("an exchange with no round taken yet awaits nothing")
	}
	thread.Rounds = []Round{asked(1, "yoyo pid 1")}
	if !thread.AwaitsAnswer() {
		t.Error("a round being taken awaits nothing")
	}
	thread.Rounds = []Round{answered(1, "", "the provider failed")}
	if !thread.AwaitsAnswer() {
		t.Error("a failed round counts as an answer")
	}
	thread.Rounds = []Round{answered(1, "yes", "")}
	if thread.AwaitsAnswer() {
		t.Error("an answered round still awaits an answer")
	}
	answeredAt := *thread.Rounds[0].AnsweredAt
	if !thread.AwaitsAnswerAt(answeredAt.Add(-time.Second)) || thread.AwaitsAnswerAt(answeredAt) {
		t.Error("AwaitsAnswerAt does not read when the answer came back")
	}
	if thread.AwaitsAnswerAt(thread.OpenedAt.Add(-time.Minute)) {
		t.Error("a question awaited an answer before it was asked")
	}
	thread.Rounds = append(thread.Rounds, asked(2, "yoyo pid 1"))
	if !thread.AwaitsAnswer() || thread.AwaitsAnswerAt(thread.Rounds[1].AskedAt.Add(-time.Second)) {
		t.Error("a further question does not await its own answer from when it was asked")
	}
	closedAt := thread.Rounds[1].AskedAt.Add(time.Minute)
	thread.Outcome, thread.ClosedAt = OutcomeResolved, &closedAt
	if thread.AwaitsAnswer() || thread.AwaitsAnswerAt(closedAt) {
		t.Error("a closed exchange awaits an answer")
	}
}

// A round comes back to the asker once it has an answer or a failure; one still
// being taken, or none taken, has not, and a closed exchange has nothing to come
// back.
func TestARoundComesBackAnsweredOrFailed(t *testing.T) {
	t.Parallel()

	thread := open("exchange-"+strings.Repeat("a", 32), 3)
	if _, back := thread.CameBack(); back {
		t.Error("an exchange with no round taken came back")
	}
	thread.Rounds = []Round{asked(1, "yoyo pid 1")}
	if _, back := thread.CameBack(); back {
		t.Error("a round being taken came back")
	}
	thread.Rounds = []Round{answered(1, "", "the development manager reported failure: cancelled")}
	if round, back := thread.CameBack(); !back || round.Problem == "" {
		t.Errorf("CameBack() = %+v, %v; want the failed round back", round, back)
	}
	thread.Rounds = []Round{answered(1, "yes", "")}
	if round, back := thread.CameBack(); !back || round.Answer != "yes" {
		t.Errorf("CameBack() = %+v, %v; want the answered round back", round, back)
	}
	closedAt := time.Now()
	thread.Outcome, thread.ClosedAt = OutcomeResolved, &closedAt
	if _, back := thread.CameBack(); back {
		t.Error("a closed exchange came back")
	}
	if _, settled := thread.SettledByItems([]string{"yoyodyne"}, map[string]string{}); settled {
		t.Error("a closed exchange is settled again by its items")
	}
}

// The work items an exchange names are found in every round's question and in
// the work items any round rests on, each once.
func TestAnExchangeNamesTheWorkItemsItsQuestionsAndRecordsName(t *testing.T) {
	t.Parallel()

	thread := open("exchange-"+strings.Repeat("a", 32), 3)
	thread.Question = "do yoyodyne-ihd7.7 and yoyodyne-ihd7.5.1. describe it, unlike yoyodyne-ihd70 or other-ab1?"
	thread.Refers = []Reference{{What: string(EvidenceWorkItem), ID: "yoyodyne-jrmy"}, {What: string(EvidenceDocument), ID: "yoyodyne-design"}}
	thread.Rounds = []Round{{Number: 1, Question: thread.Question}, {Number: 2, Question: "and yoyodyne-ihd7.7,yoyodyne-q2l (not yoyodyne-zz9_x)?"}}
	got := thread.NamedItems("yoyodyne")
	want := []string{"yoyodyne-jrmy", "yoyodyne-ihd7.7", "yoyodyne-ihd7.5.1", "yoyodyne-ihd70", "yoyodyne-q2l"}
	if !slices.Equal(got, want) {
		t.Errorf("NamedItems() = %q, want %q", got, want)
	}
	if got := thread.NamedItems(); !slices.Equal(got, []string{"yoyodyne-jrmy"}) {
		t.Errorf("NamedItems() with no prefix = %q, want only the work item it rests on", got)
	}
}

// An open exchange every work item of which is closed is settled by the
// survey; one naming an item still open, one the tracker was not asked about, or
// one naming no work item at all is not, and a word shaped like an id is no item.
func TestAnExchangeWhoseEveryItemIsClosedIsSettled(t *testing.T) {
	t.Parallel()

	finished := open("exchange-"+strings.Repeat("a", 32), 3)
	finished.Question = "is yoyodyne-ab1 a yoyodyne-specific change?"
	finished.Rounds = []Round{answered(1, "yes", "")}
	stillOpen := open("exchange-"+strings.Repeat("b", 32), 3)
	stillOpen.Question = "is yoyodyne-ab1 enough without yoyodyne-cd2?"
	stillOpen.Rounds = []Round{answered(1, "no", "")}
	unasked := open("exchange-"+strings.Repeat("c", 32), 3)
	unasked.Question = "and yoyodyne-ef3?"
	unasked.Rounds = []Round{answered(1, "maybe", "")}
	none := open("exchange-"+strings.Repeat("d", 32), 3)
	none.Rounds = []Round{answered(1, "nothing", "")}
	items := map[string]string{"yoyodyne-ab1": ItemClosed, "yoyodyne-cd2": "open", "yoyodyne-specific": ""}

	plan := Survey(State{Exchanges: []Exchange{finished, stillOpen, unasked, none}, Prefixes: []string{"yoyodyne"}, Items: items})
	if len(plan.Settle) != 1 || plan.Settle[0].ExchangeID != finished.ID || !slices.Equal(plan.Settle[0].Items, []string{"yoyodyne-ab1"}) {
		t.Fatalf("Settle = %+v, want only the finished question, naming its item", plan.Settle)
	}
	if slices.ContainsFunc(plan.Deliver, func(d Delivery) bool { return d.ExchangeID == finished.ID }) {
		t.Error("a settled exchange is also offered for another round")
	}
	if plan := Survey(State{Exchanges: []Exchange{finished}, Prefixes: []string{"yoyodyne"}}); len(plan.Settle) != 0 {
		t.Errorf("Settle = %+v, want nothing settled with no tracker read", plan.Settle)
	}

	store := &memoryExchanges{}
	conductor := newTestConductor(store, nil, nil, 10)
	closed, err := conductor.SettleItemsClosed(finished, plan.Settle[0].Items)
	if err != nil {
		t.Fatalf("SettleItemsClosed() = %v", err)
	}
	if closed.Open() || closed.Outcome != OutcomeResolved || !strings.Contains(closed.Settled, "yoyodyne-ab1") || !strings.Contains(closed.Settled, "not by the asker") {
		t.Errorf("closed = %+v, want it settled saying why", closed)
	}
	if err := closed.Validate(); err != nil {
		t.Errorf("Validate() = %v", err)
	}
	if _, err := conductor.SettleItemsClosed(closed, plan.Settle[0].Items); err == nil {
		t.Error("a closed exchange was closed again")
	}
	many := make([]string, 400)
	for i := range many {
		many[i] = "yoyodyne-" + strings.Repeat("x", 12)
	}
	if said := ItemsClosedSettled(many); len(said) > MaxSettledBytes || !strings.Contains(said, "400") {
		t.Errorf("ItemsClosedSettled() = %d bytes, want it bounded and counting the items", len(said))
	}
}
