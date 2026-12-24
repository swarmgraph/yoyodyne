package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"go.yaml.in/yaml/v3"
)

// The typed configuration write: a role sets one key it owns in the project's
// configuration file (docs/designs/portable-agent-configuration.md, section 6,
// and docs/decisions/role-configuration-changes-stay-in-the-repository.md).
// This file writes the value into the file's content in memory and returns the
// new content. It writes nothing to disk and lands nothing; preparing the
// change apart from the primary checkout and carrying it through a reviewed run
// are the callers'.
//
// The file is edited as text rather than decoded and encoded again, so its
// comments, blank lines, quoting and order are kept exactly as they were outside
// the one entry the write replaces or adds. The parsed file is used only to find
// where that entry is. What came out is then checked twice: decoded, it must
// equal the old file with that key alone set to the value, and it must still
// load as this project's configuration.

// RoleWrite is one role's write of one configuration key.
type RoleWrite struct {
	// Role is the role making the write.
	Role domain.AgentRole
	// Key is the key, dotted as the configuration file writes it:
	// "execution.check_timeout", "recurring_tasks.sweep.every".
	Key string
	// Value is the new value, as it would decode from YAML: a string, a number,
	// a boolean, a list, or a mapping.
	Value any
	// Seen is RoleKeyDigest of the key's value as the role saw it when it
	// decided, so a value that moved since is never written over.
	Seen string
}

// roleKeyDeciders says which role decides the values a role may apply. Every
// key on roleApplicableKeys is the development manager's to decide (section 6's
// table); a program manager proposes a value and the Lead Product Manager and
// the operator direct one, and in each case she applies it.
var roleKeyDeciders = map[domain.AgentRole]bool{
	domain.RoleDevelopmentManager: true,
}

// RoleOwnsKey refuses a write of key by role unless the key is one a role may
// apply and role is the one that decides it. The refusal names the key and the
// reason.
func RoleOwnsKey(role domain.AgentRole, key string) error {
	if err := RoleMayApply(key); err != nil {
		return err
	}
	if !roleKeyDeciders[role] {
		return fmt.Errorf("%s is refused for the %s's write: the development manager decides the values a role may apply, so the %s may propose this one to her and she applies it", strings.Join(roleKeySegments(key), "."), roleName(role), roleName(role))
	}
	return nil
}

func roleName(role domain.AgentRole) string {
	if role == "" {
		return "unnamed role"
	}
	return strings.ReplaceAll(string(role), "-", " ")
}

// roleKeyAbsentDigest is the digest of a key the file does not set. No value's
// canonical form is empty, so it never equals the digest of one.
var roleKeyAbsentDigest = digestOfCanonical(nil)

// RoleKeyDigest is the digest of key's value in content, which a role records
// as what it saw when it decided. It is taken over the value as it decodes,
// not as it is written, so a comment or a change of quoting does not move it,
// and a key the file does not set has a digest of its own.
func RoleKeyDigest(content []byte, key string) (string, error) {
	segments, err := roleWriteSegments(key)
	if err != nil {
		return "", err
	}
	root, err := roleWriteRoot(content)
	if err != nil {
		return "", err
	}
	path, err := findRoleKey(root, segments)
	if err != nil {
		return "", err
	}
	return path.digest()
}

// WriteRoleKey sets write.Key to write.Value in content, the project
// configuration file kept at path, and returns the new content. Nothing else in
// content changes. It refuses a key the role does not own, a value that moved
// since the role saw it, and content that would no longer load as the project's
// configuration, each naming the key and the reason. activations is handed to
// the load as LoadResolvedActivated takes it; nil refuses an agent that names a
// role definition, as LoadResolved does.
func WriteRoleKey(path string, content []byte, write RoleWrite, activations RoleActivationReader) ([]byte, error) {
	if err := RoleOwnsKey(write.Role, write.Key); err != nil {
		return nil, err
	}
	segments, err := roleWriteSegments(write.Key)
	if err != nil {
		return nil, err
	}
	key := strings.Join(segments, ".")
	root, err := roleWriteRoot(content)
	if err != nil {
		return nil, err
	}
	found, err := findRoleKey(root, segments)
	if err != nil {
		return nil, err
	}
	current, err := found.digest()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(write.Seen) != current {
		return nil, fmt.Errorf("%s has moved since the role saw it: the role decided against the value with digest %s, and the file now holds %s with digest %s, so the write is refused rather than made over the newer value", key, strings.TrimSpace(write.Seen), found.describe(), current)
	}

	written, err := found.splice(content, segments, write.Value)
	if err != nil {
		return nil, err
	}
	if err := sameApartFrom(content, written, segments, write.Value); err != nil {
		return nil, err
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve config path %q: %w", path, err)
	}
	if _, err := loadResolvedSource(absolute, bytes.NewReader(written), nil, loadAgents, activations); err != nil {
		return nil, fmt.Errorf("the configuration with %s set to %s no longer loads, so the write is refused: %w", key, describeValue(write.Value), err)
	}
	return written, nil
}

// roleWriteSegments splits a key into the mapping keys it names. A write sets
// a key in a mapping, or a whole list, and never one entry of a list, because
// an entry's position is not a name the file keeps.
func roleWriteSegments(key string) ([]string, error) {
	segments := roleKeySegments(key)
	if len(segments) == 0 {
		return nil, errors.New("a role's write names no configuration key")
	}
	for _, segment := range segments {
		if _, err := strconv.Atoi(segment); err == nil || segment == "[]" || segment == SchemaAnyKey {
			return nil, fmt.Errorf("%s is refused for a role's write: it names an entry of a list rather than a key, and a write sets a key or a whole list", strings.Join(segments, "."))
		}
	}
	return segments, nil
}

func roleWriteRoot(content []byte) (*yaml.Node, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("read the configuration for a role's write: %w", err)
	}
	root := documentContent(&document)
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("read the configuration for a role's write: the file does not hold a mapping of settings")
	}
	return root, nil
}

// roleKeyLevel is one mapping on the way to the key: the mapping, and the
// position of the segment's entry in it, or -1 where the mapping lacks it.
type roleKeyLevel struct {
	mapping *yaml.Node
	entry   int
}

func (l roleKeyLevel) key() *yaml.Node   { return l.mapping.Content[2*l.entry] }
func (l roleKeyLevel) value() *yaml.Node { return l.mapping.Content[2*l.entry+1] }

// roleKeyPath is where a key is in the file: one level for each segment found,
// and, where the file stops short of the key, the level that holds the last
// segment found with nothing under it.
type roleKeyPath struct {
	levels []roleKeyLevel
	// found is how many segments the file sets; it is the whole key when the
	// key is set.
	found    int
	segments int
}

func findRoleKey(root *yaml.Node, segments []string) (roleKeyPath, error) {
	path := roleKeyPath{segments: len(segments)}
	mapping := root
	for depth, segment := range segments {
		if problem := roleWriteMappingProblem(mapping); problem != "" {
			return roleKeyPath{}, fmt.Errorf("%s is refused for a role's write: %s", strings.Join(segments[:depth+1], "."), problem)
		}
		entry := -1
		for index := 0; index+1 < len(mapping.Content); index += 2 {
			if mapping.Content[index].Value == segment {
				entry = index / 2
				break
			}
		}
		if entry < 0 {
			path.levels = append(path.levels, roleKeyLevel{mapping: mapping, entry: -1})
			return path, nil
		}
		level := roleKeyLevel{mapping: mapping, entry: entry}
		path.levels = append(path.levels, level)
		path.found = depth + 1
		value := level.value()
		if value.Kind == yaml.AliasNode || value.Anchor != "" {
			return roleKeyPath{}, fmt.Errorf("%s is refused for a role's write: the file shares its value with another place through a YAML anchor, so writing it here would change that place too", strings.Join(segments[:depth+1], "."))
		}
		if depth+1 == len(segments) {
			return path, nil
		}
		if roleWriteEmpty(value) {
			return path, nil
		}
		if value.Kind != yaml.MappingNode {
			return roleKeyPath{}, fmt.Errorf("%s is refused for a role's write: %s holds a value that is not a mapping, so nothing can be set under it", strings.Join(segments, "."), strings.Join(segments[:depth+1], "."))
		}
		mapping = value
	}
	return path, nil
}

// roleWriteMappingProblem says why a mapping on the way to a key cannot be
// edited as text, or nothing where it can.
func roleWriteMappingProblem(mapping *yaml.Node) string {
	if mapping.Style&yaml.FlowStyle != 0 {
		return "the file writes it inside braces on one line, which the write does not edit; write that section as one key to a line"
	}
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == "<<" {
			return "the file merges another mapping into it with <<, so where its value comes from is not one place in the file"
		}
	}
	return ""
}

// roleWriteEmpty is a value that holds nothing: written empty, null, or {}.
// A key under one is set by replacing it.
func roleWriteEmpty(value *yaml.Node) bool {
	if value.Kind == yaml.ScalarNode && value.ShortTag() == "!!null" {
		return true
	}
	return value.Kind == yaml.MappingNode && len(value.Content) == 0
}

func (p roleKeyPath) set() bool { return p.found == p.segments }

func (p roleKeyPath) current() *yaml.Node {
	if !p.set() {
		return nil
	}
	return p.levels[len(p.levels)-1].value()
}

func (p roleKeyPath) digest() (string, error) {
	node := p.current()
	if node == nil {
		return roleKeyAbsentDigest, nil
	}
	var value any
	if err := node.Decode(&value); err != nil {
		return "", fmt.Errorf("read the value a role's write would replace: %w", err)
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("read the value a role's write would replace: %w", err)
	}
	return digestOfCanonical(canonical), nil
}

func (p roleKeyPath) describe() string {
	node := p.current()
	if node == nil {
		return "no value for it"
	}
	var value any
	if err := node.Decode(&value); err != nil {
		return "a value that cannot be read"
	}
	return describeValue(value)
}

func digestOfCanonical(canonical []byte) string {
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func describeValue(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(encoded)
}

// splice returns content with the key set to value. Where the file sets the
// key, or stops at an empty value on the way to it, that entry's lines are
// replaced; where it stops at a mapping that lacks the next segment, the new
// entry is added after that mapping's last entry.
func (p roleKeyPath) splice(content []byte, segments []string, value any) ([]byte, error) {
	lines := splitLines(content)
	last := p.levels[len(p.levels)-1]
	if last.entry >= 0 {
		// The key is set, or the file stops at an empty value: replace the entry.
		depth := len(p.levels) - 1
		key := last.key()
		start := key.Line - 1
		end := p.entryEnd(depth, lines)
		prefix := lines[start][:min(key.Column-1, len(lines[start]))]
		indent := key.Column - 1
		rendered, err := renderRoleEntry(segments[depth:], value, indent)
		if err != nil {
			return nil, err
		}
		rendered = prefix + strings.TrimPrefix(rendered, strings.Repeat(" ", indent))
		return joinSplice(lines, start, end+1, rendered), nil
	}
	// The mapping lacks the segment: add the entry after its last one.
	depth := len(p.levels) - 1
	mapping := last.mapping
	if len(mapping.Content) == 0 {
		return nil, fmt.Errorf("%s is refused for a role's write: the file holds no settings to add it beside", strings.Join(segments, "."))
	}
	lastEntry := roleKeyLevel{mapping: mapping, entry: len(mapping.Content)/2 - 1}
	levels := append(append([]roleKeyLevel(nil), p.levels[:depth]...), lastEntry)
	end := roleKeyPath{levels: levels}.entryEnd(depth, lines)
	rendered, err := renderRoleEntry(segments[depth:], value, mapping.Content[0].Column-1)
	if err != nil {
		return nil, err
	}
	if end >= 0 && !strings.HasSuffix(lines[end], "\n") {
		lines[end] += "\n"
	}
	return joinSplice(lines, end+1, end+1, rendered), nil
}

// entryEnd is the index of the last line of the entry at depth: the line
// before whatever entry follows it at that depth or above, less the blank and
// comment lines just before that entry, which belong to it.
func (p roleKeyPath) entryEnd(depth int, lines []string) int {
	start := p.levels[depth].key().Line - 1
	next := len(lines)
	for level := depth; level >= 0; level-- {
		at := p.levels[level]
		following := 2 * (at.entry + 1)
		if following < len(at.mapping.Content) {
			next = at.mapping.Content[following].Line - 1
			break
		}
	}
	end := next - 1
	for end > start {
		trimmed := strings.TrimSpace(lines[end])
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			break
		}
		end--
	}
	return end
}

// renderRoleEntry writes segments, nested, with value under the last of them,
// as block YAML whose every line is indented by indent spaces.
func renderRoleEntry(segments []string, value any, indent int) (string, error) {
	node := &yaml.Node{}
	if err := node.Encode(value); err != nil {
		return "", fmt.Errorf("%s: the value cannot be written as YAML: %w", strings.Join(segments, "."), err)
	}
	for index := len(segments) - 1; index >= 0; index-- {
		node = &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: segments[index]}, node,
		}}
	}
	var buffer bytes.Buffer
	encoder := yaml.NewEncoder(&buffer)
	encoder.SetIndent(2)
	if err := encoder.Encode(node); err != nil {
		return "", fmt.Errorf("%s: the value cannot be written as YAML: %w", strings.Join(segments, "."), err)
	}
	if err := encoder.Close(); err != nil {
		return "", err
	}
	pad := strings.Repeat(" ", indent)
	var out strings.Builder
	for _, line := range splitLines(buffer.Bytes()) {
		if strings.TrimSpace(line) != "" {
			out.WriteString(pad)
		}
		out.WriteString(line)
	}
	return out.String(), nil
}

// splitLines splits content into its lines, each keeping its newline; a last
// line without one stays without it.
func splitLines(content []byte) []string {
	lines := strings.SplitAfter(string(content), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func joinSplice(lines []string, from, to int, rendered string) []byte {
	var out strings.Builder
	for _, line := range lines[:from] {
		out.WriteString(line)
	}
	out.WriteString(rendered)
	for _, line := range lines[to:] {
		out.WriteString(line)
	}
	return []byte(out.String())
}

// sameApartFrom checks that written decodes to exactly what content decodes to
// with the key alone set to value, so the edit as text changed nothing else.
func sameApartFrom(content, written []byte, segments []string, value any) error {
	key := strings.Join(segments, ".")
	var before, after any
	if err := yaml.Unmarshal(content, &before); err != nil {
		return fmt.Errorf("read the configuration for a role's write: %w", err)
	}
	if err := yaml.Unmarshal(written, &after); err != nil {
		return fmt.Errorf("the write of %s produced a file that cannot be read, so it is refused: %w", key, err)
	}
	encoded, err := yaml.Marshal(value)
	if err != nil {
		return fmt.Errorf("%s: the value cannot be written as YAML: %w", key, err)
	}
	var decoded any
	if err := yaml.Unmarshal(encoded, &decoded); err != nil {
		return fmt.Errorf("%s: the value cannot be read back as YAML: %w", key, err)
	}
	mapping, _ := before.(map[string]any)
	for index, segment := range segments {
		if index == len(segments)-1 {
			mapping[segment] = decoded
			break
		}
		child, ok := mapping[segment].(map[string]any)
		if !ok {
			child = map[string]any{}
			mapping[segment] = child
		}
		mapping = child
	}
	want, err := json.Marshal(before)
	if err != nil {
		return fmt.Errorf("read the configuration for a role's write: %w", err)
	}
	got, err := json.Marshal(after)
	if err != nil {
		return fmt.Errorf("read the written configuration: %w", err)
	}
	if !bytes.Equal(want, got) {
		return fmt.Errorf("the write of %s would change more of the file than that key, so it is refused", key)
	}
	return nil
}
