package artifact

import (
	"fmt"
	"slices"
	"strings"
)

// What a change to agreed passages affects, as the role making it accounts for
// it (docs/designs/impact-before-work.md, ruling 3): `impact`, beside
// `outcomes` on a revision's own line, on a waiting document write and on a
// proposed change. The harness keeps an account it reads exactly as it was
// written, and nothing here adds one. Only shape and size are held: whether an
// account answers for everything the change affects is not checked by a reader.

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
