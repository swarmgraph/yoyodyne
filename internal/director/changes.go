package director

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// A change that spans products is one file in director/changes/, written only
// by the director's own code through the confined writer
// (docs/designs/director.md, section 6). It holds the purpose, the agreed
// interface, one part per product naming its factory by name, what each
// factory admitted for its part or why it declined, the order of the parts,
// and when and why the record changed.
//
// It holds no copy of any part's progress: whether a part's item is open,
// landed or live is read from its factory each time it is shown. And it holds
// no path, binary, launch agent, configuration path or process id of any
// factory: those are found afresh by Reach each time a factory is reached
// (section 12), so no field below can carry one.

// ChangesDirectory holds the change records, under DirectoryName.
const ChangesDirectory = "changes"

// ChangeSchemaVersion is the version of a change record.
const ChangeSchemaVersion = 1

// MaxInterfaceBytes bounds the agreed interface between the products.
const MaxInterfaceBytes = 8 << 10

// MaxPurposeBytes bounds the purpose, in the operator's words.
const MaxPurposeBytes = 2 << 10

// MaxPartBytes bounds what one part must do.
const MaxPartBytes = 2 << 10

var changeIDPattern = regexp.MustCompile(`^change-[a-f0-9]{16}$`)

// Change is one change that spans products.
type Change struct {
	SchemaVersion int    `json:"schema_version"`
	ID            string `json:"id"`
	// Purpose is the change's purpose in the operator's words, and Interface
	// the agreed interface between the products.
	Purpose   string    `json:"purpose"`
	Interface string    `json:"interface,omitempty"`
	Parts     []Part    `json:"parts"`
	OpenedAt  time.Time `json:"opened_at"`
	// History is when the record changed and why, oldest first, its opening
	// included.
	History []Changed `json:"history"`
	// ClosedAt is when the change was closed, and is zero while it is open.
	ClosedAt time.Time `json:"closed_at,omitzero"`
}

// Part is one product's part of a change.
type Part struct {
	// Factory is the factory the part is asked of, in the one name form
	// (ParseName).
	Factory string `json:"factory"`
	// Does is what this part must do.
	Does string `json:"does"`
	// Interface is the part of the agreed interface this factory needs, and is
	// empty where it needs the whole of it.
	Interface string `json:"interface,omitempty"`
	// After names, by factory, the parts that must be done before this one
	// starts: the order.
	After []string `json:"after,omitempty"`
	// Asked is the report the factory filed for its Lead Product Manager when
	// the director asked it for this part, and is empty until it is asked.
	Asked string `json:"asked,omitempty"`
	// Admitted is the item she admitted for the part, and Declined why she
	// declined it; at most one is set.
	Admitted string `json:"admitted,omitempty"`
	Declined string `json:"declined,omitempty"`
	// MarkerFound says the admitted item's description was read and holds it
	// behind every part in After, and MarkerReport is the one further report
	// filed where it did not.
	MarkerFound  bool   `json:"marker_found,omitempty"`
	MarkerReport string `json:"marker_report,omitempty"`
}

// Changed is one change to the record: when, and why.
type Changed struct {
	At  time.Time `json:"at"`
	Why string    `json:"why"`
}

// NewChange opens a change with a fresh id.
func NewChange(purpose, agreed string, parts []Part, now time.Time) (Change, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return Change{}, fmt.Errorf("a change id could not be made: %w", err)
	}
	change := Change{
		SchemaVersion: ChangeSchemaVersion,
		ID:            "change-" + hex.EncodeToString(raw),
		Purpose:       strings.TrimSpace(purpose),
		Interface:     strings.TrimSpace(agreed),
		Parts:         parts,
		OpenedAt:      now.UTC(),
	}
	change.Record(now, "opened")
	return change, change.Validate()
}

// Record notes that the record changed, and why.
func (c *Change) Record(at time.Time, why string) {
	c.History = append(c.History, Changed{At: at.UTC(), Why: strings.Join(strings.Fields(why), " ")})
}

// Open says the change has not been closed.
func (c Change) Open() bool { return c.ClosedAt.IsZero() }

// Part answers the part asked of the named factory.
func (c *Change) Part(factory string) (*Part, bool) {
	for index := range c.Parts {
		if c.Parts[index].Factory == factory {
			return &c.Parts[index], true
		}
	}
	return nil, false
}

// Validate reports every way the record breaks its rules at once.
func (c Change) Validate() error {
	var problems []error
	if c.SchemaVersion != ChangeSchemaVersion {
		problems = append(problems, fmt.Errorf("schema_version must be %d", ChangeSchemaVersion))
	}
	if !changeIDPattern.MatchString(c.ID) {
		problems = append(problems, fmt.Errorf("the change id %q is not one the director gives", c.ID))
	}
	problems = append(problems, bounded("the purpose", c.Purpose, MaxPurposeBytes, true))
	problems = append(problems, bounded("the agreed interface", c.Interface, MaxInterfaceBytes, false))
	if c.OpenedAt.IsZero() || len(c.History) == 0 {
		problems = append(problems, errors.New("a change records when it was opened"))
	}
	if len(c.Parts) == 0 {
		problems = append(problems, errors.New("a change has at least one part"))
	}
	named := map[string]bool{}
	for _, part := range c.Parts {
		if _, err := ParseName(part.Factory); err != nil {
			problems = append(problems, fmt.Errorf("a part's factory: %w", err))
		}
		if named[part.Factory] {
			problems = append(problems, fmt.Errorf("%s has two parts; a change has one part per product", part.Factory))
		}
		named[part.Factory] = true
		problems = append(problems, bounded("what "+part.Factory+"'s part must do", part.Does, MaxPartBytes, true))
		problems = append(problems, bounded("the interface "+part.Factory+"'s part needs", part.Interface, MaxInterfaceBytes, false))
		if part.Admitted != "" && part.Declined != "" {
			problems = append(problems, fmt.Errorf("%s's part is recorded both admitted and declined", part.Factory))
		}
	}
	for _, part := range c.Parts {
		for _, first := range part.After {
			if first == part.Factory || !named[first] {
				problems = append(problems, fmt.Errorf("%s's part comes after %s, which is not another part of this change", part.Factory, first))
			}
		}
	}
	if cycle := c.cycle(); cycle != "" {
		problems = append(problems, fmt.Errorf("the order goes round in a circle through %s, so no part could start", cycle))
	}
	return errors.Join(problems...)
}

func bounded(what, text string, limit int, required bool) error {
	switch {
	case required && strings.TrimSpace(text) == "":
		return fmt.Errorf("%s is required", what)
	case len(text) > limit:
		return fmt.Errorf("%s is %d bytes, over its limit of %d", what, len(text), limit)
	}
	return nil
}

// cycle names a part whose order leads back to itself, and is empty where none
// does.
func (c Change) cycle() string {
	after := map[string][]string{}
	for _, part := range c.Parts {
		after[part.Factory] = part.After
	}
	state := map[string]int{} // 1 being walked, 2 done
	var walk func(string) bool
	walk = func(factory string) bool {
		switch state[factory] {
		case 1:
			return true
		case 2:
			return false
		}
		state[factory] = 1
		for _, first := range after[factory] {
			if walk(first) {
				return true
			}
		}
		state[factory] = 2
		return false
	}
	for _, part := range c.Parts {
		if walk(part.Factory) {
			return part.Factory
		}
	}
	return ""
}

// SaveChange writes a change record whole, through the confined writer, so an
// interrupted write leaves the earlier record rather than half of this one.
func SaveChange(home string, change Change) error {
	if err := change.Validate(); err != nil {
		return fmt.Errorf("the change record %s was not written: %w", change.ID, err)
	}
	root, err := repowrite.NewRoot(home)
	if err != nil {
		return err
	}
	content, err := json.MarshalIndent(change, "", "  ")
	if err != nil {
		return err
	}
	_, err = root.WriteFile(DirectoryName+"/"+ChangesDirectory+"/"+change.ID+".json", append(content, '\n'))
	return err
}

// LoadChanges reads every change record, oldest first. A home with none has no
// change that spans products.
func LoadChanges(home string) ([]Change, error) {
	directory := filepath.Join(home, DirectoryName, ChangesDirectory)
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the director's change records in %s could not be read: %w", directory, err)
	}
	var changes []Change
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".json") || repowrite.IsTemporaryFile(name) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			return nil, fmt.Errorf("the change record %s could not be read: %w", name, err)
		}
		var change Change
		if err := json.Unmarshal(content, &change); err != nil {
			return nil, fmt.Errorf("the change record %s could not be read: %w", name, err)
		}
		if err := change.Validate(); err != nil {
			return nil, fmt.Errorf("the change record %s breaks its rules: %w", name, err)
		}
		changes = append(changes, change)
	}
	slices.SortFunc(changes, func(a, b Change) int { return a.OpenedAt.Compare(b.OpenedAt) })
	return changes, nil
}
