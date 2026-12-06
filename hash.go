package twig

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Hash is a Twig hash: its keys keep the order they were first set in, as
// in PHP's arrays. Hash literals and the filters that build hashes make one;
// Go maps given to a template stay maps.
type Hash struct {
	entries []hashEntry
	index   map[string]int // key to entries index, built past hashIndexMin entries
}

type hashEntry struct {
	key   string
	value interface{}
}

// A small hash is searched linearly; a larger one keeps an index
const hashIndexMin = 8

// NewHash returns an empty hash with room for size entries
func NewHash(size int) *Hash {
	return &Hash{entries: make([]hashEntry, 0, size)}
}

// Len returns the number of entries
func (h *Hash) Len() int {
	if h == nil {
		return 0
	}
	return len(h.entries)
}

// find returns the index of key in entries, or -1
func (h *Hash) find(key string) int {
	if h == nil {
		return -1
	}
	if h.index != nil {
		if i, ok := h.index[key]; ok {
			return i
		}
		return -1
	}
	for i := range h.entries {
		if h.entries[i].key == key {
			return i
		}
	}
	return -1
}

// Get returns the value of key and whether the hash has it
func (h *Hash) Get(key string) (interface{}, bool) {
	if i := h.find(key); i >= 0 {
		return h.entries[i].value, true
	}
	return nil, false
}

// Set sets the value of key: a new key goes at the end, an existing one keeps
// its place
func (h *Hash) Set(key string, value interface{}) {
	if i := h.find(key); i >= 0 {
		h.entries[i].value = value
		return
	}
	h.entries = append(h.entries, hashEntry{key, value})
	if h.index != nil {
		h.index[key] = len(h.entries) - 1
	} else if len(h.entries) > hashIndexMin {
		h.index = make(map[string]int, len(h.entries))
		for i, e := range h.entries {
			h.index[e.key] = i
		}
	}
}

// Keys returns the keys in order
func (h *Hash) Keys() []string {
	keys := make([]string, h.Len())
	for i := range keys {
		keys[i] = h.entries[i].key
	}
	return keys
}

// Each calls fn with every entry in order, until it returns false
func (h *Hash) Each(fn func(key string, value interface{}) bool) {
	if h == nil {
		return
	}
	for _, e := range h.entries {
		if !fn(e.key, e.value) {
			return
		}
	}
}

// Map returns the entries as a new Go map, for Go code that takes one
func (h *Hash) Map() map[string]interface{} {
	m := make(map[string]interface{}, h.Len())
	h.Each(func(k string, v interface{}) bool {
		m[k] = v
		return true
	})
	return m
}

// GoString prints the hash for %#v, as dump does, with its keys in order
func (h *Hash) GoString() string {
	var buf bytes.Buffer
	buf.WriteString("twig.Hash{")
	h.Each(func(k string, v interface{}) bool {
		if buf.Len() > len("twig.Hash{") {
			buf.WriteString(", ")
		}
		fmt.Fprintf(&buf, "%q:%#v", k, v)
		return true
	})
	buf.WriteByte('}')
	return buf.String()
}

// MarshalJSON encodes the hash as a JSON object with its keys in order. It
// does not escape HTML: the encoder that calls it does, if set to.
func (h *Hash) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	buf.WriteByte('{')
	var err error
	h.Each(func(k string, v interface{}) bool {
		if buf.Len() > 1 {
			buf.WriteByte(',')
		}
		// Encode ends each value with a newline
		if err = enc.Encode(k); err != nil {
			return false
		}
		buf.Truncate(buf.Len() - 1)
		buf.WriteByte(':')
		if err = enc.Encode(v); err != nil {
			return false
		}
		buf.Truncate(buf.Len() - 1)
		return true
	})
	if err != nil {
		return nil, err
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// isMapping reports whether v is a Twig hash or a Go map of strings
func isMapping(v interface{}) bool {
	switch v.(type) {
	case *Hash, map[string]interface{}:
		return true
	}
	return false
}

// goValue gives Go code a template value as it knew them before hashes kept
// their order: a hash, also inside a sequence or another hash, is a map
func goValue(v interface{}) interface{} {
	g, _ := goConvert(v)
	return g
}

// goConvert is goValue, and whether it changed v
func goConvert(v interface{}) (interface{}, bool) {
	switch v := v.(type) {
	case *Hash:
		// Integer keys only, as a sorted or filtered list has: its values in
		// order, as Go code got the list before
		list := make([]interface{}, 0, v.Len())
		v.Each(func(k string, item interface{}) bool {
			if _, isInt := seqIndex(k); !isInt {
				list = nil
				return false
			}
			list = append(list, goValue(item))
			return true
		})
		if list != nil && v.Len() > 0 {
			return list, true
		}
		m := make(map[string]interface{}, v.Len())
		v.Each(func(k string, item interface{}) bool {
			m[k] = goValue(item)
			return true
		})
		return m, true
	case []interface{}:
		if out, changed := goArgsChanged(v); changed {
			return out, true
		}
	}
	return v, false
}

// goArgs is goValue on every argument, copying args only when one changes
func goArgs(args []interface{}) []interface{} {
	out, _ := goArgsChanged(args)
	return out
}

func goArgsChanged(args []interface{}) ([]interface{}, bool) {
	var out []interface{}
	for i, arg := range args {
		g, changed := goConvert(arg)
		if out == nil && changed {
			out = append(make([]interface{}, 0, len(args)), args[:i]...)
		}
		if out != nil {
			out = append(out, g)
		}
	}
	if out != nil {
		return out, true
	}
	return args, false
}
