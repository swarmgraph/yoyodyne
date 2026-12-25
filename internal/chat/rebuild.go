package chat

// Continuing a conversation on a provider that has never held it.
//
// Every turn but the first resumes a provider session, and that is the whole of
// why a later turn's prompt carries so little: the session already holds the
// briefing, the operator's earlier messages, and everything the role has said
// back. It is an accelerator the harness does not own — the session belongs to
// the provider, expires on its clock, and means nothing to any other provider —
// so the moment a turn is served somewhere else there is nothing to resume and
// the context has to come from the record the harness does own.
//
// So a crossing rebuilds. The prompt the second provider is handed is assembled
// from the conversation's durable state — the picture it is working from, and
// the account of what has been said that its event log holds — with the turn's
// own prompt after it and no session identifier anywhere. That is the
// durable-state guarantee doing the work it exists for: a conversation whose
// provider becomes unavailable carries on, and what carries it is the record
// rather than somebody else's session.
//
// What the rebuild can say is bounded by what the record holds, and it says so
// rather than implying otherwise. The event log carries both sides of the
// exchange — what the operator said, recorded by the harness before each turn,
// and what the role answered, recorded by the provider as it wrote — so the
// reconstruction replays them in order, each side named. A conversation begun
// before the operator's side was kept has replies with no message before them,
// and the framing says what that absence means. A role that is told which it is
// reading can say it is missing something; one that is handed a gap dressed as a
// transcript will fill it in.

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/contextbundle"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/modelfailover"
)

// maxRebuiltContextBytes bounds what a rebuild puts in front of the turn's own
// prompt. It is a fraction of MaxTurnInputBytes rather than the whole of it,
// because the turn still has to fit beside it: a rebuild that filled the budget
// would produce a turn refused for its own size, which is the substitution
// failing in a way that reads as the operator's message being too long. It is
// spent on what has been said, oldest dropped first, and a turn whose fresh
// session is refused on a rebuild this size is rebuilt once on half of it; see
// shrinkRebuild.
const maxRebuiltContextBytes = 256 << 10

// maxRebuiltMessages bounds how many recorded messages, either side's, the
// rebuild carries. The most recent are the ones a continuation needs, and a
// conversation somebody has held for days is one whose earliest turns are further
// from what is being said now than the budget above is worth spending on. A turn
// is two messages — the operator's and the reply — so this is around forty turns'
// worth, which is what it was when only the reply was recorded.
const maxRebuiltMessages = 80

// servingEndpoint is where a turn was actually served, as the record should say
// it. The failover answers it where it resolved an endpoint, and this
// conversation's own configuration answers it where nothing did — a policy with
// no endpoint to name is one nobody resolved, and the record is better off saying
// what was configured than saying nothing.
func (s *Session) servingEndpoint(served modelfailover.Served) backend.Endpoint {
	if served.Endpoint.Provider != "" {
		return served.Endpoint
	}
	return backend.Endpoint{
		Provider:     s.options.Provider,
		AccountAlias: s.options.AccountAlias,
		Model:        served.Model,
	}
}

// resumableSession is the provider session this turn may continue from, and
// empty where there is none to continue.
//
// A session belongs to the provider that issued it and means nothing to any
// other, so a conversation whose last turn crossed providers holds a session
// identifier the provider about to be asked has never seen. Sending it would be
// asking one provider to resume another's conversation; what happens instead is
// that this turn starts a session of its own, and the context the old one held is
// rebuilt from the record — which is the same answer the crossing itself made,
// applied to the crossing back.
//
// The comparison is against the recorded backend rather than against anything
// this process remembers, because the process that took the crossing turn is
// rarely the process that takes the next one.
func (s *Session) resumableSession() string {
	// A turn compacting the session is sent without it, whichever endpoint holds
	// it; see compact.go. So is a recurring turn starting a session of its own;
	// see passcontext.go.
	if s.compacting || s.freshPass || s.sessionMovedDirectory() {
		return ""
	}
	if s.state.Backend != "" && s.state.Backend != s.options.Provider {
		return ""
	}
	return s.state.ProviderSessionID
}

// alternateSession is the session the endpoint this conversation fails over to
// already holds for it, and empty where it holds none.
//
// A window lasts longer than one turn, so the turn after a crossing goes to the
// same alternate — and by then that provider has a session of its own, recorded
// exactly as the configured provider's is. Resuming it is what keeps an outage
// costing one reconstruction rather than one per turn, and it is the same
// question resumableSession asks, asked about the other endpoint.
func (s *Session) alternateSession() string {
	alternate := s.options.FailoverEndpoint.Provider
	if s.compacting || s.freshPass || alternate == "" || s.state.Backend != alternate || s.sessionMovedDirectory() {
		return ""
	}
	return s.state.ProviderSessionID
}

// rebuiltContextHeader opens the reconstruction, and is how a request that has
// already been rebuilt is recognized as one. A turn can reach the rebuild twice —
// prepared here for the endpoint it was going to and then moved onto the other
// one by a refusal nobody could have known about in advance — and two
// reconstructions in one prompt is the conversation told to itself twice.
const rebuiltContextHeader = "# This conversation, rebuilt from its record"

// rebuildForOwnEndpoint prepares a turn going to the provider this conversation
// is configured for, where that provider holds no session to resume — which is
// the turn after a crossing, once the window it was waiting out has lifted. The
// alternate's session is no answer there: it belongs to the provider not being
// asked.
//
// It is also the turn after one whose fresh session failed: the session the
// provider refused was set aside before that attempt, so there is nothing to
// resume here either. Which of the two it is comes from the record — a set-aside
// session is recorded as one — and a conversation with no session for any other
// reason is told only that there is none.
func (s *Session) rebuildForOwnEndpoint(request backend.RunRequest) (backend.RunRequest, error) {
	switch {
	case s.state.SessionSetAside != "":
		return s.rebuildFromRecord(request, sessionSetAside)
	case s.state.Backend != "" && s.state.Backend != s.options.Provider:
		return s.rebuildFromRecord(request, crossedProviders)
	default:
		return s.rebuildFromRecord(request, noSessionHeld)
	}
}

// rebuildForAlternate prepares a turn the failover is moving onto the alternate,
// and is what the policy calls.
//
// It adds nothing where the alternate is already holding a session for this
// conversation, which is every turn of an outage after the first: that session
// carries the context, so reconstructing it would be telling the provider what it
// already knows, once per turn, for as long as the window stands.
func (s *Session) rebuildForAlternate(request backend.RunRequest) (backend.RunRequest, error) {
	// A recurring turn starting a session of its own already carries what it is
	// meant to start from, on either endpoint.
	if s.alternateSession() != "" || s.freshPass {
		return request, nil
	}
	return s.rebuildFromRecord(request, crossedProviders)
}

// rebuildFromRecord assembles the request a provider that holds no session for
// this conversation is asked, from the conversation's own durable state.
//
// The request it is given is the one the turn was built with, so the system
// prompt, the role, the tools, and the turn's own prompt are already right — none
// of those came from a provider session. What is added in front of the prompt is
// what a session would have been carrying: the picture, and what has been said.
//
// A request that already carries the reconstruction is returned as it is. A turn
// can reach this twice — prepared for the endpoint it was nominally on, then
// moved onto the other one by a refusal nobody could have known about in advance
// — and the conversation told to itself twice is worse than either endpoint
// getting it once.
// why is the sentence telling the provider why it holds no session, which is
// a crossing, a session the provider refused to continue, or one the harness
// compacted.
func (s *Session) rebuildFromRecord(request backend.RunRequest, why string) (backend.RunRequest, error) {
	// A failure hands the request back as it came rather than as a zero value. The
	// caller discards it either way, and nothing here is a provider invocation —
	// this assembles what one will be asked, and the invocation itself is made by
	// whoever called for the rebuild.
	prompt, err := s.rebuiltPrompt(request.SystemPrompt, request.Prompt, why)
	if err != nil {
		return request, err
	}
	request.Prompt = prompt
	return request, nil
}

// rebuiltPrompt is the turn's prompt with the conversation rebuilt from its
// record in front of it, which is the whole of what rebuildFromRecord changes
// about a request. The system prompt is read only to hold the two to the turn's
// bound together.
func (s *Session) rebuiltPrompt(systemPrompt, prompt, why string) (string, error) {
	if strings.HasPrefix(prompt, rebuiltContextHeader) {
		return prompt, nil
	}
	events, err := s.options.Store.LoadEvents(s.state.ConversationID)
	if err != nil {
		return prompt, fmt.Errorf("read what this conversation has recorded: %w", err)
	}
	// The waiting operator message is already the prompt. Any save turn following
	// it is history, while a refused attempt's events belong to the invocation
	// being replaced rather than something said before it.
	events = recordedBefore(events, s.turnBegan)
	for index, event := range events {
		if event.Sequence == s.turnOperatorSequence {
			events = append(events[:index], events[index+1:]...)
			break
		}
	}
	// The turn's own prompt was redacted before it reached here, and this is
	// assembled afterwards out of the briefing and the event log, so it is redacted
	// here rather than inheriting a pass it was not part of. Anything recognizably
	// sensitive leaves the harness once per invocation, and a crossing is one more
	// invocation to a provider that has never seen any of it.
	redactor := execution.NewRedactor(s.options.RedactValues...)
	working, err := s.workingBriefing()
	if err != nil {
		return prompt, err
	}
	var fitted *briefingFit
	if working != "" {
		start := contextbundle.RebuildContext(working, 0)
		fitted = &briefingFit{full: working, text: start.Text, sections: start.Sections, rebuilt: true}
	}
	rebuilt := redactor.Redact(s.rebuiltContext(events, why, fitted.carried(), s.rebuildMessageBudget(), false))
	if rebuilt == "" {
		// A conversation with nothing recorded is one whose first turn is being
		// taken, and its prompt already carries the briefing. There is nothing to
		// rebuild and nothing missing, so the request stands as it is.
		return prompt, nil
	}
	// The rebuild carries what it starts from of a refreshed picture, so the turn
	// does not carry the changes to the whole of it as well.
	sent := s.withoutCarriedChanges(prompt, redactor)
	if room := MaxTurnInputBytes - len(systemPrompt) - len(sent); len(rebuilt) > room {
		var shortened *briefingFit
		rebuilt, shortened, err = s.fitRebuild(events, why, working, room, redactor)
		if shortened != nil {
			fitted = shortened
		}
		if err != nil {
			return prompt, err
		}
	}
	s.rebuiltFrom = &rebuildInput{systemPrompt: systemPrompt, prompt: prompt, sent: sent, why: why, fitted: fitted}
	return rebuilt + sent, nil
}

// fitRebuild makes a rebuild that does not fit beside the turn within
// MaxTurnInputBytes smaller until it does, rather than refusing the turn: a
// refusal here is met again by every later turn, because each rebuilds the same
// record, so it would leave the conversation unable to take a turn at all.
//
// The picture a rebuild starts from already leaves out every document but the
// product intent and the directory indexes (contextbundle.RebuildContext). Where
// that is still too large, those give way too, section by section in
// contextbundle.GiveWayOrder, because the picture is most of a rebuild: what has been said is already
// held to maxRebuiltContextBytes, so dropping it frees little and costs the role
// the thread of its own conversation. Only where the picture's fixed sections
// alone still do not fit does what has been said give way too, oldest first.
// Both say in the rebuild what they left out. Only the request is changed; the
// conversation's record, and every write, proposal and question waiting on it,
// stay as they are.
//
// Where nothing left may give way, the turn is refused with a RebuildTooLarge
// naming the size of each part.
func (s *Session) fitRebuild(events []execution.Event, why, working string, room int, redactor execution.Redactor) (string, *briefingFit, error) {
	messages := s.rebuildMessageBudget()
	render := func(picture string, budget int, shortened bool) string {
		return redactor.Redact(s.rebuiltContext(events, why, picture, budget, shortened))
	}
	var fitted *briefingFit
	shortest := ""
	if working != "" {
		start := contextbundle.RebuildContext(working, 0)
		rebuilt := render(start.Text, messages, false)
		target := len(start.Text) - (len(rebuilt) - room)
		for attempt := 0; attempt < maxBriefingFitAttempts && target > 0; attempt++ {
			fit := contextbundle.RebuildContext(working, target)
			if !fit.Fits {
				break
			}
			rebuilt = render(fit.Text, messages, true)
			if len(rebuilt) <= room {
				return rebuilt, &briefingFit{full: working, text: fit.Text, sections: fit.Sections, rebuilt: true}, nil
			}
			// Redaction can make the text longer than its bytes before it; take
			// off what is left over and fit again.
			target -= len(rebuilt) - room
		}
		fit := shortestPicture(working, true)
		shortest = fit.Text
		fitted = &briefingFit{full: working, text: fit.Text, sections: fit.Sections, rebuilt: true}
	}
	var rebuilt string
	for {
		rebuilt = render(shortest, messages, fitted != nil)
		if len(rebuilt) <= room {
			if messages < s.rebuildMessageBudget() {
				// Keep the smaller allowance, so a later shortening of this
				// turn starts from it rather than from the default.
				s.rebuiltMessageBytes = messages
				if messages == 0 {
					s.rebuiltMessageBytes = -1
				}
			}
			return rebuilt, fitted, nil
		}
		if messages <= 0 {
			break
		}
		messages /= 2
	}
	return "", nil, &RebuildTooLarge{
		TotalBytes: len(rebuilt) + MaxTurnInputBytes - room, LimitBytes: MaxTurnInputBytes,
		RebuiltBytes: len(rebuilt), PictureBytes: len(shortest), FullPictureBytes: len(working),
		TurnBytes: MaxTurnInputBytes - room,
	}
}

// fitTurnBriefing is the turn's prompt with the picture it carries shortened
// until the turn fits within MaxTurnInputBytes beside the system prompt, and
// the prompt unchanged where it already fits or carries no picture. A
// conversation's first turn carries the whole picture, and so does a turn
// after a refresh with no earlier picture to compare against; a picture past
// the limit would otherwise refuse that turn and every one after it. The
// sections give way in contextbundle.GiveWayOrder and are listed at the
// picture's end with how to read each in full; the standing goals and the
// fixed sections never give way. Where even those do not fit, the prompt comes
// back with the picture at its shortest and the caller refuses the turn.
func (s *Session) fitTurnBriefing(systemPrompt, prompt string) string {
	s.turnFitted = nil
	room := MaxTurnInputBytes - len(systemPrompt)
	if len(prompt) <= room {
		return prompt
	}
	found, full, rebuilt := s.briefingIn(prompt)
	if found == "" {
		return prompt
	}
	at := strings.Index(prompt, found)
	target := len(found) - (len(prompt) - room)
	for attempt := 0; attempt < maxBriefingFitAttempts && target > 0; attempt++ {
		fit := fitPicture(full, target, rebuilt)
		if !fit.Fits {
			break
		}
		fitted := prompt[:at] + fit.Text + prompt[at+len(found):]
		if len(fitted) <= room {
			s.turnFitted = &briefingFit{full: full, text: fit.Text, sections: fit.Sections, rebuilt: rebuilt}
			return fitted
		}
		target -= len(fitted) - room
	}
	shortest := shortestPicture(full, rebuilt)
	return prompt[:at] + shortest.Text + prompt[at+len(found):]
}

// fitPicture is a picture shortened to target bytes: from what a rebuilt
// conversation starts from where rebuilt is set, so shortening a rebuild never
// hands back documents it had left out, and from the whole picture otherwise.
func fitPicture(full string, target int, rebuilt bool) contextbundle.Fit {
	if rebuilt {
		return contextbundle.RebuildContext(full, target)
	}
	return contextbundle.FitProductContext(full, target)
}

// shortestPicture is a picture with every section that may give way given way.
func shortestPicture(full string, rebuilt bool) contextbundle.Fit {
	if rebuilt {
		// Any bound above zero lets the product intent give way as well; one byte
		// lets everything that may.
		return contextbundle.RebuildContext(full, 1)
	}
	return contextbundle.FitProductContext(full, 0)
}

// RebuildTooLarge is a turn whose rebuilt conversation does not fit beside the
// turn within MaxTurnInputBytes even with every section of the picture that may
// give way left out and nothing that has been said carried. It names each
// part's size, because what has to change is one of them: most often the turn's
// own message and evidence, or the role's instructions.
type RebuildTooLarge struct {
	TotalBytes       int
	LimitBytes       int
	RebuiltBytes     int
	PictureBytes     int
	FullPictureBytes int
	TurnBytes        int
}

func (e *RebuildTooLarge) Error() string {
	return fmt.Sprintf("the rebuilt context and this turn are %d bytes together, limit is %d, with every section of the picture that may give way left out and nothing said earlier carried: "+
		"the rebuilt context is %d bytes, of which the picture's fixed sections are %d (%d in full), and the role's instructions with this turn's message and evidence are %d bytes",
		e.TotalBytes, e.LimitBytes, e.RebuiltBytes, e.PictureBytes, e.FullPictureBytes, e.TurnBytes)
}

// rebuildInput is what a turn's rebuild was made from: the turn's own prompt
// and system prompt, and the reason the provider was given for holding no
// session. It is kept so the rebuild can be made again on a smaller bound
// without unpicking the prompt it was put in front of.
type rebuildInput struct {
	systemPrompt string
	prompt       string
	// sent is the turn's prompt as it follows the rebuild: prompt, with a
	// refresh carried as changes taken out (withoutCarriedChanges).
	sent string
	why  string
	// fitted is the picture as the rebuild carried it, where the rebuild had
	// to shorten it to fit beside the turn; nil where it carried it whole.
	// A rebuild records here the picture it carried, which starts from
	// contextbundle.RebuildContext.
	fitted *briefingFit
}

// rebuildMessageBudget is what this turn's rebuild may spend on what has been
// said.
func (s *Session) rebuildMessageBudget() int {
	if s.rebuiltMessageBytes < 0 {
		return 0
	}
	if s.rebuiltMessageBytes > 0 {
		return s.rebuiltMessageBytes
	}
	return maxRebuiltContextBytes
}

// shrinkRebuild is the turn rebuilt again on half the bound it was just refused
// on, and false where there is nothing to shrink.
//
// The byte bound is a guess at what a provider will take rather than something
// any provider states, so a fresh session can be refused as too long on a
// rebuild the bound allowed. That refusal is the one every later turn would meet
// as well, because each of them rebuilds the same record for the same fresh
// session; what gets the conversation past it is a smaller rebuild, and the
// oldest of what it carried is what goes, said in its framing as any other drop
// is. It is halved once rather than until something fits: a rebuild half the
// size refused again is a provider refusing something other than this, and
// guessing further down only hands the role less of its conversation.
//
// A rebuild the halving leaves as it was — everything said already fits in
// half — is not asked again, because the same request would be refused the same
// way.
func (s *Session) shrinkRebuild(request backend.RunRequest) (backend.RunRequest, bool) {
	from := s.rebuiltFrom
	if from == nil || !strings.HasPrefix(request.Prompt, rebuiltContextHeader) || !strings.HasSuffix(request.Prompt, from.sent) {
		return request, false
	}
	s.rebuiltMessageBytes = s.rebuildMessageBudget() / 2
	prompt, err := s.rebuiltPrompt(from.systemPrompt, from.prompt, from.why)
	if err != nil || prompt == request.Prompt {
		return request, false
	}
	request.Prompt = prompt
	return request, true
}

// Why a provider is being handed a reconstruction rather than a session, as the
// reconstruction tells it. A role that knows its session was set aside for length
// knows the earliest of what it said is gone for good, which is different from
// knowing another provider was holding it.
const (
	crossedProviders   = "The provider that was holding it is not the one serving this turn, so none of its session reaches you."
	sessionSetAside    = "The provider session that was holding it was refused as too long to continue, or could not be compacted, so this turn is served in a fresh session and none of the old one reaches you."
	noSessionHeld      = "No provider session is held for it, so none of an earlier one reaches you."
	sessionCompacted   = "Its provider session had grown too large to keep sending, so the harness compacted it: this turn is served in a fresh session and none of the old one reaches you."
	pictureMovedTooFar = "The picture its provider session held had fallen so far behind that sending what moved would cost more than starting afresh, so the harness compacted it: this turn is served in a fresh session and none of the old one reaches you."
)

// rebuiltPictureShortened is what a rebuild says where its picture was cut to
// fit beside the turn. The list at the end of the picture names each section
// that gave way and how to read it in full.
const rebuiltPictureShortened = "The picture below was too large to carry whole beside your instructions and this turn within what one turn may hold, so the harness shortened it: the sections listed at its end gave way, and each can be read in full with a repository read. Only this request is shortened. Your memories, the documents you have written that are held or waiting, your undecided proposals, your unanswered questions and the conversation's own record are kept as they were."

// rebuiltContext is what the provider is told before the turn itself: which
// conversation this is and why it is being handed this at all, the picture the
// conversation is working from, and the account of what has been said.
//
// briefing is the picture to carry, and budget what may be spent on what has
// been said. shortened says the picture was cut to fit beside the turn, which
// the rebuild then says in its opening, beside the list at the picture's end.
func (s *Session) rebuiltContext(events []execution.Event, why, briefing string, budget int, shortened bool) string {
	said := recordedMessages(events, budget)
	if said == "" && briefing == "" {
		return ""
	}
	var rebuilt strings.Builder
	rebuilt.WriteString(rebuiltContextHeader + "\n\n")
	rebuilt.WriteString(fmt.Sprintf(
		"You are continuing conversation %s, which has taken %d turn(s) so far. %s What follows is assembled from the harness's own durable record of the conversation, and it is the whole of what you have.\n\n",
		s.state.ConversationID, s.state.Turns, why))
	if shortened {
		rebuilt.WriteString(rebuiltPictureShortened + "\n\n")
	}
	if briefing != "" {
		rebuilt.WriteString(briefing)
		rebuilt.WriteString("\n")
	}
	if said != "" {
		rebuilt.WriteString("## What has been said so far\n\n")
		rebuilt.WriteString("This is the exchange in order, as the harness recorded it: what the operator said, and what you replied. A reply with no operator message before it answers one the harness did not record, which is how conversations begun before the operator's side was kept read; where that leaves you unsure what was asked, say so rather than assuming.\n\n")
		rebuilt.WriteString(said)
		rebuilt.WriteString("\n")
	}
	return rebuilt.String()
}

// recordedBefore is the part of the log recorded up to and including sequence
// through — the record as it stood when the turn in flight began. The log is
// read back in sequence order, so this is a prefix of it.
func recordedBefore(events []execution.Event, through uint64) []execution.Event {
	for index, event := range events {
		if event.Sequence > through {
			return events[:index]
		}
	}
	return events
}

// recordedMessage is one thing one side said, as the event log holds it.
type recordedMessage struct {
	operator bool
	harness  bool
	text     string
}

// How the rebuild names each side of the exchange. The operator's messages and
// the role's replies are the same event shape, so the order they were recorded in
// is the order they were said in, and a line naming the side is all the rebuild
// adds to each.
const (
	operatorSaid = "**The operator said:**"
	roleReplied  = "**You replied:**"
	harnessSaid  = "**The harness asked you to save memories:**"
)

// workingBriefing is the picture this conversation is working from: the one a
// refresh replaced it with where the operator asked for one, and the one it was
// opened on otherwise. A later turn does not carry it, because the session it
// resumes already held it — which is exactly why a rebuild has to.
//
// It is nothing on a turn whose own prompt already carries the picture: the first
// turn, and any turn the operator asked for a refresh on. Repeating it there
// would hand the provider the same document twice, which spends context to say
// the same thing and reads as two pictures to reconcile.
//
// A refresh carried as changes is the exception: what moved means nothing to a
// provider that never held the picture it moved from, so the rebuild carries the
// new picture, starting from what contextbundle.RebuildContext keeps of it, and
// the changes are taken out of the turn's own prompt (withoutCarriedChanges).
//
// Otherwise it is the picture this process takes for the rebuild, gathered
// here the first time one is needed (openingBriefing): a resumed turn carries
// none, so nothing was gathered for it unless the turn has to be rebuilt.
func (s *Session) workingBriefing() (string, error) {
	if s.refresh != nil && s.carriedChanges {
		return strings.TrimSpace(s.refresh.briefing.Text), nil
	}
	if s.refresh != nil || s.state.Turns == 0 {
		return "", nil
	}
	if s.carried != nil {
		return strings.TrimSpace(s.carried.Text), nil
	}
	briefing, err := s.openingBriefing()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(briefing.Text), nil
}

// recordedMessages is what has been said on both sides, read back out of the
// conversation's event log in the order it was recorded and bounded twice: to the
// most recent messages, and to budget, the bytes a rebuild may spend. Both bounds
// count the operator's messages and the role's replies alike, because the two are
// one exchange and a budget spent on one side alone would keep answers whose
// questions were dropped. An account that dropped something says so, because a
// role told it has everything and given part of it will reason as though the
// missing part never happened — and that holds where it dropped everything, too.
func recordedMessages(events []execution.Event, budget int) string {
	spoken := make([]recordedMessage, 0, len(events))
	for _, event := range events {
		var fromOperator bool
		var fromHarness bool
		switch event.Type {
		case execution.EventAgentMessage:
		case execution.EventOperatorMessage:
			fromOperator = true
		case execution.EventSessionMemorySaveRequested:
			fromHarness = true
		default:
			continue
		}
		if text := messageText(event); text != "" {
			spoken = append(spoken, recordedMessage{operator: fromOperator, harness: fromHarness, text: text})
		}
	}
	if len(spoken) == 0 {
		return ""
	}
	dropped := 0
	if len(spoken) > maxRebuiltMessages {
		dropped = len(spoken) - maxRebuiltMessages
		spoken = spoken[dropped:]
	}
	// The budget is spent from the most recent backwards, so what a long
	// conversation keeps is the part nearest to what is being said now.
	kept := make([]recordedMessage, 0, len(spoken))
	for index := len(spoken) - 1; index >= 0; index-- {
		if len(spoken[index].text) > budget {
			dropped += index + 1
			break
		}
		budget -= len(spoken[index].text)
		kept = append([]recordedMessage{spoken[index]}, kept...)
	}
	var rendered strings.Builder
	if dropped > 0 {
		rendered.WriteString(fmt.Sprintf("- %d earlier message(s) are not carried here.\n\n", dropped))
		rendered.WriteString("Only this request is shortened. Earlier messages remain in the durable conversation log; recorded decisions, memories and docket entries remain in their stores.\n\n")
	}
	for _, message := range kept {
		if message.operator {
			rendered.WriteString(operatorSaid)
		} else if message.harness {
			rendered.WriteString(harnessSaid)
		} else {
			rendered.WriteString(roleReplied)
		}
		rendered.WriteString("\n\n")
		rendered.WriteString(message.text)
		rendered.WriteString("\n\n")
	}
	return rendered.String()
}

// messageText is the prose one recorded message carries, either side's. An event
// whose payload is not one the harness wrote is skipped rather than guessed at:
// what a rebuild puts in front of a role has to be what the record actually says.
func messageText(event execution.Event) string {
	if len(event.Payload) == 0 {
		return ""
	}
	var payload struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return ""
	}
	return strings.TrimSpace(payload.Text)
}

// sessionTooLong is how a provider says the session a turn resumed can no longer
// be continued: the conversation has grown past what one request may carry, or
// past the context window, and the compaction that would have shrunk it failed or
// could not be attempted. The words are the providers' own — Claude Code's "Prompt
// is too long" and its API's request_too_large, the compaction that errored,
// Codex's context_length_exceeded — because none of them is a status a dialect
// reads into an answer of its own: every one arrives as a refusal like any other.
var sessionTooLong = regexp.MustCompile(`(?i)prompt is too long|conversation (is )?too long|request_too_large|request exceeds the maximum size|input_too_large|input exceeds the maximum length|context_length_exceeded|exceeds (the|its) context window|context window (is )?(exceeded|full)|error during compaction|compaction failed|failed to compact`)

// unflaggedTooLong is the same refusal where the provider ended the turn without
// flagging it as a failure, which it has been seen to do with its notice as the
// whole of the result. Only the notice on its own is read that way: a served
// reply that mentions one of these phrases is a role talking about length, and
// reading it as a refusal would throw away a healthy session and a finished turn.
var unflaggedTooLong = regexp.MustCompile(`(?i)^(prompt is too long|conversation (is )?too long|request_too_large|context_length_exceeded)[.!]?$`)

// refusedAsTooLong is what the provider said where it refused this turn's session
// as too long to continue, and empty where it did anything else.
func refusedAsTooLong(result backend.RunResult, err error) string {
	switch {
	case err != nil:
		if sessionTooLong.MatchString(err.Error()) {
			return err.Error()
		}
		if described := result.DescribeFailure(); result.IsError && sessionTooLong.MatchString(described) {
			return described
		}
	case result.IsError:
		if described := result.DescribeFailure(); sessionTooLong.MatchString(described) {
			return described
		}
	default:
		if text := strings.TrimSpace(result.FinalText); unflaggedTooLong.MatchString(text) {
			return text
		}
	}
	return ""
}

// replaceSession sets aside the provider session a turn was refused on as too
// long, records that it did and why, and hands back the turn rebuilt from the
// record for a fresh session under the same conversation. refusedOn and replaced
// are the endpoint the refused attempt actually went to and the session it
// resumed there, which is the alternate's where the failover had moved the turn.
//
// Nothing about the conversation but the session changes. The identifier, the
// memory store keyed to the role, the report position, and the picture are all
// the harness's own and carry over as they are; the only thing lost is a session
// that was already unusable, and what stands in for it is the same rebuild a
// crossing makes. The session is cleared on the record before the fresh attempt is
// made, so a fresh attempt that fails leaves the next turn rebuilding again rather
// than resuming the session that was refused — which is what keeps this from
// dead-ending into a conversation somebody has to replace by hand.
//
// A failed replacement or rebuild is returned and named on the reply. Request
// size recovery stops on it; recovery from other context refusals may still
// try the original prompt without the unusable session.
func (s *Session) replaceSession(request backend.RunRequest, refusedOn backend.Endpoint, replaced, why string) (backend.RunRequest, error) {
	s.state.ProviderSessionID = ""
	s.state.SessionSetAside = singleLine(why, maxTrackerFailureBytes)
	recordErr := s.emit(execution.EventSessionReplaced, map[string]any{
		"replaced_session": replaced,
		"provider":         refusedOn.Provider,
		"account":          refusedOn.AccountAlias,
		"model":            refusedOn.Model,
		"reason":           s.state.SessionSetAside,
	})
	if recordErr != nil {
		s.failoverProblem = appendProblem(s.failoverProblem, singleLine(
			"the provider session set aside as too long was not recorded: "+recordErr.Error(), maxTrackerFailureBytes))
	}
	request.SessionID = ""
	request.LastSequence = s.state.LastSequence
	rebuilt, err := s.rebuildFromRecord(request, sessionSetAside)
	if err != nil {
		s.failoverProblem = appendProblem(s.failoverProblem, singleLine(err.Error(), maxTrackerFailureBytes))
		return request, errors.Join(recordErr, err)
	}
	return rebuilt, recordErr
}
