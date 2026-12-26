package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/toolcatalog"
)

// A development manager whose tools list leaves out the questions to other roles and
// the log reader is held to that in every reader a conversation and
// `yoyo config show` go through: the authority table, the generated tools
// section of its contract, and the tools it is listed as holding.
func TestAnAgentNarrowedByItsToolsListIsReadNarrowedEverywhere(t *testing.T) {
	t.Parallel()

	shipped := config.AgentConfig{Role: domain.RoleDevelopmentManager}
	if !conversationAuthority(domain.RoleDevelopmentManager, shipped).Asks || !conversationAuthority(domain.RoleDevelopmentManager, shipped).LogReads {
		t.Fatal("the shipped development manager neither asks nor reads logs, so this test asserts nothing")
	}
	keep := []capability.Capability{capability.ReportFile, capability.RepositoryRead, capability.RepositoryList}
	narrowed := config.AgentConfig{Role: domain.RoleDevelopmentManager, Tools: &config.AgentTools{Keep: &keep}}
	for _, held := range shipped.HeldCapabilities() {
		if !held.Tool() || slices.Contains(keep, held) {
			narrowed.Capabilities = append(narrowed.Capabilities, held)
		}
	}

	authority := conversationAuthority(domain.RoleDevelopmentManager, narrowed)
	if authority.Asks || authority.LogReads || !authority.RepositoryReads {
		t.Fatalf("authority = %+v, want the narrowed set's row", authority)
	}
	section := toolcatalog.ContractHeld(definitionCapabilities(narrowed))
	if strings.Contains(section, "(grant: "+string(capability.ExchangeAsk)+";") || strings.Contains(section, "(grant: "+string(capability.LogRead)+";") || !strings.Contains(section, "(grant: "+string(capability.ReportFile)+";") {
		t.Fatalf("the contract's tools section describes what the list left out, or not what it kept:\n%s", section)
	}
	names := agentToolNames(narrowed)
	if slices.Contains(names, string(capability.ExchangeAsk)) || slices.Contains(names, string(capability.LogRead)) || !slices.Contains(names, string(capability.ReportFile)) {
		t.Fatalf("config show lists %v, want the narrowed tools", names)
	}
	if slices.Contains(agentToolNames(shipped), string(capability.LogRead)) == false {
		t.Fatal("the shipped development manager is listed without its log reader")
	}
}
