// Package pages is the one list of the pages a factory's dashboard serves to a
// browser before it has sent a token: static text with nothing of the read
// model in it. Both dashboards read it. The factory's own dashboard
// (internal/dashboard) serves a page only where this list names it, and the
// one dashboard (internal/machinedash) sends a request on without its token
// only for a page this list names, or a file under Assets, and draws its menu
// of factories only on a page this list names. It is a package of
// its own because the one dashboard uses nothing else of the factory
// dashboard's code.
package pages

import "strings"

// The pages, each by its address on the factory's own dashboard.
const (
	Main      = "/"
	Backlog   = "/backlog"
	Delivery  = "/delivery"
	Documents = "/documents"
	Workflow  = "/workflow"
	// WorkItems leads to the work items on the main page.
	WorkItems = "/work-items"
)

// Document is what the address of the page for one document starts with, the
// document's id following it.
const Document = "/documents/"

// Assets is what the address of every page's scripts and styles starts with.
const Assets = "/assets/"

var listed = map[string]bool{
	Main:      true,
	Backlog:   true,
	Delivery:  true,
	Documents: true,
	Workflow:  true,
	WorkItems: true,
}

// Is reports whether a decoded address is a page, which opens without a token.
func Is(path string) bool {
	return listed[path] || strings.HasPrefix(path, Document)
}
