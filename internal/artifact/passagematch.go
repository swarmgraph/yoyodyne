package artifact

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// This file gives each agreed passage an identity that survives rewording
// (docs/designs/passage-identity.md, sections 2 to 4). When a revision its
// owner wrote is recorded, the agreed passages of the new text are matched
// with the header's entries from the revision before. A certain match keeps
// the identity; what is left is new or removed where only one side has
// anything left, and is the owning role's to say where both do. The match is
// run when the write is checked, so an uncertain one is refused back to the
// role in the same message, and again when the revision is recorded, on the
// text actually recorded.

// PassageClaim is what a role says in a write about one passage of the new
// text, by its address (passage-identity, section 4): that it continues an
// earlier passage, by that passage's identity; that it is new; or that it is
// agreed where no agreed heading covers it.
type PassageClaim struct {
	At        string `json:"at"`
	Continues string `json:"continues,omitempty"`
	New       bool   `json:"new,omitempty"`
	Agreed    bool   `json:"agreed,omitempty"`
}

// passageFirstWords is how many of a passage's words its header entry keeps.
const passageFirstWords = 8

// passageClaimProblems reports what makes a write's passages field unusable
// whatever document it names.
func passageClaimProblems(claims []PassageClaim) []error {
	var problems []error
	if len(claims) > MaxPassageEntries {
		problems = append(problems, fmt.Errorf("passages names %d passages, limit is %d", len(claims), MaxPassageEntries))
	}
	named, continuing := map[string]bool{}, map[string]bool{}
	for index, claim := range claims {
		at := strings.TrimSpace(claim.At)
		continues := strings.TrimSpace(claim.Continues)
		switch {
		case at == "" || len(at) > MaxPassageAddressBytes:
			problems = append(problems, fmt.Errorf("passages[%d] at must name a passage by its address, such as rules-that-must-hold/3", index))
		case named[at]:
			problems = append(problems, fmt.Errorf("passages names %s twice", at))
		case continues != "" && !passageID.MatchString(continues):
			problems = append(problems, fmt.Errorf("passages[%d] continues %q is not a passage's identity, which reads like p12.3", index, continues))
		case continues != "" && claim.New:
			problems = append(problems, fmt.Errorf("passages[%d] says %s both continues %s and is new; it is one or the other", index, at, continues))
		case continues != "" && continuing[continues]:
			problems = append(problems, fmt.Errorf("passages says two passages continue %s; one passage continues it, and the other is new", continues))
		case continues == "" && !claim.New && !claim.Agreed:
			problems = append(problems, fmt.Errorf("passages[%d] says nothing about %s; give it \"continues\", \"new\" or \"agreed\"", index, at))
		}
		named[at], continuing[continues] = true, continues != ""
	}
	return problems
}

// MatchPassages is the header's passages field for a revision of a document
// of kind, numbered revision: before is the text as it was, with entries the
// header's field for it, after the text being recorded, and claims what the
// role said in its write. It refuses, in words the role can act on, a
// revision whose passages cannot be matched with certainty and a claim that
// names nothing or contradicts a certain match. A creation has no entries and
// no text before it, so every agreed passage in it is new.
func MatchPassages(id string, kind Kind, entries []PassageEntry, before, after string, claims []PassageClaim, revision int) ([]PassageEntry, error) {
	if kind == KindInvariant {
		// An invariant keeps its own form and carries no identities (section 1).
		return nil, nil
	}
	oldText := map[string]passageText{}
	for _, each := range passageTexts(kind, before) {
		oldText[each.Address] = each
	}
	known := map[string]int{}
	for index, entry := range entries {
		known[entry.ID] = index
	}
	news := passageTexts(kind, after)
	at := map[string]int{}
	for index, each := range news {
		at[each.Address] = index
	}
	claimed := map[int]PassageClaim{}
	var problems []error
	for _, claim := range claims {
		claim.At, claim.Continues = strings.TrimSpace(claim.At), strings.TrimSpace(claim.Continues)
		index, found := at[claim.At]
		if !found {
			problems = append(problems, fmt.Errorf("passages names %s, and the new text has no passage there", claim.At))
			continue
		}
		if _, found := known[claim.Continues]; claim.Continues != "" && !found {
			problems = append(problems, fmt.Errorf("passages says %s continues %s, and the header holds no passage %s", claim.At, claim.Continues, claim.Continues))
			continue
		}
		claimed[index] = claim
	}
	if err := errors.Join(problems...); err != nil {
		return nil, fmt.Errorf("artifact %q: %w", id, err)
	}

	// Which new passages take part: those agreed by a heading, those the role
	// marks agreed, and, for an entry that was marked, any passage under its
	// heading, so a marked passage is matched through revisions like any other.
	agreed := func(index int) bool { return news[index].Agreed || claimed[index].Agreed }
	oldWords, oldHeadings := make([]string, len(entries)), make([]string, len(entries))
	for index, entry := range entries {
		oldWords[index] = entry.Words
		if text, found := oldText[entry.At]; found {
			oldWords[index], oldHeadings[index] = text.words, text.heading
		}
	}
	candidates := func(o, n int) bool {
		if !agreed(n) && !entries[o].Marked {
			return false
		}
		if headingOf(entries[o].At) != headingOf(news[n].Address) {
			return false
		}
		return sharedHalf(oldWords[o], news[n].words)
	}
	matchOf := map[int]int{} // new index to entry index
	matched := map[int]bool{}
	// A passage at the same address with the same words is the same passage,
	// whatever else under its heading resembles it.
	for o, entry := range entries {
		if n, found := at[entry.At]; found && news[n].words == oldWords[o] && (agreed(n) || entry.Marked) {
			matchOf[n], matched[o] = o, true
		}
	}
	for o := range entries {
		if matched[o] {
			continue
		}
		only := -1
		for n := range news {
			if _, taken := matchOf[n]; taken || !candidates(o, n) {
				continue
			}
			if only >= 0 {
				only = -2
				break
			}
			only = n
		}
		if only < 0 {
			continue
		}
		rivals := 0
		for other := range entries {
			if !matched[other] && candidates(other, only) {
				rivals++
			}
		}
		if rivals == 1 {
			matchOf[only], matched[o] = o, true
		}
	}

	for n, claim := range claimed {
		o, certain := matchOf[n]
		switch {
		case certain && claim.New:
			problems = append(problems, fmt.Errorf("passages says %s is new, and it certainly continues %s; leave it out or say it continues %s", claim.At, entries[o].ID, entries[o].ID))
		case certain && claim.Continues != "" && claim.Continues != entries[o].ID:
			problems = append(problems, fmt.Errorf("passages says %s continues %s, and it certainly continues %s", claim.At, claim.Continues, entries[o].ID))
		case !certain && claim.Continues != "" && matched[known[claim.Continues]]:
			problems = append(problems, fmt.Errorf("passages says %s continues %s, and %s is certainly continued by another passage", claim.At, claim.Continues, claim.Continues))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return nil, fmt.Errorf("artifact %q: %w", id, err)
	}

	var leftNew, leftOld []int
	for n := range news {
		if _, done := matchOf[n]; !done && agreed(n) {
			leftNew = append(leftNew, n)
		}
	}
	continued := map[int]bool{}
	for _, claim := range claimed {
		if claim.Continues != "" {
			continued[known[claim.Continues]] = true
		}
	}
	for o := range entries {
		if !matched[o] && !continued[o] {
			leftOld = append(leftOld, o)
		}
	}
	if len(leftNew) > 0 && len(leftOld) > 0 {
		var unnamed []int
		for _, n := range leftNew {
			if claim, said := claimed[n]; !said || (claim.Continues == "" && !claim.New) {
				unnamed = append(unnamed, n)
			}
		}
		if len(unnamed) > 0 {
			return nil, uncertainPassages(id, entries, oldWords, oldHeadings, leftOld, news, unnamed)
		}
	}

	var result []PassageEntry
	fresh := 0
	used := map[int]bool{}
	for n, each := range news {
		claim := claimed[n]
		o, keeps := matchOf[n]
		if !keeps && claim.Continues != "" {
			o, keeps = known[claim.Continues], true
		}
		if !keeps && !agreed(n) {
			continue
		}
		entry := PassageEntry{At: each.Address, Words: firstWordsOf(each.words), Changed: revision}
		if keeps && !used[o] {
			used[o] = true
			entry.ID, entry.Marked = entries[o].ID, entries[o].Marked || claim.Agreed
			if each.words == oldWords[o] {
				entry.Changed = entries[o].Changed
			}
		} else {
			fresh++
			entry.ID = "p" + strconv.Itoa(revision) + "." + strconv.Itoa(fresh)
			entry.Marked = claim.Agreed && !each.Agreed
		}
		if entry.Marked && each.Agreed {
			// A heading that now covers a passage once marked agrees it anyway.
			entry.Marked = false
		}
		result = append(result, entry)
	}
	return result, nil
}

// uncertainPassages is the refusal of a revision whose passages cannot be
// matched with certainty, naming each passage left on either side in words:
// its heading and its first words, the earlier ones by identity and the new
// ones by address, with the field that settles it.
func uncertainPassages(id string, entries []PassageEntry, oldWords, oldHeadings []string, leftOld []int, news []passageText, unnamed []int) error {
	var said strings.Builder
	fmt.Fprintf(&said, "artifact %q: its agreed passages cannot be matched with certainty to the ones before this revision, because a passage was reworded, replaced, moved, split or joined in a way the harness cannot tell apart.", id)
	said.WriteString(" The earlier passages no new passage certainly continues:")
	for _, o := range leftOld {
		fmt.Fprintf(&said, " %s, under %s, which read %q;", entries[o].ID, headingWords(entries[o].At, oldHeadings[o]), firstWordsOf(oldWords[o]))
	}
	said.WriteString(" The new passages that continue none of them for certain:")
	for _, n := range unnamed {
		fmt.Fprintf(&said, " %s, under %s, which reads %q;", news[n].Address, headingWords(news[n].Address, news[n].heading), firstWordsOf(news[n].words))
	}
	said.WriteString(` Write the document again with "passages" saying, for each new passage, which earlier passage it continues, such as {"at":"` + news[unnamed[0]].Address + `","continues":"` + entries[leftOld[0]].ID + `"}, or that it is new, {"at":"` + news[unnamed[0]].Address + `","new":true}. An earlier passage nothing continues is removed.`)
	return errors.New(said.String())
}

// headingWords names the heading a passage sits under, in words where the
// text gives them and by its anchor otherwise.
func headingWords(address, heading string) string {
	if heading != "" {
		return "“" + heading + "”"
	}
	if anchor := headingOf(address); anchor != "top" {
		return "the heading " + anchor
	}
	return "no heading"
}

// headingOf is the anchor part of a passage's address.
func headingOf(address string) string {
	if cut := strings.LastIndex(address, "/"); cut >= 0 {
		return address[:cut]
	}
	return address
}

// sharedHalf reports whether at least half of two passages' words are shared,
// counting words without case or punctuation and dividing by the longer
// passage's count (section 3).
func sharedHalf(one, other string) bool {
	a, b := matchWords(one), matchWords(other)
	longer := max(len(a), len(b))
	if longer == 0 {
		return false
	}
	counts := map[string]int{}
	for _, word := range a {
		counts[word]++
	}
	shared := 0
	for _, word := range b {
		if counts[word] > 0 {
			counts[word]--
			shared++
		}
	}
	return 2*shared >= longer
}

func matchWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
}

// firstWordsOf is a passage's first eight words, as its header entry keeps
// them, cut to the entry's limit at a whole character.
func firstWordsOf(words string) string {
	var first []string
	for _, word := range strings.Fields(words) {
		if len(first) == passageFirstWords {
			break
		}
		first = append(first, word)
	}
	return oneline.Bound(strings.Join(first, " "), MaxPassageWordsBytes)
}

// WithIdentities is passages with what the header's entries record of each:
// its identity, the revision that last changed it, whether its owner marked
// it agreed, and, where that revision is revision, the one being read, and
// the passage was first written earlier, that it was reworded in it.
func WithIdentities(passages []Passage, entries []PassageEntry, revision int) []Passage {
	byAddress := map[string]PassageEntry{}
	for _, entry := range entries {
		byAddress[entry.At] = entry
	}
	out := make([]Passage, len(passages))
	for index, passage := range passages {
		if entry, found := byAddress[passage.Address]; found {
			passage.ID, passage.Changed = entry.ID, entry.Changed
			if entry.Marked && !passage.Agreed {
				passage.Agreed, passage.AgreedBy = true, "marked"
			}
			if entry.Changed == revision && !strings.HasPrefix(entry.ID, "p"+strconv.Itoa(revision)+".") {
				passage.Reworded = revision
			}
		}
		out[index] = passage
	}
	return out
}
