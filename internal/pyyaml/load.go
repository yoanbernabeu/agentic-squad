package pyyaml

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// The implicit resolvers of PyYAML's Resolver (YAML 1.1), tried in this order on a plain scalar.
var (
	reBool      = regexp.MustCompile(`^(?:yes|Yes|YES|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF)$`)
	reFloat     = regexp.MustCompile(`^(?:[-+]?(?:[0-9][0-9_]*)\.[0-9_]*(?:[eE][-+][0-9]+)?|\.[0-9][0-9_]*(?:[eE][-+][0-9]+)?|[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*|[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))$`)
	reInt       = regexp.MustCompile(`^(?:[-+]?0b[0-1_]+|[-+]?0[0-7_]+|[-+]?(?:0|[1-9][0-9_]*)|[-+]?0x[0-9a-fA-F_]+|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+)$`)
	reNull      = regexp.MustCompile(`^(?:~|null|Null|NULL|)$`)
	reTime      = regexp.MustCompile(`^(?:[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]|[0-9][0-9][0-9][0-9]-[0-9][0-9]?-[0-9][0-9]?(?:[Tt]|[ \t]+)[0-9][0-9]?:[0-9][0-9]:[0-9][0-9](?:\.[0-9]*)?(?:[ \t]*(?:Z|[-+][0-9][0-9]?(?::[0-9][0-9])?))?)$`)
	reTimeParts = regexp.MustCompile(`^([0-9][0-9][0-9][0-9])-([0-9][0-9]?)-([0-9][0-9]?)(?:(?:[Tt]|[ \t]+)([0-9][0-9]?):([0-9][0-9]):([0-9][0-9])(?:\.([0-9]*))?(?:[ \t]*(Z|([-+])([0-9][0-9]?)(?::([0-9][0-9]))?))?)?$`)
)

// Resolve is the tag PyYAML gives a plain scalar: str, bool, float, int, merge, null or timestamp.
func Resolve(value string) string {
	switch {
	case reBool.MatchString(value):
		return "bool"
	case reFloat.MatchString(value):
		return "float"
	case reInt.MatchString(value):
		return "int"
	case value == "<<":
		return "merge"
	case reNull.MatchString(value):
		return "null"
	case reTime.MatchString(value):
		return "timestamp"
	case value == "=":
		return "value"
	}
	return "str"
}

// Error is a document PyYAML would not load.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

// Load is yaml.safe_load(text).
func Load(text string) (v any, err error) {
	dec := yaml.NewDecoder(bytes.NewReader([]byte(text)))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, &Error{err.Error()}
	}
	var more yaml.Node
	if err := dec.Decode(&more); err == nil {
		return nil, &Error{"expected a single document in the stream, but found another document"}
	} else if !errors.Is(err, io.EOF) {
		return nil, &Error{err.Error()}
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, nil
	}
	c := &constructor{seen: map[*yaml.Node]any{}}
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*Error)
			if !ok {
				panic(r)
			}
			v, err = nil, e
		}
	}()
	return c.node(doc.Content[0]), nil
}

type constructor struct {
	seen map[*yaml.Node]any
}

func fail(n *yaml.Node, format string, a ...any) {
	panic(&Error{fmt.Sprintf(format, a...) + fmt.Sprintf(" (line %d, column %d)", n.Line, n.Column)})
}

func (c *constructor) node(n *yaml.Node) any {
	if v, ok := c.seen[n]; ok {
		return v
	}
	switch n.Kind {
	case yaml.AliasNode:
		return c.node(n.Alias)
	case yaml.ScalarNode:
		return c.scalar(n)
	case yaml.SequenceNode:
		if n.Style&yaml.TaggedStyle != 0 && n.Tag != "!!seq" {
			fail(n, "could not determine a constructor for the tag %q", n.Tag)
		}
		out := make([]any, 0, len(n.Content))
		for _, e := range n.Content {
			out = append(out, c.node(e))
		}
		c.seen[n] = out
		return out
	case yaml.MappingNode:
		if n.Style&yaml.TaggedStyle != 0 && n.Tag != "!!map" {
			fail(n, "could not determine a constructor for the tag %q", n.Tag)
		}
		m := NewMap()
		c.seen[n] = m
		for _, kv := range c.flatten(n) {
			k := c.node(kv[0])
			switch k.(type) {
			case []any, *Map:
				fail(kv[0], "found unhashable key")
			}
			m.Set(k, c.node(kv[1]))
		}
		return m
	}
	fail(n, "unexpected node")
	return nil
}

// flatten is PyYAML's flatten_mapping: the merged (<<) pairs first, then the mapping's own.
func (c *constructor) flatten(n *yaml.Node) [][2]*yaml.Node {
	var merge, own [][2]*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind == yaml.ScalarNode && k.Tag == "!!merge" {
			for v.Kind == yaml.AliasNode {
				v = v.Alias
			}
			switch v.Kind {
			case yaml.MappingNode:
				merge = append(merge, c.flatten(v)...)
			case yaml.SequenceNode:
				var sub [][2]*yaml.Node
				for _, s := range v.Content {
					for s.Kind == yaml.AliasNode {
						s = s.Alias
					}
					if s.Kind != yaml.MappingNode {
						fail(s, "while constructing a mapping: expected a mapping for merging")
					}
					sub = append(c.flatten(s), sub...)
				}
				merge = append(merge, sub...)
			default:
				fail(v, "while constructing a mapping: expected a mapping or list of mappings for merging")
			}
			continue
		}
		own = append(own, [2]*yaml.Node{k, v})
	}
	return append(merge, own...)
}

func (c *constructor) scalar(n *yaml.Node) any {
	tag := "str"
	switch {
	case n.Style&yaml.TaggedStyle != 0:
		tag = strings.TrimPrefix(n.Tag, "!!")
		if strings.HasPrefix(tag, "tag:yaml.org,2002:") {
			tag = strings.TrimPrefix(tag, "tag:yaml.org,2002:")
		}
	case n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) == 0:
		tag = Resolve(n.Value)
	}
	v := n.Value
	switch tag {
	case "str":
		return v
	case "null":
		return nil
	case "bool":
		switch strings.ToLower(v) {
		case "yes", "true", "on":
			return true
		case "no", "false", "off":
			return false
		}
	case "int":
		if x, ok := constructInt(v); ok {
			return x
		}
	case "float":
		if x, ok := constructFloat(v); ok {
			return x
		}
	case "timestamp":
		if x, ok := constructTime(v); ok {
			return x
		}
	case "merge":
		fail(n, "found a merge key outside a mapping")
	}
	fail(n, "could not construct a %s from %q", tag, v)
	return nil
}

func constructInt(v string) (any, bool) {
	v = strings.ReplaceAll(v, "_", "")
	sign := 1
	if strings.HasPrefix(v, "-") {
		sign, v = -1, v[1:]
	} else if strings.HasPrefix(v, "+") {
		v = v[1:]
	}
	n := new(big.Int)
	ok := true
	switch {
	case v == "0":
	case strings.HasPrefix(v, "0b"):
		_, ok = n.SetString(v[2:], 2)
	case strings.HasPrefix(v, "0x"):
		_, ok = n.SetString(v[2:], 16)
	case strings.HasPrefix(v, "0"):
		_, ok = n.SetString(v, 8)
	case strings.Contains(v, ":"):
		for _, d := range strings.Split(v, ":") {
			x, err := strconv.Atoi(d)
			if err != nil {
				return nil, false
			}
			n.Mul(n, big.NewInt(60))
			n.Add(n, big.NewInt(int64(x)))
		}
	default:
		_, ok = n.SetString(v, 10)
	}
	if !ok {
		return nil, false
	}
	if sign < 0 {
		n.Neg(n)
	}
	if n.IsInt64() {
		return n.Int64(), true
	}
	return BigInt{n}, true
}

func constructFloat(v string) (any, bool) {
	v = strings.ToLower(strings.ReplaceAll(v, "_", ""))
	sign := 1.0
	if strings.HasPrefix(v, "-") {
		sign, v = -1, v[1:]
	} else if strings.HasPrefix(v, "+") {
		v = v[1:]
	}
	switch {
	case v == ".inf":
		return sign * math.Inf(1), true
	case v == ".nan":
		return math.NaN(), true
	case strings.Contains(v, ":"):
		f := 0.0
		for _, d := range strings.Split(v, ":") {
			x, err := strconv.ParseFloat(d, 64)
			if err != nil {
				return nil, false
			}
			f = f*60 + x
		}
		return sign * f, true
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		var ne *strconv.NumError
		if errors.As(err, &ne) && errors.Is(ne.Err, strconv.ErrRange) {
			return sign * f, true
		}
		return nil, false
	}
	return sign * f, true
}

func constructTime(v string) (any, bool) {
	m := reTimeParts.FindStringSubmatch(v)
	if m == nil {
		return nil, false
	}
	atoi := func(s string) int { x, _ := strconv.Atoi(s); return x }
	y, mo, d := atoi(m[1]), atoi(m[2]), atoi(m[3])
	if mo < 1 || mo > 12 || d < 1 || d > 31 {
		return nil, false
	}
	if m[4] == "" {
		return Date{y, mo, d}, true
	}
	t := DateTime{Y: y, M: mo, D: d, H: atoi(m[4]), Mi: atoi(m[5]), S: atoi(m[6])}
	if frac := m[7]; frac != "" {
		frac = (frac + "000000")[:6]
		t.Us = atoi(frac)
	}
	if m[8] != "" {
		off := 0
		if m[8] != "Z" {
			off = atoi(m[10])*60 + atoi(m[11])
			if m[9] == "-" {
				off = -off
			}
		}
		t.Offset = &off
	}
	return t, true
}
