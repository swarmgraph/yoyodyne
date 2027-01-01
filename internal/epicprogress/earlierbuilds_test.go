package epicprogress

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/epicscope"
)

// judgedRecord is the epics' progress as the builds in which a reviewer session
// judged each piece wrote it, with one piece for each thing that could become of a
// judgment. Each digest is of the text itemOf gives the piece.
const judgedRecord = `{
  "schema_version": 1,
  "product_id": "yoyodyne",
  "entries": [{
    "work_item_id": "` + epicA + `", "named_at": "2026-11-26T09:00:00Z", "begun_at": "2026-11-28T10:00:00Z",
    "joined": [
      {"work_item_id": "yoyodyne-inside", "from": "` + memberA + `", "judgment": "review-1: it is asked for", "session": "session-1", "at": "2026-11-28T10:01:00Z"},
      {"work_item_id": "yoyodyne-again", "from": "` + memberA + `", "judgment": "review-7: its member asks for it", "session": "session-7", "at": "2026-11-28T10:07:00Z"}
    ],
    "pieces": [
      {"work_item_id": "yoyodyne-inside", "from": "` + memberA + `", "judgment": "review-1", "at": "2026-11-28T10:00:00Z", "digest": "DIGEST yoyodyne-inside", "with_source": true,
       "outcome": {"at": "2026-11-28T10:01:00Z", "answer": "inside", "why": "it is asked for", "session": "session-1"}},
      {"work_item_id": "yoyodyne-outside", "from": "` + memberA + `", "judgment": "review-2", "at": "2026-11-28T10:00:00Z", "digest": "DIGEST yoyodyne-outside", "with_source": true,
       "outcome": {"at": "2026-11-28T10:02:00Z", "answer": "outside", "why": "it adds a page", "session": "session-2"},
       "question": "report-0123456789abcdef0123456789abcd02",
       "answered": {"at": "2026-11-28T11:00:00Z", "operator": "own-hold", "says": "only he can add it", "asked": {"report": "report-0123456789abcdef0123456789abcd12", "at": "2026-11-28T11:01:00Z"}}},
      {"work_item_id": "yoyodyne-untold", "from": "` + memberA + `", "judgment": "review-3", "at": "2026-11-28T10:00:00Z", "digest": "DIGEST yoyodyne-untold", "with_source": true,
       "outcome": {"at": "2026-11-28T10:03:00Z", "answer": "cannot tell", "why": "the texts do not say", "session": "session-3"},
       "question": "report-0123456789abcdef0123456789abcd03", "seen": [{"digest": "another-text", "at": "2026-11-28T10:30:00Z"}]},
      {"work_item_id": "yoyodyne-lost", "from": "` + memberA + `", "judgment": "review-4", "at": "2026-11-28T10:00:00Z", "digest": "DIGEST yoyodyne-lost", "with_source": true},
      {"work_item_id": "yoyodyne-noroom", "from": "` + memberA + `", "judgment": "review-5", "at": "2026-11-28T10:00:00Z", "digest": "DIGEST yoyodyne-noroom", "with_source": true,
       "outcome": {"at": "2026-11-28T10:05:00Z", "answer": "limit reached", "why": "12 pieces have joined", "session": "session-5"}},
      {"work_item_id": "yoyodyne-unjudged", "from": "` + memberA + `", "judgment": "review-6", "at": "2026-11-28T10:00:00Z", "digest": "DIGEST yoyodyne-unjudged", "with_source": true,
       "outcome": {"at": "2026-11-28T10:06:00Z", "answer": "limit reached", "why": "12 pieces have joined"}},
      {"work_item_id": "yoyodyne-again", "from": "` + memberA + `", "judgment": "review-7", "at": "2026-11-28T10:00:00Z", "digest": "DIGEST yoyodyne-again", "with_source": true,
       "outcome": {"at": "2026-11-28T10:07:00Z", "answer": "inside", "why": "its member asks for it", "session": "session-7"},
       "earlier": [{"judgment": "review-0", "digest": "DIGEST yoyodyne-again", "question": "report-0123456789abcdef0123456789abcd07",
         "outcome": {"at": "2026-11-28T09:30:00Z", "answer": "outside", "why": "the description does not ask for it", "session": "session-0"}}],
       "reread": {"question": "report-0123456789abcdef0123456789abcd07", "answered": true}}
    ],
    "reservations": [
      {"id": "review-4", "for": "the judgment of whether yoyodyne-lost joins", "at": "2026-11-28T10:00:00Z",
       "result": {"at": "2026-11-28T10:04:00Z", "says": "nothing shows whether it was sent", "unknown": true}}
    ],
    "copied_late": [{"work_item_id": "` + memberA + `", "text": {"title": "The first part", "description": "what it said"}, "at": "2026-11-28T10:00:00Z"}]
  }]
}`

// A record written while reviewers still judged pieces is read with every outcome
// as it was kept, and a write of this build keeps all of it.
func TestARecordFromWhenReviewersJudgedPiecesKeepsEveryOutcome(t *testing.T) {
	t.Parallel()
	root, a, _ := twoNamed(t)
	must(t, storeAt(t, root).Begin(a))
	record := judgedRecord
	record = strings.Replace(record, "2026-11-26T09:00:00Z", a.NamedAt.Format("2006-01-02T15:04:05.999999999Z07:00"), 1)
	kept := map[string]struct {
		outcome      string
		lead, starts bool
	}{
		"yoyodyne-inside":   {outcome: "inside: it is asked for, by session-1", starts: true},
		"yoyodyne-outside":  {outcome: "outside: it adds a page, by session-2", lead: true},
		"yoyodyne-untold":   {outcome: "cannot tell: the texts do not say, by session-3", lead: true},
		"yoyodyne-lost":     {outcome: "never answered", lead: true},
		"yoyodyne-noroom":   {outcome: "limit reached: 12 pieces have joined, by session-5"},
		"yoyodyne-unjudged": {outcome: "limit reached: 12 pieces have joined, by ", lead: true},
		"yoyodyne-again":    {outcome: "inside: its member asks for it, by session-7", starts: true},
	}
	for id := range kept {
		record = strings.ReplaceAll(record, "DIGEST "+id, TextDigest(itemOf(id)))
	}
	must(t, os.WriteFile(pathOf(root, progressName), []byte(record), 0o600))

	epicOf := func(v View) epicscope.Epic {
		named, _ := v.Record.Named(epicA)
		return named
	}
	check := func(when string) Entry {
		t.Helper()
		now := view(t, root)
		found := entry(t, root, a)
		for id, want := range kept {
			piece, asked := found.Asked(id)
			outcome := "never answered"
			if o := piece.Outcome; o != nil {
				outcome = fmt.Sprintf("%s: %s, by %s", o.Answer, o.Why, o.Session)
				if o.Role != "" {
					t.Errorf("%s, %s is said to be decided by a role: %+v", when, id, o)
				}
			}
			if !asked || outcome != want.outcome || found.Has(id) != want.starts || now.LeadDecides(epicOf(now), itemOf(id)) != want.lead || now.TextWait(itemOf(id)) != "" {
				t.Errorf("%s, %s is kept as %q, joined: %t, hers: %t, waits %q; want %+v", when, id, outcome, found.Has(id), now.LeadDecides(epicOf(now), itemOf(id)), now.TextWait(itemOf(id)), want)
			}
		}
		if says := now.AnsweredByRereading()["report-0123456789abcdef0123456789abcd07"]; !strings.Contains(says, "joined it") {
			t.Errorf("%s, the question a later judgment answered is said to be %q", when, says)
		}
		if reserved := now.UnknownResults(a); len(reserved) != 1 || !reserved[0].JudgedAPiece() {
			t.Errorf("%s, the unknown results are %+v", when, reserved)
		}
		return found
	}
	before := check("as written")
	must(t, storeAt(t, root).Join(epicA, joins("yoyodyne-new")))
	after := check("after a write of this build")
	if !after.Has("yoyodyne-new") || !reflect.DeepEqual(before.Pieces, after.Pieces) || !reflect.DeepEqual(before.CopiedLate, after.CopiedLate) || len(after.CopiedLate) != 1 {
		t.Errorf("the write changed what was kept:\n%+v\n%+v", before.Pieces, after.Pieces)
	}
}
