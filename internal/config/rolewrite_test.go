package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

const roleWriteProject = `# The project's own configuration.
version: 1
extends: builtin:v1
product:
  id: example
  repository: .

execution:
  # Checks are slow on this machine.
  check_timeout: "40m"   # raised in the spring
  main_check_interval: 6h

# Nothing below this line is the role's.
checks:
  - make test
`

// roleWriteFixture writes the project and returns where its configuration is.
func roleWriteFixture(t *testing.T, contents string) string {
	t.Helper()
	project := t.TempDir()
	writeProject(t, project, contents, nil)
	return filepath.Join(project, DirectoryName, FileName)
}

func roleWriteSeen(t *testing.T, content, key string) string {
	t.Helper()
	digest, err := RoleKeyDigest([]byte(content), key)
	if err != nil {
		t.Fatalf("RoleKeyDigest(%q) error = %v", key, err)
	}
	return digest
}

// An owned key is written in place, an absent one is added beside its
// section, and every other line of the file, comments included, is kept.
func TestWriteRoleKeyWritesAnOwnedKeyAndKeepsTheRest(t *testing.T) {
	t.Parallel()

	path := roleWriteFixture(t, roleWriteProject)
	written, err := WriteRoleKey(path, []byte(roleWriteProject), RoleWrite{
		Role:  domain.RoleDevelopmentManager,
		Key:   "execution.check_timeout",
		Value: "45m",
		Seen:  roleWriteSeen(t, roleWriteProject, "execution.check_timeout"),
	}, nil)
	if err != nil {
		t.Fatalf("WriteRoleKey() error = %v", err)
	}
	want := strings.Replace(roleWriteProject, `  check_timeout: "40m"   # raised in the spring`+"\n", "  check_timeout: 45m\n", 1)
	if string(written) != want {
		t.Fatalf("written content =\n%s\nwant\n%s", written, want)
	}
	loaded, err := loadResolvedSource(path, strings.NewReader(string(written)), nil, loadAgents, nil)
	if err != nil {
		t.Fatalf("written content does not load: %v", err)
	}
	if got := loaded.Config.Execution.CheckTimeout.Duration().String(); got != "45m0s" {
		t.Fatalf("check_timeout = %s, want 45m0s", got)
	}

	added, err := WriteRoleKey(path, written, RoleWrite{
		Role:  domain.RoleDevelopmentManager,
		Key:   "execution.goal_review_idle_after",
		Value: "45m",
		Seen:  roleWriteSeen(t, string(written), "execution.goal_review_idle_after"),
	}, nil)
	if err != nil {
		t.Fatalf("WriteRoleKey() adding a key error = %v", err)
	}
	wantAdded := strings.Replace(want, "  main_check_interval: 6h\n", "  main_check_interval: 6h\n  goal_review_idle_after: 45m\n", 1)
	if string(added) != wantAdded {
		t.Fatalf("content with an added key =\n%s\nwant\n%s", added, wantAdded)
	}

	// A list replaces the whole list, and a section the file lacks is added
	// at the end.
	listed, err := WriteRoleKey(path, added, RoleWrite{
		Role:  domain.RoleDevelopmentManager,
		Key:   "checks",
		Value: []string{"make fmtcheck", "make test"},
		Seen:  roleWriteSeen(t, string(added), "checks"),
	}, nil)
	if err != nil {
		t.Fatalf("WriteRoleKey() of a list error = %v", err)
	}
	wantListed := strings.Replace(wantAdded, "checks:\n  - make test\n", "checks:\n  - make fmtcheck\n  - make test\n", 1)
	if string(listed) != wantListed {
		t.Fatalf("content with a list =\n%s\nwant\n%s", listed, wantListed)
	}
}

// A key the file does not yet hold a section for is added at the end.
func TestWriteRoleKeyAddsASectionTheFileLacks(t *testing.T) {
	t.Parallel()

	path := roleWriteFixture(t, minimalProjectConfig)
	written, err := WriteRoleKey(path, []byte(minimalProjectConfig), RoleWrite{
		Role:  domain.RoleDevelopmentManager,
		Key:   "execution.goal_review_idle_after",
		Value: "45m",
		Seen:  roleWriteSeen(t, minimalProjectConfig, "execution.goal_review_idle_after"),
	}, nil)
	if err != nil {
		t.Fatalf("WriteRoleKey() error = %v", err)
	}
	want := minimalProjectConfig + "execution:\n  goal_review_idle_after: 45m\n"
	if string(written) != want {
		t.Fatalf("written content =\n%s\nwant\n%s", written, want)
	}
}

// A key off the list, or a key on it written by a role that does not decide
// it, is refused naming the key and why.
func TestWriteRoleKeyRefusesAKeyOutsideTheRolesList(t *testing.T) {
	t.Parallel()

	path := roleWriteFixture(t, roleWriteProject)
	_, err := WriteRoleKey(path, []byte(roleWriteProject), RoleWrite{
		Role:  domain.RoleDevelopmentManager,
		Key:   "install",
		Value: []any{},
		Seen:  roleWriteSeen(t, roleWriteProject, "install"),
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "install is refused for a role's write") || !strings.Contains(err.Error(), "network access") {
		t.Fatalf("WriteRoleKey(install) error = %v, want the key and the reason", err)
	}

	_, err = WriteRoleKey(path, []byte(roleWriteProject), RoleWrite{
		Role:  domain.RoleDevelopmentManager,
		Key:   "agents.developer.model",
		Value: "sonnet",
		Seen:  roleWriteSeen(t, roleWriteProject, "agents.developer.model"),
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "agents.developer.model is refused") || !strings.Contains(err.Error(), "operator's to set") {
		t.Fatalf("WriteRoleKey(agents.developer.model) error = %v, want it refused as the operator's", err)
	}

	_, err = WriteRoleKey(path, []byte(roleWriteProject), RoleWrite{
		Role:  domain.RoleProgramManager,
		Key:   "execution.check_timeout",
		Value: "45m",
		Seen:  roleWriteSeen(t, roleWriteProject, "execution.check_timeout"),
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "execution.check_timeout is refused for the program manager's write") || !strings.Contains(err.Error(), "development manager decides") {
		t.Fatalf("WriteRoleKey() by a program manager error = %v, want it refused naming who decides", err)
	}
}

// A value that moved since the role saw it is never written over.
func TestWriteRoleKeyRefusesAMovedValue(t *testing.T) {
	t.Parallel()

	path := roleWriteFixture(t, roleWriteProject)
	earlier := strings.Replace(roleWriteProject, `"40m"`, `"30m"`, 1)
	_, err := WriteRoleKey(path, []byte(roleWriteProject), RoleWrite{
		Role:  domain.RoleDevelopmentManager,
		Key:   "execution.check_timeout",
		Value: "45m",
		Seen:  roleWriteSeen(t, earlier, "execution.check_timeout"),
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "execution.check_timeout has moved since the role saw it") || !strings.Contains(err.Error(), `"40m"`) {
		t.Fatalf("WriteRoleKey() error = %v, want the value refused as moved, naming what the file holds", err)
	}

	// A value the role saw absent has moved once the file sets it.
	_, err = WriteRoleKey(path, []byte(roleWriteProject), RoleWrite{
		Role:  domain.RoleDevelopmentManager,
		Key:   "execution.check_timeout",
		Value: "45m",
		Seen:  roleWriteSeen(t, minimalProjectConfig, "execution.check_timeout"),
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "has moved since the role saw it") {
		t.Fatalf("WriteRoleKey() error = %v, want a value seen absent refused as moved", err)
	}

	// A comment or quoting change is not a move.
	requoted := strings.Replace(roleWriteProject, `"40m"   # raised in the spring`, `40m`, 1)
	if roleWriteSeen(t, requoted, "execution.check_timeout") != roleWriteSeen(t, roleWriteProject, "execution.check_timeout") {
		t.Fatal("the digest moved with a comment and quoting change")
	}
}

// Content that would no longer load as the project's configuration is refused.
func TestWriteRoleKeyRefusesContentThatNoLongerLoads(t *testing.T) {
	t.Parallel()

	path := roleWriteFixture(t, roleWriteProject)
	_, err := WriteRoleKey(path, []byte(roleWriteProject), RoleWrite{
		Role:  domain.RoleDevelopmentManager,
		Key:   "execution.goal_review_idle_after",
		Value: "1m",
		Seen:  roleWriteSeen(t, roleWriteProject, "execution.goal_review_idle_after"),
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "no longer loads, so the write is refused") || !strings.Contains(err.Error(), "must be at least 5m0s") {
		t.Fatalf("WriteRoleKey() error = %v, want the content refused for not loading", err)
	}

	_, err = WriteRoleKey(path, []byte(roleWriteProject), RoleWrite{
		Role:  domain.RoleDevelopmentManager,
		Key:   "execution.check_timeout",
		Value: map[string]any{"not": "a duration"},
		Seen:  roleWriteSeen(t, roleWriteProject, "execution.check_timeout"),
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "no longer loads") {
		t.Fatalf("WriteRoleKey() error = %v, want a value of the wrong shape refused", err)
	}
}

// A key the text cannot be edited at safely is refused rather than guessed at.
func TestWriteRoleKeyRefusesWhatItCannotEditAsText(t *testing.T) {
	t.Parallel()

	for name, contents := range map[string]string{
		"braces":   minimalProjectConfig + "execution: {check_timeout: 40m}\n",
		"anchor":   minimalProjectConfig + "execution:\n  check_timeout: &limit 40m\n  check_stage_timeout: *limit\n",
		"a scalar": minimalProjectConfig + "execution: 40m\n",
	} {
		if _, err := RoleKeyDigest([]byte(contents), "execution.check_timeout"); err == nil {
			t.Fatalf("%s: RoleKeyDigest() error = nil, want it refused", name)
		}
	}
	if _, err := roleWriteSegments("execution.developer_slots.0"); err == nil {
		t.Fatal("a list entry's position was accepted as a key")
	}
}
