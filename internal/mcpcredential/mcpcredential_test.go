package mcpcredential

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
)

const product = domain.ProductID("acme")

func fileServer() config.MCPServer {
	return config.MCPServer{URL: "https://mcp.example.com/", Credential: config.MCPCredentialFile, Tools: map[string]config.MCPToolClass{"list": config.MCPRead}}
}

func writeCredential(t *testing.T, path, value string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// A file credential is read from the one path the server's name derives, and
// from nowhere else: not a file elsewhere holding a credential, not a link at
// the derived path pointing at one, not a file other users can read, and not a
// path a server name could climb out of.
func TestAFileCredentialIsReadOnlyFromThePathTheServerNameDerives(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	stores := Stores{StateRoot: root, Product: product}
	derived := File(root, product, "tickets")
	if want := filepath.Join(root, "services", "mcp-acme", "tickets.token"); derived != want {
		t.Fatalf("File() = %s, want %s", derived, want)
	}

	// Nothing at the derived path: a credential stored anywhere else is not read.
	elsewhere := filepath.Join(root, "elsewhere", "tickets.token")
	writeCredential(t, elsewhere, "secret-elsewhere\n", 0o600)
	if _, err := stores.Read(context.Background(), "tickets", fileServer()); !errors.Is(err, ErrMissing) {
		t.Fatalf("Read() with no file at the derived path = %v, want ErrMissing", err)
	}

	// A link at the derived path pointing at that file is refused, not followed.
	if err := os.MkdirAll(filepath.Dir(derived), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, derived); err != nil {
		t.Fatal(err)
	}
	if value, err := stores.Read(context.Background(), "tickets", fileServer()); !errors.Is(err, ErrMissing) || value != "" {
		t.Fatalf("Read() through a link = %q, %v; want it refused", value, err)
	}
	if err := os.Remove(derived); err != nil {
		t.Fatal(err)
	}

	// A file other users can read is refused, naming the chmod that fixes it.
	writeCredential(t, derived, "secret-derived\n", 0o644)
	if _, err := stores.Read(context.Background(), "tickets", fileServer()); !errors.Is(err, ErrMissing) || !strings.Contains(err.Error(), "chmod 600") {
		t.Fatalf("Read() of a file others can read = %v, want it refused naming chmod 600", err)
	}

	// The file at the derived path, readable by its owner alone, is the credential.
	writeCredential(t, derived, "secret-derived\n", 0o600)
	value, err := stores.Read(context.Background(), "tickets", fileServer())
	if err != nil || value != "secret-derived" {
		t.Fatalf("Read() = %q, %v; want the derived file's credential", value, err)
	}

	// A server name that could carry a separator derives nothing.
	for _, name := range []string{"../elsewhere/tickets", "tickets/../../x", ""} {
		if _, err := stores.Read(context.Background(), name, fileServer()); !errors.Is(err, ErrMissing) {
			t.Errorf("Read(%q) = %v, want it refused", name, err)
		}
	}
}

// Every error a read returns names the server and the store and never the value.
func TestACredentialReadNeverPutsTheValueInAnError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	stores := Stores{StateRoot: root, Product: product}
	derived := File(root, product, "tickets")
	writeCredential(t, derived, "line-one-secret\nline-two-secret\n", 0o600)
	_, err := stores.Read(context.Background(), "tickets", fileServer())
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("Read() of a two-line file = %v, want it refused without the value", err)
	}
}

type keychain map[string]string

func (k keychain) Secret(_ context.Context, name string) (string, error) {
	if value, ok := k[name]; ok {
		return value, nil
	}
	return "", errors.New("not found")
}

// A keychain credential is read from the item the product and server derive.
func TestAKeychainCredentialIsReadFromTheDerivedItem(t *testing.T) {
	t.Parallel()
	server := config.MCPServer{URL: "https://mcp.example.com/", Credential: config.MCPCredentialKeychain}
	stores := Stores{Keychain: keychain{"yoyo-mcp.acme.tickets": "kept\n", "yoyo-mcp.other.tickets": "not-ours"}, Product: product}
	if value, err := stores.Read(context.Background(), "tickets", server); err != nil || value != "kept" {
		t.Fatalf("Read() = %q, %v; want the derived item's credential", value, err)
	}
	if _, err := stores.Read(context.Background(), "mail", server); !errors.Is(err, ErrMissing) || !strings.Contains(err.Error(), "yoyo-mcp.acme.mail") {
		t.Fatalf("Read() of an item not stored = %v, want ErrMissing naming the item", err)
	}
	if _, err := (Stores{Product: product}).Read(context.Background(), "tickets", server); !errors.Is(err, ErrMissing) {
		t.Fatalf("Read() with no keychain = %v, want ErrMissing", err)
	}
}

// A remote server's redirect to another host is not followed, so the
// credential a request carries never reaches it; a redirect on the same host is
// followed with the credential, up to the bound.
func TestACredentialIsSentToNoOtherHostOnARedirect(t *testing.T) {
	t.Parallel()
	var stranger atomic.Int32
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stranger.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer other.Close()

	var sawCredential atomic.Int32
	hops := 0
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer kept" {
			sawCredential.Add(1)
		}
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other.URL+"/landed", http.StatusTemporaryRedirect)
		case "/near":
			http.Redirect(w, r, "/landed", http.StatusTemporaryRedirect)
		case "/loop":
			hops++
			http.Redirect(w, r, "/loop", http.StatusTemporaryRedirect)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer origin.Close()

	client := origin.Client()
	client.CheckRedirect = CheckRedirect
	ask := func(path string) (*http.Response, error) {
		request, err := http.NewRequest(http.MethodPost, origin.URL+path, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer kept")
		return client.Do(request)
	}

	if response, err := ask("/away"); err == nil || !errors.Is(err, ErrRedirectRefused) {
		if response != nil {
			response.Body.Close()
		}
		t.Fatalf("a redirect to another host = %v, want ErrRedirectRefused", err)
	}
	if got := stranger.Load(); got != 0 {
		t.Fatalf("the other host was sent %d requests, want none", got)
	}

	before := sawCredential.Load()
	response, err := ask("/near")
	if err != nil {
		t.Fatalf("a redirect on the same host = %v, want it followed", err)
	}
	response.Body.Close()
	if got := sawCredential.Load() - before; got != 2 {
		t.Fatalf("the same host saw the credential %d times across the redirect, want 2", got)
	}

	if response, err := ask("/loop"); !errors.Is(err, ErrRedirectRefused) {
		if response != nil {
			response.Body.Close()
		}
		t.Fatalf("an endless redirect = %v, want ErrRedirectRefused", err)
	}
	if hops != config.MCPMaxRedirects+1 {
		t.Fatalf("the server was asked %d times on the loop, want %d", hops, config.MCPMaxRedirects+1)
	}
}

// The remedy for a missing credential is the declared login where there is
// one, and otherwise the command that stores it.
func TestTheRemedyIsTheLoginOrTheStoreCommand(t *testing.T) {
	t.Parallel()
	root := "/state"
	withLogin := config.MCPServer{Command: []string{"mail-mcp"}, Login: []string{"mail-mcp", "login"}, Credential: config.MCPCredentialKeychain, CredentialEnv: "MAIL_TOKEN"}
	if got := Remedy(root, product, "mail", withLogin); got != "yoyo mcp login mail" {
		t.Errorf("Remedy() with a login = %q", got)
	}
	keychainOnly := config.MCPServer{URL: "https://x.example/", Credential: config.MCPCredentialKeychain}
	if got := Remedy(root, product, "tickets", keychainOnly); got != "security add-generic-password -s yoyo-mcp.acme.tickets -a yoyo -w" {
		t.Errorf("Remedy() for the keychain = %q", got)
	}
	if got := Remedy(root, product, "tickets", fileServer()); !strings.Contains(got, File(root, product, "tickets")) || !strings.HasPrefix(got, "(umask 077 && mkdir -p ") {
		t.Errorf("Remedy() for a file = %q", got)
	}
}

// stateRoot is a state directory with its links resolved, as the harness's is.
func stateRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// A file credential is kept in the product's own folder under the harness's
// services folder, the folder every session the harness starts is refused, and
// not in the product's state directory, which every session can read.
func TestAFileCredentialIsKeptInTheServicesFolder(t *testing.T) {
	t.Parallel()
	root := stateRoot(t)
	file := File(root, product, "tickets")
	denied, err := execution.ServicesDirectoryDenied(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(file, denied+string(filepath.Separator)) {
		t.Errorf("File() = %s, which is not in the folder sessions are refused, %s", file, denied)
	}
	if productDirectory := home.ProductDirectory(root, string(product)); strings.HasPrefix(file, productDirectory+string(filepath.Separator)) {
		t.Errorf("File() = %s, which is in the product's state directory %s", file, productDirectory)
	}
	if legacy := LegacyFile(root, product, "tickets"); legacy != filepath.Join(Directory(root, product), "tickets.token") {
		t.Errorf("LegacyFile() = %s, want the earlier build's place in the MCP directory", legacy)
	}
}

// A credential an earlier build kept in the product's MCP directory is moved
// into the services folder the first time it is read: the read gets it, the
// new file and both folders are open to their owner alone, and nothing is left
// at the old place. The next read finds it where it now is.
func TestACredentialAtTheOldPlaceIsMovedOnItsFirstRead(t *testing.T) {
	t.Parallel()
	root := stateRoot(t)
	stores := Stores{StateRoot: root, Product: product}
	legacy := LegacyFile(root, product, "tickets")
	writeCredential(t, legacy, "secret-moved\n", 0o600)

	for read := 1; read <= 2; read++ {
		value, err := stores.Read(context.Background(), "tickets", fileServer())
		if err != nil || value != "secret-moved" {
			t.Fatalf("read %d: Read() = %q, %v; want the moved credential", read, value, err)
		}
	}
	if _, err := os.Lstat(legacy); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the old file %s is still there (%v), want nothing left at the old place", legacy, err)
	}
	moved := File(root, product, "tickets")
	for path, want := range map[string]os.FileMode{
		filepath.Join(root, "services"):    0o700,
		CredentialDirectory(root, product): 0o700,
		moved:                              0o600,
	} {
		info, err := os.Lstat(path)
		if err != nil || info.Mode().Perm() != want || info.Mode()&os.ModeSymlink != 0 {
			t.Errorf("%s = %v, %v; want mode %04o", path, info, err, want)
		}
	}
	if content, err := os.ReadFile(moved); err != nil || string(content) != "secret-moved\n" {
		t.Errorf("the moved file holds %q, %v; want what the old one held", content, err)
	}
}

// Where the services folder already holds a credential, it is the one read and
// it is never replaced; the old file, which sessions could read, is removed.
func TestACredentialAlreadyMovedIsKeptAndTheOldCopyRemoved(t *testing.T) {
	t.Parallel()
	root := stateRoot(t)
	stores := Stores{StateRoot: root, Product: product}
	writeCredential(t, File(root, product, "tickets"), "secret-current\n", 0o600)
	legacy := LegacyFile(root, product, "tickets")
	writeCredential(t, legacy, "secret-old\n", 0o600)
	value, err := stores.Read(context.Background(), "tickets", fileServer())
	if err != nil || value != "secret-current" {
		t.Fatalf("Read() = %q, %v; want the credential already in the services folder", value, err)
	}
	if _, err := os.Lstat(legacy); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the old file %s is still there (%v), want it removed", legacy, err)
	}
}

// An old file that is a link, or that other users could read, is not moved or
// repaired: the read is refused naming both places, the old file is left as it
// is, and nothing is written to the services folder.
func TestAnUnsafeOldCredentialIsRefusedAndLeftWhereItIs(t *testing.T) {
	t.Parallel()
	for name, plant := range map[string]func(t *testing.T, legacy string){
		"readable by others": func(t *testing.T, legacy string) { writeCredential(t, legacy, "secret-open\n", 0o644) },
		"a link": func(t *testing.T, legacy string) {
			elsewhere := filepath.Join(t.TempDir(), "elsewhere.token")
			writeCredential(t, elsewhere, "secret-elsewhere\n", 0o600)
			if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(elsewhere, legacy); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := stateRoot(t)
			legacy := LegacyFile(root, product, "tickets")
			plant(t, legacy)
			value, err := Stores{StateRoot: root, Product: product}.Read(context.Background(), "tickets", fileServer())
			if !errors.Is(err, ErrMissing) || value != "" || !strings.Contains(err.Error(), legacy) || !strings.Contains(err.Error(), File(root, product, "tickets")) || strings.Contains(err.Error(), "secret") {
				t.Fatalf("Read() = %q, %v; want it refused naming both places and not the value", value, err)
			}
			if _, err := os.Lstat(legacy); err != nil {
				t.Errorf("the old file was not left where it is: %v", err)
			}
			if _, err := os.Lstat(File(root, product, "tickets")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("a credential was written to the services folder (%v), want nothing", err)
			}
		})
	}
}

// A credential folder other users may open, or a link in its place, is not
// read from.
func TestACredentialIsNotReadFromAFolderOthersCanOpen(t *testing.T) {
	t.Parallel()
	root := stateRoot(t)
	stores := Stores{StateRoot: root, Product: product}
	writeCredential(t, File(root, product, "tickets"), "secret-kept\n", 0o600)
	folder := CredentialDirectory(root, product)
	if err := os.Chmod(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := stores.Read(context.Background(), "tickets", fileServer()); !errors.Is(err, ErrMissing) || !strings.Contains(err.Error(), folder) {
		t.Fatalf("Read() from a folder others can open = %v, want it refused naming the folder", err)
	}
	if err := os.Chmod(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(root, "moved")
	if err := os.Rename(folder, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, folder); err != nil {
		t.Fatal(err)
	}
	if value, err := stores.Read(context.Background(), "tickets", fileServer()); !errors.Is(err, ErrMissing) || value != "" {
		t.Fatalf("Read() through a linked folder = %q, %v; want it refused", value, err)
	}
}
