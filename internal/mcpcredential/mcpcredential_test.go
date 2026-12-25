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
	"github.com/mason-bryant/yoyodyne/internal/runstate"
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
	if want := filepath.Join(root, "services", "secrets", "yoyo-mcp.acme.tickets"); derived != want {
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
	if got := Remedy(root, product, "tickets", keychainOnly); got != "(umask 077 && mkdir -p /state/services/secrets && cat > /state/services/secrets/yoyo-mcp.acme.tickets)" {
		t.Errorf("Remedy() for the keychain = %q", got)
	}
	if got := Remedy(root, product, "tickets", fileServer()); !strings.Contains(got, File(root, product, "tickets")) || !strings.Contains(got, "umask 077") {
		t.Errorf("Remedy() for a file = %q", got)
	}
}

// A `file` credential an earlier build kept as <server>.token in the product's
// MCP directory, where every session can read it, is not read from there: the
// read names the start that moves it, and the move writes the file in the
// services folder, reads it back, and only then removes the old one.
func TestALegacyCredentialFileIsMovedIntoTheServicesFolder(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	stores := Stores{StateRoot: root, Product: product}
	legacy := LegacyFile(root, product, "tickets")
	writeCredential(t, legacy, "legacy-secret\n", 0o600)

	_, err := stores.Read(context.Background(), "tickets", fileServer())
	if !errors.Is(err, ErrMissing) || !strings.Contains(err.Error(), "yoyo start") || strings.Contains(err.Error(), "legacy-secret") {
		t.Fatalf("Read() of a credential still in the old place = %v, want it refused naming the start that moves it", err)
	}

	moved, err := MoveLegacyFile(context.Background(), root, product, "tickets")
	if err != nil || !moved {
		t.Fatalf("MoveLegacyFile() = %t, %v; want it moved", moved, err)
	}
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		t.Fatalf("the old file is still there after the move: %v", err)
	}
	info, err := os.Stat(File(root, product, "tickets"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the moved credential is %v, %v; want a file readable by its owner alone", info, err)
	}
	if value, err := stores.Read(context.Background(), "tickets", fileServer()); err != nil || value != "legacy-secret" {
		t.Fatalf("Read() after the move = %q, %v", value, err)
	}
	if again, err := MoveLegacyFile(context.Background(), root, product, "tickets"); again || err != nil {
		t.Fatalf("a second move = %t, %v; want nothing to move", again, err)
	}
}

// An old credential file others can read is left where it is and the reason
// returned, and one whose value differs from what the services folder already
// holds is left for its owner to compare.
func TestALegacyCredentialFileThatIsUnsafeOrDiffersIsLeftWhereItIs(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	legacy := LegacyFile(root, product, "tickets")
	writeCredential(t, legacy, "legacy-secret\n", 0o644)
	if moved, err := MoveLegacyFile(context.Background(), root, product, "tickets"); moved || err == nil || !strings.Contains(err.Error(), "readable by other users") {
		t.Fatalf("MoveLegacyFile() of a file others can read = %t, %v; want it left with the reason", moved, err)
	}
	if _, err := os.Lstat(legacy); err != nil {
		t.Fatalf("the refused old file was not left as it is: %v", err)
	}

	writeCredential(t, legacy, "legacy-secret\n", 0o600)
	secrets, err := runstate.NewHarnessSecrets(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := secrets.Write(KeychainItem(product, "tickets"), "newer-secret"); err != nil {
		t.Fatal(err)
	}
	if moved, err := MoveLegacyFile(context.Background(), root, product, "tickets"); moved || err == nil || !strings.Contains(err.Error(), "different credential") {
		t.Fatalf("MoveLegacyFile() over a different stored value = %t, %v; want it left", moved, err)
	}
	if _, err := os.Lstat(legacy); err != nil {
		t.Fatalf("an old file holding a different value was removed: %v", err)
	}
	if value, _ := secrets.Secret(context.Background(), KeychainItem(product, "tickets")); value != "newer-secret" {
		t.Fatalf("the stored credential was overwritten with the old one: %q", value)
	}
}

// A local server's own folder is in the services folder, and one an earlier
// build kept in the product's MCP directory, where every session can read it,
// is moved there whole, its login files with it.
func TestALegacyServerFolderIsMovedIntoTheServicesFolder(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if want := filepath.Join(root, "services", "mcp", "acme", "mail"); ServerDirectory(root, product, "mail") != want {
		t.Fatalf("ServerDirectory() = %s, want %s", ServerDirectory(root, product, "mail"), want)
	}
	legacy := LegacyServerDirectory(root, product, "mail")
	writeCredential(t, filepath.Join(legacy, "login.json"), `{"refresh_token":"not-real"}`, 0o600)
	if err := os.Chmod(legacy, 0o700); err != nil {
		t.Fatal(err)
	}

	moved, err := MoveLegacyServerDirectory(root, product, "mail")
	if err != nil || !moved {
		t.Fatalf("MoveLegacyServerDirectory() = %t, %v; want it moved", moved, err)
	}
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		t.Fatalf("the old folder is still there: %v", err)
	}
	content, err := os.ReadFile(filepath.Join(ServerDirectory(root, product, "mail"), "login.json"))
	if err != nil || !strings.Contains(string(content), "not-real") {
		t.Fatalf("the login file did not move with its folder: %q, %v", content, err)
	}
	for _, folder := range []string{filepath.Join(root, "services", "mcp"), filepath.Join(root, "services", "mcp", "acme")} {
		if info, err := os.Stat(folder); err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("%s is %v, %v; want it open to its owner alone", folder, info, err)
		}
	}
	if len(LegacyLeftovers(root, product)) != 0 {
		t.Fatalf("leftovers after the move: %v", LegacyLeftovers(root, product))
	}
	if again, err := MoveLegacyServerDirectory(root, product, "mail"); again || err != nil {
		t.Fatalf("a second move = %t, %v; want nothing to move", again, err)
	}
}

// An old server folder that others can open, or whose new place already holds
// files, is left where it is with the reason, and named as left over.
func TestALegacyServerFolderThatIsUnsafeOrAlreadyReplacedIsLeft(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	legacy := LegacyServerDirectory(root, product, "mail")
	writeCredential(t, filepath.Join(legacy, "login.json"), "old", 0o600)
	if err := os.Chmod(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if moved, err := MoveLegacyServerDirectory(root, product, "mail"); moved || err == nil || !strings.Contains(err.Error(), "open to other users") {
		t.Fatalf("MoveLegacyServerDirectory() of a folder others can open = %t, %v; want it left with the reason", moved, err)
	}
	if left := LegacyLeftovers(root, product); len(left) != 1 || left[0] != legacy {
		t.Fatalf("LegacyLeftovers() = %v, want the old folder named", left)
	}

	if err := os.Chmod(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	writeCredential(t, filepath.Join(ServerDirectory(root, product, "mail"), "login.json"), "new", 0o600)
	if moved, err := MoveLegacyServerDirectory(root, product, "mail"); moved || err == nil || !strings.Contains(err.Error(), "already holds files") {
		t.Fatalf("MoveLegacyServerDirectory() over a folder in use = %t, %v; want it left", moved, err)
	}
	if content, _ := os.ReadFile(filepath.Join(ServerDirectory(root, product, "mail"), "login.json")); string(content) != "new" {
		t.Fatalf("the folder in use was replaced: %q", content)
	}
}
