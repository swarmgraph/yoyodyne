package dashboard

// The page for one document shows its text formatted, with markdown-it at one
// exact version kept in the assets, as the documents pass's "Formatted and
// Raw" rules (docs/designs/documents-pass-what-is-shown.md): served by the
// dashboard itself, so the policy stays script-src 'self' and the browser
// fetches nothing from anywhere else.
//
// Like the chart library (chartlib.go) it is a pinned outside file
// (docs/designs/pinned-outside-files.md), never checked in by hand. Its
// record, assets/markdown-it.min.js.yoyodyne-source.yaml, names the version,
// the address and the license, and the harness fetches the library and its
// license, assets/markdown-it-LICENSE, once that record is on main. The page
// loads the library only where it matches its record; a build without it, or
// with one that does not match, loads no library, and the page shows the text
// as written and says the formatted view is not available.

import (
	"errors"
	"io/fs"
)

// markdownLibraryAsset is the pinned Markdown library.
const markdownLibraryAsset = "assets/markdown-it.min.js"

// markdownLibraryLicense is text its MIT license file has to carry.
var markdownLibraryLicense = []string{"Permission is hereby granted, free of charge", "Vitaly Puzrin"}

// errNoMarkdownLibrary is a build the harness has not yet fetched the library
// into.
var errNoMarkdownLibrary = errors.New("the Markdown library is not in this build")

// markdownLibraryIn reads the Markdown library and its record from files and
// holds it to the record, as pinnedLibraryIn says.
func markdownLibraryIn(files fs.FS) (chartLibrary, error) {
	return pinnedLibraryIn(files, markdownLibraryAsset, markdownLibraryLicense, errNoMarkdownLibrary)
}

// markdownLibraryLoads says whether the page for one document loads the
// Markdown library from files: it is there and matches its record.
func markdownLibraryLoads(files fs.FS) bool {
	_, err := markdownLibraryIn(files)
	return err == nil
}
