package maystart

// A confirmed document epic mode keeps waiting because it serves none of the
// open epics is told about once: the harness wakes the role that wrote it, and
// if that role's pass ends with the document still waiting, puts one question
// to the operator (docs/designs/design-document-upkeep.md, section 7, "A
// document already confirmed and kept waiting"). Both are kept on the
// document's entry in this record, which is the harness's record of the
// documents epic mode keeps waiting, so a restart repeats neither.

import (
	"errors"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// DocumentWake is the pass the harness started to tell a document's writer it
// waits: the pass, when it started, and when it ended, once it has.
type DocumentWake struct {
	Pass  string     `json:"pass"`
	At    time.Time  `json:"at"`
	Ended *time.Time `json:"ended,omitempty"`
}

// DocumentQuestion is the one question put to the operator about a document:
// the report that asks it, and when it was first kept.
type DocumentQuestion struct {
	Report string    `json:"report"`
	At     time.Time `json:"at"`
}

// DocumentKey names one write of one document.
type DocumentKey struct {
	DocumentID string
	WriteID    string
}

func (r RefusedDocument) key() DocumentKey {
	return DocumentKey{DocumentID: r.DocumentID, WriteID: r.WriteID}
}

func (r RefusedDocument) validateHeld() error {
	var problems []error
	if r.Woken != nil && (r.Woken.Pass == "" || r.Woken.At.IsZero()) {
		problems = append(problems, errors.New("its wake needs the pass and when it started"))
	}
	if r.Asked != nil && (r.Asked.Report == "" || r.Asked.At.IsZero()) {
		problems = append(problems, errors.New("its question needs the report and when it was kept"))
	}
	if r.Owner != "" && !r.Owner.Valid() {
		problems = append(problems, errors.New("its writer is no role the harness knows"))
	}
	return errors.Join(problems...)
}

// DocumentsWoken records that a pass of the writer was started for each of the
// documents. A document already woken keeps its first wake, and one no longer
// refused is not written about.
func DocumentsWoken(stateRoot string, product domain.ProductID, pass string, documents []DocumentKey, at time.Time) error {
	if pass == "" {
		return errors.New("the pass that woke the writer is not named")
	}
	return change(stateRoot, product, func(current *Refusals, _ epicprogress.View, _ bool) bool {
		changed := false
		for i, entry := range current.Documents {
			if entry.Woken == nil && containsKey(documents, entry.key()) {
				current.Documents[i].Woken = &DocumentWake{Pass: pass, At: at.UTC()}
				changed = true
			}
		}
		return changed
	})
}

// DocumentPassEnded records that the pass ended, on every document it woke the
// writer about.
func DocumentPassEnded(stateRoot string, product domain.ProductID, pass string, at time.Time) error {
	if pass == "" {
		return nil
	}
	return change(stateRoot, product, func(current *Refusals, _ epicprogress.View, _ bool) bool {
		changed := false
		for i, entry := range current.Documents {
			if entry.Woken != nil && entry.Woken.Pass == pass && entry.Woken.Ended == nil {
				ended := at.UTC()
				current.Documents[i].Woken.Ended = &ended
				changed = true
			}
		}
		return changed
	})
}

// DocumentAsked keeps the report that asks the operator about a document, and
// answers the report that is kept: one kept earlier stands, so a stop between
// keeping it and filing it files that same question again and no second one.
// A document no longer refused keeps nothing, and answers no report.
func DocumentAsked(stateRoot string, product domain.ProductID, document DocumentKey, report string, at time.Time) (string, error) {
	if report == "" {
		return "", errors.New("the report that asks the operator is not named")
	}
	kept := ""
	err := change(stateRoot, product, func(current *Refusals, _ epicprogress.View, _ bool) bool {
		for i, entry := range current.Documents {
			if entry.key() != document {
				continue
			}
			if entry.Asked != nil {
				kept = entry.Asked.Report
				return false
			}
			kept = report
			current.Documents[i].Asked = &DocumentQuestion{Report: report, At: at.UTC()}
			return true
		}
		return false
	})
	if err != nil {
		return "", err
	}
	return kept, nil
}

func containsKey(keys []DocumentKey, key DocumentKey) bool {
	for _, each := range keys {
		if each == key {
			return true
		}
	}
	return false
}
