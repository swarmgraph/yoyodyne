package ownership

// A confirmed document epic mode keeps waiting because it serves none of the
// open epics (docs/designs/design-document-upkeep.md, section 7, "A document
// already confirmed and kept waiting"). Status and the Design Documents page
// list each one with who has to act next, and ask here who that is, so neither
// decides on its own that the operator has a step.

// KindHeldDocument is a confirmed document epic mode keeps waiting because it
// serves none of the open epics. It is not an entry on the attention line:
// status's epic block and the Design Documents page list it, and ask the
// registry who moves it. Role is the role that wrote it.
const KindHeldDocument Kind = "held-document"

// heldDocumentRule is the role that wrote the document until that role's first
// pass after the harness woke it about the document has ended, and the
// operator's after that: epic mode is a hold he placed, so lifting it for one
// document is his, and nothing else about the document is put to him. A record
// naming no role the harness recognizes is one an older build kept before it
// recorded the writer, and goes to the Lead Product Manager to classify. Once
// he has answered to keep it, nobody has a step: it waits until epic mode ends,
// and its writer may still tie it or withdraw it.
func heldDocumentRule(r Record) (Answer, bool) {
	if r.KeptByOperator {
		return owned(MoverNobody, "nothing: kept until epic mode ends, by your answer", "")
	}
	if r.WriterPassEnded {
		return operator(OperatorOwnHold, "say whether to let it land now or keep it until epic mode ends", "yoyo epic land|keep")
	}
	return roleOwned(r.Role, "tie it to the epic member it serves, withdraw it, or leave it waiting", "document block")
}
