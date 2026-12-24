package beads

import "context"

// Stats runs `bd stats`, the cheapest question that proves the tracker answers
// here rather than merely being installed, and returns what bd printed. It is
// asked the way every other call of this client is: under the store lock, in
// the line of harness calls, and with the settings for the tracker's server in
// bd's environment where the supervisor runs one (trackerserver.go). So a
// surface that asks it, such as doctor or setup, reads the tracker exactly as
// the scheduler does, and never depends on bd finding those settings in the
// store's .env file, which bd 1.3.4 refuses to read them from.
func (c Client) Stats(ctx context.Context) (string, error) {
	output, err := c.run(ctx, "stats")
	return string(output), err
}

// HasStore reports whether bd run from this client's directory finds a tracker
// store holding a database, which is what `bd init` would create. A checkout
// carrying only the store's committed files, as a fresh clone does, has none.
func (c Client) HasStore() bool {
	store, _ := c.LiveStore()
	return store != "" && hasDatabase(store)
}
