package machinedash

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

// shopTree is a factory's `yoyo document tree --json` answer: the overview
// with the brief under it and a design under that, one document not placed
// yet, and one finding.
const shopTree = `{"tree":[{"id":"overview","kind":"overview","path":"docs/overview.md","level":0,"bytes":2048,"limit":16384,"state":"current",
"children":[{"id":"brief","kind":"brief","path":"docs/product/brief.md","level":1,"bytes":5183,"limit":16384,"state":"current",
"children":[{"id":"shop-design","kind":"design","path":"docs/designs/shop.md","level":2,"bytes":1024,"limit":16384,"built":"built","state":"behind the code"}]}]}],
"unplaced":[{"id":"loose","kind":"design","path":"docs/designs/loose.md","level":1,"bytes":512,"limit":16384,"state":"no code to check it against"}],
"report":{"placed":false,"findings":[{"rule":"parent-links-child","path":"docs/product/brief.md","detail":"does not link to shop-design"}],"uncovered":3}}`

// blogTree is a second factory's answer, with nothing wrong in it.
const blogTree = `{"tree":[{"id":"overview","kind":"overview","path":"docs/overview.md","level":0,"bytes":100,"limit":16384,"state":"current"}],"report":{"placed":true}}`

// severalTrees is a documents reading of four factories in the listed order:
// shop and blog with trees, calc whose tree could not be read, and notes bound
// to no repository.
func severalTrees() director.DocumentsReport {
	return director.DocumentsReport{
		LeftOut: []string{"old"},
		Factories: []director.DocumentTree{
			{ID: "shop", Directory: "/src/shop", ReadAt: readAt, Tree: json.RawMessage(shopTree)},
			{ID: "blog", Directory: "/src/blog", ReadAt: readAt, Tree: json.RawMessage(blogTree)},
			{ID: "calc", Directory: "/src/calc", ReadAt: readAt, Unread: "its document tree command failed: it did not answer within 1m0s"},
			{ID: "notes", ReadAt: readAt, Unread: director.WhyNoRepository, NoRepository: true},
		},
	}
}

func TestTheTreesPageDrawsEachFactorysTreeFromItsOwnAnswerWithLinksToItsOwnPages(t *testing.T) {
	view := BuildTrees(twoFactories(), severalTrees(), time.UTC)
	if view.Title != "Document trees" || view.ThisPage != "Document trees" || !view.Menu[1].Current || view.Menu[1].Says != "Document trees (this page)" {
		t.Errorf("view = %+v, want the Document trees page marked in the menu in words", view)
	}
	if view.Refresh != 300 {
		t.Errorf("refresh = %d seconds, want five minutes", view.Refresh)
	}
	if !strings.Contains(strings.Join(view.Notes, " "), "Left out by the director's configuration: old.") {
		t.Errorf("notes = %q, want the project left out named", view.Notes)
	}
	if len(view.Trees) != 4 {
		t.Fatalf("trees = %+v, want one for each of four factories", view.Trees)
	}
	for index, id := range []string{"shop", "blog", "calc", "notes"} {
		if view.Trees[index].ID != id {
			t.Errorf("tree %d is %q, want %q in the listed order", index, view.Trees[index].ID, id)
		}
	}
	shop := view.Trees[0]
	if shop.Heading != "shop" || shop.Unread || shop.ReadAt != "read at 2026-12-22 21:40:05 UTC" || shop.From != "from /src/shop" {
		t.Errorf("shop = %+v", shop)
	}
	if len(shop.Groups) != 2 || len(shop.Groups[0].Documents) != 1 {
		t.Fatalf("shop's groups = %+v, want the tree and the documents not placed", shop.Groups)
	}
	overview := shop.Groups[0].Documents[0]
	if overview.Says != "overview (overview): level 0, 2.0 KB of 16.0 KB, current" || overview.Link != "/factories/shop/documents/overview" {
		t.Errorf("overview = %+v", overview)
	}
	design := overview.Children[0].Children[0]
	if design.Says != "[built] shop-design (design): level 2, 1.0 KB of 16.0 KB, behind the code" || design.Link != "/factories/shop/documents/shop-design" {
		t.Errorf("the design under the brief = %+v, want its line and shop's own page for it", design)
	}
	if shop.Groups[1].Heading != "Not placed in the tree yet, 1 document:" || shop.Groups[1].Documents[0].Link != "/factories/shop/documents/loose" {
		t.Errorf("not placed = %+v", shop.Groups[1])
	}
	if shop.Check != "The tree check finds 1 problem:" || len(shop.Findings) != 1 ||
		shop.Findings[0] != "docs/product/brief.md: does not link to shop-design (parent-links-child)" {
		t.Errorf("shop's check = %q %q", shop.Check, shop.Findings)
	}
	blog := view.Trees[1]
	if blog.Groups[0].Documents[0].Link != "/factories/blog/documents/overview" || blog.Check != "The tree check finds nothing wrong." {
		t.Errorf("blog = %+v, want its own tree linking to its own pages", blog)
	}
}

func TestATreeThatCouldNotBeReadShowsTheReasonAndTheOthersStillShow(t *testing.T) {
	documents := severalTrees()
	documents.Factories[1].Tree = json.RawMessage(`{"tree":"not a list"}`)
	view := BuildTrees(twoFactories(), documents, time.UTC)
	calc := view.Trees[2]
	if calc.Heading != "calc: its document tree could not be read" || !calc.Unread ||
		calc.Why != "error: its document tree command failed: it did not answer within 1m0s" || calc.Groups != nil {
		t.Errorf("calc = %+v, want the reason in words and no tree", calc)
	}
	blog := view.Trees[1]
	if !blog.Unread || !strings.HasPrefix(blog.Why, "error: its document tree answer could not be read: ") {
		t.Errorf("blog, whose answer is not a tree = %+v", blog)
	}
	notes := view.Trees[3]
	if notes.Heading != "notes: no documents to show" || notes.Unread || notes.Why != "because "+director.WhyNoRepository {
		t.Errorf("notes = %+v, want it shown as having no documents, not as a fault", notes)
	}
	if len(view.Trees[0].Groups) != 2 {
		t.Errorf("shop's tree = %+v, want it still shown", view.Trees[0])
	}
}

func TestOpeningADocumentGoesToItsFactorysOwnPageForIt(t *testing.T) {
	view, err := Build(twoFactories(), "/factories/shop/documents/brief", time.UTC)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if view.Title != "shop: brief" || view.ThisPage != "shop: Working" || view.Factory == nil {
		t.Fatalf("view = %+v, want shop's page for brief with shop marked in the menu", view)
	}
	// Where shop's pages cannot be shown here, its page says where its own
	// page for the document is opened.
	unserved := unservedPage(twoFactories().Factories[0], "brief", Unserved{Cannot: true, Why: "its build does not know `yoyo dashboard address`"})
	lines := strings.Join(unserved.Lines, " ")
	if unserved.Command != OwnDashboardCommand || !strings.Contains(lines, "/documents/brief") || !strings.Contains(lines, "/src/shop") {
		t.Errorf("lines = %q, want where shop's own page for brief is opened", lines)
	}
	blog, err := Build(twoFactories(), "/factories/blog/documents/brief", time.UTC)
	if err != nil {
		t.Fatalf("Build blog: %v", err)
	}
	if strings.Join(blog.Factory.Lines, " ") != "blog is stopped: no supervisor is running for it." || blog.Factory.Command != StatusCommand {
		t.Errorf("a document of a stopped factory = %+v", blog.Factory)
	}
	if _, err := Build(twoFactories(), "/factories/old/documents/brief", time.UTC); !errors.Is(err, ErrNotCovered) {
		t.Errorf("a document of a factory left out = %v, want ErrNotCovered", err)
	}
}
