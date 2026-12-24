package cli

// The gate for the governed documents, run by whoever owns one.
//
// The rest of the artifact commands report what is wrong and exit zero, which is
// the right thing for a listing: an unapproved document, a broken relationship,
// and a revision crossing the ownership boundary are all things that stop
// nothing, and a command that refused over one would be a command nobody could
// use to look. This one exits non-zero on any of them, and that is the whole
// difference: it is the check an owner runs after editing, and the place a
// defect in a governed document fails.
//
// It exists because the failing used to happen somewhere nobody could act. The
// repository-coupled gates in `make test` read these same documents, and a
// malformed one turned every developer's run red over a file every developer's
// diff refuses — so the only route out was an amendment proposal made while
// every run stayed red. Those gates escalate now (internal/governeddoc), which
// leaves this as the place the defect still fails loudly, run by the one person
// who can put it right. The index internal/artifacthome writes at the door of
// every home names it, so an owner standing in the directory they just edited
// meets the command — once `yoyo setup` has written that index, which is the one
// thing a developer's change cannot do for them.

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/artifacthome"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/governeddoc"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// governedCheck is what the check found, for a machine.
type governedCheck struct {
	// Homes are the directories that were read, so a report that found nothing
	// can say where it looked rather than only that it is clean.
	Homes   []string         `json:"homes,omitempty"`
	Defects []governedDefect `json:"defects,omitempty"`
	// Checkout is the run's own worktree the documents were read in, where the
	// check ran in one rather than in the shared checkout the configuration
	// names.
	Checkout string `json:"checkout,omitempty"`
	// AlreadyOnTarget is the defects the shared checkout, the target branch as
	// this machine holds it, already has. They are not this change's and fail
	// nothing.
	AlreadyOnTarget []governedDefect `json:"already_on_target,omitempty"`
	// Reported is what the document tree check found that fails nothing now:
	// its rules while a document is not placed, and the ones that are never
	// failed here (documentTreeFindings).
	Reported []governedDefect `json:"reported,omitempty"`
	// TreePlaced says the overview is recorded and every other document names
	// a parent, from which point the tree rules fail; Unplaced is the documents
	// still to place.
	TreePlaced bool     `json:"tree_placed"`
	Unplaced   []string `json:"unplaced,omitempty"`
	// CannotTell lists what the document header check and the document tree
	// check could not answer, each naming what and why; none of it is a defect.
	CannotTell []string `json:"cannot_tell,omitempty"`
	Error      string   `json:"error,omitempty"`
}

// governedDefect is one defect and the role it belongs to.
type governedDefect struct {
	Path   string `json:"path"`
	Detail string `json:"detail"`
	// Home and Owner are the artifact home the document is filed in and the role
	// that may change it, and are empty for a file no home claims.
	Home  string `json:"home,omitempty"`
	Owner string `json:"owner,omitempty"`
	// Route is what to do about it, present exactly when the defect is not the
	// reader's own to fix.
	Route string `json:"route,omitempty"`
}

// checkGovernedDocuments reads every governed document and reports what is
// wrong with each, routed to the role that owns it.
//
// Every kind of finding is read in one pass rather than left to a command each:
// an owner who has just edited a goals document wants one answer about what they
// wrote, and a check they have to run five times is a check they run none of.
//
// The set is exactly the one the gates during a run escalate, and it is exactly
// that set because a class escalated there and failed nowhere here would leave a
// defect no gate at all catches. What the gates escalate is decided by
// governeddoc.Protected, and so is what the links read below are narrowed to, so
// the two cannot come to disagree: the artifacts, the goals stated in them, the
// invariants, the index at the door of each artifact home, and every link written
// in a document no developer's diff may touch.
//
// One thing the repository gates fail on rather than escalate is not read here
// and does not need to be: whether the goal this repository's attributed work
// items name still resolves. Putting that right is a tracker action and an edit
// to the test that holds the wording, neither of them a protected path, so it is
// a defect the change in hand can fix and it fails where it is found.
func checkGovernedDocuments(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("artifact check", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	intentDirectory := flags.String("intent", "", "read the governed documents from this checkout of the intent repository instead of the configured one")
	parsed, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(parsed) != 0 {
		fmt.Fprintln(stderr, "artifact check does not accept positional arguments: it reads every governed document")
		printArtifactUsage(stderr)
		return 2
	}

	resolved, err := loadConfiguration(*configPath)
	if err != nil {
		return reportGovernedCheckError(stdout, stderr, *jsonOutput, err)
	}
	if err := overrideIntentRepository(&resolved.Config, *intentDirectory); err != nil {
		return reportGovernedCheckError(stdout, stderr, *jsonOutput, err)
	}
	named, err := resolvePath(config.ProjectDirectory(resolved.Path), resolved.Config.Product.Repository)
	if err != nil {
		return reportGovernedCheckError(stdout, stderr, *jsonOutput, fmt.Errorf("resolve product repository: %w", err))
	}
	working, _ := os.Getwd()
	repository := ownCheckout(named, working)
	judged, err := judgeGovernedDocuments(repository, resolved.Config)
	if err != nil {
		return reportGovernedCheckError(stdout, stderr, *jsonOutput, err)
	}
	cannotTell := judged.cannotTell
	routed := judged.routed
	// A run's worktree is judged on its own copy, and what the target branch
	// already carries is said apart from what the change adds and fails
	// nothing: one bad document on the target branch would otherwise fail every
	// later document landing, its own removal included. The shared checkout the
	// configuration names is the target branch as this machine holds it. A
	// companion intent repository is not compared, because both readings would
	// read the same intent and every defect in it would look already there.
	var already []governeddoc.Routed
	if repository != named && strings.TrimSpace(resolved.Config.Product.IntentRepository) == "" {
		baseline, err := judgeGovernedDocuments(named, resolved.Config)
		if err != nil {
			cannotTell = append(cannotTell, fmt.Sprintf(
				"the target branch: the shared checkout at %s could not be checked, so every defect below is counted as this change's own: %v", named, err))
		} else {
			routed, already = splitAlreadyOnTarget(routed, baseline.routed)
		}
	}

	read := judged.read
	tree := judged.tree
	reported := judged.reported
	if *jsonOutput {
		report := governedCheck{Homes: read, CannotTell: cannotTell, TreePlaced: tree.report.Placed, Unplaced: tree.report.Unplaced}
		if repository != named {
			report.Checkout = repository
		}
		for _, entry := range routed {
			report.Defects = append(report.Defects, jsonDefect(entry))
		}
		for _, entry := range already {
			report.AlreadyOnTarget = append(report.AlreadyOnTarget, jsonDefect(entry))
		}
		for _, entry := range reported {
			report.Reported = append(report.Reported, jsonDefect(entry))
		}
		if code := writeJSON(stdout, stderr, report); code != 0 {
			return code
		}
		if len(routed) > 0 {
			return 1
		}
		return 0
	}

	for _, line := range cannotTell {
		fmt.Fprintf(stderr, "%s\n", line)
	}
	if line := tree.placing(); line != "" {
		fmt.Fprintln(stderr, line)
	}
	if len(reported) > 0 {
		fmt.Fprintf(stderr, "the document tree check reports %s that fail nothing now:\n", countOf(len(reported), "finding"))
		for _, entry := range reported {
			fmt.Fprintf(stderr, "  %s\n", entry)
		}
	}
	if len(already) > 0 {
		fmt.Fprintf(stderr, "the target branch, as the shared checkout at %s holds it, already has %s, which this change did not add and is not failed for:\n",
			named, countOf(len(already), "defect"))
		for _, entry := range already {
			fmt.Fprintf(stderr, "  %s\n", entry)
		}
	}
	if len(routed) == 0 {
		if len(already) > 0 {
			fmt.Fprintf(stdout, "this change adds no defect to the governed documents, indexes, and links under %s; the target branch's own are listed above\n", strings.Join(read, ", "))
			return 0
		}
		fmt.Fprintf(stdout, "every governed document, index, and link under %s is well-formed\n", strings.Join(read, ", "))
		return 0
	}
	// One defect to an entry, with the route under it: what somebody has to do is
	// open one file, and a list of defects followed by a list of routes is a list
	// they have to match up by hand.
	for _, entry := range routed {
		fmt.Fprintf(stderr, "%s\n", entry)
	}
	if len(already) > 0 {
		fmt.Fprintf(stderr, "\n%s in the governed documents that this change adds\n", countOf(len(routed), "defect"))
		return 1
	}
	fmt.Fprintf(stderr, "\n%s in the governed documents\n", countOf(len(routed), "defect"))
	return 1
}

// governedJudgement is what the check found in one checkout.
type governedJudgement struct {
	read             []string
	routed, reported []governeddoc.Routed
	tree             treeFindings
	cannotTell       []string
}

// judgeGovernedDocuments reads every governed document in the checkout at
// repository and routes what is wrong with each to the role that owns it.
func judgeGovernedDocuments(repository string, cfg config.Config) (governedJudgement, error) {
	product := cfg.Product
	// The governed documents are read where every other reader reads them: the
	// companion intent repository where the configuration names one. The links
	// are walked in the project's own repository, which is where the protected
	// paths a developer's diff is refused are.
	intent := product.IntentRoot(repository)
	artifacts, err := artifactStore(repository, product).Load()
	if err != nil {
		return governedJudgement{}, err
	}
	invariants, err := invariantProblems(intent, product)
	if err != nil {
		return governedJudgement{}, err
	}
	links, err := governedLinkProblems(repository, cfg)
	if err != nil {
		return governedJudgement{}, err
	}
	indexes, err := indexProblems(intent, cfg)
	if err != nil {
		return governedJudgement{}, err
	}
	headers, cannotTell, err := documentHeaderDefects(context.Background(), repository, artifacts)
	if err != nil {
		return governedJudgement{}, err
	}
	tree, err := documentTreeFindings(context.Background(), repository, intent, artifacts, product)
	if err != nil {
		return governedJudgement{}, err
	}
	cannotTell = append(cannotTell, tree.cannotTell...)

	defects := governedDefects(artifacts.Problems, artifacts.ReferenceProblems,
		goal.Collect(intent, artifacts), invariants, links)
	defects = append(defects, indexes...)
	defects = append(defects, headers...)
	return governedJudgement{
		read:       readHomes(artifacts.Homes, product),
		routed:     tree.owned(governeddoc.Route(cfg, append(defects, tree.failing...)...)),
		reported:   tree.owned(governeddoc.Route(cfg, tree.reported...)),
		tree:       tree,
		cannotTell: cannotTell,
	}, nil
}

// ownCheckout is the checkout the check judges: the Git checkout the working
// directory is in, where that is a worktree of the repository the
// configuration names, and that repository otherwise. A full path in the
// configuration always names the shared checkout, and a configuration found
// from inside a worktree is resolved to the checkout the worktree was added
// from, so without this a document landing, which runs its checks in its own
// worktree, would be judged on what the target branch already holds rather
// than on its change.
func ownCheckout(named, working string) string {
	if strings.TrimSpace(working) == "" {
		return named
	}
	top := checkoutAbove(working)
	if top == "" || home.SameDirectory(top, named) {
		return named
	}
	own, err := home.CommonGitDirectory(top)
	if err != nil || own == "" {
		return named
	}
	shared, err := home.CommonGitDirectory(named)
	if err != nil || shared == "" || !home.SameDirectory(own, shared) {
		return named
	}
	return top
}

// checkoutAbove is the nearest directory at or above directory that holds a
// `.git` entry, or nothing where none does.
func checkoutAbove(directory string) string {
	current, err := filepath.Abs(directory)
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Lstat(filepath.Join(current, ".git")); err == nil {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			return ""
		}
		current = parent
	}
}

// splitAlreadyOnTarget divides the defects found in a run's own copy into the
// ones it adds and the ones the target branch already has. A defect is the
// same one where it names the same file and says the same thing, leaving out
// the line it is on, since an edit above it moves the line without changing
// the defect.
func splitAlreadyOnTarget(own, target []governeddoc.Routed) (added, already []governeddoc.Routed) {
	present := map[string]int{}
	for _, entry := range target {
		present[defectKey(entry)]++
	}
	for _, entry := range own {
		key := defectKey(entry)
		if present[key] > 0 {
			present[key]--
			already = append(already, entry)
			continue
		}
		added = append(added, entry)
	}
	return added, already
}

func defectKey(entry governeddoc.Routed) string {
	return entry.Path + "\x00" + leadingLine.ReplaceAllString(entry.Detail, "")
}

// leadingLine is the line number a defect's detail opens with.
var leadingLine = regexp.MustCompile(`^line \d+: `)

// jsonDefect is one routed defect as the JSON report carries it.
func jsonDefect(entry governeddoc.Routed) governedDefect {
	return governedDefect{
		Path:   entry.Path,
		Detail: entry.Detail,
		Home:   entry.Home,
		Owner:  string(entry.Owner),
		Route:  entry.Route,
	}
}

// overrideIntentRepository points the configuration's governed documents at
// directory, a checkout of the intent repository, in place of the configured
// one. An empty directory leaves the configuration as it is. The directory is
// resolved against the process's working directory and has to exist, because a
// check that read nothing from a mistyped path would report a clean set.
func overrideIntentRepository(cfg *config.Config, directory string) error {
	if strings.TrimSpace(directory) == "" {
		return nil
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return fmt.Errorf("resolve --intent %q: %w", directory, err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return fmt.Errorf("--intent %q: %w", directory, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("--intent %q is not a directory", directory)
	}
	cfg.Product.IntentRepository = absolute
	return nil
}

// governedDefects folds every reader's own problem type into the one shape the
// routing is done over. Each reason is carried through in the words the reader
// wrote it in and prefixed with what kind of finding it is, because "not read as
// an artifact" and "read, and its place in the chain is wrong" are two different
// things to do about the same file.
//
// Every finding here names a file. That is not decoration: what a defect is
// routed to its owner by is the document it is written in, so one arriving with
// no path would be attributed to nobody and reported as somebody else's.
func governedDefects(
	refused []artifact.Problem,
	references []artifact.ReferenceProblem,
	goals goal.Set,
	invariants []invariant.Problem,
	links []doclink.Problem,
) []governeddoc.Defect {
	var defects []governeddoc.Defect
	add := func(path, detail string) {
		defects = append(defects, governeddoc.Defect{Path: path, Detail: detail})
	}
	for _, problem := range refused {
		add(problem.Path, "it is not read as an artifact: "+problem.Reason)
	}
	for _, problem := range references {
		add(problem.Path, string(problem.Kind)+": "+problem.Reason)
	}
	for _, problem := range goals.Problems {
		add(problem.Path, "its goals could not be read: "+problem.Reason)
	}
	for _, problem := range goals.LinkProblems {
		// A problem about the brief rather than about any one goal carries no path
		// of its own: it is the root of the chain missing, reported once instead of
		// against every goal below it. The brief is the file to open, and the set
		// carries where that is — without this the finding would name no document
		// and route to nobody.
		add(pathOr(problem.Path, goals.BriefPath), "a goal is not linked to the brief: "+problem.Reason)
	}
	for _, problem := range goals.WrapProblems {
		add(problem.Path, fmt.Sprintf("line %d: a goal is not written on one line: %s", problem.Line, problem.Reason))
	}
	for _, problem := range invariants {
		add(problem.Path, "it is not read as an invariant: "+problem.Reason)
	}
	for _, problem := range links {
		add(problem.Path, fmt.Sprintf("line %d: a link resolves to nothing: %s", problem.Line, problem.Reason))
	}
	return defects
}

// readHomes is every directory this check actually looked in: the artifact homes,
// the invariants home beside them, and the configuration directory. The
// invariants carry an identity scheme of their own and are excluded from the
// artifact set, and the configuration directory is no home at all — it holds no
// governed document, but it is a protected path carrying Markdown, the personas
// among it, so a broken link written there is escalated by the gates and is this
// command's to fail on. A clean report naming only the artifact homes would claim
// less than the check covered, and one naming more than it read would be worse.
func readHomes(homes []string, product config.Product) []string {
	read := append([]string(nil), homes...)
	if invariants := strings.TrimSpace(product.Invariants); invariants != "" {
		read = append(read, invariants)
	}
	return append(read, config.DirectoryName)
}

// pathOr is the file a finding sends somebody to, and the file to fall back on
// where the finding names none.
func pathOr(path, fallback string) string {
	if strings.TrimSpace(path) == "" {
		return fallback
	}
	return path
}

// invariantProblems is the invariants home read for the same question. A
// directory that is not configured, or that does not exist, records no
// invariants and is not a defect; anything else that stopped it being read is
// returned, because an invariants home this command could not open and reported
// as clean is a false green over documents it says it reads.
func invariantProblems(repository string, product config.Product) ([]invariant.Problem, error) {
	if strings.TrimSpace(product.Invariants) == "" {
		return nil, nil
	}
	set, err := (invariant.Store{RepositoryRoot: repository, Directory: product.Invariants}).Load()
	if err != nil {
		return nil, fmt.Errorf("read the invariants in %s: %w", product.Invariants, err)
	}
	return set.Problems, nil
}

// governedLinkProblems is every broken link written in a document no developer's
// diff may touch — the artifact homes and the configuration directory both.
//
// The links are read here because the gates that read these documents during a
// run escalate a broken one written in such a document, and a class escalated in
// every gate and failed in none would be exactly the reporting this command
// exists to be the other half of.
//
// The walk is the whole repository rather than those directories alone, because
// resolving a link needs the document at its other end and that document is
// usually somewhere else. Which of the results this command answers for is then
// decided by governeddoc.Protected — the same question the escalation is decided
// by, so the two sets are one set. A broken link anywhere else is a developer's,
// and it fails in the check that found it rather than here.
func governedLinkProblems(repository string, cfg config.Config) ([]doclink.Problem, error) {
	problems, err := doclink.Check(repository)
	if err != nil {
		return nil, fmt.Errorf("read the links this repository's documents make: %w", err)
	}
	governed := make([]doclink.Problem, 0, len(problems))
	for _, problem := range problems {
		if governeddoc.Protected(cfg, problem.Path) {
			governed = append(governed, problem)
		}
	}
	return governed, nil
}

// indexProblems is what each artifact home's index is, for the homes whose index
// is not what it should be. The indexes are the one file in a home that is not a
// governed document, and they are checked here for the reason the documents
// beside them are: they sit inside the homes, so every developer's diff refuses
// them, and the gate that reads them during a run escalates what it finds.
//
// What is asked is the three questions the index exists to answer — what is filed
// here, whose it is, whether you may edit one by hand — rather than whether the
// file matches what the harness would write. That line is artifacthome's and not
// this command's to redraw: an operator who added a paragraph of their own has
// not broken their index, and a check that said otherwise is one they would learn
// to skip past.
func indexProblems(repository string, cfg config.Config) ([]governeddoc.Defect, error) {
	root, err := repowrite.NewRoot(repository)
	if err != nil {
		return nil, fmt.Errorf("read the artifact homes in %s: %w", repository, err)
	}
	return governeddoc.IndexDefects(artifacthome.Inspect(root, cfg)), nil
}

func reportGovernedCheckError(stdout, stderr io.Writer, jsonOutput bool, err error) int {
	if jsonOutput {
		if code := writeJSON(stdout, stderr, governedCheck{Error: err.Error()}); code != 0 {
			return code
		}
		return 1
	}
	fmt.Fprintln(stderr, err)
	return 1
}
