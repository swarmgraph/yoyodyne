package amendment

// Whether two proposed changes are one argument said twice. A run compares what
// its developer proposes again on a repair attempt, and a conversation what it
// proposes while an earlier proposal waits, by the one measure here.

import (
	"strings"
	"unicode"
)

// argument is a recorded proposal reduced to what decides whether the
// next one is the same argument: the document it is about, and the content words
// of what it asks for. The reasoning is deliberately no part of it — a developer
// that restates its case differently is making the same request, and treating
// that as new would defeat the whole of this.
//
// The change may be reworded too, because an agent writes its block again from
// scratch rather than copying the one before it, so the comparison is over the
// words the two share rather than the literal text.
type argument struct {
	artifact string
	// words is the change with its function words removed, which is what carries
	// the request. Those words are what any two pieces of English prose share
	// whatever they say, so leaving them in raises every pair's likeness toward
	// every other's and narrows the gap being read.
	words map[string]bool
	// folded is the change itself, for the proposal whose wording is function
	// words and nothing else. There is no request left to compare there, so the
	// only safe reading of it is the literal one.
	folded string
}

// RestatementLikeness is how alike two changes to one document must be
// to be one argument: the share of content words they have in common, counted
// over the words in either of them.
//
// It is measured rather than guessed, from the pairs of proposals
// internal/orchestrator/amendments_test.go quotes: the pairs an owner decided as
// one argument score 0.47 and 0.97, and the closest pair decided as two scores
// 0.28. It sits nearer the duplicates than the midpoint because the two errors
// do not cost the same: letting a restatement through costs the owner a second
// copy of an argument, and folding two arguments into one costs the second of
// them its decision.
const RestatementLikeness = 0.4

func argumentOf(proposal Proposal) argument {
	return argument{
		artifact: proposal.Artifact,
		words:    contentWords(proposal.Change),
		folded:   strings.Join(strings.Fields(strings.ToLower(proposal.Change)), " "),
	}
}

// Restates reports whether two proposals ask for the same thing. Two changes to
// different documents are never one argument however alike they read: the owner
// decides them one document at a time, and a document is the one thing about a
// proposal the agent does not get to assert loosely.
func Restates(recorded, proposed Proposal) bool {
	return Likeness(recorded, proposed) >= RestatementLikeness
}

// Likeness is how alike two proposals read, from 0 to 1: the share of content
// words their changes have in common, 0 for changes to different documents, and
// for a change with no content words either 1 or 0 as the two read literally the
// same or not. It is what a dropped restatement is recorded with, so whoever
// doubts a fold can see how close to the boundary it was.
func Likeness(recordedProposal, proposedProposal Proposal) float64 {
	recorded, proposed := argumentOf(recordedProposal), argumentOf(proposedProposal)
	if recorded.artifact != proposed.artifact {
		return 0
	}
	if len(recorded.words) == 0 || len(proposed.words) == 0 {
		if recorded.folded == proposed.folded {
			return 1
		}
		return 0
	}
	shared := 0
	for word := range proposed.words {
		if recorded.words[word] {
			shared++
		}
	}
	union := len(recorded.words) + len(proposed.words) - shared
	return float64(shared) / float64(union)
}

// contentWords is the change reduced to the words that carry the
// request: lower-cased, split on everything that is not a letter or a digit, and
// with the function words below dropped.
func contentWords(change string) map[string]bool {
	words := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(change), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if !functionWords[word] {
			words[word] = true
		}
	}
	return words
}

// functionWords are the English words a proposal shares with every other
// proposal because it is a sentence, rather than because it asks for the same
// thing. It is articles, conjunctions, prepositions, pronouns, and auxiliaries,
// and deliberately nothing from this product's own vocabulary: a list that
// dropped "design" or "grant" would be tuning the comparison on the arguments it
// has already seen.
var functionWords = func() map[string]bool {
	words := map[string]bool{}
	for _, word := range strings.Fields(`a about an and any are as at be been being between both but by
can could did do does each every for from had has have if in into is it its may
might must no nor not of on onto or other over own s same should so some such
than that the their them then there these they this those to under until up was
were what when where which while who whom whose will with within would`) {
		words[word] = true
	}
	return words
}()
