// Package director is the director's validation: two throwaway factories on
// one machine, in a machine home of their own, with every check under "What a
// reviewer can check" in docs/designs/director.md asserted one by one.
//
// It is run by validate.sh beside it, which makes the temporary root the home
// and the factories live in, points HOME there, builds the yoyo binary the
// factories and the director run, and removes the root afterwards. Run any
// other way, its test skips, so `make test` compiles it and keeps it building
// without running it.
//
// The package holds nothing but its tests.
package director
