package harnesssecrets

// Moving the Slack tokens out of the environment file under the operator's home
// (docs/decisions/harness-secrets-out-of-the-keychain.md, point 5). The file is
// under the home every session is given and outside the one folder every session
// is refused, so a token in it is one any session can likely read.
//
// The move at start and `yoyo doctor` both work from one reading of the file
// (planSlackEnv), so what the diagnosis says the next start will do is what it
// does.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/slack"
)

const slackEnvName = "slack.env"

// maxSlackEnvBytes bounds the file, so one that is not a few lines of
// assignments is left alone rather than read whole.
const maxSlackEnvBytes = 64 << 10

// SlackEnvFile is where earlier guides had an operator keep a product's Slack
// tokens. It is that one path, whatever XDG_CONFIG_HOME says, because it is the
// one the guides named.
func SlackEnvFile(home string, product domain.ProductID) string {
	return filepath.Join(home, ".config", "yoyo", string(product), slackEnvName)
}

// SlackEnvReport is what the file holds and what the next start will do about
// it. It names variables, secrets and files and never a value.
type SlackEnvReport struct {
	File string
	// Assigned names the token variables the file gives a value.
	Assigned []string
	// Disagreeing names each secret whose services file holds a different
	// token from the environment file's, which stops the move.
	Disagreeing []string
	// Blocked says why the next start will not move the tokens, and is empty
	// where it will.
	Blocked string
}

// InspectSlackEnv reports on the file, and false where there is none or it
// assigns no token. An error is a file that is there and could not be read.
func InspectSlackEnv(ctx context.Context, home, stateRoot string, product domain.ProductID) (SlackEnvReport, bool, error) {
	plan, err := planSlackEnv(ctx, home, stateRoot, product, openSecretStore)
	if err != nil || plan == nil {
		return SlackEnvReport{File: SlackEnvFile(home, product)}, err != nil, err
	}
	defer plan.folder.Close()
	return plan.report, true, nil
}

// secretStore is what the move needs of the services folder's secret files. The
// harness's is runstate.HarnessSecrets; a test stands in its own to fail the
// read-back after a write that succeeded.
type secretStore interface {
	Secret(ctx context.Context, name string) (string, error)
	Write(name, value string) error
	Path(name string) string
}

func openSecretStore(stateRoot string) (secretStore, error) {
	return runstate.NewHarnessSecrets(stateRoot)
}

// slackEnvPlan is one reading of a file that assigns a token.
type slackEnvPlan struct {
	report  SlackEnvReport
	folder  *repowrite.PinnedRoot
	mode    fs.FileMode
	content []byte
	tokens  slack.EnvFileTokens
	secrets secretStore
	// values are the two secrets to be in the services folder, by name, and
	// absent the ones not there yet.
	values map[string]string
	absent []string
}

// planSlackEnv reads the file and the services files beside it, and changes
// nothing. It answers nil where there is nothing to say: no file, or one that
// assigns no token. The caller closes the plan's folder.
func planSlackEnv(ctx context.Context, home, stateRoot string, product domain.ProductID, open func(string) (secretStore, error)) (*slackEnvPlan, error) {
	if home == "" {
		return nil, nil
	}
	path := SlackEnvFile(home, product)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		return nil, err
	}
	// Every folder below the home is opened as itself, so a link there is
	// refused and the rewrite can land nowhere but where the file was read.
	folder, err := repowrite.OpenPinnedRoot(filepath.Dir(SlackEnvFile(resolved, product)))
	if err != nil {
		return nil, err
	}
	plan := &slackEnvPlan{folder: folder, report: SlackEnvReport{File: path}}
	if err := plan.read(); err != nil {
		folder.Close()
		return nil, err
	}
	if len(plan.report.Assigned) == 0 {
		folder.Close()
		return nil, nil
	}
	plan.compare(ctx, stateRoot, product, open)
	return plan, nil
}

func (p *slackEnvPlan) read() error {
	info, err := p.folder.Lstat(slackEnvName)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("it is a link or something else that is not a regular file, and is not followed")
	}
	if info.Size() > maxSlackEnvBytes {
		return fmt.Errorf("it is larger than %d bytes, which is not a file of two tokens", maxSlackEnvBytes)
	}
	p.mode = info.Mode().Perm()
	if p.content, err = p.folder.ReadFile(slackEnvName); err != nil {
		return err
	}
	p.tokens = slack.ReadEnvFileTokens(p.content)
	p.report.Assigned = p.tokens.Assigned
	return nil
}

// compare settles whether the tokens can be moved, looking at both services
// files before either is written.
func (p *slackEnvPlan) compare(ctx context.Context, stateRoot string, product domain.ProductID, open func(string) (secretStore, error)) {
	switch {
	case len(p.tokens.Unclear) > 0:
		p.report.Blocked = fmt.Sprintf("the value it gives %s cannot be told without running it: write each on one line of its own, once, as NAME=value", strings.Join(p.tokens.Unclear, " and "))
		return
	case len(p.tokens.Assigned) < 2:
		p.report.Blocked = fmt.Sprintf("it assigns only %s, and the two tokens are moved together", p.tokens.Assigned[0])
		return
	}
	secrets, err := open(stateRoot)
	if err != nil {
		p.report.Blocked = err.Error()
		return
	}
	p.secrets = secrets
	bot, app := slack.BotSecret(product), slack.AppSecret(product)
	p.values = map[string]string{bot: p.tokens.Bot, app: p.tokens.App}
	for _, name := range []string{bot, app} {
		held, err := secrets.Secret(ctx, name)
		if err == nil {
			if held != p.values[name] {
				p.report.Disagreeing = append(p.report.Disagreeing, name)
			}
			continue
		}
		info, look := os.Lstat(secrets.Path(name))
		if errors.Is(look, fs.ErrNotExist) || look == nil && info.Mode().IsRegular() && info.Size() == 0 {
			p.absent = append(p.absent, name)
			continue
		}
		// Something is there that cannot be read, and it may be a different
		// token, so it is not written over.
		p.report.Blocked = err.Error()
	}
	if len(p.report.Disagreeing) > 0 {
		files := make([]string, 0, len(p.report.Disagreeing))
		for _, name := range p.report.Disagreeing {
			files = append(files, secrets.Path(name))
		}
		p.report.Blocked = fmt.Sprintf("%s already holds a different token, and which one is right is yours to say; `yoyo doctor` gives the command that stores it", strings.Join(files, " and "))
	}
}

// MoveSlackEnv moves the tokens the environment file assigns into their files
// in the services folder, reads both back, and only then takes the two
// assignments out of the environment file, removing it where nothing else worth
// keeping is in it. It says in plain words what it moved or why it left the
// file, naming no value, and says nothing where there was nothing to move. It
// runs as the product's supervisor starts, and is safe to run again: whatever
// stops it, the environment file is as it was and the next start tries again.
func MoveSlackEnv(ctx context.Context, home, stateRoot string, product domain.ProductID) []string {
	return moveSlackEnv(ctx, home, stateRoot, product, openSecretStore)
}

func moveSlackEnv(ctx context.Context, home, stateRoot string, product domain.ProductID, open func(string) (secretStore, error)) []string {
	file := SlackEnvFile(home, product)
	plan, err := planSlackEnv(ctx, home, stateRoot, product, open)
	if err != nil {
		return []string{fmt.Sprintf("left %s as it is, so any Slack token in it was not moved: %v", file, err)}
	}
	if plan == nil {
		return nil
	}
	defer plan.folder.Close()
	if plan.report.Blocked != "" {
		return []string{fmt.Sprintf("left the Slack tokens in %s: %s", file, plan.report.Blocked)}
	}
	if err := plan.store(ctx); err != nil {
		return []string{fmt.Sprintf("left the Slack tokens in %s, to be tried again at the next start: %v", file, err)}
	}
	if err := plan.clear(); err != nil {
		return []string{fmt.Sprintf("left the Slack tokens in %s, though both are now in the services folder, which is where the harness reads them; taking them out is tried again at the next start: %v", file, err)}
	}
	became := "took their two lines out of that file, leaving the rest of it as it was"
	if plan.tokens.Disposable {
		became = "removed that file, which held nothing else"
	}
	return []string{fmt.Sprintf("moved this product's two Slack tokens out of %s, where any session the harness starts can likely read them, into %s and %s, readable by their owner alone, and %s",
		file, plan.secrets.Path(slack.BotSecret(product)), plan.secrets.Path(slack.AppSecret(product)), became)}
}

// store writes the services files not there yet and reads both back.
func (p *slackEnvPlan) store(ctx context.Context) error {
	for _, name := range p.absent {
		if err := p.secrets.Write(name, p.values[name]); err != nil {
			return err
		}
	}
	for name, value := range p.values {
		back, err := p.secrets.Secret(ctx, name)
		if err != nil {
			return err
		}
		if back != value {
			return fmt.Errorf("%s was read back holding something else", p.secrets.Path(name))
		}
	}
	return nil
}

// clear takes the token assignments out of the environment file.
func (p *slackEnvPlan) clear() error {
	now, err := p.folder.ReadFile(slackEnvName)
	if err != nil {
		return err
	}
	if !bytes.Equal(now, p.content) {
		return errors.New("the file changed while its tokens were being moved")
	}
	if p.tokens.Disposable {
		return p.folder.Remove(slackEnvName)
	}
	return p.folder.ReplaceFile(slackEnvName, p.tokens.Rest, p.mode)
}
