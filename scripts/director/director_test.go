package director

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

// RootVariable names the temporary root scripts/director/validate.sh makes
// for a validation and removes afterwards, and YoyoVariable the yoyo binary it
// built there. Without them the validation does not run, so nothing here is
// ever written anywhere the script did not make.
const (
	RootVariable = "YOYODYNE_DIRECTOR_VALIDATION_ROOT"
	YoyoVariable = "YOYODYNE_DIRECTOR_VALIDATION_YOYO"
)

// The two factories. Each is a real project in the temporary machine home,
// bound to a Git repository of its own and run by the yoyo binary the script
// built, so every command the director runs in it is answered by that
// factory's own code. Each factory's launch agent names a stand-in for that
// binary (standIn), which passes every command to it unless a check has told
// it to answer one differently: a running supervisor, a provider that is
// logged out, a command that never answers. Nothing a check needs is answered
// by the director's own code.
var factoryIDs = []string{"shop", "mill"}

type factory struct {
	id, repository, config, control, standIn, agent string
}

type world struct {
	root, yoyo, home string
	factories        map[string]*factory
}

// check is one line under "What a reviewer can check", by number.
type check struct {
	name string
	run  func(t *testing.T, w *world)
}

var reviewerChecks = []check{
	{"01 with one factory stopped, director status shows it Stopped and the other as it is, each with its own brief lines", checkStatus},
	{"02 a factory whose status command times out is Not readable, with the error", checkTimeout},
	{"03 with the provider logged out, one desktop notification names every paused factory and no provider is called", checkLoggedOut},
	{"04 a stop for one reading raises no alert, a stop for two raises one, and recovery one more", checkTwoReadings},
	{"05 director waiting lists each factory's decisions with reasons and commands, and offers no way to take one", checkWaiting},
	{"06 director documents prints each factory's tree byte for byte, carries it whole in JSON, shows a failing factory's error, and changes no file", checkDocuments},
	{"07 director update asks every factory at once, and a factory cutting a release refuses while the other moves", checkUpdate},
	{"08 item live gives each answer for live_check, person and merged, and no setting needs a person's record", checkItemLive},
	{"09 an item held behind the other factory's item is passed over naming it, released once it is live, and held while unreadable or named on another machine", checkHeld},
	{"10 one place in the code turns a factory into a running command, and every reader calls it", checkOneReach},
	{"11 a part asked for reaches the Lead Product Manager as a report addressed to her, and her handling is read back into the change", checkPartAsk},
	{"12 alerts.json, a change record and a marker hold factory names and no path or process id", checkNothingLocalKept},
	{"13 the AI director, told to approve a document, has no tool to do it", checkNoApproval},
}

// TestDirector runs every check against one machine home, putting each
// factory back to answering through its own binary between them.
func TestDirector(t *testing.T) {
	root, yoyo := os.Getenv(RootVariable), os.Getenv(YoyoVariable)
	if root == "" || yoyo == "" {
		t.Skipf("the director's validation runs only from scripts/director/validate.sh, which sets %s and %s", RootVariable, YoyoVariable)
	}
	if !filepath.IsAbs(root) {
		t.Fatalf("%s is %q, which is not an absolute path", RootVariable, root)
	}
	w := setUp(t, root, yoyo)
	for _, c := range reviewerChecks {
		w.reset(t)
		t.Run(c.name, func(t *testing.T) { c.run(t, w) })
	}
}

func setUp(t *testing.T, root, yoyo string) *world {
	t.Helper()
	w := &world{root: root, yoyo: yoyo, factories: map[string]*factory{}}
	agents := filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents")
	for _, id := range factoryIDs {
		f := &factory{
			id:         id,
			repository: filepath.Join(root, "factories", id),
			control:    filepath.Join(root, "control", id),
			standIn:    filepath.Join(root, "bin", id+"-yoyo"),
			agent:      filepath.Join(agents, "com.yoyodyne.supervisor."+id+".plist"),
		}
		f.config = filepath.Join(f.repository, ".yoyodyne", "config.yaml")
		write(t, f.config, "version: 1\nproduct:\n  id: "+id+"\n  repository: .\napprovals:\n  brief: human\n  goals: human\n  designs: automatic\n  integration: human\nchecks:\n  - \"true\"\nagents:\n  developer:\n    role: developer\n    backend: claude-code\n    model: opus\n")
		write(t, filepath.Join(f.repository, "README.md"), "# "+id+"\n\nA throwaway factory for the director's validation.\n")
		for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"-c", "user.name=Validation", "-c", "user.email=validation@example.invalid", "commit", "-q", "-m", "start " + id}} {
			run(t, f.repository, "git", args...)
		}
		write(t, f.standIn, standIn(f.control, yoyo))
		if err := os.Chmod(f.standIn, 0o755); err != nil {
			t.Fatal(err)
		}
		w.factories[id] = f
		w.nameBinary(t, f, f.standIn)
		// The first command a project runs binds it in the machine home, which
		// is what `yoyo project list` then names.
		run(t, f.repository, yoyo, "status", "--json", "--config", f.config)
	}
	var listing director.Listing
	if err := json.Unmarshal(run(t, root, yoyo, "project", "list", "--json"), &listing); err != nil || len(listing.Projects) != len(factoryIDs) {
		t.Fatalf("the machine home lists %+v (%v), want the two factories", listing.Projects, err)
	}
	w.home = listing.Home
	return w
}

// nameBinary writes the factory's launch agent naming binary, as setup
// installs one, so the director reaches the factory the way it reaches any.
func (w *world) nameBinary(t *testing.T, f *factory, binary string) {
	t.Helper()
	var plist strings.Builder
	plist.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<plist version=\"1.0\"><dict><key>Label</key><string>com.yoyodyne.supervisor." + f.id + "</string><key>ProgramArguments</key><array>")
	for _, arg := range []string{binary, "start", "--foreground", "--config", f.config} {
		plist.WriteString("<string>")
		_ = xml.EscapeText(&plist, []byte(arg))
		plist.WriteString("</string>")
	}
	plist.WriteString("</array></dict></plist>\n")
	write(t, f.agent, plist.String())
}

// reset puts both factories back to answering through their own binary and
// forgets what the director's watch told, so no check depends on another.
func (w *world) reset(t *testing.T) {
	t.Helper()
	for _, f := range w.factories {
		if err := os.RemoveAll(f.control); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(f.control, 0o755); err != nil {
			t.Fatal(err)
		}
		w.nameBinary(t, f, f.standIn)
	}
	for _, name := range []string{director.AlertsFile, director.CallsFile, director.TurnsFile, director.ConversationFile} {
		_ = os.Remove(filepath.Join(w.home, director.DirectoryName, name))
	}
}

// answer has the factory answer one command with what is given rather than
// through its own binary: key is the command's first word, or live-<item> for
// `yoyo item live <item>`; how is "json" for an answer, "fail" for a failure
// with that message, "hang" for a command that never answers, and "meet" to
// wait, before answering, until the factory whose control directory the text
// names has been asked too.
func (f *factory) answer(t *testing.T, key, how, text string) {
	t.Helper()
	write(t, filepath.Join(f.control, key+"."+how), text)
}

// answers has the factory give each answer in turn, the last one from then on.
func (f *factory) answers(t *testing.T, key string, texts ...string) {
	t.Helper()
	for index, text := range texts {
		write(t, filepath.Join(f.control, key+".seq", string(rune('a'+index))), text)
	}
}

// standIn is the binary a factory's launch agent names. It passes every
// command to the factory's own yoyo binary unless told otherwise, and every
// wait in it ends by itself.
func standIn(control, yoyo string) string {
	return `#!/bin/bash
control=` + shellQuote(control) + `
key="$1"
if [ "$1" = item ] && [ "$2" = live ]; then key="live-$3"; fi
if [ -e "$control/$key.hang" ]; then
  end=$(( $(date +%s) + 20 )); while [ "$(date +%s)" -lt "$end" ]; do sleep 1; done; exit 1
fi
if [ -e "$control/$key.fail" ]; then cat "$control/$key.fail" >&2; exit 1; fi
if [ -e "$control/$key.meet" ]; then
  other="$(cat "$control/$key.meet")"; rm -f "$control/$key.meet"; : > "$control/$key.started"
  end=$(( $(date +%s) + 10 ))
  until [ -e "$other/$key.started" ]; do
    if [ "$(date +%s)" -ge "$end" ]; then echo '{"error":"the other factory was not asked at the same time"}'; exit 1; fi
    sleep 0.1
  done
fi
if [ -d "$control/$key.seq" ]; then
  set -- "$control/$key.seq"/*; cat "$1"; if [ "$#" -gt 1 ]; then rm -f "$1"; fi; exit 0
fi
if [ -e "$control/$key.json" ]; then cat "$control/$key.json"; exit 0; fi
exec ` + shellQuote(yoyo) + ` "$@"
`
}

// status is a `yoyo status --json` answer in the shape a factory's own build
// gives it, for a factory whose standing a check sets.
func status(t *testing.T, supervisor bool, brief string, more map[string]any) string {
	t.Helper()
	standing := map[string]any{"services": map[string]any{"supervisor_running": supervisor}}
	for key, value := range more {
		standing[key] = value
	}
	encoded, err := json.Marshal(map[string]any{"standing": standing, "standing_brief": brief})
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func (w *world) reader() director.Reader {
	return director.Reader{Self: w.yoyo, Run: director.RunCommand, Locate: director.LaunchAgent}
}

// cli runs the director's own command, as the operator types it.
func (w *world) cli(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	command := exec.Command(w.yoyo, args...)
	command.Dir = w.root
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("yoyo %s could not be run: %v", strings.Join(args, " "), err)
	}
	return stdout.String(), stderr.String(), code
}

func run(t *testing.T, dir, name string, args ...string) []byte {
	t.Helper()
	command := exec.Command(name, args...)
	command.Dir = dir
	var stderr bytes.Buffer
	command.Stderr = &stderr
	out, err := command.Output()
	if err != nil {
		t.Fatalf("%s %s: %v: %s", name, strings.Join(args, " "), err, stderr.String())
	}
	return out
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

func background() context.Context { return context.Background() }
