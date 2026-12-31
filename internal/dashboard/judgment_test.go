package dashboard

import (
	"net/http"
	"strings"
	"testing"
)

const judgmentOf = `{"judgment":{"document":"sample-goals","entry":"reads clearly","changed":3,"holds":false,"words":"The notice says the wrong day."}}`

func TestThePersonsJudgmentOfAPassageIsTheirsAndCarriesTheirWords(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	response, body := w.act(decidePath, judgmentOf, bearer(ownerToken))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", response.StatusCode, body)
	}
	if answer := answerOf(t, body); !answer.Decided || answer.Person != "mason" || answer.Decision != "sample-goals" || !strings.Contains(answer.Done, "reads clearly") {
		t.Fatalf("answered %+v", answer)
	}
	actor.mu.Lock()
	defer actor.mu.Unlock()
	if len(actor.judged) != 1 || len(actor.decided)+len(actor.asked) != 0 {
		t.Fatalf("judged %+v, decided %q, asked %q", actor.judged, actor.decided, actor.asked)
	}
	if got := actor.judged[0]; got.Person != "mason" || got.Holds || got.Changed == nil || *got.Changed != 3 || got.Words != "The notice says the wrong day." {
		t.Fatalf("judged %+v", got)
	}
}

func TestAJudgmentIsRefusedFromAnyoneElseAndWhereItSaysTooLittle(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	for _, each := range []struct {
		name, path, body, token string
		status                  int
		says                    string
	}{
		{"the shared token", decidePath, judgmentOf, w.server.Token(), http.StatusForbidden, "needs your own dashboard token"},
		{"a person without the grant", decidePath, judgmentOf, readerToken, http.StatusForbidden, "recording whether a passage holds needs it"},
		{"at the ask address", askPath, judgmentOf, ownerToken, http.StatusBadRequest, "is judged at"},
		{"beside a verdict", decidePath, strings.Replace(judgmentOf, `{"judgment"`, `{"verdict":"approve","judgment"`, 1), ownerToken, http.StatusBadRequest, "nothing else"},
		{"no revision", decidePath, strings.Replace(judgmentOf, `"changed":3,`, "", 1), ownerToken, http.StatusBadRequest, "the revision"},
		{"no answer", decidePath, strings.Replace(judgmentOf, `"holds":false,`, "", 1), ownerToken, http.StatusBadRequest, "holds or does not"},
		{"no words", decidePath, strings.Replace(judgmentOf, "The notice says the wrong day.", " ", 1), ownerToken, http.StatusBadRequest, "in your own words"},
		{"no entry", decidePath, strings.Replace(judgmentOf, "reads clearly", "", 1), ownerToken, http.StatusBadRequest, "names the evidence entry"},
		{"an entry that is gone", decidePath, strings.Replace(judgmentOf, "reads clearly", "gone", 1), ownerToken, http.StatusConflict, "was not recorded: the document names no such evidence"},
	} {
		response, body := w.act(each.path, each.body, bearer(each.token))
		if response.StatusCode != each.status || !strings.Contains(body, each.says) {
			t.Errorf("%s: %d %s, want %d saying %q", each.name, response.StatusCode, body, each.status, each.says)
		}
	}
	actor.nothingDone(t)
}
