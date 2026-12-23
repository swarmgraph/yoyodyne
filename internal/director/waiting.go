package director

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// WaitingCommand is the command that lists the decisions waiting on the
// operator, which every message about a growing list names.
const WaitingCommand = "yoyo director waiting"

// Waiting is one entry a factory's own status puts under
// standing.needs_human, as `yoyo director waiting` shows it. Every field is
// taken from the factory's answer as it gives it: the director words nothing
// about a factory's decision itself, and takes none (docs/designs/director.md,
// section 4).
type Waiting struct {
	Kind       string `json:"kind"`
	ID         string `json:"id,omitempty"`
	WorkItemID string `json:"work_item_id,omitempty"`
	// What is the entry's sentence, with its work items cited where the
	// factory cites them.
	What string `json:"what"`
	// Yours is whether the move is the operator's: the factory names him as
	// the entry's owner, or the owner is a role whose decision he has to type.
	Yours bool `json:"yours"`
	// Reason is the closed-list reason the entry is the operator's, in the
	// factory's words, and ReasonID the same reason as the factory stores it.
	// Both are empty on an entry that is not his.
	Reason   string `json:"reason,omitempty"`
	ReasonID string `json:"reason_id,omitempty"`
	// Whose is whose move the factory says it is, for an entry that is not
	// the operator's.
	Whose string `json:"whose,omitempty"`
	// Remedy is the act that ends the entry, and Command what is typed in the
	// factory to take it: what the factory says to type where a role's
	// decision needs the operator's hand, and otherwise the command the
	// remedy needs.
	Remedy  string `json:"remedy,omitempty"`
	Command string `json:"command,omitempty"`
}

// waitingAnswer is the part of a factory's status answer the waiting list is
// read from, leniently by field name for the same reason statusAnswer is.
type waitingAnswer struct {
	Standing *struct {
		NeedsHuman []struct {
			Kind       string           `json:"kind"`
			ID         string           `json:"id"`
			WorkItemID string           `json:"work_item_id"`
			Mover      ownership.Mover  `json:"mover"`
			Ownership  ownership.Answer `json:"ownership"`
			What       string           `json:"what"`
			SaidWhat   string           `json:"said_what"`
			Whose      string           `json:"whose"`
			SaidWhose  string           `json:"said_whose"`
			Reason     string           `json:"owner_reason"`
			HandSays   string           `json:"hand_says"`
			SaidHand   string           `json:"said_hand"`
		} `json:"needs_human"`
		NeedsHumanProblem string `json:"needs_human_problem"`
	} `json:"standing"`
}

// WaitingOf reads every needs_human entry from a factory's `yoyo status
// --json` answer, in the order the factory gives them, and what the factory
// says it could not read of that line. An answer that carries no standing is
// an error, so a factory whose list could not be read is never shown as
// having nothing waiting.
func WaitingOf(status []byte) ([]Waiting, string, error) {
	var answer waitingAnswer
	if err := json.Unmarshal(status, &answer); err != nil {
		return nil, "", fmt.Errorf("its status answer could not be read: %v", err)
	}
	if answer.Standing == nil {
		return nil, "", fmt.Errorf("its status answer says nothing about where the factory stands")
	}
	waiting := make([]Waiting, 0, len(answer.Standing.NeedsHuman))
	for _, entry := range answer.Standing.NeedsHuman {
		item := Waiting{
			Kind:       entry.Kind,
			ID:         entry.ID,
			WorkItemID: entry.WorkItemID,
			What:       firstOf(entry.SaidWhat, entry.What),
			Remedy:     entry.Ownership.Remedy,
			Command:    entry.Ownership.Capability,
		}
		if hand := entry.Ownership.Hand; hand != nil && hand.Types != "" {
			item.Command = hand.Types
		}
		if entry.Mover.IsOperator() || entry.Ownership.Owner.IsOperator() {
			item.Yours = true
			item.Reason, item.ReasonID = entry.Reason, string(entry.Ownership.Reason)
		} else {
			item.Yours = entry.Ownership.NeedsHand()
			item.Whose = firstOf(entry.SaidWhose, entry.Whose)
			if item.Yours {
				// A role decided it and the operator types it: what the factory
				// says of that is whose move it is.
				item.Whose = firstOf(entry.SaidHand, entry.HandSays, item.Whose)
			}
		}
		waiting = append(waiting, item)
	}
	return waiting, answer.Standing.NeedsHumanProblem, nil
}

// Yours counts the entries whose move is the operator's, which is the count
// the watch keeps for each factory and tells him about when it grows.
func Yours(waiting []Waiting) int {
	count := 0
	for _, item := range waiting {
		if item.Yours {
			count++
		}
	}
	return count
}

// FactoryWaiting is one factory's list, as `yoyo director waiting` shows it.
type FactoryWaiting struct {
	ID string `json:"id"`
	// Directory is where the factory's commands are typed: the checkout it is
	// bound to, or the directory of its configuration. It is shown, never
	// kept.
	Directory string `json:"directory,omitempty"`
	// Unread is why the list could not be read, where it could not; such a
	// factory is never shown as having nothing waiting.
	Unread string `json:"unread,omitempty"`
	// EarlierHome marks a list unread because the factory is still kept in
	// the earlier home, which is not a fault, so it is not shown as an error.
	EarlierHome bool `json:"earlier_home,omitempty"`
	// Problem is what the factory itself says it could not read of the line.
	Problem string `json:"problem,omitempty"`
	// Yours counts the entries that are the operator's and Others the rest,
	// which wait on a role, the harness or nobody. Entries carries both, each
	// marked by its own Yours, so the JSON form always holds the whole list;
	// only the printed form leaves the others out unless asked.
	Yours   int       `json:"yours"`
	Others  int       `json:"others"`
	Entries []Waiting `json:"entries"`
	ReadAt  time.Time `json:"read_at"`
}

// WaitingReport is everything `yoyo director waiting` shows.
type WaitingReport struct {
	Home      string           `json:"home"`
	LeftOut   []string         `json:"left_out,omitempty"`
	Factories []FactoryWaiting `json:"factories"`
}

// Waiting reads every covered factory, as Status does, and lists each one's
// needs_human entries.
func (r Reader) Waiting(ctx context.Context, load func(home string) (Config, error)) (WaitingReport, error) {
	report, err := r.Status(ctx, load)
	if err != nil {
		return WaitingReport{}, err
	}
	waiting := WaitingReport{Home: report.Home, LeftOut: report.LeftOut, Factories: []FactoryWaiting{}}
	for _, factory := range report.Factories {
		waiting.Factories = append(waiting.Factories, factory.Waiting())
	}
	return waiting, nil
}

// Waiting is the factory's list, read from the status answer it was read
// with.
func (f Factory) Waiting() FactoryWaiting {
	listed := FactoryWaiting{ID: f.ID, Directory: f.Directory, ReadAt: f.ReadAt, Entries: []Waiting{}}
	if f.State == NotReadable || f.State == EarlierHome {
		listed.Unread, listed.EarlierHome = f.Why, f.State == EarlierHome
		return listed
	}
	entries, problem, err := WaitingOf(f.Status)
	if err != nil {
		listed.Unread = err.Error()
		return listed
	}
	listed.Entries, listed.Problem, listed.Yours = entries, problem, Yours(entries)
	listed.Others = len(entries) - listed.Yours
	return listed
}

// WaitingAllFlag is the flag that has `yoyo director waiting` print every
// entry, the ones that are not the operator's included.
const WaitingAllFlag = "--all"

// Render is the report as `yoyo director waiting` prints it: one block per
// factory, opening with its id, how many of its entries are the operator's,
// and where its commands are typed, then each of his entries with what it is,
// the reason it is his, and the command that takes it in that factory. The
// entries that are not his are counted in one line and listed, each with whose
// move it is, only when all is set: the command is the operator's list of his
// own decisions, and a factory's other entries would bury them. It lists
// decisions and takes none.
func (r WaitingReport) Render(zone *time.Location, all bool) string {
	var out strings.Builder
	if all {
		out.WriteString("Every decision each factory's own status lists as needing a person, yours and the ones that are not. The director takes none of them: each is taken in its own factory, with the command shown.\n")
	} else {
		out.WriteString("The decisions waiting on you in each factory. The director takes none of them: each is taken in its own factory, with the command shown.\n")
	}
	if len(r.LeftOut) > 0 {
		fmt.Fprintf(&out, "Left out by the director's configuration: %s.\n", strings.Join(r.LeftOut, ", "))
	}
	if len(r.Factories) == 0 {
		out.WriteString("\nNo factory on this machine is covered.\n")
		return out.String()
	}
	for _, factory := range r.Factories {
		fmt.Fprintf(&out, "\n%s: ", factory.ID)
		switch {
		case factory.EarlierHome:
			out.WriteString("its list could not be read\n")
			out.WriteString("  because " + factory.Unread + "\n")
		case factory.Unread != "":
			out.WriteString("its list could not be read\n")
			out.WriteString("  error: " + factory.Unread + "\n")
		case len(factory.Entries) == 0:
			out.WriteString("nothing waiting\n")
		default:
			out.WriteString(decisions(factory.Yours) + " waiting on you\n")
		}
		fmt.Fprintf(&out, "  read at %s\n", factory.ReadAt.In(zone).Format("2006-01-02 15:04:05 MST"))
		shown := factory.Yours
		if all {
			shown = len(factory.Entries)
		}
		if factory.Directory != "" && shown > 0 {
			out.WriteString("  type its commands in " + factory.Directory + "\n")
		}
		if factory.Problem != "" {
			out.WriteString("  not all of its list could be read: " + factory.Problem + "\n")
		}
		if factory.Others > 0 {
			if all {
				fmt.Fprintf(&out, "  %s not yours, listed after yours\n", others(factory.Others))
			} else {
				fmt.Fprintf(&out, "  %s not yours; %s %s lists them\n", others(factory.Others), WaitingCommand, WaitingAllFlag)
			}
		}
		for _, entry := range factory.Entries {
			if entry.Yours {
				renderEntry(&out, entry)
			}
		}
		if all {
			for _, entry := range factory.Entries {
				if !entry.Yours {
					renderEntry(&out, entry)
				}
			}
		}
	}
	return out.String()
}

// renderEntry prints one entry: what it is, the reason it is the operator's
// or whose move it is, and the command that takes it.
func renderEntry(out *strings.Builder, entry Waiting) {
	label := entry.Kind
	if entry.ID != "" {
		label += " " + entry.ID
	}
	fmt.Fprintf(out, "  - [%s] %s\n", label, oneLine(entry.What))
	switch {
	case entry.Reason != "":
		out.WriteString("    yours, because: " + oneLine(entry.Reason) + "\n")
	case entry.Yours:
		out.WriteString("    yours to type: " + oneLine(entry.Whose) + "\n")
	case entry.Whose != "":
		out.WriteString("    not yours: " + oneLine(entry.Whose) + "\n")
	default:
		out.WriteString("    not yours\n")
	}
	if entry.Command != "" {
		out.WriteString("    command: " + oneLine(entry.Command) + "\n")
	} else if entry.Remedy != "" {
		out.WriteString("    ends when: " + oneLine(entry.Remedy) + "\n")
	}
}

func decisions(n int) string {
	if n == 1 {
		return "1 decision"
	}
	return fmt.Sprintf("%d decisions", n)
}

func others(n int) string {
	if n == 1 {
		return "1 other entry is"
	}
	return fmt.Sprintf("%d other entries are", n)
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func firstOf(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
