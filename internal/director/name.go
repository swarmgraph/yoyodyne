package director

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// A factory's name is its project id, optionally followed by @ and a machine
// name: "shop" is the factory with that project id on this machine, and
// "shop@studio" would be one on a machine named studio. No machine name always
// means this machine. It is the one form a factory is written in wherever it is
// kept or shown: the waits-on-factory marker, change records, the keys of
// alerts.json, and everything the director prints (docs/designs/director.md,
// section 12).
//
// ParseName and Name are the one place that form is read and written, beside
// the code that reaches a factory. Until a build reaches other machines, a name
// carrying a machine name is refused rather than read as a local factory, so a
// name written now never has to be rewritten and one written by a later build
// is refused clearly.

// MachineSeparator separates a factory's project id from its machine name.
const MachineSeparator = "@"

// ErrOtherMachine is the refusal of a name that carries a machine name.
var ErrOtherMachine = errors.New("this names a factory on another machine, which no build reaches yet")

// ParseName reads a factory's name and answers the project id of the factory
// on this machine it names. It refuses a name with a machine name in it
// (ErrOtherMachine), and a project id that is not one.
func ParseName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("the factory's name is empty")
	}
	projectID, machine, named := strings.Cut(name, MachineSeparator)
	if named {
		if projectID == "" || machine == "" {
			return "", fmt.Errorf("the factory's name %q is not a project id followed by @ and a machine name", name)
		}
		return "", fmt.Errorf("%q: %w", name, ErrOtherMachine)
	}
	if err := domain.ValidateIdentifier("project id", projectID); err != nil {
		return "", fmt.Errorf("the factory's name %q is not a project id: %w", name, err)
	}
	return projectID, nil
}

// Name writes the name of the factory on this machine with this project id. It
// refuses a project id containing @, which would read back as a machine name,
// and anything else that is not a project id.
func Name(projectID string) (string, error) {
	if strings.Contains(projectID, MachineSeparator) {
		return "", fmt.Errorf("the project id %q contains %s, which separates a factory's project id from its machine name", projectID, MachineSeparator)
	}
	if err := domain.ValidateIdentifier("project id", projectID); err != nil {
		return "", err
	}
	return projectID, nil
}
