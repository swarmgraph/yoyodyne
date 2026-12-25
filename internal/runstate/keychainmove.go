package runstate

// Moving the secrets earlier builds kept in the login keychain into their files
// in the services folder (docs/decisions/harness-secrets-out-of-the-keychain.md,
// point 2). It runs as the product starts, outside any session, and is safe to
// run again: an entry is deleted from the keychain only once its file has been
// written and read back holding the same value, and a move that fails part way
// leaves the entry where it was, to be tried again at the next start.

import (
	"context"
	"fmt"
	"strings"
)

// Keychain is what the move needs of the login keychain: an entry's value and
// a way to delete it. The harness's is slack.Keychain; a test supplies its
// own, because the keychain is the machine's and a test must not touch it.
type Keychain interface {
	Secret(ctx context.Context, name string) (string, error)
	Delete(ctx context.Context, name string) error
}

// KeychainMove is what became of one keychain entry. It names the entry and
// the file and never the value.
type KeychainMove struct {
	Name string `json:"name"`
	File string `json:"file"`
	// Moved is an entry now in its file and gone from the keychain.
	Moved bool `json:"moved"`
	// Left says why an entry is still in the keychain, where it is.
	Left string `json:"left,omitempty"`
}

// MoveFromKeychain moves each named entry the keychain holds into its file,
// and reports what it did with each one it found. A name the keychain does not
// hold is not reported, because there is nothing there to move.
//
// Where the file is already there, it is the one the harness reads. An entry
// holding the same value is then the leftover of a move whose deletion failed,
// and is deleted; one holding another value is left in the keychain and said,
// because which of two values is right is the owner's to tell.
func MoveFromKeychain(ctx context.Context, keychain Keychain, secrets *HarnessSecrets, names []string) []KeychainMove {
	var moves []KeychainMove
	for _, name := range names {
		value, err := keychain.Secret(ctx, name)
		if err != nil || strings.TrimSpace(value) == "" {
			continue
		}
		value = strings.TrimSpace(value)
		move := KeychainMove{Name: name, File: secrets.Path(name)}
		held, err := secrets.Secret(ctx, name)
		switch {
		case err == nil && held != value:
			move.Left = "its file is already there holding a different value, which is the one the harness reads; compare the two and delete the keychain entry yourself once you know which is right"
		case err == nil:
			move.Left = deleteMoved(ctx, keychain, name)
		default:
			move.Left = writeAndCheck(ctx, keychain, secrets, name, value)
		}
		move.Moved = move.Left == ""
		moves = append(moves, move)
	}
	return moves
}

// writeAndCheck writes the file, reads it back, and only then deletes the
// keychain entry, answering why the entry was left where it was left.
func writeAndCheck(ctx context.Context, keychain Keychain, secrets *HarnessSecrets, name, value string) string {
	if err := secrets.Write(name, value); err != nil {
		return fmt.Sprintf("its file could not be written (%v), so the entry is left and the move is tried again at the next start", err)
	}
	back, err := secrets.Secret(ctx, name)
	if err != nil {
		return fmt.Sprintf("its file was written and could not be read back (%v), so the entry is left and the move is tried again at the next start", err)
	}
	if back != value {
		return "its file was written and read back holding something else, so the entry is left and the move is tried again at the next start"
	}
	return deleteMoved(ctx, keychain, name)
}

func deleteMoved(ctx context.Context, keychain Keychain, name string) string {
	if err := keychain.Delete(ctx, name); err != nil {
		return fmt.Sprintf("its file holds it, and the keychain would not delete the entry (%v); the harness reads the file, and deleting the entry is tried again at the next start", err)
	}
	return ""
}

// DescribeKeychainMoves says in plain words what a move did, one line for each
// entry, naming the entry and its file and never a value.
func DescribeKeychainMoves(moves []KeychainMove) []string {
	lines := make([]string, 0, len(moves))
	for _, move := range moves {
		if move.Moved {
			lines = append(lines, fmt.Sprintf("moved the secret %s out of the login keychain into %s, readable by its owner alone, and deleted it from the keychain", move.Name, move.File))
			continue
		}
		lines = append(lines, fmt.Sprintf("left the secret %s in the login keychain: %s", move.Name, move.Left))
	}
	return lines
}
