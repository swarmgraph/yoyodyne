package director

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Asking a factory for its part of a change, and reading back what its Lead
// Product Manager made of the request (docs/designs/director.md, section 7).
// The director writes the whole request and holds it to the report store's
// limit before anything is run; the factory's own `yoyo part ask` files it as
// a report addressed to her. Her handling is read back with the factory's own
// `yoyo reports --json`, the admitted item with its `yoyo item show --json`,
// and the item's state with its `yoyo item live --json`. Every one of them is
// run through Reach and Command.

// MaxRequestBytes is the most a request for a part may be: the report store's
// limit on one report's text, which a test holds to the report package's.
const MaxRequestBytes = 4 << 10

// PartLimit is how long the director waits for a factory to file a request or
// show an item. A report read is a status-sized read and waits ReadLimit.
const PartLimit = 2 * time.Minute

// PartAskRun opens the run a request for a part is filed under in its
// factory, followed by the change id, so a reader of that factory's reports
// knows it came from the director.
const PartAskRun = "director-part:"

// Request is the request for the named factory's part of the change, as its
// Lead Product Manager reads it. It is refused where it would be over
// MaxRequestBytes: the director shortens or splits the part instead.
func Request(change Change, factory string) (string, error) {
	part, found := change.Part(factory)
	if !found {
		return "", fmt.Errorf("change %s has no part for %s", change.ID, factory)
	}
	needs := part.Interface
	if strings.TrimSpace(needs) == "" {
		needs = change.Interface
	}
	var text strings.Builder
	fmt.Fprintf(&text, "From the director: change %s spans several products, and this factory, %s, is asked for its part.\n\n", change.ID, part.Factory)
	fmt.Fprintf(&text, "Purpose: %s\n\n", change.Purpose)
	fmt.Fprintf(&text, "This factory's part: %s\n\n", part.Does)
	if strings.TrimSpace(needs) != "" {
		fmt.Fprintf(&text, "The interface this part needs:\n%s\n\n", needs)
	}
	if len(part.After) == 0 {
		text.WriteString("No part in another factory has to be done before this one.\n\n")
	} else {
		fmt.Fprintf(&text, "These parts in other factories must be done before this one starts: %s. ", strings.Join(earlier(change, *part), "; "))
		text.WriteString("Hold the item you admit behind each of them with a line in its description, `" + WaitsOnFactoryMarker + " <factory>:<item>`. Where an item is not admitted yet, the director names it in a later report.\n\n")
	}
	text.WriteString("Admit an item for this part against this factory's own goals, or decline it with your reason. Record what became of this report with a request whose `admitted` names the item, or whose `declined` says why: the director reads that back.")
	request := text.String()
	if size := len(strings.TrimSpace(request)); size > MaxRequestBytes {
		return "", fmt.Errorf("the request to %s for change %s is %d bytes, over the %d a report may carry; shorten the purpose, the part or the interface it names, or split the part", factory, change.ID, size, MaxRequestBytes)
	}
	return request, nil
}

// earlier is each part this one comes after, by factory, with its item where
// one is admitted.
func earlier(change Change, part Part) []string {
	named := make([]string, 0, len(part.After))
	for _, first := range part.After {
		other, _ := change.Part(first)
		if other != nil && other.Admitted != "" {
			named = append(named, fmt.Sprintf("%s's part, item %s there", first, other.Admitted))
			continue
		}
		named = append(named, first+"'s part, whose item is not admitted yet")
	}
	return named
}

// MarkerRequest is the one further report filed where an admitted item is not
// held behind the parts that come first: it names each line to add.
func MarkerRequest(change Change, part Part, missing []string) string {
	return fmt.Sprintf("From the director: change %s. Item %s, admitted in %s for its part, is not held behind the parts that must be done first. Add these lines to its description: %s.",
		change.ID, part.Admitted, part.Factory, strings.Join(missing, ", "))
}

// ReachNamed works out how to run the commands of the factory a name names,
// and why not where it cannot.
func (r Reader) ReachNamed(ctx context.Context, factory string) (Reached, string) {
	projectID, err := ParseName(factory)
	if err != nil {
		return Reached{}, err.Error()
	}
	listing, err := r.Projects(ctx)
	if err != nil {
		return Reached{}, err.Error()
	}
	for _, project := range listing.Projects {
		if project.ID == projectID {
			return r.Reach(project)
		}
	}
	return Reached{}, fmt.Sprintf("`yoyo project list` names no project %s on this machine", projectID)
}

// File has the named factory file a request through its own `yoyo part ask`,
// and answers the report it filed.
func (r Reader) File(ctx context.Context, change Change, factory, request string) (string, error) {
	if size := len(strings.TrimSpace(request)); size > MaxRequestBytes {
		return "", fmt.Errorf("the request to %s is %d bytes, over the %d a report may carry", factory, size, MaxRequestBytes)
	}
	reached, unreachable := r.ReachNamed(ctx, factory)
	if unreachable != "" {
		return "", fmt.Errorf("%s cannot be asked for its part: %s", factory, unreachable)
	}
	out, runErr := r.Command(ctx, reached, PartLimit, "part", "ask", "--change", change.ID, "--message", request, "--json")
	var answer struct {
		ReportID string `json:"report_id"`
		Error    string `json:"error"`
	}
	decodeErr := json.Unmarshal(out, &answer)
	switch {
	case runErr != nil || answer.Error != "":
		return "", fmt.Errorf("%s's `yoyo part ask` failed: %s", factory, strings.TrimPrefix(errorText(runErr)+": "+answer.Error, ": "))
	case decodeErr != nil || answer.ReportID == "":
		return "", fmt.Errorf("%s's `yoyo part ask --json` answer named no report", factory)
	}
	return answer.ReportID, nil
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Ask asks the named factory for its part and records the report it filed on
// the change. The caller saves the change.
func (r Reader) Ask(ctx context.Context, change *Change, factory string) error {
	request, err := Request(*change, factory)
	if err != nil {
		return err
	}
	id, err := r.File(ctx, *change, factory, request)
	if err != nil {
		return err
	}
	part, _ := change.Part(factory)
	part.Asked = id
	change.Record(r.now(), fmt.Sprintf("asked %s for its part, in report %s", factory, id))
	return nil
}

// Handled is what a factory's Lead Product Manager made of a request, read
// from her handling of its report: the item admitted, or why it was declined,
// or Waiting where she has said neither yet.
type Handled struct {
	Admitted string
	Declined string
	Waiting  string
}

// ReadHandling reads the factory's handling of one report through its own
// `yoyo reports --json`. The latest handling of the report is the answer, as
// the factory itself reads it.
func (r Reader) ReadHandling(ctx context.Context, factory, reportID string) (Handled, error) {
	reached, unreachable := r.ReachNamed(ctx, factory)
	if unreachable != "" {
		return Handled{}, fmt.Errorf("%s cannot be read: %s", factory, unreachable)
	}
	out, runErr := r.Command(ctx, reached, r.limit(), "reports", "--json")
	var answer struct {
		Handlings []struct {
			ReportID string `json:"report_id"`
			Reason   string `json:"reason"`
			Requests []struct {
				Admitted  string `json:"admitted"`
				CoveredBy string `json:"covered_by"`
				Declined  string `json:"declined"`
			} `json:"requests"`
			NeedsOperator bool      `json:"needs_operator"`
			Hand          string    `json:"hand"`
			RecordedAt    time.Time `json:"recorded_at"`
		} `json:"handlings"`
		Error string `json:"error"`
	}
	decodeErr := json.Unmarshal(out, &answer)
	switch {
	case runErr != nil || answer.Error != "":
		return Handled{}, fmt.Errorf("%s's `yoyo reports` failed: %s", factory, strings.TrimPrefix(errorText(runErr)+": "+answer.Error, ": "))
	case decodeErr != nil:
		return Handled{}, fmt.Errorf("%s's `yoyo reports --json` answer could not be read: %v", factory, decodeErr)
	}
	found := -1
	for index, handling := range answer.Handlings {
		if handling.ReportID == reportID && (found < 0 || !handling.RecordedAt.Before(answer.Handlings[found].RecordedAt)) {
			found = index
		}
	}
	if found < 0 {
		return Handled{Waiting: "its Lead Product Manager has not handled report " + reportID + " yet"}, nil
	}
	handling := answer.Handlings[found]
	var declined []string
	for _, request := range handling.Requests {
		if item := strings.TrimSpace(request.Admitted); item != "" {
			return Handled{Admitted: item}, nil
		}
		if item := strings.TrimSpace(request.CoveredBy); item != "" {
			return Handled{Admitted: item}, nil
		}
		if why := strings.TrimSpace(request.Declined); why != "" {
			declined = append(declined, why)
		}
	}
	if len(declined) > 0 {
		return Handled{Declined: strings.Join(declined, "; ")}, nil
	}
	return Handled{Waiting: "its Lead Product Manager handled report " + reportID + " without naming an item admitted or a reason for declining: " + strings.TrimSpace(handling.Reason)}, nil
}

// Held reads the admitted item's description through the factory's own
// `yoyo item show --json` and answers each marker line it lacks for the
// parts that come first.
func (r Reader) Held(ctx context.Context, change Change, part Part) ([]string, error) {
	reached, unreachable := r.ReachNamed(ctx, part.Factory)
	if unreachable != "" {
		return nil, fmt.Errorf("%s cannot be read: %s", part.Factory, unreachable)
	}
	out, runErr := r.Command(ctx, reached, PartLimit, "item", "show", part.Admitted, "--json")
	var answer struct {
		Description string `json:"description"`
		Error       string `json:"error"`
	}
	decodeErr := json.Unmarshal(out, &answer)
	switch {
	case runErr != nil || answer.Error != "":
		return nil, fmt.Errorf("%s's `yoyo item show` failed: %s", part.Factory, strings.TrimPrefix(errorText(runErr)+": "+answer.Error, ": "))
	case decodeErr != nil:
		return nil, fmt.Errorf("%s's `yoyo item show --json` answer could not be read: %v", part.Factory, decodeErr)
	}
	declared := WaitsOnFactory(answer.Description)
	var missing []string
	for _, first := range part.After {
		other, _ := change.Part(first)
		held := slices.ContainsFunc(declared, func(wait FactoryWait) bool {
			return wait.Problem == "" && wait.Factory == first && wait.Item == other.Admitted
		})
		if !held {
			missing = append(missing, fmt.Sprintf("`%s %s:%s`", WaitsOnFactoryMarker, first, other.Admitted))
		}
	}
	return missing, nil
}

// PartState is one part as `yoyo director changes` shows it, read live.
type PartState struct {
	Factory string `json:"factory"`
	Item    string `json:"item,omitempty"`
	// State says in words where the part stands, as its factory said.
	State string `json:"state"`
}

// Follow reads each part's state from its factory and records on the change
// what the factory says became of each request: the item admitted or the
// reason it was declined, and, once every part an admitted item comes after
// has its own item, the one further report where the item is not held behind
// them. It answers whether the record changed, for the caller to save.
func (r Reader) Follow(ctx context.Context, change *Change) ([]PartState, bool) {
	changed := false
	states := make([]PartState, len(change.Parts))
	for index := range change.Parts {
		part := &change.Parts[index]
		state := PartState{Factory: part.Factory}
		if part.Asked != "" && part.Admitted == "" && part.Declined == "" {
			handled, err := r.ReadHandling(ctx, part.Factory, part.Asked)
			switch {
			case err != nil:
				state.State = "asked in report " + part.Asked + "; what became of it could not be read: " + err.Error()
			case handled.Admitted != "":
				part.Admitted = handled.Admitted
				change.Record(r.now(), fmt.Sprintf("%s admitted item %s for its part", part.Factory, handled.Admitted))
				changed = true
			case handled.Declined != "":
				part.Declined = handled.Declined
				change.Record(r.now(), fmt.Sprintf("%s declined its part: %s", part.Factory, handled.Declined))
				changed = true
			default:
				state.State = "asked in report " + part.Asked + "; " + handled.Waiting
			}
		}
		switch {
		case part.Declined != "":
			state.State = "declined: " + part.Declined
		case part.Admitted != "":
			state.Item = part.Admitted
			state.State = r.itemState(ctx, *part)
			if r.followMarker(ctx, change, part) {
				changed = true
			}
		case part.Asked == "":
			state.State = "not asked yet"
		}
		states[index] = state
	}
	return states, changed
}

// followMarker checks an admitted item is held behind the parts it comes
// after, once each of them has an item, and files one further report where it
// is not. It answers whether the record changed.
func (r Reader) followMarker(ctx context.Context, change *Change, part *Part) bool {
	if part.MarkerFound || part.MarkerReport != "" || len(part.After) == 0 {
		return false
	}
	for _, first := range part.After {
		if other, _ := change.Part(first); other == nil || other.Admitted == "" {
			return false
		}
	}
	missing, err := r.Held(ctx, *change, *part)
	if err != nil {
		return false
	}
	if len(missing) == 0 {
		part.MarkerFound = true
		change.Record(r.now(), fmt.Sprintf("%s's item %s is held behind the parts that come first", part.Factory, part.Admitted))
		return true
	}
	id, err := r.File(ctx, *change, part.Factory, MarkerRequest(*change, *part, missing))
	if err != nil {
		return false
	}
	part.MarkerReport = id
	change.Record(r.now(), fmt.Sprintf("%s's item %s is not held behind the parts that come first; asked for the marker in report %s", part.Factory, part.Admitted, id))
	return true
}

// itemState is the admitted item's state, as its factory's own `yoyo item
// live` says it.
func (r Reader) itemState(ctx context.Context, part Part) string {
	live := r.AskLive(ctx, part.Factory, part.Admitted)
	return live.Why
}

// ChangesReport is everything `yoyo director changes` shows.
type ChangesReport struct {
	Changes []ShownChange `json:"changes"`
}

// ShownChange is one open change with each part's state read live.
type ShownChange struct {
	Change Change      `json:"change"`
	Parts  []PartState `json:"parts"`
	// Unsaved says why what was learned could not be recorded, where it could
	// not.
	Unsaved string `json:"unsaved,omitempty"`
}

// Render is the report as a person reads it, times in zone.
func (c ChangesReport) Render(zone *time.Location) string {
	if len(c.Changes) == 0 {
		return "No change that spans products is open.\n"
	}
	var text strings.Builder
	for _, shown := range c.Changes {
		change := shown.Change
		fmt.Fprintf(&text, "\n%s, opened %s\n", change.ID, change.OpenedAt.In(zone).Format("2006-01-02 15:04 MST"))
		fmt.Fprintf(&text, "  purpose: %s\n", oneLine(change.Purpose))
		for index, state := range shown.Parts {
			part := change.Parts[index]
			fmt.Fprintf(&text, "  %s: %s\n", state.Factory, oneLine(part.Does))
			if len(part.After) > 0 {
				fmt.Fprintf(&text, "    after: %s\n", strings.Join(part.After, ", "))
			}
			fmt.Fprintf(&text, "    now: %s\n", state.State)
		}
		if len(change.History) > 0 {
			last := change.History[len(change.History)-1]
			fmt.Fprintf(&text, "  last changed %s: %s\n", last.At.In(zone).Format("2006-01-02 15:04 MST"), last.Why)
		}
		if shown.Unsaved != "" {
			fmt.Fprintf(&text, "  not recorded: %s\n", shown.Unsaved)
		}
	}
	return text.String()
}
