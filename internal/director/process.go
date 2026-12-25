package director

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/launchd"
)

// maxAnswerBytes bounds what is kept of one command's answer. A status answer
// past it is not readable, rather than cut into JSON that does not parse.
const maxAnswerBytes = 64 << 20

// RunCommand runs one command through the harness's process runner, which
// leads a process group of its own and ends the whole group when the time
// limit passes, and answers its standard output byte for byte. It carries this
// process's environment, with OnBehalfOfVariable set where Command named who
// the command is for.
func RunCommand(ctx context.Context, name string, args []string, dir string, limit time.Duration) ([]byte, error) {
	out := &boundedBuffer{limit: maxAnswerBytes}
	var environment []string
	if words := OnBehalfOfIn(ctx); words != "" {
		environment = append(os.Environ(), OnBehalfOfVariable+"="+words)
	}
	result, err := execution.OSProcessRunner{}.Run(ctx, execution.Command{
		Name:      name,
		Args:      args,
		Dir:       dir,
		Env:       environment,
		Timeout:   limit,
		RawStdout: out,
	}, nil)
	if out.over {
		return nil, fmt.Errorf("its answer was larger than %d bytes", maxAnswerBytes)
	}
	if result.Status == execution.ProcessTimedOut {
		return out.Bytes(), fmt.Errorf("it did not answer within %s", limit)
	}
	if err != nil {
		return out.Bytes(), err
	}
	if result.ExitCode != 0 || result.Status != execution.ProcessSucceeded {
		said := strings.TrimSpace(result.StderrTail)
		if said == "" {
			said = strings.TrimSpace(result.Stderr)
		}
		if said != "" {
			return out.Bytes(), fmt.Errorf("it exited with status %d: %s", result.ExitCode, lastLine(said))
		}
		return out.Bytes(), fmt.Errorf("it exited with status %d", result.ExitCode)
	}
	return out.Bytes(), nil
}

// LaunchAgent finds a factory's binary in its launch agent on macOS, which
// names the binary its supervisor is started from and the configuration it
// reads. The agent lives in the user's launch agents directory, not in the
// factory's state directory. A factory with no launch agent is not found.
func LaunchAgent(projectID string) (Located, bool, error) {
	if err := domain.ValidateIdentifier("project id", projectID); err != nil {
		return Located{}, false, err
	}
	agent := launchd.AgentFor(domain.ProductID(projectID), launchd.Controller{UserHomeDir: os.UserHomeDir})
	content, found, err := agent.Installed()
	if err != nil || !found {
		return Located{}, false, err
	}
	args, err := launchd.ProgramArguments(content)
	if err != nil {
		return Located{}, false, fmt.Errorf("%s: %w", agent.Path, err)
	}
	located := Located{Agent: agent.Path, Binary: args[0]}
	for index, arg := range args {
		if arg == "--config" && index+1 < len(args) {
			located.Config = args[index+1]
		}
	}
	return located, true, nil
}

// boundedBuffer keeps what is written to it up to its limit, and records that
// more was written than it kept.
type boundedBuffer struct {
	bytes.Buffer
	limit int
	over  bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		b.over = true
		return 0, errors.New("answer too large")
	}
	return b.Buffer.Write(p)
}

func lastLine(text string) string {
	lines := strings.Split(text, "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
