package maystart

// Whether a document is inside an open epic: the one test that decides, while
// epic mode is on, whether a document may be written, and that the start of its
// quick check is to be judged by (docs/designs/design-document-upkeep.md,
// section 7). A document is inside when it answers an open epic or a member of
// one, or when the code it covers overlaps the code a member of an open epic
// touches. The code a member touches is worked out by whoever builds the Scope
// (section 3 says how); this file only compares.

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// MaxListedMembers is how many open members a refusal, or a wake about a
// document kept waiting, lists by name.
const MaxListedMembers = 20

// Scope is the open epics a document is judged against, read once. It is empty
// while epic mode is off, and then every document is inside.
type Scope struct {
	// On is epic mode being on.
	On    bool
	Epics []ScopeEpic
}

// ScopeEpic is one open epic and its open members, in backlog order.
type ScopeEpic struct {
	ID      string
	Title   string
	Members []ScopeMember
}

// ScopeMember is one open member of an open epic.
type ScopeMember struct {
	ID    string
	Title string
	// ForWriter says the member waits on the role writing the document: for the
	// architect, it carries the needs-design label; for any role, its executor
	// is that role's conversation. Such members are listed first.
	ForWriter bool
	// Touches is the code the member touches: the paths its text and the
	// documents answering it name before it has a run, and the paths its runs
	// changed after.
	Touches []string
}

// Inside is why a document is inside: the open epics or members it answers, and
// the members whose code it covers. Both are empty for a document outside.
type Inside struct {
	Answered []string
	Covered  []string
}

// Holds reports a document that is inside.
func (i Inside) Holds() bool { return len(i.Answered) > 0 || len(i.Covered) > 0 }

// Inside tests one document, by the items it answers and the paths it covers.
// While epic mode is off every document is inside, and nothing is named.
func (s Scope) Inside(answers, covers []string) (Inside, bool) {
	if !s.On {
		return Inside{}, true
	}
	var inside Inside
	for _, item := range answers {
		item = strings.TrimSpace(item)
		if s.Holds(item) && !slices.Contains(inside.Answered, item) {
			inside.Answered = append(inside.Answered, item)
		}
	}
	var cleaned []string
	for _, covered := range covers {
		if covered = path.Clean(strings.Trim(strings.TrimSpace(covered), "/")); covered != "" && covered != "." {
			cleaned = append(cleaned, covered)
		}
	}
	if len(cleaned) > 0 {
		document := []doccoverage.Document{{Covers: cleaned}}
		for _, epic := range s.Epics {
			for _, member := range epic.Members {
				if len(doccoverage.ForPaths(document, member.Touches)) > 0 && !slices.Contains(inside.Covered, member.ID) {
					inside.Covered = append(inside.Covered, member.ID)
				}
			}
		}
	}
	return inside, inside.Holds()
}

// Holds reports an open epic, or an open member of one, by identifier.
func (s Scope) Holds(item string) bool {
	for _, epic := range s.Epics {
		if epic.ID == item {
			return true
		}
		for _, member := range epic.Members {
			if member.ID == item {
				return true
			}
		}
	}
	return false
}

// Members lists the open epics, each by title and identifier, and up to
// MaxListedMembers of their open members, those waiting on the writer's role
// first and then the rest in backlog order, saying how many were left out. It is
// what a refused write is told, so the role can name one in the same reply.
func (s Scope) Members() string {
	var out strings.Builder
	out.WriteString("The open epics:\n")
	type listed struct {
		member ScopeMember
		epic   string
	}
	var first, rest []listed
	for _, epic := range s.Epics {
		fmt.Fprintf(&out, "- %s (%s), %s\n", epic.Title, epic.ID, countMembers(len(epic.Members)))
		for _, member := range epic.Members {
			if member.ForWriter {
				first = append(first, listed{member, epic.ID})
			} else {
				rest = append(rest, listed{member, epic.ID})
			}
		}
	}
	all := append(first, rest...)
	if len(all) == 0 {
		out.WriteString("No open epic has an open member, so name an epic itself.\n")
		return out.String()
	}
	out.WriteString("Their open members, those waiting on you first:\n")
	for index, each := range all {
		if index == MaxListedMembers {
			fmt.Fprintf(&out, "- and %d more not listed\n", len(all)-MaxListedMembers)
			break
		}
		waits := ""
		if each.member.ForWriter {
			waits = ", waiting on you"
		}
		fmt.Fprintf(&out, "- %s (%s), in epic %s%s\n", each.member.Title, each.member.ID, each.epic, waits)
	}
	out.WriteString("\"answers\" may also name an open epic itself.\n")
	return out.String()
}

// onlyChildLinks describes the one revision naming no open epic that is let
// through as it is written (addsOnlyChildLinks in internal/chat/childlinks.go),
// so that the role owing those links does not read that it would be refused.
const onlyChildLinks = "only adds links to the document's children that open follow-ups of yours ask for"

// Line is the one line that opens a writing role's turn while epic mode is on:
// the open epics and how many open members each has. It is empty while epic
// mode is off.
func (s Scope) Line() string {
	if !s.On {
		return ""
	}
	if len(s.Epics) == 0 {
		return "Epic mode is on and no epic is open, so every document you write is refused until the operator names one or turns epic mode off, except a revision that " + onlyChildLinks + ".\n"
	}
	var epics []string
	for _, epic := range s.Epics {
		epics = append(epics, fmt.Sprintf("%s (%s, %s)", epic.Title, epic.ID, countMembers(len(epic.Members))))
	}
	return "Epic mode is on. The open epics are " + strings.Join(epics, "; ") +
		". A document you write is refused unless \"answers\" names one of them or an open member, or \"covers\" lists code such a member changes, or it is a revision that " + onlyChildLinks + ".\n"
}

func countMembers(n int) string {
	if n == 1 {
		return "1 open member"
	}
	return fmt.Sprintf("%d open members", n)
}
