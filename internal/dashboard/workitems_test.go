package dashboard

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

func placedStanding(at time.Time, unfinished, finished int) readmodel.Standing {
	list := &readmodel.WorkItemList{ObservedAt: at, Total: unfinished + finished, States: readmodel.WorkItemStates(), Steps: readmodel.WorkItemSteps(), WithFinished: true}
	for number := range unfinished + finished {
		row := readmodel.WorkItemRow{ID: fmt.Sprintf("example-%d", number), Title: "An item <script>", State: readmodel.WorkItemReady, Detail: readmodel.DetailNoSlot}
		if number >= unfinished {
			row.State, row.Detail = readmodel.WorkItemMerged, readmodel.DetailMerged
		}
		list.Items = append(list.Items, row)
	}
	list.Publishing = []readmodel.DocumentPublishing{{RunID: "run-1", ID: "example-guide", Title: "Example guide", NoPage: "not on the main branch yet", Step: "In review", Since: &at}}
	return readmodel.Standing{ObservedAt: at, WorkItems: list}
}

type workItemsAnswer struct {
	readmodel.WorkItemList
	Snapshot SnapshotAge `json:"snapshot"`
}

func TestTheWorkItemsAreServedOnlyToTheToken(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: placedStanding(time.Now(), 3, 4)})

	if _, main := w.get("/", nil); strings.Count(main, `<a class="page-link" href="#work-items">`) != 1 || strings.Contains(main, "example-") {
		t.Fatal("the main page before a token does not carry one link to its work items, or carries the items themselves")
	}
	if response, body := w.get("/api/work-items", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "example-") {
		t.Fatalf("the work items without the token: %d %s", response.StatusCode, body)
	}
	for query, want := range map[string]int{"": 3, "?finished=1": 7} {
		response, body := w.get("/api/work-items"+query, bearer(w.server.Token()))
		var answer workItemsAnswer
		if err := json.Unmarshal([]byte(body), &answer); err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("%q: %d %v", query, response.StatusCode, err)
		}
		if len(answer.Items) != want || answer.Total != 7 || answer.WithFinished != (query != "") || answer.Snapshot.Stale {
			t.Errorf("%q sent %d items of %d, stale %v; want %d of 7", query, len(answer.Items), answer.Total, answer.Snapshot.Stale, want)
		}
		if len(answer.Publishing) != 1 || answer.Publishing[0].Title != "Example guide" || answer.Publishing[0].Since == nil {
			t.Errorf("%q sent the documents being published as %+v", query, answer.Publishing)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%q carries a title as markup", query)
		}
	}
}

// The last list stays, marked out of date with its own time, whichever way the
// latest reading failed to give a newer one, and a new one replaces it.
func TestTheLastWorkItemsStayWhenTheTrackerCannotBeRead(t *testing.T) {
	t.Parallel()
	read := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	now := read.Add(10 * time.Minute)
	var placed placedWorkItems
	unread := readmodel.Standing{ObservedAt: now, WorkItems: &readmodel.WorkItemList{Problem: "the tracker is locked"}}
	placed.keep(unread)
	if _, _, err := placed.answer(SnapshotAge{TakenAt: now}, now); err == nil || err.Error() != "the tracker is locked" {
		t.Fatalf("with no list yet the answer is %v, want the reason and never an empty list", err)
	}

	older := placedStanding(now, 3, 0)
	older.TrackerListing = &readmodel.TrackerListingAge{TakenAt: read, Failure: "the tracker is locked", FailedAt: &now}
	for name, latest := range map[string]readmodel.Standing{"a listing that failed": unread, "an older listing used again": older} {
		placed.keep(placedStanding(read, 3, 0))
		if _, age, err := placed.answer(SnapshotAge{TakenAt: read}, now); err != nil || age.Stale {
			t.Fatalf("%s: a list just read is stale %v, %v", name, age.Stale, err)
		}
		placed.keep(latest)
		list, age, err := placed.answer(SnapshotAge{TakenAt: now}, now)
		if err != nil || len(list.Items) != 3 {
			t.Fatalf("%s: %d items, %v; want the last list", name, len(list.Items), err)
		}
		if !age.Stale || !age.TakenAt.Equal(read) || age.AgeSeconds != 600 || age.Failure != "the tracker is locked" || age.FailedAt == nil {
			t.Errorf("%s: the age is %+v, want it out of date since %s", name, age, read)
		}
	}

	refused := serve(t, stubReader{standing: unread})
	if response, body := refused.get("/api/work-items", bearer(refused.server.Token())); response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "the tracker is locked") {
		t.Errorf("a server that never read the tracker answers %d %s", response.StatusCode, body)
	}
	broken := serve(t, stubReader{failure: errors.New("the state root cannot be read")})
	if response, _ := broken.get("/api/work-items", bearer(broken.server.Token())); response.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("a server with no standing answers %d", response.StatusCode)
	}
}

// The address the work items had a page of their own at leads to them on the
// main page, before a token is sent, and names no address outside the folder it
// was asked for in, so it is right under /factories/<name>/ too.
func TestTheOldAddressLeadsToTheWorkItemsOnTheMainPage(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: placedStanding(time.Now(), 1, 0)})
	recorder := httptest.NewRecorder()
	w.handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+port+"/work-items", nil))
	if recorder.Code != http.StatusFound || recorder.Header().Get("Location") != "./#work-items" || recorder.Body.Len() != 0 {
		t.Fatalf("/work-items = %d to %q: %s", recorder.Code, recorder.Header().Get("Location"), recorder.Body)
	}
}

// The view's script draws what it is sent as text, sets no style, and asks for
// nothing itself: it reads through the main page, which holds the token.
func TestTheWorkItemsViewDrawsOnlyText(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: placedStanding(time.Now(), 1, 0)})
	_, script := w.get("/assets/work-items.js", nil)
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", ".style", "document.cookie", "?token", "fetch(", "Authorization"} {
		if strings.Contains(script, forbidden) {
			t.Errorf("work-items.js carries %q", forbidden)
		}
	}
}
	}
}
