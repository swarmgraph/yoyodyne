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

// WaitingChange is a change to one document no branch holds yet that carries an
// account: a revision its role wrote, whose WriteID is what a decision on it
// names, or a proposed change, which has none.
type WaitingChange struct {
	WriteID string           `json:"write_id,omitempty"`
	By      string           `json:"by"`
	At      time.Time        `json:"at,omitzero"`
	Impact  *artifact.Impact `json:"impact"`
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
// the address the page links to, or of one work item, by its id. Because is the
// reason that applies, in words, and empty where none does.
type ImpactAnswerLine struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address,omitempty"`
	Item    string `json:"item,omitempty"`
	Because string `json:"because,omitempty"`
	Why     string `json:"why,omitempty"`
}

// passageNames names passages as the documents reading holds them now, reading
// each document an account names once.
type passageNames struct {
	reading DesignDocuments
	read    func(ctx context.Context, commit, path string) ([]byte, error)
	held    map[string]*documentVersion
}

// find is the passage a document holds under an identity or an address.
func (n *passageNames) find(ctx context.Context, document, named string) (TreeDocument, artifact.PassageReading, bool) {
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
func (n *passageNames) account(ctx context.Context, impact *artifact.Impact, of func(artifact.PassageImpact) bool) ImpactAccount {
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
			if line.Item == "" {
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
func (n *passageNames) waitingAccounts(ctx context.Context, document, address string, changes []WaitingChange) []WaitingAccount {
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
