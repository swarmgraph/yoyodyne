package dashboard

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// workItemsPath is every work item with the one state it is in: every
// unfinished item and the counts over all of them, and with ?finished=1 the
// closed ones too, which are most of them.
const workItemsPath = "/api/work-items"

// placedWorkItems is the last list of work items a standing could work out,
// kept in memory so that a standing that could not read the tracker leaves the
// page its last answer, marked out of date, rather than an empty list.
type placedWorkItems struct {
	mu   sync.Mutex
	list *readmodel.WorkItemList
	// takenAt is when the tracker was read for the list. problem is why the
	// latest standing gave no newer one, empty where it did, and problemAt when.
	takenAt   time.Time
	problem   string
	problemAt time.Time
}

// keep takes one standing's list, or its reason for having none. A standing
// answered from an older listing because the latest one failed says so, and its
// list is kept with that listing's time.
func (p *placedWorkItems) keep(standing readmodel.Standing) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.problem, p.problemAt = "", standing.ObservedAt
	switch list := standing.WorkItems; {
	case list == nil:
		p.problem = "the latest reading did not work out where each work item stands"
	case list.Problem != "":
		p.problem = list.Problem
	default:
		p.list, p.takenAt = list, list.ObservedAt
		if listing := standing.TrackerListing; listing != nil && listing.Failure != "" {
			p.takenAt, p.problem = listing.TakenAt, listing.Failure
			if listing.FailedAt != nil {
				p.problemAt = *listing.FailedAt
			}
		}
	}
}

// answer is the kept list and what the latest standing's age becomes for it.
func (p *placedWorkItems) answer(age SnapshotAge, now time.Time) (readmodel.WorkItemList, SnapshotAge, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.list == nil {
		problem := p.problem
		if problem == "" {
			problem = "no reading has worked out where the work items stand yet"
		}
		return readmodel.WorkItemList{}, SnapshotAge{}, errors.New(problem)
	}
	if p.problem != "" {
		failedAt := p.problemAt.UTC()
		age.TakenAt, age.AgeSeconds = p.takenAt.UTC(), max(int64(now.Sub(p.takenAt)/time.Second), 0)
		age.Stale, age.Failure, age.FailedAt = true, p.problem, &failedAt
	}
	return *p.list, age, nil
}

// rows is the kept list's items, and nil where none has been worked out.
func (p *placedWorkItems) rows() []readmodel.WorkItemRow {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.list == nil {
		return nil
	}
	return p.list.Items
}

// onCard adds to an item's card what the kept list knows of it.
func (p *placedWorkItems) onCard(item *readmodel.WorkItem) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.list != nil {
		p.list.OnCard(item)
	}
}

// serveWorkItems answers from the standing the dashboard already builds, so a
// request asks nothing of the tracker, Git or the forge. It is refused only
// where no reading has ever placed the items.
func (s *Server) serveWorkItems(writer http.ResponseWriter, request *http.Request) {
	_, age, err := s.standing.get(request.Context())
	var encoded []byte
	if err == nil {
		var list readmodel.WorkItemList
		if list, age, err = s.placed.answer(age, s.standing.now()); err == nil {
			if request.URL.Query().Get("finished") == "1" {
				list.WithFinished = true
			} else {
				list = list.Unfinished()
			}
			encoded, err = encode(list)
		}
	}
	if err == nil {
		encoded, err = withAge(encoded, age)
	}
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		_, _ = writer.Write(encoded)
	}
}

// serveWorkItemsPage is the work items page's shell, served without a token as
// the other pages' are: static text its script fills from /api/work-items,
// which is behind the token.
func (s *Server) serveWorkItemsPage(writer http.ResponseWriter) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_ = workItemsShell.Execute(writer, struct{ Product, Build string }{Product: s.Product, Build: s.build})
}
