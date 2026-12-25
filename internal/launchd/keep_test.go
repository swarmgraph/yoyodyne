package launchd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// keepFixture is a machine for one keeping: a home directory of the test's
// own, a binary and a configuration file that exist, and a fake launchctl.
// Nothing is written under the real home.
type keepFixture struct {
	home      string
	program   string
	config    string
	launchctl *fakeLaunchctl
	agent     *Agent
}

func newKeepFixture(t *testing.T) *keepFixture {
	t.Helper()
	base := t.TempDir()
	f := &keepFixture{home: filepath.Join(base, "home"), launchctl: &fakeLaunchctl{}}
	f.program = writeFile(t, filepath.Join(base, "bin", "yoyo"), "binary")
	f.config = writeFile(t, filepath.Join(base, "calc", ".yoyodyne", "config.yaml"), "config")
	if err := os.MkdirAll(f.home, 0o700); err != nil {
		t.Fatal(err)
	}
	f.agent = AgentFor("calc", Controller{Runner: f.launchctl, UserHomeDir: func() (string, error) { return f.home, nil }, Getuid: func() int { return 501 }})
	return f
}

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (f *keepFixture) spec(program, config, path string) Spec {
	return Spec{
		Label:            f.agent.Label,
		Program:          program,
		Args:             []string{"start", "--foreground", "--config", config},
		WorkingDirectory: filepath.Dir(filepath.Dir(config)),
		Log:              "/state/products/calc/supervisor/supervisor.log",
		Environment:      map[string]string{"PATH": path},
	}
}

func (f *keepFixture) request() KeepRequest {
	return KeepRequest{
		Agent:            f.agent,
		Wanted:           f.spec(f.program, f.config, "/usr/bin:/bin"),
		Config:           f.config,
		GOOS:             "darwin",
		ServicesOn:       true,
		TemporaryFolders: []string{"/nowhere-temporary"},
	}
}

func (f *keepFixture) install(t *testing.T, spec Spec) []byte {
	t.Helper()
	content := Render(spec)
	if err := f.agent.Install(content); err != nil {
		t.Fatal(err)
	}
	return content
}

func (f *keepFixture) onDisk(t *testing.T) ([]byte, bool) {
	t.Helper()
	content, found, err := f.agent.Installed()
	if err != nil {
		t.Fatal(err)
	}
	return content, found
}

// The keeping runs launchctl only to read which jobs are turned off.
func (f *keepFixture) onlyReadLaunchd(t *testing.T) {
	t.Helper()
	for _, command := range f.launchctl.commands {
		if !strings.HasPrefix(command, "launchctl print-disabled ") {
			t.Fatalf("the keeping ran %q; it may only read which jobs are turned off", command)
		}
	}
}

// A missing agent is written, as Render writes the wanted spec, under the
// injected home.
func TestKeepWritesAMissingAgent(t *testing.T) {
	t.Parallel()
	f := newKeepFixture(t)
	request := f.request()
	kept := Keep(context.Background(), request)
	if kept.Outcome != KeepWrote || kept.Reason != KeepMissing || kept.Previous != "" {
		t.Fatalf("Keep() = %+v, want a write of a missing agent", kept)
	}
	content, found := f.onDisk(t)
	if !found || !bytes.Equal(content, Render(request.Wanted)) {
		t.Fatalf("the agent on disk is %q, want the rendered spec", content)
	}
	if !strings.HasPrefix(f.agent.Path, f.home) || kept.Path != f.agent.Path {
		t.Fatalf("the agent was written at %s, outside the injected home %s", f.agent.Path, f.home)
	}
	if !strings.Contains(kept.Says, "because it was missing") || !strings.Contains(kept.Says, "next login") {
		t.Fatalf("Keep() says %q", kept.Says)
	}
	f.onlyReadLaunchd(t)
	if len(f.launchctl.commands) != 1 {
		t.Fatalf("launchctl ran %v, want one read of the jobs turned off", f.launchctl.commands)
	}
}

// A stale agent is replaced: one naming an older binary that still exists,
// one naming a program that does not exist, and one naming another
// configuration file that no longer exists.
func TestKeepReplacesAStaleAgent(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		stale  func(f *keepFixture, t *testing.T) Spec
		reason string
		says   string
	}{
		{
			name: "an older binary path",
			stale: func(f *keepFixture, t *testing.T) Spec {
				old := writeFile(t, filepath.Join(filepath.Dir(f.program), "old", "yoyo"), "old binary")
				return f.spec(old, f.config, "/usr/bin")
			},
			reason: KeepStale,
			says:   "rather than ",
		},
		{
			name: "a program that does not exist",
			stale: func(f *keepFixture, t *testing.T) Spec {
				return f.spec(filepath.Join(f.home, "gone", "yoyo"), f.config, "/usr/bin")
			},
			reason: KeepMissingProgram,
			says:   "which does not exist",
		},
		{
			name: "another configuration file that no longer exists",
			stale: func(f *keepFixture, t *testing.T) Spec {
				return f.spec(f.program, filepath.Join(f.home, "moved", ".yoyodyne", "config.yaml"), "/usr/bin")
			},
			reason: KeepMissingOtherConf,
			says:   "which no longer exists",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			f := newKeepFixture(t)
			old := test.stale(f, t)
			f.install(t, old)
			request := f.request()
			kept := Keep(context.Background(), request)
			if kept.Outcome != KeepWrote || kept.Reason != test.reason {
				t.Fatalf("Keep() = %+v, want a write for %s", kept, test.reason)
			}
			if !strings.Contains(kept.Says, test.says) || !strings.Contains(kept.Previous, old.Program) {
				t.Fatalf("Keep() says %q with previous %q", kept.Says, kept.Previous)
			}
			if content, _ := f.onDisk(t); !bytes.Equal(content, Render(request.Wanted)) {
				t.Fatalf("the stale agent was not replaced:\n%s", content)
			}
			f.onlyReadLaunchd(t)
		})
	}
}

// An agent that differs only in its PATH is the one already installed, and an
// agent another checkout of the product installed, whose configuration file
// exists, is that checkout's. Both are left as they are.
func TestKeepLeavesAnAgentItShouldNotReplace(t *testing.T) {
	t.Parallel()
	t.Run("only its PATH differs", func(t *testing.T) {
		t.Parallel()
		f := newKeepFixture(t)
		before := f.install(t, f.spec(f.program, f.config, "/opt/homebrew/bin:/usr/bin"))
		kept := Keep(context.Background(), f.request())
		if kept.Outcome != KeepLeft || kept.Reason != KeepAlreadyWanted {
			t.Fatalf("Keep() = %+v, want it left as already wanted", kept)
		}
		if content, _ := f.onDisk(t); !bytes.Equal(content, before) {
			t.Fatal("an agent differing only in its PATH was rewritten")
		}
	})
	t.Run("another checkout whose configuration exists", func(t *testing.T) {
		t.Parallel()
		f := newKeepFixture(t)
		other := writeFile(t, filepath.Join(f.home, "github", "calc", ".yoyodyne", "config.yaml"), "other")
		before := f.install(t, f.spec(f.program, other, "/usr/bin"))
		kept := Keep(context.Background(), f.request())
		if kept.Outcome != KeepLeft || kept.Reason != KeepOtherCheckout || !strings.Contains(kept.Says, other) {
			t.Fatalf("Keep() = %+v, want it left as another checkout's", kept)
		}
		if content, _ := f.onDisk(t); !bytes.Equal(content, before) {
			t.Fatal("another checkout's agent was rewritten")
		}
	})
}

// Each condition for writing that does not hold is a skip with its reason,
// and writes nothing.
func TestKeepSkipsWhereAConditionDoesNotHold(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		change func(f *keepFixture, request *KeepRequest)
		reason string
		says   string
	}{
		{"another system", func(_ *keepFixture, r *KeepRequest) { r.GOOS = "linux" }, KeepNotMacOS, "no launchd"},
		{"services turned off", func(_ *keepFixture, r *KeepRequest) { r.ServicesOn = false }, KeepServicesOff, "turns no service on"},
		{"turned off in launchd", func(f *keepFixture, _ *KeepRequest) {
			f.launchctl.disabled = "disabled services = {\n\t\"com.yoyodyne.supervisor.calc\" => disabled\n}\n"
		}, KeepTurnedOff, "turned off"},
		{"declined by a person", func(_ *keepFixture, r *KeepRequest) { r.Declined = true }, KeepDeclined, "declined"},
		{"a configuration under a temporary folder", func(f *keepFixture, r *KeepRequest) {
			r.TemporaryFolders = []string{filepath.Dir(filepath.Dir(r.Config))}
		}, KeepTemporaryFolder, "the configuration"},
		{"a binary under a temporary folder", func(f *keepFixture, r *KeepRequest) {
			r.TemporaryFolders = []string{filepath.Dir(r.Wanted.Program)}
		}, KeepTemporaryFolder, "the binary"},
		{"the fourth write in 24 hours", func(_ *keepFixture, r *KeepRequest) { r.WritesADay = MaxWritesADay }, KeepWriteLimit, "put back 3 times"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			f := newKeepFixture(t)
			request := f.request()
			test.change(f, &request)
			kept := Keep(context.Background(), request)
			if kept.Outcome != KeepSkipped || kept.Reason != test.reason || !strings.Contains(kept.Says, test.says) {
				t.Fatalf("Keep() = %+v, want a skip for %s saying %q", kept, test.reason, test.says)
			}
			if _, found := f.onDisk(t); found {
				t.Fatal("a skipped keeping wrote the agent")
			}
			f.onlyReadLaunchd(t)
		})
	}
}

// A failed write, and a list of turned-off jobs that cannot be read, are
// failures with their reasons, and nothing is written.
func TestKeepRecordsAFailure(t *testing.T) {
	t.Parallel()
	t.Run("the write fails", func(t *testing.T) {
		t.Parallel()
		f := newKeepFixture(t)
		// The launch agents folder cannot be written to, so the file is read
		// as missing and its write is refused.
		folder := filepath.Join(f.home, "Library", "LaunchAgents")
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(folder, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
		kept := Keep(context.Background(), f.request())
		if kept.Outcome != KeepFailed || kept.Reason != KeepWriteFailed || !strings.Contains(kept.Says, "could not write the launch agent at "+f.agent.Path) {
			t.Fatalf("Keep() = %+v, want a failed write", kept)
		}
	})
	t.Run("launchd's list cannot be read", func(t *testing.T) {
		t.Parallel()
		f := newKeepFixture(t)
		f.launchctl.refuse = "Operation not permitted"
		kept := Keep(context.Background(), f.request())
		if kept.Outcome != KeepFailed || kept.Reason != KeepDisabledUnread || !strings.Contains(kept.Says, "Operation not permitted") {
			t.Fatalf("Keep() = %+v, want a failure to read launchd", kept)
		}
		if _, found := f.onDisk(t); found {
			t.Fatal("the agent was written though launchd's list could not be read")
		}
	})
}

// The default temporary folders hold the system's own.
func TestTemporaryFoldersHoldTheSystemTemporaryFolder(t *testing.T) {
	t.Parallel()
	folders := TemporaryFolders()
	if _, under := underAny(filepath.Join(os.TempDir(), "scratch", "config.yaml"), folders); !under {
		t.Fatalf("TemporaryFolders() = %v, which misses %s", folders, os.TempDir())
	}
	if _, under := underAny("/private/var/folders/xy/T/yoyo", folders); !under {
		t.Fatal("/private/var/folders is not a temporary folder")
	}
	if _, under := underAny("/tmpfoo/config.yaml", folders); under {
		t.Fatal("/tmpfoo is read as under /tmp")
	}
}
