package harnesssecrets

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	envBot = "xoxb-not-a-real-token"
	envApp = "xapp-not-a-real-token"
	// bothTokens assigns the pair the two ways an operator writes them.
	bothTokens = "export SLACK_BOT_TOKEN=\"" + envBot + "\"\nSLACK_APP_TOKEN=" + envApp + " # app-level\n"
)

type slackEnvWorld struct {
	t           *testing.T
	home, state string
	file        string
	secrets     *runstate.HarnessSecrets
}

func newSlackEnvWorld(t *testing.T, contents string, mode os.FileMode) *slackEnvWorld {
	t.Helper()
	w := &slackEnvWorld{t: t, home: t.TempDir(), state: filepath.Join(t.TempDir(), "state")}
	w.file = SlackEnvFile(w.home, "example")
	if err := os.MkdirAll(filepath.Dir(w.file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.file, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(w.file, mode); err != nil {
		t.Fatal(err)
	}
	secrets, err := runstate.NewHarnessSecrets(w.state)
	if err != nil {
		t.Fatal(err)
	}
	w.secrets = secrets
	return w
}

// move runs the move as a start does and refuses a token in what it said.
func (w *slackEnvWorld) move() string {
	w.t.Helper()
	said := strings.Join(MoveSlackEnv(context.Background(), w.home, w.state, "example"), "\n")
	for _, token := range []string{envBot, envApp, "xoxb-another"} {
		if strings.Contains(said, token) {
			w.t.Fatalf("the move printed a token: %s", said)
		}
	}
	return said
}

func (w *slackEnvWorld) stored(name, want string) {
	w.t.Helper()
	got, err := w.secrets.Secret(context.Background(), name)
	if want == "" {
		if err == nil {
			w.t.Fatalf("%s was stored, want nothing written", name)
		}
		return
	}
	if err != nil || got != want {
		w.t.Fatalf("%s reads %q, %v; want %q", name, got, err, want)
	}
}

func (w *slackEnvWorld) holds(want string, mode os.FileMode) {
	w.t.Helper()
	got, err := os.ReadFile(w.file)
	if err != nil || string(got) != want {
		w.t.Fatalf("slack.env holds %q, %v; want %q", got, err, want)
	}
	info, err := os.Stat(w.file)
	if err != nil || info.Mode().Perm() != mode {
		w.t.Fatalf("slack.env is %v, %v; want mode %#o", info, err, mode)
	}
}

func TestAFileHoldingOnlyTheTokensIsMovedAndRemoved(t *testing.T) {
	t.Parallel()
	w := newSlackEnvWorld(t, "# the pair\n\n"+bothTokens+"export YOYO_SLACK_SECRET_NAMESPACE=example\n", 0o600)
	said := w.move()
	w.stored("yoyo-slack-bot.example", envBot)
	w.stored("yoyo-slack-app.example", envApp)
	if _, err := os.Lstat(w.file); !os.IsNotExist(err) {
		t.Fatalf("the file is still there: %v", err)
	}
	for _, want := range []string{"moved", w.file, w.secrets.Path("yoyo-slack-bot.example"), w.secrets.Path("yoyo-slack-app.example"), "removed that file"} {
		if !strings.Contains(said, want) {
			t.Errorf("the move said %q, want %q in it", said, want)
		}
	}
	if again := w.move(); again != "" {
		t.Errorf("a second start said %q, want nothing", again)
	}
}

// The mode is one the usual umask would narrow, so keeping it is shown rather
// than got by chance.
func TestEveryOtherLineAndTheModeAreKept(t *testing.T) {
	t.Parallel()
	w := newSlackEnvWorld(t, "# mine\n"+bothTokens+"\nexport OTHER='kept  as is'\nLAST=1", 0o666)
	if said := w.move(); !strings.Contains(said, "leaving the rest") {
		t.Fatalf("the move said %q", said)
	}
	w.stored("yoyo-slack-bot.example", envBot)
	w.stored("yoyo-slack-app.example", envApp)
	w.holds("# mine\n\nexport OTHER='kept  as is'\nLAST=1", 0o666)
}

func TestADisagreeingServicesFileStopsTheMoveWithNothingChanged(t *testing.T) {
	t.Parallel()
	w := newSlackEnvWorld(t, bothTokens, 0o600)
	// The second of the two disagrees, so a move that wrote as it went would
	// have stored the first.
	if err := w.secrets.Write("yoyo-slack-app.example", "xoxb-another"); err != nil {
		t.Fatal(err)
	}
	if said := w.move(); !strings.Contains(said, "different token") {
		t.Fatalf("the move said %q", said)
	}
	w.holds(bothTokens, 0o600)
	w.stored("yoyo-slack-bot.example", "")
	w.stored("yoyo-slack-app.example", "xoxb-another")
	report, found, err := InspectSlackEnv(context.Background(), w.home, w.state, "example")
	if err != nil || !found || strings.Join(report.Disagreeing, " ") != "yoyo-slack-app.example" {
		t.Fatalf("InspectSlackEnv() = %+v, %v, %v; want the app token's file named", report, found, err)
	}
}

func TestAFailedWriteLeavesTheFileAndTheNextStartMovesIt(t *testing.T) {
	t.Parallel()
	w := newSlackEnvWorld(t, bothTokens, 0o640)
	// The bot token is already there and the folder takes no new file, so the
	// move fails between the two.
	if err := w.secrets.Write("yoyo-slack-bot.example", envBot); err != nil {
		t.Fatal(err)
	}
	folder := runstate.HarnessSecretsFolder(w.state)
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	if said := w.move(); !strings.Contains(said, "tried again at the next start") {
		t.Fatalf("the move said %q", said)
	}
	w.holds(bothTokens, 0o640)
	w.stored("yoyo-slack-app.example", "")

	if err := os.Chmod(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if said := w.move(); !strings.HasPrefix(said, "moved") {
		t.Fatalf("the next start said %q", said)
	}
	w.stored("yoyo-slack-app.example", envApp)
}

// failingReadBack is the real store, except that once a secret has been written
// its reading answers as the test says.
type failingReadBack struct {
	secretStore
	name    string
	value   string
	err     error
	written map[string]bool
}

func (s *failingReadBack) Write(name, value string) error {
	s.written[name] = true
	return s.secretStore.Write(name, value)
}

func (s *failingReadBack) Secret(ctx context.Context, name string) (string, error) {
	if name == s.name && s.written[name] {
		return s.value, s.err
	}
	return s.secretStore.Secret(ctx, name)
}

// Both files are written, and one of them, either one, does not read back as
// what was written: the tokens stay in slack.env until a start on which both do.
func TestTheTokensStayUntilBothFilesReadBack(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"yoyo-slack-bot.example", "yoyo-slack-app.example"} {
		for how, store := range map[string]failingReadBack{
			"cannot be read":          {err: errors.New("input/output error")},
			"holds a different value": {value: "xoxb-another"},
		} {
			t.Run(name+" "+how, func(t *testing.T) {
				t.Parallel()
				contents := bothTokens + "OTHER=1\n"
				w := newSlackEnvWorld(t, contents, 0o640)
				store.secretStore, store.name, store.written = w.secrets, name, map[string]bool{}
				said := strings.Join(moveSlackEnv(context.Background(), w.home, w.state, "example",
					func(string) (secretStore, error) { return &store, nil }), "\n")
				if len(store.written) != 2 {
					t.Fatalf("wrote %v, want both files written before the read-back failed", store.written)
				}
				if !strings.HasPrefix(said, "left the Slack tokens in "+w.file) || !strings.Contains(said, "tried again at the next start") {
					t.Fatalf("the move said %q", said)
				}
				for _, token := range []string{envBot, envApp, "xoxb-another"} {
					if strings.Contains(said, token) {
						t.Fatalf("the move printed a token: %s", said)
					}
				}
				w.holds(contents, 0o640)

				if said := w.move(); !strings.HasPrefix(said, "moved") {
					t.Fatalf("the next start said %q", said)
				}
				w.holds("OTHER=1\n", 0o640)
			})
		}
	}
}

func TestAFileThatCannotBeRewrittenIsLeftWholeAndClearedAtTheNextStart(t *testing.T) {
	t.Parallel()
	contents := bothTokens + "OTHER=1\n"
	w := newSlackEnvWorld(t, contents, 0o600)
	folder := filepath.Dir(w.file)
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	if said := w.move(); !strings.Contains(said, "tried again at the next start") {
		t.Fatalf("the move said %q", said)
	}
	w.holds(contents, 0o600)
	w.stored("yoyo-slack-app.example", envApp)

	if err := os.Chmod(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	w.move()
	w.holds("OTHER=1\n", 0o600)
}

// A file whose tokens cannot be told, or that a link stands in for, is left
// and said, and one with no token is not mentioned.
func TestAFileTheMoveCannotReadPlainlyIsLeft(t *testing.T) {
	t.Parallel()
	for name, contents := range map[string]string{
		"one token":                "SLACK_BOT_TOKEN=" + envBot + "\nSLACK_APP_TOKEN=\n",
		"an expansion":             "SLACK_BOT_TOKEN=$(cat somewhere)\nSLACK_APP_TOKEN=" + envApp + "\n",
		"two on one line":          "export SLACK_BOT_TOKEN=" + envBot + " SLACK_APP_TOKEN=" + envApp + "\n",
		"a token after a command":  bothTokens + "true; SLACK_BOT_TOKEN=" + envBot + "\n",
		"two different bot tokens": "SLACK_BOT_TOKEN=xoxb-another\n" + bothTokens,
	} {
		w := newSlackEnvWorld(t, contents, 0o600)
		if said := w.move(); !strings.HasPrefix(said, "left") {
			t.Errorf("%s: the move said %q, want the file left", name, said)
		}
		w.holds(contents, 0o600)
		w.stored("yoyo-slack-bot.example", "")
		w.stored("yoyo-slack-app.example", "")
	}

	linked := newSlackEnvWorld(t, bothTokens, 0o600)
	target := linked.file + ".real"
	if err := os.Rename(linked.file, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, linked.file); err != nil {
		t.Fatal(err)
	}
	if said := linked.move(); !strings.HasPrefix(said, "left") {
		t.Errorf("a link: the move said %q", said)
	}
	linked.holds(bothTokens, 0o600)

	none := newSlackEnvWorld(t, "# SLACK_BOT_TOKEN=\nexport SLACK_BOT_TOKEN=\nMY_SLACK_APP_TOKEN=x\n", 0o600)
	if said := none.move(); said != "" {
		t.Errorf("a file with no token: the move said %q", said)
	}
}
