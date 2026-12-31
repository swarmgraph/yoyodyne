package cli

// The scheduled document pass (internal/doccheck, upkeep.go) as the supervisor
// hosts it, and the week's budget for document upkeep that it and the quick
// check after each landing spend against.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// upkeepBudget reads the week's budget for document upkeep from the spend log,
// in the week the weekly cost figures count.
func upkeepBudget(spend *runstate.SpendStore, documents config.Documents) func() (doccheck.Budget, error) {
	return func() (doccheck.Budget, error) {
		if spend == nil {
			return doccheck.Budget{}, errors.New("no spend log is open to count document upkeep against")
		}
		now, zone := time.Now(), readmodel.DeliveryZone()
		log, err := spend.ReadSince(doccheck.BudgetReadsFrom(now, zone))
		if err != nil {
			return doccheck.Budget{}, fmt.Errorf("read the spend log: %w", err)
		}
		return doccheck.WeekBudgetOf(log, documents.UpkeepWeeklyBudget, now, zone), nil
	}
}

// statusUpkeepBudget is upkeepBudget for a reader with only the configuration,
// such as `yoyo status`.
func statusUpkeepBudget(resolved config.Resolved) func() (doccheck.Budget, error) {
	return func() (doccheck.Budget, error) {
		stateRoot, err := productStateRoot(resolved)
		if err != nil {
			return doccheck.Budget{}, err
		}
		spend, err := runstate.NewSpendStore(stateRoot, resolved.Config.Product.ID)
		if err != nil {
			return doccheck.Budget{}, err
		}
		return upkeepBudget(spend, resolved.Config.Documents)()
	}
}

// documentUpkeep is the resident that makes the scheduled document pass once a
// day, or false for a supervisor with no process runner.
func (p *product) documentUpkeep(log func(format string, args ...any)) (*doccheck.PassWatch, bool) {
	if p.runner == nil {
		return nil, false
	}
	configPath := p.resolved.Path
	record, err := doccheck.NewRecord(p.stateRoot, p.resolved.Config.Product.ID)
	if err != nil {
		return nil, false
	}
	moving, err := runstate.NewMovingStore(p.stateRoot)
	if err != nil {
		return nil, false
	}
	runs, err := runstate.NewStore(p.stateRoot, p.resolved.Config.Product.ID)
	if err != nil {
		return nil, false
	}
	return &doccheck.PassWatch{
		Record: record,
		Moving: moving,
		Pause:  p.operatorPause(),
		Runs:   runs.Read,
		Pass:   func() (doccheck.UpkeepPass, error) { return documentUpkeepPass(configPath) },
		Log:    log,
	}, true
}

// documentUpkeepPass builds the pass from the configuration and documents as
// they are now. It runs on the standard model of the architect's provider, the
// one execution.model_kinds names cheaper, never the strongest; a provider that
// names none makes no pass.
func documentUpkeepPass(configPath string) (doccheck.UpkeepPass, error) {
	parts, err := buildComponents(configPath)
	if err != nil {
		return doccheck.UpkeepPass{}, err
	}
	cfg := parts.config
	name := agentNameForRole(cfg, domain.RoleArchitect)
	architect, ok := cfg.Agents[name]
	if !ok {
		return doccheck.UpkeepPass{}, errors.New("no agent is configured for the architect, whose provider the document pass runs on")
	}
	model, named := cfg.Execution.ModelOfKind(architect.Backend, config.ModelKindCheaper)
	if !named {
		return doccheck.UpkeepPass{}, fmt.Errorf("the architect's provider %s names no cheaper model in execution.model_kinds, so no document pass is made", architect.Backend)
	}
	account, err := cfg.AgentAccountEndpoint(parts.stateRoot, name)
	if err != nil {
		return doccheck.UpkeepPass{}, err
	}
	record, err := doccheck.NewRecord(parts.stateRoot, cfg.Product.ID)
	if err != nil {
		return doccheck.UpkeepPass{}, err
	}
	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		return doccheck.UpkeepPass{}, err
	}
	return doccheck.UpkeepPass{
		Git:       loaded.git,
		Documents: func() ([]doccoverage.Document, error) { return loaded.documents, nil },
		Asker:     documentAsker{parts: parts, agent: name, model: model, account: account, backend: architect.Backend},
		Writer:    upkeepConversation{configPath: configPath, agent: name, model: model, stateRoot: parts.stateRoot, productID: cfg.Product.ID},
		Work:      buildingWork(configPath, loaded.git),
		Pause:     operatorPause(parts.holds),
		Record:    record,
		Budget:    upkeepBudget(parts.spend, cfg.Documents),
		MayStart:  documentCheckMayStart(parts),
		Scope:     documentCheckScope(parts),
		Headers:   headerLander{pipeline: pipelineFrom(parts), runs: headerHandbacks(parts), decider: documentDecider(parts), moving: movingFrom(parts.moving)},
		ReportRefused: func(refused doccheck.RefusedWrite) error {
			if parts.reports == nil {
				return errors.New("no record of reports is open")
			}
			reported, err := refusedUpkeepReport(refused, cfg.Product.ID, string(cfg.Product.RepositoryID), time.Now())
			if err != nil {
				return err
			}
			return parts.reports.Append(reported)
		},
	}, nil
}

// refusedUpkeepRun opens the run identifier of the report filed when epic mode
// refuses a revision the scheduled document pass asked for; the check the
// turn was recorded as follows it.
const refusedUpkeepRun = "document-upkeep-refused:"

// refusedUpkeepReport tells the architect that epic mode refused a revision
// the scheduled pass asked for, which is a fault in how the pass chose the
// document (design-document-upkeep.md, section 7): it names the document, the
// epics or members the pass chose it for, and the refusal's own words, which
// come last and are what is cut where the whole would not fit.
func refusedUpkeepReport(refused doccheck.RefusedWrite, product domain.ProductID, repository string, at time.Time) (report.Report, error) {
	chosen := "no open epic or member, which the pass should never start a turn for"
	if len(refused.ChosenFor) > 0 {
		chosen = strings.Join(refused.ChosenFor, " and ")
	}
	message := fmt.Sprintf("The scheduled document pass chose %s (%s, %s) as inside the open epics for %s, and started a writing turn on it, but epic mode refused the revision that turn wrote. "+
		"The pass decides which documents are inside by the same test the refusal applies, so this is a fault in how it chose the document. "+
		"The document stays due and gets no other turn until the code it covers changes. What epic mode said: %s",
		refused.Document.ID, oneline.Fold(refused.Document.Title, 120), refused.Document.Path, chosen, refused.Refusal)
	id, err := report.NewID()
	if err != nil {
		return report.Report{}, err
	}
	return report.Report{
		SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter, RunID: refusedUpkeepRun + refused.Check.ID,
		Build: buildinfo.Commit(), ProductID: product, RepositoryID: repository,
		Severity: report.SeverityWarning, For: domain.RoleArchitect,
		Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: at.UTC(),
	}, nil
}

// UpkeepConversationName is the name the architect's conversation kept for
// document upkeep is stored and held under, beside her ordinary conversation:
// the conversation store keys a conversation by this name, so the two have
// their own record, their own count of waiting documents and of returned runs,
// and their own hold, and neither waits for the other.
func UpkeepConversationName(architect string) string { return architect + "-document-upkeep" }

// upkeepConversation is the architect's document upkeep conversation as the
// scheduled pass and yoyo document update write through it
// (doccheck.Writer). Each document is one fresh turn, on the cheaper model of
// her provider, charged as document upkeep, that may write one document and
// has no tools beyond the repository reads every conversation of hers has.
type upkeepConversation struct {
	configPath string
	agent      string
	model      string
	stateRoot  string
	productID  domain.ProductID
	stderr     io.Writer
}

func (c upkeepConversation) identity() runstate.ConversationIdentity {
	return runstate.ConversationIdentity{Agent: UpkeepConversationName(c.agent), Role: domain.RoleArchitect}
}

// Room reads the conversation's record, which a conversation never opened
// has not got, leaving every place free.
func (c upkeepConversation) Room() (int, map[string]bool, error) {
	return upkeepRoom(c.stateRoot, c.productID, c.identity())
}

func upkeepRoom(stateRoot string, productID domain.ProductID, identity runstate.ConversationIdentity) (int, map[string]bool, error) {
	store, err := runstate.NewConversationStore(stateRoot, productID)
	if err != nil {
		return 0, nil, err
	}
	conversation, err := store.Read(identity)
	if errors.Is(err, runstate.ErrNoConversation) {
		return runstate.MaxPendingWrites, map[string]bool{}, nil
	}
	if err != nil {
		return 0, nil, err
	}
	waiting := map[string]bool{}
	for _, write := range conversation.PendingWrites {
		if !write.Held() {
			waiting[strings.TrimSpace(write.Artifact)] = true
		}
	}
	return runstate.MaxPendingWrites - runstate.WaitingDocuments(conversation.PendingWrites), waiting, nil
}

// Write takes one fresh turn on one document. The conversation is waited for
// rather than refused while another turn of it is under way, under ctx.
func (c upkeepConversation) Write(ctx context.Context, permit budget.Permission, request doccheck.WriteRequest) (doccheck.Written, error) {
	if !permit.Granted() {
		return doccheck.Written{}, errors.New("nothing permitted this turn")
	}
	stderr := c.stderr
	if stderr == nil {
		stderr = io.Discard
	}
	prepared, err := prepareChat(ctx, domain.RoleArchitect, c.agent, c.configPath, stderr)
	if err != nil {
		return doccheck.Written{}, err
	}
	if err := prepared.onModel(c.model); err != nil {
		return doccheck.Written{}, err
	}
	prepared.identity = c.identity()
	prepared.spendPhase = runstate.SpendPhaseDocumentUpkeep
	prepared.writesPerMessage = 1
	hold, err := prepared.claim(ctx, true, stderr)
	if err != nil {
		return doccheck.Written{}, err
	}
	defer hold.Release()
	session, err := prepared.open(ctx, hold, false, false, stderr)
	if err != nil {
		return doccheck.Written{}, err
	}
	// Each document is a turn of its own, in a provider session of its own;
	// the conversation's record, and its waiting documents, carry on.
	session.ForPass(doccheck.PassName + " on " + request.Document.ID)
	if request.ForPerson {
		// yoyo document update: a person's own command, which epic mode never
		// refuses, for this one document only.
		session.ForPersonsCommand(request.Document.ID)
	}
	before := session.Turns()
	reply, sendErr := session.Send(ctx, upkeepMessage(request))
	endErr := session.EndPass()
	evidence := session.Evidence()
	written := doccheck.Written{
		ConversationID: evidence.ConversationID,
		Model:          servingModel(evidence),
		CostUSD:        session.TurnCostUSD(),
		CostKnown:      true,
	}
	if sendErr != nil {
		return written, errors.Join(sendErr, upkeepLimitClosed(sendErr), endErr)
	}
	for _, write := range session.WrittenAfter(before) {
		if strings.TrimSpace(write.Write.ID) == request.Document.ID {
			written.WriteID = write.ID
			break
		}
	}
	written.StillTrue, written.Reason = readUpkeepReply(reply.Text)
	if len(request.Contradictions) > 0 {
		readUpkeepContradictionReply(&written, reply.Text)
	}
	if written.StillTrue && written.WriteID == "" {
		written.Built = readUpkeepBuilt(reply.Text)
	}
	if written.WriteID == "" && len(reply.DocumentRefusals) > 0 {
		written.Reason = strings.Join(reply.DocumentRefusals, " ")
	}
	if written.WriteID == "" && len(reply.EpicRefusals) > 0 {
		written.EpicRefusal = reply.EpicRefusals[len(reply.EpicRefusals)-1]
	}
	return written, endErr
}

// upkeepLimitClosed is the refusal the pass stops at (doccheck.UsageLimitClosed)
// where the provider declined the turn because a usage limit is closed, and nil
// for every other failure.
func upkeepLimitClosed(err error) error {
	var refused *chat.CapacityRefusal
	if !errors.As(err, &refused) {
		return nil
	}
	return &doccheck.UsageLimitClosed{Kind: refused.Limit.Kind, ResetsAt: refused.Limit.ResetsAt}
}

// upkeepStillTrue opens the line a writing turn answers with where it finds
// the document true after all.
const upkeepStillTrue = "still true:"

// readUpkeepReply says whether the turn found the document still true, and
// what it said: the line after upkeepStillTrue, or the start of its prose.
func readUpkeepReply(text string) (bool, string) {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), upkeepStillTrue) {
			return true, strings.TrimSpace(trimmed[len(upkeepStillTrue):])
		}
	}
	prose := strings.TrimSpace(text)
	if cut := strings.Index(prose, "```"); cut >= 0 {
		prose = strings.TrimSpace(prose[:cut])
	}
	if len(prose) > 600 {
		prose = prose[:600] + "..."
	}
	return false, prose
}

// upkeepAgree and upkeepOtherWrong open the two lines a writing turn on a
// contradicted document answers with where it writes no revision: the two
// passages do not really disagree, or this document is right and the one it
// contradicts is wrong. Agreeing has words of its own, apart from
// upkeepStillTrue, because still true is also what a turn says that finds
// only its own document right.
const (
	upkeepAgree      = "they agree:"
	upkeepOtherWrong = "the other is wrong:"
)

// readUpkeepContradictionAnswer is the turn's first answer to the
// contradiction, upkeepAgree, upkeepOtherWrong or upkeepStillTrue, and the
// words after it; empty where it gave none of the three. Only the first is
// taken, so a turn that says still true and then the other is wrong is
// answered by its still true.
func readUpkeepContradictionAnswer(text string) (answer, why string) {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		for _, prefix := range []string{upkeepAgree, upkeepOtherWrong, upkeepStillTrue} {
			if strings.HasPrefix(lower, prefix) {
				return prefix, strings.TrimSpace(trimmed[len(prefix):])
			}
		}
	}
	return "", ""
}

// readUpkeepContradictionReply reads a contradicted turn's answer into
// written, over what readUpkeepReply read. Still true alone stays still true
// and nothing more: it says this document is right, not that the two agree,
// so it settles no contradiction (doccheck.Written.Agree).
func readUpkeepContradictionReply(written *doccheck.Written, text string) {
	switch answer, why := readUpkeepContradictionAnswer(text); answer {
	case upkeepAgree:
		written.StillTrue, written.Agree, written.Reason = true, true, why
	case upkeepOtherWrong:
		written.StillTrue, written.OtherWrong, written.Reason = false, true, why
	}
}

// upkeepContradictionLine tells a turn taken because the document contradicts
// another what each of its answers does (doccheck.WriteRequest.Contradictions).
func upkeepContradictionLine(request doccheck.WriteRequest) string {
	if len(request.Contradictions) == 0 {
		return ""
	}
	others := make([]string, 0, len(request.Contradictions))
	for _, contradiction := range request.Contradictions {
		others = append(others, contradiction.Upper)
	}
	return fmt.Sprintf("# The contradiction\n\nThis turn is taken because the document contradicts %s, as quoted above. Give one of these three answers. Where this document is wrong, write the revision that brings it into line. Where the two passages do not really disagree, write no document and say so on a line of its own beginning \"They agree:\" with why; the contradiction is then settled. Where this document is right and the other is the one that is wrong, write no document and say so on a line of its own beginning \"The other is wrong:\" with what is wrong in it; the other document is then marked as needing an update, with your reason, and this one leaves the list. A line beginning \"Still true:\" answers none of these: it says only that this document is right, so the contradiction stays and is left for the architect. If you find this document right, say which of the last two answers is true.\n\n", strings.Join(others, ", "))
}

// upkeepBuilt opens the line a writing turn gives the built value on where it
// finds a document whose header does not say whether it is built still true.
const upkeepBuilt = "built:"

// readUpkeepBuilt is the value on the turn's upkeepBuilt line, lower-cased,
// and empty where it gave none.
func readUpkeepBuilt(text string) string {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), upkeepBuilt) {
			return strings.ToLower(strings.TrimSpace(trimmed[len(upkeepBuilt):]))
		}
	}
	return ""
}

// upkeepBuiltLine tells the turn, for a document whose header does not say
// whether it is built, to say so in the revision it writes, or on a line of
// its own where it writes none (docs/designs/documents-pass.md, decision 3).
func upkeepBuiltLine(request doccheck.WriteRequest) string {
	if !request.Document.BuiltMissing() {
		return ""
	}
	return "# Built\n\nIts header does not say how much of what it describes the code does. Set \"built\" in the revision you write: \"proposed\", \"partly built\" or \"built\". If you find it still true and write no document, add a line of its own beginning \"Built:\" with one of those three values, and the harness writes it into the header.\n\n"
}

// upkeepMessage is the turn's message, composed here; the document and the
// change are handed to the architect as what to read, not as instructions.
func upkeepMessage(request doccheck.WriteRequest) string {
	if request.Part != nil {
		return upkeepPartMessage(request)
	}
	document := request.Document
	var out strings.Builder
	fmt.Fprintf(&out, `Document upkeep: %s (%s, %s).

This turn is kept for one document. It was found untrue of the code it covers at commit %s: %s

Revise it so it is true of that code, by writing one revision of this document, and no other, in your ordinary document block. A second document written in this turn is refused. You may ask to read repository paths as you do in your other conversation; you have no other tools. Change what is false, and leave the rest as it stands.

If, having read the code, you find the document is still true, write no document, and say so on a line of its own beginning "Still true:" with why. If you cannot settle it from the code, write no document and say what you found: it stays on the list of documents due, for your next pass.

# The document, whole

%s%s

`, document.ID, document.Title, document.Path, request.Head, request.Finding, upkeepSizeLine(request.Text), request.Text)
	upkeepMessageTail(&out, request)
	return out.String()
}

// upkeepPartMessage is the turn's message for a document too large to hand
// whole (doccheck.WritePart): it is handed the part the check found untrue
// and asked for one revision naming one section of it, which replaces that
// section alone (artifact.ReplaceSection).
func upkeepPartMessage(request doccheck.WriteRequest) string {
	document, part := request.Document, request.Part
	var out strings.Builder
	fmt.Fprintf(&out, `Document upkeep: %s (%s, %s).

This turn is kept for one document. It was found untrue of the code it covers at commit %s: %s

The document is %d KiB, more than a turn is handed whole, so you are handed the part of it that was found untrue: part %d of %d, %s. Revise it by writing one revision of this document, and no other, in your ordinary document block, that names one section: put the heading, exactly as the document writes it and without its '#' marks, in "section", and the new text under it in "body". The heading stays, and everything under it up to the next heading at its level or above, its subsections included, is replaced; the rest of the document stays as it is. Name one of these headings, whose whole section is in the part below: %s. One section is revised in a turn; if another section is untrue too, it is found and revised once this revision lands. You may ask to read repository paths as you do in your other conversation; you have no other tools. Change what is false, and leave the rest as it stands.

If, having read the code, you find the document is still true, write no document, and say so on a line of its own beginning "Still true:" with why. If you cannot settle it from the code, write no document and say what you found: it stays on the list of documents due, for your next pass.

# The part of the document found untrue

%s%s

`, document.ID, document.Title, document.Path, request.Head, request.Finding, len(request.Text)>>10, part.Index, part.Count, upkeepPartSpan(part), upkeepHeadings(part.Sections), upkeepSizeLine(request.Text), part.Text)
	upkeepMessageTail(&out, request)
	return out.String()
}

// upkeepMessageTail is what every turn's message ends with: the built line,
// the epic line, and the change to the code the document covers.
func upkeepMessageTail(out *strings.Builder, request doccheck.WriteRequest) {
	out.WriteString(upkeepContradictionLine(request))
	out.WriteString(upkeepReadingLine(request))
	out.WriteString(upkeepBuiltLine(request))
	out.WriteString(upkeepEpicLine(request))
	fmt.Fprintf(out, "# The change to the code it covers (%s), since it was last checked\n\n", strings.Join(request.Document.Covers, ", "))
	if strings.TrimSpace(request.Change) == "" {
		out.WriteString("(nothing)\n")
	}
	out.WriteString(request.Change)
}

// upkeepReadingLine tells the turn what the reading of the code made just
// before it found of how much is built (doccheck.WriteRequest.Reading).
func upkeepReadingLine(request doccheck.WriteRequest) string {
	read := request.Reading
	if read == nil {
		return ""
	}
	var out strings.Builder
	fmt.Fprintf(&out, "# How much of it is built\n\nThe code was read for this at commit %s. ", read.Commit)
	if read.Built != "" {
		fmt.Fprintf(&out, "The answer: %s.", read.Built)
	} else {
		fmt.Fprintf(&out, "No answer was given: %s.", strings.TrimSuffix(read.Reason, "."))
	}
	if read.NotBuilt != "" {
		out.WriteString(" What is not built: " + read.NotBuilt)
	}
	if read.Untrue != "" {
		out.WriteString(" What the document says of it that is false: " + read.Untrue)
	}
	out.WriteString(" If you write a revision, set \"built\" to what is true.\n\n")
	return out.String()
}

// upkeepPartSpan names the headings a part begins and ends with.
func upkeepPartSpan(part *doccheck.WritePart) string {
	name := func(heading string) string {
		if heading == "" {
			return "the text above its first heading"
		}
		return `"` + heading + `"`
	}
	if part.First == part.Last {
		return "the section " + name(part.First)
	}
	return "from " + name(part.First) + " to " + name(part.Last)
}

// upkeepHeadings lists headings, each quoted.
func upkeepHeadings(headings []string) string {
	quoted := make([]string, 0, len(headings))
	for _, heading := range headings {
		quoted = append(quoted, `"`+heading+`"`)
	}
	return strings.Join(quoted, ", ")
}

// upkeepSizeLine is the line the document is handed with: its level, its size
// against its level's limit, the room left and the chain above it, with "split
// rather than add" where less than a tenth is left (artifact.Size), followed by
// a blank line; empty for a document whose header cannot be read.
func upkeepSizeLine(text string) string {
	if line := artifact.DocumentSizeLine(text); line != "" {
		return line + "\n\n"
	}
	return ""
}

// upkeepEpicLine tells the turn, while epic mode is on, what keeps its
// document inside the open epics, so the revision it writes is not refused:
// the items to name in "answers", or that the covers the document keeps already
// reach a member's code. A turn a person's own command asked for is told
// instead that epic mode does not refuse its revision. It is otherwise empty
// while epic mode is off.
func upkeepEpicLine(request doccheck.WriteRequest) string {
	if request.ForPerson {
		return "# Asked for by a person\n\nA person asked for this revision with yoyo document update. Epic mode, if it is on, does not refuse or hold it, so it needs no open epic or member named in \"answers\" to land.\n\n"
	}
	if names := request.Names(); len(names) > 0 {
		return fmt.Sprintf("# Epic mode\n\nEpic mode is on, and this document is inside the open epics because it answers %s. Put %s in \"answers\" in the revision you write, or the revision is refused.\n\n",
			strings.Join(names, " and "), strings.Join(names, " and "))
	}
	if covered := request.Inside.Covered; len(covered) > 0 {
		return fmt.Sprintf("# Epic mode\n\nEpic mode is on, and this document is inside the open epics because the code it covers is code %s changes. Leave \"covers\" out of the revision, or keep that code in it, or the revision is refused.\n\n",
			strings.Join(covered, " and "))
	}
	return ""
}

// upkeepRoomFor is the free places for waiting documents in the architect's
// document upkeep conversation, for yoyo status; false where there is no
// architect to have one.
func upkeepRoomFor(resolved config.Resolved) func() (int, error) {
	return func() (int, error) {
		stateRoot, err := productStateRoot(resolved)
		if err != nil {
			return 0, err
		}
		architect := agentNameForRole(resolved.Config, domain.RoleArchitect)
		free, _, err := upkeepRoom(stateRoot, resolved.Config.Product.ID, runstate.ConversationIdentity{Agent: UpkeepConversationName(architect), Role: domain.RoleArchitect})
		return free, err
	}
}

// documentUpdate is yoyo document update: one turn of the architect's
// document upkeep conversation on the one document named.
func documentUpdate(ctx context.Context, configPath, name string, stdout, stderr io.Writer) int {
	pass, err := documentUpkeepPass(configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if writer, ok := pass.Writer.(upkeepConversation); ok {
		writer.stderr = stderr
		pass.Writer = writer
	}
	check, err := pass.UpdateOne(ctx, name)
	if err != nil {
		fmt.Fprintf(stderr, "yoyo: %s was not revised: %v\n", name, err)
		return 1
	}
	fmt.Fprintf(stdout, "%s: %s\n", check.DocumentID, check.Reason)
	return 0
}

// headerLander is the weekly header landing as the scheduled pass reaches it:
// the pipeline lands it, and the run store reads back how its run ended.
type headerLander struct {
	pipeline orchestrator.Pipeline
	runs     orchestrator.HeaderHandbacks
	// decider retires a stopped landing through the same steps
	// as the development manager's retirement.
	decider orchestrator.DocumentDecider
	// moving is read before the landing's run is started or continued, because
	// a pass already going as the move to the new home begins may reach this
	// step after it has. The landing then waits, as it does for a free document
	// landing, and the next pass of the week tries again.
	moving movingRecords
}

func (l headerLander) LandDocumentHeaders(ctx context.Context, landing runstate.HeaderLanding) (runstate.State, bool, error) {
	if l.moving != nil {
		if _, underway, err := l.moving.Underway(); err != nil {
			return runstate.State{}, false, fmt.Errorf("the weekly header landing was not started: %w", err)
		} else if underway {
			return runstate.State{}, false, nil
		}
	}
	return l.pipeline.LandDocumentHeaders(ctx, landing)
}

func (l headerLander) HeaderLandingNotMade() string { return l.pipeline.HeaderLandingNotMade() }

func (l headerLander) HeaderRun(ctx context.Context, runID string) (runstate.State, error) {
	if l.runs.Runs == nil {
		return runstate.State{}, fs.ErrNotExist
	}
	return l.runs.Read(ctx, runID)
}

// headerHandbacks reads a landing's run as the merge queue left it. A project
// with no queue record is kept as no reader rather than as an interface
// holding nil.
func headerHandbacks(parts components) orchestrator.HeaderHandbacks {
	handbacks := orchestrator.HeaderHandbacks{Runs: parts.store}
	if parts.mergeQueues != nil {
		handbacks.Queue = parts.mergeQueues
	}
	return handbacks
}

func (l headerLander) RetireHeaderLanding(ctx context.Context, runID string, week time.Time) (string, error) {
	return l.decider.RetireDocument(ctx, runID, runstate.DocumentDecision{
		Reason:    fmt.Sprintf("a weekly header landing's run is never run again, and the next landing, for the week of %s, works its header moves out afresh", week.Format("January 2, 2006")),
		DecidedBy: fmt.Sprintf("the harness, as the next header landing, for the week of %s, was worked out", week.Format("January 2, 2006")),
	})
}
