package doctor

// Whether the harness's secrets are where it reads them, and whether any is
// still in the login keychain (docs/decisions/harness-secrets-out-of-the-keychain.md).
//
// Every secret the harness keeps is a file in the services folder, readable by
// its owner alone. A diagnosis asks whether such a file is there and would be
// accepted, through the same reading the harness makes, and never prints what
// it holds. An entry an earlier build left in the keychain is named, because a
// session can read it there, and the start that moves it is the remedy.

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/harnesssecrets"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// missingSecrets names which of the given secrets have no file the harness
// would accept, held to the checks the parts that use them make. It never
// opens a file, so the diagnosis reads no credential's value
// (runstate.HarnessSecrets.Stored).
func (d *diagnosis) missingSecrets(ctx context.Context, names ...string) []string {
	root, err := d.stateRootPath()
	if err != nil {
		return names
	}
	secrets := runstate.SecretFiles{Root: root}
	var missing []string
	for _, name := range names {
		if err := secrets.Stored(name); err != nil {
			missing = append(missing, name)
		}
	}
	return missing
}

// secretFileStoreCommand writes the store commands for whichever secrets are
// missing, one after the other.
func (d *diagnosis) secretFileStoreCommand(missing []string) string {
	root, err := d.stateRootPath()
	if err != nil {
		return "export YOYODYNE_STATE_HOME=$HOME/.local/state/yoyodyne"
	}
	commands := make([]string, 0, len(missing))
	for _, name := range missing {
		commands = append(commands, runstate.HarnessSecretStoreCommand(root, name))
	}
	return strings.Join(commands, " && ")
}

// secretFile is where the secret named name is kept, for a finding to name.
func (d *diagnosis) secretFile(name string) string {
	root, err := d.stateRootPath()
	if err != nil {
		return name
	}
	return runstate.HarnessSecretFile(root, name)
}

// checkKeychainLeftovers names each of the product's secrets an earlier build
// left in the login keychain. The keychain is asked for the entry and never
// for its value. Only macOS has the keychain, so elsewhere nothing is said.
func (d *diagnosis) checkKeychainLeftovers(ctx context.Context, resolved config.Resolved) []Finding {
	if d.env.GOOS != "darwin" {
		return nil
	}
	var left []string
	for _, name := range harnesssecrets.Names(resolved.Config) {
		result, err := d.run(ctx, "", "security", "find-generic-password", "-s", name, "-a", keychainAccount)
		if err == nil && result.Status == execution.ProcessSucceeded {
			left = append(left, name)
		}
	}
	if len(left) == 0 {
		return []Finding{{
			Check:   "keychain-secrets",
			Status:  StatusOK,
			Summary: "none of this product's secrets is left in the login keychain; the harness keeps them as files in the services folder",
		}}
	}
	return []Finding{{
		Check:   "keychain-secrets",
		Status:  StatusWarning,
		Summary: fmt.Sprintf("%s still in the login keychain, where any session the harness starts can likely read %s", strings.Join(left, " and ")+pluralIs(len(left)), pronoun(len(left))),
		Detail:  "the harness reads its secrets only from files in the services folder, which every session is refused; the next start moves each entry into its file, reads the file back, and only then deletes the entry from the keychain, and says what it moved",
		Remedy:  "yoyo start",
	}}
}

func pronoun(count int) string {
	if count == 1 {
		return "it"
	}
	return "them"
}

func pluralIs(count int) string {
	if count == 1 {
		return " is"
	}
	return " are"
}
