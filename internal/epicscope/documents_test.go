package epicscope

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/home"
)

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func answersPath(root string) string {
	return filepath.Join(home.ProductDirectory(root, product), answersFileName)
}

func answerOf(document, write string, choice DocumentChoice) DocumentAnswer {
	return DocumentAnswer{DocumentID: document, WriteID: write, Choice: choice, By: AnsweredBy, From: "terminal"}
}

// One answer is kept for each write of a document, in a file of its own and
// read back whole with the record; the record of named epics is byte for byte
// what it was before each answer; a second answer about the same write is
// refused naming the first and writes nothing; a newer write takes an answer of
// its own; and nothing is answered while epic mode is off.
func TestADocumentAnswerIsKeptOnceForEachWrite(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	operator := operatorAt(t, root)
	startA(t, root)
	scope := fileBytes(t, filePath(root))
	if _, err := operator.AnswerDocument(answerOf("d-one", "document-1.1", DocumentLand), namedAt); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fileBytes(t, filePath(root)), scope) {
		t.Fatal("a land answer changed the record of named epics")
	}
	if _, err := operator.AnswerDocument(answerOf("d-two", "document-2.1", DocumentKeep), namedAt.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fileBytes(t, filePath(root)), scope) {
		t.Fatal("a keep answer changed the record of named epics")
	}
	// An act on the record afterwards does not carry the answers into it.
	if _, err := operator.SetBudget(epicA, 10, namedAt); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(fileBytes(t, filePath(root))), "d-one") {
		t.Fatal("an act on the record wrote the answers into it")
	}
	before := fileBytes(t, answersPath(root))
	_, err := operatorAt(t, root).AnswerDocument(answerOf("d-one", "document-1.1", DocumentKeep), namedAt.Add(time.Hour))
	if err == nil || !strings.Contains(err.Error(), "document d-one (document-1.1) was already answered: let it land now, by the operator from terminal") {
		t.Fatalf("a second answer = %v, want it refused naming the first", err)
	}
	if !bytes.Equal(fileBytes(t, answersPath(root)), before) {
		t.Fatal("a refused answer changed the answers")
	}

	record := read(t, root)
	one := DocumentWrite{DocumentID: "d-one", WriteID: "document-1.1"}
	if !record.LetsLand(one) || record.LetsLand(DocumentWrite{DocumentID: "d-two", WriteID: "document-2.1"}) || record.LetsLand(DocumentWrite{DocumentID: "d-one", WriteID: "document-1.2"}) {
		t.Fatalf("LetsLand reads %+v wrongly", record.Documents)
	}
	if answer, found := record.DocumentAnswerFor(one); !found || !answer.At.Equal(namedAt) || answer.By != AnsweredBy {
		t.Fatalf("the answer read back is %+v", answer)
	}
	if _, err := operator.AnswerDocument(answerOf("d-one", "document-1.2", DocumentKeep), namedAt.Add(2*time.Hour)); err != nil {
		t.Fatalf("a newer write could not be answered: %v", err)
	}
	if latest, _ := read(t, root).LatestDocumentAnswer("d-one"); latest.WriteID != "document-1.2" {
		t.Fatalf("the latest answer about d-one is %+v", latest)
	}

	if _, err := operator.TurnOff(); err != nil {
		t.Fatal(err)
	}
	if len(read(t, root).Documents) != 3 {
		t.Fatal("turning epic mode off dropped the answers")
	}
	if _, err := operator.AnswerDocument(answerOf("d-three", "document-3.1", DocumentKeep), namedAt); err == nil || !strings.Contains(err.Error(), "epic mode is off") {
		t.Fatalf("an answer while epic mode is off = %v, want it refused", err)
	}

	for _, broken := range []DocumentAnswer{
		answerOf("", "document-1.1", DocumentLand),
		answerOf("d-one", "", DocumentLand),
		answerOf("d-one", "document-1.1", "later"),
		{DocumentID: "d-one", WriteID: "document-1.1", Choice: DocumentKeep, From: "terminal"},
	} {
		if _, err := operator.AnswerDocument(broken, namedAt); err == nil {
			t.Errorf("the answer %+v is accepted", broken)
		}
	}
	twice := read(t, root).Documents
	if validateAnswers(append(twice, twice[0])) == nil {
		t.Error("answers naming one write twice are accepted")
	}
	// A file of answers that cannot be read is an error on every read of the
	// record, so nothing starts on part of it.
	if err := os.WriteFile(answersPath(root), []byte(`{"schema_version":1,"product_id":"yoyodyne","documents":[{"document_id":"d"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(root, product); err == nil {
		t.Error("a broken file of answers reads")
	}
}
