// Package crossing is what the tests that hold the list of handoffs share: the
// comparison a test makes once it has carried work across an entry, and the rule
// that every member of a closed list is either named by an entry or hands
// nothing over for a stated reason. Only tests import it.
package crossing

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

// Crossed compares an entry with what a test saw when it carried work through
// the real code: who or what gave the work, and who got it. named is the role
// the work itself names, for an entry that turns on it: the owner of a document,
// or the role an item says carries it.
func Crossed(t testing.TB, id handoffs.ID, gave handoffs.Giver, took handoffs.Party, named ...domain.AgentRole) {
	t.Helper()
	for _, problem := range Problems(handoffs.Find(id), gave, took, named...) {
		t.Errorf("handoff %q: %s", id, problem)
	}
}

// Problems is where an entry and what was seen differ.
func Problems(entry handoffs.Entry, gave handoffs.Giver, took handoffs.Party, named ...domain.AgentRole) []string {
	if entry.ID == "" {
		return []string{"the list has no such entry"}
	}
	role := domain.AgentRole("")
	if len(named) > 0 {
		role = named[0]
	}
	var problems []string
	if want := entry.Gives.In(role); gave != want {
		problems = append(problems, fmt.Sprintf("the work came from %+v, and the entry says %+v", gave, want))
	}
	if want := entry.Takes.To(role); took != want {
		problems = append(problems, fmt.Sprintf("the work went to %q, and the entry says %q", took, want))
	}
	return problems
}

// ItemGoesTo is who takes an item the tracker was given, read from the executor
// it was created with.
func ItemGoesTo(executor domain.WorkItemExecutor) handoffs.Party {
	if executor.DeveloperRun() {
		return handoffs.Role(domain.RoleDeveloper)
	}
	return handoffs.Of(ownership.Resolve(ownership.KindCarriedItem, ownership.Record{Role: executor.Role()}).Owner)
}

// NamedIn is the role a line people read names right after some words of it, and
// nobody where it names none there.
func NamedIn(line, after string) handoffs.Party {
	_, rest, _ := strings.Cut(strings.ToLower(line), strings.ToLower(after))
	for _, role := range domain.Roles() {
		if strings.HasPrefix(rest, strings.ToLower(role.Title())) {
			return handoffs.Role(role)
		}
	}
	return ""
}

// Member is what one member of a closed list, or one call in the source, comes
// to: the entries it is part of, or why it hands nothing over.
type Member struct {
	Entries []handoffs.ID
	Why     string
}

// By is a member that is part of these entries.
func By(entries ...handoffs.ID) Member { return Member{Entries: entries} }

// Nothing is a member that hands nothing over, and why.
func Nothing(why string) Member { return Member{Why: why} }

// MemberProblems is what is wrong between a closed list's members and the table
// that says what each comes to: a member the table leaves out, one it has that
// the list has not, and one that names an entry that is not there or names
// neither an entry nor a reason.
func MemberProblems(members []string, table map[string]Member) []string {
	var problems []string
	for _, member := range members {
		if _, ok := table[member]; !ok {
			problems = append(problems, member+" is named by no handoff: add the entry it belongs to, or say here why it hands nothing over")
		}
	}
	for member, says := range table {
		if !slices.Contains(members, member) {
			problems = append(problems, member+" is in the table and no longer on the list: take it out")
		}
		if (len(says.Entries) == 0) == (says.Why == "") {
			problems = append(problems, member+" needs either the handoffs it is part of or the reason it hands nothing over")
		}
		for _, id := range says.Entries {
			if handoffs.Find(id).ID == "" {
				problems = append(problems, fmt.Sprintf("%s names handoff %q, which is not on the list", member, id))
			}
		}
	}
	slices.Sort(problems)
	return problems
}
