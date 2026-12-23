// Package machinedash is the one dashboard: one page, at one local address,
// for every factory the director covers on this machine
// (docs/designs/one-dashboard.md). It is a process of the director's own
// binary, `yoyo director dashboard`.
//
// What it shows of each factory is the director's own reading of it, the one
// `yoyo director status --json` and `yoyo director waiting --json` give: the
// factory's state as the director judges it, its four status lines in brief as
// the factory printed them, and how many of the decisions its status lists are
// the operator's. Its document trees page shows every factory's document tree,
// as `yoyo director documents --json` gives it (trees.go). It reads them afresh
// for each request a page makes, which the page does every 30 seconds while it
// is open, or every five minutes on the document trees page, and keeps nothing
// it read once the answer is sent. It opens no factory's state directory, tracker or
// documents folder: every fact comes through internal/director, which reaches a
// factory only through that factory's own commands.
//
// Every wording the page shows is made here, in Go, and the page's script only
// puts it in place as text, so the words are tested here and nothing a factory
// said can reach the page as markup.
package machinedash

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// HomePath is the All factories page, and FactoriesPrefix the start of the
// address of each factory's pages.
const (
	HomePath        = "/"
	FactoriesPrefix = "/factories/"
)

// StatusCommand is the command a page names for more about a factory that is
// stopped or cannot be read.
const StatusCommand = "yoyo director status"

// AllFactories is the menu's first entry, the home page.
const AllFactories = "All factories"

// ThisPage is the words that mark the menu entry for the page in view, so the
// mark survives a reader that shows no emphasis.
const ThisPage = " (this page)"

// timeLayout names the zone, so a time is never read as another zone's.
const timeLayout = "2006-01-02 15:04:05 MST"

// Entry is one entry of the menu at the top of every page.
type Entry struct {
	// Label is the entry's words: All factories, or a factory's name and its
	// state, such as "shop: Working".
	Label string `json:"label"`
	// Says is the label as the menu shows it, ending in ThisPage on the entry
	// for the page in view.
	Says    string `json:"says"`
	Href    string `json:"href"`
	Current bool   `json:"current"`
}

// Block is one factory on the home page.
type Block struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	StateSays string `json:"state_says"`
	// Why is what the state was judged from, or why the factory could not be
	// read, in the director's words, with its label.
	Why string `json:"why,omitempty"`
	// Brief is the factory's four status lines in brief, one string a line,
	// exactly as the factory printed them.
	Brief []string `json:"brief,omitempty"`
	// Waiting is how many decisions wait on the operator there, in words.
	Waiting string `json:"waiting"`
	ReadAt  string `json:"read_at"`
	Link    string `json:"link"`
	// More is the command that shows more, given for a factory that is
	// stopped or cannot be read.
	More string `json:"more,omitempty"`
}

// FactoryPage is what a factory's main page shows in piece one of the design:
// its state in the director's words, and where its own pages are opened.
type FactoryPage struct {
	ID    string   `json:"id"`
	Lines []string `json:"lines"`
	// Command is the command that shows more, or opens the factory's own
	// dashboard.
	Command string `json:"command"`
}

// View is everything one page draws.
type View struct {
	Title    string   `json:"title"`
	Menu     []Entry  `json:"menu"`
	ThisPage string   `json:"this_page"`
	Notes    []string `json:"notes,omitempty"`
	// Refresh is how many seconds the page waits before it reads again.
	Refresh int          `json:"refresh_seconds"`
	Blocks  []Block      `json:"blocks,omitempty"`
	Factory *FactoryPage `json:"factory,omitempty"`
	// Trees is every factory's document tree, on the document trees page.
	Trees []Tree `json:"trees,omitempty"`
}

// ErrNotCovered is a page for a factory the director does not cover. Its
// refusal carries nothing of any factory.
var ErrNotCovered = fmt.Errorf("no factory of that name is covered by the director on this machine")

// ErrNoPage is an address that names no page.
var ErrNoPage = fmt.Errorf("nothing is served at that address")

// FactoryPath is the address of a factory's main page.
func FactoryPath(id string) string {
	return FactoriesPrefix + url.PathEscape(id) + "/"
}

// Page is the page an address names: the home page, where every field is
// empty; the document trees page; a factory's main page; or a factory's own
// page for one document.
type Page struct {
	Trees    bool
	Factory  string
	Document string
}

// ParsePage says which page an address names. Anything else is ErrNoPage.
func ParsePage(page string) (Page, error) {
	switch page {
	case HomePath:
		return Page{}, nil
	case TreesPath:
		return Page{Trees: true}, nil
	}
	rest, found := strings.CutPrefix(page, FactoriesPrefix)
	if !found {
		return Page{}, ErrNoPage
	}
	id, document, _ := strings.Cut(rest, "/")
	if err := domain.ValidateIdentifier("factory", id); err != nil {
		return Page{}, ErrNoPage
	}
	if document == "" && strings.HasSuffix(rest, "/") {
		return Page{Factory: id}, nil
	}
	document, found = strings.CutPrefix(document, "documents/")
	if !found || !readmodel.ValidDocumentID(document) {
		return Page{}, ErrNoPage
	}
	return Page{Factory: id, Document: document}, nil
}

// Build is the view of the page at the address given, other than the
// document trees page, which BuildTrees draws, from one reading of the
// director, with times in the zone given.
func Build(report director.Report, page string, zone *time.Location) (View, error) {
	parsed, err := ParsePage(page)
	if err != nil {
		return View{}, err
	}
	if parsed.Trees {
		return View{}, ErrNoPage
	}
	id := parsed.Factory
	var factory *director.Factory
	if id != "" {
		for index := range report.Factories {
			if report.Factories[index].ID == id {
				factory = &report.Factories[index]
			}
		}
		if factory == nil {
			return View{}, ErrNotCovered
		}
	}
	view := View{Menu: menu(report, page), Refresh: RefreshSeconds}
	for _, entry := range view.Menu {
		if entry.Current {
			view.ThisPage = entry.Label
		}
	}
	if factory != nil && parsed.Document != "" {
		view.Title = factory.ID + ": " + parsed.Document
		view.Factory = documentPage(*factory, parsed.Document)
		return view, nil
	}
	if factory != nil {
		view.Title = factory.ID
		view.Factory = factoryPage(*factory)
		return view, nil
	}
	view.Title = AllFactories
	if len(report.LeftOut) > 0 {
		view.Notes = append(view.Notes, "Left out by the director's configuration: "+strings.Join(report.LeftOut, ", ")+".")
	}
	if len(report.Factories) == 0 {
		view.Notes = append(view.Notes, "No factory on this machine is covered by the director.")
	}
	for _, each := range report.Factories {
		view.Blocks = append(view.Blocks, block(each, zone))
	}
	return view, nil
}

// menu is All factories, Document trees, then one entry per factory in the
// order the director read them, which is the order `yoyo project list --json`
// gives. A factory's entry is marked on every page of that factory.
func menu(report director.Report, page string) []Entry {
	entries := []Entry{{Label: AllFactories, Href: HomePath}, {Label: DocumentTrees, Href: TreesPath}}
	for _, factory := range report.Factories {
		entries = append(entries, Entry{Label: factory.ID + ": " + factory.StateSays, Href: FactoryPath(factory.ID)})
	}
	for index := range entries {
		entries[index].Says = entries[index].Label
		href := entries[index].Href
		if href == page || (strings.HasPrefix(href, FactoriesPrefix) && strings.HasPrefix(page, href)) {
			entries[index].Current = true
			entries[index].Says += ThisPage
		}
	}
	return entries
}

func block(factory director.Factory, zone *time.Location) Block {
	b := Block{
		ID:        factory.ID,
		State:     string(factory.State),
		StateSays: factory.StateSays,
		ReadAt:    "read at " + factory.ReadAt.In(zone).Format(timeLayout),
		Link:      FactoryPath(factory.ID),
		Waiting:   waitingWords(factory.Waiting()),
	}
	if factory.Why != "" {
		label := "because "
		if factory.State == director.NotReadable {
			label = "error: "
		}
		b.Why = label + factory.Why
	}
	for _, line := range strings.Split(strings.TrimRight(factory.Brief, "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			b.Brief = append(b.Brief, line)
		}
	}
	if needsCommand(factory.State) {
		b.More = StatusCommand
	}
	return b
}

func needsCommand(state director.State) bool {
	return state == director.Stopped || state == director.NotReadable
}

// waitingWords says how many decisions wait on the operator, and never says
// none where the list could not be read.
func waitingWords(waiting director.FactoryWaiting) string {
	if waiting.Unread != "" {
		return "how many decisions wait on you could not be read"
	}
	words := "no decisions wait on you"
	switch waiting.Yours {
	case 0:
	case 1:
		words = "1 decision waits on you"
	default:
		words = fmt.Sprintf("%d decisions wait on you", waiting.Yours)
	}
	if waiting.Problem != "" {
		words += "; not all of its list could be read"
	}
	return words
}

// factoryPage is the factory's main page. A factory stopped or not readable
// shows the director's words for it and the command that shows more; nothing
// of it is shown from an earlier reading, because none is kept. Its own pages
// are not yet passed through this dashboard (design, build piece 5), so any
// other factory's page says where they are opened instead.
func factoryPage(factory director.Factory) *FactoryPage {
	page := &FactoryPage{ID: factory.ID}
	switch factory.State {
	case director.Stopped:
		page.Lines = []string{factory.ID + " is stopped: " + factory.Why + "."}
		page.Command = StatusCommand
	case director.NotReadable:
		page.Lines = []string{factory.ID + " could not be read: " + factory.Why + "."}
		page.Command = StatusCommand
	default:
		page.Lines = []string{
			factory.ID + " is " + factory.StateSays + ": " + factory.Why + ".",
			"Its own pages are not shown through this dashboard yet. Open its own dashboard by running this command in " + factory.Directory + ":",
		}
		if factory.Directory == "" {
			page.Lines[1] = "Its own pages are not shown through this dashboard yet. Open its own dashboard by running this command in its checkout:"
		}
		page.Command = "yoyo dashboard"
	}
	return page
}

// documentPage is a factory's own page for one document. Until a factory's
// pages are passed through this dashboard (design, build piece 5), it says
// where that page is opened; a factory stopped or not readable shows what its
// main page shows.
func documentPage(factory director.Factory, document string) *FactoryPage {
	page := factoryPage(factory)
	if page.Command != "yoyo dashboard" {
		return page
	}
	where := "in " + factory.Directory
	if factory.Directory == "" {
		where = "in its checkout"
	}
	page.Lines = []string{
		"The page for " + document + " is " + factory.ID + "'s own, and its own pages are not shown through this dashboard yet.",
		"Open it at /documents/" + url.PathEscape(document) + " on " + factory.ID + "'s own dashboard, which this command opens when run " + where + ":",
	}
	return page
}
