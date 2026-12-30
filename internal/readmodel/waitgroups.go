package readmodel

// What the not-startable work waits on, counted by who moves it.
//
// On 2026-09-27 the operator read "140 admitted items nothing will pull, of
// 140 admitted items" and asked what it meant and what he was supposed to do
// with it. Forty-five of them were ready and waited only for a developer slot,
// filed as stalled; the rest waited on six different things, none of them his.
// The line said neither. So the ready work waiting for a slot is counted on a
// line of its own and never inside the not-startable count, and the rest is
// counted by what it waits on, each group with its next step and whose it is,
// and one sentence says whether any of it is the operator's.

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// SlotWait is ready work that nothing refuses and that waits only for a
// developer slot, because every slot is taken. It is not refused work: the
// harness starts the next of these the moment a run in flight finishes, and
// nothing is asked of anybody.
type SlotWait struct {
	// Ready is how many admitted items are ready and waiting for a slot.
	Ready int `json:"ready"`
	// Slots is the configured developer slots, and InFlight how many runs hold
	// them — which can exceed Slots where runs were started beyond it.
	Slots    int `json:"slots"`
	InFlight int `json:"in_flight"`
	// Items names them, in the Lead Product Manager's order: the order the
	// harness pulls them in as slots free.
	Items []WorkItemRef `json:"items"`
	// Line and Next are Says and Next as the reading worded them, carried so the
	// dashboard prints the terminal's words rather than composing its own.
	Line string `json:"says"`
	Next string `json:"next"`
}

// said fills in the carried sentences once the wait is counted.
func (w *SlotWait) said() {
	w.Line = w.Says()
	w.Next = slotWaitNext
}

// slotWaitNext is what happens to the slot wait, and whose move it is: nobody's.
const slotWaitNext = "not counted as not startable: the harness starts the next one as a run in flight finishes, and nothing is asked of anybody"

// Says is the slot wait in the words the not-startable line and the dashboard
// print: "45 ready, waiting for a developer slot; 3 slots, all taken".
func (w SlotWait) Says() string {
	taken := "all taken"
	if w.Slots == 1 {
		taken = "taken"
	}
	return fmt.Sprintf("%d ready, waiting for a developer slot; %s, %s", w.Ready, count(w.Slots, "slot"), taken)
}

// WaitGroup is the not-startable items that wait on one thing, counted, with
// the next step and whose move it is. The groups are the queue's own piles —
// Kind is the backlog's vocabulary — with the held pile split by which of its
// two waits it is in and the conversation pile split by the role that carries
// it, because each of those is a different person to go to.
type WaitGroup struct {
	Kind backlog.HoldKind `json:"kind"`
	// Awaiting is which wait a held group is in, and empty for every other.
	Awaiting HeldWait `json:"awaiting,omitempty"`
	Count    int      `json:"count"`
	// WaitsOn is what the items wait on, in the words the line prints after the
	// count, the verb agreeing with it: "wait on the development manager's
	// decision", "waits on" for one.
	WaitsOn string `json:"waits_on"`
	// Next is the next step, and Mover whose it is: the owner the ownership
	// registry resolved for what the group is held behind, whose whole answer
	// is Ownership.
	Next      string           `json:"next"`
	Mover     Mover            `json:"mover"`
	Ownership ownership.Answer `json:"ownership"`
	// Items names the items in the group, in the Lead Product Manager's order.
	Items []WorkItemRef `json:"items"`
}

// Says is the group as one line prints it: the count, what it waits on, the
// next step, and whose it is where that is known.
func (g WaitGroup) Says() string {
	if g.Mover == "" {
		return fmt.Sprintf("%s — next: %s", g.counted(), g.Next)
	}
	return fmt.Sprintf("%s — next: %s; whose: %s", g.counted(), g.Next, g.Mover.Possessive())
}

// counted is the count and what it waits on.
func (g WaitGroup) counted() string {
	return fmt.Sprintf("%d %s", g.Count, g.WaitsOn)
}

// stalledGroupSays opens the line of the items a stopped choosing of work
// holds, before what stopped it.
const stalledGroupSays = "are ready and nothing is choosing work: "

// restartGroupSays opens the line of the items that wait while the watch
// session restarts onto a new build, in place of stalledGroupSays: an ordinary
// restart is a restart, not work nobody is choosing.
const restartGroupSays = "are ready and held while the watch session restarts onto a new build: "

// stallGroupSays is how the stall's group opens for the stall given.
func stallGroupSays(stall Stall) string {
	if stall.Reason == ReasonRedeploying {
		return restartGroupSays
	}
	return stalledGroupSays
}

// withoutStallGroupSays is what the stall's group waits on with its opening
// taken off, whichever opening it has.
func withoutStallGroupSays(waitsOn string) string {
	for _, opening := range []string{stalledGroupSays, restartGroupSays} {
		if trimmed, found := strings.CutPrefix(waitsOn, opening); found {
			return trimmed
		}
	}
	return waitsOn
}

// agree makes a plural phrase's verb agree with a count of one: "wait on" is
// "waits on", and "are" is "is".
func agree(number int, phrase string) string {
	if number != 1 {
		return phrase
	}
	switch {
	case strings.HasPrefix(phrase, "wait "):
		return "waits " + strings.TrimPrefix(phrase, "wait ")
	case strings.HasPrefix(phrase, "are "):
		return "is " + strings.TrimPrefix(phrase, "are ")
	}
	return phrase
}

// waitGroupRank is the order the groups are listed in: the ones a person moves
// first, then the harness's, then the ones that clear on their own or that
// nothing here can explain.
var waitGroupRank = map[backlog.HoldKind]int{
	backlog.HeldForAPerson:     0,
	backlog.HeldByDirective:    1,
	backlog.HeldForAGate:       2,
	backlog.HeldForDesign:      3,
	backlog.HeldByStall:        4,
	backlog.HeldByScheduler:    5,
	backlog.HeldWaitingOn:      6,
	backlog.HeldInherited:      7,
	backlog.HeldByConversation: 8,
	backlog.HeldParked:         9,
	backlog.HeldCovered:        10,
	backlog.HeldUnread:         11,
	backlog.HeldByEpicBudget:   12,
	backlog.HeldOutsideEpics:   13,
}

// waitGroups gathers not-startable items into their groups as the reading
// meets them, so the groups are counted from the same entries the refusals are.
type waitGroups struct {
	groups map[string]*WaitGroup
	stall  Stall
	held   switches
	// unfinished is the work a decision to wait may still be waiting on.
	unfinished map[string]bool
}

func newWaitGroups(stall Stall, held switches) *waitGroups {
	return &waitGroups{groups: map[string]*WaitGroup{}, stall: stall, held: held}
}

// add puts one refused entry in its group. The entry is the queue's own, so a
// held entry's wait and a conversation entry's role are read off it rather
// than off the refusal's sentence.
func (w *waitGroups) add(entry backlog.Entry, kind backlog.HoldKind) {
	group := w.shape(entry, kind)
	key := string(group.Kind) + "\x00" + string(group.Awaiting) + "\x00" + string(group.Mover)
	if group.Kind == backlog.HeldInherited {
		key += "\x00" + group.WaitsOn
	}
	existing, ok := w.groups[key]
	if !ok {
		existing = &group
		w.groups[key] = existing
	}
	existing.Count++
	existing.Items = append(existing.Items, WorkItemRef{WorkItemID: entry.ID, Title: entry.Title})
}

// shape is the group one entry belongs to, with everything but its count and
// items: what it waits on, the next step, and whose move that is. Whose move it
// is is the ownership registry's, asked of what the group is held behind:
// held work by which of its waits it is in, a directive, a human gate, a
// stall, or a conversation as the entries on the attention line for the same
// thing are, and a parking or other work as held work.
func (w *waitGroups) shape(entry backlog.Entry, kind backlog.HoldKind) WaitGroup {
	switch kind {
	case backlog.HeldForAPerson:
		if entry.AwaitingNamedEpics {
			return ownedGroup(WaitGroup{Kind: kind, Awaiting: HeldAwaitingNamedEpics,
				WaitsOn: "wait on the epics the operator named letting the item start, with a decision already recorded",
				Next:    "the harness carries the recorded decision out at the first pull after the item may start"},
				ownership.KindHeldWork, ownership.Record{AwaitingCarryOut: true})
		}
		if _, carryOut := entry.Awaits(); carryOut {
			return ownedGroup(WaitGroup{Kind: kind, Awaiting: HeldAwaitingCarryOut,
				WaitsOn: "wait on the harness carrying out a decision already recorded",
				Next:    "the harness acts on the recorded decision — a repair, a re-run, or a re-armed merge — at its next pull"},
				ownership.KindHeldWork, ownership.Record{AwaitingCarryOut: true})
		}
		if waitingOnWork(entry, w.unfinished) {
			return ownedGroup(WaitGroup{Kind: kind, Awaiting: HeldAwaitingWork,
				WaitsOn: "wait on admitted work the development manager decided to wait for",
				Next:    "once the work each waits on is closed, the harness puts the stoppage back on her docket for a decision"},
				ownership.KindHeldWork, ownership.Record{AwaitingWork: true})
		}
		if entry.AwaitingUntil != nil {
			return ownedGroup(WaitGroup{Kind: kind, Awaiting: HeldAwaitingTime,
				WaitsOn: "wait until a time the development manager set",
				Next:    "once the time set for each has come, the stoppage is back on the development manager's docket for a decision"},
				ownership.KindHeldWork, ownership.Record{AwaitingTime: true})
		}
		return ownedGroup(WaitGroup{Kind: kind, Awaiting: HeldAwaitingDecision,
			WaitsOn: "wait on the development manager's decision about a stopped run",
			Next:    "she decides what becomes of each stopped run: a repair, a re-run, a wait, a re-scope, or an escalation"},
			ownership.KindHeldWork, ownership.Record{})
	case backlog.HeldByDirective:
		return ownedGroup(WaitGroup{Kind: kind,
			WaitsOn: "wait on an unresolved directive",
			Next:    "the Lead Product Manager ends it or carries it into a document or a work item, `yoyo directive resolve` settles it, and the work it pauses is pulled"},
			ownership.KindDirective, ownership.Record{})
	case backlog.HeldForAGate:
		return ownedGroup(WaitGroup{Kind: kind,
			WaitsOn: "wait on a step only a person can take",
			Next:    "the operator records each act with `yoyo gate record <name> --for <item>`, and closing an item never passes one; a declaration nothing could read waits on its author correcting it"},
			ownership.KindHumanGate, ownership.Record{})
	case backlog.HeldByStall:
		return ownedGroup(WaitGroup{Kind: kind,
			WaitsOn: stallGroupSays(w.stall) + w.stall.Says,
			Next:    stallNext(w.stall)},
			ownership.KindStall, stallRecord(w.stall, w.held))
	case backlog.HeldWaitingOn:
		return ownedGroup(WaitGroup{Kind: kind,
			WaitsOn: "wait on other items",
			Next:    "the harness pulls each once the work it waits on lands"},
			ownership.KindHeldWork, ownership.Record{WaitsOnWork: true})
	case backlog.HeldInherited:
		// Grouped by the ancestor that waits, so the line names it and what it
		// waits on rather than saying only that something above the items does.
		waits := "an item above them that waits on other work"
		if len(entry.InheritedBlocks) > 0 {
			block := entry.InheritedBlocks[0]
			waits = fmt.Sprintf("%s, which waits on %s and holds back the items under it",
				block.Name(block.Waiting(), ""), inheritedWaits(block))
		}
		return ownedGroup(WaitGroup{Kind: kind,
			WaitsOn: "are blocked through " + waits,
			Next:    "the tracker offers each once that work lands; each item's own line names the parents between it and the waiting item"},
			ownership.KindHeldWork, ownership.Record{WaitsOnWork: true})
	case backlog.HeldByConversation:
		role := entry.Executor.Role()
		carrier := "a role's conversation"
		if role.Valid() {
			carrier = "the " + role.Title() + "'s conversation"
		}
		return ownedGroup(WaitGroup{Kind: kind,
			WaitsOn: "are done in " + carrier + ", not by a run",
			Next:    "the role does the work in its conversation, and the harness closes each item when the role's revision lands"},
			ownership.KindCarriedItem, ownership.Record{Role: role})
	case backlog.HeldParked:
		return ownedGroup(WaitGroup{Kind: kind,
			WaitsOn: "are parked by the " + domain.RoleProductManager.Title(),
			Next:    "she releases each once what it was parked for is settled"},
			ownership.KindHeldWork, ownership.Record{Parked: true})
	case backlog.HeldForDesign:
		return ownedGroup(WaitGroup{Kind: kind,
			WaitsOn: "wait on the " + domain.RoleArchitect.Title() + "'s design, labelled " + domain.NeedsDesignLabel,
			Next:    "she writes each design as a document naming the item, and the harness takes the label off when it lands"},
			ownership.KindHeldWork, ownership.Record{NeedsDesign: true})
	case backlog.HeldCovered:
		return ownedGroup(WaitGroup{Kind: kind,
			WaitsOn: "are covered by other work: their own unfinished children",
			Next:    "the harness runs the children; nothing pulls the covering item itself"},
			ownership.KindHeldWork, ownership.Record{WaitsOnWork: true})
	default:
		return ownedGroup(WaitGroup{Kind: kind,
			WaitsOn: "are not offered by the tracker, and nothing here can say why",
			Next:    "the refusal beside each item says what could not be read"},
			ownership.KindHeldWork, ownership.Record{Unread: true})
	}
}

// ownedGroup is the group with the ownership registry's answer on it.
func ownedGroup(group WaitGroup, kind ownership.Kind, record ownership.Record) WaitGroup {
	group.Ownership = ownership.Resolve(kind, record)
	group.Mover = group.Ownership.Owner
	return group
}

// inheritedWaits names what a waiting ancestor waits on.
func inheritedWaits(block beads.InheritedBlock) string {
	waits := make([]string, 0, len(block.WaitsOn))
	for _, dependency := range block.WaitsOn {
		waits = append(waits, block.Name(dependency.ID, ""))
	}
	return strings.Join(waits, ", ")
}

// heldWaitRank is the order the held pile's groups are listed in: the
// development manager's decisions first, then what the harness carries out,
// then what waits on other work, on a set time or on the named epics.
var heldWaitRank = map[HeldWait]int{
	HeldAwaitingDecision:   0,
	HeldAwaitingCarryOut:   1,
	HeldAwaitingWork:       2,
	HeldAwaitingTime:       3,
	HeldAwaitingNamedEpics: 4,
}

// list is the groups in the order a reader acts on them, empty rather than nil.
//
// The groups are gathered in a map, so the order is decided wholly by the
// sort: every pair of distinct groups is told apart by kind, wait, mover, and
// finally what they wait on, which is what distinguishes two groups of one
// kind such as two waiting ancestors. The same records therefore give the
// same order on every reading, which a watch comparing readings a minute apart
// depends on.
func (w *waitGroups) list() []WaitGroup {
	listed := make([]WaitGroup, 0, len(w.groups))
	for _, group := range w.groups {
		agreed := *group
		agreed.WaitsOn = agree(agreed.Count, agreed.WaitsOn)
		listed = append(listed, agreed)
	}
	sort.Slice(listed, func(i, j int) bool {
		a, b := listed[i], listed[j]
		if waitGroupRank[a.Kind] != waitGroupRank[b.Kind] {
			return waitGroupRank[a.Kind] < waitGroupRank[b.Kind]
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Awaiting != b.Awaiting {
			rankA, rankedA := heldWaitRank[a.Awaiting]
			rankB, rankedB := heldWaitRank[b.Awaiting]
			if rankedA && rankedB {
				return rankA < rankB
			}
			if rankedA != rankedB {
				return rankedA
			}
			return a.Awaiting < b.Awaiting
		}
		if a.Mover != b.Mover {
			return a.Mover < b.Mover
		}
		return a.WaitsOn < b.WaitsOn
	})
	return listed
}

// stallRecord is what the registry's stall rule reads of a pass-level stall:
// its reason and cause, and where it is the intake hold, the hold itself, as
// the attention line's entry for the hold reads it.
func stallRecord(stall Stall, held switches) ownership.Record {
	record := stall.ownershipRecord()
	if stall.Reason == ReasonIntakeHold {
		record = intakeHoldRecord(held.intake)
		record.Stall = stall.Reason
	}
	return record
}

// stallNext is what ends a pass-level stall: the command that settles it where
// one does, and otherwise what the reason's own attribution says settles it.
func stallNext(stall Stall) string {
	if stall.Clears != "" {
		return stall.Clears
	}
	whose := stall.Whose()
	if _, after, found := strings.Cut(whose, " — "); found {
		return after
	}
	return whose
}

// ForOperator is the one sentence that says whether anything on the
// not-startable line, or the dashboard section that shows it, is the
// operator's: the groups the ownership registry gives him, each for a reason on
// his closed list, and plainly none where there are none.
func ForOperator(groups []WaitGroup) string {
	var his []string
	items := 0
	for _, group := range groups {
		if group.Mover.IsOperator() {
			his = append(his, group.counted())
			items += group.Count
		}
	}
	if len(his) == 0 {
		return "nothing here is the operator's: only a change to the fundamental goals or an act only a person can perform is, and nothing here waits on one"
	}
	return fmt.Sprintf("%s here %s the operator's — %s; everything else is somebody else's to move",
		count(items, "item"), isAre(items), strings.Join(his, "; "))
}

func isAre(number int) string {
	if number == 1 {
		return "is"
	}
	return "are"
}
