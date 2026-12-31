package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func boundByFile() config.Config {
	return config.Config{Product: config.Product{ID: "yoyodyne"}, Operators: map[string]config.Operator{
		"mason": {DashboardToken: config.DashboardTokenFile, Grants: []config.Grant{config.GrantOwnIntent}},
	}}
}

// An operator whose entry names a token file that is not there is given one as
// the dashboard reads who it accepts: readable and writable by this user alone,
// named in what the dashboard says so he can paste it into the page, and bound
// at once. Nothing about it is left as a problem for a person to act on.
func TestTheDashboardCreatesAMissingOperatorTokenFile(t *testing.T) {
	t.Parallel()
	stateRoot := t.TempDir()
	stores := dashboard.TokenStores{Platform: "linux", StateRoot: stateRoot}
	server, err := dashboard.New("yoyodyne", stubDashboardReader{})
	if err != nil {
		t.Fatal(err)
	}
	file := dashboard.PersonTokenFile(stateRoot, "yoyodyne", "mason")

	lines, problems := dashboardPeople(context.Background(), server, boundByFile(), stores)
	said := strings.Join(lines, "\n")
	if len(problems) != 0 {
		t.Fatalf("problems = %q, want none", problems)
	}
	if !strings.Contains(said, "the harness created it at "+file) {
		t.Fatalf("lines do not say where the file is: %q", said)
	}
	if !strings.Contains(said, "mason approves, declines, answers, asks, and judges from the page with their own token, read from the file "+file) {
		t.Fatalf("lines = %q", said)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("permissions = %o, want 600", perm)
	}
	contents, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimSpace(string(contents))
	if len(token) != 64 || strings.Contains(said, token) {
		t.Fatalf("token of %d characters, or printed in %q", len(token), said)
	}

	// Read again, the file it made is the one read and is not made again.
	again, _ := dashboardPeople(context.Background(), server, boundByFile(), stores)
	if strings.Contains(strings.Join(again, "\n"), "the harness created it") {
		t.Fatalf("created again: %q", again)
	}
	after, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, contents) {
		t.Fatal("the token file it created was rewritten on the next read")
	}
}

// A token file that is there is left byte for byte as it is, whatever it
// holds: one the operator stored is never replaced or rotated, and one that
// holds nothing usable is refused for that rather than overwritten.
func TestTheDashboardLeavesAnExistingOperatorTokenFileAsItIs(t *testing.T) {
	t.Parallel()
	for name, contents := range map[string][]byte{
		"a usable token":    []byte(strings.Repeat("9f", 32) + "\n"),
		"a file left empty": {},
		"two lines":         []byte("one\ntwo\n"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stateRoot := t.TempDir()
			stores := dashboard.TokenStores{Platform: "linux", StateRoot: stateRoot}
			file := dashboard.PersonTokenFile(stateRoot, "yoyodyne", "mason")
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, contents, 0o640); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			server, err := dashboard.New("yoyodyne", stubDashboardReader{})
			if err != nil {
				t.Fatal(err)
			}
			lines, _ := dashboardPeople(context.Background(), server, boundByFile(), stores)
			if strings.Contains(strings.Join(lines, "\n"), "the harness created it") {
				t.Fatalf("said it created a file that was there: %q", lines)
			}
			after, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, contents) {
				t.Fatalf("the file now holds %q, want %q unchanged", after, contents)
			}
			info, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode() != before.Mode() || !info.ModTime().Equal(before.ModTime()) || !os.SameFile(info, before) {
				t.Fatal("the existing file was replaced or its mode changed")
			}
		})
	}
}

// A person's token an earlier build kept in the product's state directory,
// which every session the harness starts can read, is moved into the services
// folder, which none can, and is still the token that signs that person in: the
// browser that holds it is asked for nothing new, and no copy is left behind.
func TestAnOperatorTokenKeptWhereSessionsCouldReadItIsMovedAndStillAccepted(t *testing.T) {
	t.Parallel()
	stateRoot := t.TempDir()
	stores := dashboard.TokenStores{Platform: "linux", StateRoot: stateRoot}
	server, err := dashboard.New("yoyodyne", stubDashboardReader{})
	if err != nil {
		t.Fatal(err)
	}
	held := strings.Repeat("ab", 32)
	legacy := runstate.LegacyDashboardSecret(stateRoot, "yoyodyne", dashboard.PersonTokenFileName("mason"))
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte(held+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	lines, problems := dashboardPeople(context.Background(), server, boundByFile(), stores)
	said := strings.Join(lines, "\n")
	if len(problems) != 0 || strings.Contains(said, "the harness created it") || strings.Contains(said, held) {
		t.Fatalf("problems %q, lines %q", problems, said)
	}
	file := dashboard.PersonTokenFile(stateRoot, "yoyodyne", "mason")
	if !strings.HasPrefix(file, filepath.Join(stateRoot, execution.ServicesDirectoryName)+string(filepath.Separator)) {
		t.Fatalf("the person's token file %s is not under the services folder", file)
	}
	if contents, err := os.ReadFile(file); err != nil || strings.TrimSpace(string(contents)) != held {
		t.Fatalf("the moved token = %q, %v", contents, err)
	}
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		t.Fatalf("the token is still where every session can read it: %v", err)
	}
	// The token the browser holds is still that person, at the dashboard.
	if _, err := server.Listen(0); err != nil {
		t.Skipf("this environment grants no listener: %v", err)
	}
	served := make(chan struct{})
	ctx, stop := context.WithCancel(context.Background())
	go func() { defer close(served); _ = server.Serve(ctx) }()
	t.Cleanup(func() { stop(); <-served })
	request := httptest.NewRequest(http.MethodGet, server.URL()+"api/session", nil)
	request.Header.Set("Authorization", "Bearer "+held)
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"name":"mason"`) {
		t.Fatalf("the token the browser holds: %d %s, want it to sign in as mason", recorder.Code, recorder.Body.String())
	}
}
