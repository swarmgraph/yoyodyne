package artifact

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// What a change to agreed passages affects, as the role making it accounts for
// it (docs/designs/impact-before-work.md, ruling 3): `impact`, beside
// `outcomes` on a revision's own line, on a waiting document write and on a
// proposed change. A reader holds an account to its shape and size (Problems)
// and keeps it exactly as it was written. One a role writes is held to more: to
// what it must say (WrittenProblems), and to answering for everything the
// harness found the change affects (AnswerProblems).

// ImpactReason is why a change needs the owner's answer before work starts.
type ImpactReason string

const (
	ImpactGoalsAdmit          ImpactReason = "goals-admit"
	ImpactDependentWeakened   ImpactReason = "dependent-weakened"
	ImpactRunningWorkChanged  ImpactReason = "running-work-changed"
	ImpactLeavesContradiction ImpactReason = "leaves-contradiction"
)

// ImpactReasons lists the four words.
func ImpactReasons() []ImpactReason {
	return []ImpactReason{ImpactGoalsAdmit, ImpactDependentWeakened, ImpactRunningWorkChanged, ImpactLeavesContradiction}
}

// Valid reports one of the four words.
func (r ImpactReason) Valid() bool { return slices.Contains(ImpactReasons(), r) }

// Says is the reason in words a person reads, after "because", and the word
// itself where it is none of the four.
func (r ImpactReason) Says() string {
	switch r {
	case ImpactGoalsAdmit:
		return "it would change what a goal admits or refuses"
	case ImpactDependentWeakened:
		return "it weakens or removes an agreed passage that another agreed passage, or admitted work, depends on"
	case ImpactRunningWorkChanged:
		return "it changes a number, limit or exception in a way that would change work already running"
	case ImpactLeavesContradiction:
		return "it leaves two agreed passages contradicting each other"
	}
	return string(r)
}

const (
	// MaxImpactAnswers bounds the passages and work items one account answers
	// for, and separately the lines on what follows.
	MaxImpactAnswers = 50
	// maxImpactNameBytes bounds a passage, document or work item an account
	// names.
	maxImpactNameBytes = 512
)

// Impact is one account: what it says of each changed passage, what follows
// once the change is built, and the one question the owner is asked, if any.
type Impact struct {
	Passages []PassageImpact `yaml:"passages,omitempty" json:"passages,omitempty"`
	Follows  []string        `yaml:"follows,omitempty" json:"follows,omitempty"`
	Question *ImpactQuestion `yaml:"question,omitempty" json:"question,omitempty"`
}

// PassageImpact is what the account says of one changed passage.
type PassageImpact struct {
	Passage string         `yaml:"passage" json:"passage"`
	Answers []ImpactAnswer `yaml:"answers,omitempty" json:"answers,omitempty"`
}

// ImpactAnswer is what the account says of one passage that depends on the
// changed one, or one work item it overlaps. An empty Reason says that none of
// the four applies, and Why says why.
type ImpactAnswer struct {
	Document string       `yaml:"document,omitempty" json:"document,omitempty"`
	Passage  string       `yaml:"passage,omitempty" json:"passage,omitempty"`
	Item     string       `yaml:"item,omitempty" json:"item,omitempty"`
	Reason   ImpactReason `yaml:"reason,omitempty" json:"reason,omitempty"`
	Why      string       `yaml:"why,omitempty" json:"why,omitempty"`
}

// ImpactQuestion is the question put to the owner: what is asked, which reason
// makes it the owner's, and what the answer lets go ahead.
type ImpactQuestion struct {
	Asks     string       `yaml:"asks" json:"asks"`
	Reason   ImpactReason `yaml:"reason" json:"reason"`
	Unblocks string       `yaml:"unblocks,omitempty" json:"unblocks,omitempty"`
}

// EachText calls visit with every free text of the account, the place it holds
// with its index, and the same place without one.
func (i *Impact) EachText(visit func(key, place string, text *string)) {
	if i == nil {
		return
	}
	for p := range i.Passages {
		for a := range i.Passages[p].Answers {
			visit("passages[].answers[].why", fmt.Sprintf("passages[%d].answers[%d].why", p, a), &i.Passages[p].Answers[a].Why)
		}
	}
	for f := range i.Follows {
		visit("follows[]", fmt.Sprintf("follows[%d]", f), &i.Follows[f])
	}
	if i.Question != nil {
		visit("question.asks", "question.asks", &i.Question.Asks)
		visit("question.unblocks", "question.unblocks", &i.Question.Unblocks)
	}
}

// Problems reports what makes an account unusable, and nothing for no account.
func (i *Impact) Problems() []error {
	if i == nil {
		return nil
	}
	var problems []error
	refuse := func(format string, args ...any) { problems = append(problems, fmt.Errorf("impact "+format, args...)) }
	name := func(place, value string, required bool) {
		switch {
		case len(value) > maxImpactNameBytes:
			refuse("%s is %d bytes, limit is %d", place, len(value), maxImpactNameBytes)
		case required && strings.TrimSpace(value) == "":
			refuse("%s is required", place)
		}
	}
	reason := func(place string, value ImpactReason) {
		if !value.Valid() {
			refuse("%s %q must be one of %q", place, value, ImpactReasons())
		}
	}
	i.EachText(func(_, place string, text *string) {
		if len(*text) > MaxReasonBytes {
			refuse("%s is %d bytes, limit is %d", place, len(*text), MaxReasonBytes)
		}
	})
	if len(i.Passages) > MaxOutcomeEntries {
		refuse("passages has %d entries, limit is %d", len(i.Passages), MaxOutcomeEntries)
	}
	if len(i.Follows) > MaxImpactAnswers {
		refuse("follows has %d entries, limit is %d", len(i.Follows), MaxImpactAnswers)
	}
	answers := 0
	for p, passage := range i.Passages {
		name(fmt.Sprintf("passages[%d].passage", p), passage.Passage, true)
		answers += len(passage.Answers)
		for a, answer := range passage.Answers {
			place := fmt.Sprintf("passages[%d].answers[%d]", p, a)
			name(place+".document", answer.Document, false)
			name(place+".passage", answer.Passage, false)
			name(place+".item", answer.Item, false)
			if answer.Document == "" && answer.Passage == "" && answer.Item == "" {
				refuse("%s names no passage and no work item", place)
			}
			if answer.Reason != "" {
				reason(place+".reason", answer.Reason)
			}
		}
	}
	if answers > MaxImpactAnswers {
		refuse("answers for %d passages and work items, limit is %d", answers, MaxImpactAnswers)
	}
	if i.Question != nil {
		if strings.TrimSpace(i.Question.Asks) == "" {
			refuse("question.asks is required")
		}
		reason("question.reason", i.Question.Reason)
	}
	return problems
}

// Asked is the question the account puts to the owner, and nil where it asks
// none.
func (i *Impact) Asked() *ImpactQuestion {
	if i == nil {
		return nil
	}
	return i.Question
}

// WrittenProblems is Problems and what an account a role writes has to say
// whatever the change is to (impact-before-work, ruling 7): why, wherever no
// reason applies; and one question wherever one does, with its wording, its
// reason and what it unblocks, on a change not marked consistent with intent.
func (i *Impact) WrittenProblems(intent Intent) []error {
	problems := i.Problems()
	if i == nil {
		return problems
	}
	refuse := func(format string, args ...any) { problems = append(problems, fmt.Errorf("impact "+format, args...)) }
	applies := i.Question != nil
	for p, passage := range i.Passages {
		for a, answer := range passage.Answers {
			switch {
			case answer.Reason != "" && !applies:
				applies = true
				refuse("says the reason %q applies and has no question; add \"question\", with what the owner is asked, the reason, and what answering unblocks", answer.Reason)
			case answer.Reason == "" && strings.TrimSpace(answer.Why) == "":
				refuse("passages[%d].answers[%d] gives no reason, so it must say in \"why\" why none of the four applies", p, a)
			}
		}
	}
	if i.Question != nil {
		if strings.TrimSpace(i.Question.Unblocks) == "" {
			refuse("question.unblocks is required, saying what the owner's answer lets go ahead")
		}
		if intent == IntentConsistent {
			refuse("asks the owner a question, and the change is marked consistent with intent, which would pass it without the owner; mark it fundamental or leave the mark out")
		}
	}
	return problems
}

// OneQuestion is the error a role's block failed to decode with, saying plainly
// that an account carries one question at most where the block holds a list of
// them.
func OneQuestion(err error) error {
	var mistyped *json.UnmarshalTypeError
	if errors.As(err, &mistyped) && mistyped.Value == "array" && strings.HasSuffix(mistyped.Field, "impact.question") {
		return errors.New("impact asks more than one question; a change asks the owner one at most, so write a change that raises two decisions as two, one decision each")
	}
	return err
}

// ImpactDependent is one thing the harness found a change affects: an agreed
// passage, by its document, its identity where its header gives one and its
// address, or one admitted work item. Says names it in words.
type ImpactDependent struct{ Document, Passage, At, Item, Says string }

func (d ImpactDependent) key() string {
	if d.Item != "" {
		return "item " + d.Item
	}
	return d.Document + " " + d.At
}

// answer is the start of the entry that answers for the dependent.
func (d ImpactDependent) answer() string {
	if d.Item != "" {
		return fmt.Sprintf(`{"item":%q}`, d.Item)
	}
	return fmt.Sprintf(`{"document":%q,"passage":%q}`, d.Document, cmp.Or(d.Passage, d.At))
}

func (d ImpactDependent) answeredBy(answer ImpactAnswer) bool {
	if d.Item != "" {
		return strings.TrimSpace(answer.Item) == d.Item
	}
	named := strings.TrimSpace(answer.Passage)
	return strings.TrimSpace(answer.Document) == d.Document && named != "" && (named == d.Passage || named == d.At)
}

// AffectedPassage is one agreed passage a change edits and everything the
// harness found depends on it, in the order its list shows them.
type AffectedPassage struct {
	ChangedPassage
	Dependents []ImpactDependent
}

// owed is everything an account of a change to the passages given has to answer
// for, each thing once in the order found, and how many more it leaves out
// (ruling 8). split is set where they are too many for one account and dividing
// the change would help: no one passage has them all.
func owed(changed []AffectedPassage) (all []ImpactDependent, left int, split bool) {
	var longest []ImpactDependent
	seen := map[string]bool{}
	for _, passage := range changed {
		for _, dependent := range passage.Dependents {
			if !seen[dependent.key()] {
				seen[dependent.key()] = true
				all = append(all, dependent)
			}
		}
		if len(passage.Dependents) > len(longest) {
			longest = passage.Dependents
		}
	}
	if len(all) <= MaxImpactAnswers {
		return all, 0, false
	}
	if len(longest) < len(all) {
		return all, 0, true
	}
	return longest[:MaxImpactAnswers], len(all) - MaxImpactAnswers, false
}

// answersFor is how many of the account's answers are for dependent.
func (i *Impact) answersFor(dependent ImpactDependent) int {
	answers := 0
	for _, passage := range i.Passages {
		for _, answer := range passage.Answers {
			if dependent.answeredBy(answer) {
				answers++
			}
		}
	}
	return answers
}

// AnswerProblems reports what an account leaves unsaid of a change to the
// passages given (ruling 7), and one too large for an account (ruling 8). Each
// dependent is counted once and answered once, under any of the passages.
func (i *Impact) AnswerProblems(changed []AffectedPassage) []error {
	if i == nil {
		i = &Impact{}
	}
	all, left, split := owed(changed)
	if split {
		return []error{fmt.Errorf("this change edits %d agreed passages, and %d agreed passages and work items depend on them, more than the %d one account answers for; split it into revisions that each edit fewer of the passages", len(changed), len(all), MaxImpactAnswers)}
	}
	var problems []error
	if left > 0 && !slices.ContainsFunc(i.Follows, func(line string) bool { return strings.TrimSpace(line) != "" }) {
		problems = append(problems, fmt.Errorf(`impact has no line in "follows" for the %d agreed passages and work items left out after the first %d; say that none of the four reasons applies to them and why, or which one does, with its question`, left, MaxImpactAnswers))
	}
	var without, unanswered []string
	for _, passage := range changed {
		if !slices.ContainsFunc(i.Passages, func(entry PassageImpact) bool { return passage.named(entry.Passage) }) {
			without = append(without, passage.Says)
		}
	}
	if len(without) > 0 {
		problems = append(problems, fmt.Errorf(`impact has no entry for these agreed passages, which this change edits in more than wording: %s. Give each one in "impact", such as {"passages":[{"passage":"p12.3","answers":[]}]}`, strings.Join(without, "; ")))
	}
	for _, dependent := range all {
		switch answers := i.answersFor(dependent); {
		case answers == 0:
			unanswered = append(unanswered, dependent.answer()+", "+dependent.Says)
		case answers > 1:
			problems = append(problems, fmt.Errorf("impact answers %d times for %s, %s; answer for it once, under any of the passages it depends on", answers, dependent.answer(), dependent.Says))
		}
	}
	if len(unanswered) > 0 {
		problems = append(problems, fmt.Errorf(`impact does not answer for these %d, which this change affects: %s. Answer for each once, under any of the passages it depends on, adding "reason", one of %q, where one applies, or "why" none does`, len(unanswered), strings.Join(unanswered, "; "), ImpactReasons()))
	}
	return problems
}

// Carry adds a proposed change's account to that of the revision carrying it,
// which starts from it: its entries for the passages the revision changes, its
// answers for what the revision affects and does not answer for itself, its
// lines on what follows, and its question. What the proposer said of passages
// the revision leaves alone is not carried. Two different questions are refused.
func (i *Impact) Carry(proposed *Impact, changed []AffectedPassage) (*Impact, error) {
	if proposed == nil {
		return i, nil
	}
	if i == nil {
		i = &Impact{}
	}
	joined := &Impact{Passages: slices.Clone(i.Passages), Follows: slices.Clone(i.Follows), Question: i.Question}
	all, _, _ := owed(changed)
	for _, entry := range proposed.Passages {
		at := slices.IndexFunc(changed, func(passage AffectedPassage) bool { return passage.named(entry.Passage) })
		if at < 0 {
			continue
		}
		var answers []ImpactAnswer
		for _, answer := range entry.Answers {
			if slices.ContainsFunc(all, func(dependent ImpactDependent) bool {
				return dependent.answeredBy(answer) && joined.answersFor(dependent) == 0
			}) {
				answers = append(answers, answer)
			}
		}
		into := slices.IndexFunc(joined.Passages, func(own PassageImpact) bool { return changed[at].named(own.Passage) })
		if into < 0 {
			joined.Passages = append(joined.Passages, PassageImpact{Passage: changed[at].ID, Answers: answers})
			continue
		}
		joined.Passages[into].Answers = append(slices.Clone(joined.Passages[into].Answers), answers...)
	}
	for _, line := range proposed.Follows {
		if !slices.Contains(joined.Follows, line) {
			joined.Follows = append(joined.Follows, line)
		}
	}
	if proposed.Question != nil {
		if joined.Question != nil && *joined.Question != *proposed.Question {
			return nil, errors.New("impact asks one question and the proposed change it carries asks another; a revision asks the owner one at most, so leave the question out to ask the proposal's, or carry the change in a revision of its own")
		}
		joined.Question = proposed.Question
	}
	return joined, nil
}

// Bytes is what a record stores for an account's names and texts.
func (i *Impact) Bytes() int {
	if i == nil {
		return 0
	}
	total := 0
	i.EachText(func(_, _ string, text *string) { total += len(*text) })
	for _, passage := range i.Passages {
		total += len(passage.Passage)
		for _, answer := range passage.Answers {
			total += len(answer.Document) + len(answer.Passage) + len(answer.Item) + len(answer.Reason)
		}
	}
	if i.Question != nil {
		total += len(i.Question.Reason)
	}
	return total
}
