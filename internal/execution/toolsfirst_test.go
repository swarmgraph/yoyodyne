package execution

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeProgram(t *testing.T, directory, name, content string) string {
	t.Helper()
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestToolsFirstGoesFirstOnceAndOnlyWithTheScriptThere is not parallel: it
// names the process's tools folder, which every launch in this process reads,
// and puts it back before any parallel test runs.
func TestToolsFirstGoesFirstOnceAndOnlyWithTheScriptThere(t *testing.T) {
	defer PutToolsFirst("")
	folder := filepath.Join(t.TempDir(), "path")

	PutToolsFirst(folder)
	if got := WithToolsFirst([]string{"PATH=/usr/bin"}); got[0] != "PATH=/usr/bin" {
		t.Fatalf("a folder with no bd in it went first: %v", got)
	}

	writeProgram(t, folder, "bd", "#!/bin/sh\n"+ToolsFirstMarker+"\n")
	PutToolsFirst(folder)
	once := WithToolsFirst([]string{"HOME=/h", "PATH=/usr/bin:" + folder + ":/bin", "PATH=/second"})
	want := []string{"HOME=/h", "PATH=" + folder + ":/usr/bin:/bin"}
	if strings.Join(once, "\n") != strings.Join(want, "\n") {
		t.Fatalf("WithToolsFirst() = %v, want %v", once, want)
	}
	if twice := WithToolsFirst(once); strings.Join(twice, "\n") != strings.Join(want, "\n") {
		t.Fatalf("WithToolsFirst() applied twice = %v, want it unchanged", twice)
	}
	if got := ExplicitEnvironment([]string{"PATH=/usr/bin", "SLACK_BOT_TOKEN=x"}); strings.Join(got, "\n") != "PATH="+folder+":/usr/bin" {
		t.Fatalf("ExplicitEnvironment() = %v, want the folder first and nothing else added", got)
	}

	PutToolsFirst("")
	if got := WithToolsFirst([]string{"PATH=/usr/bin"}); got[0] != "PATH=/usr/bin" {
		t.Fatalf("a cleared folder still went first: %v", got)
	}
}

// TestPastToolsFirstStepsPastTheScript: the real bd behind the script is found,
// and nothing is stepped past where the script is not first.
func TestPastToolsFirstStepsPastTheScript(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	script := filepath.Join(base, "script")
	real := filepath.Join(base, "real")
	writeProgram(t, script, "bd", "#!/bin/sh\n"+ToolsFirstMarker+"\nexec \"$@\"\n")
	writeProgram(t, real, "bd", "#!/bin/sh\necho real\n")

	found, past := pastToolsFirstOn(script+":"+real, "bd")
	if !past || found != filepath.Join(real, "bd") {
		t.Fatalf("pastToolsFirstOn() = %q, %v, want the real bd past the script", found, past)
	}
	if found, past := pastToolsFirstOn(real+":"+script, "bd"); past {
		t.Fatalf("pastToolsFirstOn() with the real bd first = %q, want nothing stepped past", found)
	}
	if found, past := pastToolsFirstOn(script, "bd"); past {
		t.Fatalf("pastToolsFirstOn() with only the script = %q, want nothing found", found)
	}
}
