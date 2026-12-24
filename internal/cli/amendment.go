package cli

// Reading the changes agents have proposed to documents they do not own, and
// deciding them.
//
// A decision is the only thing these commands write, and it is written to the
// proposal rather than to the document: approving records that the owner's
// authority came down in favour of the change, and the change itself is then
// made in the artifact by the role that owns it, under a revision saying so.
// Nothing here edits an artifact, which is what keeps a proposal from being an
// edit somebody wrote in advance and got approved by another name.
//
// Who decides is the document's owner: the architect for the designs,
// specifications, and decision records, and the Lead Product Manager for the
// product home, each from its own conversation (internal/chat/amendmentdecision.go).
// What these commands record is the operator's decision: on a change to the
// brief or the goals that does not say it is consistent with
// their intent, which is his, and on any other where he overrides the owner. The
// record says the operator exercised the owner's authority rather than
// pretending the owner answered.

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/intervention"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type amendmentOutput struct {
	Proposals []amendment.Proposal `json:"proposals,omitempty"`
	// Decided pairs each listed proposal with what became of it, keyed by
	// proposal id, so a machine-readable listing says which of them is still
	// waiting without the reader having to join two lists.
	Decided map[string]amendment.Decision `json:"decided,omitempty"`
	// Unlanded is every approved proposal no landed revision names as carried,
	// with its approval: the changes still owed to their documents, oldest
	// approval first. Only a landing that names a proposal takes it off
	// (amendment.Unlanded); a revision of the same document that does not name
	// it leaves it here.
	Unlanded []amendment.Approved `json:"unlanded,omitempty"`
	// Landed pairs a shown proposal with the landed revision that carries it,
	// where one does.
	Landed map[string]amendment.Landing `json:"landed,omitempty"`
	// Carried pairs a shown proposal with every revision in a started run that
	// names it as carried, landed or not, in the order they were recorded.
	Carried map[string][]amendment.Carriage `json:"carried,omitempty"`
	Error   string                          `json:"error,omitempty"`
}

func runAmendment(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printAmendmentUsage(stdout)
		return 0
	}
	switch args[0] {
	case "list":
		return listAmendments(args[1:], stdout, stderr)
	case "show":
		return showAmendment(args[1:], stdout, stderr)
	case "approve":
		return decideAmendment("approve", amendment.VerdictApproved, args[1:], stdout, stderr)
	case "decline":
		return decideAmendment("decline", amendment.VerdictDeclined, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown amendment command %q\n\n", args[0])
		printAmendmentUsage(stderr)
		return 2
	}
}

func listAmendments(args []string, stdout, stderr io.Writer) int {
	flags := newAmendmentFlags("amendment list", stderr)
	all := flags.set.Bool("all", false, "include proposals that have already been decided")
	owner := flags.set.String("owner", "", "list only what one role is being asked to decide")
	if code, ok := flags.parse(args, 0); !ok {
		return code
	}
	store, code := flags.store(stderr)
	if code != 0 {
		return code
	}
	records, err := store.List()
	if err != nil {
		return reportAmendmentError(stdout, stderr, *flags.jsonOutput, err)
	}
	listed := amendment.Pending(records)
	if *all {
		listed = amendment.Proposals(records)
	}
	if named := strings.TrimSpace(*owner); named != "" {
		// A role nobody owns anything as is refused rather than filtered on. An
		// operator who mistyped it would otherwise read "nothing is waiting" as an
		// answer about the queue instead of about their typing.
		if !ownsArtifacts(domain.AgentRole(named)) {
			return reportAmendmentError(stdout, stderr, *flags.jsonOutput,
				fmt.Errorf("no role %q owns any artifact; --owner is one of %s", named, strings.Join(artifactOwners(), ", ")))
		}
		listed = ownedBy(listed, domain.AgentRole(named))
	}
	unlanded := amendment.Unlanded(records)
	if named := strings.TrimSpace(*owner); named != "" {
		unlanded = unlandedFor(unlanded, domain.AgentRole(named))
	}
	decided := decisionsOn(records, listed)
	if *flags.jsonOutput {
		return writeJSON(stdout, stderr, amendmentOutput{Proposals: listed, Decided: decided, Unlanded: unlanded})
	}
	if len(listed) == 0 {
		fmt.Fprintln(stdout, "no proposed changes are waiting to be decided")
	}
	for _, proposal := range listed {
		fmt.Fprint(stdout, proposal.Render())
		if decision, settled := decided[proposal.ID]; settled {
			fmt.Fprint(stdout, decision.Render())
		}
	}
	renderUnlanded(stdout, unlanded)
	return 0
}

// renderUnlanded says which approved changes no landed revision carries yet.
// It is said beside the undecided ones because an approval writes nothing:
// each of these is still owed to its document by the role that owns it.
func renderUnlanded(stdout io.Writer, unlanded []amendment.Approved) {
	if len(unlanded) == 0 {
		fmt.Fprintln(stdout, "no approved change is waiting to be written into its document")
		return
	}
	fmt.Fprintf(stdout, "\n%d approved change(s) are not yet written into their documents: no landed revision names them as carried.\n", len(unlanded))
	for _, approved := range unlanded {
		fmt.Fprint(stdout, approved.RenderUnlanded())
	}
}

// unlandedFor narrows the approved changes not yet written to one owner's.
func unlandedFor(unlanded []amendment.Approved, owner domain.AgentRole) []amendment.Approved {
	var matched []amendment.Approved
	for _, approved := range unlanded {
		if approved.Proposal.Owner == owner {
			matched = append(matched, approved)
		}
	}
	return matched
}

func showAmendment(args []string, stdout, stderr io.Writer) int {
	flags := newAmendmentFlags("amendment show", stderr)
	if code, ok := flags.parse(args, 1); !ok {
		return code
	}
	store, code := flags.store(stderr)
	if code != 0 {
		return code
	}
	records, err := store.List()
	if err != nil {
		return reportAmendmentError(stdout, stderr, *flags.jsonOutput, err)
	}
	found, ok := amendment.Find(records, flags.id())
	if !ok {
		return reportAmendmentError(stdout, stderr, *flags.jsonOutput,
			fmt.Errorf("no proposed change %q was raised for this product", flags.id()))
	}
	decided := decisionsOn(records, []amendment.Proposal{found})
	var landed map[string]amendment.Landing
	landing, carried := amendment.LandingOn(records, found.ID)
	if carried {
		landed = map[string]amendment.Landing{found.ID: landing}
	}
	if *flags.jsonOutput {
		var carriedBy map[string][]amendment.Carriage
		if carriages := amendment.CarriagesOn(records, found.ID); len(carriages) > 0 {
			carriedBy = map[string][]amendment.Carriage{found.ID: carriages}
		}
		return writeJSON(stdout, stderr, amendmentOutput{Proposals: []amendment.Proposal{found}, Decided: decided, Landed: landed, Carried: carriedBy})
	}
	fmt.Fprint(stdout, found.Render())
	if decision, settled := decided[found.ID]; settled {
		fmt.Fprint(stdout, decision.Render())
		if decision.Verdict == amendment.VerdictApproved {
			carriages := amendment.CarriagesOn(records, found.ID)
			for _, carriage := range carriages {
				fmt.Fprint(stdout, carriage.Render())
			}
			switch {
			case carried:
				fmt.Fprintf(stdout, "      written: revision %d of %s carries it, landed in commit %s by run %s\n",
					landing.Revision, landing.Artifact, landing.Commit, landing.Run)
			case len(carriages) > 0:
				fmt.Fprintf(stdout, "      written and not landed yet: no revision of %s that names it has landed\n", found.Artifact)
			default:
				fmt.Fprintf(stdout, "      not yet written: no revision of %s names it as carried\n", found.Artifact)
			}
		}
		return 0
	}
	// Who it is waiting on is said in so many words, because a pending proposal
	// read as the operator's when its owner decides it is an approval routed to
	// him for nothing.
	if found.ReservedForOperator() {
		fmt.Fprintf(stdout, "      waiting on you, under the %s's authority\n", found.Owner)
		return 0
	}
	fmt.Fprintf(stdout, "      waiting on the %s, who decides it from its conversation; you may still decide it here to override\n", found.Owner)
	return 0
}

// decideAmendment records what became of one proposal. The authority is the
// artifact's owner and is never asked for: it follows from the document, so an
// operator cannot decide a design change under the product manager's authority
// by naming the wrong role.
func decideAmendment(verb string, verdict amendment.Verdict, args []string, stdout, stderr io.Writer) int {
	flags := newAmendmentFlags("amendment "+verb, stderr)
	reason := flags.set.String("reason", "", "why this was decided; required when declining")
	if code, ok := flags.parse(args, 1); !ok {
		return code
	}
	store, code := flags.store(stderr)
	if code != 0 {
		return code
	}
	found, decision, err := recordAmendmentDecision(store, *flags.configPath, flags.id(), verdict, *reason, "yoyo amendment "+verb, stderr)
	if err != nil {
		return reportAmendmentError(stdout, stderr, *flags.jsonOutput, err)
	}
	if *flags.jsonOutput {
		return writeJSON(stdout, stderr, amendmentOutput{
			Proposals: []amendment.Proposal{found},
			Decided:   map[string]amendment.Decision{found.ID: decision},
		})
	}
	fmt.Fprint(stdout, found.Render())
	fmt.Fprint(stdout, decision.Render())
	if verdict == amendment.VerdictApproved {
		// Said in the imperative because it is the next thing somebody has to do.
		// An approval that everybody reads as "done" is how an approved change
		// quietly never happens.
		fmt.Fprintf(stdout, "amend %s as the %s, recording the revision under that role\n", found.Artifact, found.Owner)
	}
	return 0
}

// recordAmendmentDecision is the decision itself, as `yoyo amendment approve`
// and `decline` record it and as the dashboard records the same decision: the
// proposal found in the log, decided under its owner's authority by the
// operator, appended, and noted as a step a person took. how is the verb the
// step is said to have been taken with.
func recordAmendmentDecision(store *runstate.AmendmentStore, configPath, id string, verdict amendment.Verdict, reason, how string, stderr io.Writer) (amendment.Proposal, amendment.Decision, error) {
	records, err := store.List()
	if err != nil {
		return amendment.Proposal{}, amendment.Decision{}, err
	}
	found, ok := amendment.Find(records, id)
	if !ok {
		return amendment.Proposal{}, amendment.Decision{}, fmt.Errorf("no proposed change %q was raised for this product", id)
	}
	decision, err := found.Decide(verdict, amendment.DeciderOperator, reason, time.Now())
	if err != nil {
		return amendment.Proposal{}, amendment.Decision{}, err
	}
	if err := store.Decide(decision); err != nil {
		return amendment.Proposal{}, amendment.Decision{}, err
	}
	step := handStep{
		kind:    intervention.KindApprove,
		subject: found.ID + " on " + found.Artifact,
		said:    "approved the proposed change " + found.ID + " to " + found.Artifact + " with " + how,
	}
	if verdict != amendment.VerdictApproved {
		step.kind = intervention.KindDecline
		step.said = "declined the proposed change " + found.ID + " to " + found.Artifact + " with " + how
	}
	noteHandStepFor(configPath, stderr, step)
	return found, decision, nil
}

// ownedBy narrows a listing to what one role is being asked to decide, which is
// how an operator deciding in an absent owner's stead reads only that owner's
// queue.
func ownedBy(proposals []amendment.Proposal, owner domain.AgentRole) []amendment.Proposal {
	matched := make([]amendment.Proposal, 0, len(proposals))
	for _, proposal := range proposals {
		if proposal.Owner == owner {
			matched = append(matched, proposal)
		}
	}
	return matched
}

// artifactOwners names the roles that own an artifact at all, derived from the
// ownership table rather than listed again here: a second list would be one a
// later kind could be added without.
func artifactOwners() []string {
	var owners []string
	for _, kind := range artifact.Kinds() {
		owner, known := artifact.Owner(kind)
		if !known || slices.Contains(owners, string(owner)) {
			continue
		}
		owners = append(owners, string(owner))
	}
	sort.Strings(owners)
	return owners
}

func ownsArtifacts(role domain.AgentRole) bool {
	return slices.Contains(artifactOwners(), string(role))
}

func decisionsOn(records []amendment.Record, proposals []amendment.Proposal) map[string]amendment.Decision {
	decided := make(map[string]amendment.Decision)
	for _, proposal := range proposals {
		if decision, settled := amendment.DecisionOn(records, proposal.ID); settled {
			decided[proposal.ID] = decision
		}
	}
	if len(decided) == 0 {
		return nil
	}
	return decided
}

// amendmentFlags is the flag set every amendment command shares: which
// configuration names the product whose log this is, and how to report the
// result.
type amendmentFlags struct {
	set        *flag.FlagSet
	name       string
	configPath *string
	jsonOutput *bool
	// args are the positional arguments, collected by parse rather than read off
	// the flag set, because the flags may come after them.
	args []string
}

func newAmendmentFlags(name string, stderr io.Writer) *amendmentFlags {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(stderr)
	return &amendmentFlags{
		set:        set,
		name:       name,
		configPath: set.String("config", "", "configuration file path (default: the nearest project configuration)"),
		jsonOutput: set.Bool("json", false, "emit machine-readable JSON"),
	}
}

// parse reads the flags and the positional arguments, in whatever order they
// were typed, which is what parseArguments is for: `amendment approve <id>
// --reason ...` is what the usage text and the documentation say to type.
func (f *amendmentFlags) parse(args []string, positional int) (int, bool) {
	parsed, err := parseArguments(f.set, args)
	if err != nil {
		return 2, false
	}
	f.args = parsed
	if len(f.args) != positional {
		if positional == 0 {
			fmt.Fprintf(f.set.Output(), "%s does not accept positional arguments\n", f.name)
		} else {
			fmt.Fprintf(f.set.Output(), "%s requires exactly one proposal id\n", f.name)
		}
		printAmendmentUsage(f.set.Output())
		return 2, false
	}
	return 0, true
}

// id is the proposal a command was given, for the commands that take one.
func (f *amendmentFlags) id() string {
	return argumentAt(f.args, 0)
}

// store opens the product's proposal log. It is the same log the runs append
// to, addressed the same way: by the product the configuration names, in the
// state root everything durable shares.
func (f *amendmentFlags) store(stderr io.Writer) (*runstate.AmendmentStore, int) {
	resolved, err := loadConfiguration(*f.configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return nil, 1
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return nil, 1
	}
	store, err := runstate.NewAmendmentStore(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return nil, 1
	}
	return store, 0
}

func reportAmendmentError(stdout, stderr io.Writer, jsonOutput bool, err error) int {
	if jsonOutput {
		if code := writeJSON(stdout, stderr, amendmentOutput{Error: err.Error()}); code != 0 {
			return code
		}
		return 1
	}
	fmt.Fprintln(stderr, err)
	return 1
}

func printAmendmentUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo amendment <list|show|approve|decline> [options]

The canonical documents each belong to one role, and a role that does not own
one proposes a change to it rather than making it. This is where those proposals
arrive: what document, what should change, why, who proposed it, and which role
is being asked to decide.

A decision is the only thing these commands write, and they write it to the
proposal rather than to the document. Approving records that the owner's
authority came down in favour of the change; the change itself is then made in
the document by the role that owns it, in a revision recorded under that role.
Nothing an unapproved proposal contains ever reaches a document, and neither
does anything an approved one contains.

The role that owns the document decides a proposal against it, from its own
conversation: the architect for the designs, specifications, and decision
records, and the Lead Product Manager for the product home. You are told
afterwards and are not asked. What waits on you is a change to the brief or the goals that changes what they intend, or does not say whether
it does, because a change of fundamental intent is yours. Each proposal says
which it is.

An approved change counts as written only once a landed revision of its
document names it as carried. A revision of the same document that does not
name it leaves it listed as not yet written, whenever it lands.

A decision recorded here is yours, under the authority of the role that owns
the document. You may record one on any proposal still undecided, which is how
you override the owner; the record says you exercised that role's authority.

  list [--all] [--owner <role>]   what is waiting to be decided, and every
                                  approved change no landed revision carries yet
  show <id>                       one proposal and what became of it
  approve <id> [--reason <why>]   record the change as authorized
  decline <id> --reason <why>     turn it down, keeping why

Options:
  --config <path>       configuration file (default: the nearest .yoyodyne/config.yaml)
  --json                emit machine-readable JSON`)
}
