package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `yoyo status <item>` says what holds an item marked in progress that never
// had a run, and who moves it, as the item's row does. The bd here answers with
// an item under way that has one open piece, and another that a role's
// conversation does.
func TestStatusOfAMarkedItemSaysWhatHoldsIt(t *testing.T) {
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	t.Setenv("BEADS_DIR", "")
	configPath := writeProjectConfig(t, portableConfig)
	bin := t.TempDir()
	whole := `{"id":"ex-whole","title":"The whole","status":"in_progress","priority":2,"issue_type":"task","assignee":"Ada"}`
	piece := `{"id":"ex-whole.1","title":"The piece left","status":"open","priority":2,"issue_type":"task","parent":"ex-whole"}`
	talk := `{"id":"ex-talk","title":"Talk","status":"in_progress","priority":2,"issue_type":"task","assignee":"Ada","metadata":{"yoyodyne_executor":"conversation:architect"}}`
	script := "#!/bin/sh\ncase \"$*\" in\n*show*ex-whole*) echo '[" + whole + "]' ;;\n*show*ex-talk*) echo '[" + talk + "]' ;;\n" +
		"*list*) echo '[" + whole + "," + piece + "," + talk + "]' ;;\n*) echo '[]' ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "bd"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	for id, want := range map[string]string{
		"ex-whole": "ex-whole is held by nobody. Not started, held back. Covered by its own smaller pieces: 1 smaller piece still open. Its first open piece: The piece left (ex-whole.1)\n",
		"ex-talk":  "ex-talk is held by nobody. Not started, held back. Done in a role's conversation. What moves it next: The architect\n",
	} {
		stdout, stderr, code := runCLI(t, "status", "--config", configPath, id)
		if code != 0 || !strings.Contains(stdout, want) || strings.Contains(stdout, "the mark clears") {
			t.Errorf("status %s = %d\n%s\n%s\nwant %q", id, code, stdout, stderr, want)
		}
	}
}
