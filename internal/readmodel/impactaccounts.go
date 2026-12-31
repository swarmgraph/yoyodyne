package readmodel

// The accounts roles gave of what a change to a passage affects, as the impact
// panel shows them (docs/designs/impact-before-work.md, "How the page reads
// it"): each change still waiting, from the waiting write or proposal, and each
// earlier one, from the document's history in Git (documentoutcomes.go).

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// What an earlier edit's account is.
const (
	ImpactGiven        = "given"
	ImpactNotNeeded    = "wording-only"
	ImpactBeforeRecord = "before-impact"
)

// WaitingChange is a change to one document no branch holds yet: a revision its
// role wrote, whose WriteID is what a decision on it names, or a proposed
// change, which has none. ID names either. Impact is the account it carries,
// where it carries one.
type WaitingChange struct {
	ID      string           `json:"id,omitempty"`
	WriteID string           `json:"write_id,omitempty"`
	By      string           `json:"by"`
	At      time.Time        `json:"at,omitzero"`
	Impact  *artifact.Impact `json:"impact,omitempty"`
	// Action and Section are a revision's own: what it does, and the section
	// its text replaces where that is not the whole document. Text is the
	// revision's text or what a proposed change asks for, and Why its reason.
	Action  string `json:"action,omitempty"`
	Section string `json:"section,omitempty"`
	Text    string `json:"text,omitempty"`
	Why     string `json:"why,omitempty"`
}

// WaitingAccount is a waiting change's account of one passage.
type WaitingAccount struct {
	WriteID string    `json:"write_id,omitempty"`
	By      string    `json:"by"`
	At      time.Time `json:"at,omitzero"`
	ImpactAccount
}

// ImpactAccount is one account as a person reads it: its answers for what
// depends on the passage, what follows once the change is built, and the
// question it asks the operator, if any.
type ImpactAccount struct {
	Answers  []ImpactAnswerLine `json:"answers"`
	Follows  []string           `json:"follows,omitempty"`
	Question *ImpactQuestion    `json:"question,omitempty"`
}

// ImpactAnswerLine is what an account says of one passage, named in words with
// the address the page links to, or of one work item, named by its title, or by
// words saying why there is none, with its id beside it. Because is the reason
// that applies, in words, and empty where none does.
type ImpactAnswerLine struct {
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	Item    string `json:"item,omitempty"`
	Because string `json:"because,omitempty"`
	Why     string `json:"why,omitempty"`
}

// impactNames names what an account answers for: a passage as the documents
// reading holds it now, reading each document once, and a work item by its
// title, from the overlapped work already read or else from the tracker, which
// is listed once and only where an account names other work.
type impactNames struct {
	reading DesignDocuments
	read    func(ctx context.Context, commit, path string) ([]byte, error)
	held    map[string]*documentVersion
	work    []OverlappedWork
	titles  func(ctx context.Context) (*WorkItemTitles, error)
	listed  *WorkItemTitles
}

// item is a work item's title, or words for why there is none.
func (n *impactNames) item(ctx context.Context, id string) string {
	for _, work := range n.work {
		if work.ID == id && strings.TrimSpace(work.Title) != "" {
			return singleLine(work.Title, maxCitedTitleBytes)
		}
	}
	if n.listed == nil {
		// A failed listing is kept as one, so it is asked for once.
		if n.listed, _ = n.titles(ctx); n.listed == nil {
			n.listed = &WorkItemTitles{unreadable: true}
		}
	}
	title, known := n.listed.Title(id)
	switch {
	case !n.listed.Readable():
		return "A work item whose title could not be read"
	case !known:
		return "A work item the tracker does not hold"
	case title == "":
		return "A work item with no title recorded"
	}
	return singleLine(title, maxCitedTitleBytes)
}

// find is the passage a document holds under an identity or an address.
func (n *impactNames) find(ctx context.Context, document, named string) (TreeDocument, artifact.PassageReading, bool) {
	line, found := n.reading.FindTreeDocument(document)
	if !found {
		return line, artifact.PassageReading{}, false
	}
	if n.held == nil {
		n.held = map[string]*documentVersion{}
	}
	version := n.held[document]
	if version == nil {
		version = readVersion(ctx, n.reading.Commit, line, n.read)
		n.held[document] = version
	}
	for _, passage := range version.passages {
		if passage.Address == named || passage.ID != "" && passage.ID == named {
			return line, passage, true
		}
	}
	return line, artifact.PassageReading{}, false
}

// account is an account's words for the entries of it that of accepts.
func (n *impactNames) account(ctx context.Context, impact *artifact.Impact, of func(artifact.PassageImpact) bool) ImpactAccount {
	account := ImpactAccount{Answers: []ImpactAnswerLine{}, Follows: impact.Follows, Question: impactQuestion(impact)}
	for _, entry := range impact.Passages {
		if !of(entry) {
			continue
		}
		for _, answer := range entry.Answers {
			line := ImpactAnswerLine{Item: strings.TrimSpace(answer.Item), Why: answer.Why}
			if answer.Reason != "" {
				line.Because = answer.Reason.Says()
			}
			if line.Item != "" {
				line.Name = n.item(ctx, line.Item)
			} else {
				document, passage, found := n.find(ctx, strings.TrimSpace(answer.Document), strings.TrimSpace(answer.Passage))
				switch {
				case found:
					line.Name, line.Address = passageName(document, passage), passageAddress(document, passage.Address)
				case document.ID != "":
					line.Name = shortTitle(document) + ", a passage its text no longer holds"
				default:
					line.Name = "A passage of a document that is no longer in the tree"
				}
			}
			account.Answers = append(account.Answers, line)
		}
	}
	return account
}

// waitingAccounts is what each waiting change says of the passage, leaving out
// a change whose account does not name it. A waiting revision names a passage
// that has an identity by it, and by address only one it adds, which is not the
// passage standing at that address now.
func (n *impactNames) waitingAccounts(ctx context.Context, document, address string, changes []WaitingChange) []WaitingAccount {
	accounts := []WaitingAccount{}
	for _, change := range changes {
		if change.Impact == nil {
			continue
		}
		_, passage, _ := n.find(ctx, document, address)
		names := func(entry artifact.PassageImpact) bool {
			named := strings.TrimSpace(entry.Passage)
			if passage.ID != "" && (named == passage.ID || change.WriteID != "") {
				return named == passage.ID
			}
			return named == address
		}
		if slices.ContainsFunc(change.Impact.Passages, names) {
			accounts = append(accounts, WaitingAccount{WriteID: change.WriteID, By: change.By, At: change.At, ImpactAccount: n.account(ctx, change.Impact, names)})
		}
	}
	return accounts
}
