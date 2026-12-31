package runstate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// ShownDigest is a digest of what a waiting document would do, over exactly
// the text the operator is shown and the write would carry out: the action,
// the document it names, its header fields, its body and its reason. An
// approval or decline names the digest of the document as it was shown, and
// the conversation refuses it when the document waiting under that write
// number has a different one (chat.Session.DecideShownWrite).
//
// Write numbers are unique only among the documents one conversation holds, so
// the number alone can name a document the operator never saw. The write number, the turn and the conversation are
// checked beside the digest rather than inside it, and nothing the harness
// changes about a write while it waits (whether it was answered, what it waits
// behind, a hold for returned runs) is in it, so the digest of one write stays
// the same across saves and across processes.
func (w PendingWrite) ShownDigest() string {
	shown := struct {
		Action        string    `json:"action"`
		Artifact      string    `json:"artifact"`
		Kind          string    `json:"kind,omitempty"`
		Title         string    `json:"title,omitempty"`
		Supports      []string  `json:"supports,omitempty"`
		Covers        *[]string `json:"covers,omitempty"`
		Built         string    `json:"built,omitempty"`
		Parent        string    `json:"parent,omitempty"`
		Directory     string    `json:"directory,omitempty"`
		Body          string    `json:"body"`
		Section       string    `json:"section,omitempty"`
		Reason        string    `json:"reason"`
		Intent        string    `json:"intent,omitempty"`
		Answers       []string  `json:"answers,omitempty"`
		EstablishedBy []string  `json:"established_by,omitempty"`
		Scope         *[]string `json:"scope,omitempty"`

		Outcomes []artifact.PassageOutcome `json:"outcomes,omitempty"`
		Settle   []artifact.SettledEdit    `json:"settle,omitempty"`
		Impact   *artifact.Impact          `json:"impact,omitempty"`
		Evidence []artifact.EvidenceChange `json:"evidence,omitempty"`
	}{
		Action: w.Action, Artifact: w.Artifact, Kind: w.Kind, Title: w.Title,
		Supports: w.Supports, Covers: w.Covers, Built: w.Built, Parent: w.Parent,
		Directory: w.Directory, Body: w.Body, Section: w.Section, Reason: w.Reason,
		Intent: w.Intent, Answers: w.Answers, EstablishedBy: w.EstablishedBy, Scope: w.Scope,
		Outcomes: w.Outcomes, Settle: w.Settle, Impact: w.Impact, Evidence: w.Evidence,
	}
	return DigestOfShown(shown)
}

// ShownDigest is the same digest for a question: over what the operator is
// shown of it and answers from. When it was asked and which conversation it
// was taken over from are outside it, so a takeover leaves it the same.
func (c PendingConcern) ShownDigest() string {
	return DigestOfShown(struct {
		Kind       string   `json:"kind"`
		Subject    string   `json:"subject"`
		Goal       string   `json:"goal,omitempty"`
		Detail     string   `json:"detail"`
		Question   string   `json:"question"`
		Options    []string `json:"options,omitempty"`
		WorkItemID string   `json:"work_item_id,omitempty"`
	}{c.Kind, c.Subject, c.Goal, c.Detail, c.Question, c.Options, c.WorkItemID})
}

// DigestOfShown is the digest of one waiting decision's shown fields, for
// every kind of decision shown to the operator.
// Marshalling a struct of strings, and of slices, structs and pointers made of
// them, cannot fail.
func DigestOfShown(shown any) string {
	encoded, _ := json.Marshal(shown)
	sum := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(sum[:])
}
