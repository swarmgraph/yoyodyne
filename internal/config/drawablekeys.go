package config

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// partlyRead reads a configuration file for the picture of the workflow where
// reading it whole fails. What cannot be read of an agent, or of a setting the
// picture has a box for, is left out of the document and named. It returns an
// error where anything else cannot be read, so the file is then refused whole.
//
// Each agent and each such setting is tried by itself, beside the version and
// the bundle the file extends, in the same strict reading and resolving the
// harness loads with.
func partlyRead(source []byte, read func([]byte) (Resolved, error)) (Resolved, Unread, error) {
	if resolved, err := read(source); err == nil {
		return resolved, Unread{}, nil
	}
	top, err := onlyMapping(source)
	if err != nil {
		return Resolved{}, Unread{}, err
	}
	var base []*yaml.Node
	for _, key := range []string{"version", "extends"} {
		if value := valueOf(top, key); value != nil {
			base = append(base, keyNode(key), value)
		}
	}
	// reads is whether a value reads at a place in the file, with nothing else
	// in the file but the base.
	reads := func(value *yaml.Node, place ...string) bool {
		for _, key := range slices.Backward(place) {
			value = mapping(keyNode(key), value)
		}
		alone, err := yaml.Marshal(mapping(append(slices.Clone(base), value.Content...)...))
		if err != nil {
			return false
		}
		_, err = read(alone)
		return err == nil
	}
	if !reads(mapping()) {
		return Resolved{}, Unread{}, errors.New("the version or the bundle extended cannot be read")
	}

	var unread Unread
	for _, setting := range drawnSettings {
		marked := false
		for _, place := range setting.decoded {
			section := top
			path := strings.Split(place, ".")
			for _, key := range path[:len(path)-1] {
				section = valueOf(section, key)
			}
			if value := valueOf(section, path[len(path)-1]); value != nil && !reads(value, path...) {
				drop(section, path[len(path)-1])
				marked = true
			}
		}
		if marked {
			unread.Settings = append(unread.Settings, setting.keys...)
		}
	}
	if agents := valueOf(top, "agents"); agents != nil && agents.Kind == yaml.MappingNode {
		for at := 0; at+1 < len(agents.Content); at += 2 {
			name, entry := agents.Content[at].Value, agents.Content[at+1]
			if reads(mapping(agents.Content[at], entry), "agents") {
				continue
			}
			if name == "<<" {
				return Resolved{}, Unread{}, errors.New("the agents merged in from elsewhere in the file cannot be read")
			}
			unread.Agents = append(unread.Agents, name)
			agents.Content[at+1] = whatReads(entry, func(kept *yaml.Node) bool { return reads(kept, "agents", name) })
		}
	}

	rest, err := yaml.Marshal(top)
	if err != nil {
		return Resolved{}, Unread{}, err
	}
	resolved, err := read(rest)
	return resolved, unread, err
}

// whatReads is an agent's entry with each key kept that still reads beside
// those kept before it. Whether the agent is disabled is tried last, so an
// entry that disables an agent and configures it too keeps its box.
func whatReads(entry *yaml.Node, reads func(*yaml.Node) bool) *yaml.Node {
	kept := mapping()
	if entry.Kind != yaml.MappingNode {
		return kept
	}
	for _, last := range []bool{false, true} {
		for at := 0; at+1 < len(entry.Content); at += 2 {
			if (entry.Content[at].Value == "disabled") != last {
				continue
			}
			with := mapping(append(slices.Clone(kept.Content), entry.Content[at], entry.Content[at+1])...)
			if reads(with) {
				kept = with
			}
		}
	}
	return kept
}

// onlyMapping is the one document of a source, with every alias written out, so
// that any part of it can be read without the rest.
func onlyMapping(source []byte) (*yaml.Node, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(source))
	var root, extra yaml.Node
	if err := decoder.Decode(&root); err != nil {
		return nil, err
	}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("the file holds more than one document")
	}
	left := mostNodes
	top := writtenOut(documentContent(&root), &left)
	if left < 0 || top == nil || top.Kind != yaml.MappingNode {
		return nil, errors.New("the file is no mapping of settings, or repeats itself without end")
	}
	return top, nil
}

// mostNodes is far more than any configuration holds. Aliases may name what
// holds them, or multiply, and this is where writing them out stops.
const mostNodes = 100_000

func writtenOut(node *yaml.Node, left *int) *yaml.Node {
	if *left--; *left < 0 || node == nil {
		return node
	}
	if node.Kind == yaml.AliasNode {
		return writtenOut(node.Alias, left)
	}
	out := *node
	out.Anchor, out.Content = "", make([]*yaml.Node, len(node.Content))
	for i, child := range node.Content {
		out.Content[i] = writtenOut(child, left)
	}
	return &out
}

func keyNode(name string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}
}

func mapping(content ...*yaml.Node) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: content}
}

func placeOf(node *yaml.Node, key string) int {
	if node != nil && node.Kind == yaml.MappingNode {
		for at := 0; at+1 < len(node.Content); at += 2 {
			if node.Content[at].Value == key {
				return at
			}
		}
	}
	return -1
}

func valueOf(node *yaml.Node, key string) *yaml.Node {
	if at := placeOf(node, key); at >= 0 {
		return node.Content[at+1]
	}
	return nil
}

func drop(node *yaml.Node, key string) {
	at := placeOf(node, key)
	node.Content = slices.Delete(node.Content, at, at+2)
}
