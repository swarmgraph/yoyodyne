package readmodel

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// DocumentReturnsWait is one document revision held for the development manager
// because automatic publication of its document stopped after returned runs
// (runstate.DocumentReturnsHold): which document, the role that wrote it, and
// why it is held. It is read off the writer's conversation, so her decision
// takes it off the list by itself.
type DocumentReturnsWait struct {
	// Reference is what her held_document action names: the conversation, a
	// slash, and the write.
	Reference string           `json:"reference"`
	Document  string           `json:"document"`
	Title     string           `json:"title,omitempty"`
	Owner     domain.AgentRole `json:"owner"`
	Why       string           `json:"why"`
	LastRun   string           `json:"last_run,omitempty"`
	Since     time.Time        `json:"since"`
	// Findings is what the last returned run said, Reason the writer's reason
	// for the revision, and Body its text, cut to maxHeldDocumentBody. They are
	// in her list and not in the status line's JSON.
	Findings string `json:"-"`
	// Runs are the returned runs that stopped its publication, each with what
	// it said, oldest first; a revision recorded before they were kept has
	// only Findings.
	Runs    []runstate.ReturnedRun `json:"-"`
	Reason  string                 `json:"-"`
	Section string                 `json:"-"`
	Body    string                 `json:"-"`
	// Line is Says as the reading worded it, for the dashboard.
	Line string `json:"says"`
	// Items are the work items the revision answers, covers or names, which say
	// whether it is held for an item of an open epic (heldForDevelopmentManagerEvents),
	// and Answers those it is the design or ruling for: a member among them
	// waits on her decision (epicstate.go, heldRevisionWait).
	Items   []string `json:"-"`
	Answers []string `json:"-"`
}

const (
	// maxHeldDocumentBody bounds each revision's text on her list, and
	// maxHeldDocumentsListed how many are listed in full.
	maxHeldDocumentBody    = 6 << 10
	maxHeldDocumentsListed = 6
)

// Says is the held document in the words the status prints.
func (w DocumentReturnsWait) Says() string {
	last := ""
	if w.LastRun != "" {
		last = fmt.Sprintf(" (the last returned run is %s)", w.LastRun)
	}
	return fmt.Sprintf("document %s (%s), the %s's, held since %s: automatic publication stopped after %d returned runs%s, and %s",
		w.Document, w.Reference, w.Owner.Title(), localMoment(w.Since), runstate.MaxDocumentReturns, last, w.Why)
}

// Next is whose move the held document is.
func (w DocumentReturnsWait) Next() string {
	return "the development manager releases it for one reviewed run or declines it, and nothing is asked of anybody else"
}

// HeldDocuments is every revision held for the development manager in the given
// conversations, longest held first. A revision on which a kept decision was
// made while its writer was mid-turn (runstate.KeptDocumentDecision, from every
// agent's file) is decided, and is not listed.
func HeldDocuments(conversations []runstate.Conversation, kept []runstate.KeptDocumentDecision) []DocumentReturnsWait {
	var held []DocumentReturnsWait
	for _, conversation := range conversations {
		for _, write := range conversation.PendingWrites {
			if !write.AwaitsDevelopmentManager() {
				continue
			}
			if _, kept := runstate.KeptDecisionOn(kept, write.WrittenInConversation(conversation.ConversationID), write.ID); kept {
				continue
			}
			var items []string
			for _, item := range slices.Concat(write.Answers, write.Covering, write.WithRelations().Names) {
				if item = strings.TrimSpace(item); item != "" && !slices.Contains(items, item) {
					items = append(items, item)
				}
			}
			keptIn := fmt.Sprintf("conversation %s keeps all of it as %s", conversation.ConversationID, write.ID)
			wait := DocumentReturnsWait{
				Reference: documentApprovalID(write.WrittenInConversation(conversation.ConversationID), write.ID),
				Document:  strings.TrimSpace(write.Artifact), Title: strings.TrimSpace(write.Title), Owner: conversation.Role,
				Why: write.ReturnsHold.Why, LastRun: write.ReturnsHold.LastRun, Since: write.ReturnsHold.HeldAt,
				Findings: write.ReturnedFindings, Runs: slices.Clone(write.ReturnedRuns), Reason: strings.TrimSpace(write.Reason), Section: strings.TrimSpace(write.Section),
				Body:  runstate.FitText(write.Body, maxHeldDocumentBody, keptIn),
				Items: items, Answers: slices.Clone(write.Answers),
			}
			wait.Line = wait.Says()
			held = append(held, wait)
		}
	}
	sort.SliceStable(held, func(i, j int) bool { return held[i].Since.Before(held[j].Since) })
	return held
}

// readHeldDocuments reads the held documents from the recorded conversations.
func readHeldDocuments(sources Sources) ([]DocumentReturnsWait, string) {
	if sources.Conversations == nil {
		return nil, ""
	}
	recorded, err := sources.Conversations.Recorded()
	if err != nil {
		return nil, fmt.Sprintf("the documents held for the development manager could not be read: %v", err)
	}
	var kept []runstate.KeptDocumentDecision
	if keeper, ok := sources.Conversations.(KeptDecisionsReader); ok {
		if kept, err = keeper.AllKeptDecisions(); err != nil {
			return nil, fmt.Sprintf("the decisions already made on documents held for the development manager could not be read: %v", err)
		}
	}
	return HeldDocuments(recorded, kept), ""
}

// KeptDecisionsReader reads every decision kept on a held document while its
// writer was mid-turn. It is satisfied by *runstate.ConversationStore.
type KeptDecisionsReader interface {
	AllKeptDecisions() ([]runstate.KeptDocumentDecision, error)
}

// RenderHeldDocuments is the development manager's list of held documents, with
// what she judges each by, and empty where there is none.
func RenderHeldDocuments(held []DocumentReturnsWait) string {
	if len(held) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("## Documents held for your decision\n\nEach is a revision its writer wrote after automatic publication of the document stopped. Decide each with \"held_document\": \"release\" for one reviewed run, or \"decline\" with a reason its writer reads.\n")
	for i, wait := range held {
		fmt.Fprintf(&out, "\n- %s\n", wait.Says())
		if i >= maxHeldDocumentsListed {
			out.WriteString("  Its text is left out here for room; it is listed in full once the ones above are decided.\n")
			continue
		}
		if len(wait.Runs) > 0 {
			out.WriteString("  Why each returned run returned it, oldest first:\n")
			for _, run := range wait.Runs {
				name := "a run whose name was not recorded"
				if run.Run != "" {
					name = "run " + run.Run
				}
				fmt.Fprintf(&out, "  - %s, returned %s:\n%s", name, localMoment(run.At), quoted(run.Findings))
			}
			// The stop counts MaxDocumentReturns runs, and the record keeps as
			// many as it counts, so fewer means the earlier ones were returned
			// under a build that kept only the last run's findings.
			if missing := runstate.MaxDocumentReturns - len(wait.Runs); missing > 0 {
				fmt.Fprintf(&out, "  The %d returned run(s) before these were recorded before each run's findings were kept, so what they found is not shown.\n", missing)
			}
		} else if wait.Findings != "" {
			out.WriteString("  What came back last time (the earlier returned runs were not kept):\n" + quoted(wait.Findings))
		}
		if wait.Reason != "" {
			out.WriteString("  The writer's reason for this revision:\n" + quoted(wait.Reason))
		}
		if wait.Section != "" {
			fmt.Fprintf(&out, "  It replaces the section %q.\n", wait.Section)
		}
		out.WriteString("  The revision:\n" + quoted(wait.Body))
	}
	return out.String()
}

// quoted sets text apart from the list around it, line by line.
func quoted(text string) string {
	return "  > " + strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n  > ") + "\n"
}
