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
	"sort"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/mcpcredential"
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
