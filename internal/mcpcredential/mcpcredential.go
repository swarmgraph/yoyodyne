// Package mcpcredential is where an MCP server's credential and its own login
// live on this machine, named once and read from there
// (docs/designs/mcp-tools-through-the-harness.md, section 1).
//
// A project names the store a server's credential is kept in — `keychain` or
// `file` — and never a path. Both are files readable by their owner alone:
// `keychain` is the name earlier builds used for the login keychain, and is
// now the credential's file in the services folder under the name its keychain
// entry had (runstate.HarnessSecrets), and `file` names that same file. Earlier
// builds kept a `file` credential as `<server>.token` in the product's MCP
// directory, which every session can read; the product's start moves it into
// the services folder (MoveLegacyFile). Every name a store uses is derived here from the
// product and the server's name alone, so no line of configuration can point
// the harness at another file on the machine and have it sent to a server. The
// diagnosis that says a credential is missing and the code that reads it look
// in the same place and name the same remedy, by construction, as the
// dashboard's token does.
//
// Nothing here speaks MCP; internal/mcpcall is the only package that will. What
// this package also holds is the one rule about where a credential may travel:
// a remote server's redirects stay on its own host, so a credential is never
// sent anywhere else.
package mcpcredential

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// KeychainAccount is the keychain account earlier builds stored every
// credential under, the one the Slack pair and the dashboard token used.
const KeychainAccount = "yoyo"

// DirectoryName is the directory under the product's state directory that
// holds every server's credential file and every local server's own folder.
const DirectoryName = "mcp"

// KeychainItem names one server's credential for the `keychain` store: the
// name its keychain entry had, and its file's name in the services folder now.
// It carries the product, so a sibling project's server of the same name
// cannot stand in for it.
func KeychainItem(productID domain.ProductID, server string) string {
	return "yoyo-mcp." + string(productID) + "." + server
}

// Directory is the product's MCP directory under a state root, where earlier
// builds kept every server's credential file and own folder. Nothing is kept
// there any longer: the start moves what it holds into the services folder,
// and `yoyo doctor` names anything left (LegacyLeftovers).
func Directory(stateRoot string, productID domain.ProductID) string {
	return filepath.Join(home.ProductDirectory(stateRoot, string(productID)), DirectoryName)
}

// File is where one server's stored credential lives, whichever store its
// declaration names: its file in the services folder, which every session the
// harness starts is refused, readable by its owner alone. It is the only path a
// credential is ever read from.
func File(stateRoot string, productID domain.ProductID, server string) string {
	return runstate.HarnessSecretFile(stateRoot, KeychainItem(productID, server))
}

// LegacyFile is where earlier builds kept a `file` credential: `<server>.token`
// in the product's MCP directory, under the product's state directory, which
// every session can read. Nothing is read from it; MoveLegacyFile moves it.
func LegacyFile(stateRoot string, productID domain.ProductID, server string) string {
	return filepath.Join(Directory(stateRoot, productID), server+".token")
}

// ServerDirectoryWithin is a local server's own folder, relative to the state
// root: its working directory and its home, where it keeps the login files it
// writes for itself. It is `services/mcp/<product>/<server>/`, in the services
// folder every session the harness starts is refused, made readable by its
// owner alone, so no agent can read a refresh token the server keeps there.
func ServerDirectoryWithin(stateRoot string, productID domain.ProductID, server string) string {
	return path.Join(execution.ServicesDirectoryName, DirectoryName, string(productID), server)
}

// ServerDirectory is that folder as an absolute path.
func ServerDirectory(stateRoot string, productID domain.ProductID, server string) string {
	return filepath.Join(filepath.Clean(stateRoot), filepath.FromSlash(ServerDirectoryWithin(stateRoot, productID, server)))
}

// LegacyServerDirectoryWithin is where earlier builds kept a local server's own
// folder, relative to the state root: `<server>/` in the product's MCP
// directory, which every session can read. Nothing is kept there any longer;
// MoveLegacyServerDirectory moves it.
func LegacyServerDirectoryWithin(stateRoot string, productID domain.ProductID, server string) string {
	return path.Join(home.ProductDirectoryWithin(stateRoot, string(productID)), DirectoryName, server)
}

// LegacyServerDirectory is that folder as an absolute path.
func LegacyServerDirectory(stateRoot string, productID domain.ProductID, server string) string {
	return filepath.Join(Directory(stateRoot, productID), server)
}

// MoveLegacyServerDirectory moves a local server's own folder an earlier build
// kept in the product's MCP directory into its place in the services folder,
// and reports whether it moved one. The move is one rename within the state
// directory, so it is made whole or not at all, and the folder is looked at in
// its new place before the move is counted. An old folder that is a link, is
// not a folder, is another user's, or is open to anybody else is left as it
// is and the reason returned: a folder others could open may already have been
// read. Where the new place already holds something, the old folder is left
// for its owner to compare; an empty new folder, as a start of the server made
// before the move, is replaced. It runs as the product starts, outside any
// session, and is safe to run again.
func MoveLegacyServerDirectory(stateRoot string, productID domain.ProductID, server string) (bool, error) {
	if err := domain.ValidateIdentifier("mcp server name", server); err != nil {
		return false, err
	}
	legacy := LegacyServerDirectory(stateRoot, productID, server)
	info, err := os.Lstat(legacy)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("%s could not be looked at: %v", legacy, err)
	case info.Mode()&fs.ModeSymlink != 0:
		return false, fmt.Errorf("%s is a link, so it is left as it is", legacy)
	case !info.IsDir():
		return false, fmt.Errorf("%s is not a folder, so it is left as it is", legacy)
	case !ownedByThisUser(info):
		return false, fmt.Errorf("%s is owned by another user, so it is left as it is", legacy)
	case info.Mode().Perm()&0o077 != 0:
		return false, fmt.Errorf("%s is mode %04o, open to other users on this machine, so it is left as it is rather than moved; what it holds may already have been read", legacy, info.Mode().Perm())
	}
	root, err := repowrite.NewRoot(stateRoot)
	if err != nil {
		return false, err
	}
	target := ServerDirectoryWithin(stateRoot, productID, server)
	if entries, err := os.ReadDir(ServerDirectory(stateRoot, productID, server)); err == nil {
		if len(entries) > 0 {
			return false, fmt.Errorf("%s already holds files, which are the ones the server uses; compare the two and remove %s yourself once you know which is right", ServerDirectory(stateRoot, productID, server), legacy)
		}
		if _, err := root.RemoveDirectory(target); err != nil {
			return false, err
		}
	}
	if _, err := root.MakeDirectory(path.Dir(target), 0o700); err != nil {
		return false, err
	}
	moved, err := repowrite.Move(root, LegacyServerDirectoryWithin(stateRoot, productID, server), root, target, 0o700)
	if err != nil {
		return false, fmt.Errorf("%s could not be moved, so it is left and the move is tried again at the next start: %v", legacy, err)
	}
	if info, err := os.Lstat(moved); err != nil || !info.IsDir() {
		return false, fmt.Errorf("%s was moved to %s and is not there now: %v", legacy, moved, err)
	}
	return true, nil
}

// LegacyLeftovers names what is still in the product's MCP directory, where
// earlier builds kept every server's credential and own folder and every
// session can read it, so a diagnosis can name it. It names and never reads.
func LegacyLeftovers(stateRoot string, productID domain.ProductID) []string {
	entries, err := os.ReadDir(Directory(stateRoot, productID))
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, filepath.Join(Directory(stateRoot, productID), entry.Name()))
	}
	return names
}

// KeychainStoreCommand stores one server's credential for the `keychain`
// store, in its file in the services folder: the credential is pasted at the
// terminal and ended with Control-D, so it never reaches a shell history.
func KeychainStoreCommand(stateRoot string, productID domain.ProductID, server string) string {
	return runstate.HarnessSecretStoreCommand(stateRoot, KeychainItem(productID, server))
}

// LoginCommand is the command that logs a server in on this machine.
func LoginCommand(server string) string {
	return "yoyo mcp login " + server
}

// Remedy is the one command to run for a server whose credential is not
// stored: its declared login where it has one, and otherwise the command that
// stores the credential in the store it names.
func Remedy(stateRoot string, productID domain.ProductID, server string, declared config.MCPServer) string {
	if len(declared.Login) > 0 {
		return LoginCommand(server)
	}
	return KeychainStoreCommand(stateRoot, productID, server)
}

// SecretReader produces one stored secret by name. runstate.SecretFiles, which
// reads its file in the services folder, is the one the harness has; a test
// supplies its own.
type SecretReader interface {
	Secret(ctx context.Context, name string) (string, error)
}

// Stores is where a credential is read from.
type Stores struct {
	// Keychain reads the secret the `keychain` store names, from its file in
	// the services folder. Where it is nil the keychain store is refused.
	Keychain SecretReader
	// StateRoot is the root the credential files live under.
	StateRoot string
	// Product is the product the servers are declared for.
	Product domain.ProductID
}

// ErrMissing is a credential the store would not produce: never stored, stored
// empty, or kept somewhere the harness will not read it from. The error that
// wraps it names the server and the store and never the value.
var ErrMissing = errors.New("the MCP server's credential is not stored")

// maxCredentialBytes bounds a credential file, so a file that is not one is
// refused rather than read whole.
const maxCredentialBytes = 64 << 10

// Read produces the credential the server's declaration names, from the store
// it names, under the name derived from the server's name. A server naming no
// store has no credential, and asking for one is refused.
func (s Stores) Read(ctx context.Context, server string, declared config.MCPServer) (string, error) {
	if err := domain.ValidateIdentifier("mcp server name", server); err != nil {
		return "", fmt.Errorf("%w: %v", ErrMissing, err)
	}
	switch declared.Credential {
	case config.MCPCredentialKeychain:
		return s.readKeychain(ctx, server)
	case config.MCPCredentialFile:
		return s.readFile(ctx, server)
	}
	return "", fmt.Errorf("%w: mcp server %q names no credential store", ErrMissing, server)
}

func (s Stores) readKeychain(ctx context.Context, server string) (string, error) {
	item := KeychainItem(s.Product, server)
	if s.Keychain == nil {
		return "", fmt.Errorf("%w: mcp server %q keeps its credential in the keychain store, which nothing here reads; name the file store instead", ErrMissing, server)
	}
	value, err := s.Keychain.Secret(ctx, item)
	if err != nil {
		return "", fmt.Errorf("%w: mcp server %q keeps its credential in the file %s in the services folder, which could not be read (%v)",
			ErrMissing, server, runstate.HarnessSecretFile(s.StateRoot, item), err)
	}
	return oneLine(server, value)
}

// readFile reads a `file` credential from its file in the services folder,
// held to the checks every secret file is (runstate.HarnessSecrets): no link,
// a plain file, its owner's, and readable by nobody else. A credential still in
// the place earlier builds kept it is not read from there, because every
// session can read that place; the refusal names the start that moves it.
func (s Stores) readFile(ctx context.Context, server string) (string, error) {
	file := File(s.StateRoot, s.Product, server)
	legacy := LegacyFile(s.StateRoot, s.Product, server)
	if _, err := os.Lstat(file); errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(legacy); err == nil {
			return "", fmt.Errorf("%w: the credential for mcp server %q is still in %s, where earlier builds kept it and every session can read it; the product's next start (yoyo start) moves it into %s", ErrMissing, server, legacy, file)
		}
	}
	value, err := (runstate.SecretFiles{Root: s.StateRoot}).Secret(ctx, KeychainItem(s.Product, server))
	if err != nil {
		return "", fmt.Errorf("%w: mcp server %q: %v", ErrMissing, server, err)
	}
	return oneLine(server, value)
}

// MoveLegacyFile moves a `file` credential an earlier build kept in the
// product's MCP directory into its file in the services folder, and reports
// whether it moved one. It writes the new file, reads it back, and only then
// removes the old one, so a stop between the two leaves the credential in
// both rather than in neither. An old file that is a link, is not a plain file,
// is another user's, or is readable beyond its owner is left as it is and the
// reason returned. Where the services folder already holds the credential, the
// old file is removed only if it holds the same value. It runs as the product
// starts, outside any session, and is safe to run again.
func MoveLegacyFile(ctx context.Context, stateRoot string, productID domain.ProductID, server string) (bool, error) {
	if err := domain.ValidateIdentifier("mcp server name", server); err != nil {
		return false, err
	}
	directory := Directory(stateRoot, productID)
	legacy := LegacyFile(stateRoot, productID, server)
	if _, err := os.Lstat(legacy); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	value, err := readLegacy(directory, legacy)
	if err != nil {
		return false, err
	}
	secrets, err := runstate.NewHarnessSecrets(stateRoot)
	if err != nil {
		return false, err
	}
	name := KeychainItem(productID, server)
	if held, err := secrets.Secret(ctx, name); err == nil {
		if held != value {
			return false, fmt.Errorf("%s already holds a different credential, which is the one the harness reads; compare the two and remove %s yourself once you know which is right", secrets.Path(name), legacy)
		}
	} else {
		if err := secrets.Write(name, value); err != nil {
			return false, fmt.Errorf("its new file could not be written (%v), so %s is left and the move is tried again at the next start", err, legacy)
		}
		if back, err := secrets.Secret(ctx, name); err != nil || back != value {
			return false, fmt.Errorf("its new file %s did not read back holding the credential, so %s is left and the move is tried again at the next start", secrets.Path(name), legacy)
		}
	}
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return false, fmt.Errorf("%s holds the credential and %s could not be removed: %v", secrets.Path(name), legacy, err)
	}
	folder, err := repowrite.OpenPinnedRoot(resolved)
	if err != nil {
		return false, fmt.Errorf("%s holds the credential and %s could not be removed: %v", secrets.Path(name), legacy, err)
	}
	defer folder.Close()
	if err := folder.Remove(filepath.Base(legacy)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("%s holds the credential and %s could not be removed: %v", secrets.Path(name), legacy, err)
	}
	return true, folder.Sync()
}

// readLegacy reads the old credential file under the checks a secret file is
// held to. The file is opened without following a final symbolic link, and its
// folder must be a folder rather than a link.
func readLegacy(directory, file string) (string, error) {
	info, err := os.Lstat(directory)
	switch {
	case err != nil:
		return "", fmt.Errorf("the folder %s could not be read: %v", directory, err)
	case !info.IsDir():
		return "", fmt.Errorf("%s is not a folder, so %s is left as it is", directory, file)
	}
	handle, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return "", fmt.Errorf("%s could not be opened as a plain file, so it is left as it is: %v", file, err)
	}
	defer handle.Close()
	stat, err := handle.Stat()
	switch {
	case err != nil:
		return "", fmt.Errorf("%s could not be read: %v", file, err)
	case !stat.Mode().IsRegular():
		return "", fmt.Errorf("%s is not a plain file, so it is left as it is", file)
	case !ownedByThisUser(stat):
		return "", fmt.Errorf("%s is owned by another user, so it is left as it is", file)
	case stat.Mode().Perm()&0o077 != 0:
		return "", fmt.Errorf("%s is mode %04o, readable by other users on this machine, so it is left as it is rather than moved; it may already have been read", file, stat.Mode().Perm())
	}
	contents, err := io.ReadAll(io.LimitReader(handle, maxCredentialBytes+1))
	if err != nil {
		return "", fmt.Errorf("%s could not be read: %v", file, err)
	}
	if len(contents) > maxCredentialBytes {
		return "", fmt.Errorf("%s holds more than %d bytes, which is not a credential, so it is left as it is", file, maxCredentialBytes)
	}
	value := strings.TrimSpace(string(contents))
	if value == "" {
		return "", fmt.Errorf("%s holds no value, so it is left as it is", file)
	}
	return value, nil
}

// ownedByThisUser reports whether a file belongs to the user this process runs
// as.
func ownedByThisUser(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid()
}

// oneLine is the stored value as a credential: trimmed of the newline a store
// leaves on the end, and refused where nothing is left or where what is left
// could not be sent as a header value.
func oneLine(server, value string) (string, error) {
	credential := strings.TrimSpace(value)
	if credential == "" {
		return "", fmt.Errorf("%w: the credential stored for mcp server %q is empty", ErrMissing, server)
	}
	for _, r := range credential {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("%w: the credential stored for mcp server %q holds more than one line", ErrMissing, server)
		}
	}
	return credential, nil
}

// ErrRedirectRefused is a redirect a remote server's request does not follow:
// to another host, off https, or past the bound.
var ErrRedirectRefused = errors.New("the MCP server's redirect is not followed")

// CheckRedirect is the redirect rule for every request to a remote server, for
// an http.Client's CheckRedirect. A redirect is followed only to the same host
// and port over https, at most config.MCPMaxRedirects of them; anything else
// stops the request where it is, before a byte is sent to the new address, so
// a credential is never sent to any other host.
func CheckRedirect(request *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}
	origin := via[0].URL
	switch {
	case len(via) > config.MCPMaxRedirects:
		return fmt.Errorf("%w: more than %d redirects from %s", ErrRedirectRefused, config.MCPMaxRedirects, origin.Host)
	case request.URL.Scheme != "https":
		return fmt.Errorf("%w: %s redirected off https", ErrRedirectRefused, origin.Host)
	case !strings.EqualFold(request.URL.Host, origin.Host):
		return fmt.Errorf("%w: %s redirected to another host, %s", ErrRedirectRefused, origin.Host, request.URL.Host)
	}
	return nil
}

// shellQuote makes a path safe to paste into a remedy.
func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	if !strings.ContainsAny(value, " \t\n\"'\\$`*?[]{}()|&;<>#~!") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
