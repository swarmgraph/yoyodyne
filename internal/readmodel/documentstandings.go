package readmodel

// How every agreed passage of one document stands, for the Conflicts view on
// its page: the ones the product breaks, the ones nothing has checked, and the
// state of each side of a recorded contradiction
// (docs/designs/verification-made-real.md, rulings 5 and 7). Each state is the
// verification panel's (passageverification.go), worked out on every read and
// kept nowhere. The passages a failing check is evidence for are read here too,
// for the report the checks on main already file about it.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// DocumentStandings is how a document's agreed passages stand at Commit.
type DocumentStandings struct {
	Commit string `json:"commit"`
	// Says counts the agreed passages by state, in words.
	Says string `json:"says"`
	// Broken is each agreed passage with a piece of evidence that failed, and
	// NotChecked each whose state is not checked, both in reading order.
	Broken     []StandingPassage `json:"broken"`
	NotChecked []StandingPassage `json:"not_checked"`
	// Contradicted is the state of each side of a recorded contradiction that
	// has evidence named for it, by the identity of this document's passage or
	// the address of the other's, as ConflictEvidence gives them.
	Contradicted map[string]PassageStanding `json:"contradicted"`
	// HeaderUnread says the document's header could not be read, so what is
	// named for its passages is not known and none is listed.
	HeaderUnread bool `json:"header_unread,omitempty"`
}

// StandingPassage is one agreed passage in either list.
type StandingPassage struct {
	// Passage opens it: its identity, or its address where it has none.
	Passage string `json:"passage"`
	Heading string `json:"heading,omitempty"`
	// Opens is its first words.
	Opens    string            `json:"opens"`
	State    string            `json:"state"`
	Says     string            `json:"says"`
	Evidence []PassageEvidence `json:"evidence"`
	Unknown  []string          `json:"unknown"`
	Next     string            `json:"next"`
}

// ReadDocumentStandings is how the agreed passages of the document id names
// stand at the commit the reading was taken at. landings and read are as for
// ReadPassageVerification, and an id the tree does not hold is
// ErrNoSuchDocument.
func ReadDocumentStandings(ctx context.Context, reading DesignDocuments, id string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error), records VerificationRecords) (DocumentStandings, error) {
	line, found := reading.FindTreeDocument(id)
	if !found {
		return DocumentStandings{}, ErrNoSuchDocument
	}
	v := verifying{commit: reading.Commit, line: line, landings: landings, read: read, records: records}.remembering()
	if v.now = v.version(ctx, reading.Commit); v.now.problem != "" {
		return DocumentStandings{}, fmt.Errorf("read %s at %s: %s", line.Path, shortCommit(reading.Commit), v.now.problem)
	}
	standings := DocumentStandings{Commit: reading.Commit, Broken: []StandingPassage{}, NotChecked: []StandingPassage{}, Contradicted: map[string]PassageStanding{}}
	standings.HeaderUnread = v.now.headerProblem != ""
	var agreed, verified, partly int
	for _, passage := range v.now.passages {
		if !passage.Agreed || standings.HeaderUnread {
			continue
		}
		agreed++
		evidence := v.evidence(ctx, passage)
		state := v.standing(evidence)
		listed := StandingPassage{Passage: passage.Address, Heading: passage.Heading, Opens: openingWords(passage.Words), State: state.State, Says: state.Says, Evidence: evidence}
		if passage.ID != "" {
			listed.Passage = passage.ID
		}
		switch {
		case slices.ContainsFunc(evidence, func(each PassageEvidence) bool { return each.State == EvidenceFailed }):
			listed.Unknown, listed.Next = brokenUnknown(evidence), fmt.Sprintf("The %s, who admits the work that corrects it.", domain.RoleProductManager.Title())
			standings.Broken = append(standings.Broken, listed)
		case state.State == PassageNotChecked:
			listed.Unknown, listed.Next = v.uncheckedUnknown(passage, evidence)
			standings.NotChecked = append(standings.NotChecked, listed)
		case state.State == PassageVerified:
			verified++
		default:
			partly++
		}
	}
	for _, conflict := range documentConflicts(ctx, reading, line, v.now.passages, v.read) {
		for _, side := range conflict.sides {
			other := v.of(side.line, nil)
			other.now = other.version(ctx, reading.Commit)
			if passage, found := other.now.passageNamed(side.identity); found {
				standings.Contradicted[side.key] = *other.passageStanding(ctx, passage)
			}
		}
	}
	switch {
	case standings.HeaderUnread:
		standings.Says = "This document's header, which names the evidence for its passages, could not be read, so which of them the product breaks and which are not checked is not known."
	case agreed == 0:
		standings.Says = "This document has no agreed passages, and evidence is named only for agreed ones."
	default:
		said := []string{fmt.Sprintf("%d %s evidence that failed", len(standings.Broken), plural(len(standings.Broken), "has", "have")), fmt.Sprintf("%d verified", verified)}
		if partly > 0 {
			said = append(said, fmt.Sprintf("%d partly met, with nothing failed and a piece not checked", partly))
		}
		said = append(said, fmt.Sprintf("%d not checked", len(standings.NotChecked)))
		standings.Says = fmt.Sprintf("Of %s here: %s.", counted(agreed, "agreed passage", "agreed passages"), strings.Join(said, ", "))
	}
	return standings, ctx.Err()
}

// brokenUnknown is what is still not known of a passage with evidence that
// failed.
func brokenUnknown(evidence []PassageEvidence) []string {
	var unknown []string
	for _, each := range evidence {
		switch {
		case each.State == EvidenceNotChecked:
			unknown = append(unknown, fmt.Sprintf("What “%s” would show: it is not checked, because of this: %s.", each.Name, each.Reason))
		case each.State == EvidenceFailed && each.Kind == artifact.EvidenceCheck:
			unknown = append(unknown, fmt.Sprintf("Which change broke “%s”, and whether this passage is what failed in it: the whole check's result counts for the passage. The report of the failure names the commits since the check last passed.", each.Name))
		case each.State == EvidenceFailed:
			unknown = append(unknown, fmt.Sprintf("Which change broke “%s”: the result says only that it does not hold.", each.Name))
		}
	}
	return unknown
}

// uncheckedUnknown is what is not known of a passage nothing has checked, and
// who moves it next: whoever can give the first of its missing results.
func (v *verifying) uncheckedUnknown(passage artifact.PassageReading, evidence []PassageEvidence) ([]string, string) {
	owner := "The owner of this document, who names"
	if role, owned := artifact.Owner(artifact.Kind(v.line.Kind)); owned {
		owner = fmt.Sprintf("The %s, who owns this document and names", role.Title())
	}
	if len(evidence) == 0 {
		return []string{"What the product does about it: no test, check or review is named against it."}, owner + " the evidence for its passages."
	}
	entries := v.now.header.EvidenceFor(passage.ID)
	var unknown, next []string
	for i, each := range evidence {
		unknown = append(unknown, fmt.Sprintf("What “%s” would show: %s.", each.Name, each.Reason))
		var mover string
		switch entry := entries[i]; {
		case each.Reason == ReasonUnread || each.Reason == ReasonRefused:
			mover = fmt.Sprintf("The harness, which tries to read the result of “%s” again each time this is opened.", each.Name)
		case entry.Kind == artifact.EvidenceJudgment:
			mover = fmt.Sprintf("The %s, whose approval of a change made for this passage is a judgment of “%s”. One can also be recorded where the passage's evidence is shown.", domain.RoleReviewer.Title(), each.Name)
		case entry.Kind == artifact.EvidenceOutside:
			mover = fmt.Sprintf("The %s, who can read “%s”.", entry.Reader.Title(), each.Name)
		case v.main != nil && !slices.Contains(v.main.Here, entry.Names) && !slices.Contains(v.main.Forge, entry.Names):
			mover = fmt.Sprintf("%s evidence for its passages: the project declares no check by the name “%s” gives.", owner, each.Name)
		default:
			mover = fmt.Sprintf("The harness, at the next run of the check “%s” names on the main branch.", each.Name)
		}
		if !slices.Contains(next, mover) {
			next = append(next, mover)
		}
	}
	return unknown, strings.Join(next, " ")
}

// CheckedPassage is one agreed passage a check is evidence for, in words.
type CheckedPassage struct {
	Check, Says string
}

// PassagesOfChecks is every agreed passage that names one of checks as its
// evidence in the documents at a commit. files answers many files at that
// commit, leaving out any it does not hold. A document whose header cannot be
// read costs its own passages, which the error says beside the rest.
func PassagesOfChecks(ctx context.Context, tree []TreeDocument, commit string, checks []string,
	files func(ctx context.Context, commit string, paths []string) (map[string][]byte, error)) ([]CheckedPassage, error) {
	paths := make([]string, len(tree))
	for i, line := range tree {
		paths[i] = line.Path
	}
	held, err := files(ctx, commit, paths)
	if err != nil {
		return nil, fmt.Errorf("the documents at %s: %w", shortCommit(commit), err)
	}
	var found []CheckedPassage
	var problems []error
	for _, line := range tree {
		// Most documents name no evidence, and need no parsing to say so.
		if !bytes.Contains(held[line.Path], []byte("\nevidence:")) {
			continue
		}
		version := readVersion(ctx, commit, line, func(context.Context, string, string) ([]byte, error) { return held[line.Path], nil })
		if version.headerProblem != "" {
			problems = append(problems, fmt.Errorf("the header of %s: %s", line.Path, version.headerProblem))
			continue
		}
		for _, passage := range version.passages {
			for _, entry := range version.header.EvidenceFor(passage.ID) {
				if passage.Agreed && entry.Kind == artifact.EvidenceCheck && slices.Contains(checks, entry.Names) {
					each := CheckedPassage{Check: entry.Names, Says: passageName(line, passage)}
					if !slices.Contains(found, each) {
						found = append(found, each)
					}
				}
			}
		}
	}
	return found, errors.Join(problems...)
}
