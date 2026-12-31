package doccheck

// The line each round of checks (round.go) adds to the record of document
// checks (docs/designs/document-checks-that-keep-up.md, point 7): the round's
// commit and time, how many documents were behind the code, how many were
// checked, and how many were left over, counted by why. The line records what
// happened; nothing waits on it, so it is not a record of waiting work.
//
// `yoyo status` and `yoyo document due` read the lines back (MissedChecksOf):
// how many documents are behind the code with no check since their code
// changed, the oldest of them, and what the rounds of the last 24 hours
// checked and left over.

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// RoundRecordKind marks a line of the record of document checks that says
// what one round of checks did, rather than a check. A line of this kind
// carries no answer, so List, and a build from before the line, skip it.
const RoundRecordKind = "round of checks"

// LeftReason is why a round left a document behind the code unchecked.
type LeftReason string

const (
	// LeftRoundLimit is a document the round's limit on calls had no room for
	// (MaxChecksPerRound).
	LeftRoundLimit LeftReason = "round limit"
	// LeftReserve is a document passed over because what is left of the
	// week's budget is the part kept for the daily pass's writing turns
	// (Budget.Reserved).
	LeftReserve LeftReason = "reserve"
	// LeftBudget is a document passed over because the week's budget for
	// document upkeep is spent.
	LeftBudget LeftReason = "budget"
	// LeftTooLarge is a document, or a change to its code, too large to send,
	// recorded as cannot tell with nothing spent.
	LeftTooLarge LeftReason = "too large"
	// LeftPaused is a document not checked because the operator's pause stood,
	// or could not be read, as its call was about to start.
	LeftPaused LeftReason = "paused"
)

// LeftReasons are the reasons in the order a line names them.
func LeftReasons() []LeftReason {
	return []LeftReason{LeftRoundLimit, LeftReserve, LeftBudget, LeftTooLarge, LeftPaused}
}

// Valid says the reason is one of the five.
func (r LeftReason) Valid() bool {
	for _, known := range LeftReasons() {
		if r == known {
			return true
		}
	}
	return false
}

// LeftOver is how many documents one round left for one reason.
type LeftOver struct {
	Reason    LeftReason `json:"reason"`
	Documents int        `json:"documents"`
}

// RoundRecord is one line of the record of document checks saying what one
// round did.
type RoundRecord struct {
	SchemaVersion int    `json:"schema_version"`
	ProductID     string `json:"product_id"`
	Kind          string `json:"kind"`
	// Commit is the commit the round checked at, and At when it ended.
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
	// Behind is how many documents the round found behind the code, Checked
	// how many of them it checked, and LeftOver the rest, by why.
	Behind   int        `json:"behind"`
	Checked  int        `json:"checked"`
	LeftOver []LeftOver `json:"left_over,omitempty"`
	// Paused is why the round stopped, where the operator's pause stopped it.
	// Its landings and the documents it left are the next round's.
	Paused string `json:"paused,omitempty"`
	// LaterChecked is how many of the checked documents had been recorded
	// earlier as too large to check, and were checked by a later check
	// (latercheck.go); TooLargeEvenInParts how many that later check recorded
	// as too large to check even in parts, which are not counted as checked.
	LaterChecked        int `json:"later_checked,omitempty"`
	TooLargeEvenInParts int `json:"too_large_even_in_parts,omitempty"`
}

// Left is how many documents the round left for reason.
func (r RoundRecord) Left(reason LeftReason) int {
	for _, left := range r.LeftOver {
		if left.Reason == reason {
			return left.Documents
		}
	}
	return 0
}

// AppendRound adds the line for one round.
func (r *Record) AppendRound(round RoundRecord) error {
	if round.Commit == "" || round.At.IsZero() {
		return errors.New("a line saying what a round of checks did needs its commit and a time")
	}
	for _, left := range round.LeftOver {
		if !left.Reason.Valid() || left.Documents < 0 {
			return fmt.Errorf("a round of checks left %d document(s) for %q, which is not one of the reasons a round records", left.Documents, left.Reason)
		}
	}
	round.SchemaVersion, round.ProductID, round.Kind = RecordSchemaVersion, string(r.productID), RoundRecordKind
	encoded, err := json.Marshal(round)
	if err != nil {
		return err
	}
	if len(encoded) >= maxRecordLineBytes {
		return fmt.Errorf("the line for the round at %s is %d bytes, and a line may be %d", short(round.Commit), len(encoded), maxRecordLineBytes)
	}
	return r.appendLine(round.At, encoded)
}

// Rounds is every round recorded, oldest first.
func (r *Record) Rounds() ([]RoundRecord, error) {
	var rounds []RoundRecord
	err := r.eachLine(func(raw []byte) {
		var line RoundRecord
		if json.Unmarshal(raw, &line) != nil || line.Kind != RoundRecordKind ||
			line.SchemaVersion != RecordSchemaVersion || line.ProductID != string(r.productID) || line.Commit == "" {
			return
		}
		rounds = append(rounds, line)
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(rounds, func(i, j int) bool { return rounds[i].At.Before(rounds[j].At) })
	return rounds, nil
}

// MissedRoundsWindow is how far back the line on checks missed counts rounds.
const MissedRoundsWindow = 24 * time.Hour

// MissedChecks is what `yoyo status` and `yoyo document due` say about checks
// missed: the documents behind the code with no check since their code
// changed, the oldest of them, and what the rounds of the last 24 hours did.
type MissedChecks struct {
	// Behind is how many documents are behind the code with no check since a
	// commit changed code they cover, and OldestSince when the oldest of them
	// fell behind, the zero time where none is.
	Behind      int       `json:"behind"`
	OldestSince time.Time `json:"oldest_since,omitzero"`
	// Rounds is how many rounds ended in the window, Checks how many documents
	// they checked, and LeftOver what they left over, by why, each round
	// counted on its own, so a document left by two rounds counts twice.
	Rounds   int        `json:"rounds"`
	Checks   int        `json:"checks"`
	LeftOver []LeftOver `json:"left_over,omitempty"`
	// Paused is why the latest of those rounds stopped, where the operator's
	// pause stopped it.
	Paused string `json:"paused,omitempty"`
	// NextWeek is when the next week's budget begins, said where a round left
	// documents for the budget or the reserve.
	NextWeek time.Time `json:"next_week,omitzero"`
	// LaterChecked and TooLargeEvenInParts add up the rounds' own counts of
	// documents recorded earlier as too large that they checked, and of those
	// they recorded as too large to check even in parts.
	LaterChecked        int `json:"later_checked,omitempty"`
	TooLargeEvenInParts int `json:"too_large_even_in_parts,omitempty"`
	// WaitingTooLarge is how many documents are left for a later check
	// because their document or change was too large to send, and
	// LongestWaiting and WaitingSince the one left longest and since when.
	WaitingTooLarge int       `json:"waiting_too_large,omitempty"`
	LongestWaiting  string    `json:"longest_waiting,omitempty"`
	WaitingSince    time.Time `json:"waiting_since,omitzero"`
}

// MissedChecksOf works the line out from the standings of the documents at
// the target branch's head, the rounds recorded, and the time now. nextWeek
// is when the next week's budget for document upkeep begins, the zero time
// where it is not known.
func MissedChecksOf(standings []doccoverage.Standing, rounds []RoundRecord, now time.Time, nextWeek time.Time) MissedChecks {
	var missed MissedChecks
	for _, standing := range standings {
		if standing.TooLarge && !standing.TooLargeEvenInParts && standing.Document.DescribesCode() {
			missed.WaitingTooLarge++
			if missed.LongestWaiting == "" || standing.DueSince.Before(missed.WaitingSince) {
				missed.LongestWaiting, missed.WaitingSince = standing.Document.ID, standing.DueSince
			}
		}
		if !standing.Behind() || !standing.Document.DescribesCode() {
			continue
		}
		missed.Behind++
		if !standing.BehindSince.IsZero() && (missed.OldestSince.IsZero() || standing.BehindSince.Before(missed.OldestSince)) {
			missed.OldestSince = standing.BehindSince
		}
	}
	since := now.Add(-MissedRoundsWindow)
	counts := map[LeftReason]int{}
	for _, round := range rounds {
		if round.At.Before(since) || round.At.After(now) {
			continue
		}
		missed.Rounds++
		missed.Checks += round.Checked
		missed.Paused = round.Paused
		missed.LaterChecked += round.LaterChecked
		missed.TooLargeEvenInParts += round.TooLargeEvenInParts
		for _, left := range round.LeftOver {
			counts[left.Reason] += left.Documents
		}
	}
	for _, reason := range LeftReasons() {
		if counts[reason] > 0 {
			missed.LeftOver = append(missed.LeftOver, LeftOver{Reason: reason, Documents: counts[reason]})
		}
	}
	if counts[LeftBudget]+counts[LeftReserve] > 0 {
		missed.NextWeek = nextWeek
	}
	return missed
}

// Line is the one line `yoyo status` and `yoyo document due` show, with times
// in local time and the zone named.
func (m MissedChecks) Line() string {
	var out strings.Builder
	out.WriteString("document checks: ")
	switch m.Behind {
	case 0:
		out.WriteString("no document is behind the code with no check since its code changed")
	case 1:
		out.WriteString("1 document is behind the code with no check since its code changed")
	default:
		fmt.Fprintf(&out, "%d documents are behind the code with no check since their code changed", m.Behind)
	}
	if m.Behind > 0 && !m.OldestSince.IsZero() {
		fmt.Fprintf(&out, ", the oldest since %s", m.OldestSince.Local().Format("Jan 2 15:04 MST"))
	}
	if m.Rounds == 0 {
		out.WriteString("; no round of checks was made in the last 24 hours")
		out.WriteString(m.waitingWords())
		return out.String()
	}
	fmt.Fprintf(&out, "; in the last 24 hours, %s %s made in %s", countOf(m.Checks, "check", "checks"), wasWere(m.Checks), countOf(m.Rounds, "round", "rounds"))
	said := make([]string, 0, len(m.LeftOver)+2)
	if len(m.LeftOver) == 0 {
		said = append(said, "nothing was left over")
	}
	for _, left := range m.LeftOver {
		said = append(said, leftWords(left))
	}
	if m.LaterChecked > 0 {
		said = append(said, fmt.Sprintf("%s recorded earlier as too large %s checked", countOf(m.LaterChecked, "document", "documents"), wasWere(m.LaterChecked)))
	}
	if m.TooLargeEvenInParts > 0 {
		said = append(said, fmt.Sprintf("%s %s recorded as too large to check even in parts, and should cover less code or be split", countOf(m.TooLargeEvenInParts, "document", "documents"), wasWere(m.TooLargeEvenInParts)))
	}
	switch len(said) {
	case 1:
		out.WriteString(", and " + said[0])
	default:
		out.WriteString(", " + strings.Join(said[:len(said)-1], ", ") + ", and " + said[len(said)-1])
	}
	if !m.NextWeek.IsZero() {
		fmt.Fprintf(&out, "; the next week's budget begins %s", m.NextWeek.Local().Format("Mon Jan 2 15:04 MST"))
	}
	if m.Paused != "" {
		out.WriteString("; the latest round stopped, and the checks it left are made once the pause lifts, because " + m.Paused)
	}
	out.WriteString(m.waitingWords())
	return out.String()
}

// waitingWords is the clause on documents left for a later check because
// their document or change was too large, empty where none is.
func (m MissedChecks) waitingWords() string {
	if m.WaitingTooLarge == 0 {
		return ""
	}
	clause := fmt.Sprintf("; %s %s left for a later check because %s too large to send", countOf(m.WaitingTooLarge, "document", "documents"), isAre(m.WaitingTooLarge), itsTheir(m.WaitingTooLarge))
	if m.LongestWaiting != "" {
		clause += ", the longest left " + m.LongestWaiting
		if !m.WaitingSince.IsZero() {
			clause += ", since " + m.WaitingSince.Local().Format("Jan 2 15:04 MST")
		}
	}
	return clause
}

func isAre(count int) string {
	if count == 1 {
		return "is"
	}
	return "are"
}

func itsTheir(count int) string {
	if count == 1 {
		return "it or the change to its code was"
	}
	return "they or the changes to their code were"
}

// leftWords says how many documents were left for one reason.
func leftWords(left LeftOver) string {
	documents := countOf(left.Documents, "document", "documents")
	verb := wasWere(left.Documents)
	switch left.Reason {
	case LeftRoundLimit:
		return fmt.Sprintf("%s %s left for a later round because a round reached its limit", documents, verb)
	case LeftReserve:
		return fmt.Sprintf("%s %s left because what remains of the week's budget is kept for the daily pass", documents, verb)
	case LeftBudget:
		return fmt.Sprintf("%s %s left because the week's budget for document upkeep is spent", documents, verb)
	case LeftPaused:
		return fmt.Sprintf("%s %s not checked because of the operator's pause", documents, verb)
	}
	return fmt.Sprintf("%s %s too large to send", documents, verb)
}

func countOf(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}

func wasWere(count int) string {
	if count == 1 {
		return "was"
	}
	return "were"
}
