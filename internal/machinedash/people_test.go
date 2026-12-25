package machinedash

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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
		"no keychain item":     {config: people(map[string]string{"a": StoreKeychain}), keychain: stubKeychain{}, says: filepath.Join(home, "services", "secrets", "yoyo-director-dashboard.a")},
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

func writeDirectorConfig(t *testing.T, home, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(home, director.DirectoryName), 0o700); err != nil {
		t.Fatal(err)
	}
	// Written beside the file and renamed over it, so a reading never sees the
	// file emptied and half written: an empty file is a configuration binding
	// nobody, which would unbind a person before the broken one is written.
	path := filepath.Join(home, director.DirectoryName, director.ConfigFile)
	if err := os.WriteFile(path+".new", []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
}

// toldLines keeps what FollowPeople says, for a test to read while it runs.
type toldLines struct {
	lock  sync.Mutex
	lines []string
}

func (l *toldLines) tell(line string, problem bool) {
	l.lock.Lock()
	defer l.lock.Unlock()
	if problem {
		line = "problem: " + line
	}
	l.lines = append(l.lines, line)
}

func (l *toldLines) said() string {
	l.lock.Lock()
	defer l.lock.Unlock()
	return strings.Join(l.lines, "\n")
}

// answers waits, up to a few seconds, for the server to answer token with
// want, and reports whether it did.
func answers(server *Server, token string, want int) bool {
	deadline := time.Now().Add(5 * time.Second)
	for {
		if get(server, "/api/view?page=/", map[string]string{"Authorization": "Bearer " + token}).Code == want {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A person added to dashboard.people while the one dashboard serves, with
// their token stored after the entry was written, is accepted without the
// dashboard being restarted; a configuration that stops loading keeps them;
// and taking the entry out stops accepting them.
func TestAPersonAddedWhileTheOneDashboardServesIsThenAccepted(t *testing.T) {
	home := t.TempDir()
	if _, err := PublishToken(home, testToken); err != nil {
		t.Fatalf("PublishToken: %v", err)
	}
	writeDirectorConfig(t, home, "leave_out: []\n")
	server := testServer(t, func(context.Context) (director.Report, error) { return twoFactories(), nil })
	read := func(ctx context.Context) ([]Person, []string, error) { return ReadBound(ctx, home, nil, testToken) }
	people, problems, err := read(context.Background())
	if err != nil || len(people) != 0 || len(problems) != 0 {
		t.Fatalf("at the start = %+v, %q, %v", people, problems, err)
	}
	server.BindPeople(people)
	if get(server, "/api/view?page=/", map[string]string{"Authorization": "Bearer " + personToken}).Code != http.StatusUnauthorized {
		t.Fatal("a token nobody is bound to was accepted")
	}

	ctx, cancel := context.WithCancel(context.Background())
	var told toldLines
	followed := make(chan struct{})
	go func() {
		defer close(followed)
		server.FollowPeople(ctx, 5*time.Millisecond, read, problems, told.tell)
	}()
	defer func() {
		cancel()
		<-followed
	}()

	writeDirectorConfig(t, home, "dashboard:\n  people:\n    mason-bryant:\n      token: file\n")
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(told.said(), "person.mason-bryant.token is not there") {
		if time.Now().After(deadline) {
			t.Fatalf("the entry written before its token was not said to be unbound: %s", told.said())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := os.WriteFile(PersonFile(home, "mason-bryant"), []byte(personToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !answers(server, personToken, http.StatusOK) {
		t.Fatalf("the person added while the dashboard serves is still refused: %s", told.said())
	}
	if !strings.Contains(told.said(), "mason-bryant's own token is now bound") || strings.Contains(told.said(), personToken) {
		t.Fatalf("what was said = %s", told.said())
	}

	writeDirectorConfig(t, home, "dashboard: [\n")
	for !strings.Contains(told.said(), "could not be read again") {
		if time.Now().After(deadline) {
			t.Fatalf("a configuration that does not load was not said: %s", told.said())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if get(server, "/api/view?page=/", map[string]string{"Authorization": "Bearer " + personToken}).Code != http.StatusOK {
		t.Fatal("a configuration that does not load unbound the person")
	}

	writeDirectorConfig(t, home, "leave_out: []\n")
	if !answers(server, personToken, http.StatusUnauthorized) {
		t.Fatal("the person taken out of dashboard.people is still accepted")
	}
	if !answers(server, testToken, http.StatusOK) {
		t.Fatal("the shared token stopped being accepted")
	}
	if !strings.Contains(told.said(), "mason-bryant's own token is no longer accepted") {
		t.Fatalf("what was said = %s", told.said())
	}
	if count := strings.Count(told.said(), "is not there"); count != 1 {
		t.Fatalf("the same problem was said %d times, want once: %s", count, told.said())
	}
}
