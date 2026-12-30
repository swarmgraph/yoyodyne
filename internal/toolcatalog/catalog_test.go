package toolcatalog

import (
	"github.com/mason-bryant/yoyodyne/internal/mcpcall"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/action"
	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/rolecapability"
	"github.com/mason-bryant/yoyodyne/internal/terms"
)

func TestEveryCapabilityIsAToolOrExplicitlyExcluded(t *testing.T) {
	t.Parallel()
	registry, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range capability.All() {
		entry, tool := registry.Lookup(string(id))
		reason, excluded := Excluded[id]
		if tool == excluded {
			t.Errorf("%s must be classified exactly once", id)
		}
		if tool && entry.Tool == nil {
			t.Errorf("%s has no descriptor", id)
		}
		if excluded && strings.TrimSpace(reason) == "" {
			t.Errorf("%s is excluded without a reason", id)
		}
	}
	for id := range Excluded {
		if !id.Known() {
			t.Errorf("unknown excluded capability %s", id)
		}
	}
}

func TestRoleToolsAreExactlyTheGrantedDescriptors(t *testing.T) {
	t.Parallel()
	grants := rolecapability.MustDefault()
	for _, role := range domain.Roles() {
		contract := Contract(role)
		for _, entry := range Registry().Actions() {
			held := true
			for _, required := range entry.Capabilities {
				held = held && grants.Holds(role, required)
			}
			heading := "(grant: " + entry.Name + ";"
			count := strings.Count(contract, heading)
			// The MCP tools are described per agent from its own list, by
			// mcpcall.Instructions, so the role's section names neither.
			if entry.Tool.Block == mcpcall.Block {
				if count != 0 {
					t.Errorf("%s tool %s is in the role's tools section, which describes no MCP tool", role, entry.Name)
				}
				continue
			}
			if held && count != 1 || !held && count != 0 {
				t.Errorf("%s tool %s: count %d held %t", role, entry.Name, count, held)
			}
		}
	}
	if !strings.Contains(Contract(domain.RoleProgramManager), "(grant: log.read; reads") || strings.Contains(Contract(domain.RoleDeveloper), "(grant: log.read;") {
		t.Fatal("log.read grants drifted")
	}
}

// A role copies its instructions' wording into what people read, so the tools
// section says what each tool's limits and checks mean in ordinary words: no
// word the register of terms does not permit, and none of the harness's own
// names for the descriptor's fields that the section used to print.
func TestTheToolsSectionUsesOrdinaryWords(t *testing.T) {
	t.Parallel()
	checker, err := terms.ReadTextChecker("../..")
	if err != nil {
		t.Fatal(err)
	}
	replaced := []string{
		"descriptor", "bypasses", "Gates:", "Scope:", "redacted", "evidence", "typed",
		"trusted harness actions", "remit", "handler", "audited", "canonical", "slice",
		"dispatch", "request(s)", "round(s)", "prompt space", "prompt bytes", "provider turns",
		"(read)", "(speak)", "(act)", "exchange.answer", "Git tree", "state root",
	}
	for _, role := range domain.Roles() {
		for name, section := range map[string]string{"conversation": Contract(role), "run": RunContract(role)} {
			for _, finding := range checker.Find(section) {
				t.Errorf("%s %s tools section: %s", role, name, finding.Warning())
			}
			lower := strings.ToLower(section)
			for _, word := range replaced {
				if strings.Contains(lower, strings.ToLower(word)) {
					t.Errorf("%s %s tools section still says %q:\n%s", role, name, word, section)
				}
			}
		}
	}
	// The limits are said as a sentence, and a tool that returns nothing says so.
	run := RunContract(domain.RoleDeveloper)
	for _, want := range []string{
		"Limits: at most 5 requests in one reply, and at most 4 rounds of requests and results for one message. It returns nothing for you to read.",
		"What the harness still checks: the same things it checks without the tool",
	} {
		if !strings.Contains(run, want) {
			t.Errorf("developer run tools section does not say %q:\n%s", want, run)
		}
	}
}

// What holds for most tools is said once, before the entries, and a tool with
// words of its own still says them.
func TestTheToolsSectionSaysWhatIsSharedOnce(t *testing.T) {
	t.Parallel()
	for _, role := range domain.Roles() {
		section := Contract(role)
		opening, _, _ := strings.Cut(section, "\n## ")
		for _, shared := range []string{mostTools().Gates, mostTools().Framing} {
			if strings.Count(section, shared) != 1 || !strings.Contains(opening, shared) {
				t.Errorf("%s tools section does not say %q once, before its entries", role, shared)
			}
		}
		for _, entry := range Granted(role) {
			if entry.Tool.Block == mcpcall.Block {
				continue
			}
			if !strings.Contains(section, entry.Tool.Gates) || !strings.Contains(section, entry.Tool.Framing) {
				t.Errorf("%s tools section leaves out what %s says for itself", role, entry.Name)
			}
		}
	}
}

// A capability set narrower than a role's bundle is granted exactly the tools
// whose every required capability it holds, and its whole bundle is granted
// exactly the role's tools.
func TestHeldToolsAreTheToolsTheSetHolds(t *testing.T) {
	t.Parallel()
	bundle, _ := rolecapability.MustDefault().Bundle(domain.RoleArchitect)
	if strings.Join(NamesHeld(bundle.Holds), ",") != strings.Join(Names(domain.RoleArchitect), ",") ||
		ContractHeld(bundle.Holds) != Contract(domain.RoleArchitect) {
		t.Fatal("the architect's whole bundle is not granted exactly the architect's tools")
	}
	var narrowed []capability.Capability
	for _, held := range bundle.Holds {
		if held != capability.ExchangeAsk {
			narrowed = append(narrowed, held)
		}
	}
	names := NamesHeld(narrowed)
	if len(names) != len(Names(domain.RoleArchitect))-1 || strings.Contains(strings.Join(names, ","), string(capability.ExchangeAsk)) {
		t.Fatalf("NamesHeld(without the ask) = %v", names)
	}
	if strings.Contains(ContractHeld(narrowed), "(grant: "+string(capability.ExchangeAsk)+";") {
		t.Fatal("the narrowed contract still describes the ask")
	}
}

// A role that calls a grant's name as a tool has its call read as the grant's
// block, from the table beside the block name check (backend.GrantBlocks). That
// table names every catalog entry's grant and block, exactly, and nothing else.
func TestEveryGrantIsReadAsTheBlockItsEntryNames(t *testing.T) {
	t.Parallel()
	listed := map[string]bool{}
	for _, entry := range Registry().Actions() {
		grant := string(entry.Tool.ID)
		listed[grant] = true
		if block, known := backend.GrantBlocks[grant]; !known || block != entry.Tool.Block {
			t.Errorf("the catalog asks for %s in the %s block, and the table beside the block name check says %q", grant, entry.Tool.Block, block)
		}
		if block, ok := backend.BlockName(grant); !ok || block != entry.Tool.Block {
			t.Errorf("a call named %q is read as %q, %v, want the %s block", grant, block, ok, entry.Tool.Block)
		}
	}
	for grant := range backend.GrantBlocks {
		if !listed[grant] {
			t.Errorf("the table beside the block name check names %s, which the catalog does not list", grant)
		}
	}
}

// The section says, before any entry, that none of them is a tool to call, and
// each entry's heading opens with what it does and the block it is written in,
// naming the grant only after them.
func TestTheToolsSectionNamesTheBlockBeforeTheGrant(t *testing.T) {
	t.Parallel()
	for _, role := range domain.Roles() {
		for name, section := range map[string]string{"conversation": Contract(role), "run": RunContract(role)} {
			opening := "# Blocks this role may write\n\nNone of these is a tool to call: each is a block you write as text at the end of your reply"
			if !strings.HasPrefix(section, opening) {
				t.Errorf("%s %s tools section does not open by saying none is a tool to call:\n%s", role, name, section)
			}
			for _, line := range strings.Split(section, "\n") {
				if strings.HasPrefix(line, "## ") && !strings.Contains(line, ", with the `yoyodyne-") {
					t.Errorf("%s %s heading %q does not name its block after what it does", role, name, line)
				}
			}
		}
	}
	design := ""
	for _, entry := range Registry().Actions() {
		if entry.Tool.ID == capability.ArtifactDesignMutate {
			design = entry.Tool.Heading(entry.Summary)
		}
	}
	want := "## Draft a document through the harness's checked way of writing one, with the `yoyodyne-artifact` block " + action.GrantMark(capability.ArtifactDesignMutate, action.ToolAct)
	if design != want || !strings.HasSuffix(design, "(grant: artifact.design.mutate; makes a change)") {
		t.Fatalf("design write heading = %q, want %q", design, want)
	}
	if !strings.Contains(Contract(domain.RoleArchitect), design+"\n\n") {
		t.Fatalf("the architect's section does not carry the design write heading:\n%s", Contract(domain.RoleArchitect))
	}
}
