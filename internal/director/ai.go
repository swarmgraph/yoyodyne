package director

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/fenced"
)

// The AI director (docs/designs/director.md, section 9): one turn of a
// conversation, run through the provider adapter the factories use, for
// changes that span products. What it can do is exactly the tools below, which
// this code carries out on its behalf; its reply asks for them in one block.
// The list is a constant of this file and nothing in Config reaches it, so no
// configuration and no instruction can widen it, as the configuration
// invariant requires. Each tool that touches a factory goes through Reach and
// Command.
//
// A turn starts from the factories the director covers, read afresh, the
// change records and the conversation's last entries, never from a provider
// session, so a turn cut off loses nothing a record
// holds (section 11). What each turn spent is appended to TurnsFile.

// DefaultModel is the model the AI director runs on where director/config.yaml
// names none: the most capable model the accounts offer.
const DefaultModel = "claude-opus-5-5"

// ConversationFile is the AI director's conversation, and TurnsFile what each
// of its turns spent, both under DirectoryName and both only ever appended to.
const (
	ConversationFile = "conversation.jsonl"
	TurnsFile        = "turns.jsonl"
)

// ToolsBlock is the language tag of the one block a reply asks for tools in.
const ToolsBlock = "director-tools"

// MaxRounds is how many provider calls one turn may make: the first, and one
// more each time the AI director asks for tools and is handed their results.
// MaxCallsPerRound bounds the tools asked for in one reply.
const (
	MaxRounds        = 4
	MaxCallsPerRound = 8
	maxResultBytes   = 6 << 10
	conversationTail = 30
)

// Tools are the AI director's tools, exactly: read a factory's status, an item
// and a report through the factory's own commands; read and write the change
// records; ask a factory for a part and file the follow-up report; say
// something to the operator. None approves anything, changes a document or a
// goal, runs an epic command, deploys, starts or stops a factory, or writes a
// factory's tracker.
var Tools = []Tool{
	{"factory_status", "factory", "read a factory's state, its four status lines, and what it is working on: each run in progress and each approved change waiting to land, by title with its item's id, through its own `yoyo status --json`"},
	{"item_show", "factory, item", "read one item in a factory, through its own `yoyo item show --json`"},
	{"report_read", "factory, report", "read one report in a factory and what became of it, through its own `yoyo reports --json`"},
	{"changes_read", "", "read every open change record"},
	{"change_open", "purpose, interface, parts: [{factory, does, interface, after}]", "open a change record"},
	{"change_close", "change, why", "close a change record, saying why"},
	{"part_ask", "change, factory", "ask a factory for its part of a change, through its own `yoyo part ask`"},
	{"change_follow", "change", "read back each part's handling and state, and file the follow-up report where an admitted item is not held behind the parts that come before it"},
	{"say", "text", "say something to the operator in this conversation"},
}

// Tool is one of the AI director's tools.
type Tool struct {
	Name, Takes, Does string
}

// NoSuchTool is what a request for any other tool is answered with.
func NoSuchTool(name string) string {
	names := make([]string, len(Tools))
	for index, tool := range Tools {
		names[index] = tool.Name
	}
	return fmt.Sprintf("refused: there is no tool %q. The director's tools are exactly %s; none of them approves anything, changes a document or a goal, runs an epic command, deploys, starts or stops a factory, or writes a factory's tracker, and nothing can add one", name, strings.Join(names, ", "))
}

// Call is one provider call the AI director makes, and Spoken its answer:
// what it said and what the call cost, as the provider reported it.
type Call struct {
	ID, System, Prompt, Model string
}

type Spoken struct {
	Text      string
	CostUSD   float64
	CostKnown bool
	// ProviderTools names each tool call the provider's session showed. The
	// session is launched with none, so any is unexpected.
	ProviderTools []string
	// Backend, Account and ServedModel say what the call was made on: the
	// provider, the account alias it was charged to, and the model the
	// provider reported serving, empty where it reported none.
	Backend     string
	Account     string
	ServedModel string
}

// CallRecord is one provider call of a turn, appended to CallsFile as soon as
// the call returns, so a turn cut off after it still leaves it recorded. It
// pins the call to its backend, account, the model asked for and the model
// served, and the revision of director/config.yaml it was made under.
type CallRecord struct {
	At             time.Time `json:"at"`
	Turn           string    `json:"turn"`
	Call           string    `json:"call"`
	Backend        string    `json:"backend"`
	Account        string    `json:"account_alias"`
	Model          string    `json:"model"`
	ServedModel    string    `json:"served_model,omitempty"`
	ConfigRevision string    `json:"config_revision"`
	CostUSD        float64   `json:"cost_usd"`
	Priced         bool      `json:"priced"`
	Problem        string    `json:"problem,omitempty"`
}

// CallsFile holds a CallRecord for every provider call, under DirectoryName.
const CallsFile = "calls.jsonl"

// ErrPaused is a turn not started, or ended before its next call, because the
// operator's pause stands. The watch keeps the turn's events for the turn after
// the pause is lifted.
var ErrPaused = errors.New("the operator's pause stands")

// Speak makes one provider call. The command line supplies it, through the
// provider adapter, the budget and the cost reading every factory's calls use.
type Speak func(ctx context.Context, call Call) (Spoken, error)

// AI is the AI director.
type AI struct {
	Reader Reader
	Home   string
	Model  string
	Speak  Speak
	// Paused is read before every provider call, and answers why no call may
	// be made now, or empty where one may: the operator's pause over
	// everything the harness spends. The command line supplies it.
	Paused func() (string, error)
}

// Said is one entry of the conversation.
type Said struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"` // "operator" or "director"
	Text string    `json:"text"`
}

// TurnRecord is what one turn did and spent.
type TurnRecord struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	WokenBy string    `json:"woken_by"`
	Events  []string  `json:"events,omitempty"`
	Model   string    `json:"model"`
	// ConfigRevision is the revision of director/config.yaml the turn ran
	// under (ConfigRevision).
	ConfigRevision string `json:"config_revision"`
	// Calls is how many provider calls the turn made, CostUSD what those the
	// provider priced cost, and Unpriced how many it did not price.
	Calls    int      `json:"calls"`
	CostUSD  float64  `json:"cost_usd"`
	Unpriced int      `json:"unpriced,omitempty"`
	Tools    []string `json:"tools,omitempty"`
	Refused  []string `json:"refused,omitempty"`
	// ProviderTools names each tool call a provider session showed, though
	// it was launched with none.
	ProviderTools []string `json:"provider_tools,omitempty"`
	Problem       string   `json:"problem,omitempty"`
	// Said is what the director said to the operator in the turn. It is not
	// written to TurnsFile, which keeps what the turn spent; the conversation
	// keeps what was said.
	Said []string `json:"-"`
}

// ToolCall is one tool asked for in a reply.
type ToolCall struct {
	Tool      string `json:"tool"`
	Factory   string `json:"factory,omitempty"`
	Item      string `json:"item,omitempty"`
	Report    string `json:"report,omitempty"`
	Change    string `json:"change,omitempty"`
	Purpose   string `json:"purpose,omitempty"`
	Interface string `json:"interface,omitempty"`
	Parts     []Part `json:"parts,omitempty"`
	Why       string `json:"why,omitempty"`
	Text      string `json:"text,omitempty"`
}

// Turn runs one turn: woken by an operator's message, or by the events the
// watch gathered. It records what it spent whatever became of it.
func (a AI) Turn(ctx context.Context, message string, events []string) (TurnRecord, error) {
	now := a.Reader.now()
	record := TurnRecord{ID: turnID(), At: now.UTC(), WokenBy: "events", Events: events, Model: a.model(), ConfigRevision: ConfigRevision(a.Home)}
	if strings.TrimSpace(message) != "" {
		record.WokenBy = "message"
	}
	err := a.turn(ctx, message, &record)
	if err != nil {
		record.Problem = err.Error()
	}
	if saveErr := appendLine(a.Home, TurnsFile, record); saveErr != nil {
		err = errors.Join(err, fmt.Errorf("what the turn spent could not be recorded: %w", saveErr))
	}
	return record, err
}

func (a AI) turn(ctx context.Context, message string, record *TurnRecord) error {
	// A turn the pause refuses records nothing but its own line, as a
	// conversation turn refused by the pause is taken again once it is lifted.
	if err := a.paused(); err != nil {
		return err
	}
	history, err := LoadConversation(a.Home)
	if err != nil {
		return err
	}
	if strings.TrimSpace(message) != "" {
		if err := a.say(record, "operator", message); err != nil {
			return err
		}
	}
	if len(history) > conversationTail {
		history = history[len(history)-conversationTail:]
	}
	covered := a.covered(ctx)
	var results []string
	for round := 1; round <= MaxRounds; round++ {
		prompt, err := a.prompt(covered, history, message, record.Events, results)
		if err != nil {
			return err
		}
		if round > 1 {
			if err := a.paused(); err != nil {
				return err
			}
		}
		call := Call{ID: turnID(), System: systemPrompt(), Prompt: prompt, Model: record.Model}
		spoken, err := a.Speak(ctx, call)
		line := CallRecord{At: a.Reader.now().UTC(), Turn: record.ID, Call: call.ID, Backend: spoken.Backend, Account: spoken.Account,
			Model: call.Model, ServedModel: spoken.ServedModel, ConfigRevision: record.ConfigRevision, CostUSD: spoken.CostUSD, Priced: spoken.CostKnown}
		if err != nil {
			line.Problem = err.Error()
		}
		if saveErr := appendLine(a.Home, CallsFile, line); saveErr != nil {
			return errors.Join(err, fmt.Errorf("the provider call could not be recorded: %w", saveErr))
		}
		record.Calls++
		record.ProviderTools = append(record.ProviderTools, spoken.ProviderTools...)
		if spoken.CostKnown {
			record.CostUSD += spoken.CostUSD
		} else {
			record.Unpriced++
		}
		if err != nil {
			return fmt.Errorf("the AI director's provider call failed: %w", err)
		}
		block, err := fenced.Split(spoken.Text, "```"+ToolsBlock, ToolsBlock)
		if err != nil {
			results = append(results, "your tools block could not be read: "+err.Error())
			continue
		}
		var asked struct {
			Calls []ToolCall `json:"calls"`
		}
		if block.Found {
			if err := json.Unmarshal([]byte(block.Payload), &asked); err != nil {
				results = append(results, "your tools block could not be read: "+err.Error())
				continue
			}
		}
		if len(asked.Calls) == 0 {
			prose := block.Before
			if block.Found {
				prose = block.Rest
			}
			if strings.TrimSpace(prose) == "" {
				return nil
			}
			return a.say(record, "director", prose)
		}
		results = results[:0]
		for index, call := range asked.Calls {
			if index >= MaxCallsPerRound {
				results = append(results, fmt.Sprintf("%s: not carried out; a reply asks for at most %d tools", call.Tool, MaxCallsPerRound))
				continue
			}
			results = append(results, call.Tool+": "+bound(a.Use(ctx, record, call)))
		}
	}
	return nil
}

// paused answers ErrPaused, with why, while the operator's pause stands.
func (a AI) paused() error {
	if a.Paused == nil {
		return nil
	}
	why, err := a.Paused()
	if err != nil {
		return fmt.Errorf("whether the operator's pause stands could not be read, so no provider call was made: %w", err)
	}
	if why != "" {
		return fmt.Errorf("%w: %s", ErrPaused, why)
	}
	return nil
}

// ConfigRevision names the content of director/config.yaml, so a provider
// call records which configuration it was made under without carrying any of
// it: "dircfg-" and the opening of its SHA-256, or "dircfg-none" where there
// is no file.
func ConfigRevision(home string) string {
	content, err := os.ReadFile(filepath.Join(home, DirectoryName, ConfigFile))
	if err != nil {
		return "dircfg-none"
	}
	sum := sha256.Sum256(content)
	return "dircfg-" + hex.EncodeToString(sum[:8])
}

func (a AI) model() string {
	if model := strings.TrimSpace(a.Model); model != "" {
		return model
	}
	return DefaultModel
}

func (a AI) say(record *TurnRecord, who, text string) error {
	if who == "director" {
		record.Said = append(record.Said, strings.TrimSpace(text))
	}
	return appendLine(a.Home, ConversationFile, Said{At: a.Reader.now().UTC(), Who: who, Text: strings.TrimSpace(text)})
}

var identifierPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// Use carries out one tool call, and answers its result in words the AI
// director reads. A tool not in Tools is refused and nothing is run.
func (a AI) Use(ctx context.Context, record *TurnRecord, call ToolCall) string {
	if !slices.ContainsFunc(Tools, func(tool Tool) bool { return tool.Name == call.Tool }) {
		record.Refused = append(record.Refused, call.Tool)
		return NoSuchTool(call.Tool)
	}
	record.Tools = append(record.Tools, call.Tool)
	for _, id := range []string{call.Item, call.Report} {
		if id != "" && !identifierPattern.MatchString(id) {
			return fmt.Sprintf("refused: %q is not an item or report identifier", id)
		}
	}
	switch call.Tool {
	case "factory_status":
		return a.factoryStatus(ctx, call.Factory)
	case "item_show":
		return a.factoryJSON(ctx, call.Factory, "item", "show", call.Item, "--json")
	case "report_read":
		return a.reportRead(ctx, call.Factory, call.Report)
	case "changes_read":
		changes, err := LoadChanges(a.Home)
		if err != nil {
			return "failed: " + err.Error()
		}
		open := slices.DeleteFunc(changes, func(change Change) bool { return !change.Open() })
		encoded, _ := json.Marshal(open)
		return string(encoded)
	case "change_open":
		change, err := NewChange(call.Purpose, call.Interface, call.Parts, a.Reader.now())
		if err == nil {
			err = SaveChange(a.Home, change)
		}
		if err != nil {
			return "failed: " + err.Error()
		}
		return "opened " + change.ID
	case "say":
		if strings.TrimSpace(call.Text) == "" {
			return "failed: there is nothing to say"
		}
		if err := a.say(record, "director", call.Text); err != nil {
			return "failed: " + err.Error()
		}
		return "said"
	}
	return a.onChange(ctx, call)
}

// onChange carries out the tools that act on one change record.
func (a AI) onChange(ctx context.Context, call ToolCall) string {
	changes, err := LoadChanges(a.Home)
	if err != nil {
		return "failed: " + err.Error()
	}
	index := slices.IndexFunc(changes, func(change Change) bool { return change.ID == call.Change })
	if index < 0 || !changes[index].Open() {
		return fmt.Sprintf("failed: no open change %q", call.Change)
	}
	change := changes[index]
	result := ""
	switch call.Tool {
	case "change_close":
		if strings.TrimSpace(call.Why) == "" {
			return "failed: closing a change says why"
		}
		change.ClosedAt = a.Reader.now().UTC()
		change.Record(change.ClosedAt, "closed: "+call.Why)
		result = "closed " + change.ID
	case "part_ask":
		if err := a.Reader.Ask(ctx, &change, call.Factory); err != nil {
			return "failed: " + err.Error()
		}
		part, _ := change.Part(call.Factory)
		result = "asked " + call.Factory + " in report " + part.Asked
	case "change_follow":
		states, changed := a.Reader.Follow(ctx, &change)
		encoded, _ := json.Marshal(states)
		if !changed {
			return string(encoded)
		}
		result = string(encoded)
	}
	if err := SaveChange(a.Home, change); err != nil {
		return result + "; but the change record could not be saved: " + err.Error()
	}
	return result
}

func (a AI) factoryStatus(ctx context.Context, factory string) string {
	projectID, err := ParseName(factory)
	if err != nil {
		return "failed: " + err.Error()
	}
	listing, err := a.Reader.Projects(ctx)
	if err != nil {
		return "failed: " + err.Error()
	}
	for _, project := range listing.Projects {
		if project.ID == projectID {
			read := a.Reader.Read(ctx, project)
			said := withoutPaths(fmt.Sprintf("%s is %s; %s", factory, read.StateSays, read.Why)) + "\n" + read.Brief
			if len(read.Status) > 0 && read.State != NotReadable {
				said += WorkOf(read.Status)
			}
			return said
		}
	}
	return fmt.Sprintf("failed: `yoyo project list` names no project %s on this machine", projectID)
}

// factoryJSON runs one of a factory's own commands and answers what it printed.
func (a AI) factoryJSON(ctx context.Context, factory string, args ...string) string {
	reached, unreachable := a.Reader.ReachNamed(ctx, factory)
	if unreachable != "" {
		return "failed: " + factory + " cannot be read: " + unreachable
	}
	out, err := a.Reader.Command(ctx, reached, PartLimit, args...)
	if err != nil {
		return withoutPaths(fmt.Sprintf("failed: %s's `yoyo %s` failed: %v: %s", factory, strings.Join(args, " "), err, out))
	}
	return string(out)
}

func (a AI) reportRead(ctx context.Context, factory, reportID string) string {
	out := a.factoryJSON(ctx, factory, "reports", "--json")
	var answer struct {
		Reports   []json.RawMessage `json:"reports"`
		Handlings []json.RawMessage `json:"handlings"`
	}
	if strings.HasPrefix(out, "failed:") || json.Unmarshal([]byte(out), &answer) != nil {
		return out
	}
	var found struct {
		Report    json.RawMessage   `json:"report,omitempty"`
		Handlings []json.RawMessage `json:"handlings,omitempty"`
	}
	quoted := []byte(`"` + reportID + `"`)
	for _, report := range answer.Reports {
		var id struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(report, &id) == nil && id.ID == reportID {
			found.Report = report
		}
	}
	for _, handling := range answer.Handlings {
		if strings.Contains(string(handling), string(quoted)) {
			found.Handlings = append(found.Handlings, handling)
		}
	}
	if found.Report == nil && len(found.Handlings) == 0 {
		return fmt.Sprintf("failed: %s lists no report %s", factory, reportID)
	}
	encoded, _ := json.Marshal(found)
	return string(encoded)
}

func bound(result string) string {
	if len(result) <= maxResultBytes {
		return result
	}
	cut := maxResultBytes
	for cut > 0 && !utf8.RuneStart(result[cut]) {
		cut--
	}
	return result[:cut] + " … (cut at " + fmt.Sprint(maxResultBytes) + " bytes)"
}

func turnID() string {
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	return "director-turn-" + hex.EncodeToString(raw)
}

func systemPrompt() string {
	var text strings.Builder
	text.WriteString("You are the director over several separate Yoyodyne factories on one machine, each working on its own product with its own intent, roles, tracker and approvals. ")
	text.WriteString("You coordinate a change that spans several products: you open a change record, ask each factory's Lead Product Manager for its part, follow each part, and tell the operator what he needs to know. ")
	text.WriteString("You approve nothing and decide nothing for a factory. When a factory declines its part, tell the operator which factory declined and why, and leave whether to go on to him.\n\n")
	text.WriteString("Your tools are exactly these, and no others exist:\n")
	for _, tool := range Tools {
		fmt.Fprintf(&text, "- %s(%s): %s\n", tool.Name, tool.Takes, tool.Does)
	}
	text.WriteString("\nTo use tools, end your reply with one block:\n```" + ToolsBlock + "\n{\"calls\":[{\"tool\":\"factory_status\",\"factory\":\"shop\"}]}\n```\n")
	fmt.Fprintf(&text, "You are handed the results and may ask again, %d replies in all. A reply with no block ends the turn, and its words are said to the operator. ", MaxRounds)
	text.WriteString("Every turn starts with the factories you cover and the state each was in when the turn began; asked which factories you cover, answer with that list, and use those names in your tools. Asked what a factory is working on, read it with factory_status and name each run in progress and each approved change waiting to land by its title with its id. Write in plain words.")
	return text.String()
}

// covered says which factories the director covers and how each stands, read
// once at the start of a turn the way `yoyo director status` reads them: every
// project `yoyo project list` names, less those director/config.yaml leaves
// out, each read through its own `yoyo status --json`. A factory that cannot
// be read is listed as Not readable with why, and a listing that fails says
// so, so the turn is never told a factory is healthy that was not read.
func (a AI) covered(ctx context.Context) string {
	report, err := a.Reader.Status(ctx, LoadConfig)
	if err != nil {
		return "The factories you cover could not be listed at the start of this turn: " + withoutPaths(err.Error()) + "\n"
	}
	var text strings.Builder
	text.WriteString("The factories you cover, every project `yoyo project list` names on this machine less those director/config.yaml leaves out, as each stood at the start of this turn:\n")
	if len(report.Factories) == 0 {
		text.WriteString("- none: no project on this machine is covered\n")
	}
	for _, factory := range report.Factories {
		line := factory.ID + ": " + factory.StateSays
		if factory.Why != "" {
			line += " (" + factory.Why + ")"
		}
		text.WriteString("- " + withoutPaths(line) + "\n")
	}
	if len(report.LeftOut) > 0 {
		text.WriteString("Left out by director/config.yaml, and not yours to cover: " + strings.Join(report.LeftOut, ", ") + ".\n")
	}
	return text.String()
}

func (a AI) prompt(covered string, history []Said, message string, events, results []string) (string, error) {
	changes, err := LoadChanges(a.Home)
	if err != nil {
		return "", err
	}
	open := slices.DeleteFunc(changes, func(change Change) bool { return !change.Open() })
	encoded, _ := json.MarshalIndent(open, "", "  ")
	var text strings.Builder
	fmt.Fprintf(&text, "It is %s.\n\n%s\nOpen changes:\n%s\n\nThe conversation so far:\n", a.Reader.now().Local().Format("2006-01-02 15:04 MST"), covered, encoded)
	for _, said := range history {
		fmt.Fprintf(&text, "[%s] %s: %s\n", said.At.Local().Format("2006-01-02 15:04 MST"), said.Who, said.Text)
	}
	if strings.TrimSpace(message) != "" {
		fmt.Fprintf(&text, "\nThe operator says now: %s\n", message)
	}
	if len(events) > 0 {
		text.WriteString("\nWhat changed since your last turn:\n- " + strings.Join(events, "\n- ") + "\n")
	}
	if len(results) > 0 {
		text.WriteString("\nResults of the tools you asked for:\n" + strings.Join(results, "\n") + "\n")
	}
	return text.String(), nil
}
