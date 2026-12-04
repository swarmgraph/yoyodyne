package claudecode

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The guard in front of every tool a reading session holds.
//
// A reviewer, and an architect reading its clean checkout, hold Read, Glob,
// Grep and Bash (reviewerTools). The permission rules in reviewerSettings
// allow only the read-only Git commands, but they are not the whole of what
// runs: Claude Code runs a command it counts as read-only -- ls, grep, head,
// sed, sort, echo and others -- with no allow rule at all, and checks the paths
// such a command names with rules of its own that this harness does not
// control. A reviewer's shell was seen running grep, head, ls, sed, tr, echo,
// sort and uniq beside Git.
//
// So the settings also carry a PreToolUse hook that runs this guard, in this
// executable, before every call of those four tools. It reads the call the CLI
// is about to make and refuses it, with exit status 2, unless:
//
//   - for Bash, the command is one program, `git`, with one of
//     reviewerGitCommands straight after it, no option before that, and no
//     shell syntax that could run a second program or change the words -- no
//     ; & | < > ( ) $ backquote backslash or newline, no unquoted glob, brace or
//     history character, and no word the shell would expand from ~ or =;
//     none of the options reviewerRefusedOptions names, however shortened; and
//     no word that is, or ends in, a path outside the checkout;
//   - for Read, Glob and Grep, every path and pattern it names is inside the
//     checkout.
//
// A path is outside the checkout when it is absolute and not under the
// checkout, when it has a `..` part, when it begins with ~, when it carries a
// backslash, or when it, or the nearest folder above it that exists, resolves
// through a link to somewhere outside the checkout. The checkout is compared
// after its own links are resolved, so /var and /private/var are one folder.
//
// The hook is written so that a guard that cannot run refuses rather than
// allows: the command ends `|| exit 2`, so a missing executable, a crash, or
// any exit but a clean allow is a refusal (readGuardHook). The guard only ever
// narrows: an allowed call goes on to the permission rules and the sandbox as
// before, which still refuse what they refused.

// readGuardCommand is the command line `yoyo` runs the guard under. The hook
// passes the checkout after it.
var readGuardCommand = []string{"reads", "guard"}

// guardedReadingTools is the hook's matcher: every tool a reading session
// holds.
const guardedReadingTools = "Read|Glob|Grep|Bash"

// readGuardExecutable is the program the hook runs: this process's own
// executable, so the guard is the harness's own code at the version that
// launched the session and does not rest on what `yoyo` the session's PATH
// finds.
var readGuardExecutable = os.Executable

// readGuardHook is the hook a reading session's settings carry for checkout.
func readGuardHook(checkout string) (map[string]any, error) {
	executable, err := readGuardExecutable()
	if err != nil {
		return nil, fmt.Errorf("find the executable that guards a reading session's tools: %w", err)
	}
	words := append([]string{shellQuote(executable)}, readGuardCommand...)
	words = append(words, shellQuote(checkout))
	command := strings.Join(words, " ") + " || exit 2"
	return map[string]any{"PreToolUse": []any{map[string]any{
		"matcher": guardedReadingTools,
		"hooks":   []any{map[string]any{"type": "command", "command": command}},
	}}}, nil
}

// reviewerRefusedOptions are the Git options that would carry an allowed
// command outside the repository, run another program, or write a file:
// --no-index compares any two files, --orderfile reads one, --output writes
// one, and --ext-diff, --textconv and --filters run a program the
// configuration names. A long option is refused under any prefix of one of
// these, because Git accepts the shortest unambiguous one. The short -O, which
// is --orderfile, is refused anywhere in a bundle of short options.
var reviewerRefusedOptions = []string{"no-index", "orderfile", "output", "ext-diff", "textconv", "filters"}

// readGuardMaxInput bounds what the guard reads of one tool call. A command or
// a path is far smaller; a call larger than this is refused unread.
const readGuardMaxInput = 1 << 20

// GuardReadingTool decides one tool call a reading session is about to make,
// read as the CLI's PreToolUse hook input from stdin, for a session confined
// to checkout. It returns 0 to let the call go on to the session's permission
// rules and 2 to refuse it, with the reason on stderr, which the CLI hands the
// session as the call's result.
func GuardReadingTool(checkout string, stdin io.Reader, stderr io.Writer) int {
	refuse := func(reason string) int {
		fmt.Fprintf(stderr, "Refused by the harness: %s. %s\n", reason, readGuardAdvice)
		return 2
	}
	data, err := io.ReadAll(io.LimitReader(stdin, readGuardMaxInput+1))
	if err != nil || len(data) > readGuardMaxInput {
		return refuse("the tool call could not be read")
	}
	var call struct {
		ToolName  string          `json:"tool_name"`
		ToolInput json.RawMessage `json:"tool_input"`
		CWD       string          `json:"cwd"`
	}
	if err := json.Unmarshal(data, &call); err != nil {
		return refuse("the tool call could not be read")
	}
	root, err := resolvedCheckout(checkout)
	if err != nil {
		return refuse(err.Error())
	}
	if reason := judgeReadingTool(root, call.ToolName, call.ToolInput, call.CWD); reason != "" {
		return refuse(reason)
	}
	return 0
}

// readGuardAdvice is said with every refusal, so the session knows what it may
// do instead of trying the next spelling.
const readGuardAdvice = "This session may run only `git` with one of its read-only commands, one command at a time with no pipe, " +
	"and may read and search only inside the directory it runs in"

// resolvedCheckout is the checkout as an absolute path with its links
// resolved.
func resolvedCheckout(checkout string) (string, error) {
	if strings.TrimSpace(checkout) == "" {
		return "", errors.New("the guard was given no checkout to keep reads inside")
	}
	absolute, err := filepath.Abs(checkout)
	if err != nil {
		return "", fmt.Errorf("the checkout %q could not be resolved", checkout)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf("the checkout %q could not be resolved", checkout)
	}
	return resolved, nil
}

// judgeReadingTool is why a call is refused, or empty where it may go on.
// root is the checkout with its links resolved; cwd is the directory the CLI
// says the call is made in, against which a relative path is read.
func judgeReadingTool(root, tool string, input json.RawMessage, cwd string) string {
	base := root
	if strings.TrimSpace(cwd) != "" {
		if reason := outsideCheckout(root, root, cwd); reason != "" {
			return "the session's working directory is " + reason
		}
		base = cwd
	}
	var fields map[string]any
	if err := json.Unmarshal(input, &fields); err != nil {
		return "the tool call's input could not be read"
	}
	text := func(name string) (string, bool) {
		value, ok := fields[name].(string)
		return value, ok && value != ""
	}
	switch tool {
	case "Bash":
		command, ok := text("command")
		if !ok {
			return "the shell was given no command"
		}
		return judgeReadingCommand(root, base, command)
	case "Read":
		path, ok := text("file_path")
		if !ok {
			return "Read was given no file"
		}
		return pathReason(root, base, path)
	case "Glob", "Grep":
		for _, name := range []string{"path"} {
			if path, ok := text(name); ok {
				if reason := pathReason(root, base, path); reason != "" {
					return reason
				}
			}
		}
		patterns := []string{"glob"}
		if tool == "Glob" {
			patterns = append(patterns, "pattern")
		}
		for _, name := range patterns {
			if pattern, ok := text(name); ok {
				if reason := patternReason(pattern); reason != "" {
					return reason
				}
			}
		}
		return ""
	default:
		return fmt.Sprintf("%s is not a tool this session holds", tool)
	}
}

// pathReason is why path, read against base, is outside the checkout, or
// empty where it is inside.
func pathReason(root, base, path string) string {
	if reason := outsideCheckout(root, base, path); reason != "" {
		return fmt.Sprintf("%q is %s", path, reason)
	}
	return ""
}

// patternReason is why a file pattern could match outside the checkout: it
// is absolute, climbs with `..`, begins with ~, or carries a backslash.
func patternReason(pattern string) string {
	switch {
	case filepath.IsAbs(pattern), strings.HasPrefix(pattern, "~"), strings.Contains(pattern, `\`), hasParentPart(pattern):
		return fmt.Sprintf("the pattern %q could reach outside the checkout", pattern)
	}
	return ""
}

// hasParentPart reports a path with a `..` part.
func hasParentPart(path string) bool {
	return slices.Contains(strings.Split(path, "/"), "..")
}

// outsideCheckout says why path, read against base, is outside root, or
// empty where it is inside. root is resolved; base is inside it.
func outsideCheckout(root, base, path string) string {
	switch {
	case strings.Contains(path, `\`):
		return "written with a backslash, which could stand for any character"
	case strings.HasPrefix(path, "~"):
		return "in a home folder, outside the checkout"
	case hasParentPart(path):
		return "written with `..`, which could climb out of the checkout"
	}
	full := path
	if !filepath.IsAbs(full) {
		full = filepath.Join(base, full)
	}
	full = filepath.Clean(full)
	// The nearest part of the path that exists is what decides where it
	// leads: a link anywhere along it is followed, and a name that does not exist
	// yet cannot lead further than the folder it would be in.
	for current := full; ; current = filepath.Dir(current) {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			if !insideFolder(root, resolved) {
				return "outside the checkout"
			}
			return ""
		}
		if filepath.Dir(current) == current {
			return "outside the checkout"
		}
	}
}

// insideFolder reports path, resolved, as root or inside it.
func insideFolder(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, "../") && !filepath.IsAbs(relative)
}

// judgeReadingCommand is why a shell command is refused, or empty where it is
// one allowed Git command reading only the checkout.
func judgeReadingCommand(root, base, command string) string {
	words, reason := shellWords(command)
	if reason != "" {
		return reason
	}
	if len(words) == 0 {
		return "the shell was given no command"
	}
	if words[0] != "git" {
		return fmt.Sprintf("%q is not a program this session may run; only git is", words[0])
	}
	if len(words) < 2 || !slices.Contains(reviewerGitCommands, words[1]) {
		return fmt.Sprintf("git must be followed directly by one of: %s", strings.Join(reviewerGitCommands, ", "))
	}
	for _, word := range words[2:] {
		if reason := gitWordReason(root, base, word); reason != "" {
			return reason
		}
	}
	return ""
}

// gitWordReason is why one word of an allowed Git command is refused: an
// option that reaches outside the repository, or a path outside the checkout,
// given whole or after an option's `=` or a short option's letter.
func gitWordReason(root, base, word string) string {
	candidates := []string{word}
	switch {
	case word == "--":
		return ""
	case strings.HasPrefix(word, "--"):
		name, value, hasValue := strings.Cut(word[2:], "=")
		for _, refused := range reviewerRefusedOptions {
			if name != "" && strings.HasPrefix(refused, name) {
				return fmt.Sprintf("the option --%s reaches outside the repository", refused)
			}
		}
		candidates = nil
		if hasValue {
			candidates = append(candidates, value)
		}
	case strings.HasPrefix(word, "-") && len(word) > 1:
		if strings.Contains(word, "O") {
			return "the option -O reads a file to order the output by"
		}
		// What follows a short option's letter is its value, as in -X<file>,
		// the one short option of these commands that reads a file; in a bundle
		// such as -otX<file> it follows the X.
		candidates = []string{word[2:]}
		if _, value, ok := strings.Cut(word, "X"); ok {
			candidates = append(candidates, value)
		}
		if _, value, ok := strings.Cut(word, "="); ok {
			candidates = append(candidates, value)
		}
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		// A revision with a path after it, such as HEAD:internal/x.go, reads the
		// object store rather than the disk, and is allowed whatever the path
		// says; anything else is checked as a path wherever it could be one.
		if !looksLikePath(base, candidate) {
			continue
		}
		if reason := pathReason(root, base, candidate); reason != "" {
			return reason
		}
	}
	return ""
}

// looksLikePath reports a word Git could read as a file on disk: one that
// names an existing file or link, or that is written as a path. A revision
// such as HEAD~1 or main..HEAD, or an object such as HEAD:path, is not.
func looksLikePath(base, word string) bool {
	if strings.HasPrefix(word, "/") || strings.HasPrefix(word, "~") || strings.Contains(word, `\`) {
		return true
	}
	if hasParentPart(word) {
		return true
	}
	if _, err := os.Lstat(filepath.Join(base, word)); err == nil {
		return true
	}
	// A name with a slash that does not exist may still pass through a link
	// that does, which pathReason follows from the nearest part that exists.
	return strings.Contains(word, "/") && !strings.Contains(word, ":")
}

// shellWords splits a command line into the words a shell would hand the
// program, refusing anything that would make it more than one simple command
// or let the shell change a word: separators, pipes, redirections,
// substitution, escapes, globs, braces, history, and words the shell expands
// from ~ or =. Text in single quotes is taken as it stands; double quotes may
// hold anything but $, backquote, backslash and !.
func shellWords(command string) ([]string, string) {
	var words []string
	var word strings.Builder
	inWord := false
	quote := rune(0)
	refuse := func(what string) ([]string, string) {
		return nil, fmt.Sprintf("the command uses %s, which this session's shell may not", what)
	}
	for _, r := range command {
		switch quote {
		case '\'':
			if r == '\'' {
				quote = 0
				continue
			}
			word.WriteRune(r)
			continue
		case '"':
			switch r {
			case '"':
				quote = 0
				continue
			case '$', '`', '\\', '!':
				return refuse(fmt.Sprintf("%q inside double quotes", r))
			}
			word.WriteRune(r)
			continue
		}
		switch r {
		case ' ', '\t':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
			continue
		case '\'', '"':
			quote = r
			inWord = true
			continue
		case '\n', '\r':
			return refuse("more than one line")
		case ';', '&', '|':
			return refuse(fmt.Sprintf("%q, which would run another command", r))
		case '<', '>':
			return refuse(fmt.Sprintf("%q, a redirection", r))
		case '(', ')', '$', '`':
			return refuse(fmt.Sprintf("%q, which would substitute text into the command", r))
		case '\\':
			return refuse("a backslash")
		case '*', '?', '[', ']', '{', '}', '!', '#':
			return refuse(fmt.Sprintf("%q outside quotes", r))
		case '~', '=':
			if !inWord {
				return refuse(fmt.Sprintf("a word beginning with %q, which the shell expands", r))
			}
		}
		word.WriteRune(r)
		inWord = true
	}
	if quote != 0 {
		return refuse("an unclosed quote")
	}
	if inWord {
		words = append(words, word.String())
	}
	return words, ""
}
