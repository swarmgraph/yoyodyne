package backend

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The architect's conversation reads one clean checkout of the target branch
// with the reviewer's reading tools and no more
// (docs/decisions/architect-reads-a-clean-checkout.md). The grant is held here,
// in code, for that one role: a request naming a checkout for any other role is
// refused, so no caller and no configuration can hand the tools to another
// management role. Each adapter gives the grant only where it has a reading
// profile for the reviewer to give.

// ReadsCheckout reports whether the request is an architect's turn reading
// its clean checkout, and returns the checkout as an absolute path. A request
// naming no checkout reads none. One naming a checkout for another role, for a
// posture that writes, or with a path that is not absolute is refused.
func ReadsCheckout(request RunRequest) (string, bool, error) {
	checkout := strings.TrimSpace(request.ReadCheckout)
	if checkout == "" {
		return "", false, nil
	}
	if request.Role != domain.RoleArchitect {
		return "", false, fmt.Errorf("%s runs cannot be given a checkout to read; only the architect's conversation reads one", request.Role)
	}
	posture, err := RequestPosture(request)
	if err != nil {
		return "", false, err
	}
	if posture != PostureReadOnly {
		return "", false, fmt.Errorf("a checkout is read only by a read-only session, not one held to %s", posture)
	}
	if !filepath.IsAbs(checkout) {
		return "", false, fmt.Errorf("the checkout an architect reads must be an absolute path, not %q", checkout)
	}
	return filepath.Clean(checkout), true, nil
}

// CheckoutReadsGiver is implemented by an adapter that gives an architect's
// turn the reviewer's reading tools in the checkout the turn names, because its
// sandbox keeps those reads inside the checkout. An adapter that does not
// implement it gives none, and runs such a turn as it ran every architect turn
// before the checkout existed.
type CheckoutReadsGiver interface {
	GivesCheckoutReads() bool
}

// GivesCheckoutReads reports whether adapter gives an architect's turn reading
// tools in its checkout; see CheckoutReadsGiver. The architect's briefing says
// what she may do in the checkout from this, so it never offers her tools the
// turn will not hold.
func GivesCheckoutReads(adapter any) bool {
	giver, ok := adapter.(CheckoutReadsGiver)
	return ok && giver.GivesCheckoutReads()
}

// ReadTargetKey is the field of a command.started event that carries what a
// call made in a checkout-reading session read: the path it opened, the search
// it ran and where, or the command line. Only such a session's events carry
// it. Everywhere else a call's arguments are never kept, because what a call is
// handed can carry anything the agent read; here the ruling asks for each path
// read and search made, so that a ruling can cite what it rests on.
const ReadTargetKey = "read"

// ReadTarget is what one tool call read, in a line a person reads, from the
// arguments Claude Code wrote for it, and empty for a call that names nothing
// this knows how to read. The caller redacts and bounds it.
func ReadTarget(tool string, input json.RawMessage) string {
	var arguments struct {
		FilePath string `json:"file_path"`
		Path     string `json:"path"`
		Pattern  string `json:"pattern"`
		Glob     string `json:"glob"`
		Command  string `json:"command"`
	}
	if json.Unmarshal(input, &arguments) != nil {
		return ""
	}
	var parts []string
	add := func(label, value string) {
		if value = strings.TrimSpace(value); value != "" {
			parts = append(parts, label+" "+value)
		}
	}
	switch strings.ToLower(strings.TrimSpace(tool)) {
	case "read":
		add("file", arguments.FilePath)
	case "glob":
		add("files matching", arguments.Pattern)
		add("in", arguments.Path)
	case "grep":
		add("search for", arguments.Pattern)
		add("in files", arguments.Glob)
		add("in", arguments.Path)
	case "bash":
		add("command", arguments.Command)
	}
	return strings.Join(parts, " ")
}
