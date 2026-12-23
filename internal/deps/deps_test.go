package deps

import (
	"reflect"
	"testing"
)

// Expected values are deps.py's on the same lines.
func TestRefs(t *testing.T) {
	cases := map[string][]int{
		"Depends on #3, #4 and #5": {3, 4, 5},
		"- depends on: #12":        {12},
		"Depends on #3a":           nil,
		"depends on#3":             nil,
		"   * Depends   on #3":     nil,
		"DEPENDS ON #7 AND #8":     {7, 8},
		"Depends on #3and #4":      nil,
		"Depends on #1,#2":         {1, 2},
		"    Depends on #9":        nil, // indented code
		"Depends on\u00a0#10":      {10},
	}
	for line, want := range cases {
		if got := Refs(line); !reflect.DeepEqual(got, want) {
			t.Errorf("Refs(%q) = %v, want %v", line, got, want)
		}
	}
}

func TestNumbersSkipsCodeAndComments(t *testing.T) {
	text := "```\nDepends on #1\n```\n<!-- Depends on #2\n-->\nDepends on #3\n<!-- x --> Depends on #4\n~~~~\nDepends on #5\n~~~\nstill\n~~~~\nDepends on #6"
	if got := Numbers(text); !reflect.DeepEqual(got, []int{3, 6}) {
		t.Errorf("Numbers = %v, want [3 6]", got)
	}
}

func TestParseTrustsOnlyTrustedBodies(t *testing.T) {
	if got := Parse("Depends on #4", false, []string{"Depends on #2, #4"}); !reflect.DeepEqual(got, []int{2, 4}) {
		t.Errorf("untrusted body: %v", got)
	}
	if got := Parse("Depends on #9\r\nDepends on #1", true, nil); !reflect.DeepEqual(got, []int{1, 9}) {
		t.Errorf("trusted body: %v", got)
	}
}
