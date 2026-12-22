package mcpcall

import (
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// Step is the part of a batch a server was in when the batch was ended. A
// batch ended for time says which, because a server that hangs while its
// process starts, in the opening exchange, while it lists its tools, or in the
// call itself is four different faults with four different remedies.
type Step string

const (
	StepCredential Step = "reading the credential"
	StepStart      Step = "starting the process"
	StepOpening    Step = "the opening exchange"
	StepListing    Step = "listing tools"
	StepCall       Step = "the call itself"
)

// while is the step as the words that follow "did not answer within ...".
func (s Step) while() string {
	switch s {
	case StepCredential:
		return "while its credential was being read"
	case StepStart:
		return "while its process was being started"
	case StepOpening:
		return "during the opening exchange"
	case StepListing:
		return "while it was listing its tools"
	case StepCall:
		return "during the call itself"
	}
	return "before the batch had begun"
}

// errorOutputShown is how much of the end of a command server's error output
// a timed-out batch says. It is small because the words reach a conversation's
// prompt and an intake query's failure, which keeps 600 bytes in all; the end
// is what is kept, since a server that stops says last where it stopped.
const errorOutputShown = 300

// Progress is where one batch says which step it has reached, and how the end
// of a command server's error output can be read, so a batch that is ended for
// time can say where it stopped and what the server last wrote. A nil Progress
// records nothing.
type Progress struct {
	mu   sync.Mutex
	step Step
	said func() string
}

func (p *Progress) reach(step Step) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.step = step
}

func (p *Progress) hear(said func() string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.said = said
}

// Step is the last step the batch reached.
func (p *Progress) Step() Step {
	if p == nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.step
}

// ErrorOutput is the end of what a command server wrote to its error output,
// with its credential removed, and whether there is a server whose output was
// kept: a remote server, or one whose process never started, has none.
func (p *Progress) ErrorOutput() (string, bool) {
	if p == nil {
		return "", false
	}
	p.mu.Lock()
	said := p.said
	p.mu.Unlock()
	if said == nil {
		return "", false
	}
	return said(), true
}

// timeoutWords says that a server did not answer in time: at which step, and
// the end of its error output, already redacted by the caller's redact.
func timeoutWords(server string, limit time.Duration, ended string, progress *Progress, redact func(string) string) string {
	words := fmt.Sprintf("MCP server %q did not answer within %s %s, so the %s was ended and the server stopped", server, limit, progress.Step().while(), ended)
	output, kept := progress.ErrorOutput()
	if !kept {
		return words
	}
	output = strings.TrimSpace(redact(output))
	if output == "" {
		return words + "; it wrote nothing to its error output"
	}
	return words + "; the end of what it wrote to its error output: " + oneline.Fold(lastUTF8(output, errorOutputShown), errorOutputShown)
}

// lastUTF8 is the last limit bytes of text, starting on a rune boundary.
func lastUTF8(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	start := len(text) - limit
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	return text[start:]
}
