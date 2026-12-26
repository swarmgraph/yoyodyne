package runstate

// The audit of every place this repository refuses a record for carrying a field
// it does not know, held to the code it describes.
//
// A strict read is right in two places and wrong everywhere else. It is right
// before a write, where a field stepped over on the way in is a field lost on
// the way out; and it is right in a validator, where the refusal is a visible
// failure somebody is owed — an agent's reply that is not what it was asked for,
// a gate that declines to proceed on a record it can only read part of. It is
// wrong in a long-lived reader that only says what a record holds: there, the
// refusal is the dashboard thirty-one hours stale and the Slack sink silent,
// which is how three such readers wedged in three days and why
// yoyodyne-ifd.428.9 and .428.13 exist.
//
// So every strict site is listed below with which of those it is, and this fails
// on one that is not listed: a new strict reader fails here rather than at the
// next landing that adds a field. It fails on a listed site that is gone too, so
// the table stays the account of what is there rather than of what once was.
//
// What the sweep sees is every call to DisallowUnknownFields, on any receiver,
// and every call to decodeStrictly, in the swept trees, keyed by the function it
// sits in. What it does not see is strictness reached another way — a type whose
// own UnmarshalJSON refuses by hand, a Validate that refuses a value it does not
// know. Those refuse a newer build's record too, and are what a reader of this
// file should know it is not watching for.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// strictTrees are the source trees swept, from this package's directory.
var strictTrees = []string{"../../internal", "../../cmd"}

// strictClass is what makes one strict site right.
type strictClass string

const (
	// strictDoor is a function both of a record's doors go through, whose strict
	// branch is taken only by the reads that precede a write, and whose tolerant
	// branch every read-only surface goes through. The helpers the doors are built
	// from are doors too.
	strictDoor strictClass = "door"
	// strictWriter reads a record that is about to be written back, or one read
	// under the lease of a caller about to act on it.
	strictWriter strictClass = "writer"
	// strictValidator refuses as its answer, and the refusal is a visible failure:
	// an agent's reply held to what it was asked to write, a gate that declines
	// to proceed rather than decide on part of a record, a test holding a
	// document to its schema.
	strictValidator strictClass = "validator"
)

type strictSite struct {
	class strictClass
	why   string
}

// strictSites is every strict site in the tree, by file and function.
var strictSites = map[string]strictSite{
	// The doors.
	"internal/runstate/tolerantread.go:decodeStrictly":                               {strictDoor, "the strict door itself"},
	"internal/runstate/tolerantread.go:decodeTolerating":                             {strictDoor, "tries the strict door first and steps over only an unknown field"},
	"internal/runstate/store.go:(*Store).load":                                       {strictDoor, "Load is strict for the pipeline's writes; Read, the listings, and the stream listing are tolerant"},
	"internal/runstate/conversation.go:(*ConversationStore).decode":                  {strictDoor, "Load is strict for the resuming agent; Read and the listings are tolerant"},
	"internal/runstate/exchange.go:(*ExchangeStore).load":                            {strictDoor, "Load is strict for the conductor that answers and settles; Read, List, and the spend totals are tolerant"},
	"internal/runstate/directive.go:(*DirectiveStore).load":                          {strictDoor, "Find and Pausing are strict for settling and gating; List, which the read model and the sink read, is tolerant"},
	"internal/runstate/firstseen.go:(*FirstSeenStore).read":                          {strictDoor, "Observe is strict under its lock before it rewrites the record; FirstSeen, which the read model reads, is tolerant"},
	"internal/runstate/capacityprobe.go:(*CapacityProbeStore).read":                  {strictDoor, "Record is strict because it rewrites what it read; List, which the watch and the recurring firings read to pace their probes, is tolerant"},
	"internal/runstate/capacityserved.go:(*CapacityServedStore).read":                {strictDoor, "Record is strict because it rewrites what it read; List, which the read model, the sink, and the watch read, is tolerant"},
	"internal/runstate/usagewindow.go:(*UsageWindowStore).read":                      {strictDoor, "RecordUsageWindows is strict because it rewrites what it read; List, which the read model reads, is tolerant"},
	"internal/runstate/trackerlisting.go:(*TrackerListingStore).read":                {strictDoor, "Failed and Answered are strict because they rewrite what they read; Read, which the read model reads, is tolerant"},
	"internal/runstate/mergequeue.go:(*MergeQueueStore).decode":                      {strictDoor, "Admit and its readback are strict because they rewrite and settle what they read; Entries is tolerant"},
	"internal/runstate/mergequeuegeneration.go:(*MergeQueueStore).decodeGenerations": {strictDoor, "RecordGeneration is strict because it rewrites what it reads; Generations and VerifiedGeneration are tolerant"},
	"internal/runstate/batchrecord.go:decodeBatchRecord":                             {strictDoor, "Save rewrites the whole record from what Load read, so Load is strict; the batch route is the record's only writer"},
	"internal/runstate/teambranchupdate.go:decodeTeamBranchUpdate":                   {strictDoor, "Save rewrites the whole record from what Load read, so Load is strict; the update worker is the record's only writer"},
	"internal/runstate/mergequeuelanding.go:(*MergeQueueStore).decodeLanding":        {strictDoor, "RecordLanding is strict because it extends what it reads; Landing is tolerant"},
	"internal/runstate/heavycheck.go:readHeavyCheckRecord":                           {strictDoor, "every change to the places is strict, under the record's lock, because it rewrites what it read; Record, which surfaces read, is tolerant"},
	"internal/runstate/heavycheckmeasure.go:readHeavyCheckMeasurements":              {strictDoor, "a launch's measurement is strict because it rewrites what it read, and is set aside rather than failing the check; Measurements, which surfaces read, is tolerant"},
	"internal/runstate/followup.go:(*FollowUpStore).decode":                          {strictDoor, "every change to a follow-up and the read back after it are strict, under the store's lock, because they rewrite what they read; Load and List, which only say what is kept, are tolerant"},

	// Reads that precede a write.
	"internal/runstate/workflowinstance.go:(*Store).LoadWorkflowInstance": {strictWriter, "an instance is only ever read to be advanced and saved back"},
	"internal/doccoverage/savedanswers.go:(Git).readSaved":                {strictWriter, "the saved Git answers are taken up and written back whole by the same reading; a file with a field this build does not know is in another format, which is passed over, asked of Git and rewritten rather than trusted (docs/decisions/kept-run-records-are-bounded-by-work-in-flight.md, rule 14)"},
	"internal/runstate/escalation.go:(*EscalationStore).read":             {strictWriter, "the escalation docket is claimed, advanced, and rewritten under its lease"},
	"internal/runstate/rerun.go:(*RerunStore).read":                       {strictWriter, "the rerun docket is claimed, settled, and withdrawn under its lease"},
	"internal/runstate/sweep.go:(*SweepStore).load":                       {strictWriter, "a recurring task's claim is read to be taken or released"},
	"internal/runstate/sidestream.go:(*SideStreamStore).Load":             {strictWriter, "a side stream is read to be answered and settled; its listing counts the per-agent bound"},
	"internal/runstate/trackermerge.go:readTrackerMergeHold":              {strictWriter, "a merge hold is read to be decided about, kept, or saved back, and a hold this build cannot read whole holds its item rather than releasing it, so it is refused rather than rewritten from part of it"},
	"internal/runstate/teamclaim.go:(*TeamClaimStore).Load":               {strictWriter, "a team claim is read under its item's lock to be taken, renewed, or released and saved back, so one this build cannot read whole is refused rather than rewritten from part of it"},
	"internal/runstate/sharedrecords.go:(*SharedRecordsStore).Load":       {strictWriter, "the record of what was last shared is read to be replaced by the next check, and one this build cannot read whole is refused rather than rewritten from part of it"},
	"internal/runstate/memory.go:(*MemoryStore).decodeTip":                {strictWriter, "a memory tip is read only by the write it numbers, under the agent's lock, and one that will not decode is rebuilt from the history rather than refused"},

	// Gates: a refusal the caller declines to proceed on and reports.
	"internal/pricing/rates.go:Parse":                                             {strictValidator, "rate data is compiled into the build and tested to read, and a field it does not know -- a misspelt price -- would otherwise be a counter silently priced at nothing"},
	"internal/runstate/hold.go:(*OperatorHoldStore).Held":                         {strictValidator, "a hold nobody can read is never spent through as though it were absent; the read model reports it as a problem and the sink reads it past"},
	"internal/runstate/intake.go:(*IntakeHoldStore).Held":                         {strictValidator, "an intake hold nobody can read is never taken for a clear one; the read model reports it and the sink reads it past"},
	"internal/runstate/releasecut.go:(*ReleaseCutStore).List":                     {strictWriter, "the release cuts are read by the cut that writes them back, and a record it could not read whole could lose an intent to push a tag"},
	"internal/runstate/provideroutage.go:(*ProviderOutageStore).Standing":         {strictValidator, "an outage nobody can read is never started through; the read model reports it and the sink reads it past"},
	"internal/runstate/launchsettingshold.go:(*LaunchSettingsHoldStore).Standing": {strictWriter, "a hold on developers nobody can read is never pulled through as though absent, and the same read precedes every write of the record"},
	"internal/runstate/divergedtarget.go:(*DivergedTargetStore).Standing":         {strictWriter, "a divergence nobody can read is never pulled through as though absent, and the same read precedes every write of the record"},
	"internal/runstate/conversation.go:(*ConversationStore).readHolder":           {strictValidator, "who is mid-turn with an agent is refused rather than guessed at from part of a record"},
	"internal/runstate/presence.go:readRunHolder":                                 {strictValidator, "the strict half is for a reading that acts on the stamp -- releasing a lease an earlier program left, releasing a developer slot -- which is refused rather than decided from part of a stamp; a reading for showing goes through the tolerant door"},
	"internal/runstate/humanact.go:readHumanAct":                                  {strictValidator, "a gate is passed only by an act the harness can read whole; one it cannot is refused where the gate is asked, so the gate holds and the refusal is named rather than read past"},
	"internal/runstate/stop.go:(*Store).StopRequested":                            {strictValidator, "a run acts on a stop request, and one it cannot read fails its step rather than being ignored"},
	"internal/runstate/release.go:(*Store).ReleasedWait":                          {strictValidator, "a run acts on the operator's release of a wait, and one it cannot read fails its step rather than being ignored"},
	"internal/runstate/outsidefile.go:(*Store).OutsideFileAttempt":                {strictValidator, "what is kept about a pinned record decides whether it is fetched and whether its stop was reported, and the read precedes the write that replaces it, so one this build cannot read whole is refused rather than rewritten from part of it"},
	"internal/runstate/documentwait.go:(*Store).documentWait":                     {strictValidator, "a waiting document is published from its record, so one this build cannot read whole is refused rather than published from part of it; the read model reports it"},
	"internal/runstate/passcursor.go:(*PassCursorStore).Load":                     {strictWriter, "an instance's cursor is read to be advanced and written back, and a cursor nobody can read must stop its passes rather than hand them nothing or everything"},
	"internal/runstate/needsdesignwake.go:(*NeedsDesignWakeStore).Load":           {strictWriter, "the record is read to be added to and written back, and one nobody can read must stop the architect's wake rather than wake her again for every labelled item"},
	"internal/runstate/goalreview.go:(*GoalReviewStore).Load":                     {strictWriter, "the record is read to be added to and written back, and one nobody can read must stop the daily review rather than go through every goal again or start a second review on a day that has one"},
	"internal/runstate/needsdesignlabelled.go:(*NeedsDesignLabelledStore).load":   {strictWriter, "the strict read is the writer's, which writes the record back; the surfaces that only show the wait read through Load, which reads past a field it does not know"},
	"internal/runstate/lanereport.go:(*LaneReportStore).decode":                   {strictWriter, "the writer numbers the next version from the history and writes it back; Current and History read through the tolerant door"},
	"internal/maystart/refusals.go:readRefusals":                                  {strictDoor, "Note is strict because it rewrites what it read; ReadRefusals, which the read model reads, is tolerant"},
	"internal/epicwake/store.go:Read":                                             {strictWriter, "every write replaces the whole record of epic events from what it read, and one nobody can read whole starts no pass and charges no cost rather than being taken for part of one"},
	"internal/epiccheck/epiccheck.go:(Checker).Check":                             {strictValidator, "a reviewer session's answer to the check of the whole epic is kept only where it is read whole, because the epic's delivery is written from it; one that will not read is the check's error and nothing is kept"},
	"internal/epicscope/epicscope.go:decode":                                      {strictWriter, "every act rewrites the whole file from what it read, and a record of named epics nobody can read whole starts nothing rather than being taken for part of one"},
	"internal/epicscope/documents.go:decodeAnswers":                               {strictWriter, "each line is added only after the whole record of answers is read and checked with it, and a record nobody can read whole starts nothing rather than a document being taken as kept or let land on part of it"},
	"internal/runstate/memory.go:decodeMemoryRevision":                            {strictValidator, "a revision that will not decode is reported as a problem against its line, and the lines beside it are read"},
	"internal/readmodel/attention.go:(*Attention).UnmarshalJSON":                  {strictValidator, "no stored record is read through it; it holds the dashboard's fixtures and scripted readers to the shape"},

	// An agent's reply, held to exactly what it was asked to write: the block
	// was written seconds ago by a role this build instructed, and the refusal
	// reaches the turn as an error naming the block.
	"internal/amendment/amendment.go:Decode":                 {strictValidator, "an amendment block in an agent's reply"},
	"internal/intake/reader.go:ParseReply":                   {strictValidator, "the message reader's one decision block; a field it was not asked for makes the reply unreadable, which is asked once more and then becomes the harness's own question"},
	"internal/artifact/write.go:decodeWriteDocument":         {strictValidator, "a document-write block in an owning role's conversation reply"},
	"internal/chat/concern.go:decodeConcerns":                {strictValidator, "a concern block in a conversation reply"},
	"internal/chat/intervention.go:extractIntervention":      {strictValidator, "an intervention block in a conversation reply"},
	"internal/chat/lanereport.go:decodeLaneReport":           {strictValidator, "a lane report block in a program manager's reply"},
	"internal/chat/memory.go:decodeMemoryWrites":             {strictValidator, "a memory block in a conversation reply"},
	"internal/chat/restart.go:decodeRestart":                 {strictValidator, "a restart block in a conversation reply"},
	"internal/chat/landeddefect.go:decodeLandedDefect":       {strictValidator, "a block recording a defect after landing in a conversation reply"},
	"internal/chat/configwrite.go:decodeConfigWrite":         {strictValidator, "a configuration write block in the development manager's reply; a field it does not know is refused to her before anything is checked"},
	"internal/chat/readmodelquery.go:decodeReadModelAsk":     {strictValidator, "a read-model query block in a program manager's reply; a field it does not know is refused to the role with the queries there are"},
	"internal/chat/stopcause.go:decodeStopCauses":            {strictValidator, "a stop causes block in a program manager's reply"},
	"internal/chat/forgesettings.go:extractForgeSettingsAsk": {strictValidator, "a block asking for the repository's settings on the forge in a management role's reply; a field it does not know is refused to the role with the shape the block takes"},
	"internal/chat/passrequest.go:decodePassRequest":         {strictValidator, "a pass request block in a conversation reply"},
	"internal/chat/proposal.go:decodeProposals":              {strictValidator, "a proposal block in a conversation reply"},
	"internal/chat/tracker.go:decodeTrackerBlock":            {strictValidator, "a tracker-action block in a conversation reply; a field no block carries refuses the block whole"},
	"internal/chat/tracker.go:decodeOneTrackerAction":        {strictValidator, "one action of a tracker block in a conversation reply; a field it does not know refuses that action alone, handed back with its reason"},
	"internal/evaluation/evaluation.go:Decode":               {strictValidator, "an evaluation block in an agent's reply"},
	"internal/exchange/exchange.go:Decode":                   {strictValidator, "an ask block in an agent's reply"},
	"internal/landing/landing.go:Decode":                     {strictValidator, "a landing claim in a developer's reply"},
	"internal/logread/logread.go:Decode":                     {strictValidator, "a log-read request block in an agent's reply; stored log content is read tolerantly"},
	"internal/mcpcall/describe.go:Decode":                    {strictValidator, "an MCP call block in an agent's reply; refusing it is handed back to the role in the same message"},
	"internal/health/health.go:Decode":                       {strictValidator, "a health.observe or health.follow request block in an agent's reply; the records an observation reads are read through the stores' tolerant doors"},
	"internal/runinspect/runinspect.go:Decode":               {strictValidator, "a run.inspect or run.verify request block in an agent's reply; the run records it names are read through the store's tolerant Read"},
	"internal/runrecover/runrecover.go:Decode":               {strictValidator, "a run.recover request block in an agent's reply; the run it acts on is read strictly under its lease by the store, because it is written back"},
	"internal/report/report.go:DecodeKeeping":                {strictValidator, "a report block in an agent's reply"},
	"internal/repositoryread/repositoryread.go:Decode":       {strictValidator, "a repository-read block in an agent's reply"},
	"internal/repositoryask/repositoryask.go:Decode":         {strictValidator, "a reading helper block in an agent's reply"},
	"internal/research/research.go:Decode":                   {strictValidator, "a research block in an agent's reply"},
	"internal/selfcheck/selfcheck.go:Decode":                 {strictValidator, "a verification block in a developer's reply"},
	"internal/sidestream/contract.go:decodeSide":             {strictValidator, "a side-stream block in an agent's reply"},
	"internal/dashboard/acts.go:(*Server).serveAct":          {strictValidator, "an act the dashboard page sent; one carrying a field this build does not take is refused with the reason, so nothing is decided from part of what a person pressed"},
	"internal/sweep/sweep.go:Decode":                         {strictValidator, "a sweep block in a role's reply"},

	// Tests holding a document to its schema.
	"internal/backend/declarative_test.go:TestADeclaredDialectCannotStateAWait":                         {strictValidator, "a test holding a declared dialect to its schema"},
	"internal/cli/skill_repository_test.go:TestTheSetupSkillExampleIsAReportThisBuildCouldHaveProduced": {strictValidator, "a test holding the skill's example to the report schema"},
	"internal/dashboard/page_test.go:strict":                                                            {strictValidator, "a test holding the dashboard's documents to their schema"},
}

func TestEveryStrictDecodeIsAWriterOrAValidator(t *testing.T) {
	found := map[string]token.Position{}
	fileSet := token.NewFileSet()
	for _, tree := range strictTrees {
		err := filepath.WalkDir(tree, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			parsed, err := parser.ParseFile(fileSet, path, nil, 0)
			if err != nil {
				return err
			}
			relative := strings.TrimPrefix(filepath.ToSlash(path), "../../")
			for _, declaration := range parsed.Decls {
				function, ok := declaration.(*ast.FuncDecl)
				if !ok || function.Body == nil {
					continue
				}
				ast.Inspect(function.Body, func(node ast.Node) bool {
					call, ok := node.(*ast.CallExpr)
					if !ok || !refusesUnknownFields(call) {
						return true
					}
					key := relative + ":" + functionName(function)
					if _, seen := found[key]; !seen {
						found[key] = fileSet.Position(call.Pos())
					}
					return true
				})
			}
			return nil
		})
		if err != nil {
			t.Fatalf("sweep %s: %v", tree, err)
		}
	}

	var unlisted []string
	for key, at := range found {
		if _, listed := strictSites[key]; !listed {
			unlisted = append(unlisted, key+" (at "+at.String()+")")
		}
	}
	sort.Strings(unlisted)
	for _, key := range unlisted {
		t.Errorf("%s refuses a record for a field it does not know and is not in the audit. If it only reads a record to say what it holds, read it through the tolerant door (decodeTolerating, or a store's Read) instead; if the read precedes a write, or the refusal is a visible failure somebody is owed, list it here with which and why.", key)
	}
	var stale []string
	for key := range strictSites {
		if _, present := found[key]; !present {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		t.Errorf("%s is in the audit and no longer refuses anything; take it out of the table", key)
	}
	for key, site := range strictSites {
		switch site.class {
		case strictDoor, strictWriter, strictValidator:
		default:
			t.Errorf("%s is listed as %q, which is none of the classes a strict read can be right in", key, site.class)
		}
		if strings.TrimSpace(site.why) == "" {
			t.Errorf("%s is listed without saying why it is strict", key)
		}
	}
}

// refusesUnknownFields reports a call that makes a decode refuse a field it does
// not know: DisallowUnknownFields on any receiver, or the strict door here.
func refusesUnknownFields(call *ast.CallExpr) bool {
	switch fun := call.Fun.(type) {
	case *ast.SelectorExpr:
		return fun.Sel.Name == "DisallowUnknownFields" || fun.Sel.Name == "decodeStrictly"
	case *ast.Ident:
		return fun.Name == "decodeStrictly"
	}
	return false
}

// functionName names a declaration the way the table does: a method by its
// receiver type, pointer included, and a function by its name.
func functionName(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return function.Name.Name
	}
	receiver := function.Recv.List[0].Type
	pointer := ""
	if star, ok := receiver.(*ast.StarExpr); ok {
		pointer = "*"
		receiver = star.X
	}
	if index, ok := receiver.(*ast.IndexExpr); ok {
		receiver = index.X
	}
	name := "?"
	if ident, ok := receiver.(*ast.Ident); ok {
		name = ident.Name
	}
	return "(" + pointer + name + ")." + function.Name.Name
}
