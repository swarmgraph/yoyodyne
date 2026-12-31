package dashboard

// The evidence for asking about a passage and submitting an edit to it from
// the page for one document (docs/designs/document-tree-as-the-specification.md,
// section 7), and for reading the thread beside it back: each goes through the
// ask act, carries the document, its revision and the passage's address, is
// held to the grant to own intent, and decides and writes nothing; the thread
// is read behind the token and refused with its reason where it cannot be.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

const passageQuestion = `{"passage":{"document":"documents-pass","title":"One pass","revision":"16","address":"17-the-tree-page/1","heading":"17. The tree page","text":"Every branch opens and closes with a caret.","draft":"Every branch opens with a button."},"question":"Why a caret?"}`

const passageEdit = `{"passage":{"document":"documents-pass","title":"One pass","revision":"16","address":"17-the-tree-page/1","heading":"17. The tree page","text":"Every branch opens and closes with a caret.","edit":"Every branch opens with a button.","change":"it takes out “caret.” and puts “button.” in its place.","meaning":"Buttons are what people look for."}}`

func TestAQuestionAndAnEditAboutAPassageGoToTheLeadProductManager(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	for _, body := range []string{passageQuestion, passageEdit} {
		response, said := w.act(askPath, body, bearer(ownerToken))
		if response.StatusCode != http.StatusOK {
			t.Fatalf("ask: %d %s", response.StatusCode, said)
		}
		if answer := answerOf(t, said); answer.Decided || answer.Person != "mason" || answer.Decision != "documents-pass#17-the-tree-page/1" {
			t.Fatalf("ask answered %+v", answer)
		}
	}
	actor.mu.Lock()
	defer actor.mu.Unlock()
	if len(actor.asked) != 2 || len(actor.decided) != 0 {
		t.Fatalf("asked %q, decided %q", actor.asked, actor.decided)
	}
	for _, want := range []string{"Document: documents-pass (\"One pass\"), revision 16", "Passage: 17-the-tree-page/1, the passage under \"17. The tree page\"",
		"Their draft edit, not submitted: Every branch opens with a button.", "Their question: Why a caret?"} {
		if !strings.Contains(actor.asked[0], want) {
			t.Fatalf("the question carries no %q:\n%s", want, actor.asked[0])
		}
	}
	for _, want := range []string{"submits an edit to one passage", "The passage reads: Every branch opens and closes with a caret.",
		"Their edit: Every branch opens with a button.", "The change, in words: it takes out", "What they mean by it: Buttons are what people look for."} {
		if !strings.Contains(actor.asked[1], want) {
			t.Fatalf("the edit carries no %q:\n%s", want, actor.asked[1])
		}
	}
}

// An ask for news of an open edit goes to the role the document records as
// moving it next, with a question the server writes; one for an edit no longer
// open, and one that carries anything more, is refused with nothing sent.
func TestAnAskForNewsOfAnOpenEditGoesToTheRoleThatMovesItNext(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title"), documents: readmodel.DesignDocuments{Tree: []readmodel.TreeDocument{{ID: "documents-pass",
		OpenEdits: []readmodel.OpenPassageEdit{{OpenEdit: artifact.OpenEdit{Revision: 15, Passage: "p12.3", Next: domain.RoleArchitect}, Moves: "architect"}}}}}})
	actor := &recordingActor{}
	w.server.SetActor(actor)
	if err := w.server.BindPerson(ownerToken, Person{Name: "mason", Grants: []config.Grant{config.GrantOwnIntent}}); err != nil {
		t.Fatal(err)
	}
	news := func(more string) string {
		return `{"passage":{"document":"documents-pass","title":"One pass","revision":"16","address":"17-the-tree-page/1","identity":"p12.3","heading":"17. The tree page","text":"Every branch opens with a caret.",` + more + `}}`
	}
	for more, want := range map[string]int{`"news_of":14`: http.StatusConflict, `"news_of":15,"draft":"mine"`: http.StatusBadRequest} {
		if response, said := w.act(askPath, news(more), bearer(ownerToken)); response.StatusCode != want {
			t.Fatalf("%s: %d %s, want %d", more, response.StatusCode, said, want)
		}
	}
	actor.nothingDone(t)
	if response, said := w.act(askPath, news(`"news_of":15`), bearer(ownerToken)); response.StatusCode != http.StatusOK {
		t.Fatalf("ask: %d %s", response.StatusCode, said)
	}
	actor.mu.Lock()
	defer actor.mu.Unlock()
	if len(actor.asked) != 1 || actor.sentTo[0] != domain.RoleArchitect {
		t.Fatalf("asked %q of %q", actor.asked, actor.sentTo)
	}
	for _, want := range []string{"documents-pass (\"One pass\"), revision 16", "17-the-tree-page/1", "p12.3", "the news of the edit revision 15 made", "names the architect"} {
		if !strings.Contains(actor.asked[0], want) {
			t.Fatalf("the ask carries no %q:\n%s", want, actor.asked[0])
		}
	}
}

// The message an edit is sent as names a change already waiting to the passage,
// by its identity where the page's address has moved, and the edit is taken
// whether or not what waits could be read. A question's message says nothing of it.
func TestAnEditIsSentWithWhatAlreadyWaitsToItsPassage(t *testing.T) {
	t.Parallel()

	const now = "# One pass\n\n## 17. The tree page\n\nEvery branch opens and closes with a caret.\n"
	reader := stubReader{standing: standingWith("title"),
		documents: readmodel.DesignDocuments{Commit: "abc", Tree: []readmodel.TreeDocument{{ID: "documents-pass", Kind: "design", Path: "docs/designs/documents-pass.md"}}},
		texts:     map[string]string{"abc:docs/designs/documents-pass.md": now},
		overlaps: map[string]readmodel.WaitingOverlaps{"documents-pass": {Waiting: 1, Changes: []readmodel.WaitingChange{{ID: "document-4.1", WriteID: "document-4.1",
			By: "architect", Action: "revise", Text: strings.Replace(now, "a caret", "an arrow", 1)}}}}}
	unread := reader
	unread.texts = nil
	for name, test := range map[string]struct {
		reader stubReader
		body   string
		says   string
	}{
		"an edit":                {reader, passageEdit, `Already waiting to this passage: document-4.1, a revision written by the architect, which would make it read: "Every branch opens and closes with an arrow."`},
		"an edit, text unread":   {unread, passageEdit, "not everything that waits could be read"},
		"a question":             {reader, passageQuestion, ""},
		"an edit, nothing waits": {stubReader{standing: standingWith("title"), documents: reader.documents, texts: reader.texts}, passageEdit, ""},
	} {
		w := serve(t, test.reader)
		actor := &recordingActor{}
		w.server.SetActor(actor)
		if err := w.server.BindPerson(ownerToken, Person{Name: "mason", Grants: []config.Grant{config.GrantOwnIntent}}); err != nil {
			t.Fatal(err)
		}
		if response, said := w.act(askPath, test.body, bearer(ownerToken)); response.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", name, response.StatusCode, said)
		}
		actor.mu.Lock()
		if len(actor.asked) != 1 || !strings.Contains(actor.asked[0], test.says) || test.says == "" && strings.Contains(actor.asked[0], "waiting to this passage") {
			t.Errorf("%s: sent\n%s", name, actor.asked)
		}
		actor.mu.Unlock()
	}
}

// A question about highlighted words reaches her with the words exactly as
// the page sent them, beside the document, revision and passage.
func TestAQuestionAboutHighlightedWordsCarriesThemExactly(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	body := strings.Replace(passageQuestion, `"draft":`, `"highlight":"with a caret.\n\nThe summary","draft":`, 1)
	response, said := w.act(askPath, body, bearer(ownerToken))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("ask: %d %s", response.StatusCode, said)
	}
	actor.mu.Lock()
	defer actor.mu.Unlock()
	for _, want := range []string{"Document: documents-pass (\"One pass\"), revision 16", "Passage: 17-the-tree-page/1,",
		`which the question is about: "with a caret.\n\nThe summary"`, "Their question: Why a caret?"} {
		if len(actor.asked) != 1 || !strings.Contains(actor.asked[0], want) {
			t.Fatalf("the question carries no %q:\n%q", want, actor.asked)
		}
	}
}

func TestAnAskAboutAPassageIsRefusedWithItsReason(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	cases := []struct {
		name, path, body string
		token            string
		status           int
		says             string
	}{
		{"the shared token", askPath, passageQuestion, w.server.Token(), http.StatusForbidden, "needs your own dashboard token"},
		{"a person without the grant", askPath, passageQuestion, readerToken, http.StatusForbidden, "asking about a passage or suggesting an edit to it needs it"},
		{"at the decide address", decidePath, passageQuestion, ownerToken, http.StatusBadRequest, "nothing about it is decided"},
		{"with a decision named", askPath, strings.Replace(passageQuestion, `{"passage"`, `{"kind":"document","passage"`, 1), ownerToken, http.StatusBadRequest, "nothing waiting on a decision"},
		{"a document not of an id's shape", askPath, strings.Replace(passageQuestion, `"documents-pass"`, `"../brief"`, 1), ownerToken, http.StatusBadRequest, "by its id"},
		{"a passage not of an address's shape", askPath, strings.Replace(passageQuestion, `17-the-tree-page/1`, `17 the tree`, 1), ownerToken, http.StatusBadRequest, "by its address"},
		{"no question and no edit", askPath, strings.Replace(passageQuestion, `"Why a caret?"`, `" "`, 1), ownerToken, http.StatusBadRequest, "carries the question, or the edit"},
		{"a question and an edit", askPath, strings.Replace(passageEdit, `}}`, `},"question":"and?"}`, 1), ownerToken, http.StatusBadRequest, "not both"},
		{"highlighted words beside an edit", askPath, strings.Replace(passageEdit, `"edit":`, `"highlight":"a caret","edit":`, 1), ownerToken, http.StatusBadRequest, "not with a submitted edit"},
		{"highlighted words past their limit", askPath, strings.Replace(passageQuestion, `"draft":`, `"highlight":"`+strings.Repeat("a", maxHighlight+1)+`","draft":`, 1), ownerToken, http.StatusBadRequest, "highlight fewer words"},
		{"a replaced message not of an identity's shape", askPath, strings.Replace(passageQuestion, `"draft":`, `"replaces":"../page-1","draft":`, 1), ownerToken, http.StatusBadRequest, "by the identity the thread gives it"},
		{"an unknown field", askPath, strings.Replace(passageEdit, `"edit":`, `"write":"x","edit":`, 1), ownerToken, http.StatusBadRequest, "could not be read"},
	}
	for _, each := range cases {
		response, body := w.act(each.path, each.body, bearer(each.token))
		if response.StatusCode != each.status || !strings.Contains(body, each.says) {
			t.Errorf("%s: %d %s, want %d saying %q", each.name, response.StatusCode, body, each.status, each.says)
		}
	}
	actor.nothingDone(t)
}

type recordedThreads struct {
	thread readmodel.PassageThread
	err    error
	asked  []string
}

func (r *recordedThreads) PassageThread(_ context.Context, document, passage, _ string) (readmodel.PassageThread, error) {
	r.asked = append(r.asked, document+"#"+passage)
	return r.thread, r.err
}

func (r *recordedThreads) PassagesWithThreads(_ context.Context, document string, passages []artifact.Passage) ([]readmodel.PassageWithThread, []string, error) {
	r.asked = append(r.asked, document)
	if r.err != nil {
		return nil, nil, r.err
	}
	return []readmodel.PassageWithThread{{Address: passages[0].Address}}, nil, nil
}

func TestTheThreadBesideAPassageIsReadBehindTheToken(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	address := passageThreadPath + "?document=documents-pass&passage=" + url.QueryEscape("17-the-tree-page/1")

	response, body := w.get(address, bearer(w.server.Token()))
	if response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "nothing to read the Lead Product Manager's conversation") {
		t.Fatalf("with nothing to read threads: %d %s", response.StatusCode, body)
	}
	threads := &recordedThreads{thread: readmodel.PassageThread{Document: "documents-pass", Passage: "17-the-tree-page/1",
		Messages: []readmodel.PassageThreadMessage{{From: "lead-product-manager", Kind: "reply", Text: "<b>A caret</b>"}}}}
	w.server.SetThreads(threads)

	if response, _ := w.get(address, nil); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without the token: %d", response.StatusCode)
	}
	response, body = w.get(address, bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.Contains(body, `\u003cb\u003eA caret`) {
		t.Fatalf("the thread: %d %s", response.StatusCode, body)
	}
	for _, bad := range []string{"?document=documents-pass", "?document=..%2Fx&passage=top%2F1", "?document=documents-pass&passage=top"} {
		if response, body := w.get(passageThreadPath+bad, bearer(w.server.Token())); response.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", bad, response.StatusCode, body)
		}
	}
	threads.err = errors.New("the conversations could not be read")
	if response, body := w.get(address, bearer(w.server.Token())); response.StatusCode == http.StatusOK || !strings.Contains(body, "could not be read") {
		t.Fatalf("an unreadable thread: %d %s", response.StatusCode, body)
	}
	if len(threads.asked) != 2 || threads.asked[0] != "documents-pass#17-the-tree-page/1" {
		t.Fatalf("read %q", threads.asked)
	}
}

// One document's reading names which of its passages have a thread, and a
// conversation that cannot be read costs those marks and never the document.
func TestOneDocumentNamesItsPassagesWithThreads(t *testing.T) {
	t.Parallel()
	reading := documentsFixture()
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading, texts: map[string]string{
		reading.Commit + ":docs/designs/merge-queue.md": "---\nid: merge-queue\nkind: design\n---\n# The merge queue\n\nThe text.\n",
	}})
	get := func() string {
		response, body := w.get("/api/documents/merge-queue", bearer(w.server.Token()))
		if response.StatusCode != http.StatusOK || !strings.Contains(body, "The text.") {
			t.Fatalf("the document: %d %s", response.StatusCode, body)
		}
		return body
	}
	if body := get(); strings.Contains(body, `"threads`) {
		t.Fatalf("with nothing to read threads: %s", body)
	}
	threads := &recordedThreads{}
	w.server.SetThreads(threads)
	if body := get(); !strings.Contains(body, `"threads":[{"address":"the-merge-queue/1","messages":0}]`) || strings.Contains(body, "threads_unread") {
		t.Fatalf("with a thread: %s", body)
	}
	threads.err = errors.New("the conversations could not be read")
	if body := get(); !strings.Contains(body, `"threads_unread":["the conversations could not be read"]`) {
		t.Fatalf("with conversations that cannot be read: %s", body)
	}
}
