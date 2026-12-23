package render

import (
	"fmt"
	"strings"

	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// paths.tests is a folder (a string, a prefix of the paths, as always) or a list of patterns, each
// matched on the whole path by factory-guard: `*` and `?` match within one folder, a `**` folder
// any number of folders, and a pattern ending in `/` everything under that folder. The guard
// refuses the same patterns as checkTests: keep the two in step. render.py's GLOB_RULE,
// pattern_problem, check_tests, example_of and tests_values.
const globRule = "`*` and `?` match within one folder, a `**` folder any number of folders, " +
	"and a pattern ending in `/` everything under that folder"

// patternProblem says why factory-guard cannot use g as a pattern of paths.tests, or "".
func patternProblem(g any) string {
	s, ok := g.(string)
	switch {
	case !ok:
		return "it is not text"
	case s == "":
		return "it is empty"
	case strings.HasPrefix(s, "/"):
		return "it starts with /"
	case strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) >= 0:
		return "it holds a control character"
	case strings.ContainsAny(s, "[]{}\\"):
		return "it holds [ ] { } or \\ (only * ? and ** are special)"
	case strings.Trim(s, "*?/") == "":
		return "it matches every path: it needs a character other than * ? and /"
	}
	segs := strings.Split(strings.TrimSuffix(s, "/"), "/")
	for _, x := range segs {
		if x == "" {
			return "it has an empty folder name (//)"
		}
	}
	for _, x := range segs {
		if strings.Contains(x, "**") && x != "**" {
			return "** must be a whole folder name, as in **/x or x/**"
		}
	}
	return ""
}

// checkTests: paths.tests is a folder or a non-empty list of patterns factory-guard can use.
func checkTests(path string, data *pyyaml.Map) error {
	paths, ok := pyyaml.Or(data.Get("paths"), pyyaml.NewMap()).(*pyyaml.Map)
	if !ok {
		return nil
	}
	tests := paths.Get("tests")
	if _, ok := tests.(*pyyaml.Map); ok {
		return failf("%s: paths.tests must be a folder or a list of patterns, got %s", path, pyyaml.Repr(tests))
	}
	list, ok := tests.([]any)
	if !ok {
		return nil
	}
	if len(list) == 0 {
		return failf("%s: paths.tests is an empty list: list at least one folder or pattern", path)
	}
	for _, g := range list {
		if why := patternProblem(g); why != "" {
			return failf("%s: paths.tests has a pattern factory-guard cannot use, %s: %s", path, pyyaml.Repr(g), why)
		}
	}
	return nil
}

// exampleOf is a file a pattern of paths.tests matches, for the bots' examples.
func exampleOf(g string) string {
	if strings.HasSuffix(g, "/**") {
		g = g[:len(g)-2]
	}
	if strings.HasSuffix(g, "/") {
		g += "a.sh"
	}
	return strings.NewReplacer("*", "a", "?", "a").Replace(strings.ReplaceAll(g, "**/", ""))
}

// testsValues is the placeholders of the tests lane. A string reads as it always did.
func testsValues(paths *pyyaml.Map) Values {
	tests := orStr(paths.Get("tests"), "tests/")
	list, ok := tests.([]any)
	if !ok {
		t := pyyaml.Str(tests)
		return Values{"tests": tests, "tests_lane": "`" + t + "`", "tests_fixtures": "`" + t + "fixtures/`",
			"tests_example": "`" + t + "a.sh`", "tests_rule": "its path starts with `" + t + "`"}
	}
	var quoted []string
	folder := ""
	for _, x := range list {
		g := x.(string)
		quoted = append(quoted, "`"+g+"`")
		if folder == "" && strings.HasSuffix(g, "/") && !strings.ContainsAny(g, "*?") {
			folder = g
		}
	}
	fixtures, first := "a `fixtures/` folder of the tests lane", list[0].(string)
	if folder != "" {
		fixtures, first = "`"+folder+"fixtures/`", folder
	}
	names := make([]string, len(list))
	for i, x := range list {
		names[i] = x.(string)
	}
	return Values{
		"tests":          strings.Join(names, ", "),
		"tests_lane":     fmt.Sprintf("the tests lane (%s)", strings.Join(quoted, ", ")),
		"tests_fixtures": fixtures,
		"tests_example":  "`" + exampleOf(first) + "`",
		"tests_rule":     fmt.Sprintf("its path matches a pattern of the tests lane, %s (%s)", strings.Join(quoted, " or "), globRule),
	}
}
