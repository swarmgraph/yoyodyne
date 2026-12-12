package authority

// The checker held against fabricated repositories, so each way it can fail is
// exercised by a case that actually fails rather than by the real inventory
// happening to be right today.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gateSource is a fabricated authority check: a function that names a role and
// refuses, which is the sweep's first signal, plus a declared name carrying the
// vocabulary, which is its second.
const gateSource = `package gate

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

var ErrUnauthorized = fmt.Errorf("only the architect may")

type Gate struct{}

func (g Gate) Authorize(role domain.AgentRole) error {
	if role == domain.RoleArchitect {
		return nil
	}
	return fmt.Errorf("%w; %q may propose one instead", ErrUnauthorized, role)
}

func Untouched() string { return "nothing here refuses anything" }

func Refuses() string { return "listed in the second part, and not a site the sweep finds" }
`

// inventoryDocument is the first part of the inventory, written the way the
// real one is: header, prose, its own table, and a heading after it with a line
// pointing at the exemptions, so a table left under that heading here would not
// be read.
func inventoryDocument(rows string) string {
	return "---\nid: authority-inventory\nkind: guide\n---\n# The authority inventory\n\nPart of: checks\n\nProse above the tables.\n\n" +
		InventoryHeading + "\n\n" +
		"| Check | Binds | File | Declaration | Refuses |\n| --- | --- | --- | --- | --- |\n" +
		rows + "\n" +
		"## Not an authority check\n\nThe exemptions are in the guide.\n"
}

// inventoryRunsDocument is the rest of the inventory, written the way the real
// one is: header, prose, and the rest of the table under the same column
// headings.
func inventoryRunsDocument(rows string) string {
	return "---\nid: authority-inventory-runs\nkind: guide\n---\n" +
		InventoryRunsHeading + "\n\nPart of: authority-inventory\n\nProse above the table.\n\n" +
		"| Check | Binds | File | Declaration | Refuses |\n| --- | --- | --- | --- | --- |\n" +
		rows
}

// exemptionsDocument is a whole exemptions guide, written the way the real one
// is, header included.
func exemptionsDocument(exemptions string) string {
	return "---\nid: not-authority-checks\nkind: guide\n---\n" +
		ExemptionsHeading + "\n\nPart of: checks\n\nProse above the table.\n\n" +
		"| File | Declaration | Why it is not one |\n| --- | --- | --- |\n" +
		exemptions
}

// runsRows is what the second part lists when a test is about the first: one
// row naming a declaration that is there and that the sweep does not find, so it
// changes nothing the test is looking at.
const runsRows = "| gate.refuses | the harness | `internal/gate/gate.go` | `Refuses` | Nothing; it is here so the second part lists something. |\n"

const listedRows = "| gate.authorize | the architect | `internal/gate/gate.go` | `(Gate).Authorize` | Any role but the architect. |\n" +
	"| gate.unauthorized-error | the architect | `internal/gate/gate.go` | `ErrUnauthorized` | What a refusal returns. |\n"

func fabricate(t *testing.T, rows, exemptions string) string {
	t.Helper()

	return fabricateParts(t, rows, runsRows, exemptions)
}

// fabricateParts is fabricate with the second part of the inventory said too.
func fabricateParts(t *testing.T, rows, restRows, exemptions string) string {
	t.Helper()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "internal", "gate"), 0o755); err != nil {
		t.Fatalf("make the fabricated package: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal", "gate", "gate.go"), []byte(gateSource), 0o644); err != nil {
		t.Fatalf("write the fabricated package: %v", err)
	}
	write := func(relative, content string) {
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("make the folder for %s: %v", relative, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", relative, err)
		}
	}
	write(InventoryPath, inventoryDocument(rows))
	write(InventoryRunsPath, inventoryRunsDocument(restRows))
	write(ExemptionsPath, exemptionsDocument(exemptions))
	return root
}

// onlyProblemAt is the one problem reported, which has to be about a row in the
// file named.
func onlyProblemAt(t *testing.T, problems []Problem, file string) string {
	t.Helper()

	reason := onlyProblem(t, problems)
	if !strings.HasPrefix(problems[0].Where, file+":") {
		t.Errorf("the problem is reported at %q, and the row it is about is in %s", problems[0].Where, file)
	}
	return reason
}

func checkFabricated(t *testing.T, rows, exemptions string) []Problem {
	t.Helper()

	problems, err := Check(fabricate(t, rows, exemptions))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	return problems
}

func onlyProblem(t *testing.T, problems []Problem) string {
	t.Helper()

	if len(problems) != 1 {
		t.Fatalf("Check() reported %d problems, want 1: %v", len(problems), problems)
	}
	return problems[0].Reason
}

// joinedReasons is every reason at once, for the cases that report more than
// one: a row pointed at a declaration that is not there also unlists the
// declaration that is, and both halves are true.
func joinedReasons(problems []Problem) string {
	reasons := make([]string, 0, len(problems))
	for _, problem := range problems {
		reasons = append(reasons, problem.Reason)
	}
	return strings.Join(reasons, "\n")
}

func TestInventoryReadsBothTables(t *testing.T) {
	t.Parallel()

	root := fabricate(t, listedRows, "| `internal/gate/gate.go` | `Untouched` | It refuses nothing. |\n")
	entries, exemptions, err := Inventory(root)
	if err != nil {
		t.Fatalf("Inventory() error = %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("Inventory() read %d entries, want 3: %v", len(entries), entries)
	}
	if entries[0].Source != InventoryPath || entries[2].Source != InventoryRunsPath || entries[2].Check != "gate.refuses" {
		t.Errorf("the entries were not read from both parts in order: %+v", entries)
	}
	if entries[0].Check != "gate.authorize" || entries[0].File != "internal/gate/gate.go" || entries[0].Declaration != "(Gate).Authorize" {
		t.Errorf("the first entry read as %+v", entries[0])
	}
	if entries[0].Binds != "the architect" || !strings.HasPrefix(entries[0].Refuses, "Any role") {
		t.Errorf("the first entry lost what it binds or what it refuses: %+v", entries[0])
	}
	if len(exemptions) != 1 || exemptions[0].Declaration != "Untouched" {
		t.Fatalf("Inventory() read exemptions %v", exemptions)
	}
}

// TestAnInventoryThatMatchesTheCodeReportsNothing is the case every other test
// here is a departure from: an empty result has to be reachable, or a checker
// that always fails would pass all of them.
func TestAnInventoryThatMatchesTheCodeReportsNothing(t *testing.T) {
	t.Parallel()

	if problems := checkFabricated(t, listedRows, ""); len(problems) != 0 {
		t.Errorf("Check() reported %v on an inventory that matches the code", problems)
	}
}

func TestAListedCheckThatMovedFails(t *testing.T) {
	t.Parallel()

	moved := strings.Replace(listedRows, "`(Gate).Authorize`", "`(Gate).AuthorizeRole`", 1)
	problems := checkFabricated(t, moved, "")
	reasons := joinedReasons(problems)
	if !strings.Contains(reasons, "(Gate).AuthorizeRole") || !strings.Contains(reasons, "moved or was renamed") {
		t.Errorf("Check() reported %q, and it does not name the check that moved", reasons)
	}
	for _, problem := range problems {
		if strings.Contains(problem.Reason, "moved or was renamed") && !strings.HasPrefix(problem.Where, InventoryPath+":") {
			t.Errorf("the moved check is reported at %q, and its row is in %s", problem.Where, InventoryPath)
		}
	}
}

func TestAListedCheckInAFileThatIsNotThereFails(t *testing.T) {
	t.Parallel()

	gone := strings.Replace(listedRows, "`internal/gate/gate.go`", "`internal/gate/elsewhere.go`", 1)
	problems := checkFabricated(t, gone, "")
	reasons := joinedReasons(problems)
	if !strings.Contains(reasons, "internal/gate/elsewhere.go") {
		t.Errorf("Check() reported %q, and it does not name the file that is not there", reasons)
	}
	for _, problem := range problems {
		if strings.Contains(problem.Reason, "elsewhere.go") && !strings.HasPrefix(problem.Where, InventoryPath+":") {
			t.Errorf("the row naming a missing file is reported at %q, and it is in %s", problem.Where, InventoryPath)
		}
	}
}

func TestAnAuthorizationSiteOutsideTheListFails(t *testing.T) {
	t.Parallel()

	unlisted := "| gate.authorize | the architect | `internal/gate/gate.go` | `(Gate).Authorize` | Any role but the architect. |\n"
	reason := onlyProblem(t, checkFabricated(t, unlisted, ""))
	if !strings.Contains(reason, "ErrUnauthorized") || !strings.Contains(reason, "lists it") {
		t.Errorf("Check() reported %q, and it does not name the site nothing lists", reason)
	}
	// The site is in neither file, so the message names both: where to list it
	// and where to excuse it.
	if !strings.Contains(reason, InventoryPath) || !strings.Contains(reason, ExemptionsPath) {
		t.Errorf("Check() reported %q, and it does not name both files the site could go in", reason)
	}
}

func TestAnExcusedSiteIsNotReported(t *testing.T) {
	t.Parallel()

	listed := "| gate.authorize | the architect | `internal/gate/gate.go` | `(Gate).Authorize` | Any role but the architect. |\n"
	excused := "| `internal/gate/gate.go` | `ErrUnauthorized` | It is what the refusal above returns. |\n"
	if problems := checkFabricated(t, listed, excused); len(problems) != 0 {
		t.Errorf("Check() reported %v on a site the second table excuses", problems)
	}
}

func TestAStaleExemptionFails(t *testing.T) {
	t.Parallel()

	stale := "| `internal/gate/gate.go` | `Untouched` | It refuses nothing. |\n"
	reason := onlyProblemAt(t, checkFabricated(t, listedRows, stale), ExemptionsPath)
	if !strings.Contains(reason, "Untouched") || !strings.Contains(reason, "remove the exemption") {
		t.Errorf("Check() reported %q, and it does not name the exemption that has stopped being true", reason)
	}
}

func TestADeclarationBothListedAndExcusedFails(t *testing.T) {
	t.Parallel()

	both := "| `internal/gate/gate.go` | `ErrUnauthorized` | It is what the refusal returns. |\n"
	reason := onlyProblemAt(t, checkFabricated(t, listedRows, both), ExemptionsPath)
	if !strings.Contains(reason, "two answers to one question") {
		t.Errorf("Check() reported %q, and it does not name the declaration answered twice", reason)
	}
	// The other answer is in the other file, and the message says where.
	if !strings.Contains(reason, InventoryPath+":") {
		t.Errorf("Check() reported %q, and it does not name the inventory row the declaration is also listed on", reason)
	}
}

func TestADuplicateCheckNameFails(t *testing.T) {
	t.Parallel()

	twice := listedRows + "| gate.authorize | the architect | `internal/gate/gate.go` | `Untouched` | Nothing. |\n"
	reasons := joinedReasons(checkFabricated(t, twice, ""))
	if !strings.Contains(reasons, "is listed again") {
		t.Errorf("Check() reported %q, and it does not name the check listed twice", reasons)
	}
}

// TestOneDeclarationMayCarryTwoChecks is the case the duplicate rule must not
// catch: one function that makes two separate refusals is two rows worth
// reviewing apart, and the sweep sees one site either way.
func TestOneDeclarationMayCarryTwoChecks(t *testing.T) {
	t.Parallel()

	twoChecks := listedRows +
		"| gate.authorize.unnamed-role | the architect | `internal/gate/gate.go` | `(Gate).Authorize` | A mutation naming no role at all. |\n"
	if problems := checkFabricated(t, twoChecks, ""); len(problems) != 0 {
		t.Errorf("Check() reported %v on one declaration listed as two checks", problems)
	}
}

// TestAMissingDocumentFailsTheCheck holds each of the three files to being
// there: a missing file is an error naming it, never a table read as empty, which
// for the exemptions would report every excused site as unlisted and for either
// part of the inventory would be a check reading less than all of it.
func TestAMissingDocumentFailsTheCheck(t *testing.T) {
	t.Parallel()

	for _, missing := range []string{InventoryPath, InventoryRunsPath, ExemptionsPath} {
		root := fabricate(t, listedRows, "")
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(missing))); err != nil {
			t.Fatalf("remove %s: %v", missing, err)
		}
		problems, err := Check(root)
		if err == nil {
			t.Errorf("Check() with %s missing reported %v and no error", missing, problems)
			continue
		}
		if !strings.Contains(err.Error(), missing) {
			t.Errorf("Check() with %s missing failed with %v, which does not name it", missing, err)
		}
		if _, _, err := Inventory(root); err == nil {
			t.Errorf("Inventory() with %s missing read it as empty", missing)
		}
	}
}

// TestATableLeftInTheInventoryIsNotReadAsExemptions keeps the move honest: the
// exemptions are read from the guide alone, so a row left under the old heading
// in the inventory excuses nothing.
func TestATableLeftInTheInventoryIsNotReadAsExemptions(t *testing.T) {
	t.Parallel()

	root := fabricate(t, listedRows, "")
	inventory := filepath.Join(root, filepath.FromSlash(InventoryPath))
	leftBehind := inventoryDocument(listedRows) + "\n| File | Declaration | Why it is not one |\n| --- | --- | --- |\n" +
		"| `internal/gate/gate.go` | `Untouched` | It refuses nothing. |\n"
	if err := os.WriteFile(inventory, []byte(leftBehind), 0o644); err != nil {
		t.Fatalf("rewrite the inventory: %v", err)
	}
	_, exemptions, err := Inventory(root)
	if err != nil {
		t.Fatalf("Inventory() error = %v", err)
	}
	if len(exemptions) != 0 {
		t.Errorf("Inventory() read exemptions %v out of the inventory", exemptions)
	}
}

func TestAnEmptyInventoryIsRefused(t *testing.T) {
	t.Parallel()

	_, err := Check(fabricate(t, "", ""))
	if err == nil {
		t.Fatal("Check() accepted an inventory listing nothing")
	}
	if !strings.Contains(err.Error(), InventoryHeading) {
		t.Errorf("Check() error = %v, and it does not say which table was empty", err)
	}
}

func TestSitesReadsNeitherTestFilesNorOtherTrees(t *testing.T) {
	t.Parallel()

	root := fabricate(t, listedRows, "")
	if err := os.WriteFile(filepath.Join(root, "internal", "gate", "gate_test.go"), []byte(strings.Replace(gateSource, "package gate", "package gate\n", 1)), 0o644); err != nil {
		t.Fatalf("write the fabricated test file: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatalf("make the fabricated script home: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "scripts", "gate.go"), []byte(gateSource), 0o644); err != nil {
		t.Fatalf("write the fabricated out-of-tree file: %v", err)
	}
	sites, err := Sites(root)
	if err != nil {
		t.Fatalf("Sites() error = %v", err)
	}
	for _, site := range sites {
		if strings.HasSuffix(site.File, "_test.go") || !strings.HasPrefix(site.File, "internal/") {
			t.Errorf("Sites() read %s, which is not a non-test file in a swept tree", site.File)
		}
	}
	if len(sites) != 2 {
		t.Errorf("Sites() found %d sites in the fabricated package, want 2: %v", len(sites), sites)
	}
}

func TestALeaseNamedForItsReleaseIsNotASite(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"Release", "releasePath", "IntakeReleased"} {
		if stem, matched := matchStem(name); matched {
			t.Errorf("matchStem(%q) = %q, and releasing is not leasing", name, stem)
		}
	}
	for _, name := range []string{"LeasePromotion", "Authorize", "authorities", "gateProtectedPaths", "validateIndependentInvocations"} {
		if _, matched := matchStem(name); !matched {
			t.Errorf("matchStem(%q) found nothing, and it names a boundary the sweep exists to find", name)
		}
	}
}

// TestARowInTheSecondPartIsChecked holds the second part of the inventory to
// what the first is held to: a row there lists a site, and a row there naming a
// declaration that is not there fails at that row.
func TestARowInTheSecondPartIsChecked(t *testing.T) {
	t.Parallel()

	first := "| gate.authorize | the architect | `internal/gate/gate.go` | `(Gate).Authorize` | Any role but the architect. |\n"
	rest := "| gate.unauthorized-error | the architect | `internal/gate/gate.go` | `ErrUnauthorized` | What a refusal returns. |\n"
	problems, err := Check(fabricateParts(t, first, rest, ""))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if len(problems) != 0 {
		t.Errorf("Check() reported %v on a site the second part lists", problems)
	}

	moved := strings.Replace(rest, "`ErrUnauthorized`", "`ErrRefused`", 1)
	problems, err = Check(fabricateParts(t, first, moved, ""))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	found := false
	for _, problem := range problems {
		if strings.Contains(problem.Reason, "ErrRefused") && strings.Contains(problem.Reason, "moved or was renamed") {
			found = true
			if !strings.HasPrefix(problem.Where, InventoryRunsPath+":") {
				t.Errorf("the moved check is reported at %q, and its row is in %s", problem.Where, InventoryRunsPath)
			}
		}
	}
	if !found {
		t.Errorf("Check() reported %v, and none of it names the row in the second part that moved", problems)
	}
}

// TestOneCheckInBothPartsFails is a row copied into both parts rather than
// moved: the check is listed twice, and the problem names where the first copy
// is.
func TestOneCheckInBothPartsFails(t *testing.T) {
	t.Parallel()

	copied := "| gate.authorize | the architect | `internal/gate/gate.go` | `(Gate).Authorize` | Any role but the architect. |\n"
	problems, err := Check(fabricateParts(t, listedRows, copied, ""))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	reason := onlyProblemAt(t, problems, InventoryRunsPath)
	if !strings.Contains(reason, "is listed again") || !strings.Contains(reason, InventoryPath+":") {
		t.Errorf("Check() reported %q, and it does not name the check listed in both parts and where the first is", reason)
	}
}

// TestADeclarationListedInTheSecondPartAndExcusedFails is the rule against two
// answers to one question, across the second part and the exemptions.
func TestADeclarationListedInTheSecondPartAndExcusedFails(t *testing.T) {
	t.Parallel()

	first := "| gate.authorize | the architect | `internal/gate/gate.go` | `(Gate).Authorize` | Any role but the architect. |\n"
	rest := "| gate.unauthorized-error | the architect | `internal/gate/gate.go` | `ErrUnauthorized` | What a refusal returns. |\n"
	excused := "| `internal/gate/gate.go` | `ErrUnauthorized` | It is what the refusal returns. |\n"
	problems, err := Check(fabricateParts(t, first, rest, excused))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	reason := onlyProblemAt(t, problems, ExemptionsPath)
	if !strings.Contains(reason, "two answers to one question") || !strings.Contains(reason, InventoryRunsPath+":") {
		t.Errorf("Check() reported %q, and it does not name the row in the second part the declaration is also listed on", reason)
	}
}

// TestAnEmptySecondPartIsRefused keeps a heading renamed in the second part from
// reading as a part with nothing in it, which would drop every row there.
func TestAnEmptySecondPartIsRefused(t *testing.T) {
	t.Parallel()

	_, err := Check(fabricateParts(t, listedRows, "", ""))
	if err == nil {
		t.Fatal("Check() accepted a second part listing nothing")
	}
	if !strings.Contains(err.Error(), InventoryRunsPath) || !strings.Contains(err.Error(), InventoryRunsHeading) {
		t.Errorf("Check() error = %v, and it does not say which part was empty", err)
	}
}
