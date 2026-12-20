package ownership

import "testing"

// An intake question names the operator only under questions: person, with
// the reason human-gate; by default it is the Lead Product Manager's.
func TestAnIntakeQuestionIsTheOperatorsOnlyUnderQuestionsPerson(t *testing.T) {
	t.Parallel()
	byDefault := Resolve(KindIntakeQuestion, Record{})
	if byDefault.Owner != MoverProductManager || byDefault.Reason != "" {
		t.Fatalf("by default an intake question resolves to %+v, want the Lead Product Manager", byDefault)
	}
	person := Resolve(KindIntakeQuestion, Record{QuestionsToPerson: true})
	if !person.Owner.IsOperator() || person.Reason != OperatorHumanGate {
		t.Fatalf("under questions: person an intake question resolves to %+v, want the operator under human-gate", person)
	}
}
