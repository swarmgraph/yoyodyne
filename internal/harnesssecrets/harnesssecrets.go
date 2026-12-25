// Package harnesssecrets names every secret a product's harness keeps, by the
// name each one's keychain entry had in earlier builds and its file has now
// (docs/decisions/harness-secrets-out-of-the-keychain.md).
//
// The list is here, in one place, because two things read it and must agree:
// the move out of the keychain as the product starts, which moves each of
// these it finds, and `yoyo doctor`, which names each of these still in the
// keychain. A secret added to one and not the other is either moved and never
// diagnosed or diagnosed and never moved.
package harnesssecrets

import (
	"context"
	"fmt"
	"sort"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/mcpcredential"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/slack"
)

// Names is every secret the product's configuration can have the harness
// keep: the Slack sink's two tokens, the dashboard's shared token and each
// bound person's own, and each declared MCP server's credential. Each is
// named whether or not its part is turned on, because an entry an earlier
// build made is still the operator's secret sitting where a session can read
// it after the part is turned off.
func Names(cfg config.Config) []string {
	product := cfg.Product.ID
	names := []string{
		slack.BotSecret(product),
		slack.AppSecret(product),
		dashboard.TokenSecret(product),
	}
	operators := make([]string, 0, len(cfg.Operators))
	for name := range cfg.Operators {
		operators = append(operators, name)
	}
	sort.Strings(operators)
	for _, name := range operators {
		names = append(names, dashboard.PersonTokenSecret(product, name))
	}
	servers := make([]string, 0, len(cfg.MCP.Servers))
	for name := range cfg.MCP.Servers {
		servers = append(servers, name)
	}
	sort.Strings(servers)
	for _, name := range servers {
		names = append(names, mcpcredential.KeychainItem(product, name))
	}
	return names
}

// MoveLegacyFiles moves what earlier builds kept for each declared MCP server
// under the product's state directory, which every session can read, into the
// services folder: a `file` credential into its file
// (mcpcredential.MoveLegacyFile), and a local server's own folder, where it
// keeps its login files, into services/mcp/<product>/<server>/
// (mcpcredential.MoveLegacyServerDirectory). It says in plain words what it
// moved or why it left something. It runs as the
// product's supervisor starts, beside the move out of the login keychain.
func MoveLegacyFiles(ctx context.Context, stateRoot string, cfg config.Config) []string {
	servers := make([]string, 0, len(cfg.MCP.Servers))
	for name := range cfg.MCP.Servers {
		servers = append(servers, name)
	}
	sort.Strings(servers)
	var lines []string
	for _, server := range servers {
		folder := mcpcredential.LegacyServerDirectory(stateRoot, cfg.Product.ID, server)
		moved, err := mcpcredential.MoveLegacyServerDirectory(stateRoot, cfg.Product.ID, server)
		switch {
		case err != nil:
			lines = append(lines, fmt.Sprintf("left the own folder of MCP server %s in %s: %v", server, folder, err))
		case moved:
			lines = append(lines, fmt.Sprintf("moved the own folder of MCP server %s, where it keeps its login, out of %s, where every session can read it, into %s, open to its owner alone",
				server, folder, mcpcredential.ServerDirectory(stateRoot, cfg.Product.ID, server)))
		}
		if cfg.MCP.Servers[server].Credential != config.MCPCredentialFile {
			continue
		}
		legacy := mcpcredential.LegacyFile(stateRoot, cfg.Product.ID, server)
		moved, err = mcpcredential.MoveLegacyFile(ctx, stateRoot, cfg.Product.ID, server)
		switch {
		case err != nil:
			lines = append(lines, fmt.Sprintf("left the credential of MCP server %s in %s: %v", server, legacy, err))
		case moved:
			lines = append(lines, fmt.Sprintf("moved the credential of MCP server %s out of %s, where every session can read it, into %s, readable by its owner alone",
				server, legacy, runstate.HarnessSecretFile(stateRoot, mcpcredential.KeychainItem(cfg.Product.ID, server))))
		}
	}
	return lines
}
