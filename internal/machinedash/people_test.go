package machinedash

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

type stubKeychain map[string]string

func (k stubKeychain) Secret(_ context.Context, name string) (string, error) {
	if value, found := k[name]; found {
		return value, nil
	}
	return "", errors.New("not found")
}

func people(entries map[string]string) director.DashboardConfig {
	config := director.DashboardConfig{People: map[string]director.DashboardPerson{}}
	for name, store := range entries {
		config.People[name] = director.DashboardPerson{Token: store}
	}
	return config
}

func TestAPersonsOwnTokenIsReadFromTheStoreTheirEntryNames(t *testing.T) {
	home := t.TempDir()
	if _, err := PublishToken(home, "shared"); err != nil {
		t.Fatalf("PublishToken: %v", err)
	}
	if err := os.WriteFile(PersonFile(home, "mason-bryant"), []byte(personToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bound, problems := ReadPeople(context.Background(), home, people(map[string]string{"mason-bryant": StoreFile}), nil, "shared")
	if len(problems) != 0 || len(bound) != 1 || bound[0].Name != "mason-bryant" || bound[0].token != personToken {
		t.Fatalf("from a file = %+v, %q", bound, problems)
	}
	keychain := stubKeychain{PersonSecret("mason-bryant"): personToken}
	bound, problems = ReadPeople(context.Background(), home, people(map[string]string{"mason-bryant": StoreKeychain}), keychain, "shared")
	if len(problems) != 0 || len(bound) != 1 || bound[0].token != personToken {
		t.Fatalf("from the keychain = %+v, %q", bound, problems)
	}
}

func TestAPersonIsLeftUnboundWithTheReason(t *testing.T) {
	home := t.TempDir()
	shared := strings.Repeat("s", 64)
	for name, test := range map[string]struct {
		config   director.DashboardConfig
		keychain stubKeychain
		says     string
	}{
		"two people":           {config: people(map[string]string{"a": StoreKeychain, "b": StoreKeychain}), says: "only the operator may be bound"},
		"a token too short":    {config: people(map[string]string{"a": StoreKeychain}), keychain: stubKeychain{PersonSecret("a"): "short"}, says: "at least 64"},
		"the shared token":     {config: people(map[string]string{"a": StoreKeychain}), keychain: stubKeychain{PersonSecret("a"): shared}, says: "shared token"},
		"no keychain item":     {config: people(map[string]string{"a": StoreKeychain}), keychain: stubKeychain{}, says: "security add-generic-password -s yoyo-director-dashboard.a"},
		"no file":              {config: people(map[string]string{"a": StoreFile}), says: "openssl rand -hex 32 > " + filepath.Join(home, "services", TokenFolder, "person.a.token")},
		"a store that is none": {config: people(map[string]string{"a": "config"}), says: `the stores are "keychain" and "file"`},
	} {
		bound, problems := ReadPeople(context.Background(), home, test.config, test.keychain, shared)
		if len(bound) != 0 || len(problems) != 1 || !strings.Contains(problems[0], test.says) || strings.Contains(problems[0], shared) {
			t.Errorf("%s = %+v, %q, want nobody bound and %q", name, bound, problems, test.says)
		}
	}
}

// The director's configuration carries dashboard.people, naming each person's
// store and never a token.
func TestTheDirectorsConfigurationBindsAPersonByName(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, director.DirectoryName), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, director.DirectoryName, director.ConfigFile), []byte("dashboard:\n  people:\n    mason-bryant:\n      token: keychain\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := director.LoadConfig(home)
	if err != nil || config.Dashboard.People["mason-bryant"].Token != StoreKeychain {
		t.Fatalf("LoadConfig = %+v, %v", config, err)
	}
}
