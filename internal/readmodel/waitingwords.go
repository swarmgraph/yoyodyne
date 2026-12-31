package readmodel

// The changes already waiting that alter one passage, with the words each would
// put there. The lines under the page's editor show them before an edit is
// submitted, and the message that carries the edit quotes them (PassageMessage),
// so an edit made twice is known for one, and one meant to replace the other is
// sent knowing what it replaces.

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxWaitingTextBytes bounds the whole text of one waiting change as the page
// opens it, which is the size of a long document.
const maxWaitingTextBytes = 128 << 10

// PassageWaiting is the changes waiting that alter one passage.
type PassageWaiting struct {
	Changes []WaitingWords `json:"changes"`
	// Unplaced counts the proposed changes to the document that do not say
	// which passage they are to, so may be to this one.
	Unplaced int `json:"unplaced,omitempty"`
	// Unread is what could not be read, in words, and empty where everything
	// was: with it, Changes may lack some.
	Unread string `json:"unread,omitempty"`
}

// WaitingWords is one waiting change to a passage.
type WaitingWords struct {
	// ID is the waiting revision or the proposed change, and Proposed which of
	// the two it is.
	ID       string    `json:"id"`
	Proposed bool      `json:"proposed,omitempty"`
	By       string    `json:"by"`
	At       time.Time `json:"at,omitzero"`
	// Words is the passage as a revision would leave it, or what a proposed
	// change asks for, and empty where Removes says the revision takes the
	// passage out.
	Words   string `json:"words,omitempty"`
	Removes bool   `json:"removes,omitempty"`
	// Why is the reason given, Section the section Text replaces where it is not
	// the whole document, and Text the whole of the change, cut where Cut says.
	Why     string `json:"why,omitempty"`
	Section string `json:"section,omitempty"`
	Text    string `json:"text,omitempty"`
	Cut     bool   `json:"cut,omitempty"`
}

// ReadPassageWaiting is the changes waiting to a passage of the document id
// names, for the message an edit is sent as. changes lists the document's
// waiting changes, returning what it could read beside an error.
func ReadPassageWaiting(ctx context.Context, reading DesignDocuments, id, address string,
	read func(ctx context.Context, commit, path string) ([]byte, error),
	changes func(ctx context.Context, document string) ([]WaitingChange, error)) PassageWaiting {
	waiting, err := changes(ctx, id)
	problem := ""
	if err != nil {
		problem = err.Error()
	}
	return (&impactNames{reading: reading, read: read}).waitingWords(ctx, id, address, waiting, problem)
}

// waitingWords is which of a document's waiting changes alter the passage at
// address, and how. unread is why some of them could not be read.
func (n *impactNames) waitingWords(ctx context.Context, document, address string, changes []WaitingChange, unread string) PassageWaiting {
	waiting := PassageWaiting{Changes: []WaitingWords{}, Unread: unread}
	if len(changes) == 0 {
		return waiting
	}
	line, passage, found := n.find(ctx, document, address)
	problem := func(says string) {
		if waiting.Unread != "" {
			waiting.Unread += "; "
		}
		waiting.Unread += says
	}
	if !found {
		problem("the document's text could not be compared with the changes waiting to it")
		return waiting
	}
	now := n.held[document]
	for _, change := range changes {
		words := WaitingWords{ID: change.ID, Proposed: change.WriteID == "", By: change.By, At: change.At, Why: change.Why, Section: change.Section}
		words.Text, words.Cut = cutText(change.Text, maxWaitingTextBytes)
		if words.Proposed {
			switch named, somewhere := change.namesPassage(passage, now.passages); {
			case named:
				words.Words = change.Text
				waiting.Changes = append(waiting.Changes, words)
			case !somewhere:
				waiting.Unplaced++
			}
			continue
		}
		after, err := change.leaves(now.body)
		if err != nil {
			problem(fmt.Sprintf("the revision %s of the section %q could not be compared with the document as it reads now: %v", change.WriteID, change.Section, err))
			continue
		}
		left, altered := passageAfter(now.passages, artifact.ReadPassages(artifact.Kind(line.Kind), after), passage.Address)
		if altered {
			words.Words, words.Removes = left, left == ""
			waiting.Changes = append(waiting.Changes, words)
		}
	}
	return waiting
}

// leaves is the document's text as a waiting revision would leave it. Settling
// what became of an earlier edit changes only the header, and retiring takes
// the whole text away.
func (c WaitingChange) leaves(body string) (string, error) {
	switch {
	case c.Action == string(artifact.WriteRetire):
		return "", nil
	case c.Action != string(artifact.WriteRevise):
		return body, nil
	case c.Section != "":
		return artifact.ReplaceSection(body, c.Section, c.Text)
	}
	return c.Text, nil
}

// passageAfter is what the passage at address says once before has become
// after, empty where it is taken out, and whether that alters it. A passage
// reworded past recognising is the one standing in its place, where that one
// continues no other.
func passageAfter(before, after []artifact.PassageReading, address string) (string, bool) {
	at := slices.IndexFunc(before, func(each artifact.PassageReading) bool { return each.Address == address })
	if at < 0 {
		return "", false
	}
	source := func(each artifact.PassageReading) string { return strings.Join(strings.Fields(each.Source), " ") }
	continued := artifact.ContinuedPassages(before, after)
	for later, earlier := range continued {
		if earlier == at {
			return after[later].Words, source(after[later]) != source(before[at])
		}
	}
	for later, each := range after {
		if _, continues := continued[later]; !continues && each.Address == address {
			return each.Words, true
		}
	}
	return "", true
}

// passageNames finds the passages a proposed change names in its own words: an
// identity such as p12.3, or an address such as decision/2.
var passageNames = regexp.MustCompile(`\bp[0-9]{1,9}\.[0-9]{1,9}\b|[\p{L}\p{N}_-]{1,160}/[1-9][0-9]{0,5}`)

// namesPassage reports whether a proposed change names the passage, in its
// account or in its words, and whether it names any passage of the document at
// all, so that one naming only others is known not to be to this one.
func (c WaitingChange) namesPassage(passage artifact.PassageReading, held []artifact.PassageReading) (this, any bool) {
	names := func(named string) bool {
		return named == passage.Address || passage.ID != "" && named == passage.ID
	}
	if c.Impact != nil {
		for _, entry := range c.Impact.Passages {
			any, this = true, this || names(strings.TrimSpace(entry.Passage))
		}
	}
	for _, named := range passageNames.FindAllString(c.Text+"\n"+c.Why, -1) {
		this = this || names(named)
		any = any || ValidPassageIdentity(named) || slices.ContainsFunc(held, func(each artifact.PassageReading) bool { return each.Address == named })
	}
	return this, any || this
}

func cutText(text string, limit int) (string, bool) {
	text = strings.TrimSpace(text)
	if len(text) <= limit {
		return text, false
	}
	return strings.ToValidUTF8(text[:limit], ""), true
}

// WaitingRevision is a document a role wrote that no branch holds yet, as a
// waiting change written by the role by names.
func WaitingRevision(write runstate.PendingWrite, by string) WaitingChange {
	return WaitingChange{ID: write.ID, WriteID: write.ID, By: by, At: write.WrittenAt, Impact: write.Impact,
		Action: write.Action, Section: write.Section, Text: write.Body, Why: write.Reason}
}
