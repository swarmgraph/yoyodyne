package doctor

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/mcpcredential"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// checkMCPServers reports each declared MCP server whose credential or login is
// not on this machine, naming the server and the one command that fixes it.
// A missing credential is a warning rather than a problem: calls to that server
// are refused until it is there, and nothing else stops. A project that
// declares no server is reported nothing, so its diagnosis reads exactly as it
// did before servers could be declared.
//
// A credential's file is checked by the reader that will read it, and nothing
// it holds is printed, so what this says is missing and what a call is refused
// for are one answer.
func (d *diagnosis) checkMCPServers(ctx context.Context, resolved config.Resolved) []Finding {
	servers := resolved.Config.MCP.Servers
	if len(servers) == 0 {
		return nil
	}
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)
	stateRoot, rootErr := d.stateRootPath()
	findings := make([]Finding, 0, len(names)+1)
	for _, name := range names {
		findings = append(findings, d.checkMCPServer(ctx, resolved, name, servers[name], stateRoot, rootErr))
	}
	if rootErr == nil {
		if left := mcpcredential.LegacyLeftovers(stateRoot, resolved.Config.Product.ID); len(left) > 0 {
			findings = append(findings, Finding{
				Check:   "mcp-old-folder",
				Status:  StatusWarning,
				Summary: fmt.Sprintf("%s is still in the product's MCP folder, where earlier builds kept servers' credentials and login files and every session can read them", strings.Join(left, " and ")),
				Detail:  fmt.Sprintf("the harness keeps a server's credential in services/secrets and its own folder in services/mcp/%s/, both refused to every session; the next start moves what it can and says in its log what it moved or why it left something", resolved.Config.Product.ID),
				Remedy:  "yoyo start",
			})
		}
	}
	return findings
}

func (d *diagnosis) checkMCPServer(ctx context.Context, resolved config.Resolved, name string, declared config.MCPServer, stateRoot string, rootErr error) Finding {
	check := "mcp:" + name
	productID := resolved.Config.Product.ID
	if rootErr != nil && (declared.Credential == config.MCPCredentialFile || len(declared.Login) > 0) {
		return Finding{
			Check:   check,
			Status:  StatusWarning,
			Summary: fmt.Sprintf("the state directory MCP server %s keeps its credential or login under could not be found, so calls to it are refused", name),
			Detail:  rootErr.Error(),
			Remedy:  "export YOYODYNE_STATE_HOME=$HOME/.local/state/yoyodyne",
		}
	}
	remedy := mcpcredential.Remedy(stateRoot, productID, name, declared)
	switch declared.Credential {
	case config.MCPCredentialKeychain:
		item := mcpcredential.KeychainItem(productID, name)
		if missing := d.missingSecrets(ctx, item); len(missing) > 0 {
			return Finding{
				Check:   check,
				Status:  StatusWarning,
				Summary: fmt.Sprintf("MCP server %s has no credential stored in %s, so calls to it are refused until a person stores it", name, d.secretFile(item)),
				Detail:  fmt.Sprintf("mcp.servers.%s.credential is %q, which this build keeps as a file in the services folder readable by its owner alone rather than in the login keychain; its name carries the product so a sibling project's cannot stand in for it", name, config.MCPCredentialKeychain),
				Remedy:  remedy,
			}
		}
		return Finding{Check: check, Status: StatusOK, Summary: fmt.Sprintf("MCP server %s has its credential stored in %s", name, d.secretFile(item))}
	case config.MCPCredentialFile:
		// Asked of the file without opening it, so the diagnosis reads no
		// credential's value (runstate.HarnessSecrets.Stored).
		item := mcpcredential.KeychainItem(productID, name)
		if err := (runstate.SecretFiles{Root: stateRoot}).Stored(item); err != nil {
			legacy := mcpcredential.LegacyFile(stateRoot, productID, name)
			if _, old := os.Lstat(legacy); old == nil {
				if _, moved := os.Lstat(mcpcredential.File(stateRoot, productID, name)); moved != nil {
					// Still where earlier builds kept it, which every
					// session can read: the start moves it.
					remedy = "yoyo start"
					err = fmt.Errorf("the credential for mcp server %q is still in %s, where earlier builds kept it and every session can read it; the product's next start (yoyo start) moves it into %s", name, legacy, mcpcredential.File(stateRoot, productID, name))
				}
			}
			return Finding{
				Check:   check,
				Status:  StatusWarning,
				Summary: fmt.Sprintf("MCP server %s has no usable credential file, so calls to it are refused until a person stores it", name),
				Detail:  err.Error(),
				Remedy:  remedy,
			}
		}
		return Finding{
			Check:   check,
			Status:  StatusOK,
			Summary: fmt.Sprintf("MCP server %s has its credential stored", name),
			Detail:  mcpcredential.File(stateRoot, productID, name),
		}
	}
	if len(declared.Login) > 0 {
		directory := mcpcredential.ServerDirectory(stateRoot, productID, name)
		if info, err := os.Lstat(directory); err != nil || !info.IsDir() {
			if info, err := os.Lstat(mcpcredential.LegacyServerDirectory(stateRoot, productID, name)); err == nil && info.IsDir() {
				// Logged in by an earlier build, in the folder every session
				// can read: the start moves it.
				remedy = "yoyo start"
			}
			return Finding{
				Check:   check,
				Status:  StatusWarning,
				Summary: fmt.Sprintf("MCP server %s has never been logged in on this machine, so its calls may be refused", name),
				Detail:  fmt.Sprintf("its login keeps its files in %s, which is not there", directory),
				Remedy:  remedy,
			}
		}
		return Finding{Check: check, Status: StatusOK, Summary: fmt.Sprintf("MCP server %s has been logged in on this machine", name), Detail: directory}
	}
	return Finding{Check: check, Status: StatusOK, Summary: fmt.Sprintf("MCP server %s needs no credential", name)}
}

// checkReviewThreads reports a project's review_threads section in plain words.
// A section that does not load is already reported, with the setting it names,
// as the configuration that does not load; one that loads is said here so an
// operator can see the request will be posted and where. A project with no
// section is told nothing.
func (d *diagnosis) checkReviewThreads(resolved config.Resolved) []Finding {
	threads := resolved.Config.ReviewThreads
	if !threads.Configured() {
		return nil
	}
	return []Finding{{
		Check:   "review_threads",
		Status:  StatusOK,
		Summary: fmt.Sprintf("review requests for pull requests a person merges are set for Slack channel %s, and %d listed reviewer(s)' replies are read every %s", threads.Channel, len(threads.Reviewers), threads.CheckEvery),
	}}
}
