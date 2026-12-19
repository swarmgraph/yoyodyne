package execution

// Where a run's Go build cache goes.
//
// The default is under the user's home, which no run's sandbox grants, so a
// harness that leaves it alone hands every run a toolchain that dies at setup
// before it compiles anything. What is asserted here is the redirect itself and
// the two things about it that are easy to get silently wrong: that it lands
// where the sandbox actually grants writes, and that it wins over whatever the
// machine already had in the environment.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheCacheIsCacheGoBuildUnderTheStateDirectory(t *testing.T) {
	t.Parallel()

	state := resolve(t, t.TempDir())
	want := filepath.Join(state, "cache", "go-build")
	if cache := buildCacheIn(t, WithGoBuildCache([]string{"PATH=/usr/bin"}, state)); cache != want {
		t.Fatalf("GOCACHE = %q, want %q", cache, want)
	}
	if named, found := GoBuildCacheDirectory(state); !found || named != want {
		t.Fatalf("GoBuildCacheDirectory() = %q, %v, want %q", named, found, want)
	}
}

// The path a command is handed is the path the confined writer made and a
// sandbox granted, so a state directory reached through a link is named by
// where it really is.
func TestTheCacheIsNamedThroughTheStateDirectorysOwnLinks(t *testing.T) {
	t.Parallel()

	state := resolve(t, t.TempDir())
	link := filepath.Join(t.TempDir(), "state")
	if err := os.Symlink(state, link); err != nil {
		t.Fatal(err)
	}
	prepared, err := PrepareGoBuildCache(link)
	if err != nil {
		t.Fatal(err)
	}
	if named := buildCacheIn(t, WithGoBuildCache(nil, link)); named != prepared || prepared != filepath.Join(state, "cache", "go-build") {
		t.Fatalf("GOCACHE = %q, prepared %q, want both %q", named, prepared, filepath.Join(state, "cache", "go-build"))
	}
}

// The cache is made through the confined writer, and one that is a link is
// refused rather than handed to a sandbox, which would then be granted
// wherever it points.
func TestPreparingTheCacheRefusesALink(t *testing.T) {
	t.Parallel()

	for _, link := range []string{"cache", "cache/go-build"} {
		t.Run(link, func(t *testing.T) {
			t.Parallel()
			state := t.TempDir()
			outside := t.TempDir()
			makeDirectory(t, filepath.Dir(filepath.Join(state, link)))
			if err := os.Symlink(outside, filepath.Join(state, link)); err != nil {
				t.Fatal(err)
			}
			if cache, err := PrepareGoBuildCache(state); err == nil {
				t.Fatalf("PrepareGoBuildCache() = %q, want a refusal for a linked %s", cache, link)
			}
		})
	}
	if _, err := PrepareGoBuildCache("  "); err == nil {
		t.Fatal("PrepareGoBuildCache() with no state directory succeeded")
	}
}

// The environment a command would have inherited survives beside the redirect:
// a process given only GOCACHE has no PATH and no HOME and runs nothing.
func TestTheRedirectIsAddedToTheEnvironmentRatherThanReplacingIt(t *testing.T) {
	t.Parallel()

	environment := WithGoBuildCache(nil, t.TempDir())
	if len(environment) < 2 {
		t.Fatalf("environment = %v, want this process's own environment beside the redirect", environment)
	}
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, goBuildCacheVariable+"=") {
			continue
		}
		if !slices.Contains(environment, entry) {
			t.Fatalf("environment dropped %q", entry)
		}
	}
}

// An operator's own GOCACHE is the value the sandbox refuses, so honoring it
// would put the failure back on the machines most likely to have set one.
func TestAnInheritedBuildCacheIsReplaced(t *testing.T) {
	t.Parallel()

	state := resolve(t, t.TempDir())
	environment := WithGoBuildCache([]string{"GOCACHE=/somewhere/nobody/granted", "PATH=/usr/bin"}, state)
	want := filepath.Join(state, "cache", "go-build")
	if cache := buildCacheIn(t, environment); cache != want {
		t.Fatalf("GOCACHE = %q, want %q", cache, want)
	}
	for _, entry := range environment {
		if entry == "GOCACHE=/somewhere/nobody/granted" {
			t.Fatalf("environment = %v, want the inherited cache gone rather than shadowed", environment)
		}
	}
}

// With no state directory named there is nowhere known to be writable, so the
// environment is left exactly as it was rather than pointed at a guess.
func TestNoStateDirectoryLeavesTheEnvironmentAlone(t *testing.T) {
	t.Parallel()

	for _, root := range []string{"", "   "} {
		if environment := WithGoBuildCache(nil, root); environment != nil {
			t.Fatalf("WithGoBuildCache() = %v, want the environment untouched", environment)
		}
		if environment := WithGoBuildCache([]string{"PATH=/usr/bin"}, root); !slices.Equal(environment, []string{"PATH=/usr/bin"}) {
			t.Fatalf("WithGoBuildCache() = %v, want the environment untouched", environment)
		}
	}
}

func buildCacheIn(t *testing.T, environment []string) string {
	t.Helper()

	cache := ""
	for _, entry := range environment {
		if value, ok := strings.CutPrefix(entry, goBuildCacheVariable+"="); ok {
			cache = value
		}
	}
	if cache == "" {
		t.Fatalf("environment = %v, want a %s entry", environment, goBuildCacheVariable)
	}
	return cache
}

func makeDirectory(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", path, err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
}
