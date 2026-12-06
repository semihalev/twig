package twig

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestHash(t *testing.T) {
	for _, n := range []int{3, hashIndexMin + 5} { // without and with the index
		h := NewHash(0)
		for i := n; i > 0; i-- {
			h.Set("k"+strconv.Itoa(i), i)
		}
		h.Set("k2", "two") // keeps its place
		if h.Len() != n {
			t.Fatalf("n=%d: Len %d", n, h.Len())
		}
		keys := h.Keys()
		if keys[0] != "k"+strconv.Itoa(n) || keys[n-1] != "k1" || keys[n-2] != "k2" {
			t.Errorf("n=%d: keys %v", n, keys)
		}
		if v, ok := h.Get("k2"); !ok || v != "two" {
			t.Errorf("n=%d: Get k2 = %v, %v", n, v, ok)
		}
		if v, ok := h.Get("k1"); !ok || v != 1 {
			t.Errorf("n=%d: Get k1 = %v, %v", n, v, ok)
		}
		if _, ok := h.Get("nope"); ok {
			t.Errorf("n=%d: Get nope found", n)
		}
		var seen []string
		h.Each(func(k string, v interface{}) bool {
			seen = append(seen, k)
			return len(seen) < 2
		})
		if len(seen) != 2 || seen[0] != keys[0] || seen[1] != keys[1] {
			t.Errorf("n=%d: Each stopped at %v", n, seen)
		}
		m := h.Map()
		m["k1"] = "changed"
		if len(m) != n {
			t.Errorf("n=%d: Map has %d entries", n, len(m))
		}
		if v, _ := h.Get("k1"); v != 1 {
			t.Errorf("n=%d: Map is not a copy", n)
		}
	}

	h := NewHash(2)
	h.Set("b", 2)
	h.Set("a", []interface{}{1, "x"})
	h.Set("c", NewHash(0))
	b, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"b":2,"a":[1,"x"],"c":{}}`; got != want {
		t.Errorf("json: got %s, want %s", got, want)
	}

	// HTML is escaped only when the calling encoder asks for it
	h = NewHash(1)
	h.Set("a", "<b>&")
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(h); err != nil || buf.String() != "{\"a\":\"<b>&\"}\n" {
		t.Errorf("unescaped: %q, %v", buf.String(), err)
	}
	if b, err := json.Marshal(h); err != nil || strings.Contains(string(b), "<") {
		t.Errorf("escaped: %s, %v", b, err)
	}

	var nilHash *Hash
	if nilHash.Len() != 0 || len(nilHash.Keys()) != 0 || len(nilHash.Map()) != 0 {
		t.Error("a nil hash is not empty")
	}
	if _, ok := nilHash.Get("a"); ok {
		t.Error("a nil hash has a key")
	}
	if b, err := json.Marshal(map[string]interface{}{"f": NewHash(0)}); err != nil || string(b) != `{"f":{}}` {
		t.Errorf("nested empty hash: %s, %v", b, err)
	}

	// contains looks for a value, as the in operator
	h = NewHash(0)
	h.Set("b", 2)
	if ok, _ := contains(h, 2); !ok {
		t.Error("contains(h, 2) = false")
	}
	if ok, _ := contains(h, "b"); ok {
		t.Error("contains(h, \"b\") = true")
	}
	if ok, _ := contains((*Hash)(nil), 2); ok {
		t.Error("contains(nil hash, 2) = true")
	}
}
