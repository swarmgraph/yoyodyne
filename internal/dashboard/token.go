package dashboard

// Where a supplied bearer token lives, named once, and read from there.
//
// A token kept in a file is kept in the dashboard's folder under the harness's
// services folder (runstate.DashboardSecretsFolder), which every session the
// harness starts is refused, so no developer run, reviewer, or management role
// can read a token and take the operator's acts with it
// (docs/decisions/developer-runs-and-local-services.md). One an earlier build
// kept in the product's state directory is moved there as it is read.
//
// Under the `generated` default the token is made at each start and printed
// once, and nothing here is consulted. A token the operator supplied — because
// the dashboard is bound outside loopback, where a token printed to one terminal
// is unusable from the other device the opt-in exists for, or simply because he
// does not want to paste a fresh one after every restart — comes from a store
// that is not the committed configuration. The two stores are the ones the
// Slack tokens already use, named for the product for the reason theirs are: a
// machine running several harnesses has several dashboards, and a token under a
// generic name is right for at most one of them.
//
// The names, the commands that store a token under them, and the reading are
// all here so that the diagnosis that asks whether the token is stored and the
// command that reads it look in one place and hand the operator one remedy:
// what `yoyo doctor` prints under `service:dashboard` is what `yoyo dashboard`
// prints when it refuses to start for want of the token, by construction.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/slack"
)

// TokenAccount is the keychain account earlier builds stored the token under:
// the same one the Slack pair used. It is named so the move out of the
// keychain looks under it.
const TokenAccount = slack.KeychainAccount

// TokenSecret names this product's dashboard token for the `keychain` source.
// It is the name the keychain entry had, and the name of the token's file in
// the services folder now (runstate.HarnessSecrets).
func TokenSecret(productID domain.ProductID) string {
	return "yoyo-dashboard." + string(productID)
}

// PersonTokenSecret names one person's own dashboard token for the
// `keychain` source: the product's name with the person's entry in the operators mapping
// after it, so it is never the shared token's item.
func PersonTokenSecret(productID domain.ProductID, operator string) string {
	return TokenSecret(productID) + "." + operator
}

// PersonTokenFile is where one person's file-sourced token lives, beside the
// shared one in the dashboard's folder under the services folder. Where it is
// not there, the dashboard creates it as it reads who it accepts
// (internal/cli/dashboardaccess.go), so nobody is asked to make it by hand.
func PersonTokenFile(stateRoot string, productID domain.ProductID, operator string) string {
	return filepath.Join(runstate.DashboardSecretsFolder(stateRoot, productID), PersonTokenFileName(operator))
}

// PersonTokenFileName is one person's token file's name, without its folder.
func PersonTokenFileName(operator string) string {
	return "dashboard." + operator + ".token"
}

// TokenFileName is the file a token is kept in, on a machine with no keychain
// or by an operator's choice.
const TokenFileName = "dashboard.token"

// TokenFile is where the file-sourced token lives: in the dashboard's folder
// under the harness's services folder, outside the repository and out of every
// session's reach.
func TokenFile(stateRoot string, productID domain.ProductID) string {
	return filepath.Join(runstate.DashboardSecretsFolder(stateRoot, productID), TokenFileName)
}

// NewToken is a fresh token of the shape the server generates for itself and a
// person's token is held to: tokenBytes of randomness written as hex, on one
// line. It is what the harness writes into a person's token file where their
// entry names `file` and there is none.
func NewToken() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// KeychainStoreCommand is the command that stores the token for the
// `keychain` source: its file in the services folder, the token pasted at the
// terminal and ended with Control-D, so it never reaches a shell history.
func KeychainStoreCommand(stateRoot string, productID domain.ProductID) string {
	return runstate.HarnessSecretStoreCommand(stateRoot, TokenSecret(productID))
}

// FileStoreCommand is the command that makes the token file where there is
// none: its folder, opened to nobody else as the services folder has to be,
// and then a fresh token in it readable by nobody else.
func FileStoreCommand(file string) string {
	return fmt.Sprintf("(umask 077 && mkdir -p %s) && %s", shellQuote(filepath.Dir(file)), FileRewriteCommand(file))
}

// FileRewriteCommand writes a fresh token over a file that is there and holds
// nothing usable.
func FileRewriteCommand(file string) string {
	return fmt.Sprintf("(umask 077 && openssl rand -hex 32 > %s)", shellQuote(file))
}

// SecretReader produces one stored secret by name. runstate.SecretFiles, which
// reads its file in the services folder, is the one the harness has; a test
// supplies its own.
type SecretReader interface {
	Secret(ctx context.Context, name string) (string, error)
}

// TokenStores is where a supplied token is read from: the keychain, where the
// platform has one, and the file under the state root.
type TokenStores struct {
	// Keychain reads the secret the `keychain` source names, which earlier
	// builds kept in the macOS keychain and this one keeps as a file in the
	// services folder. Where it is nil the keychain source is refused by name.
	Keychain SecretReader
	// Platform is the operating system, named in that refusal.
	Platform string
	// StateRoot is the root the token file lives under.
	StateRoot string
}

// SuppliedToken is a token read from a store, beside where it was read from in
// words that never carry the value: Origin is what the command prints in the
// token's place.
type SuppliedToken struct {
	Value  string
	Origin string
}

// ErrTokenUnavailable is a supplied token the store would not produce: never
// stored, stored empty, or a store that could not be asked. The error it wraps
// carries the command that stores the token, which is the doctor's remedy.
var ErrTokenUnavailable = errors.New("the dashboard's token could not be read")

// Read produces the token the entry names from the store it names. The
// `generated` source names no store and is refused here: the caller generates
// that one, and asking this for it would be a caller that misread the entry.
func (s TokenStores) Read(ctx context.Context, source config.DashboardTokenSource, productID domain.ProductID) (SuppliedToken, error) {
	if err := s.moveLegacy(source, productID, TokenFileName); err != nil {
		return SuppliedToken{}, err
	}
	return s.read(ctx, source, "services.dashboard.token", TokenSecret(productID), TokenFile(s.StateRoot, productID))
}

// ReadPerson produces one person's own token from the store their entry in
// the operators mapping names, under the names PersonTokenSecret and
// PersonTokenFile give it. A refusal carries the command that stores it, as
// the shared token's does.
func (s TokenStores) ReadPerson(ctx context.Context, source config.DashboardTokenSource, productID domain.ProductID, operator string) (SuppliedToken, error) {
	key := "operators." + operator + "." + string(config.NamespaceDashboardToken)
	if err := s.moveLegacy(source, productID, PersonTokenFileName(operator)); err != nil {
		return SuppliedToken{}, err
	}
	return s.read(ctx, source, key, PersonTokenSecret(productID, operator), PersonTokenFile(s.StateRoot, productID, operator))
}

// moveLegacy moves a file-stored token an earlier build kept in the product's
// state directory into the services folder before it is read, so the token a
// person's browser already holds goes on being accepted (runstate.MoveSecret).
func (s TokenStores) moveLegacy(source config.DashboardTokenSource, productID domain.ProductID, name string) error {
	if source != config.DashboardTokenFile {
		return nil
	}
	store, err := runstate.NewDashboardStore(s.StateRoot, productID)
	if err != nil {
		return fmt.Errorf("%w: the dashboard's token folder could not be found: %v", ErrTokenUnavailable, err)
	}
	if _, err := store.MoveSecret(name); err != nil {
		return fmt.Errorf("%w: %v", ErrTokenUnavailable, err)
	}
	return nil
}

func (s TokenStores) read(ctx context.Context, source config.DashboardTokenSource, key, secret, file string) (SuppliedToken, error) {
	switch source {
	case config.DashboardTokenKeychain:
		return s.readKeychain(ctx, key, secret, file)
	case config.DashboardTokenFile:
		return s.readFile(file)
	}
	return SuppliedToken{}, fmt.Errorf("%w: %s %q names no store to read it from", ErrTokenUnavailable, key, source)
}

func (s TokenStores) readKeychain(ctx context.Context, key, secret, file string) (SuppliedToken, error) {
	if s.Keychain == nil {
		return SuppliedToken{}, fmt.Errorf("%w: %s is %q and this platform (%s) has no keychain; a file under the state root is the store this platform has, so set %s to %q and store the token with: %s",
			ErrTokenUnavailable, key, config.DashboardTokenKeychain, s.Platform, key, config.DashboardTokenFile, FileStoreCommand(file))
	}
	stored := runstate.HarnessSecretFile(s.StateRoot, secret)
	value, err := s.Keychain.Secret(ctx, secret)
	if err != nil {
		return SuppliedToken{}, fmt.Errorf("%w: %s is %q, which this build keeps as the file %s in the services folder rather than in the login keychain, and it could not be read (%v)",
			ErrTokenUnavailable, key, config.DashboardTokenKeychain, stored, err)
	}
	token, err := oneLine(value)
	if err != nil {
		return SuppliedToken{}, fmt.Errorf("%w: the file %s %v; store a usable one with: %s",
			ErrTokenUnavailable, stored, err, runstate.HarnessSecretStoreCommand(s.StateRoot, secret))
	}
	return SuppliedToken{
		Value:  token,
		Origin: "the file " + stored,
	}, nil
}

func (s TokenStores) readFile(file string) (SuppliedToken, error) {
	contents, err := os.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return SuppliedToken{}, fmt.Errorf("%w: the file %s is not there; store it with: %s", ErrTokenUnavailable, file, FileStoreCommand(file))
	case err != nil:
		return SuppliedToken{}, fmt.Errorf("%w: the file %s could not be read: %v", ErrTokenUnavailable, file, err)
	}
	token, err := oneLine(string(contents))
	if err != nil {
		return SuppliedToken{}, fmt.Errorf("%w: the file %s %v; write a usable one with: %s", ErrTokenUnavailable, file, err, FileRewriteCommand(file))
	}
	return SuppliedToken{Value: token, Origin: "the file " + file}, nil
}

// oneLine is the stored value as a token: trimmed of the newline a store leaves
// on the end, and refused when nothing is left or when what is left could not
// be sent as a header value at all.
func oneLine(value string) (string, error) {
	token := strings.TrimSpace(value)
	if token == "" {
		return "", errors.New("holds no value")
	}
	for _, r := range token {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("holds more than one line, and a token is one line sent as a header")
		}
	}
	return token, nil
}

// shellQuote makes a path safe to paste into a remedy. Remedies are commands, so
// a path with a space in it has to survive being one.
func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	if !strings.ContainsAny(value, " \t\n\"'\\$`*?[]{}()|&;<>#~!") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
