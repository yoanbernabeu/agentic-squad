// Package render is `squad render`: the port of squad/render.py and squad/render.sh. It reads a
// project's .factory/project.yaml (and policy.yaml), checks it, fills the {{placeholders}} of the
// kit's bots, labels and automations, and writes everything the foreman installs into the
// squad's home. Its messages, outputs and refusals are render.py's, byte for byte.
package render

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// Error is a refusal: render.py's `render: <msg>`, exit 1.
type Error struct{ Msg string }

func (e *Error) Error() string { return "render: " + e.Msg }

func failf(format string, a ...any) error { return &Error{fmt.Sprintf(format, a...)} }

// Python's \w and \s, which match Unicode characters (Go's match ASCII only).
const (
	word  = `\p{L}\p{N}_`
	space = `\t\n\v\f\r \x{1c}-\x{1f}\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`
)

var (
	placeholder   = regexp.MustCompile(`\{\{[` + space + `]*([a-z_]+)[` + space + `]*\}\}`)
	prefixRe      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	languageShape = regexp.MustCompile(`^L[LM]*(?:SL[LM]*)*$`)
	repoRe        = regexp.MustCompile(`^[` + word + `.-]+/[` + word + `.-]+$`)
	nestedRepoRe  = regexp.MustCompile(`^[` + word + `.-]+(?:/[` + word + `.-]+)+$`)
	nameRe        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]*$`)
)

// Required is the fields every profile must fill.
var Required = []string{"repo", "product", "owner", "language", "agent", "model"}

const nameRule = "must be a name of letters, digits and . _ : / @ + - that starts with a letter or digit"

// EveryMinutes is the values schedule.every_minutes may take.
var EveryMinutes = []int64{1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30, 60}

const (
	lockTimeoutDefault = 6
	lockTimeoutMax     = 168
	triggerStaleMin    = 10
	triggerWaitingMin  = 15
	ownerTopicsKey     = "skip_for_owner_topics"
	decideOnSpecKey    = "decide_on_spec"
	plannedChangesKey  = "planned_protected_changes"
	arbitrateKey       = "arbitrate"
	ownerMaySkipKey    = "owner_may_skip_tests"
	productGoRule      = "product-go-no-go"
	guardRule          = "guard-violation"
	ownerTopicsLabel   = `  - { name: "owner:topic",               color: "0052cc", description: "Added by the owner, by hand: my own topic (po may skip the Go)" }` + "\n"
)

// Profile is a checked .factory/project.yaml.
type Profile struct {
	Path string // as render.py names it in its messages
	Data *pyyaml.Map
	Kit  *Kit // the kit the roles come from
}

func (p *Profile) get(k string) any { return p.Data.Get(k) }

func blank(v any) bool {
	s, ok := v.(string)
	return v == nil || (ok && pyjson.Strip(s) == "")
}

// Load reads and checks a profile: load_project().
func Load(path string, kit *Kit) (*Profile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, failf("%s not found. Copy templates/.factory/project.yaml into the repo and fill it in.", path)
		}
		return nil, failf("%s: %s", path, forge.Strerror(err))
	}
	v, err := pyyaml.Load(string(raw))
	if err != nil {
		return nil, failf("%s does not parse: %s", path, pyjson.OneLine(err.Error()))
	}
	if !pyyaml.Truthy(v) {
		v = pyyaml.NewMap()
	}
	data, ok := v.(*pyyaml.Map)
	if !ok {
		return nil, failf("%s must be a mapping of fields, got %s", path, pyyaml.Repr(v))
	}
	p := &Profile{Path: path, Data: data, Kit: kit}
	var missing []string
	for _, k := range Required {
		if pyjson.Strip(pyyaml.Str(pyyaml.Or(data.Get(k), ""))) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return nil, failf("%s: missing %s", path, strings.Join(missing, ", "))
	}
	f, err := forgeOf(path, data)
	if err != nil {
		return nil, err
	}
	repo := pyyaml.Str(data.Get("repo"))
	if f.Type == "gitlab" {
		bad := !nestedRepoRe.MatchString(repo)
		for _, part := range strings.Split(repo, "/") {
			if part == "." || part == ".." {
				bad = true
			}
		}
		if bad {
			return nil, failf("%s: repo must look like group/project or group/subgroup/.../project, got %s", path, pyyaml.Repr(data.Get("repo")))
		}
	} else if !repoRe.MatchString(repo) {
		return nil, failf("%s: repo must look like owner/name, got %s", path, pyyaml.Repr(data.Get("repo")))
	}
	if prefix := p.Prefix(); prefix != "" && !prefixRe.MatchString(prefix) {
		return nil, failf("%s: bot_prefix must be lowercase letters, digits and dashes, got %s", path, pyjson.Repr(prefix))
	}
	lines, ok := data.Lookup("large_diff_lines")
	if !ok {
		lines = int64(1000)
	}
	if !pyyaml.IsInt(lines) || isNeg(lines, 1) {
		return nil, failf("%s: large_diff_lines must be a positive whole number, got %s", path, pyyaml.Repr(lines))
	}
	if _, err := everyMinutesOf(path, data); err != nil {
		return nil, err
	}
	if _, err := lockTimeoutHoursOf(path, data); err != nil {
		return nil, err
	}
	if err := checkOwnerLanguage(path, data); err != nil {
		return nil, err
	}
	if err := checkTests(path, data); err != nil {
		return nil, err
	}
	if err := checkRoles(path, data, kit); err != nil {
		return nil, err
	}
	return p, nil
}

// isNeg says whether the int v is below min.
func isNeg(v any, min int64) bool {
	switch x := v.(type) {
	case int64:
		return x < min
	case pyyaml.BigInt:
		return x.Sign() < 0
	}
	return true
}

// ForgeConf is forge.json: {"type": ..., "url": ...}.
type ForgeConf struct{ Type, URL string }

// forgeOf is forge_of(): the profile's forge, checked. Absent or blank: GitHub.
func forgeOf(path string, data *pyyaml.Map) (ForgeConf, error) {
	value := data.Get("forge")
	if value == nil {
		return ForgeConf{"github", "https://github.com"}, nil
	}
	m, ok := value.(*pyyaml.Map)
	if !ok {
		return ForgeConf{}, failf("%s: forge must be a mapping with type and url, got %s", path, pyyaml.Repr(value))
	}
	var extra []string
	for _, k := range m.Keys {
		if !(pyyaml.Equal(k, "type") || pyyaml.Equal(k, "url")) {
			extra = append(extra, pyyaml.Str(k))
		}
	}
	if len(extra) > 0 {
		sortStrings(extra)
		return ForgeConf{}, failf("%s: forge has an unknown key %s (only type and url)", path, pyjson.Repr(extra[0]))
	}
	var kind any = "github"
	if !blank(m.Get("type")) {
		kind = m.Get("type")
	}
	ks, ok := kind.(string)
	if !ok || (ks != "github" && ks != "gitlab") {
		return ForgeConf{}, failf("%s: forge.type %s is not supported (supported: github, gitlab)", path, pyyaml.Repr(kind))
	}
	if ks == "gitlab" {
		url := m.Get("url")
		if blank(url) {
			return ForgeConf{}, failf("%s: forge.url is required for %s: https://<host>[:<port>][/<path>]", path, ks)
		}
		if !forge.GitLabURLOK(url) {
			return ForgeConf{}, failf("%s: forge.url %s is not supported for %s (expected https://<host>[:<port>][/<path>], with no trailing /, user, query or fragment)", path, pyyaml.Repr(url), ks)
		}
		return ForgeConf{ks, url.(string)}, nil
	}
	var url any = "https://github.com"
	if !blank(m.Get("url")) {
		url = m.Get("url")
	}
	if !pyyaml.Equal(url, "https://github.com") {
		return ForgeConf{}, failf("%s: forge.url %s is not supported for %s (supported: https://github.com)", path, pyyaml.Repr(url), ks)
	}
	return ForgeConf{ks, "https://github.com"}, nil
}

// Forge is the profile's forge.
func (p *Profile) Forge() ForgeConf {
	f, _ := forgeOf("project.yaml", p.Data)
	return f
}

// everyMinutesOf is every_minutes_of(): 0 when absent.
func everyMinutesOf(path string, data *pyyaml.Map) (int64, error) {
	value := data.Get("schedule")
	if value == nil {
		return 0, nil
	}
	m, ok := value.(*pyyaml.Map)
	if !ok {
		return 0, failf("%s: schedule must be a mapping with every_minutes, got %s", path, pyyaml.Repr(value))
	}
	var extra []string
	for _, k := range m.Keys {
		if !pyyaml.Equal(k, "every_minutes") {
			extra = append(extra, pyyaml.Str(k))
		}
	}
	if len(extra) > 0 {
		sortStrings(extra)
		return 0, failf("%s: schedule has an unknown key %s (only every_minutes)", path, pyjson.Repr(extra[0]))
	}
	n := m.Get("every_minutes")
	if n == nil {
		return 0, nil
	}
	if x, ok := n.(int64); ok {
		for _, allowed := range EveryMinutes {
			if x == allowed {
				return x, nil
			}
		}
	}
	return 0, failf("%s: schedule.every_minutes must be one of 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60, got %s", path, pyyaml.Repr(n))
}

// lockTimeoutHoursOf is lock_timeout_hours_of(): 6 when absent or null; 0 turns the check off.
func lockTimeoutHoursOf(path string, data *pyyaml.Map) (int64, error) {
	value := data.Get("lock_timeout_hours")
	if value == nil {
		return lockTimeoutDefault, nil
	}
	if x, ok := value.(int64); ok && x >= 0 && x <= lockTimeoutMax {
		return x, nil
	}
	return 0, failf("%s: lock_timeout_hours must be a whole number of hours from 1 to %d, or 0 to turn the check off, got %s", path, lockTimeoutMax, pyyaml.Repr(value))
}

func shapeOf(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case c == ' ' || c == '\'' || c == '-':
			b.WriteByte('S')
		case unicode.IsLetter(c):
			b.WriteByte('L')
		case unicode.IsMark(c):
			b.WriteByte('M')
		default:
			b.WriteByte('X')
		}
	}
	return b.String()
}

// checkOwnerLanguage: owner_language is optional (null or blank means absent), else a language name.
func checkOwnerLanguage(path string, data *pyyaml.Map) error {
	value := data.Get("owner_language")
	if blank(value) {
		return nil
	}
	name, _ := value.(string)
	name = pyjson.Strip(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 40 || !languageShape.MatchString(shapeOf(name)) {
		return failf("%s: owner_language must be a language name (letters, spaces, apostrophes and dashes, 40 characters at most), got %s", path, pyyaml.Repr(value))
	}
	return nil
}

func checkName(path, where string, value any) error {
	if s, ok := value.(string); ok && nameRe.MatchString(s) {
		return nil
	}
	return failf("%s: %s %s, got %s", path, where, nameRule, pyyaml.Repr(value))
}

// checkRoles: roles is optional (null means absent): per role, agent, model and workers.{agent,model}.
func checkRoles(path string, data *pyyaml.Map, kit *Kit) error {
	value := data.Get("roles")
	if value == nil {
		return nil
	}
	m, ok := value.(*pyyaml.Map)
	if !ok {
		return failf("%s: roles must be a mapping of role names, got %s", path, pyyaml.Repr(value))
	}
	roles, err := kit.Roles()
	if err != nil {
		return err
	}
	for _, role := range m.SortedKeys() {
		if pyyaml.Equal(role, "foreman") {
			return failf("%s: roles.foreman cannot be set: the foreman is created by hand in Orca and starts no workers", path)
		}
		rs, ok := role.(string)
		if !ok || !contains(roles, rs) {
			return failf("%s: roles has an unknown role %s (roles: %s)", path, pyyaml.Repr(role), strings.Join(roles, ", "))
		}
		conf, ok := m.Get(role).(*pyyaml.Map)
		if !ok {
			return failf("%s: roles.%s must be a mapping with agent, model or workers, got %s", path, rs, pyyaml.Repr(m.Get(role)))
		}
		for _, key := range conf.SortedKeys() {
			switch {
			case pyyaml.Equal(key, "agent") || pyyaml.Equal(key, "model"):
				if err := checkName(path, fmt.Sprintf("roles.%s.%s", rs, key), conf.Get(key)); err != nil {
					return err
				}
			case pyyaml.Equal(key, "workers"):
				workers, ok := conf.Get(key).(*pyyaml.Map)
				if !ok {
					return failf("%s: roles.%s.workers must be a mapping with agent or model, got %s", path, rs, pyyaml.Repr(conf.Get(key)))
				}
				for _, wkey := range workers.SortedKeys() {
					if !(pyyaml.Equal(wkey, "agent") || pyyaml.Equal(wkey, "model")) {
						return failf("%s: roles.%s.workers has an unknown key %s (only agent and model)", path, rs, pyyaml.Repr(wkey))
					}
					if err := checkName(path, fmt.Sprintf("roles.%s.workers.%s", rs, wkey), workers.Get(wkey)); err != nil {
						return err
					}
				}
			default:
				return failf("%s: roles.%s has an unknown key %s (only agent, model and workers)", path, rs, pyyaml.Repr(key))
			}
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// Prefix is the bot_prefix as the kit reads it: absent, null, false, 0 and "" are all no prefix.
func (p *Profile) Prefix() string { return pyyaml.Str(pyyaml.Or(p.get("bot_prefix"), "")) }

// Repo is str(repo).
func (p *Profile) Repo() string { return pyyaml.Str(p.get("repo")) }

// BotName is a role's bot name: <bot_prefix>-<role>, or the role alone.
func (p *Profile) BotName(role string) string {
	if prefix := p.Prefix(); prefix != "" {
		return prefix + "-" + role
	}
	return role
}

// OwnerLanguage is the language of the bots' messages to the owner: owner_language, else language.
func (p *Profile) OwnerLanguage() any {
	if s, ok := p.get("owner_language").(string); ok && pyjson.Strip(s) != "" {
		return pyjson.Strip(s)
	}
	return p.get("language")
}

func (p *Profile) isSplit() bool {
	return pyjson.Strip(pyyaml.Str(p.OwnerLanguage())) != pyjson.Strip(pyyaml.Str(p.get("language")))
}

// Setup is a role's bot agent, bot model, worker agent and worker model, the defaults filling
// the gaps; the foreman's are always the defaults.
func (p *Profile) Setup(role string) (botAgent, botModel, workerAgent, workerModel any) {
	conf := pyyaml.NewMap()
	if role != "foreman" {
		if roles, ok := pyyaml.Or(p.get("roles"), pyyaml.NewMap()).(*pyyaml.Map); ok {
			if c, ok := pyyaml.Or(roles.Get(role), pyyaml.NewMap()).(*pyyaml.Map); ok {
				conf = c
			}
		}
	}
	workers, _ := pyyaml.Or(conf.Get("workers"), pyyaml.NewMap()).(*pyyaml.Map)
	if workers == nil {
		workers = pyyaml.NewMap()
	}
	getOr := func(m *pyyaml.Map, k string, def any) any {
		if v, ok := m.Lookup(k); ok {
			return v
		}
		return def
	}
	botAgent = getOr(conf, "agent", p.get("agent"))
	botModel = getOr(conf, "model", p.get("model"))
	return botAgent, botModel, getOr(workers, "agent", botAgent), getOr(workers, "model", botModel)
}
