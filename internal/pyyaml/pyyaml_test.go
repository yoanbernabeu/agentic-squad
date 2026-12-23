package pyyaml

import (
	"strings"
	"testing"
)

// The values PyYAML's yaml.safe_load gives (YAML 1.1), as repr() writes them: recorded from
// PyYAML 6.
func TestLoadGivesPyYAMLsTypes(t *testing.T) {
	for _, c := range []struct{ in, repr string }{
		{"yes", "True"}, {"No", "False"}, {"on", "True"}, {"OFF", "False"}, {"true", "True"}, {"y", "'y'"},
		{"0x1F", "31"}, {"0o17", "'0o17'"}, {"017", "15"}, {"0b101", "5"}, {"1_000", "1000"},
		{"1:30", "90"}, {"-1:30", "-90"}, {"09", "'09'"}, {"1e3", "'1e3'"}, {"1.5e+3", "1500.0"},
		{"1.", "1.0"}, {".5", "0.5"}, {".inf", "inf"}, {"-.Inf", "-inf"}, {"~", "None"}, {"null", "None"},
		{"", "None"}, {"2020-01-02", "datetime.date(2020, 1, 2)"},
		{"2020-1-2 3:04:05", "datetime.datetime(2020, 1, 2, 3, 4, 5)"},
		{"2001-12-14t21:59:43.10-05:00", "datetime.datetime(2001, 12, 14, 21, 59, 43, 100000, tzinfo=datetime.timezone(datetime.timedelta(days=-1, seconds=68400)))"},
		{"'yes'", "'yes'"}, {"!!str 12", "'12'"}, {"!!int '12'", "12"},
		{"12345678901234567890", "12345678901234567890"}, {"3.50", "3.5"}, {"=a", "'=a'"},
		{"[a, {b: 1}]", "['a', {'b': 1}]"},
	} {
		v, err := Load("k: " + c.in)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if got := Repr(v.(*Map).Get("k")); got != c.repr {
			t.Errorf("safe_load(k: %s): %s, want %s", c.in, got, c.repr)
		}
	}
}

func TestLoadMergesKeysAndKeepsTheLastDuplicate(t *testing.T) {
	v, err := Load("base: &b {x: 1, y: 2}\nm:\n  y: 3\n  <<: *b\n  z: 4\n  z: 5\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := Repr(v.(*Map).Get("m")); got != "{'x': 1, 'y': 3, 'z': 5}" {
		t.Errorf("merged mapping: %s", got)
	}
}

func TestLoadRefusesWhatPyYAMLRefuses(t *testing.T) {
	for _, in := range []string{"a: [", "a: 1\n---\nb: 2\n", "? [a]\n: 1\n", "a: !custom x\n"} {
		if _, err := Load(in); err == nil {
			t.Errorf("%q loaded", in)
		}
	}
}

// yaml.safe_dump({"k": v}, sort_keys=False, allow_unicode=True, width=200), recorded from PyYAML 6.
func TestDumpWritesWhatPyYAMLWrites(t *testing.T) {
	m := func(v any) *Map { x := NewMap(); x.Set("k", v); return x }
	inner := NewMap()
	inner.Set("b", int64(1))
	inner.Set("c", []any{int64(3)})
	outer := NewMap()
	outer.Set("a", []any{inner})
	for _, c := range []struct {
		v    any
		want string
	}{
		{"plain", "k: plain\n"}, {"", "k: ''\n"}, {" lead", "k: ' lead'\n"}, {"trail ", "k: 'trail '\n"},
		{"yes", "k: 'yes'\n"}, {"007", "k: '007'\n"}, {"1.5", "k: '1.5'\n"}, {"null", "k: 'null'\n"},
		{"*/3 * * * *", "k: '*/3 * * * *'\n"}, {"a: b", "k: 'a: b'\n"}, {"a #b", "k: 'a #b'\n"},
		{"a#b", "k: a#b\n"}, {"-x", "k: -x\n"}, {"- x", "k: '- x'\n"}, {"it's", "k: it's\n"},
		{"tab\there", "k: \"tab\\there\"\n"}, {"é ü", "k: é ü\n"}, {"🐙", "k: 🐙\n"},
		{"line\nbreak", "k: 'line\n\n  break'\n"}, {"@x", "k: '@x'\n"}, {"%x", "k: '%x'\n"},
		{"x:", "k: 'x:'\n"}, {"x: ", "k: 'x: '\n"}, {"? x", "k: '? x'\n"}, {"---x", "k: '---x'\n"},
		{"\u2028", "k: '\u2028  '\n"}, {"a\u0085b", "k: 'a\u0085  b'\n"}, {"'q'", "k: '''q'''\n"},
		{`"q"`, "k: '\"q\"'\n"},
		{true, "k: true\n"}, {nil, "k: null\n"}, {int64(5), "k: 5\n"}, {1.0, "k: 1.0\n"},
		{1e20, "k: 1.0e+20\n"}, {1e-7, "k: 1.0e-07\n"}, {[]any{}, "k: []\n"}, {NewMap(), "k: {}\n"},
		{[]any{int64(1), []any{int64(2)}}, "k:\n- 1\n- - 2\n"},
		{outer, "k:\n  a:\n  - b: 1\n    c:\n    - 3\n"},
	} {
		got, err := Dump(m(c.v))
		if err != nil || got != c.want {
			t.Errorf("safe_dump(%s): %q, %v; want %q", Repr(c.v), got, err, c.want)
		}
	}
}

// Past 200 columns, PyYAML folds a plain or quoted scalar at a single space, and escapes the
// break of a double-quoted one.
func TestDumpFoldsLongLinesAsPyYAML(t *testing.T) {
	long := ""
	for i := 0; i < 30; i++ {
		long += "word" + string(rune('a'+i%26)) + " x "
	}
	got, _ := Dump(map1("k", long))
	want := "k: 'worda x wordb x wordc x wordd x worde x wordf x wordg x wordh x wordi x wordj x wordk x wordl x wordm x wordn x wordo x wordp x wordq x wordr x words x wordt x wordu x wordv x wordw x wordx x wordy\n  x wordz x worda x wordb x wordc x wordd x '\n" // single-quoted (trailing space)
	if got != want {
		t.Errorf("folded:\n%q\nwant\n%q", got, want)
	}
	for _, c := range []struct{ in, want string }{
		{strings.TrimSpace(long), "k: worda x wordb x wordc x wordd x worde x wordf x wordg x wordh x wordi x wordj x wordk x wordl x wordm x wordn x wordo x wordp x wordq x wordr x words x wordt x wordu x wordv x wordw x wordx x wordy x\n  wordz x worda x wordb x wordc x wordd x\n"},
		{long + "\t", "k: \"worda x wordb x wordc x wordd x worde x wordf x wordg x wordh x wordi x wordj x wordk x wordl x wordm x wordn x wordo x wordp x wordq x wordr x words x wordt x wordu x wordv x wordw x wordx x wordy\\\n  \\ x wordz x worda x wordb x wordc x wordd x \\t\"\n"},
	} {
		if got, _ := Dump(map1("k", c.in)); got != c.want {
			t.Errorf("folded:\n%q\nwant\n%q", got, c.want)
		}
	}
}

func map1(k string, v any) *Map { m := NewMap(); m.Set(k, v); return m }
