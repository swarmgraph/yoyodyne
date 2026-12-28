package slack

// Reading the environment file earlier guides had an operator keep this
// product's two tokens in, `~/.config/yoyo/<product>/slack.env`. Nothing in the
// harness starts a sink from it: it is read so that its tokens can be moved into
// the services folder and so that `yoyo doctor` can name one still holding a
// token (internal/harnesssecrets/slackenv.go). The names being read are this
// package's, so what a line of the file assigns has its one answer here.

import (
	"bytes"
	"regexp"
	"strings"
)

// EnvFileTokens is what an environment file assigns to the two token
// variables, and what would be left of it without them. It carries the values,
// so whatever holds one prints none of its fields but Assigned and Unclear.
type EnvFileTokens struct {
	// Bot and App are the two values, and empty where none is assigned or
	// what is assigned is unclear.
	Bot, App string
	// Assigned names each token variable the file gives a value, clear or not.
	Assigned []string
	// Unclear names each one whose value cannot be told without running the
	// file as a shell would: an expansion, several commands on a line, or two
	// assignments that differ.
	Unclear []string
	// Rest is the file without its token assignments, every other line as it
	// was, and Disposable reports that nothing in it is worth keeping: only
	// comments, blank lines and SecretNamespaceVariable.
	Rest       []byte
	Disposable bool
}

// envAssignment is one line assigning one of the names this package reads, and
// nothing more: an optional export, a value that is quoted or bare and that the
// shell would take literally, and an optional comment.
var envAssignment = regexp.MustCompile(`^\s*(?:export\s+)?(` + BotTokenVariable + `|` + AppTokenVariable + `|` + SecretNamespaceVariable + `)=` +
	"(?:\"([^\"$`\\\\]*)\"|'([^']*)'|([^\\s\"'$`\\\\;&|<>()#]*))" + `\s*;?(?:\s+#.*)?\s*$`)

// envTokenMention is a token variable being assigned anywhere in a line.
var envTokenMention = regexp.MustCompile(`\b(` + BotTokenVariable + `|` + AppTokenVariable + `)=`)

// ReadEnvFileTokens reads an environment file's token assignments.
func ReadEnvFileTokens(contents []byte) EnvFileTokens {
	read := EnvFileTokens{Disposable: true}
	values := map[string]string{}
	seen, unclear := map[string]bool{}, map[string]bool{}
	for _, line := range bytes.SplitAfter(contents, []byte("\n")) {
		text := strings.TrimSpace(string(line))
		if text == "" || strings.HasPrefix(text, "#") {
			read.Rest = append(read.Rest, line...)
			continue
		}
		match := envAssignment.FindStringSubmatch(string(line))
		if match != nil && match[1] != SecretNamespaceVariable {
			name, value := match[1], strings.TrimSpace(match[2]+match[3]+match[4])
			if seen[name] && values[name] != value {
				unclear[name] = true
			}
			seen[name], values[name] = true, value
			continue
		}
		read.Rest = append(read.Rest, line...)
		if match != nil {
			continue
		}
		read.Disposable = false
		for _, mention := range envTokenMention.FindAllStringSubmatch(string(line), -1) {
			unclear[mention[1]] = true
		}
	}
	for _, name := range []string{BotTokenVariable, AppTokenVariable} {
		if unclear[name] {
			read.Unclear = append(read.Unclear, name)
			values[name] = ""
		}
		if unclear[name] || values[name] != "" {
			read.Assigned = append(read.Assigned, name)
		}
	}
	read.Bot, read.App = values[BotTokenVariable], values[AppTokenVariable]
	return read
}
