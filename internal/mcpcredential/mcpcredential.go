// Package mcpcredential is where an MCP server's credential and its own login
// live on this machine, named once and read from there
// (docs/designs/mcp-tools-through-the-harness.md, section 1).
//
// A project names the store a server's credential is kept in — the keychain or
// a file in the harness's services folder — and never a path. Every name a store uses is derived here from the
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
	"path/filepath"
	"strings"
	"syscall"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// KeychainAccount is the keychain account every credential is stored under,
// the one the Slack pair and the dashboard token use.
const KeychainAccount = "yoyo"

// DirectoryName is the directory under the product's state directory that
// holds every local server's own folder. Credential files are not kept here
// (CredentialDirectory).
const DirectoryName = "mcp"

// KeychainItem names one server's credential in the macOS keychain. It carries
// the product, so a sibling project's server of the same name cannot stand in
// for it.
func KeychainItem(productID domain.ProductID, server string) string {
	return "yoyo-mcp." + string(productID) + "." + server
}

// Directory is the product's MCP directory under a state root.
func Directory(stateRoot string, productID domain.ProductID) string {
	return filepath.Join(home.ProductDirectory(stateRoot, string(productID)), DirectoryName)
}

// credentialFolderPrefix names the product's folder of credential files in the
// harness's services folder, with the product after it, so the servers of
// several products on one machine keep their credentials apart, as the
// dashboard's tokens do.
const credentialFolderPrefix = "mcp-"

// CredentialDirectory is the folder that holds every one of the product's
// file-stored MCP credentials: `mcp-<product>` in the harness's services
// folder. A credential opens a server only the harness may call, so it is kept
// where every session the harness starts is refused, whatever its role
// (docs/decisions/developer-runs-and-local-services.md). The product's MCP
// directory is not such a place: every session can read it.
func CredentialDirectory(stateRoot string, productID domain.ProductID) string {
	return filepath.Join(filepath.Clean(stateRoot), execution.ServicesDirectoryName, credentialFolderPrefix+string(productID))
}

// File is where one server's file-stored credential lives: `<server>.token` in
// the product's credential folder under the services folder. It is the only
// path a file credential is ever read from.
func File(stateRoot string, productID domain.ProductID, server string) string {
	return filepath.Join(CredentialDirectory(stateRoot, productID), credentialFileName(server))
}

// LegacyFile is where an earlier build kept one server's file-stored
// credential: `<server>.token` in the product's MCP directory, which every
// session can read. A credential found there is moved to File the first time
// it is read (Stores.Read), and nothing is read from here.
func LegacyFile(stateRoot string, productID domain.ProductID, server string) string {
	return filepath.Join(Directory(stateRoot, productID), credentialFileName(server))
}

func credentialFileName(server string) string { return server + ".token" }

// ServerDirectoryWithin is a local server's own folder, relative to the state
// root: its working directory and its home, so its login files are kept there
// and nowhere an agent can read them.
func ServerDirectoryWithin(stateRoot string, productID domain.ProductID, server string) string {
	return filepath.ToSlash(filepath.Join(filepath.FromSlash(home.ProductDirectoryWithin(stateRoot, string(productID))), DirectoryName, server))
}

// ServerDirectory is that folder as an absolute path.
func ServerDirectory(stateRoot string, productID domain.ProductID, server string) string {
	return filepath.Join(Directory(stateRoot, productID), server)
}

// KeychainStoreCommand stores one server's credential in the keychain. `-w`
// with no value makes the keychain prompt for it, so the credential never
// reaches a shell history.
func KeychainStoreCommand(productID domain.ProductID, server string) string {
	return fmt.Sprintf("security add-generic-password -s %s -a %s -w", KeychainItem(productID, server), KeychainAccount)
}

// FileStoreCommand writes one server's credential file, readable by nobody but
// the user who runs it: the credential is pasted at the terminal and ended with
// Control-D, so it never reaches a shell history either. The folders are made
// under the same umask as the file, because a services folder anybody else may
// open is refused by every part of the harness that uses it.
func FileStoreCommand(file string) string {
	return fmt.Sprintf("(umask 077 && mkdir -p %s && cat > %s)", shellQuote(filepath.Dir(file)), shellQuote(file))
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
	if declared.Credential == config.MCPCredentialFile {
		return FileStoreCommand(File(stateRoot, productID, server))
	}
	return KeychainStoreCommand(productID, server)
}

// SecretReader produces one keychain item by name. slack.Keychain is the one
// the harness has; a test supplies its own, because the keychain is the
// machine's and a test must not read it.
type SecretReader interface {
	Secret(ctx context.Context, name string) (string, error)
}

// Stores is where a credential is read from.
type Stores struct {
	// Keychain reads an item out of the macOS keychain. It is nil on a platform
	// that has none, and the keychain store is refused there by name.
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
		return s.readFile(server)
	}
	return "", fmt.Errorf("%w: mcp server %q names no credential store", ErrMissing, server)
}

func (s Stores) readKeychain(ctx context.Context, server string) (string, error) {
	item := KeychainItem(s.Product, server)
	if s.Keychain == nil {
		return "", fmt.Errorf("%w: mcp server %q keeps its credential in the keychain, which this platform has not got; name the file store instead", ErrMissing, server)
	}
	value, err := s.Keychain.Secret(ctx, item)
	if err != nil {
		return "", fmt.Errorf("%w: the keychain item %s under the account %s for mcp server %q is not there or could not be read", ErrMissing, item, KeychainAccount, server)
	}
	return oneLine(server, value)
}

// readFile reads the one file a server's credential may come from, moving it
// there first from where an earlier build kept it (moveLegacy). The services
// folder and the product's credential folder in it must each be a directory
// rather than a link, belong to the user the harness runs as, and be open to
// nobody else, and the file is opened without following a final symbolic link,
// so a link planted at the derived path cannot turn the read into a read of
// some other file on the machine. A file any other user may read is refused,
// because the design keeps it readable by the user the harness runs as alone.
func (s Stores) readFile(server string) (string, error) {
	file := File(s.StateRoot, s.Product, server)
	if err := s.moveLegacy(server); err != nil {
		return "", fmt.Errorf("%w: %v", ErrMissing, err)
	}
	for _, directory := range []string{filepath.Dir(CredentialDirectory(s.StateRoot, s.Product)), CredentialDirectory(s.StateRoot, s.Product)} {
		info, err := os.Lstat(directory)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return "", fmt.Errorf("%w: the file %s for mcp server %q is not there", ErrMissing, file, server)
		case err != nil:
			return "", fmt.Errorf("%w: the directory %s could not be read: %v", ErrMissing, directory, err)
		}
		if err := ownedAndPrivate(info, true); err != nil {
			return "", fmt.Errorf("%w: the folder %s %v, and a credential is read only from the folder kept for it", ErrMissing, directory, err)
		}
	}
	handle, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("%w: the file %s for mcp server %q is not there", ErrMissing, file, server)
	case err != nil:
		return "", fmt.Errorf("%w: the file %s for mcp server %q could not be opened as a plain file: %v", ErrMissing, file, server, err)
	}
	defer handle.Close()
	stat, err := handle.Stat()
	switch {
	case err != nil:
		return "", fmt.Errorf("%w: the file %s could not be read: %v", ErrMissing, file, err)
	case !stat.Mode().IsRegular():
		return "", fmt.Errorf("%w: %s is not a plain file", ErrMissing, file)
	case stat.Mode().Perm()&0o077 != 0:
		return "", fmt.Errorf("%w: %s is mode %04o, readable by other users on this machine; make it readable by its owner alone with: chmod 600 %s", ErrMissing, file, stat.Mode().Perm(), shellQuote(file))
	}
	contents, err := io.ReadAll(io.LimitReader(handle, maxCredentialBytes+1))
	if err != nil {
		return "", fmt.Errorf("%w: the file %s could not be read: %v", ErrMissing, file, err)
	}
	if len(contents) > maxCredentialBytes {
		return "", fmt.Errorf("%w: %s holds more than %d bytes, which is not a credential", ErrMissing, file, maxCredentialBytes)
	}
	return oneLine(server, string(contents))
}

// moveLegacy moves a server's credential file out of the product's MCP
// directory, where an earlier build kept it and every session can read it,
// into the product's credential folder under the services folder, and leaves
// nothing at the old place. Where there is no old file it does nothing.
//
// The credential is written to its new place, readable by its owner alone,
// before the old file is removed, so a stop between the two leaves it in both
// rather than in neither, and the next read finishes the move. Where the new
// place already holds a credential, that one is what every read uses, and it is
// never replaced: the old file is removed, since it would only ever be a copy
// sessions can read. An old file that is a link, is not a plain file, is
// another user's, or is readable beyond its owner is refused and left where it
// is rather than moved or repaired, and the read is refused with it, naming
// both places so a person can move it by hand.
//
// Every change goes through the confined writer: the folders are held open and
// never reached again by path, so a link put in place of one between the look
// and the change cannot send the write, or the removal, anywhere else.
func (s Stores) moveLegacy(server string) error {
	legacy := LegacyFile(s.StateRoot, s.Product, server)
	if _, err := os.Lstat(legacy); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	stateRoot, err := filepath.EvalSymlinks(s.StateRoot)
	if err != nil {
		return fmt.Errorf("resolve the state directory %s to move %s out of it: %v", s.StateRoot, legacy, err)
	}
	state, err := repowrite.OpenPinnedRoot(stateRoot)
	if err != nil {
		return fmt.Errorf("open the state directory %s to move %s out of it: %v", stateRoot, legacy, err)
	}
	defer state.Close()
	old, err := state.OpenDirectory(filepath.Join(filepath.FromSlash(home.ProductDirectoryWithin(stateRoot, string(s.Product))), DirectoryName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s to move %s out of it: %v", Directory(s.StateRoot, s.Product), legacy, err)
	}
	defer old.Close()
	name := credentialFileName(server)
	info, err := old.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("look at %s: %v", legacy, err)
	}
	target := File(s.StateRoot, s.Product, server)
	if err := ownedAndPrivate(info, false); err != nil {
		return fmt.Errorf("the credential file %s, kept where every session the harness starts can read it, %v; move it to %s by hand, readable by its owner alone", legacy, err, target)
	}
	content, err := old.ReadFile(name)
	if err != nil {
		return fmt.Errorf("read %s: %v", legacy, err)
	}
	if len(content) > maxCredentialBytes {
		return fmt.Errorf("%s holds more than %d bytes, which is not a credential, so it is not moved", legacy, maxCredentialBytes)
	}
	folder, err := s.openCredentialFolder()
	if err != nil {
		return err
	}
	defer folder.Close()
	// CreateFile publishes by a hard link, which refuses a name already taken,
	// so a credential already in the services folder is never replaced.
	if err := folder.CreateFile(name, content, 0o600); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("move %s to %s: %v", legacy, target, err)
	}
	if err := folder.Sync(); err != nil {
		return fmt.Errorf("flush %s: %v", CredentialDirectory(s.StateRoot, s.Product), err)
	}
	if err := old.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s was moved to %s and could not be removed from where it was, where every session can read it: %v", legacy, target, err)
	}
	return old.Sync()
}

// openCredentialFolder holds the product's credential folder under the services
// folder open for writing, creating both with access for their owner alone
// where they are not there, and refuses either where it is a link, is not a
// directory, is another user's, or is open to anybody but its owner.
func (s Stores) openCredentialFolder() (*repowrite.PinnedRoot, error) {
	services, err := execution.PrepareServicesDirectory(s.StateRoot)
	if err != nil {
		return nil, err
	}
	root, err := repowrite.OpenPinnedRoot(services)
	if err != nil {
		return nil, fmt.Errorf("open %s: %v", services, err)
	}
	defer root.Close()
	name := credentialFolderPrefix + string(s.Product)
	if err := root.MakeDirectory(name, 0o700); err != nil {
		return nil, fmt.Errorf("create %s: %v", filepath.Join(services, name), err)
	}
	info, err := root.Lstat(name)
	if err != nil {
		return nil, fmt.Errorf("look at %s: %v", filepath.Join(services, name), err)
	}
	if err := ownedAndPrivate(info, true); err != nil {
		return nil, fmt.Errorf("the folder %s %v", filepath.Join(services, name), err)
	}
	return root.OpenDirectory(name)
}

// ownedAndPrivate refuses a file or folder that is a link, is not what it
// should be, belongs to another user, or is open to anybody but its owner.
func ownedAndPrivate(info fs.FileInfo, directory bool) error {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return errors.New("is a symbolic link, which is refused rather than followed")
	case directory && !info.IsDir():
		return errors.New("is not a directory")
	case !directory && !info.Mode().IsRegular():
		return errors.New("is not a plain file")
	case !ownedByThisUser(info):
		return errors.New("is owned by another user")
	case info.Mode().Perm()&0o077 != 0:
		return fmt.Errorf("has mode %04o, open to other users on this machine", info.Mode().Perm())
	}
	return nil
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
