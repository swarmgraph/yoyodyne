package execution

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// StoppedCheck is ProcessStop.Whose for a check. A session's is its role.
const StoppedCheck = "check"

// maxStopCommandBytes is how much of a stopped command a stop keeps.
const maxStopCommandBytes = 200

// StopEnding says why a stop ended the session or the check as well, and is
// empty for a session that went on.
type StopEnding string

const (
	// EndedWithIt is a check, which is stopped whole, or a session that had
	// already written its last reply.
	EndedWithIt StopEnding = "stopped_whole"
	// EndedStillOver is a run still over its limit after its commands were
	// stopped.
	EndedStillOver StopEnding = "still_over"
	// EndedThirdTime is a session that took its run past the limit
	// passesBeforeEnd times.
	EndedThirdTime StopEnding = "third_time"
	// EndedNotTold is a session that cannot be told of a stop while it goes on.
	EndedNotTold StopEnding = "cannot_be_told"
)

// ProgramCount is how many of a stopped command's processes ran one program.
type ProgramCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ProcessStop is one time the harness stopped a command because its run held
// more processes than one run may (runwatch.go). It is what is written on the
// run, and the words every reader is given are made from it (Describe).
type ProcessStop struct {
	// Number counts the stops of one run from 1. The run's record gives it.
	Number int       `json:"number,omitempty"`
	At     time.Time `json:"at"`
	Whose  string    `json:"whose"`
	// Command is the command that held the most processes, with secrets masked
	// and cut at maxStopCommandBytes, and Held how many it held. It is empty
	// where the session's own programs were all the run held.
	Command string `json:"command,omitempty"`
	Held    int    `json:"held,omitempty"`
	// OtherCommands is how many more commands were stopped with it.
	OtherCommands int `json:"other_commands,omitempty"`
	// RunHeld is how many processes the run held in all, Limit how many it may,
	// and UserTotal how many the user had.
	RunHeld   int `json:"run_held"`
	Limit     int `json:"limit"`
	UserTotal int `json:"user_total"`
	// Programs is the command's most common programs, the most common first.
	Programs []ProgramCount `json:"programs,omitempty"`
	// Ended is why the session or the check ended with it, and empty where the
	// session went on.
	Ended StopEnding `json:"ended,omitempty"`
	// AfterReply is a stop made after the session's last reply.
	AfterReply bool `json:"after_reply,omitempty"`
	// Left is what was still running after the kill signal.
	Left []LeftProcess `json:"left,omitempty"`
	// HandedBack says a stop that ended a developer's session has been handed
	// to the developer. The run's record keeps it.
	HandedBack bool `json:"handed_back,omitempty"`
}

// EndedTheSession reports a session the stop cut short, whose work therefore
// goes back to its developer. A check, and a session that had written its last
// reply, were not cut short by it.
func (s ProcessStop) EndedTheSession() bool {
	return s.Ended != "" && s.Ended != EndedWithIt
}

// Describe is what a person and the developer are told of the stop.
func (s ProcessStop) Describe() string {
	var said strings.Builder
	switch {
	case s.Command == "":
		said.WriteString("The harness ended this session, because its run")
	case s.Whose == StoppedCheck:
		said.WriteString("The harness stopped this check, because it")
	case s.AfterReply:
		said.WriteString("The harness stopped what this session left running after its last reply, because it")
	default:
		said.WriteString("The harness stopped a command this session started, because it")
	}
	if s.Command == "" || s.Held > s.Limit {
		held := s.Held
		if s.Command == "" {
			held = s.RunHeld
		}
		fmt.Fprintf(&said, " held %s processes and one run may hold %s.", thousands(held), thousands(s.Limit))
	} else {
		fmt.Fprintf(&said, " held %s of the %s processes this run had, and one run may hold %s.", thousands(s.Held), thousands(s.RunHeld), thousands(s.Limit))
	}
	if s.Command != "" {
		what := "command"
		if s.Whose == StoppedCheck {
			what = "check"
		}
		fmt.Fprintf(&said, " The %s was: %s.", what, strings.TrimSuffix(s.Command, "."))
		if len(s.Programs) > 0 {
			most := s.Programs[0]
			if most.Count*2 > s.Held {
				fmt.Fprintf(&said, " Most of its processes were %s (%s).", most.Name, thousands(most.Count))
			} else {
				fmt.Fprintf(&said, " Its most common program was %s (%s).", most.Name, thousands(most.Count))
			}
		}
		switch {
		case s.OtherCommands == 1:
			said.WriteString(" One other command was stopped with it.")
		case s.OtherCommands > 1:
			fmt.Fprintf(&said, " %s other commands were stopped with it.", thousands(s.OtherCommands))
		}
		said.WriteString(" It kept starting new processes, so find out why before running it again.")
	}
	switch s.Ended {
	case EndedStillOver:
		if s.Command != "" {
			said.WriteString(" The run was still over its limit after that, so the harness ended the session.")
		}
	case EndedThirdTime:
		said.WriteString(" This was the third time in one session, so the harness ended the session.")
	case EndedNotTold:
		said.WriteString(" The harness ended the session to say so.")
	}
	if len(s.Left) > 0 {
		names := make([]string, 0, len(s.Left))
		for _, process := range s.Left {
			names = append(names, fmt.Sprintf("process %d, %s; %s", process.PID, process.Command, process.Why))
		}
		said.WriteString(" Still running: " + strings.Join(names, ". ") + ".")
	}
	return said.String()
}

// ProcessCrowding is the user's processes at four fifths of what the machine
// allows one user while no run is over its own limit: nothing is stopped, and
// each run going has it in its log.
type ProcessCrowding struct {
	UserTotal int
	UserLimit int
	Held      int
	Limit     int
}

// Describe is the line in the run's log.
func (c ProcessCrowding) Describe() string {
	return fmt.Sprintf("This machine is running short of processes: %s of the %s it allows one user are running. This run holds %s and may hold %s, so nothing of it was stopped.",
		thousands(c.UserTotal), thousands(c.UserLimit), thousands(c.Held), thousands(c.Limit))
}

// masked is the stop with its command fit for a record: one line, secrets
// masked, and cut to its bound.
func (s ProcessStop) masked(redactor Redactor) ProcessStop {
	command := redactor.WithSecretShapes().Redact(strings.Join(strings.Fields(s.Command), " "))
	if len(command) > maxStopCommandBytes {
		const more = "..."
		cut := maxStopCommandBytes - len(more)
		for cut > 0 && !utf8.RuneStart(command[cut]) {
			cut--
		}
		command = command[:cut] + more
	}
	s.Command = command
	return s
}

// commandText is a command as it was typed, from what its first process was
// started with: what a shell was given to run, taken out of the eval a provider
// wraps it in, or the arguments as they are where it is no shell.
func commandText(arguments []string) string {
	shell := false
	for index, argument := range arguments {
		switch filepath.Base(argument) {
		case "sh", "bash", "zsh", "dash":
			shell = true
		}
		if shell && strings.HasPrefix(argument, "-") && strings.HasSuffix(argument, "c") && index+1 < len(arguments) {
			return evaluated(arguments[index+1])
		}
	}
	if len(arguments) == 0 {
		return ""
	}
	return strings.Join(append([]string{filepath.Base(arguments[0])}, arguments[1:]...), " ")
}

// evaluated is the word a script hands to eval, unquoted, or the script itself
// where it hands it none.
func evaluated(script string) string {
	_, rest, found := strings.Cut(script, "eval '")
	if !found {
		return script
	}
	var word strings.Builder
	quote := byte('\'')
	for index := 0; index < len(rest); index++ {
		char := rest[index]
		switch {
		case quote != 0 && char == quote:
			quote = 0
		case quote == 0 && (char == '\'' || char == '"'):
			quote = char
		case quote == 0 && char == '\\' && index+1 < len(rest):
			index++
			word.WriteByte(rest[index])
		case quote == 0 && (char == ' ' || char == '\t' || char == '\n' || char == ';'):
			return word.String()
		default:
			word.WriteByte(char)
		}
	}
	return word.String()
}

// thousands writes a count with a comma between each three digits.
func thousands(count int) string {
	digits := fmt.Sprint(count)
	for at := len(digits) - 3; at > 0; at -= 3 {
		digits = digits[:at] + "," + digits[at:]
	}
	return digits
}
