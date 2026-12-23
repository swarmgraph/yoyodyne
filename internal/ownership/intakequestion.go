package ownership

// An intake question: a message the message reader could not place under the
// rules, put to whoever the query's questions setting names
// (docs/designs/scheduled-message-intake.md, section 7, and the row for it in
// docs/designs/ownership-and-the-operator.md).

// KindIntakeQuestion is a question about one intake message. It is not an
// entry on the attention line: the intake record keeps it, and asks the
// registry whose it is.
const KindIntakeQuestion Kind = "intake-question"

// intakeQuestionRule gives the question to the Lead Product Manager, who owns
// the rules a message is judged by, unless the query reserves its questions for
// the operator with questions: person. Only he can set that, since a role's
// write refuses the whole intake section, so it is a step he reserved for a
// person, under human-gate. A possible match is never a reason of its own.
func intakeQuestionRule(r Record) (Answer, bool) {
	if r.QuestionsToPerson {
		return operator(OperatorHumanGate, "answer the question with ignore or a rule the rules document holds", "")
	}
	return owned(MoverProductManager, "test the message and answer the question with ignore or a rule the rules document holds", "intake.answer")
}
