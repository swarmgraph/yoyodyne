package chat

// The development manager's request to set one key of the project's
// configuration (docs/designs/portable-agent-configuration.md, section 6, "The
// write a role makes").
//
// A block naming the key, the value, the reason, the work item and the digest
// of the value she saw is passed through the checked write in internal/config
// (config.WriteRoleKey), which refuses a key she does not own, a value that
// moved since she saw it, and a file that would no longer load. The request and
// what the check said are recorded in the conversation's own event log as the
// tool call they are, which is the record section 6 names, and nothing else is
// stored. Nothing is written to disk and nothing lands here: landing the change
// through a reviewed run is a later step's.
//
// What the check said is handed back to her within the same message, so a
// refusal reaches her while she can still act on it, and the operator is shown
// it on the console after the turn.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

const configWriteFence = "```yoyodyne-config-write"

// maxConfigWriteBlockBytes bounds the block: a key, a value, a reason, an item
// and a digest.
const maxConfigWriteBlockBytes = 16 << 10

// maxConfigWriteRounds is how many configuration writes one message may ask
// for and be answered within it: a refused one and the one sent after it. It is
// the RoundsPerMessage the tool catalog gives configuration.write-role-key.
const maxConfigWriteRounds = 2

// maxConfigWriteReasonBytes bounds the reason, which travels with the change.
const maxConfigWriteReasonBytes = 2048

// ConfigurationWrites checks one role's write of one configuration key against
// the project's configuration file as it now stands, through config.WriteRoleKey,
// and returns the content the file would hold. It writes nothing. It is
// satisfied by configurationWriteChecker in internal/cli.
type ConfigurationWrites interface {
	CheckRoleWrite(ctx context.Context, write config.RoleWrite) ([]byte, error)
}

// ConfigWriteAsk is the configuration write a reply asked for.
type ConfigWriteAsk struct {
	// Key is dotted as the configuration file writes it.
	Key string `json:"key"`
	// Value is the new value, as JSON: a string, a number, a boolean, a list
	// or an object.
	Value any `json:"value"`
	// Reason is why the value should change.
	Reason string `json:"reason"`
	// Item is the work item the change serves.
	Item string `json:"item"`
	// Seen is the digest of the key's value as the role saw it.
	Seen string `json:"seen"`
}

// ConfigWriteOutcome is what became of one ask.
type ConfigWriteOutcome struct {
	Ask ConfigWriteAsk `json:"ask"`
	// Checked says the checked write accepted it: the key is the role's, the
	// value had not moved, and the file with it set still loads.
	Checked bool   `json:"checked"`
	Failure string `json:"failure,omitempty"`
}

// auditResult is what the conversation's record of the call keeps of it.
func (o ConfigWriteOutcome) auditResult() string {
	if o.Checked {
		return "checked: " + strings.TrimSpace(o.Ask.Key) + " may be set to " + describeConfigValue(o.Ask.Value)
	}
	if o.Failure == "" {
		// Refused before it ran, which the outcome entry's kind already says.
		return ""
	}
	return singleLine("refused: "+o.Failure, maxTrackerFailureBytes)
}

// ConfigWriteError reports a block the harness could not read. Nothing in it
// was checked.
type ConfigWriteError struct {
	Err error
}

func (e *ConfigWriteError) Error() string {
	return "the reply carried a configuration write block that the harness cannot read: " + e.Err.Error()
}

func (e *ConfigWriteError) Unwrap() error { return e.Err }

// extractConfigWrite takes the configuration write block out of a reply,
// leaving its prose.
func extractConfigWrite(reply string) (string, *ConfigWriteAsk, error) {
	prose, payload, found, err := splitFencedBlock(reply, configWriteFence, "configuration write")
	if err != nil {
		return "", nil, err
	}
	if !found {
		return strings.TrimSpace(reply), nil, nil
	}
	ask, err := decodeConfigWrite(payload)
	if err != nil {
		return "", nil, err
	}
	return prose, &ask, nil
}

func decodeConfigWrite(payload string) (ConfigWriteAsk, error) {
	trimmed := strings.TrimSpace(payload)
	if trimmed == "" {
		return ConfigWriteAsk{}, errors.New("decode configuration write: the block is empty")
	}
	if len(trimmed) > maxConfigWriteBlockBytes {
		return ConfigWriteAsk{}, fmt.Errorf("decode configuration write: block is %d bytes, limit is %d", len(trimmed), maxConfigWriteBlockBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	var ask ConfigWriteAsk
	if err := decoder.Decode(&ask); err != nil {
		return ConfigWriteAsk{}, fmt.Errorf("decode configuration write: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return ConfigWriteAsk{}, errors.New("decode configuration write: unexpected trailing content after the request")
	}
	value, err := configWriteValue(ask.Value)
	if err != nil {
		return ConfigWriteAsk{}, fmt.Errorf("decode configuration write: %w", err)
	}
	ask.Value = value
	return ask, nil
}

// configWriteValue turns the JSON numbers in a value into the integer or float
// YAML would decode the same number to, so 3 is written as 3 and not 3.0.
func configWriteValue(value any) (any, error) {
	switch typed := value.(type) {
	case json.Number:
		if integer, err := typed.Int64(); err == nil {
			return int(integer), nil
		}
		float, err := typed.Float64()
		if err != nil || math.IsInf(float, 0) || math.IsNaN(float) {
			return nil, fmt.Errorf("the value %s is not a number the configuration can hold", typed.String())
		}
		return float, nil
	case []any:
		for index, entry := range typed {
			converted, err := configWriteValue(entry)
			if err != nil {
				return nil, err
			}
			typed[index] = converted
		}
		return typed, nil
	case map[string]any:
		for key, entry := range typed {
			converted, err := configWriteValue(entry)
			if err != nil {
				return nil, err
			}
			typed[key] = converted
		}
		return typed, nil
	}
	return value, nil
}

// performConfigWrite checks the one write a reply asked for, audited as the
// tool it is: the request and its outcome are the tool.requested and
// tool.performed or tool.refused events of this conversation. A refusal is an
// outcome the role is told, never a failed turn.
func (s *Session) performConfigWrite(ctx context.Context, ask ConfigWriteAsk) ConfigWriteOutcome {
	parameters := map[string]any{
		"key":    strings.TrimSpace(ask.Key),
		"value":  describeConfigValue(ask.Value),
		"reason": strings.TrimSpace(ask.Reason),
		"item":   strings.TrimSpace(ask.Item),
		"seen":   strings.TrimSpace(ask.Seen),
	}
	outcome, err := auditTool(ctx, s, capability.ConfigurationWriteRoleKey, parameters, 1, func() (ConfigWriteOutcome, error) {
		return s.performConfigWriteWithoutToolAudit(ctx, ask), nil
	}, func(outcome ConfigWriteOutcome) (int, bool, error) {
		if outcome.Failure != "" {
			return 0, false, errors.New(outcome.Failure)
		}
		return 0, false, nil
	})
	if err != nil && outcome.Failure == "" {
		outcome = ConfigWriteOutcome{Ask: ask, Failure: singleLine(err.Error(), maxTrackerFailureBytes)}
	}
	return outcome
}

func (s *Session) performConfigWriteWithoutToolAudit(ctx context.Context, ask ConfigWriteAsk) ConfigWriteOutcome {
	outcome := ConfigWriteOutcome{Ask: ask}
	switch {
	case strings.TrimSpace(ask.Key) == "":
		outcome.Failure = "the block names no configuration key"
	case ask.Value == nil:
		outcome.Failure = "the block gives no value for " + strings.TrimSpace(ask.Key)
	case strings.TrimSpace(ask.Reason) == "":
		outcome.Failure = "the block gives no reason for the change"
	case len(ask.Reason) > maxConfigWriteReasonBytes:
		outcome.Failure = fmt.Sprintf("the reason is %d bytes; the limit is %d", len(ask.Reason), maxConfigWriteReasonBytes)
	case strings.TrimSpace(ask.Item) == "":
		outcome.Failure = "the block names no work item the change serves"
	case s.options.ConfigurationWrites == nil:
		outcome.Failure = "nothing is wired to check a configuration write in this conversation, so nothing was checked"
	}
	if outcome.Failure != "" {
		return outcome
	}
	_, err := s.options.ConfigurationWrites.CheckRoleWrite(ctx, config.RoleWrite{
		Role:  s.state.Role,
		Key:   strings.TrimSpace(ask.Key),
		Value: ask.Value,
		Seen:  strings.TrimSpace(ask.Seen),
	})
	if err != nil {
		outcome.Failure = singleLine(err.Error(), maxTrackerFailureBytes)
		return outcome
	}
	outcome.Checked = true
	return outcome
}

func describeConfigValue(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(encoded)
}

// renderConfigWriteResult is what the role is told became of its write.
func renderConfigWriteResult(outcome ConfigWriteOutcome) string {
	var rendered strings.Builder
	rendered.WriteString("# Configuration write\n\n")
	key := strings.TrimSpace(outcome.Ask.Key)
	if !outcome.Checked {
		fmt.Fprintf(&rendered, "Refused, and nothing was written: %s\n\n", outcome.Failure)
		return rendered.String()
	}
	fmt.Fprintf(&rendered, "Checked: %s set to %s is a key you may set, its value has not moved since you saw it, and the configuration still loads with it. It is recorded in this conversation for work item %s. Nothing has been written to the repository yet: the change lands only through a reviewed run.\n\n", key, describeConfigValue(outcome.Ask.Value), strings.TrimSpace(outcome.Ask.Item))
	return rendered.String()
}

// ReportConfigWrites tells the operator what the role asked to change in the
// configuration and what the check said.
func (s *Session) ReportConfigWrites(out io.Writer, reply Reply) {
	WriteConfigWrites(out, s.state.Role, reply.ConfigWrites)
}

// WriteConfigWrites is ReportConfigWrites for a caller holding only the role
// and the outcomes, such as a command line reporting a turn that failed.
func WriteConfigWrites(out io.Writer, role domain.AgentRole, outcomes []ConfigWriteOutcome) {
	title := RoleTitle(role)
	for _, outcome := range outcomes {
		key := strings.TrimSpace(outcome.Ask.Key)
		value := describeConfigValue(outcome.Ask.Value)
		if outcome.Checked {
			fmt.Fprintf(out, "the %s asked to set %s to %s in the project's configuration, for work item %s, because: %s. The checked write accepted it; nothing is written to the repository until a reviewed run lands it\n\n", title, key, value, strings.TrimSpace(outcome.Ask.Item), singleLine(strings.TrimSpace(outcome.Ask.Reason), maxTrackerFailureBytes))
			continue
		}
		fmt.Fprintf(out, "the %s asked to set %s to %s in the project's configuration, and it was refused: %s\n\n", title, key, value, outcome.Failure)
	}
}

// configWriteContract is what a role holding configuration.write-role-key is
// told.
const configWriteContract = `# Changing a setting of the project's configuration

Where a setting you decide should change — a check list, the developers' models or slots, a recurring task's schedule or model, a numeric limit, an agent's time limits — ask for it by ending your reply with exactly one block, after the prose:

` + "```" + `yoyodyne-config-write
{"key":"recurring_tasks.sweep.every","value":"2h","reason":"why it should change","item":"the work item it serves","seen":"sha256:…"}
` + "```" + `

"key" is dotted as the configuration file writes it, and "value" is the new value as JSON. "seen" is the digest of the value you decided against, as the harness gave it to you. Where you have none, send "seen":"" : the write is then refused as having moved, and the refusal gives the value the file holds and its digest, which you send again only if you still want the change against that value. The harness checks the write before anything else happens and tells you in this same message what it found. It is refused for a key that is not yours to set, naming the key and saying whose it is; for a value that moved since you saw it, giving the value the file now holds; and for a value with which the configuration no longer loads, saying why. A write that passes is recorded in this conversation and shown to the operator; nothing is written to the repository until a reviewed run lands it.`
