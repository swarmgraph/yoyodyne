package rolecapability_test

// The converted authorization sites, held against the decisions they made before
// they were converted.
//
// Every site below used to compare a role name — `role == owner`,
// `role == domain.RoleArchitect`, a hand-written list of tracker actions per role
// — and now asks the role-capability registry what the role holds. The claim the
// conversion rests on is that not one answer changed, and a claim like that is
// only worth anything written down as the answers themselves.
//
// So the tables here are the pre-conversion decision tables, transcribed from the
// literals the conversion removed rather than generated from the registry. A
// capability moved between bundles by accident fails here: the new answer and the
// old one disagree, and the old one is in this file where a reviewer can read it
// against the diff. Deriving these expectations from the registry instead would
// make the test agree with whatever the registry says, which is the one thing it
// must not do.
//
// It is an external test package because it reads the converted sites, and those
// packages read this one.

import (
	"errors"
	"slices"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
)

// artifactOwners is who owned each kind of document before the conversion, read
// off the switch `artifact.Owner` used to be.
var artifactOwners = map[artifact.Kind]domain.AgentRole{
	artifact.KindBrief:         domain.RoleProductManager,
	artifact.KindGoals:         domain.RoleProductManager,
	artifact.KindNonGoals:      domain.RoleProductManager,
	artifact.KindRules:         domain.RoleProductManager,
	artifact.KindDesign:        domain.RoleArchitect,
	artifact.KindSpecification: domain.RoleArchitect,
	artifact.KindDecision:      domain.RoleArchitect,
	// A part description arrived after the conversion, and is the architect's
	// as the design for design document upkeep says.
	artifact.KindPart: domain.RoleArchitect,
	// A guide arrived later still, and is the architect's as the documents
	// pass design says.
	artifact.KindGuide: domain.RoleArchitect,
	// The overview arrived after that, and is the architect's as the documents
	// pass design says.
	artifact.KindOverview: domain.RoleArchitect,
	// An invariant written as a document answers to the owner invariant.Authorize
	// always named.
	artifact.KindInvariant: domain.RoleArchitect,
}

func TestArtifactOwnershipDecidesWhatItDecidedBeforeTheConversion(t *testing.T) {
	t.Parallel()

	if len(artifact.Kinds()) != len(artifactOwners) {
		t.Fatalf("artifact.Kinds() has %d kinds and this table names %d; a kind that arrived has no recorded owner to be held to",
			len(artifact.Kinds()), len(artifactOwners))
	}
	for _, kind := range artifact.Kinds() {
		want, recorded := artifactOwners[kind]
		if !recorded {
			t.Errorf("%s has no recorded pre-conversion owner", kind)
			continue
		}
		owner, known := artifact.Owner(kind)
		if !known || owner != want {
			t.Errorf("Owner(%s) = %q, %t; want %q, true", kind, owner, known, want)
		}
		for _, role := range domain.Roles() {
			err := artifact.Authorize(role, kind)
			if authorized := err == nil; authorized != (role == want) {
				t.Errorf("Authorize(%s, %s) error = %v; the %s %s own a %s artifact",
					role, kind, err, role.Title(), permission(role == want), kind)
			}
			if err != nil && !errors.Is(err, artifact.ErrUnauthorized) {
				t.Errorf("Authorize(%s, %s) refused with %v, which is not ErrUnauthorized; a caller cannot tell it from a malformed document",
					role, kind, err)
			}
		}
	}
}

// A kind nobody declares has no owner and no authorization, which is the answer
// the switch gave and the one a lookup through the registry has to keep: a
// document nobody can place is not one anybody can be authorized over.
func TestAnUnknownArtifactKindStillHasNoOwner(t *testing.T) {
	t.Parallel()

	if owner, known := artifact.Owner(artifact.Kind("charter")); known {
		t.Errorf("Owner(charter) = %q, true; an unplaceable kind has no owner", owner)
	}
	for _, role := range domain.Roles() {
		err := artifact.Authorize(role, artifact.Kind("charter"))
		if err == nil {
			t.Errorf("Authorize(%s, charter) authorized a kind nothing declares", role)
			continue
		}
		if errors.Is(err, artifact.ErrUnauthorized) {
			t.Errorf("Authorize(%s, charter) refused as unauthorized; an unknown kind is a malformed document rather than a refused role", role)
		}
	}
}

func TestInvariantAuthorityDecidesWhatItDecidedBeforeTheConversion(t *testing.T) {
	t.Parallel()

	for _, role := range domain.Roles() {
		err := invariant.Authorize(role)
		if authorized := err == nil; authorized != (role == domain.RoleArchitect) {
			t.Errorf("Authorize(%s) error = %v; the %s %s create, amend, or retire an invariant",
				role, err, role.Title(), permission(role == domain.RoleArchitect))
		}
		if err != nil && !errors.Is(err, invariant.ErrUnauthorized) {
			t.Errorf("Authorize(%s) refused with %v, which is not ErrUnauthorized", role, err)
		}
	}
	if err := invariant.Authorize(""); err == nil {
		t.Error("Authorize(\"\") authorized a mutation no role was named for")
	}
}

// conversationAuthority is one role's row of the table `internal/chat` used to
// write out by hand.
type conversationAuthority struct {
	title          string
	owns           string
	trackerActions []string
	parentRequired bool
	proposals      bool
	concerns       bool
	research       bool
	evaluations    bool
	asks           bool
}

// conversationAuthorities is that table, transcribed. The action lists are in the
// order the rows wrote them, because a refusal names them in order and the wording
// of a refusal is what the operator reads.
var conversationAuthorities = map[domain.AgentRole]conversationAuthority{
	domain.RoleProductManager: {
		title: "Lead Product Manager",
		owns:  "the brief, the goals, and what is admitted to the backlog and in what order",
		trackerActions: []string{
			"read", "survey", "create", "attribute", "update",
			"reparent", "reprioritize", "park", "unpark",
			"link", "unlink", "close", "retire", "handle",
		},
		proposals:   true,
		concerns:    true,
		research:    true,
		evaluations: true,
		asks:        true,
	},
	domain.RoleArchitect: {
		title:          "architect",
		owns:           "the designs, the decision records, and the architectural invariants",
		trackerActions: []string{"read", "survey"},
		asks:           true,
	},
	domain.RoleDevelopmentManager: {
		title: "development manager",
		owns:  "decomposition, dependency structure, and triage of work that has stopped moving",
		trackerActions: []string{
			"read", "survey", "create", "update",
			"reparent", "link", "unlink", "triage",
		},
		parentRequired: true,
		asks:           true,
	},
	domain.RoleDeveloper: {
		title:          "developer",
		owns:           "no document and no queue; it implements one bounded work item inside a run",
		trackerActions: []string{"read", "survey"},
	},
	domain.RoleReviewer: {
		title:          "reviewer",
		owns:           "no document and no queue; it judges one change inside a run",
		trackerActions: []string{"read", "survey"},
	},
}

// grantedSinceTheConversion is the authority a ruling added after the table
// above was transcribed, per role. It is kept apart from the table rather than
// folded into it because the two say different things: the table is what the
// conversion had to preserve exactly, and this is what somebody decided to change
// afterwards and can be read as a list of such decisions.
//
// The product manager's `repair` corrects backlog state the records have made
// stale. It is the product-manager half of the operator's 2026-09-07
// broad-authority direction, recorded as a capability addition in the
// configurable-workflows design's authority-model section, and it is a widening
// of the role rather than drift in the conversion.
//
// The development manager's `brake` records what becomes of a hold the intake
// brake placed: release it, probe the line, or escalate it to the Lead Product
// Manager, with the operator told. It
// is the operator's 2026-09-19 decision that the brake summons her at once and
// waits on nobody unless she escalates it (yoyodyne-ifd.427), and it is the
// same authority as triage — deciding what becomes of work that stopped moving
// — one level up, held under the same capability.
//
// Both roles' `label` puts one of the tracker's own labels on an item or takes
// it off. It is the operator's 2026-09-19 admission practice under the
// reliability directive (yoyodyne-ifd.419) — a label on every item admitted
// under it — which the product manager could not follow without an action that
// sets one. A label is one of the item's own fields, so it is held under the
// same capability as updating the item, which is why the development manager
// has it too.
//
// The product manager's `inflight` hands the development manager her decision
// that an item whose run is in flight is superseded, narrowed, or to be retired.
// It is the operator's 2026-09-26 rule that a hand step routed to a person is a
// defect, applied to the relay the operator's assistant made by hand on
// 2026-09-27 (yoyodyne-ifd.428.40). It decides nothing about the run, which
// stays the development manager's, and is held under the same capability as
// retiring, which is admission run backwards.
//
// The product manager's `withdraw` takes back a proposal of her own that the
// operator has not decided. It is the same 2026-09-26 rule applied to proposal
// 959.1, which the duplicate guard's fallback put in front of the operator on
// 2026-09-28 for an admission her own authority covered, with nothing she held
// able to take it back (yoyodyne-ifd.433.18). It admits nothing and is held
// under the same capability as admitting.
//
// The product manager's `directive` resolves a recorded directive into the
// document or item that now carries it, or withdraws one that directs nothing.
// It is the same 2026-09-26 rule applied to the operator's direction of
// 2026-09-28 that four questions and a remark be withdrawn and nine standing
// directives resolved into the operating rules, which only a person's hands could
// do (yoyodyne-ifd.430.32). Deciding what still directs the queue is hers alone,
// so it is held under the capability only she holds.
//
// The product manager's and the architect's `amendment` decides a change another
// role proposed to a document the role owns, under its own authority. It is the
// same 2026-09-26 rule applied to amendments, which only the operator could
// decide: on 2026-10-13 his status listed about 29 batches of design changes,
// each with the architect's recommendation attached, as needing his hand
// (yoyodyne-i92, under the architect's ruling for yoyodyne-ifd.437.14). It is
// held under amendment.decide, and a change to the brief or the goals that does not say it is consistent with their intent stays his.
//
// The product manager's `place` and `unplace` put an item first among work of
// its own priority and take that back. They are the architect's design for
// yoyodyne-364h (docs/designs/placing-an-item-first.md): an order she promised
// within one priority was lost because nothing a role could do changed the
// oldest-admitted-first tie-break. Ordering is hers, so they are held under
// backlog.order, which only she holds, with no lane-scoped name.
//
// The product manager's `put-first` and `drop-first` name an item for one
// role's next recurring pass to take before anything else it carries, and take
// that back (yoyodyne-ifd.430.121): a step the development manager owed on a
// developer's item waited behind her whole order, and a placement orders only
// developer runs. Ordering is hers, so they are held under backlog.order too,
// with no lane-scoped name.
//
// The development manager's `queue` releases the entry at the head of the
// harness's merge queue, handing it back to its item or recording it as landed
// outside the queue where its approved commit is already on the target, so a
// stop at the head never waits on a person merging by hand
// (yoyodyne-ifd.429.166). Deciding what becomes of stopped work is triage, so it
// is held under work.triage.
//
// The product manager's `grant` raises an item's limit on attempts once the
// development manager's own five raises are used, up to five more and never past
// ten in all. It is the architect's ruling for yoyodyne-ifd.432.25.12
// (docs/designs/stopped-runs-design.md, section 6): whether an item is worth more spending
// is a judgment of its worth against the other work waiting, which is hers, and
// until this action existed the operator typed each such raise. It is held under
// backlog.admit, which only she holds, with no lane-scoped name.
//
// The product manager's `operator_raised` records that the operator raised an
// item on purpose, or ended that, from his own words in a message the record
// shows he sent, writing the raised-by-operator label and its note in one act.
// It is build piece 4 of the architect's design for reviewing unmet goals
// (docs/designs/unmet-goal-review.md, section 6; yoyodyne-ifd.433.65), which
// gives the record to the Lead Product Manager alone, so it is held under
// backlog.admit, which only she holds, with no lane-scoped name.
//
// The development manager's `team_conflict` decides that a run of one item
// resolves a conflict met while the target branch is brought up to date with the
// team's branch (docs/designs/integrating-to-a-local-branch.md, section 3), so it
// is deciding what becomes of work that stopped moving and is held under
// work.triage, as `queue` is.
//
// The development manager's `held_document` releases or declines a document held
// after three returned runs (docs/designs/document-landing-route.md, point 7).
// It decides stopped work, so it is held under work.triage.
//
// The architect's `agree` has the harness add one note to a work item saying she
// checked a revision of a design against it and found they agree
// (docs/designs/unpublished-designs-and-admitted-work.md, section 5). It is held
// under a capability of its own, work-item.agreement-note, so it grants her no
// other write on an item.
//
// The development manager's `keep_version` records which of two machines'
// versions of a held item stands, the design's rule that such an item is hers
// to decide (docs/designs/working-alongside-other-contributors.md, section 5).
// The architect's and the development manager's `handle` records what became of
// a report addressed to that role by name, and of no other, under
// report.handle-addressed (yoyodyne-ifd.430.72): reports a role had already acted
// on came back on every pass until the Lead Product Manager recorded a handling
// for it, so the role records its own.
//
// The product manager's `send-back` gives work of a named epic that moved up to
// her back to the role that carried it, with her reason and its count of passes
// started again (yoyodyne-nxlt): two of the architect's document-a-turn pieces
// moved up to her, and neither parking nor releasing the item gave them back.
// Who takes work next is ordering, so it is held under backlog.order, which only
// she holds, with no lane-scoped name.
//
// The product manager's and the development manager's `epic-piece` decides
// whether a piece made in a named epic is in it or out of it
// (docs/decisions/roles-decide-what-joins-an-epic.md, points 1 and 4). It is held
// under work.decompose, which only the two hold.
//
// The product manager's `intake.test` and `intake.answer` test and answer a
// question about an intake message, section 7 of the scheduled message intake
// design (yoyodyne-ifd.435.55): whether a message falls under the intake rules
// she owns is a judgment about what work may enter, held under backlog.admit.
//
// The architect's and the development manager's `finished` records that the
// role finished an item carried in its own conversation, so the Lead Product
// Manager, who alone closes work, is handed it to close
// (docs/designs/finished-conversation-work.md, yoyodyne-ifd.430.57). It closes
// nothing, so it is held under work-item.finished-note and grants no other
// tracker write.
//
// The product manager's and the development manager's `serves` records which
// agreed passages an admitted item serves, as "passages" on a creation does
// (docs/designs/delivery-made-real.md, rulings 2 and 3). It is part of saying
// what work is for, so it is held under work.decompose, which only the two hold.
//
// Every conversational role's `observed` records what it found for a document's
// evidence entry that names it as the reader (docs/designs/verification-made-real.md,
// ruling 3). It is held under outside.observe and writes nothing in the tracker.
var grantedSinceTheConversion = map[domain.AgentRole][]string{
	domain.RoleProductManager:     {"repair", "label", "inflight", "withdraw", "directive", "amendment", "place", "unplace", "put-first", "drop-first", "grant", "operator_raised", "send-back", "epic-piece", "intake.test", "intake.answer", "serves", "observed"},
	domain.RoleArchitect:          {"handle", "amendment", "agree", "finished", "observed"},
	domain.RoleDevelopmentManager: {"brake", "held_document", "keep_version", "label", "queue", "team_conflict", "epic-piece", "handle", "finished", "serves", "observed"},
}

func TestConversationAuthorityDecidesWhatItDecidedBeforeTheConversion(t *testing.T) {
	t.Parallel()

	for _, role := range domain.Roles() {
		// The program manager arrived after the conversion, with its authority
		// derived from its bundle from the start, so there is no pre-conversion
		// answer to hold it to. What its row refuses is held in
		// internal/chat/programmanager_test.go instead.
		if role == domain.RoleProgramManager {
			continue
		}
		want, recorded := conversationAuthorities[role]
		if !recorded {
			t.Errorf("the %s has no recorded pre-conversion conversation authority", role.Title())
			continue
		}
		authority, known := chat.AuthorityFor(role)
		if !known {
			t.Errorf("AuthorityFor(%s) reports no authority; every role the harness has holds a conversation", role)
			continue
		}
		if authority.Title != want.title {
			t.Errorf("the %s is titled %q, want %q", role, authority.Title, want.title)
		}
		if authority.Owns != want.owns {
			t.Errorf("the %s owns %q, want %q", role, authority.Owns, want.owns)
		}
		granted := grantedSinceTheConversion[role]
		// What a later ruling granted is taken back out before the comparison, so
		// the parity guarantee still holds over everything else: an action that
		// appears here without a ruling behind it fails exactly as it always did.
		decided := slices.DeleteFunc(slices.Clone(authority.TrackerActions), func(action string) bool {
			return slices.Contains(granted, action)
		})
		if !slices.Equal(decided, want.trackerActions) {
			t.Errorf("the %s may ask for %v, want %v beyond what a ruling granted (%v)",
				role, authority.TrackerActions, want.trackerActions, granted)
		}
		// The same list asked one action at a time, because MayAct is what every
		// call site actually calls and a list nothing reads is not a decision.
		for _, action := range trackerActionsInTheContract(t) {
			wantedAction := slices.Contains(want.trackerActions, action) || slices.Contains(granted, action)
			if may, wanted := authority.MayAct(action), wantedAction; may != wanted {
				t.Errorf("MayAct(%s) for the %s = %t, want %t", action, role, may, wanted)
			}
		}
		for _, flag := range []struct {
			name string
			got  bool
			want bool
		}{
			{"ParentRequired", authority.ParentRequired, want.parentRequired},
			{"Proposals", authority.Proposals, want.proposals},
			{"Concerns", authority.Concerns, want.concerns},
			{"Research", authority.Research, want.research},
			{"Evaluations", authority.Evaluations, want.evaluations},
			{"Asks", authority.Asks, want.asks},
		} {
			if flag.got != flag.want {
				t.Errorf("the %s's %s = %t, want %t", role, flag.name, flag.got, flag.want)
			}
		}
		if authority.Contract == "" {
			t.Errorf("the %s carries no contract; a role with nothing to send has no conversation", role)
		}
	}
	for role := range conversationAuthorities {
		if !slices.Contains(domain.Roles(), role) {
			t.Errorf("this table records the %s and the harness has no such role", role)
		}
	}
}

// The named repository read is the one conversation authority granted after the
// conversion, by the architect's ruling of 2026-09-18, and it is granted to the
// three management roles alone: the developer's and the reviewer's
// conversations are exactly as they were.
func TestRepositoryReadsAreTheManagementRoles(t *testing.T) {
	t.Parallel()

	for role, want := range map[domain.AgentRole]bool{
		domain.RoleProductManager:     true,
		domain.RoleArchitect:          true,
		domain.RoleDevelopmentManager: true,
		domain.RoleDeveloper:          false,
		domain.RoleReviewer:           false,
		domain.RoleProgramManager:     true,
	} {
		authority, known := chat.AuthorityFor(role)
		if !known {
			t.Fatalf("AuthorityFor(%s) reports no authority", role)
		}
		if authority.RepositoryReads != want {
			t.Errorf("the %s's RepositoryReads = %t, want %t", role, authority.RepositoryReads, want)
		}
	}
}

// A role outside the harness's five holds nothing in a conversation, which is the
// answer the map lookup gave and the answer a bundle lookup has to keep: an
// authority invented at the point of use is how authority leaks.
func TestAnUnknownRoleStillHoldsNoConversationAuthority(t *testing.T) {
	t.Parallel()

	for _, unknown := range []domain.AgentRole{"", "release-manager"} {
		if authority, known := chat.AuthorityFor(unknown); known {
			t.Errorf("AuthorityFor(%q) = %+v, true; want no authority at all", unknown, authority)
		}
	}
}

// trackerActionsInTheContract is every action any role's recorded row named. The
// union is what "every capability-gated act" means for the tracker: an action no
// row named is one no role could ask for either way.
func trackerActionsInTheContract(t *testing.T) []string {
	t.Helper()

	var actions []string
	for _, recorded := range conversationAuthorities {
		for _, action := range recorded.trackerActions {
			if !slices.Contains(actions, action) {
				actions = append(actions, action)
			}
		}
	}
	slices.Sort(actions)
	return actions
}

func permission(allowed bool) string {
	if allowed {
		return "may"
	}
	return "may not"
}
