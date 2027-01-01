package handoffs_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

const (
	insideTheRun   = "the order of a run's steps decides it, and nothing waits with an owner"
	itWaits        = "the work waits in the queue, which has no owner of its own, until a run takes it"
	managerDecided = "the development manager's decision names it, and nothing waits with an owner"
	onItsOwn       = "the pass or the list is that role's own, and no waiting entry is kept"
)

// stated is every entry that says who takes the work rather than naming the
// registry's kind, and why the registry has no rule to ask.
var stated = map[handoffs.ID]string{
	handoffs.OperatorStates:        onItsOwn,
	handoffs.OperatorAsksForPass:   onItsOwn,
	handoffs.PassRequested:         onItsOwn,
	handoffs.DesignNamesPieces:     onItsOwn,
	handoffs.GoalsReviewed:         onItsOwn,
	handoffs.WorkToApprove:         "a proposal waits in its conversation, and the registry keeps no kind for one",
	handoffs.LaneWorkToApprove:     "a proposal waits in its conversation, and the registry keeps no kind for one",
	handoffs.MessageStartsWork:     itWaits,
	handoffs.ProposedWork:          itWaits,
	handoffs.WorkToBuild:           itWaits,
	handoffs.LaneWorkToBuild:       itWaits,
	handoffs.ChangeToJudge:         insideTheRun,
	handoffs.ChangeToFix:           insideTheRun,
	handoffs.DocumentToJudge:       insideTheRun,
	handoffs.LandingConflict:       insideTheRun,
	handoffs.UpdateConflict:        insideTheRun,
	handoffs.ChangesRequested:      insideTheRun,
	handoffs.ApprovedToLand:        insideTheRun,
	handoffs.ApprovedForPerson:     insideTheRun,
	handoffs.QueueAsksReview:       insideTheRun,
	handoffs.QueueSendsToDeveloper: insideTheRun,
	handoffs.TeamBranchToJudge:     insideTheRun,
	handoffs.DocumentHeld:          "a version held for her decision is listed beside her stopped runs and is none of the registry's kinds",
	handoffs.HeldDocumentDecided:   "the answer goes back to the conversation that wrote the document",
	handoffs.DocumentRetried:       managerDecided,
	handoffs.RepairDecided:         managerDecided,
	handoffs.RerunDecided:          managerDecided,
	handoffs.ClaimGivenBack:        managerDecided,
	handoffs.StartDecided:          managerDecided,
	handoffs.MergeAskedAgain:       managerDecided,
	handoffs.FeedbackRepairDecided: managerDecided,
	handoffs.TeamConflictDecided:   managerDecided,
	handoffs.IntentQuestioned:      "the registry's ladder names it, and the test of the ladder holds this entry to it",
	handoffs.DesignQuestioned:      "the registry's ladder names it, and the test of the ladder holds this entry to it",
	handoffs.BranchToMerge:         "a branch left for a person to merge is on no list of waiting entries",
}

// entryProblems is what is wrong with a list of entries taken by itself.
func entryProblems(entries []handoffs.Entry, stated map[handoffs.ID]string) []string {
	var problems []string
	seen := map[handoffs.ID]bool{}
	for _, entry := range entries {
		say := func(format string, arguments ...any) {
			problems = append(problems, fmt.Sprintf("handoff %q ", entry.ID)+fmt.Sprintf(format, arguments...))
		}
		if entry.ID == "" || seen[entry.ID] {
			say("needs an identifier of its own")
		}
		seen[entry.ID] = true
		if entry.Words == "" || len(strings.Fields(entry.Words)) > 16 {
			say("needs a few words to say what is handed over")
		}
		if len(entry.Paths) == 0 {
			say("is on no path")
		}
		for _, path := range entry.Paths {
			if !slices.Contains(handoffs.Paths(), path) {
				say("is on %q, which is not a path", path)
			}
		}
		if gives := entry.Gives; (gives.Act == "") == (gives.Party == "") || gives.Act == "" && gives != handoffs.By(gives.Party) {
			say("needs one giver, an act or a party")
		}
		if entry.When != nil && (len(entry.When.Settings) == 0 || entry.When.Holds == nil) {
			say("depends on settings it does not name")
		}
		switch takes := entry.Takes; {
		case (takes.Kind == "") == (takes.Party == ""):
			say("needs one taker, a kind of the registry's or a party")
		case takes.Kind == "" && stated[entry.ID] == "":
			say("states who takes the work: name the registry's kind, or say in this test why the registry has no rule")
		case takes.Kind != "" && !ownership.HasRule(takes.Kind):
			say("names kind %q, which the registry has no rule for", takes.Kind)
		case takes.Kind != "" && stated[entry.ID] != "":
			say("names the registry's kind, so the reason kept for its stating a party is out of date")
		}
		if entry.Takes.To(domain.RoleArchitect) == "" {
			say("reaches nobody")
		}
	}
	for id := range stated {
		if !seen[id] {
			problems = append(problems, fmt.Sprintf("handoff %q has a reason here and is not on the list", id))
		}
	}
	return problems
}

func TestEveryEntryIsWhole(t *testing.T) {
	t.Parallel()
	for _, problem := range entryProblems(handoffs.All(), stated) {
		t.Error(problem)
	}
}

func TestHandoffsBesideTheWayToALandedChangeAreNotOnDelivery(t *testing.T) {
	t.Parallel()
	for id, want := range map[handoffs.ID]handoffs.Path{
		handoffs.GoalsReviewed:         handoffs.Design,
		handoffs.StepForPerson:         handoffs.ReachesOperator,
		handoffs.LaneStepForPerson:     handoffs.ReachesOperator,
		handoffs.WorkCarriedByRole:     handoffs.BetweenRoles,
		handoffs.LaneWorkCarriedByRole: handoffs.BetweenRoles,
		handoffs.WorkFinished:          handoffs.BetweenRoles,
		handoffs.OperatorAsksForPass:   handoffs.BetweenRoles,
		handoffs.PassRequested:         handoffs.BetweenRoles,
		handoffs.PassReported:          handoffs.BetweenRoles,
	} {
		if got := handoffs.Find(id).Paths; !slices.Equal(got, []handoffs.Path{want}) {
			t.Errorf("handoff %q is on %q, want %q alone", id, got, want)
		}
	}
}

func TestAnEntryThatIsNotWholeFails(t *testing.T) {
	t.Parallel()
	sound := handoffs.Find(handoffs.RunStopped)
	for name, breakIt := range map[string]func(*handoffs.Entry){
		"a role where the registry has a rule": func(e *handoffs.Entry) {
			e.Takes = handoffs.Taker{Party: handoffs.Role(domain.RoleDevelopmentManager)}
		},
		"a role beside the registry's kind": func(e *handoffs.Entry) { e.Takes.Party = handoffs.Role(domain.RoleDeveloper) },
		"no path":                           func(e *handoffs.Entry) { e.Paths = nil },
		"a path there is not":               func(e *handoffs.Entry) { e.Paths = []handoffs.Path{"Elsewhere"} },
		"no words":                          func(e *handoffs.Entry) { e.Words = "" },
		"no giver":                          func(e *handoffs.Entry) { e.Gives = handoffs.Giver{} },
		"a kind without a rule":             func(e *handoffs.Entry) { e.Takes.Kind = "no-such-kind" },
	} {
		broken := sound
		breakIt(&broken)
		if len(entryProblems([]handoffs.Entry{sound}, nil)) != 0 || len(entryProblems([]handoffs.Entry{broken}, nil)) == 0 {
			t.Errorf("an entry with %s passes", name)
		}
	}
	if len(entryProblems([]handoffs.Entry{sound, sound}, nil)) == 0 {
		t.Error("two entries with one identifier pass")
	}
}

func TestACrossingThatDiffersFromItsEntryFails(t *testing.T) {
	t.Parallel()
	entry := handoffs.Find(handoffs.DocumentToRevise)
	reviewer, owner := handoffs.By(handoffs.Role(domain.RoleReviewer)), handoffs.Role(domain.RoleArchitect)
	if problems := crossing.Problems(entry, reviewer, owner, domain.RoleArchitect); len(problems) != 0 {
		t.Errorf("a crossing that matches fails: %q", problems)
	}
	if len(crossing.Problems(entry, handoffs.By(handoffs.Role(domain.RoleDeveloper)), owner, domain.RoleArchitect)) != 1 {
		t.Error("the wrong giver passes")
	}
	if len(crossing.Problems(entry, reviewer, handoffs.Role(domain.RoleDeveloper), domain.RoleArchitect)) != 1 {
		t.Error("the wrong taker passes")
	}
	if len(crossing.Problems(handoffs.Entry{}, reviewer, owner)) != 1 {
		t.Error("an entry that is not there passes")
	}
}

// The roles the running code takes from the list.
func TestTheListNamesTheRolesTheRunningCodeAsksItFor(t *testing.T) {
	t.Parallel()
	if got := handoffs.TakerRole(handoffs.GoalsReviewed); got != domain.RoleProductManager {
		t.Errorf("the daily review goes to %q", got)
	}
	if got := handoffs.GiverRole(handoffs.GoalsReviewed); got != domain.RoleArchitect {
		t.Errorf("the daily review comes from %q", got)
	}
	if got := handoffs.TakerRole(handoffs.DesignNamesPieces); got != domain.RoleProductManager {
		t.Errorf("a landed design goes to %q", got)
	}
	if got := handoffs.TakerRole(handoffs.ApprovedToLand); got != "" {
		t.Errorf("a landing is named as role %q", got)
	}
}

func TestAnEntryIsInUseOnlyUnderTheSettingsItNames(t *testing.T) {
	t.Parallel()
	const human, automatic = domain.ApprovalHuman, domain.ApprovalAutomatic
	tasks := func(roles ...domain.AgentRole) map[string]config.RecurringTask {
		made := map[string]config.RecurringTask{}
		for _, role := range roles {
			made[string(role)] = config.RecurringTask{Role: role, Enabled: true}
		}
		return made
	}
	for name, test := range map[string]struct {
		set     func(*config.Config)
		in, out []handoffs.ID
	}{
		"nothing set": {func(*config.Config) {},
			[]handoffs.ID{handoffs.ChangeToJudge, handoffs.BranchToMerge, handoffs.ApprovedForPerson, handoffs.DesignToApprove},
			[]handoffs.ID{handoffs.WorkToBuild, handoffs.PullRequestToMerge, handoffs.ApprovedToLand, handoffs.MessageAsksManager, handoffs.GoalsReviewed, handoffs.DesignNamesPieces, handoffs.IntakeQuestioned, handoffs.TeamConflictDecided}},
		"a person merges a pull request": {func(c *config.Config) { c.Approvals.Publishing = automatic },
			[]handoffs.ID{handoffs.PullRequestToMerge, handoffs.CommentMade, handoffs.FeedbackRepairDecided},
			[]handoffs.ID{handoffs.BranchToMerge, handoffs.MergeDropped, handoffs.TeamCommented}},
		"the harness lands, with pull requests": {func(c *config.Config) {
			c.Approvals.Integration, c.Approvals.Publishing, c.Approvals.Designs = automatic, automatic, automatic
		},
			[]handoffs.ID{handoffs.ApprovedToLand, handoffs.LandingConflict, handoffs.MergeDropped, handoffs.MergeAskedAgain},
			[]handoffs.ID{handoffs.ApprovedForPerson, handoffs.DesignToApprove, handoffs.QueueAsksReview, handoffs.FeedbackRepairDecided}},
		"the merge queue lands, with a team's branch": {func(c *config.Config) {
			c.Approvals.Integration, c.Execution.MergeQueue, c.Execution.UpstreamBranch = automatic, true, "main"
		},
			[]handoffs.ID{handoffs.ApprovedToLand, handoffs.QueueSendsToOwner, handoffs.TeamCommented, handoffs.FeedbackRepairDecided, handoffs.TeamBranchRefused},
			[]handoffs.ID{handoffs.LandingConflict, handoffs.DocumentConflict}},
		"a team's branch, and a person merges branches": {func(c *config.Config) { c.Execution.UpstreamBranch = "main" },
			[]handoffs.ID{handoffs.TeamBranchRefused}, []handoffs.ID{handoffs.TeamCommented}},
		"questions for the operator": {func(c *config.Config) {
			c.Intake.Queries = map[string]config.IntakeQuery{"q": {Questions: config.IntakeQuestionsPerson}}
		}, []handoffs.ID{handoffs.MessageAsksOperator, handoffs.MessageStartsWork}, []handoffs.ID{handoffs.MessageAsksManager}},
		"the two roles' passes, the brake, and work admitted unasked": {func(c *config.Config) {
			c.RecurringTasks, c.Execution.BlockedRunsBeforeIntakeHold, c.Approvals.WorkItems = tasks(domain.RoleArchitect, domain.RoleProductManager), 3, automatic
		}, []handoffs.ID{handoffs.GoalsReviewed, handoffs.DesignNamesPieces, handoffs.IntakeQuestioned, handoffs.WorkToBuild}, nil},
		"no pass of the architect's": {func(c *config.Config) { c.RecurringTasks = tasks(domain.RoleProductManager) },
			[]handoffs.ID{handoffs.DesignNamesPieces}, []handoffs.ID{handoffs.GoalsReviewed}},
	} {
		c := config.Config{Approvals: config.Approvals{Integration: human, Publishing: human, Designs: human, WorkItems: human}}
		test.set(&c)
		for _, id := range test.in {
			if !handoffs.Find(id).InUse(c) {
				t.Errorf("%s: %q is not in use", name, id)
			}
		}
		for _, id := range test.out {
			if handoffs.Find(id).InUse(c) {
				t.Errorf("%s: %q is in use", name, id)
			}
		}
	}
}

// TestEveryEntryIsCrossed fails for an entry no test carries work across. It
// finds the crossings in the source of the module's tests, by the entry's own
// name in a call of crossing.Crossed.
func TestEveryEntryIsCrossed(t *testing.T) {
	t.Parallel()
	named := entryNames(t)
	crossed := map[string]bool{}
	eachFile(t, func(name string) bool { return strings.HasSuffix(name, "_test.go") }, func(name string, source []byte) {
		for _, found := range crossingsIn(t, name, source) {
			crossed[found] = true
		}
	})
	for _, entry := range handoffs.All() {
		if !crossed[named[entry.ID]] {
			t.Errorf("handoff %q is crossed by no test: carry real work over it in one, and compare both ends with crossing.Crossed(t, handoffs.%s, ...)", entry.ID, named[entry.ID])
		}
	}
}

func TestTheSearchForCrossingsSeesOnlyACrossing(t *testing.T) {
	t.Parallel()
	source := "package x\nfunc TestA(t *testing.T) { crossing.Crossed(t, handoffs.RunStopped, gave, took); _ = handoffs.RepairDecided }\n"
	if got := crossingsIn(t, "x_test.go", []byte(source)); !slices.Equal(got, []string{"RunStopped"}) {
		t.Errorf("found %q, want the one entry crossed and not the one only named", got)
	}
}

// TestEveryCrossingReadsItsEnds fails for a crossing that types in what it is
// meant to have seen: the role that gave or took the work, the operator or a
// landing as its taker, or the word of a decision. Such a comparison holds the
// entry to a copy of itself.
func TestEveryCrossingReadsItsEnds(t *testing.T) {
	t.Parallel()
	eachFile(t, func(name string) bool { return strings.HasSuffix(name, "_test.go") }, func(name string, source []byte) {
		if strings.HasPrefix(name, "internal/workflow/handoffs/") {
			return
		}
		for _, problem := range typedInEnds(t, name, source) {
			t.Errorf("%s: %s", name, problem)
		}
	})
}

func TestACrossingThatTypesInAnEndFails(t *testing.T) {
	t.Parallel()
	for arguments, want := range map[string]int{
		`landingGives, handoffs.Role(domain.RoleDeveloper)`:                            1,
		`landingGives, handoffs.Operator`:                                              1,
		`landingGives, handoffs.Landing`:                                               1,
		`landingGives, handoffs.Of(ownership.MoverOperator)`:                           1,
		`landingGives, handoffs.Of(ownership.Resolve(kind, ownership.Record{}).Owner)`: 1,
		`handoffs.By(handoffs.Role(domain.RoleReviewer)), took`:                        1,
		`decisionGives("repair"), took`:                                                1,
		`decisionGives(runstate.TriageDecisionRepair), took`:                           1,
		`handoffs.By(handoffs.Operator), handoffs.Role(request.Role)`:                  0,
		`decisionGives(decided.Decision), asked(request), domain.RoleArchitect`:        0,
	} {
		source := "package x\nfunc TestA(t *testing.T) { crossing.Crossed(t, handoffs.RunStopped, " + arguments + ") }\n"
		if got := typedInEnds(t, "x_test.go", []byte(source)); len(got) != want {
			t.Errorf("%s: problems = %q, want %d", arguments, got, want)
		}
	}
}

// typedInEnds is what each crossing in a file states instead of reading.
func typedInEnds(t *testing.T, name string, source []byte) []string {
	t.Helper()
	var problems []string
	for _, call := range crossingCalls(t, name, source) {
		if len(call.Args) < 4 {
			continue
		}
		if end := qualified(call.Args[3]); end == "handoffs.Operator" || end == "handoffs.Landing" {
			problems = append(problems, qualified(call.Args[1])+" types in "+end+" as who got the work")
		}
		for _, end := range call.Args[2:4] {
			ast.Inspect(end, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.CallExpr:
					if !slices.Contains([]string{"handoffs.Role", "handoffs.Of", "decisionGives"}, qualified(node.Fun)) || len(node.Args) != 1 {
						break
					}
					stated := qualified(node.Args[0])
					if literal, ok := node.Args[0].(*ast.BasicLit); ok {
						stated = literal.Value
					}
					for _, constant := range []string{"domain.", "ownership.", "runstate.", "\""} {
						if strings.HasPrefix(stated, constant) {
							problems = append(problems, qualified(call.Args[1])+" types in "+stated+", where it should read what happened")
						}
					}
				case *ast.CompositeLit:
					if qualified(node.Type) == "ownership.Record" && len(node.Elts) == 0 {
						problems = append(problems, qualified(call.Args[1])+" asks the registry about a record nothing wrote")
					}
				}
				return true
			})
		}
	}
	return problems
}

func crossingsIn(t *testing.T, name string, source []byte) []string {
	t.Helper()
	var found []string
	for _, call := range crossingCalls(t, name, source) {
		if len(call.Args) > 1 {
			if id, ok := strings.CutPrefix(qualified(call.Args[1]), "handoffs."); ok {
				found = append(found, id)
			}
		}
	}
	return found
}

// crossingCalls is each call of crossing.Crossed in a file.
func crossingCalls(t *testing.T, name string, source []byte) []*ast.CallExpr {
	t.Helper()
	if !strings.Contains(string(source), "crossing.Crossed(") {
		return nil
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var found []*ast.CallExpr
	ast.Inspect(parsed, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && qualified(call.Fun) == "crossing.Crossed" {
			found = append(found, call)
		}
		return true
	})
	return found
}

// TestNoConditionReadsASettingItself fails where a condition of the list tests a
// setting's value, which is for the one function the running code asks as well.
func TestNoConditionReadsASettingItself(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile("conditions.go")
	if err != nil {
		t.Fatal(err)
	}
	if got := settingsTestedIn(t, source); len(got) != 0 {
		t.Errorf("conditions.go tests %q itself: put the question in one function and have the running code ask it too", got)
	}
	tested := "package x\nvar a = func(c config.Config) bool { return c.Approvals.WorkItems == automatic || len(c.Approvals.Exempt) > 0 || config.BrakeSet(c.Execution.Limit) }"
	if got := settingsTestedIn(t, []byte(tested)); len(got) != 2 {
		t.Errorf("found %q, want the two settings tested and not the one asked about", got)
	}
}

// settingsTestedIn is each comparison that has a setting itself on one side.
func settingsTestedIn(t *testing.T, source []byte) []string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), "conditions.go", source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	ast.Inspect(parsed, func(node ast.Node) bool {
		compared, ok := node.(*ast.BinaryExpr)
		if !ok || compared.Op == token.LAND || compared.Op == token.LOR {
			return true
		}
		for _, side := range []ast.Expr{compared.X, compared.Y} {
			if call, ok := side.(*ast.CallExpr); ok && len(call.Args) == 1 && qualified(call.Fun) == "len" {
				side = call.Args[0]
			}
			if setting, ok := side.(*ast.SelectorExpr); ok && !strings.HasPrefix(qualified(setting), "domain.") && !strings.HasPrefix(qualified(setting), "config.") {
				found = append(found, qualified(setting))
			}
		}
		return true
	})
	return found
}

// entryNames is the constant each entry's identifier is declared as.
func entryNames(t *testing.T) map[handoffs.ID]string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), "list.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	names := map[handoffs.ID]string{}
	ast.Inspect(parsed, func(node ast.Node) bool {
		if spec, ok := node.(*ast.ValueSpec); ok && qualified(spec.Type) == "ID" && len(spec.Values) == 1 {
			if value, ok := spec.Values[0].(*ast.BasicLit); ok {
				id, _ := strconv.Unquote(value.Value)
				names[handoffs.ID(id)] = spec.Names[0].Name
			}
		}
		return true
	})
	return names
}

// qualified is a name as it is written, such as "domain.RoleArchitect", and the
// last two parts of a longer one.
func qualified(expression ast.Expr) string {
	switch expression := expression.(type) {
	case *ast.Ident:
		return expression.Name
	case *ast.StarExpr:
		return qualified(expression.X)
	case *ast.SelectorExpr:
		left := qualified(expression.X)
		return left[strings.LastIndex(left, ".")+1:] + "." + expression.Sel.Name
	}
	return ""
}

// eachFile hands over each Go file of the module whose name is wanted, by its
// path from the module's root.
func eachFile(t *testing.T, wanted func(name string) bool, read func(name string, source []byte)) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	files := 0
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name := entry.Name(); entry.IsDir() {
			if path != root && (strings.HasPrefix(name, ".") || slices.Contains([]string{"testdata", "vendor", "testharness", "orchestratortest"}, name)) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || !wanted(entry.Name()) {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files++
		read(filepath.ToSlash(relative), source)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 {
		t.Fatalf("only %d files were read, so this is looking in the wrong place", files)
	}
}
