// Package recordjson reads and saves a JSON record that several builds of the
// harness share, as the decision records-shared-across-builds rules
// (docs/decisions/records-shared-across-builds.md, rules 1 to 3).
//
// While a move onto a new build is held, an older build and a newer one read
// and write the same records for hours, and the newer one may have added a
// field. So:
//
//   - Decide is a read that only decides. It steps over every field this build's
//     type does not have, says once per process which ones, and gives nothing
//     back that could be saved.
//   - Load is a read before a write. It decodes the record the same way and also
//     keeps it as it was written, so that Kept.Save copies every field this
//     build's type lacks back into the saved record at the same place: inside a
//     map by the entry's key, inside a list by the identity the element type
//     declares with a RecordKey() string method, and by position only where the
//     list has the length it had when read. Where no match is possible the save
//     is refused, naming the field and the record, and nothing is written.
//   - Both refuse a record whose record_version is higher than this build knows,
//     naming the version, the record and the build that wrote it. A record with
//     no record_version reads as version 1.
//
// record_version and record_build belong to this package and no record's type
// declares them. A save writes them only above version 1: a record at version 1
// is exactly what a record with none reads as, and leaving them off keeps the
// record readable by builds from before this package, which refuse any field
// they do not know.
package recordjson

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
)

const (
	// VersionField is the record's version number.
	VersionField = "record_version"
	// BuildField is the commit of the build that last saved the record, written
	// beside a version above 1 so that a build too old to read it can say which
	// build did.
	BuildField = "record_build"
)

// Kind is one kind of record: what a person calls it, and the highest version of
// it this build knows.
type Kind struct {
	Name    string
	Version int
}

// Keyed is a list element that says which element it is, so that a save can find
// it again in the list as it was read whatever else was added or taken out.
type Keyed interface {
	RecordKey() string
}

// Decide decodes the record at path into value for a read that only decides.
// Fields value's type does not have are stepped over and said once per process.
func (k Kind) Decide(path string, encoded []byte, value any) error {
	tree, err := k.decode(path, encoded, value)
	if err != nil {
		return err
	}
	note(k.Name, unknownPaths(tree, reflect.TypeOf(value)))
	return nil
}

// Kept is a record as it was written, kept for its save.
type Kept struct {
	kind Kind
	path string
	tree *node
}

// Load decodes the record at path into value for a read before a write, and
// keeps the record as written. A nil encoded is a record not yet written, which
// value is left as it is for.
func (k Kind) Load(path string, encoded []byte, value any) (*Kept, error) {
	if encoded == nil {
		return &Kept{kind: k, path: path}, nil
	}
	tree, err := k.decode(path, encoded, value)
	if err != nil {
		return nil, err
	}
	return &Kept{kind: k, path: path, tree: tree}, nil
}

// Save encodes value, indented, with every field the kept record carries that
// value's type lacks copied back at the same place. It refuses, writing nothing,
// where such a field has no place to go. What it answers becomes the record the
// next Save copies from.
func (kept *Kept) Save(value any) ([]byte, error) {
	var plain bytes.Buffer
	encoder := json.NewEncoder(&plain)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encode %s: %w", kept.kind.Name, err)
	}
	saved, err := parse(plain.Bytes())
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", kept.kind.Name, err)
	}
	if saved.kind != objectNode {
		return nil, fmt.Errorf("encode %s: a record is a JSON object", kept.kind.Name)
	}
	if kept.tree != nil {
		if err := carry(kept.tree, saved, reflect.TypeOf(value), ""); err != nil {
			return nil, fmt.Errorf("refused to save %s, %s: %w", kept.kind.Name, kept.path, err)
		}
	}
	if kept.kind.Version > 1 {
		saved.set(VersionField, &node{kind: scalarNode, raw: []byte(strconv.Itoa(kept.kind.Version))})
		build, _ := json.Marshal(buildinfo.Commit())
		saved.set(BuildField, &node{kind: scalarNode, raw: build})
	}
	var out bytes.Buffer
	saved.write(&out, "")
	out.WriteByte('\n')
	kept.tree = saved
	return out.Bytes(), nil
}

// decode reads the record's version, refuses one this build does not know, and
// decodes the rest into value without refusing a field value's type lacks.
func (k Kind) decode(path string, encoded []byte, value any) (*node, error) {
	tree, err := parse(encoded)
	if err != nil {
		return nil, fmt.Errorf("%s, %s: %w", k.Name, path, err)
	}
	if tree.kind != objectNode {
		return nil, fmt.Errorf("%s, %s: a record is a JSON object", k.Name, path)
	}
	version, build := 1, ""
	if raw := tree.take(VersionField); raw != nil {
		read, err := strconv.Atoi(string(raw.raw))
		if raw.kind != scalarNode || err != nil || read < 1 {
			return nil, fmt.Errorf("%s, %s: its %s is %s, where a whole number of at least 1 is read", k.Name, path, VersionField, raw.text())
		}
		version = read
	}
	if raw := tree.take(BuildField); raw != nil {
		_ = json.Unmarshal(raw.text(), &build)
	}
	if version > k.Version {
		if build == "" {
			build = "that the record does not name"
		}
		this := buildinfo.Commit()
		if this == "" {
			this = "whose commit is not recorded"
		}
		return nil, fmt.Errorf("%s, %s, has record version %d, written by build %s, and this build, %s, reads at most version %d; restarting this process onto the newer build reads it", k.Name, path, version, build, this, k.Version)
	}
	var plain bytes.Buffer
	tree.write(&plain, "")
	if err := json.Unmarshal(plain.Bytes(), value); err != nil {
		return nil, fmt.Errorf("%s, %s: %w", k.Name, path, err)
	}
	return tree, nil
}

// carry copies into saved every field of read, the same value as written, that
// target lacks.
func carry(read, saved *node, target reflect.Type, at string) error {
	for target != nil && target.Kind() == reflect.Pointer {
		target = target.Elem()
	}
	if target == nil || opaque(target) || read.kind != saved.kind {
		return nil
	}
	switch {
	case read.kind == objectNode && target.Kind() == reflect.Struct:
		fields := fieldsOf(target)
		for _, member := range read.members {
			field, known := fields.find(member.key)
			if !known {
				if saved.get(member.key) == nil {
					saved.members = append(saved.members, member)
				}
				continue
			}
			if inSaved := saved.get(member.key); inSaved != nil {
				if err := carry(member.value, inSaved, field, at+member.key+"."); err != nil {
					return err
				}
			}
		}
	case read.kind == objectNode && target.Kind() == reflect.Map:
		// A map's entry is matched by its key. One this build took out is gone
		// because this build took it out.
		for _, member := range read.members {
			if inSaved := saved.get(member.key); inSaved != nil {
				if err := carry(member.value, inSaved, target.Elem(), at+member.key+"."); err != nil {
					return err
				}
			}
		}
	case read.kind == arrayNode && (target.Kind() == reflect.Slice || target.Kind() == reflect.Array):
		return carryList(read, saved, target.Elem(), at)
	}
	return nil
}

// carryList matches each element saved with the one read: by the element type's
// RecordKey where it declares one, and otherwise by position, only where the
// list kept its length. An element read whose identity is no longer saved was
// taken out by this build, which may; any other element read that finds no match
// and carries a field this build does not know refuses the save.
func carryList(read, saved *node, element reflect.Type, at string) error {
	matched := make([]bool, len(read.elements))
	keyed := element.Implements(keyedType) || reflect.PointerTo(element).Implements(keyedType)
	savedKeys := map[string]bool{}
	switch {
	case keyed:
		readKeys := map[string][]int{}
		for index, raw := range read.elements {
			if key, ok := keyOf(raw, element); ok {
				readKeys[key] = append(readKeys[key], index)
			}
		}
		for _, inSaved := range saved.elements {
			key, ok := keyOf(inSaved, element)
			if !ok {
				continue
			}
			savedKeys[key] = true
			from := readKeys[key]
			if len(from) != 1 {
				continue
			}
			matched[from[0]] = true
			if err := carry(read.elements[from[0]], inSaved, element, at+"[]."); err != nil {
				return err
			}
		}
	case len(read.elements) == len(saved.elements):
		for index := range read.elements {
			matched[index] = true
			if err := carry(read.elements[index], saved.elements[index], element, at+"[]."); err != nil {
				return err
			}
		}
	}
	for index, raw := range read.elements {
		if matched[index] {
			continue
		}
		if keyed {
			if key, ok := keyOf(raw, element); ok && !savedKeys[key] {
				continue
			}
		}
		lost := unknownPaths(raw, element)
		if len(lost) == 0 {
			continue
		}
		why := fmt.Sprintf("its elements declare no identity and its length changed from %d to %d", len(read.elements), len(saved.elements))
		if keyed {
			why = "more than one element read or saved has the same identity"
		}
		return fmt.Errorf("its field %s%s is one this build does not know, inside a list where %s, so it has no place in the saved record", at+"[].", lost[0], why)
	}
	return nil
}

var keyedType = reflect.TypeOf((*Keyed)(nil)).Elem()

// keyOf is the RecordKey of one element of a list, as the tree holds it.
func keyOf(raw *node, element reflect.Type) (string, bool) {
	var plain bytes.Buffer
	raw.write(&plain, "")
	decoded := reflect.New(element)
	if err := json.Unmarshal(plain.Bytes(), decoded.Interface()); err != nil {
		return "", false
	}
	if keyed, ok := decoded.Elem().Interface().(Keyed); ok {
		return keyed.RecordKey(), true
	}
	return decoded.Interface().(Keyed).RecordKey(), true
}

// unknownPaths names every field read carries that target lacks, as a dotted
// path, sorted.
func unknownPaths(read *node, target reflect.Type) []string {
	found := map[string]bool{}
	collect(read, target, "", found)
	named := make([]string, 0, len(found))
	for path := range found {
		named = append(named, path)
	}
	sort.Strings(named)
	return named
}

func collect(read *node, target reflect.Type, at string, found map[string]bool) {
	for target != nil && target.Kind() == reflect.Pointer {
		target = target.Elem()
	}
	if target == nil || opaque(target) {
		return
	}
	switch {
	case read.kind == objectNode && target.Kind() == reflect.Struct:
		fields := fieldsOf(target)
		for _, member := range read.members {
			if field, known := fields.find(member.key); known {
				collect(member.value, field, at+member.key+".", found)
			} else {
				found[at+member.key] = true
			}
		}
	case read.kind == objectNode && target.Kind() == reflect.Map:
		for _, member := range read.members {
			collect(member.value, target.Elem(), at+"[].", found)
		}
	case read.kind == arrayNode && (target.Kind() == reflect.Slice || target.Kind() == reflect.Array):
		for _, element := range read.elements {
			collect(element, target.Elem(), at+"[].", found)
		}
	}
}

type fields map[string]reflect.Type

// find matches a key to a field as encoding/json does: exactly, and otherwise
// without regard to case.
func (f fields) find(key string) (reflect.Type, bool) {
	if found, ok := f[key]; ok {
		return found, true
	}
	for name, found := range f {
		if strings.EqualFold(name, key) {
			return found, true
		}
	}
	return nil, false
}

// fieldsOf maps the names a struct's fields are written under to their types,
// an embedded struct's fields at this level, as encoding/json writes them.
func fieldsOf(target reflect.Type) fields {
	into := fields{}
	collectFields(target, into)
	return into
}

func collectFields(target reflect.Type, into fields) {
	for index := 0; index < target.NumField(); index++ {
		each := target.Field(index)
		tag := each.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if each.Anonymous && name == "" {
			embedded := each.Type
			for embedded.Kind() == reflect.Pointer {
				embedded = embedded.Elem()
			}
			if embedded.Kind() == reflect.Struct && !opaque(each.Type) {
				collectFields(embedded, into)
				continue
			}
		}
		if !each.IsExported() {
			continue
		}
		if name == "" {
			name = each.Name
		}
		if _, taken := into[name]; !taken {
			into[name] = each.Type
		}
	}
}

var (
	jsonUnmarshaler = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
	textUnmarshaler = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()
)

// opaque is a type that decodes itself, or an empty interface: what is inside is
// data rather than a shape this build could be missing part of.
func opaque(target reflect.Type) bool {
	if target.Kind() == reflect.Interface {
		return true
	}
	if target.Implements(jsonUnmarshaler) || target.Implements(textUnmarshaler) {
		return true
	}
	pointer := reflect.PointerTo(target)
	return pointer.Implements(jsonUnmarshaler) || pointer.Implements(textUnmarshaler)
}

// notices is where a read that only decides says what it stepped over, once for
// the life of the process: saying it on every pass is a line a minute nobody
// reads. Standard error keeps a command's JSON answer parseable.
var notices = struct {
	sync.Mutex
	said map[string]bool
	to   io.Writer
}{said: map[string]bool{}, to: os.Stderr}

func note(record string, stepped []string) {
	if len(stepped) == 0 {
		return
	}
	notice := fmt.Sprintf("this build does not know %s in %s, and decided from the rest of the record without them; a newer build wrote them, and restarting this process onto it reads them",
		strings.Join(stepped, ", "), record)
	notices.Lock()
	defer notices.Unlock()
	if notices.said[notice] {
		return
	}
	notices.said[notice] = true
	fmt.Fprintln(notices.to, notice)
}
