//go:build !race

package readmodel

// underRace is whether the tests were built with the race detector, which
// makes reading a large file several times slower.
const underRace = false
