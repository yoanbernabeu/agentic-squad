// Package pyyaml reads and writes YAML as the kit's Python code did with PyYAML: yaml.safe_load
// (YAML 1.1 types: yes/no/on/off are booleans, 0o17 is octal, 1:30 is sexagesimal, ...) and
// yaml.safe_dump(data, sort_keys=False, allow_unicode=True, width=200), byte for byte.
//
// The parsing itself is go.yaml.in/yaml/v3's (a port of libyaml, as PyYAML's own parser is);
// this package only gives its nodes PyYAML's types, and writes them back with PyYAML's emitter
// rules. Values are Python-like: nil (None), bool, int64, BigInt, float64, string, Date,
// DateTime, []any (list) and *Map (dict, in insertion order).
package pyyaml

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

// BigInt is an integer too large for int64.
type BigInt struct{ *big.Int }

// Date is a datetime.date.
type Date struct{ Y, M, D int }

// DateTime is a datetime.datetime; Text is its isoformat().
type DateTime struct {
	Y, M, D, H, Mi, S, Us int
	Offset                *int // minutes east of UTC, nil for a naive datetime
}

// Map is a Python dict: its keys in insertion order.
type Map struct {
	Keys []any
	vals map[string]any
}

// NewMap is an empty dict.
func NewMap() *Map { return &Map{vals: map[string]any{}} }

// keyID is the identity of a dict key, as Python's hash and == see it (1 == 1.0 == True).
func keyID(k any) string {
	switch x := k.(type) {
	case nil:
		return "N"
	case bool:
		if x {
			return "n:1"
		}
		return "n:0"
	case int64:
		return "n:" + strconv.FormatInt(x, 10)
	case BigInt:
		return "n:" + x.String()
	case float64:
		if x == float64(int64(x)) {
			return "n:" + strconv.FormatInt(int64(x), 10)
		}
		return "f:" + pyjson.FloatRepr(x)
	case string:
		return "s:" + x
	}
	return "o:" + Repr(k)
}

// Set is d[k] = v: a new key goes last, a known one keeps its place.
func (m *Map) Set(k, v any) {
	id := keyID(k)
	if _, ok := m.vals[id]; !ok {
		m.Keys = append(m.Keys, k)
	}
	m.vals[id] = v
}

// Get is d.get(k).
func (m *Map) Get(k any) any { return m.vals[keyID(k)] }

// Lookup is d.get(k) and whether k is in d.
func (m *Map) Lookup(k any) (any, bool) {
	v, ok := m.vals[keyID(k)]
	return v, ok
}

// Has is `k in d`.
func (m *Map) Has(k any) bool { _, ok := m.vals[keyID(k)]; return ok }

// Len is len(d).
func (m *Map) Len() int { return len(m.Keys) }

// SortedKeys is sorted(d, key=str).
func (m *Map) SortedKeys() []any {
	keys := append([]any(nil), m.Keys...)
	sort.SliceStable(keys, func(i, j int) bool { return Str(keys[i]) < Str(keys[j]) })
	return keys
}

// Truthy is bool(v).
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case BigInt:
		return x.Sign() != 0
	case float64:
		return x != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case *Map:
		return x.Len() > 0
	}
	return true
}

// Or is `a or b`.
func Or(a, b any) any {
	if Truthy(a) {
		return a
	}
	return b
}

// IsInt is isinstance(v, int) and not isinstance(v, bool).
func IsInt(v any) bool {
	switch v.(type) {
	case int64, BigInt:
		return true
	}
	return false
}

// Equal is a == b.
func Equal(a, b any) bool {
	num := func(v any) (*big.Float, bool) {
		switch x := v.(type) {
		case bool:
			if x {
				return big.NewFloat(1), true
			}
			return big.NewFloat(0), true
		case int64:
			return new(big.Float).SetInt64(x), true
		case BigInt:
			return new(big.Float).SetInt(x.Int), true
		case float64:
			if x != x || x > 1e308 || x < -1e308 {
				return nil, false
			}
			return big.NewFloat(x), true
		}
		return nil, false
	}
	if x, ok := num(a); ok {
		if y, ok := num(b); ok {
			return x.Cmp(y) == 0
		}
		return false
	}
	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)
		return ok && x == y
	case Date:
		y, ok := b.(Date)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !Equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case *Map:
		y, ok := b.(*Map)
		if !ok || x.Len() != y.Len() {
			return false
		}
		for _, k := range x.Keys {
			w, ok := y.Lookup(k)
			if !ok || !Equal(x.Get(k), w) {
				return false
			}
		}
		return true
	}
	return Repr(a) == Repr(b)
}

// Str is Python's str(v).
func Str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case BigInt:
		return x.String()
	case Date:
		return fmt.Sprintf("%04d-%02d-%02d", x.Y, x.M, x.D)
	case DateTime:
		return x.iso(" ")
	}
	return Repr(v)
}

func (d DateTime) iso(sep string) string {
	s := fmt.Sprintf("%04d-%02d-%02d%s%02d:%02d:%02d", d.Y, d.M, d.D, sep, d.H, d.Mi, d.S)
	if d.Us != 0 {
		s += fmt.Sprintf(".%06d", d.Us)
	}
	if d.Offset != nil {
		o := *d.Offset
		sign := "+"
		if o < 0 {
			sign, o = "-", -o
		}
		s += fmt.Sprintf("%s%02d:%02d", sign, o/60, o%60)
	}
	return s
}

// Repr is Python's repr(v).
func Repr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case int64:
		return strconv.FormatInt(x, 10)
	case BigInt:
		return x.String()
	case float64:
		return pyjson.FloatRepr(x)
	case string:
		return pyjson.Repr(x)
	case Date:
		return fmt.Sprintf("datetime.date(%d, %d, %d)", x.Y, x.M, x.D)
	case DateTime:
		parts := []string{strconv.Itoa(x.Y), strconv.Itoa(x.M), strconv.Itoa(x.D), strconv.Itoa(x.H), strconv.Itoa(x.Mi)}
		if x.S != 0 || x.Us != 0 {
			parts = append(parts, strconv.Itoa(x.S))
		}
		if x.Us != 0 {
			parts = append(parts, strconv.Itoa(x.Us))
		}
		s := "datetime.datetime(" + strings.Join(parts, ", ")
		if x.Offset != nil {
			if *x.Offset == 0 {
				s += ", tzinfo=datetime.timezone.utc"
			} else {
				secs := *x.Offset * 60
				if secs < 0 {
					s += fmt.Sprintf(", tzinfo=datetime.timezone(datetime.timedelta(days=-1, seconds=%d)))", 86400+secs)
				} else {
					s += fmt.Sprintf(", tzinfo=datetime.timezone(datetime.timedelta(seconds=%d)))", secs)
				}
				return s
			}
		}
		return s + ")"
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = Repr(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Map:
		parts := make([]string, len(x.Keys))
		for i, k := range x.Keys {
			parts[i] = Repr(k) + ": " + Repr(x.Get(k))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}
