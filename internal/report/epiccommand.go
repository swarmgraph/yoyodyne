package report

// A step of a named epic that only the operator can take, recorded by the role
// that asked him to take it.
//
// An item joins or leaves a named epic only through `yoyo epic add` or
// `yoyo epic remove`, which only the operator, or his assistant, runs. A role
// that has decided such a step for a member it owes a step for files a report
// addressed to no role, naming the epic in "epic" and the whole command in
// "epic_command". The read model reads the latest such report from that role
// about that epic, and the step is then the operator's
// (internal/readmodel/epicaskedofoperator.go). The command is checked here, as
// the report is filed, so a command that would not run, or that names another
// epic, is never put to him (docs/designs/epic-mode-design.md, section 9, step 3).

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// MaxEpicCommandBytes bounds the command a report carries for the operator. It
// is one line holding an epic, its items and the operator's words.
const MaxEpicCommandBytes = 1 << 10

// itemPattern is the shape of a work item identifier the tracker accepts, as
// beads.ValidIssueID checks it; this package cannot import that one, because
// the tracker's client files reports.
var itemPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// validItem refuses what cannot name a work item.
func validItem(what, id string) error {
	if !itemPattern.MatchString(id) {
		return fmt.Errorf("%s %q is not a work item identifier", what, id)
	}
	return nil
}

// EpicCommand is an epic add or remove as a report carries it, read into its
// parts.
type EpicCommand struct {
	// Verb is "add" or "remove".
	Verb string
	// Epic is the epic the command names, and Items the items it adds or takes
	// out: one or more for an add, exactly one for a remove.
	Epic  string
	Items []string
	// Words is what a remove says with it, which the command requires.
	Words string
}

// Names reports whether the command adds or removes item.
func (c EpicCommand) Names(item string) bool {
	for _, named := range c.Items {
		if named == item {
			return true
		}
	}
	return false
}

// ParseEpicCommand reads a `yoyo epic add <epic> <item>...` or a
// `yoyo epic remove <epic> <item> --words "<text>"` exactly as the operator
// would type it, and refuses anything else: another command, a placeholder such
// as `<text>` left in it, a flag either command does not take, a remove without
// its words, or a quote left open.
func ParseEpicCommand(command string) (EpicCommand, error) {
	trimmed := strings.TrimSpace(command)
	switch {
	case trimmed == "":
		return EpicCommand{}, errors.New("the command is empty")
	case len(trimmed) > MaxEpicCommandBytes:
		return EpicCommand{}, fmt.Errorf("the command is %d bytes, limit is %d", len(trimmed), MaxEpicCommandBytes)
	case strings.ContainsAny(trimmed, "\r\n`\\"):
		return EpicCommand{}, errors.New("the command must be one line, with no backquote or backslash")
	case strings.ContainsAny(trimmed, "<>"):
		return EpicCommand{}, errors.New("the command still carries a placeholder such as <text>; write the command the operator is to run")
	}
	words, err := splitCommand(trimmed)
	if err != nil {
		return EpicCommand{}, err
	}
	if len(words) < 3 || words[0] != "yoyo" || words[1] != "epic" || words[2] != "add" && words[2] != "remove" {
		return EpicCommand{}, errors.New("the command must be `yoyo epic add` or `yoyo epic remove`")
	}
	parsed := EpicCommand{Verb: words[2]}
	rest := words[3:]
	var sawWords bool
	for i := 0; i < len(rest); i++ {
		word := rest[i]
		switch {
		case word == "--words" && parsed.Verb == "remove" && !sawWords:
			if i+1 >= len(rest) {
				return EpicCommand{}, errors.New("--words is given no text")
			}
			parsed.Words, sawWords = rest[i+1], true
			i++
		case strings.HasPrefix(word, "-"):
			return EpicCommand{}, fmt.Errorf("yoyo epic %s does not take %s here", parsed.Verb, word)
		case parsed.Epic == "":
			parsed.Epic = word
		default:
			parsed.Items = append(parsed.Items, word)
		}
	}
	var problems []error
	if parsed.Epic == "" {
		problems = append(problems, errors.New("the command names no epic"))
	} else if err := validItem("epic", parsed.Epic); err != nil {
		problems = append(problems, err)
	}
	switch {
	case len(parsed.Items) == 0:
		problems = append(problems, errors.New("the command names no item"))
	case parsed.Verb == "remove" && len(parsed.Items) != 1:
		problems = append(problems, fmt.Errorf("yoyo epic remove takes one item, and the command names %d", len(parsed.Items)))
	}
	for _, item := range parsed.Items {
		if err := validItem("item", item); err != nil {
			problems = append(problems, err)
		}
	}
	if parsed.Verb == "remove" && strings.TrimSpace(parsed.Words) == "" {
		problems = append(problems, errors.New(`yoyo epic remove needs --words "<why>" with the operator's reason`))
	}
	if err := errors.Join(problems...); err != nil {
		return EpicCommand{}, err
	}
	return parsed, nil
}

// splitCommand splits a command line on spaces, keeping a part in double or
// single quotes as one word without its quotes.
func splitCommand(command string) ([]string, error) {
	var words []string
	var current strings.Builder
	var quote rune
	inWord := false
	for _, r := range command {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			current.WriteRune(r)
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ' || r == '\t':
			if inWord {
				words = append(words, current.String())
				current.Reset()
				inWord = false
			}
		default:
			current.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, errors.New("the command leaves a quote open")
	}
	if inWord {
		words = append(words, current.String())
	}
	return words, nil
}

// epicCommandProblems is every reason a report's epic and command are refused.
// Neither is set on an ordinary report. A report carrying them is addressed to
// no role, because the step it records is the operator's, and the command has
// to be an epic add or remove naming the report's epic.
func (e Entry) epicCommandProblems() []error {
	epic, command := strings.TrimSpace(e.Epic), strings.TrimSpace(e.EpicCommand)
	if epic == "" && command == "" {
		return nil
	}
	var problems []error
	switch {
	case epic == "":
		problems = append(problems, errors.New("epic_command needs epic, naming the epic the command is for"))
	case command == "":
		problems = append(problems, errors.New("epic needs epic_command, the yoyo epic add or yoyo epic remove the operator is to run"))
	}
	if epic != "" {
		if err := validItem("epic", epic); err != nil {
			problems = append(problems, err)
		}
	}
	if command != "" {
		parsed, err := ParseEpicCommand(command)
		switch {
		case err != nil:
			problems = append(problems, fmt.Errorf("epic_command: %w", err))
		case epic != "" && parsed.Epic != epic:
			problems = append(problems, fmt.Errorf("epic_command names epic %s, and the report names epic %s", parsed.Epic, epic))
		}
	}
	if e.For != "" {
		problems = append(problems, errors.New("a report carrying epic_command is addressed to no role: the step it records is the operator's"))
	}
	if e.Digest != nil {
		problems = append(problems, errors.New("a digest carries no epic_command"))
	}
	return problems
}

// AsksOperator reports whether the report records an epic add or remove a role
// asked the operator to run, and the command read into its parts. A report
// filed before reports carried one, or that carries none, asks nothing.
func (r Report) AsksOperator() (EpicCommand, bool) {
	if strings.TrimSpace(r.EpicCommand) == "" || r.Role == HarnessReporter {
		return EpicCommand{}, false
	}
	parsed, err := ParseEpicCommand(r.EpicCommand)
	if err != nil || parsed.Epic != strings.TrimSpace(r.Epic) {
		return EpicCommand{}, false
	}
	return parsed, true
}
