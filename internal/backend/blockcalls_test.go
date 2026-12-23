package backend

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Every tool name that opens with the harness's block prefix is a block, with
// hyphens or a provider's underscores, and nothing else is.
func TestABlockNameIsReadAsABlockAndNotATool(t *testing.T) {
	t.Parallel()
	for tool, want := range map[string]string{
		"yoyodyne-artifact":  "yoyodyne-artifact",
		"yoyodyne-memory":    "yoyodyne-memory",
		" Yoyodyne_Tracker ": "yoyodyne-tracker",
		"yoyodyne-":          "",
		"Read":               "",
		"mcp__git__git_log":  "",
	} {
		got, ok := BlockName(tool)
		if got != want || ok != (want != "") {
			t.Errorf("BlockName(%q) = %q, %v, want %q", tool, got, ok, want)
		}
		if kind := ClassifyTool(tool); (kind == ToolKindBlock) != (want != "") {
			t.Errorf("ClassifyTool(%q) = %q", tool, kind)
		}
	}
	for _, policy := range []ToolPolicy{ToolPolicyNone, ToolPolicyInspection, ToolPolicyDeveloper} {
		if policy.Permits(ToolKindBlock, true) {
			t.Errorf("%s permits a block called as a tool", policy)
		}
	}
}

// A tool named after a grant the catalog lists is read as that grant's block,
// in lower case and with a provider's underscores or hyphens standing for the
// dots, and a name that only looks like one is not.
func TestAGrantNameIsReadAsItsBlock(t *testing.T) {
	t.Parallel()
	for tool, want := range map[string]string{
		"artifact.design.mutate":  "yoyodyne-artifact",
		"Artifact_Design_Mutate":  "yoyodyne-artifact",
		"artifact-design-mutate":  "yoyodyne-artifact",
		" work-item.read ":        "yoyodyne-tracker",
		"work_item_read":          "yoyodyne-tracker",
		"report.file":             "yoyodyne-report",
		"repository.ask":          "yoyodyne-reading-helper",
		"artifact.design":         "",
		"artifact.design.mutated": "",
		"artifactdesignmutate":    "",
	} {
		got, ok := BlockName(tool)
		if got != want || ok != (want != "") {
			t.Errorf("BlockName(%q) = %q, %v, want %q", tool, got, ok, want)
		}
		if NamesGrant(tool) != (want != "") {
			t.Errorf("NamesGrant(%q) = %v", tool, NamesGrant(tool))
		}
		if kind := ClassifyTool(tool); (kind == ToolKindBlock) != (want != "") {
			t.Errorf("ClassifyTool(%q) = %q", tool, kind)
		}
	}
	if NamesGrant("yoyodyne-artifact") {
		t.Error("a block's own name was read as a grant's")
	}
}

// No two grants read as one name once the dots, hyphens and underscores are
// read alike, none reads as a tool a provider ships, and every grant's block
// is a block name.
func TestEveryGrantNameIsItsOwn(t *testing.T) {
	t.Parallel()
	seen := map[string]string{}
	for grant, block := range GrantBlocks {
		key := grantKey(grant)
		if other, taken := seen[key]; taken {
			t.Errorf("%s and %s read as the same name %q", grant, other, key)
		}
		seen[key] = grant
		if got, ok := BlockName(block); !ok || got != block || NamesGrant(block) {
			t.Errorf("%s's block %q is not a block name", grant, block)
		}
	}
	for tool := range toolKinds {
		if grant, taken := seen[grantKey(tool)]; taken {
			t.Errorf("the provider tool %q reads as the grant %s", tool, grant)
		}
	}
}

// Only a block-named call keeps what it was handed, unwrapped from a one-field
// object, redacted, and bounded.
func TestOnlyABlockCallKeepsItsContent(t *testing.T) {
	t.Parallel()
	var log ToolCallLog
	log.Start("a", "yoyodyne-artifact", "", "")
	log.Content("a", BlockCallContent([]byte(`{"content":"id: design\nsecret-value"}`), func(s string) string { return strings.ReplaceAll(s, "secret-value", "[REDACTED]") }))
	log.Start("b", "Bash", "", "")
	log.Content("b", "ls")
	calls := log.Calls()
	if calls[0].Content != "id: design\n[REDACTED]" || calls[0].Kind != ToolKindBlock {
		t.Fatalf("block call = %#v", calls[0])
	}
	if calls[1].Content != "" {
		t.Fatalf("a tool call kept its arguments: %#v", calls[1])
	}
	if got := BlockCallContent([]byte(`{"a":1,"b":"x"}`), nil); got != `{"a":1,"b":"x"}` {
		t.Fatalf("BlockCallContent(object) = %q, want the input as it came", got)
	}
	if got := BlockCallContent([]byte(strings.Repeat("x", MaxBlockCallContentBytes+10)), nil); len(got) != MaxBlockCallContentBytes {
		t.Fatalf("BlockCallContent kept %d bytes, want the bound", len(got))
	}
	// A cut that would fall inside a character steps back to its start.
	if got := BlockCallContent([]byte("x"+strings.Repeat("é", MaxBlockCallContentBytes)), nil); len(got) != MaxBlockCallContentBytes-1 || !utf8.ValidString(got) {
		t.Fatalf("BlockCallContent kept %d bytes, valid %v, want a cut on a character boundary", len(got), utf8.ValidString(got))
	}
}

func TestCarriesBlockReadsOnlyAnOpeningFence(t *testing.T) {
	t.Parallel()
	for reply, want := range map[string]bool{
		"prose\n```yoyodyne-artifact\nbody\n```\n":   true,
		"prose\n  ```yoyodyne-artifact  \nbody\n```": true,
		"I will send a yoyodyne-artifact block.":     false,
		"```yoyodyne-artifacts\n```":                 false,
	} {
		if got := CarriesBlock(reply, "yoyodyne-artifact"); got != want {
			t.Errorf("CarriesBlock(%q) = %v, want %v", reply, got, want)
		}
	}
	prompt := HandBackPrompt([]ToolCall{{Tool: "yoyodyne-memory", Content: "remember this"}}, "Send it now.")
	if !strings.Contains(prompt, "```yoyodyne-memory") || !strings.Contains(prompt, "remember this") || !strings.HasSuffix(prompt, "Send it now.\n") {
		t.Fatalf("HandBackPrompt() = %q", prompt)
	}
}
