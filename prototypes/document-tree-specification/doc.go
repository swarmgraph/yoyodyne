// Package prototype holds the checks on the owner experience prototype beside
// it: a page opened in a browser from this folder, drawn entirely from
// invented example data.
//
// The package declares nothing, so nothing can import anything from it, and
// nothing in the product embeds or builds this folder: `make test` compiles
// and runs its tests, and the yoyo binary never contains it. Its tests read
// only the files in this folder, and assert that the prototype makes no
// network calls, reaches no tracker or conversation, loads nothing from
// outside this folder, and shows its example-data mark on every screen.
package prototype
