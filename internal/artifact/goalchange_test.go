package artifact

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

const twoGoals = `# The goals

These are the goals.

## Goals

- Keep the boundary where it is, and say so
  when anybody asks.
  *Supports: the boundary holds.*
- [spend-follows-the-work] Spend follows the work.
  *Supports: the operator can see.*

## Non-goals

- A hosted control plane.
`

func TestGoalStatementsReadsTheEntriesUnderTheGoalsHeading(t *testing.T) {
	got := GoalStatements(twoGoals)
	want := []string{"Keep the boundary where it is, and say so when anybody asks.", "[spend-follows-the-work] Spend follows the work."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("GoalStatements() = %q, want %q", got, want)
	}
}

func TestGoalChangeTellsARewordingFromAGoalAddedOrRemoved(t *testing.T) {
	for _, test := range []struct {
		name, after, want string
	}{
		{"unchanged", twoGoals, ""},
		{"a goal reworded in place", strings.Replace(twoGoals, "and say so", "and say plainly", 1), ""},
		{"an identified goal reworded", strings.Replace(twoGoals, "Spend follows the work.", "Spend follows the task.", 1), ""},
		{"goals reordered", "## Goals\n\n- [spend-follows-the-work] Spend follows the work.\n- Keep the boundary where it is, and say so when anybody asks.\n", ""},
		{"a goal added", strings.Replace(twoGoals, "## Non-goals", "- Ship on Fridays.\n\n## Non-goals", 1), `it adds the goal "Ship on Fridays."`},
		{"a goal removed", strings.Replace(twoGoals, "- [spend-follows-the-work] Spend follows the work.\n  *Supports: the operator can see.*\n", "", 1), `it removes the goal "[spend-follows-the-work] Spend follows the work."`},
		{"an identified goal swapped for another", strings.Replace(twoGoals, "[spend-follows-the-work] Spend follows the work.", "[ship-on-fridays] Ship on Fridays.", 1), `it adds the goal "[ship-on-fridays] Ship on Fridays.", and removes the goal "[spend-follows-the-work] Spend follows the work."`},
		{"a non-goal added", strings.Replace(twoGoals, "- A hosted control plane.", "- A hosted control plane.\n- Remote execution.", 1), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := GoalChange(twoGoals, test.after); got != test.want {
				t.Fatalf("GoalChange() = %q, want %q", got, test.want)
			}
		})
	}
}

// A goals document or a brief the Lead Product Manager creates is the
// operator's to approve however she marks it: every goal it states is new. It
// waits for him under either approval setting, and says why.
func TestACreatedGoalsDocumentMarkedConsistentWaitsForTheOperator(t *testing.T) {
	for _, kind := range []Kind{KindGoals, KindBrief} {
		for _, mode := range []domain.ApprovalMode{domain.ApprovalHuman, domain.ApprovalAutomatic} {
			t.Run(string(kind)+"/"+string(mode), func(t *testing.T) {
				store := generatedStore(t.TempDir())
				created := Write{Action: WriteCreate, ID: "new-goals", Kind: kind, Title: "New goals", Directory: productHome, Body: twoGoals, Reason: "yoyodyne-ifd.500 - goals the operator asked for", Intent: IntentConsistent}
				policy := Policy{Brief: mode, Goals: mode, SpecificationsHome: productHome}
				if _, approved, err := store.PrepareConfirmation(domain.RoleProductManager, created, policy, "confirmed under policy", moment()); err != nil || approved {
					t.Fatalf("a created %s document marked consistent was approved without the operator: %v, %v", kind, approved, err)
				}
				why, err := store.ConsistentMarkOverruled(domain.RoleProductManager, created, moment())
				if err != nil || !strings.Contains(why, "it creates") || !strings.Contains(why, "operator's to approve whatever it is marked") {
					t.Fatalf("ConsistentMarkOverruled() = %q, %v", why, err)
				}
				// The same document already transcribed by hand is confirmed as an
				// amendment of the copy on disk, and is still his.
				if _, err := store.Create(domain.RoleProductManager, created.Draft(), moment()); err != nil {
					t.Fatal(err)
				}
				if _, approved, err := store.PrepareConfirmation(domain.RoleProductManager, created, policy, "confirmed under policy", moment().Add(time.Hour)); err != nil || approved {
					t.Fatalf("a transcribed %s creation marked consistent was approved without the operator: %v, %v", kind, approved, err)
				}
			})
		}
	}
	// A rules document created consistent is still hers: it states no goals.
	store := generatedStore(t.TempDir())
	rules := Write{Action: WriteCreate, ID: "operating-rules", Kind: KindRules, Title: "Operating rules", Directory: productHome, Body: "# Rules\n\n- Notes are append-only.", Reason: "yoyodyne-ifd.433.17 - rules already given", Intent: IntentConsistent}
	if _, approved, err := store.PrepareConfirmation(domain.RoleProductManager, rules, Policy{Goals: domain.ApprovalHuman}, "", moment()); err != nil || !approved {
		t.Fatalf("a rules document created consistent: %v, %v", approved, err)
	}
	if why, err := store.ConsistentMarkOverruled(domain.RoleProductManager, rules, moment()); err != nil || why != "" {
		t.Fatalf("ConsistentMarkOverruled() = %q, %v", why, err)
	}
}

// A revision of the goals or the brief marked consistent that adds or removes a
// goal waits for the operator and names the goal; one that only rewords a goal
// is still approved as the Lead Product Manager's without him.
func TestAConsistentRevisionThatAddsOrRemovesAGoalWaitsForTheOperator(t *testing.T) {
	for _, kind := range []Kind{KindGoals, KindBrief} {
		t.Run(string(kind), func(t *testing.T) {
			store := generatedStore(t.TempDir())
			if _, err := store.Create(domain.RoleProductManager, Draft{ID: "the-goals", Kind: kind, Title: "Goals", Directory: productHome, Body: twoGoals, Reason: "created by owner"}, moment()); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Approve("the-goals", "approved by the operator in conversation", moment().Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
			policy := Policy{Brief: domain.ApprovalHuman, Goals: domain.ApprovalHuman, SpecificationsHome: productHome}
			revise := func(body, section string) Write {
				return Write{Action: WriteRevise, ID: "the-goals", Body: body, Section: section, Reason: "yoyodyne-ifd.500 - consistent wording", Intent: IntentConsistent}
			}
			// The first goal is shortened past what the harness can match for
			// certain, so the write says which goal it continues; a brief has no
			// agreed passages to say it of.
			inSection := revise("- Keep the boundary where it is.\n- Ship on Fridays.\n- [spend-follows-the-work] Spend follows the work.", "Goals")
			if kind == KindGoals {
				inSection.Passages = []PassageClaim{{At: "goals/1", Continues: "p0.1"}, {At: "goals/2", New: true}}
			}
			for name, test := range map[string]struct {
				write Write
				names string
			}{
				"a goal added":                {revise(strings.Replace(twoGoals, "## Non-goals", "- Ship on Fridays.\n\n## Non-goals", 1), ""), `adds the goal "Ship on Fridays."`},
				"a goal removed":              {revise(strings.Replace(twoGoals, "- [spend-follows-the-work] Spend follows the work.\n  *Supports: the operator can see.*\n", "", 1), ""), `removes the goal "[spend-follows-the-work] Spend follows the work."`},
				"a goal added in its section": {inSection, `adds the goal "Ship on Fridays."`},
			} {
				if _, approved, err := store.PrepareConfirmation(domain.RoleProductManager, asWordingOnly(t, store, test.write), policy, "confirmed under policy", moment().Add(time.Hour)); err != nil || approved {
					t.Fatalf("%s: approved without the operator: %v, %v", name, approved, err)
				}
				why, err := store.ConsistentMarkOverruled(domain.RoleProductManager, asWordingOnly(t, store, test.write), moment().Add(time.Hour))
				if err != nil || !strings.Contains(why, test.names) || !strings.Contains(why, "operator's to approve whatever it is marked") {
					t.Fatalf("%s: ConsistentMarkOverruled() = %q, %v", name, why, err)
				}
			}
			reworded := revise(strings.Replace(twoGoals, "and say so", "and say plainly", 1), "")
			candidate, approved, err := store.PrepareConfirmation(domain.RoleProductManager, asWordingOnly(t, store, reworded), policy, "confirmed under policy", moment().Add(time.Hour))
			if err != nil || !approved || !candidate.ProductManagerApproved() {
				t.Fatalf("a consistent rewording of a goal: %v, %v, %+v", approved, err, candidate.Artifact.Approvals)
			}
			if why, err := store.ConsistentMarkOverruled(domain.RoleProductManager, asWordingOnly(t, store, reworded), moment().Add(time.Hour)); err != nil || why != "" {
				t.Fatalf("a rewording: ConsistentMarkOverruled() = %q, %v", why, err)
			}
			// It lands approved as it stands, the operator's approval standing
			// through the rewording.
			if err := os.WriteFile(filepath.Join(store.RepositoryRoot, candidate.Artifact.Path), []byte(candidate.Content), 0o644); err != nil {
				t.Fatal(err)
			}
			set, err := store.Load()
			if err != nil || len(set.Problems) != 0 {
				t.Fatalf("Load() error = %v, problems = %v", err, set.Problems)
			}
			if landed, _ := set.Find("the-goals"); landed.ApprovalState() != ApprovalApproved {
				t.Fatalf("landed state = %q", landed.ApprovalState())
			}
		})
	}
}

// A revision of the goals or the brief marked consistent is approved as the Lead
// Product Manager's only where the document as it stood before it was approved:
// a rewording of an approved document, and a second rewording after one she
// approved, are hers; a rewording of a document the operator never approved, or
// has not approved since it last changed, waits for him and says why, because
// her approval would make goals he never saw read as approved.
func TestAConsistentRevisionIsHersOnlyWhereTheGoalsStoodApproved(t *testing.T) {
	for _, kind := range []Kind{KindGoals, KindBrief} {
		for _, mode := range []domain.ApprovalMode{domain.ApprovalHuman, domain.ApprovalAutomatic} {
			t.Run(string(kind)+"/"+string(mode), func(t *testing.T) {
				policy := Policy{Brief: mode, Goals: mode, SpecificationsHome: productHome}
				reworded := Write{Action: WriteRevise, ID: "the-goals", Body: strings.Replace(twoGoals, "and say so", "and say plainly", 1), Reason: "yoyodyne-ifd.500 - consistent wording", Intent: IntentConsistent}
				land := func(store Store, candidate ConfirmedDocument) Artifact {
					t.Helper()
					if err := os.WriteFile(filepath.Join(store.RepositoryRoot, candidate.Artifact.Path), []byte(candidate.Content), 0o644); err != nil {
						t.Fatal(err)
					}
					set, err := store.Load()
					if err != nil || len(set.Problems) != 0 {
						t.Fatalf("Load() error = %v, problems = %v", err, set.Problems)
					}
					landed, _ := set.Find("the-goals")
					return landed
				}

				// Approved by the operator: her rewording is approved without him,
				// and so is a second one after it.
				store := generatedStore(t.TempDir())
				if _, err := store.Create(domain.RoleProductManager, Draft{ID: "the-goals", Kind: kind, Title: "Goals", Directory: productHome, Body: twoGoals, Reason: "created by owner"}, moment()); err != nil {
					t.Fatal(err)
				}
				if _, err := store.Approve("the-goals", "approved by the operator in conversation", moment().Add(time.Minute)); err != nil {
					t.Fatal(err)
				}
				candidate, approved, err := store.PrepareConfirmation(domain.RoleProductManager, asWordingOnly(t, store, reworded), policy, "confirmed under policy", moment().Add(time.Hour))
				if err != nil || !approved || !candidate.ProductManagerApproved() {
					t.Fatalf("a rewording of approved goals: %v, %v", approved, err)
				}
				if landed := land(store, candidate); landed.ApprovalState() != ApprovalApproved {
					t.Fatalf("landed state = %q", landed.ApprovalState())
				}
				again := reworded
				again.Body = strings.Replace(reworded.Body, "say plainly", "say it plainly", 1)
				if _, approved, err := store.PrepareConfirmation(domain.RoleProductManager, asWordingOnly(t, store, again), policy, "confirmed under policy", moment().Add(2*time.Hour)); err != nil || !approved {
					t.Fatalf("a second rewording after one she approved: %v, %v", approved, err)
				}

				// Never approved: it waits for him, and says why.
				store = generatedStore(t.TempDir())
				if _, err := store.Create(domain.RoleProductManager, Draft{ID: "the-goals", Kind: kind, Title: "Goals", Directory: productHome, Body: twoGoals, Reason: "created by owner"}, moment()); err != nil {
					t.Fatal(err)
				}
				if _, approved, err := store.PrepareConfirmation(domain.RoleProductManager, asWordingOnly(t, store, reworded), policy, "confirmed under policy", moment().Add(time.Hour)); err != nil || approved {
					t.Fatalf("a rewording of goals never approved was approved without the operator: %v, %v", approved, err)
				}
				why, err := store.ConsistentMarkOverruled(domain.RoleProductManager, asWordingOnly(t, store, reworded), moment().Add(time.Hour))
				if err != nil || !strings.Contains(why, "as it stood before it was not approved") || !strings.Contains(why, "operator's to approve whatever it is marked") {
					t.Fatalf("ConsistentMarkOverruled() = %q, %v", why, err)
				}
				// Recorded by hand all the same, it leaves the document unapproved.
				if _, err := store.Amend(domain.RoleProductManager, "the-goals", asWordingOnly(t, store, reworded).Amendment(), moment().Add(time.Hour)); err != nil {
					t.Fatal(err)
				}
				set, err := store.Load()
				if err != nil {
					t.Fatal(err)
				}
				recorded, _ := set.Find("the-goals")
				if recorded.ApprovalState() != ApprovalUnapproved {
					t.Fatalf("state = %q", recorded.ApprovalState())
				}
				// The rewording counts once its header is short too: nothing
				// approved stood before it, so no approval stands now.
				if recorded.RevisionsSinceApproval() != 0 || len(recorded.RewordingsSinceApproval()) != 0 {
					t.Fatalf("since = %d, rewordings = %d", recorded.RevisionsSinceApproval(), len(recorded.RewordingsSinceApproval()))
				}

				// Approved, then amended without him: her rewording on top of that
				// waits for him too, and counts against his approval.
				store = generatedStore(t.TempDir())
				if _, err := store.Create(domain.RoleProductManager, Draft{ID: "the-goals", Kind: kind, Title: "Goals", Directory: productHome, Body: twoGoals, Reason: "created by owner"}, moment()); err != nil {
					t.Fatal(err)
				}
				if _, err := store.Approve("the-goals", "approved by the operator in conversation", moment().Add(time.Minute)); err != nil {
					t.Fatal(err)
				}
				unseen := strings.Replace(twoGoals, "Keep the boundary", "Hold the boundary", 1)
				if _, err := store.Amend(domain.RoleProductManager, "the-goals", asWordingOnly(t, store, Write{ID: "the-goals", Body: unseen, Reason: "yoyodyne-ifd.501 - a change he has not seen", Intent: IntentFundamental}).Amendment(), moment().Add(2*time.Minute)); err != nil {
					t.Fatal(err)
				}
				reworded.Body = strings.Replace(reworded.Body, "Keep the boundary", "Hold the boundary", 1)
				if _, approved, err := store.PrepareConfirmation(domain.RoleProductManager, asWordingOnly(t, store, reworded), policy, "confirmed under policy", moment().Add(time.Hour)); err != nil || approved {
					t.Fatalf("a rewording of goals amended since approval was approved without the operator: %v, %v", approved, err)
				}
				if _, err := store.Amend(domain.RoleProductManager, "the-goals", asWordingOnly(t, store, reworded).Amendment(), moment().Add(time.Hour)); err != nil {
					t.Fatal(err)
				}
				set, err = store.Load()
				if err != nil {
					t.Fatal(err)
				}
				recorded, _ = set.Find("the-goals")
				if recorded.ApprovalState() != ApprovalAmended || recorded.RevisionsSinceApproval() != 2 || len(recorded.RewordingsSinceApproval()) != 0 {
					t.Fatalf("state = %q, since = %d, rewordings = %d", recorded.ApprovalState(), recorded.RevisionsSinceApproval(), len(recorded.RewordingsSinceApproval()))
				}
			})
		}
	}
}

// A revision directed by a work item whose identifier holds no digit — the
// milestone goals' blank-line fix under yoyodyne-utbi — is judged exactly as
// one directed by any other item. Moving the Supports lines up under their goals
// is hers, written whole or by section; a goal added or removed, a new goals
// document, and a revision of goals not approved as they stood still wait for
// the operator, and say why.
func TestADigitFreeDirectingItemIsJudgedAsAnyOther(t *testing.T) {
	const reason = "yoyodyne-utbi: removes the blank line above each Supports line"
	spaced := strings.ReplaceAll(twoGoals, "\n  *Supports", "\n\n  *Supports")
	policy := Policy{Brief: domain.ApprovalHuman, Goals: domain.ApprovalHuman, SpecificationsHome: productHome}
	approvedStore := func(t *testing.T, approve bool) Store {
		t.Helper()
		store := generatedStore(t.TempDir())
		if _, err := store.Create(domain.RoleProductManager, Draft{ID: "the-goals", Kind: KindGoals, Title: "Goals", Directory: productHome, Body: spaced, Reason: "created by owner"}, moment()); err != nil {
			t.Fatal(err)
		}
		if approve {
			if _, err := store.Approve("the-goals", "approved by the operator in conversation", moment().Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
		}
		return store
	}
	revise := func(body, section string) Write {
		return Write{Action: WriteRevise, ID: "the-goals", Body: body, Section: section, Reason: reason, Intent: IntentConsistent}
	}

	for name, write := range map[string]Write{
		"whole":      revise(twoGoals, ""),
		"by section": revise("- Keep the boundary where it is, and say so\n  when anybody asks.\n  *Supports: the boundary holds.*\n- [spend-follows-the-work] Spend follows the work.\n  *Supports: the operator can see.*", "Goals"),
	} {
		t.Run(name, func(t *testing.T) {
			store := approvedStore(t, true)
			candidate, approved, err := store.PrepareConfirmation(domain.RoleProductManager, asWordingOnly(t, store, write), policy, "confirmed under policy", moment().Add(time.Hour))
			if err != nil || !approved || !candidate.ProductManagerApproved() {
				t.Fatalf("PrepareConfirmation() = %v, %v, approvals %+v", approved, err, candidate.Artifact.Approvals)
			}
			if approval, _ := candidate.Artifact.LatestApproval(); !strings.HasPrefix(approval.Reason, "yoyodyne-utbi - approved by the Lead Product Manager") {
				t.Fatalf("approval reason = %q", approval.Reason)
			}
			if err := os.WriteFile(filepath.Join(store.RepositoryRoot, candidate.Artifact.Path), []byte(candidate.Content), 0o644); err != nil {
				t.Fatal(err)
			}
			set, err := store.Load()
			if err != nil || len(set.Problems) != 0 {
				t.Fatalf("Load() error = %v, problems = %v", err, set.Problems)
			}
			if landed, _ := set.Find("the-goals"); landed.ApprovalState() != ApprovalApproved {
				t.Fatalf("landed state = %q", landed.ApprovalState())
			}
		})
	}

	for name, test := range map[string]struct {
		approve bool
		write   Write
		says    string
	}{
		"a goal added":                     {true, revise(strings.Replace(twoGoals, "## Non-goals", "- Ship on Fridays.\n\n## Non-goals", 1), ""), `adds the goal "Ship on Fridays."`},
		"a goal removed":                   {true, revise(strings.Replace(twoGoals, "- [spend-follows-the-work] Spend follows the work.\n  *Supports: the operator can see.*\n", "", 1), ""), `removes the goal "[spend-follows-the-work] Spend follows the work."`},
		"goals not approved as they stood": {false, revise(twoGoals, ""), "as it stood before it was not approved"},
	} {
		t.Run(name, func(t *testing.T) {
			store := approvedStore(t, test.approve)
			if _, approved, err := store.PrepareConfirmation(domain.RoleProductManager, asWordingOnly(t, store, test.write), policy, "confirmed under policy", moment().Add(time.Hour)); err != nil || approved {
				t.Fatalf("approved without the operator: %v, %v", approved, err)
			}
			if why, err := store.ConsistentMarkOverruled(domain.RoleProductManager, asWordingOnly(t, store, test.write), moment().Add(time.Hour)); err != nil || !strings.Contains(why, test.says) {
				t.Fatalf("ConsistentMarkOverruled() = %q, %v", why, err)
			}
		})
	}

	t.Run("a new goals document", func(t *testing.T) {
		store := generatedStore(t.TempDir())
		created := Write{Action: WriteCreate, ID: "new-goals", Kind: KindGoals, Title: "New goals", Directory: productHome, Body: twoGoals, Reason: reason, Intent: IntentConsistent}
		if _, approved, err := store.PrepareConfirmation(domain.RoleProductManager, created, policy, "confirmed under policy", moment()); err != nil || approved {
			t.Fatalf("approved without the operator: %v, %v", approved, err)
		}
		if why, err := store.ConsistentMarkOverruled(domain.RoleProductManager, created, moment()); err != nil || !strings.Contains(why, "it creates a goals document") {
			t.Fatalf("ConsistentMarkOverruled() = %q, %v", why, err)
		}
	})
}

// A consistent rewording held back only because its record is short — its
// reason names no work item — is the Lead Product Manager's to put right, not
// the operator's to decide, so it is not offered as a reason the operator must
// be asked.
func TestARecordShortOfADirectingItemIsNotTheOperatorsToDecide(t *testing.T) {
	store := generatedStore(t.TempDir())
	if _, err := store.Create(domain.RoleProductManager, Draft{ID: "the-goals", Kind: KindGoals, Title: "Goals", Directory: productHome, Body: twoGoals, Reason: "created by owner"}, moment()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Approve("the-goals", "approved by the operator in conversation", moment().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	reworded := Write{Action: WriteRevise, ID: "the-goals", Body: strings.Replace(twoGoals, "and say so", "and say plainly", 1), Reason: "reworded for clarity", Intent: IntentConsistent}
	if _, approved, err := store.PrepareConfirmation(domain.RoleProductManager, asWordingOnly(t, store, reworded), Policy{Goals: domain.ApprovalHuman, SpecificationsHome: productHome}, "confirmed under policy", moment().Add(time.Hour)); err != nil || approved {
		t.Fatalf("a rewording naming no work item was approved as hers: %v, %v", approved, err)
	}
	if why, err := store.ConsistentMarkOverruled(domain.RoleProductManager, asWordingOnly(t, store, reworded), moment().Add(time.Hour)); err != nil || why != "" {
		t.Fatalf("ConsistentMarkOverruled() = %q, %v, want nothing for a gap in her own record", why, err)
	}
	// The same rewording that also adds a goal is the operator's however its
	// record reads.
	widened := reworded
	widened.Body = strings.Replace(reworded.Body, "## Non-goals", "- Ship on Fridays.\n\n## Non-goals", 1)
	if why, err := store.ConsistentMarkOverruled(domain.RoleProductManager, asWordingOnly(t, store, widened), moment().Add(time.Hour)); err != nil || !strings.Contains(why, `adds the goal "Ship on Fridays."`) {
		t.Fatalf("ConsistentMarkOverruled() = %q, %v", why, err)
	}
	// So the short record is handed back to her, saying what it lacks, and the
	// widened one is not: it waits for the operator whatever its reason says.
	if why, err := store.UnnamedConsistentMark(domain.RoleProductManager, asWordingOnly(t, store, reworded), moment().Add(time.Hour)); err != nil || !strings.Contains(why, "must open with the identifier of the work item that directed it") {
		t.Fatalf("UnnamedConsistentMark() = %q, %v", why, err)
	}
	if why, err := store.UnnamedConsistentMark(domain.RoleProductManager, asWordingOnly(t, store, widened), moment().Add(time.Hour)); err != nil || why != "" {
		t.Fatalf("UnnamedConsistentMark() of a revision adding a goal = %q, %v, want nothing", why, err)
	}
}

// Only a revision marked consistent and short only of its directing item is
// handed back for that. One naming its item, one marked fundamental, and one not
// marked are not: the first is hers, and the other two wait for the operator.
func TestOnlyAConsistentMarkShortOfItsItemIsHandedBack(t *testing.T) {
	store := generatedStore(t.TempDir())
	if _, err := store.Create(domain.RoleProductManager, Draft{ID: "the-goals", Kind: KindGoals, Title: "Goals", Directory: productHome, Body: twoGoals, Reason: "created by owner"}, moment()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Approve("the-goals", "approved by the operator in conversation", moment().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(twoGoals, "and say so", "and say plainly", 1)
	for name, test := range map[string]struct {
		write    Write
		returned bool
	}{
		"consistent, no item":    {Write{Action: WriteRevise, ID: "the-goals", Body: body, Reason: "reworded for clarity", Intent: IntentConsistent}, true},
		"consistent, item named": {Write{Action: WriteRevise, ID: "the-goals", Body: body, Reason: "yoyodyne-ifd.500: reworded for clarity", Intent: IntentConsistent}, false},
		"fundamental, no item":   {Write{Action: WriteRevise, ID: "the-goals", Body: body, Reason: "reworded for clarity", Intent: IntentFundamental}, false},
		"unmarked, no item":      {Write{Action: WriteRevise, ID: "the-goals", Body: body, Reason: "reworded for clarity"}, false},
	} {
		why, err := store.UnnamedConsistentMark(domain.RoleProductManager, asWordingOnly(t, store, test.write), moment().Add(time.Hour))
		if err != nil || (why != "") != test.returned {
			t.Errorf("%s: UnnamedConsistentMark() = %q, %v, want handed back %v", name, why, err, test.returned)
		}
	}
}
