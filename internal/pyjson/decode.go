// Package pyjson reads and writes JSON the way Python's json module does, so that the Go port of
// the forge helper prints and accepts exactly what squad/forge.py did: ints apart from floats,
// object keys in their order, Python's error messages, and Python's str() and repr() of values.
package pyjson

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Object is a JSON object with its keys in order. A key given twice keeps its first place and
// its last value, as a Python dict does.
type Object struct {
	Keys []string
	Vals map[string]any
}

// NewObject returns an empty object.
func NewObject() *Object { return &Object{Vals: map[string]any{}} }

// Set adds or replaces a key (a new key goes last).
func (o *Object) Set(k string, v any) *Object {
	if _, ok := o.Vals[k]; !ok {
		o.Keys = append(o.Keys, k)
	}
	o.Vals[k] = v
	return o
}

// Get returns the value of a key (nil when absent, as dict.get).
func (o *Object) Get(k string) any { return o.Vals[k] }

// Has says whether the key is present (Python's `k in d`).
func (o *Object) Has(k string) bool { _, ok := o.Vals[k]; return ok }

// BigInt is an integer too large for int64, kept as its decimal text.
type BigInt string

// Error is a JSON error with Python's message (json.JSONDecodeError, or the ValueError of a hook).
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

// Options are the hooks of json.loads the helpers use.
type Options struct {
	NoDupKeys      bool // object_pairs_hook that refuses a key given twice: "duplicate key 'k'"
	RejectConstant bool // parse_constant that refuses NaN and Infinity: "NaN is not JSON"
}

type decoder struct {
	s   string
	opt Options
}

// pos turns a byte offset into Python's message suffix (counted in characters).
func (d *decoder) fail(msg string, at int) error {
	if at > len(d.s) {
		at = len(d.s)
	}
	head := d.s[:at]
	char := utf8.RuneCountInString(head)
	line := strings.Count(head, "\n") + 1
	col := char + 1
	if i := strings.LastIndexByte(head, '\n'); i >= 0 {
		col = utf8.RuneCountInString(head[i+1:]) + 1
	}
	return &Error{fmt.Sprintf("%s: line %d column %d (char %d)", msg, line, col, char)}
}

func isWS(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func (d *decoder) ws(i int) int {
	for i < len(d.s) && isWS(d.s[i]) {
		i++
	}
	return i
}

// Loads is json.loads on a str: one value, whitespace around it.
func Loads(s string) (any, error) { return LoadsOpt(s, Options{}) }

// LoadsOpt is Loads with hooks.
func LoadsOpt(s string, opt Options) (any, error) {
	d := &decoder{s: s, opt: opt}
	if strings.HasPrefix(s, "\ufeff") {
		return nil, d.fail("Unexpected UTF-8 BOM (decode using utf-8-sig)", 0)
	}
	v, end, err := d.value(d.ws(0))
	if err != nil {
		return nil, err
	}
	end = d.ws(end)
	if end != len(s) {
		return nil, d.fail("Extra data", end)
	}
	return v, nil
}

// LoadsBytes is json.loads(raw.decode("utf-8")): ok is false when raw is not UTF-8.
func LoadsBytes(raw []byte) (v any, err error, utf8ok bool) {
	if !utf8.Valid(raw) {
		return nil, nil, false
	}
	v, err = Loads(string(raw))
	return v, err, true
}

// RawDecode is JSONDecoder().raw_decode(s, pos): one value starting exactly at pos (a byte
// offset), and the offset just after it.
func RawDecode(s string, pos int) (any, int, error) {
	d := &decoder{s: s}
	return d.value(pos)
}

func (d *decoder) value(i int) (any, int, error) {
	s := d.s
	if i >= len(s) {
		return nil, i, d.fail("Expecting value", i)
	}
	switch c := s[i]; {
	case c == '"':
		return d.str(i + 1)
	case c == '{':
		return d.object(i + 1)
	case c == '[':
		return d.array(i + 1)
	case c == 'n' && strings.HasPrefix(s[i:], "null"):
		return nil, i + 4, nil
	case c == 't' && strings.HasPrefix(s[i:], "true"):
		return true, i + 4, nil
	case c == 'f' && strings.HasPrefix(s[i:], "false"):
		return false, i + 5, nil
	case c == 'N' && strings.HasPrefix(s[i:], "NaN"):
		return d.constant("NaN", math.NaN(), i+3)
	case c == 'I' && strings.HasPrefix(s[i:], "Infinity"):
		return d.constant("Infinity", math.Inf(1), i+8)
	case c == '-' && strings.HasPrefix(s[i:], "-Infinity"):
		return d.constant("-Infinity", math.Inf(-1), i+9)
	case c == '-' || (c >= '0' && c <= '9'):
		return d.number(i)
	}
	return nil, i, d.fail("Expecting value", i)
}

func (d *decoder) constant(name string, v float64, end int) (any, int, error) {
	if d.opt.RejectConstant {
		return nil, end, &Error{name + " is not JSON"}
	}
	return v, end, nil
}

func digit(c byte) bool { return c >= '0' && c <= '9' }

func (d *decoder) number(start int) (any, int, error) {
	s, i := d.s, start
	if s[i] == '-' {
		i++
	}
	if i >= len(s) || !digit(s[i]) {
		return nil, start, d.fail("Expecting value", start)
	}
	if s[i] == '0' {
		i++
	} else {
		for i < len(s) && digit(s[i]) {
			i++
		}
	}
	isFloat := false
	if i+1 < len(s) && s[i] == '.' && digit(s[i+1]) {
		i += 2
		for i < len(s) && digit(s[i]) {
			i++
		}
		isFloat = true
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		if j < len(s) && digit(s[j]) {
			for j < len(s) && digit(s[j]) {
				j++
			}
			i = j
			isFloat = true
		}
	}
	text := s[start:i]
	if !isFloat {
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return n, i, nil
		}
		b, _ := new(big.Int).SetString(text, 10)
		return BigInt(b.String()), i, nil
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil { // out of range: Python gives inf
		if f == 0 {
			return 0.0, i, nil
		}
	}
	return f, i, nil
}

func hexval(s string) (rune, bool) {
	if len(s) != 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, false
	}
	for _, c := range s { // ParseUint accepts no sign or prefix here, but be strict
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return 0, false
		}
	}
	return rune(v), true
}

// str reads a string whose opening quote is at begin-1.
func (d *decoder) str(begin int) (any, int, error) {
	s := d.s
	var b strings.Builder
	i := begin
	for {
		j := i
		for j < len(s) && s[j] != '"' && s[j] != '\\' && s[j] >= 0x20 {
			j++
		}
		b.WriteString(s[i:j])
		if j >= len(s) {
			return nil, j, d.fail("Unterminated string starting at", begin-1)
		}
		c := s[j]
		if c == '"' {
			return b.String(), j + 1, nil
		}
		if c < 0x20 {
			return nil, j, d.fail("Invalid control character at", j)
		}
		// a backslash
		if j+1 >= len(s) {
			return nil, j, d.fail("Unterminated string starting at", begin-1)
		}
		e := s[j+1]
		switch e {
		case '"', '\\', '/':
			b.WriteByte(e)
			i = j + 2
		case 'b':
			b.WriteByte('\b')
			i = j + 2
		case 'f':
			b.WriteByte('\f')
			i = j + 2
		case 'n':
			b.WriteByte('\n')
			i = j + 2
		case 'r':
			b.WriteByte('\r')
			i = j + 2
		case 't':
			b.WriteByte('\t')
			i = j + 2
		case 'u':
			if j+6 > len(s) {
				return nil, j, d.fail("Invalid \\uXXXX escape", j+1)
			}
			r, ok := hexval(s[j+2 : j+6])
			if !ok {
				return nil, j, d.fail("Invalid \\uXXXX escape", j+1)
			}
			i = j + 6
			if r >= 0xd800 && r <= 0xdbff && i+6 <= len(s) && s[i] == '\\' && s[i+1] == 'u' {
				if r2, ok := hexval(s[i+2 : i+6]); ok && r2 >= 0xdc00 && r2 <= 0xdfff {
					r = 0x10000 + (r-0xd800)<<10 + (r2 - 0xdc00)
					i += 6
				}
			}
			if r >= 0xd800 && r <= 0xdfff {
				r = utf8.RuneError // a lone surrogate: Python keeps it, Go cannot
			}
			b.WriteRune(r)
		default:
			return nil, j, d.fail("Invalid \\escape", j)
		}
	}
}

func (d *decoder) object(i int) (any, int, error) {
	s := d.s
	o := NewObject()
	var dup string
	i = d.ws(i)
	if i < len(s) && s[i] == '}' {
		return o, i + 1, nil
	}
	if i >= len(s) || s[i] != '"' {
		return nil, i, d.fail("Expecting property name enclosed in double quotes", i)
	}
	for {
		k, end, err := d.str(i + 1)
		if err != nil {
			return nil, end, err
		}
		key := k.(string)
		i = d.ws(end)
		if i >= len(s) || s[i] != ':' {
			return nil, i, d.fail("Expecting ':' delimiter", i)
		}
		i = d.ws(i + 1)
		v, end2, err := d.value(i)
		if err != nil {
			return nil, end2, err
		}
		if o.Has(key) && dup == "" {
			dup = key
			if dup == "" {
				dup = "\x00empty"
			}
		}
		o.Set(key, v)
		i = d.ws(end2)
		if i < len(s) && s[i] == '}' {
			i++
			break
		}
		if i >= len(s) || s[i] != ',' {
			return nil, i, d.fail("Expecting ',' delimiter", i)
		}
		i = d.ws(i + 1)
		if i >= len(s) || s[i] != '"' {
			return nil, i, d.fail("Expecting property name enclosed in double quotes", i)
		}
	}
	if d.opt.NoDupKeys && dup != "" {
		if dup == "\x00empty" {
			dup = ""
		}
		return nil, i, &Error{"duplicate key " + Repr(dup)}
	}
	return o, i, nil
}

func (d *decoder) array(i int) (any, int, error) {
	s := d.s
	out := []any{}
	i = d.ws(i)
	if i < len(s) && s[i] == ']' {
		return out, i + 1, nil
	}
	for {
		v, end, err := d.value(i)
		if err != nil {
			return nil, end, err
		}
		out = append(out, v)
		i = d.ws(end)
		if i < len(s) && s[i] == ']' {
			return out, i + 1, nil
		}
		if i >= len(s) || s[i] != ',' {
			return nil, i, d.fail("Expecting ',' delimiter", i)
		}
		i = d.ws(i + 1)
	}
}

// Pages reads one or more JSON arrays of objects written one after the other (the output of
// `gh api --paginate`), as comments.py's parse_pages does. The error texts are comments.py's.
func Pages(text string) ([]*Object, error) {
	var items []*Object
	pos, pages := 0, 0
	for {
		for pos < len(text) && isWS(text[pos]) {
			pos++
		}
		if pos >= len(text) {
			break
		}
		v, end, err := RawDecode(text, pos)
		if err != nil {
			return nil, &Error{"invalid JSON"}
		}
		arr, ok := v.([]any)
		if !ok {
			return nil, &Error{"wrong shape: expected a JSON array"}
		}
		for _, x := range arr {
			o, ok := x.(*Object)
			if !ok {
				return nil, &Error{"wrong shape: an array element is not a JSON object"}
			}
			items = append(items, o)
		}
		pos = end
		pages++
	}
	if pages == 0 {
		return nil, &Error{"invalid JSON: empty output"}
	}
	return items, nil
}

// IsInt is Python's isinstance(v, int) and not isinstance(v, bool).
func IsInt(v any) bool {
	switch v.(type) {
	case int64, BigInt:
		return true
	}
	return false
}

// Int returns an int64 value (false for anything else, a BigInt included).
func Int(v any) (int64, bool) {
	n, ok := v.(int64)
	return n, ok
}

// Str returns v when it is a string.
func Str(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

// Obj returns v when it is an object.
func Obj(v any) (*Object, bool) {
	o, ok := v.(*Object)
	return o, ok
}

// Truthy is Python's bool(v).
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int64:
		return x != 0
	case BigInt:
		return x != "0"
	case float64:
		return x != 0
	case []any:
		return len(x) > 0
	case *Object:
		return len(x.Keys) > 0
	}
	return true
}

// Equal is Python's == between two JSON values (1 == 1.0, True == 1 included).
func Equal(a, b any) bool {
	na, aNum := num(a)
	nb, bNum := num(b)
	if aNum && bNum {
		return na.Cmp(nb) == 0
	}
	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)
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
	case *Object:
		y, ok := b.(*Object)
		if !ok || len(x.Keys) != len(y.Keys) {
			return false
		}
		for _, k := range x.Keys {
			if !y.Has(k) || !Equal(x.Vals[k], y.Vals[k]) {
				return false
			}
		}
		return true
	}
	return false
}

func num(v any) (*big.Float, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return big.NewFloat(1), true
		}
		return big.NewFloat(0), true
	case int64:
		return new(big.Float).SetInt64(x), true
	case BigInt:
		f, _, err := big.ParseFloat(string(x), 10, 256, big.ToNearestEven)
		return f, err == nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, false
		}
		return big.NewFloat(x), true
	}
	return nil, false
}
