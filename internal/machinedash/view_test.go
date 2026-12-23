package machinedash

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

var readAt = time.Date(2026, 12, 22, 21, 40, 5, 0, time.UTC)

// yours is a needs_human entry whose move is the operator's, as a factory's
// status answer carries it.
const yours = `{"kind":"amendment","id":"am-1","mover":"operator","ownership":{"owner":"operator","reason":"fundamental-intent"},"what":"a proposed change waits"}`

func status(entries ...string) json.RawMessage {
	return json.RawMessage(`{"standing":{"services":{"supervisor_running":true},"needs_human":[` + strings.Join(entries, ",") + `]}}`)
}

// twoFactories is a reading of three factories in the order the projects are
// listed: shop working with two decisions waiting, blog stopped, and calc not
// readable.
func twoFactories() director.Report {
	return director.Report{
		LeftOut: []string{"old"},
		Factories: []director.Factory{
			{ID: "shop", State: director.Working, StateSays: "Working", Why: "its Running or Working line names something",
				Brief: "Running: one run\nWorking: two items\nNeeds a human: two decisions\nBlocked: nothing\n", ReadAt: readAt,
				Directory: "/src/shop", Status: status(yours, yours)},
			{ID: "blog", State: director.Stopped, StateSays: "Stopped", Why: "no supervisor is running for it",
				Brief: "Running: nothing\n", ReadAt: readAt, Status: status()},
			{ID: "calc", State: director.NotReadable, StateSays: "Not readable", Why: "its status command failed: it did not answer within 30s", ReadAt: readAt},
		},
	}
}

func TestMenuNamesAllFactoriesThenEachFactoryWithItsStateAndMarksThisPageInWords(t *testing.T) {
	view, err := Build(twoFactories(), "/factories/blog/", time.UTC)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := []Entry{
		{Label: "All factories", Says: "All factories", Href: "/"},
		{Label: "Document trees", Says: "Document trees", Href: "/documents"},
		{Label: "shop: Working", Says: "shop: Working", Href: "/factories/shop/"},
		{Label: "blog: Stopped", Says: "blog: Stopped (this page)", Href: "/factories/blog/", Current: true},
		{Label: "calc: Not readable", Says: "calc: Not readable", Href: "/factories/calc/"},
	}
	if len(view.Menu) != len(want) {
		t.Fatalf("menu = %+v, want %+v", view.Menu, want)
	}
	for index := range want {
		if view.Menu[index] != want[index] {
			t.Errorf("menu entry %d = %+v, want %+v", index, view.Menu[index], want[index])
		}
	}
	if view.ThisPage != "blog: Stopped" {
		t.Errorf("this page = %q, want the blog entry", view.ThisPage)
	}
	home, err := Build(twoFactories(), "/", time.UTC)
	if err != nil {
		t.Fatalf("Build home: %v", err)
	}
	if !home.Menu[0].Current || home.Menu[0].Says != "All factories (this page)" || home.ThisPage != "All factories" {
		t.Errorf("home menu = %+v, want All factories marked as this page", home.Menu)
	}
}

func TestHomeShowsOneBlockPerFactoryInListedOrder(t *testing.T) {
	view, err := Build(twoFactories(), "/", time.UTC)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if view.Title != "All factories" || len(view.Blocks) != 3 {
		t.Fatalf("view = %+v, want the All factories page with three blocks", view)
	}
	for index, id := range []string{"shop", "blog", "calc"} {
		if view.Blocks[index].ID != id {
			t.Errorf("block %d is %q, want %q in the listed order", index, view.Blocks[index].ID, id)
		}
	}
	shop := view.Blocks[0]
	if shop.StateSays != "Working" || shop.Link != "/factories/shop/" || shop.Waiting != "2 decisions wait on you" ||
		shop.ReadAt != "read at 2026-12-22 21:40:05 UTC" || shop.More != "" {
		t.Errorf("shop's block = %+v", shop)
	}
	if strings.Join(shop.Brief, "\n") != "Running: one run\nWorking: two items\nNeeds a human: two decisions\nBlocked: nothing" {
		t.Errorf("shop's brief = %q, want its four lines as it printed them", shop.Brief)
	}
	if !strings.Contains(strings.Join(view.Notes, " "), "Left out by the director's configuration: old.") {
		t.Errorf("notes = %q, want the project left out named", view.Notes)
	}
}

func TestStoppedAndUnreadableFactoriesShowTheDirectorsWordsAndTheStatusCommand(t *testing.T) {
	view, err := Build(twoFactories(), "/", time.UTC)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	blog, calc := view.Blocks[1], view.Blocks[2]
	if blog.StateSays != "Stopped" || blog.Why != "because no supervisor is running for it" || blog.More != StatusCommand || blog.Waiting != "no decisions wait on you" {
		t.Errorf("blog's block = %+v", blog)
	}
	if calc.StateSays != "Not readable" || calc.Why != "error: its status command failed: it did not answer within 30s" ||
		calc.More != StatusCommand || calc.Waiting != "how many decisions wait on you could not be read" || len(calc.Brief) != 0 {
		t.Errorf("calc's block = %+v, want the error and no count of nothing waiting", calc)
	}
	page, err := Build(twoFactories(), "/factories/blog/", time.UTC)
	if err != nil {
		t.Fatalf("Build blog: %v", err)
	}
	if page.Factory == nil || page.Blocks != nil || page.Factory.Command != StatusCommand ||
		strings.Join(page.Factory.Lines, " ") != "blog is stopped: no supervisor is running for it." {
		t.Errorf("blog's page = %+v, want one line in the director's words and %s", page.Factory, StatusCommand)
	}
	shop, err := Build(twoFactories(), "/factories/shop/", time.UTC)
	if err != nil {
		t.Fatalf("Build shop: %v", err)
	}
	if shop.Factory.Command != "" || !strings.Contains(strings.Join(shop.Factory.Lines, " "), "Its own dashboard draws this page") {
		t.Errorf("shop's page = %+v, want it said that its own dashboard draws it", shop.Factory)
	}
	backlog, err := Build(twoFactories(), "/factories/shop/backlog", time.UTC)
	if err != nil || backlog.Title != "shop: backlog" || backlog.ThisPage != "shop: Working" {
		t.Errorf("shop's backlog page = %+v, %v, want the bar's reading for it with shop marked", backlog, err)
	}
}

func TestAPageForAFactoryNotCoveredOrAnAddressThatIsNoPageIsRefused(t *testing.T) {
	if _, err := Build(twoFactories(), "/factories/old/", time.UTC); !errors.Is(err, ErrNotCovered) {
		t.Errorf("a factory left out = %v, want ErrNotCovered", err)
	}
	for _, page := range []string{"", "/factories/", "/factories/shop", "/factories/a/b/", "/factories/..%2F/", "/other",
		"/documents/", "/documents", "/factories/shop/documents/", "/factories/shop/documents/a/b", "/factories/shop/documents/..x"} {
		if _, err := Build(twoFactories(), page, time.UTC); !errors.Is(err, ErrNoPage) {
			t.Errorf("Build(%q) = %v, want ErrNoPage", page, err)
		}
	}
}
