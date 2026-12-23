package pyjson

import "testing"

// The expected texts are what Python 3.12's json module prints for the same input.
func TestLoadsLikePython(t *testing.T) {
	cases := []struct{ in, want string }{
		{``, "ERR Expecting value: line 1 column 1 (char 0)"},
		{`{"a":1,}`, "ERR Expecting property name enclosed in double quotes: line 1 column 8 (char 7)"},
		{`[1,]`, "ERR Expecting value: line 1 column 4 (char 3)"},
		{`{"a" 1}`, "ERR Expecting ':' delimiter: line 1 column 6 (char 5)"},
		{`{"a":1 "b"}`, "ERR Expecting ',' delimiter: line 1 column 8 (char 7)"},
		{`"abc`, "ERR Unterminated string starting at: line 1 column 1 (char 0)"},
		{"\"a\nb\"", "ERR Invalid control character at: line 1 column 3 (char 2)"},
		{`"\x"`, `ERR Invalid \escape: line 1 column 2 (char 1)`},
		{`"\u12"`, `ERR Invalid \uXXXX escape: line 1 column 3 (char 2)`},
		{`1 2`, "ERR Extra data: line 1 column 3 (char 2)"},
		{"\n\n  {\"a\":\n tru}", "ERR Expecting value: line 4 column 2 (char 11)"},
		{`{"x": [1, 2.5, -0, 1e400, "é\ud83d\ude00"]}`, `OK {"x": [1, 2.5, 0, Infinity, "é😀"]}`},
		{`-`, "ERR Expecting value: line 1 column 1 (char 0)"},
		{`01`, "ERR Extra data: line 1 column 2 (char 1)"},
		{`[1.]`, "ERR Expecting ',' delimiter: line 1 column 3 (char 2)"},
		{`1e`, "ERR Extra data: line 1 column 2 (char 1)"},
		{`nul`, "ERR Expecting value: line 1 column 1 (char 0)"},
		{"\ufeff1", "ERR Unexpected UTF-8 BOM (decode using utf-8-sig): line 1 column 1 (char 0)"},
		{`{"b": 1, "a": 2, "b": 3}`, `OK {"b": 3, "a": 2}`},
	}
	for _, c := range cases {
		v, err := Loads(c.in)
		got := ""
		if err != nil {
			got = "ERR " + err.Error()
		} else {
			got = "OK " + Dump(v)
		}
		if got != c.want {
			t.Errorf("Loads(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestHooks(t *testing.T) {
	_, err := LoadsOpt(`{"a": {"k": 1, "k": 2}}`, Options{NoDupKeys: true})
	if err == nil || err.Error() != "duplicate key 'k'" {
		t.Errorf("dup: %v", err)
	}
	_, err = LoadsOpt(`[NaN]`, Options{RejectConstant: true})
	if err == nil || err.Error() != "NaN is not JSON" {
		t.Errorf("constant: %v", err)
	}
}

func TestReprLikePython(t *testing.T) {
	floats := map[float64]string{1.0: "1.0", 0.0001: "0.0001", 1e-05: "1e-05", 1e16: "1e+16",
		1234567890123456.0: "1234567890123456.0", 0.1: "0.1", -2.5e-7: "-2.5e-07", 1e22: "1e+22", 123.456: "123.456"}
	for f, want := range floats {
		if got := FloatRepr(f); got != want {
			t.Errorf("FloatRepr(%v) = %s, want %s", f, got, want)
		}
	}
	strs := map[string]string{"a'b": `"a'b"`, `a"b'c`: `'a"b\'c'`, "\x7f\u0085\u200b é😀": `'\x7f\x85\u200b é😀'`}
	for s, want := range strs {
		if got := Repr(s); got != want {
			t.Errorf("Repr(%q) = %s, want %s", s, got, want)
		}
	}
	if got := DumpASCII("é\U0001F600\x7f"); got != `"\u00e9\ud83d\ude00\u007f"` {
		t.Errorf("DumpASCII = %s", got)
	}
	if got := Dumps(NewObject().Set("b", int64(1)).Set("a", []any{"x"}), DumpOptions{SortKeys: true, Compact: true}); got != `{"a":["x"],"b":1}` {
		t.Errorf("canon = %s", got)
	}
}

func TestPages(t *testing.T) {
	items, err := Pages("[{\"a\":1}]\n[]\n[{\"b\":2}]")
	if err != nil || len(items) != 2 {
		t.Fatalf("pages: %v %v", items, err)
	}
	for in, want := range map[string]string{"": "invalid JSON: empty output", "{}": "wrong shape: expected a JSON array",
		"[1]": "wrong shape: an array element is not a JSON object", "[": "invalid JSON"} {
		if _, err := Pages(in); err == nil || err.Error() != want {
			t.Errorf("Pages(%q) = %v, want %s", in, err, want)
		}
	}
}
