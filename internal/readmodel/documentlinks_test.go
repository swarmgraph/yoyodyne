package readmodel

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

func linksFixture() DesignDocuments {
	return DesignDocuments{Commit: "abc", Tree: []TreeDocument{
		{ID: "brief", Title: "Product brief", Kind: "brief", Path: "docs/product/brief.md", Address: "/documents/brief"},
		{ID: "goals", Title: "Goals", Kind: "goals", Path: "docs/product/goals.md", Parent: "brief", Supports: []string{"brief"}, Address: "/documents/goals"},
		{ID: "rules", Title: "Operating rules", Kind: "rules", Path: "docs/product/rules.md", Parent: "brief", Address: "/documents/rules"},
		{ID: "lending", Title: "Lending: how a tool is lent", Kind: "part", Path: "docs/parts/lending.md", Covers: []string{"src/lending", "src/lending_test.py"}, Address: "/documents/lending"},
		{ID: "queue", Title: "Queue", Kind: "design", Path: "docs/designs/queue.md", Parent: "lending", Address: "/documents/queue"},
		{ID: "fees", Title: "Fees", Kind: "design", Path: "docs/designs/fees.md", Address: "/documents/fees"},
		{ID: "gone", Title: "Gone", Kind: "design", Path: "docs/designs/gone.md", Address: "/documents/gone"},
	}, Documents: []DesignDocument{{ID: "queue", Contradictions: []doccoverage.Contradiction{
		{Lower: "queue", Upper: "lending", LowerPassage: "the queue is **first come**, first served", UpperPassage: "words the part no longer holds at all"},
	}}}, texts: map[string]string{
		"brief":   "# Product brief\n\n## Goals\n\n- **Neighbours share what they own.** Tools are lent.\n",
		"goals":   "# Goals\n\n## Goals\n\n- [lend] A neighbour can borrow a tool.\n  *Supports: neighbours share what they own.*\n",
		"rules":   "# Rules\n\n## Rules\n\n- Nobody pays twice.\n",
		"lending": "# Lending\n\nIt follows [the fees](../designs/fees.md), and lists [the queue](../designs/queue.md).\n\n## Rules that must hold\n\n1. A tool is lent once.\n",
		"queue":   "# Queue\n\nThe queue is first come, first served.\n\nIt keeps [a rule](../parts/lending.md#rules-that-must-hold) and [no document](../../src/lending).\n\nNothing here links anywhere.\n",
		"fees":    "# Fees\n\nFees follow [the rules](../product/rules.md) and [a goal](../product/goals.md).\n\n| Table |\n| --- |\n| [the queue](queue.md) |\n",
	}}
}

// linksSaid is each link of the thing key names, as "from | says | to", with a
// question mark on a suggested one.
func linksSaid(t *testing.T, reading DesignDocuments, key string) []string {
	t.Helper()
	links, err := ReadPassageLinks(context.Background(), reading, key, func(context.Context, string, string) ([]byte, error) {
		return nil, errors.New("not there")
	})
	if err != nil {
		t.Fatalf("ReadPassageLinks(%s): %v", key, err)
	}
	if links.Unread != 1 || links.Commit != "abc" {
		t.Fatalf("%d unread at %q, want the one document whose text cannot be read, at abc", links.Unread, links.Commit)
	}
	found := []string{}
	for _, link := range links.Links {
		if link.Why == "" || link.From.Name == "" || link.To.Name == "" {
			t.Errorf("%#v lacks why it exists or a name", link)
		}
		mark := ""
		if link.Suggested {
			mark = "?"
		}
		found = append(found, link.From.Name+" | "+link.Says+mark+" | "+link.To.Name)
	}
	return found
}

func TestEachRecordIsALinkInItsOwnWords(t *testing.T) {
	t.Parallel()

	const (
		lending = "Lending (part), the whole document"
		queue   = "Queue (design), the whole document"
		fees    = "Fees (design), the whole document"
		follows = "Lending (part), under “Lending”: “It follows the fees, and lists the queue.”"
		first   = "Queue (design), under “Queue”: “The queue is first come, first served.”"
		keeps   = "Queue (design), under “Queue”: “It keeps a rule and no document.”"
		once    = "Lending (part), under “Rules that must hold”: “A tool is lent once.”"
		feeSays = "Fees (design), under “Fees”: “Fees follow the rules and a goal.”"
		goal    = "Goals (goals), under “Goals”: “[lend] A neighbour can borrow a tool. Supports:…”"
	)
	for key, want := range map[string][]string{
		// Its header's parent and covers, a contradiction whose words its text no
		// longer holds, and the passages its links are read from.
		"document:lending": {
			first + " | contradicts | " + lending,
			"The code in src/lending | implements | " + lending,
			queue + " | is part of | " + lending,
			lending + " | is checked by? | The test in src/lending_test.py",
			follows + " | is part of | " + lending,
			once + " | is part of | " + lending,
		},
		"code:src/lending": {"The code in src/lending | implements | " + lending},
		// A link to a child is the child's place in the tree; any other is
		// suggested.
		"passage:lending#lending/1": {queue + " | is part of | " + follows, follows + " | implements? | " + fees, follows + " | is part of | " + lending},
		// An agreed passage constrains what links to it. A link to the parent's
		// section is the place its header records, and a file is no document.
		"passage:queue#queue/2": {keeps + " | is part of | " + once, keeps + " | is part of | " + queue},
		// Rules constrain, goals are supported, and a link in a table is the
		// whole document's.
		"passage:fees#fees/1": {feeSays + " | supports? | Goals (goals), the whole document", "Operating rules (rules), the whole document | constrains? | " + feeSays, feeSays + " | is part of | " + fees},
		"document:fees":       {fees + " | supports? | " + queue, follows + " | implements? | " + fees, feeSays + " | is part of | " + fees},
		// A goal's own Supports line names the goal it serves.
		"passage:goals#goals-1/1": {goal + " | supports | Product brief (brief), under “Goals”: “Neighbours share what they own. Tools are lent.”", goal + " | is part of | Goals (goals), the whole document"},
		// A passage with no link of its own is still part of its document.
		"passage:queue#queue/3": {"Queue (design), under “Queue”: “Nothing here links anywhere.” | is part of | " + queue},
	} {
		if found := linksSaid(t, linksFixture(), key); !slices.Equal(found, want) {
			t.Errorf("%s connects to\n  %s\nwant\n  %s", key, strings.Join(found, "\n  "), strings.Join(want, "\n  "))
		}
	}
	for _, key := range []string{"", "document:nobody", "passage:queue#queue/9", "code:src"} {
		if _, err := ReadPassageLinks(context.Background(), linksFixture(), key, func(context.Context, string, string) ([]byte, error) { return nil, errors.New("not there") }); !errors.Is(err, ErrNoSuchLinkNode) {
			t.Errorf("%q: %v, want ErrNoSuchLinkNode", key, err)
		}
	}
}

func TestTheSuggestedWordFollowsTheKindsOfTheTwoDocuments(t *testing.T) {
	t.Parallel()
	for _, each := range []struct {
		from       string
		fromAgreed bool
		to         string
		toAgreed   bool
		says       string
		forward    bool
	}{
		{"guide", false, "decision", false, LinkConstrains, false},
		{"design", false, "part", true, LinkConstrains, false},
		{"non-goals", false, "design", false, LinkConstrains, true},
		{"design", true, "guide", false, LinkConstrains, true},
		{"design", false, "goals", true, LinkSupports, true},
		{"brief", false, "guide", false, LinkSupports, false},
		{"part", false, "design", false, LinkImplements, true},
		{"design", false, "part", false, LinkImplements, false},
		{"guide", false, "guide", false, LinkSupports, true},
	} {
		if says, forward := suggestedWord(each.from, each.fromAgreed, each.to, each.toAgreed); says != each.says || forward != each.forward {
			t.Errorf("%s (agreed %v) to %s (agreed %v): %s, forward %v; want %s, %v", each.from, each.fromAgreed, each.to, each.toAgreed, says, forward, each.says, each.forward)
		}
	}
}
