package codex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// An entry Codex removes from the account's home between the listing and the
// linking, such as a temporary file it was writing, is skipped: the home is
// still made, every other entry is linked, and no link to nothing is left.
func TestAnEntryThatDisappearsBeforeItIsLinkedIsSkipped(t *testing.T) {
	t.Parallel()
	home := filepath.Join(t.TempDir(), "codex-home")
	writeFiles(t, home, map[string]string{
		"AGENTS.md":           "PERSONAL\n",
		"auth.json":           "login\n",
		".tmp-codex-12345":    "half written\n",
		"models_cache.json":   "models\n",
		madeHomeName + "/.ok": "",
	})
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	account, err := repowrite.OpenPinnedRoot(home)
	if err != nil {
		t.Fatal(err)
	}
	defer account.Close()
	made, err := account.OpenDirectory(madeHomeName)
	if err != nil {
		t.Fatal(err)
	}
	defer made.Close()
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	// Codex finishes with its temporary file after the home was listed.
	if err := os.Remove(filepath.Join(home, ".tmp-codex-12345")); err != nil {
		t.Fatal(err)
	}
	if err := linkEntries(made, home, names, "", false); err != nil {
		t.Fatalf("linking a home whose entry disappeared failed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, madeHomeName, ".tmp-codex-12345")); !os.IsNotExist(err) {
		t.Errorf("the made home links the entry that disappeared: %v", err)
	}
	for name, want := range map[string]string{"auth.json": "login\n", "models_cache.json": "models\n"} {
		content, err := os.ReadFile(filepath.Join(home, madeHomeName, name))
		if err != nil || string(content) != want {
			t.Errorf("%s in the made home = %q, %v; want %q", name, content, err, want)
		}
	}
}

// Inside a test binary, a Codex home the invocation did not name itself has to
// be under the temporary directory, so no test reads or links the home of
// whoever runs it. A home the invocation names is its own and is not checked.
func TestATestCannotReachTheMachinesOwnCodexHome(t *testing.T) {
	outside := filepath.Join(string(filepath.Separator), "not-temporary", ".codex")
	t.Setenv(ProviderHomeVariable, outside)
	if _, err := providerHome("", t.TempDir()); err == nil || !strings.Contains(err.Error(), outside) {
		t.Fatalf("providerHome() under a CODEX_HOME outside the temporary directory = %v, want a refusal naming it", err)
	}
	if home, err := providerHome("/homes/two", t.TempDir()); err != nil || home != "/homes/two" {
		t.Fatalf("providerHome() of a named home = %q, %v; want it as named", home, err)
	}
	inside := t.TempDir()
	t.Setenv(ProviderHomeVariable, inside)
	if home, err := providerHome("", t.TempDir()); err != nil || home != inside {
		t.Fatalf("providerHome() under a temporary CODEX_HOME = %q, %v; want %q", home, err, inside)
	}
	t.Setenv(ProviderHomeVariable, "")
	t.Setenv("HOME", filepath.Join(string(filepath.Separator), "not-temporary"))
	if _, err := providerHome("", t.TempDir()); err == nil || !strings.Contains(err.Error(), outside) {
		t.Fatalf("providerHome() falling back to a ~/.codex outside the temporary directory = %v, want a refusal naming it", err)
	}
}
