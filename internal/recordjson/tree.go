package recordjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// A record is kept as a tree whose objects keep their keys in the order they were
// written, so that a field copied back sits in the object it was read from and a
// save changes nothing in the file but what the build changed.
type nodeKind int

const (
	scalarNode nodeKind = iota
	objectNode
	arrayNode
)

type member struct {
	key   string
	value *node
}

type node struct {
	kind     nodeKind
	raw      json.RawMessage // a scalar as written
	members  []member
	elements []*node
}

// parse reads exactly one JSON value, refusing anything after it.
func parse(encoded []byte) (*node, error) {
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	tree, err := parseValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("something follows the record")
	}
	return tree, nil
}

func parseValue(decoder *json.Decoder) (*node, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token := token.(type) {
	case json.Delim:
		switch token {
		case '{':
			object := &node{kind: objectNode}
			seen := map[string]bool{}
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				name, ok := key.(string)
				if !ok {
					return nil, fmt.Errorf("an object key is not a string")
				}
				if seen[name] {
					return nil, fmt.Errorf("the key %q is written twice in one object", name)
				}
				seen[name] = true
				value, err := parseValue(decoder)
				if err != nil {
					return nil, err
				}
				object.members = append(object.members, member{key: name, value: value})
			}
			_, err := decoder.Token()
			return object, err
		case '[':
			array := &node{kind: arrayNode, elements: []*node{}}
			for decoder.More() {
				value, err := parseValue(decoder)
				if err != nil {
					return nil, err
				}
				array.elements = append(array.elements, value)
			}
			_, err := decoder.Token()
			return array, err
		}
		return nil, fmt.Errorf("unexpected %v", token)
	case json.Number:
		return &node{kind: scalarNode, raw: json.RawMessage(token.String())}, nil
	case nil:
		return &node{kind: scalarNode, raw: json.RawMessage("null")}, nil
	default:
		raw, err := marshal(token)
		if err != nil {
			return nil, err
		}
		return &node{kind: scalarNode, raw: raw}, nil
	}
}

func marshal(value any) (json.RawMessage, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}

func (n *node) get(key string) *node {
	for _, each := range n.members {
		if each.key == key {
			return each.value
		}
	}
	return nil
}

// take removes a member from an object and answers it, or nil where there is
// none.
func (n *node) take(key string) *node {
	for at, each := range n.members {
		if each.key == key {
			n.members = append(n.members[:at:at], n.members[at+1:]...)
			return each.value
		}
	}
	return nil
}

// set writes a member at the front of an object, replacing any of that key.
func (n *node) set(key string, value *node) {
	n.take(key)
	n.members = append([]member{{key: key, value: value}}, n.members...)
}

// text is the node written without indentation.
func (n *node) text() []byte {
	var out bytes.Buffer
	n.write(&out, "")
	return out.Bytes()
}

// write writes the node indented by two spaces, as json.Encoder's SetIndent("",
// "  ") does; indent is the indentation of the line the node starts on.
func (n *node) write(out *bytes.Buffer, indent string) {
	switch n.kind {
	case scalarNode:
		out.Write(n.raw)
	case objectNode:
		if len(n.members) == 0 {
			out.WriteString("{}")
			return
		}
		out.WriteString("{\n")
		for at, each := range n.members {
			key, _ := marshal(each.key)
			out.WriteString(indent + "  ")
			out.Write(key)
			out.WriteString(": ")
			each.value.write(out, indent+"  ")
			if at < len(n.members)-1 {
				out.WriteByte(',')
			}
			out.WriteByte('\n')
		}
		out.WriteString(indent + "}")
	case arrayNode:
		if len(n.elements) == 0 {
			out.WriteString("[]")
			return
		}
		out.WriteString("[\n")
		for at, each := range n.elements {
			out.WriteString(indent + "  ")
			each.write(out, indent+"  ")
			if at < len(n.elements)-1 {
				out.WriteByte(',')
			}
			out.WriteByte('\n')
		}
		out.WriteString(indent + "]")
	}
}
