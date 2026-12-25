package install

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The website's patched domutils (#122): criteria 1 and 2 of specs/122-domutils-override.md, read
// in the committed files of site/. Criteria 3 to 5 need the network and are not checked here.

const (
	sitePackage = "site/package.json"
	siteLock    = "site/pnpm-lock.yaml"
)

// siteLockfile is what these tests read of site/pnpm-lock.yaml.
type siteLockfile struct {
	Overrides map[string]string    `yaml:"overrides"`
	Packages  map[string]yaml.Node `yaml:"packages"`
	Snapshots map[string]struct {
		Dependencies         map[string]string `yaml:"dependencies"`
		OptionalDependencies map[string]string `yaml:"optionalDependencies"`
	} `yaml:"snapshots"`
}

func readSiteLock(t *testing.T) siteLockfile {
	t.Helper()
	var lock siteLockfile
	if err := yaml.Unmarshal([]byte(read(t, siteLock)), &lock); err != nil {
		t.Fatalf("%s cannot be read as a pnpm lockfile: %v", siteLock, err)
	}
	return lock
}

// domutilsPatched is the first domutils release without the known vulnerabilities.
var domutilsPatched = []int{4, 1, 0}

var lockedVersion = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(\(.+\))?$`)

// isPatched tells whether a locked version of domutils, with or without pnpm's peer suffix, is
// 4.1.0 or higher. Anything but a plain x.y.z release is an error, never a pass.
func isPatched(version string) (bool, error) {
	m := lockedVersion.FindStringSubmatch(version)
	if m == nil {
		return false, fmt.Errorf("cannot parse the version %q: expected x.y.z, with or without a pnpm peer suffix", version)
	}
	var v []int
	for _, s := range m[1:4] {
		n, err := strconv.Atoi(s)
		if err != nil {
			return false, fmt.Errorf("cannot parse the version %q: %v", version, err)
		}
		v = append(v, n)
	}
	return slices.Compare(v, domutilsPatched) >= 0, nil
}

func TestIsPatchedComparesNumbers(t *testing.T) {
	for version, want := range map[string]bool{
		"3.2.2": false, "4.0.9": false, "4.1.0": true, "4.1.2": true, "4.10.0": true, "5.0.0": true,
		"4.1.2(x@1.0.0)": true, "3.2.2(x@5.0.0)": false, "4.1.2(x@1.0.0(y@2.0.0))(z@3.0.0)": true,
	} {
		if got, err := isPatched(version); err != nil || got != want {
			t.Errorf("isPatched(%q) = %v, %v; expected %v", version, got, err, want)
		}
	}
	for _, version := range []string{"", "4.1", "4.2.0-rc.1", "link:../domutils", "other@4.1.2", "99999999999999999999.0.0"} {
		if got, err := isPatched(version); err == nil || got {
			t.Errorf("isPatched(%q) = %v, %v; expected an error", version, got, err)
		}
	}
}

func TestSiteLocksOnlyAPatchedDomutils(t *testing.T) {
	lock := readSiteLock(t)

	// Each place maps where a version was found to that version.
	packages, snapshots, dependencies := map[string]string{}, map[string]string{}, map[string]string{}
	for key := range lock.Packages {
		if v, ok := strings.CutPrefix(key, "domutils@"); ok {
			packages["packages > "+key] = v
		}
	}
	for key, snap := range lock.Snapshots {
		if v, ok := strings.CutPrefix(key, "domutils@"); ok {
			snapshots["snapshots > "+key] = v
		}
		if v, ok := snap.Dependencies["domutils"]; ok {
			dependencies["snapshots > "+key+" > dependencies > domutils"] = v
		}
		if v, ok := snap.OptionalDependencies["domutils"]; ok {
			dependencies["snapshots > "+key+" > optionalDependencies > domutils"] = v
		}
	}

	for _, place := range []struct {
		name  string
		found map[string]string
	}{
		{"the packages keys", packages},
		{"the snapshots keys", snapshots},
		{"the dependencies of the snapshots", dependencies},
	} {
		t.Run("AC1 — "+place.name+" hold only domutils 4.1.0 or higher", func(t *testing.T) {
			if len(place.found) == 0 {
				t.Fatalf("%s: found no domutils in %s, expected at least one", siteLock, place.name)
			}
			for _, where := range slices.Sorted(maps.Keys(place.found)) {
				version := place.found[where]
				if ok, err := isPatched(version); err != nil {
					t.Errorf("%s: %s: %v", siteLock, where, err)
				} else if !ok {
					t.Errorf("%s: %s: found domutils %s, expected 4.1.0 or higher", siteLock, where, version)
				}
			}
		})
	}
}

func TestSiteOverridesDomutilsAndCssWhat(t *testing.T) {
	var pkg struct {
		Pnpm struct {
			Overrides map[string]string `json:"overrides"`
		} `json:"pnpm"`
	}
	if err := json.Unmarshal([]byte(read(t, sitePackage)), &pkg); err != nil {
		t.Fatalf("%s cannot be read: %v", sitePackage, err)
	}
	declared, locked := pkg.Pnpm.Overrides, readSiteLock(t).Overrides

	for _, place := range []struct {
		name  string
		found map[string]string
	}{
		{"pnpm.overrides of " + sitePackage, declared},
		{"overrides of " + siteLock, locked},
	} {
		for _, want := range [][2]string{{"domutils", "^4.1.0"}, {"css-what", "^8.1.0"}} {
			t.Run("AC2 — "+place.name+" holds "+want[0], func(t *testing.T) {
				if got, ok := place.found[want[0]]; !ok {
					t.Errorf("%s has no %s, expected %q; found %v", place.name, want[0], want[1], place.found)
				} else if got != want[1] {
					t.Errorf("%s: found %s: %q, expected %q", place.name, want[0], got, want[1])
				}
			})
		}
	}
	t.Run("AC2 — the two maps are equal", func(t *testing.T) {
		if !maps.Equal(declared, locked) {
			t.Errorf("pnpm.overrides of %s is %v, overrides of %s is %v: expected the same map (regenerate the lockfile with pnpm install --no-frozen-lockfile)",
				sitePackage, declared, siteLock, locked)
		}
	})
}
