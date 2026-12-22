package artifact

import "sync"

// What a kind's body must say, checked by the package that reads it.
//
// Some kinds of document are read for what they say by a package this one
// cannot import, because that package imports this one: the goals a goals
// document states are read by internal/goal. A rule about what such a body may
// state belongs to the package that reads it, so that package registers the
// check here and every write of that kind runs it, before the document is
// written and before anybody is asked to confirm it. A kind with nothing
// registered is held to nothing beyond the store's own rules.

var (
	bodyChecksMu sync.RWMutex
	bodyChecks   = map[Kind]func(body string) error{}
)

// RegisterBodyCheck sets the check every write of a document of this kind runs
// on the document below its header. A second registration for the same kind
// replaces the first; each kind has one package that reads it.
func RegisterBodyCheck(kind Kind, check func(body string) error) {
	bodyChecksMu.Lock()
	defer bodyChecksMu.Unlock()
	bodyChecks[kind] = check
}

// checkBody holds a body to what its kind requires: a part description's
// sections and size (part.go), and whatever check the package reading the kind
// registered.
func checkBody(kind Kind, body string) error {
	if err := checkPart(kind, body); err != nil {
		return err
	}
	bodyChecksMu.RLock()
	check := bodyChecks[kind]
	bodyChecksMu.RUnlock()
	if check == nil {
		return nil
	}
	return check(body)
}
