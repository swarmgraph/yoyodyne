package artifact

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// aWrite is a well-formed creation the tests vary one field of at a time.
func aWrite() Write {
	return Write{
		Action:    WriteCreate,
		ID:        "v2-goals",
		Kind:      KindGoals,
		Title:     "What v2 is for",
		Supports:  []string{"brief"},
		Directory: "docs/product",
		Body:      "# Goals\n\nShip the thing.",
		Reason:    "drafted with the operator in conversation",
	}
}

func TestExtractWritesTakesADocumentOnlyFromTheBlock(t *testing.T) {
	t.Parallel()

	reply := "Here is the goals document.\n\n" + WriteFence + "\n" +
		`{"documents":[{"action":"create","id":"v2-goals","kind":"goals","title":"What v2 is for","directory":"docs/product","body":"# Goals\n\n` + "```" + `sh\nyoyo status\n` + "```" + `\n","reason":"drafted with the operator"}]}` +
		"\n```\n\nSay the word and I will write it.\n"
	prose, writes, err := ExtractWrites(reply)
	if err != nil {
		t.Fatalf("ExtractWrites() error = %v", err)
	}
	if len(writes) != 1 || writes[0].ID != "v2-goals" {
		t.Fatalf("ExtractWrites() = %#v", writes)
	}
	// A document carrying code fences of its own survives, because its newlines
	// are escaped inside the JSON string rather than being literal ones the fence
	// scanner could stop at. It is the case a documentation repository hits
	// first, and the one that would send everybody back to copy and paste.
	if !strings.Contains(writes[0].Body, "```sh\nyoyo status\n```") {
		t.Fatalf("document body lost its code fence: %q", writes[0].Body)
	}
	if strings.Contains(prose, "documents") || !strings.Contains(prose, "Say the word") {
		t.Fatalf("prose = %q", prose)
	}

	// Markdown in prose is something the role is showing the operator. Reading it
	// as a document to file is exactly the transcription this exists to end.
	plain := "Here is what I would write:\n\n# Goals\n\nShip the thing.\n"
	prose, writes, err = ExtractWrites(plain)
	if err != nil || len(writes) != 0 {
		t.Fatalf("ExtractWrites(prose) = %#v, %v", writes, err)
	}
	if prose != strings.TrimSpace(plain) {
		t.Fatalf("prose = %q", prose)
	}
}

func TestDecodeWritesRefusesWhatTheOperatorWouldNotBeApproving(t *testing.T) {
	t.Parallel()

	for name, payload := range map[string]string{
		"empty":            "  ",
		"no documents":     `{"documents":[]}`,
		"unknown field":    `{"documents":[{"action":"create","id":"v2-goals","kind":"goals","title":"t","directory":"docs/product","body":"b","reason":"r","status":"active"}]}`,
		"trailing content": `{"documents":[{"action":"create","id":"v2-goals","kind":"goals","title":"t","directory":"docs/product","body":"b","reason":"r"}]} and also`,
		"two documents": `{"documents":[` +
			`{"action":"create","id":"a","kind":"goals","title":"t","directory":"docs/product","body":"b","reason":"r"},` +
			`{"action":"create","id":"b","kind":"goals","title":"t","directory":"docs/product","body":"b","reason":"r"}]}`,
		"unknown kind":       `{"documents":[{"action":"create","id":"a","kind":"charter","title":"t","directory":"docs/product","body":"b","reason":"r"}]}`,
		"no reason":          `{"documents":[{"action":"create","id":"a","kind":"goals","title":"t","directory":"docs/product","body":"b"}]}`,
		"no body":            `{"documents":[{"action":"create","id":"a","kind":"goals","title":"t","directory":"docs/product","reason":"r"}]}`,
		"revision with kind": `{"documents":[{"action":"revise","id":"a","kind":"goals","body":"b","reason":"r"}]}`,
		"revision moved":     `{"documents":[{"action":"revise","id":"a","directory":"docs/designs","body":"b","reason":"r"}]}`,
	} {
		if _, err := DecodeWrites(payload); err == nil {
			t.Fatalf("DecodeWrites(%s) accepted %q", name, payload)
		}
	}

	// A revision carries the document whole and names nothing about where it
	// lives, which is the shape a document already on disk is replaced by.
	writes, err := DecodeWrites(`{"documents":[{"action":"revise","id":"v1-goals","body":"# Goals","reason":"the operator narrowed the second goal"}]}`)
	if err != nil {
		t.Fatalf("DecodeWrites(revision) error = %v", err)
	}
	if len(writes) != 1 || writes[0].Action != WriteRevise {
		t.Fatalf("DecodeWrites(revision) = %#v", writes)
	}
}

func TestAWriteIsRefusedForAKindTheRoleDoesNotOwn(t *testing.T) {
	t.Parallel()

	// The ownership table is the whole of the rule, read here rather than
	// restated: the product manager writes intent, the architect writes design,
	// and neither writes the other's.
	if err := aWrite().Authorize(domain.RoleProductManager); err != nil {
		t.Fatalf("the product manager may not write its own goals: %v", err)
	}
	if err := aWrite().Authorize(domain.RoleArchitect); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("the architect wrote the goals: %v", err)
	}
	design := aWrite()
	design.Kind = KindDesign
	if err := design.Authorize(domain.RoleArchitect); err != nil {
		t.Fatalf("the architect may not write its own design: %v", err)
	}
	// A role that owns no document cannot use the mechanism at all, on either
	// action, and a proposal to the owner stays its only move.
	for _, role := range []domain.AgentRole{domain.RoleDevelopmentManager, domain.RoleDeveloper, domain.RoleReviewer} {
		if err := design.Authorize(role); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("the %s wrote a design: %v", role, err)
		}
		revision := Write{Action: WriteRevise, ID: "v1-goals", Body: "b", Reason: "r"}
		if err := revision.Authorize(role); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("the %s revised a document: %v", role, err)
		}
	}
	if got := Owned(domain.RoleProductManager); len(got) != 4 {
		t.Fatalf("Owned(product manager) = %v", got)
	}
	if got := Owned(domain.RoleDevelopmentManager); got != nil {
		t.Fatalf("Owned(development manager) = %v, want nothing", got)
	}
}

func TestCheckWriteRefusesTheWrongHomeWithoutTouchingTheRepository(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := generatedStore(root)
	if err := store.CheckWrite(domain.RoleProductManager, aWrite()); err != nil {
		t.Fatalf("CheckWrite() refused a document in an artifact home: %v", err)
	}

	outside := aWrite()
	outside.Directory = "internal/chat"
	if err := store.CheckWrite(domain.RoleProductManager, outside); err == nil {
		t.Fatal("CheckWrite() admitted a document filed outside every artifact home")
	}
	escaping := aWrite()
	escaping.Directory = "../elsewhere"
	if err := store.CheckWrite(domain.RoleProductManager, escaping); err == nil {
		t.Fatal("CheckWrite() admitted a document filed outside the repository")
	}
	// The invariants keep an identity scheme of their own, so the directory that
	// holds them is not one this mechanism files documents in.
	invariants := aWrite()
	invariants.Kind = KindDecision
	invariants.Directory = "docs/decisions/invariants"
	if err := store.CheckWrite(domain.RoleArchitect, invariants); err == nil {
		t.Fatal("CheckWrite() admitted a document in the invariants directory")
	}

	// Inside an artifact home is not enough. A design filed under the product
	// manager's home loads, validates, and sits in another role's directory where
	// only a reader would ever notice, so the kind decides the directory and
	// anything else is refused.
	misfiled := aWrite()
	misfiled.ID, misfiled.Kind, misfiled.Directory = "v1-design", KindDesign, config.DefaultSpecifications
	if err := store.CheckWrite(domain.RoleArchitect, misfiled); err == nil ||
		!strings.Contains(err.Error(), "is not where a design artifact is filed") {
		t.Fatalf("CheckWrite() on a design in the product manager's home = %v", err)
	}
	misfiled.Directory = config.DefaultDesigns
	if err := store.CheckWrite(domain.RoleArchitect, misfiled); err != nil {
		t.Fatalf("CheckWrite() refused a design in the designs home: %v", err)
	}
	// A directory beneath the kind's home is still that home, because the product
	// files its goals below its brief.
	beneath := aWrite()
	beneath.Directory = config.DefaultSpecifications + "/goals"
	if err := store.CheckWrite(domain.RoleProductManager, beneath); err != nil {
		t.Fatalf("CheckWrite() refused a document filed below its own home: %v", err)
	}

	// None of that wrote anything, which is the point of checking before the
	// operator is asked rather than after they approved.
	entries, err := filepath.Glob(filepath.Join(root, "*"))
	if err != nil {
		t.Fatalf("Glob() error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("CheckWrite() touched the repository: %v", entries)
	}
}

// The defect this exists for: a revision names an id rather than a kind, so the
// shape-only check passed a product manager revising a design. It was recorded,
// put to the operator, and could only ever fail at the write — a permanent
// refusal dressed as something worth approving.
func TestCheckWriteResolvesARevisionsOwnerBeforeAnybodyIsAskedAboutIt(t *testing.T) {
	t.Parallel()

	store := generatedStore(t.TempDir())
	design := Write{
		Action: WriteCreate, ID: "v1-design", Kind: KindDesign, Title: "How it is built",
		Directory: "docs/designs", Body: "# Design", Reason: "recorded with the operator",
	}
	if _, err := store.Create(domain.RoleArchitect, design.Draft(), moment()); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	revision := Write{Action: WriteRevise, ID: "v1-design", Body: "# Design\n\nRevised.", Reason: "the operator narrowed it"}
	if err := store.CheckWrite(domain.RoleArchitect, revision); err != nil {
		t.Fatalf("CheckWrite() refused the architect its own design: %v", err)
	}
	if err := store.CheckWrite(domain.RoleProductManager, revision); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("CheckWrite() admitted the product manager revising a design: %v", err)
	}

	// A creation over an id something already answers to is refused here as well,
	// and for the same reason: one id names one artifact, so the write would be
	// refused whenever it was approved.
	second := design
	second.Body = "# Design\n\nA different one."
	if err := store.CheckWrite(domain.RoleArchitect, second); err == nil ||
		!strings.Contains(err.Error(), "revise it instead") {
		t.Fatalf("CheckWrite() on a claimed id = %v", err)
	}

	// A revision of a document nobody records is refused here too, and says what
	// the role should have written instead. It would fail at the write whenever it
	// was approved, so asking the operator about it is asking them to authorize a
	// refusal.
	missing := Write{Action: WriteRevise, ID: "v9-goals", Body: "# Goals", Reason: "r"}
	if err := store.CheckWrite(domain.RoleProductManager, missing); err == nil ||
		!strings.Contains(err.Error(), "created rather than revised") {
		t.Fatalf("CheckWrite() on an unrecorded document = %v", err)
	}

	// So is a revision of intent that was replaced: reviving it by editing it is
	// not a decision anybody made, and the store refuses it however often it is
	// asked.
	if _, err := store.Retire(domain.RoleArchitect, "v1-design", "the design moved on", moment()); err != nil {
		t.Fatalf("Retire() error = %v", err)
	}
	if err := store.CheckWrite(domain.RoleArchitect, revision); err == nil ||
		!strings.Contains(err.Error(), "not revised back into force") {
		t.Fatalf("CheckWrite() on a retired document = %v", err)
	}
}

func TestAnApprovedWriteBecomesADocumentWithFrontmatterAndAnApproval(t *testing.T) {
	t.Parallel()

	store := generatedStore(t.TempDir())
	written, err := store.Create(domain.RoleProductManager, aWrite().Draft(), moment())
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if written.Path != "docs/product/v2-goals.md" || written.Status != StatusActive {
		t.Fatalf("written document = %#v", written)
	}
	if changed, _ := written.ChangedRevision(); written.RevisionNumber() != 0 || changed.By != domain.RoleProductManager {
		t.Fatalf("written = %#v", written)
	}
	approved, err := store.Approve(written.ID, "approved by the operator in conversation chat-1", moment())
	if err != nil {
		t.Fatalf("Approve() error = %v", err)
	}
	if approved.ApprovalState() != ApprovalApproved {
		t.Fatalf("approval state = %q", approved.ApprovalState())
	}

	// A revision through the same mechanism replaces the document and appends to
	// the log rather than rewriting it, so the approval above still names the
	// revision it was given for.
	revision := Write{Action: WriteRevise, ID: "v2-goals", Body: "# Goals\n\nShip it twice.", Reason: "the operator narrowed it", Passages: []PassageClaim{{At: "goals/1", Continues: "p0.1"}}}
	amended, err := store.Amend(domain.RoleProductManager, revision.ID, asWordingOnly(t, store, revision).Amendment(), moment())
	if err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	if amended.RevisionNumber() != 1 || amended.Title != written.Title {
		t.Fatalf("amended document = %#v", amended)
	}
	if amended.ApprovalState() != ApprovalAmended {
		t.Fatalf("a document amended after approval reads as %q", amended.ApprovalState())
	}
	// The store is what refuses a role writing somebody else's document, whatever
	// the action layer did or did not catch first.
	if _, err := store.Amend(domain.RoleArchitect, "v2-goals", revision.Amendment(), moment()); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("the architect revised the goals: %v", err)
	}
}

// generatedStore is the store a generated project gets, assembled the one way
// production assembles it — including the order the homes are configured in,
// which is what made the example directory bug invisible when a test picked its
// own order.
func generatedStore(root string) Store {
	return StoreFor(root, config.Product{
		Specifications: config.DefaultSpecifications,
		Designs:        config.DefaultDesigns,
		Decisions:      config.DefaultDecisions,
		Invariants:     config.DefaultInvariants,
	})
}

func TestTheWriteContractStatesTheBoundsItIsHeldTo(t *testing.T) {
	t.Parallel()

	store := generatedStore(t.TempDir())
	filing, err := store.Filing(domain.RoleArchitect)
	if err != nil {
		t.Fatalf("Filing() error = %v", err)
	}
	contract := WriteContract(domain.RoleArchitect, filing)
	for _, required := range []string{
		"yoyodyne-artifact",
		`"design" in ` + config.DefaultDesigns,
		`"decision" in ` + config.DefaultDecisions,
		maxWritesPerReplyText + " document",
		`{"at":"goals/3","continues":"p12.3"}`,
		`{"at":"goals/4","new":true}`,
	} {
		if !strings.Contains(contract, required) {
			t.Fatalf("the write contract does not state %q: %s", required, contract)
		}
	}
	// The defect this guards: the example directory came from the first configured
	// home, which is the product manager's, so the architect's own example filed a
	// design under docs/product — the wrong-home mistake arriving through the
	// instruction the role reads. The homes here are in the order a generated
	// project configures them, which is the order that exposed it.
	example := `"kind":"design","title":"one line","supports":["upstream-artifact-id"],"directory":"` + config.DefaultDesigns + `"`
	if !strings.Contains(contract, example) {
		t.Fatalf("the architect's example does not file a design in %s: %s", config.DefaultDesigns, contract)
	}
	if strings.Contains(contract, `"directory":"`+config.DefaultSpecifications+`"`) {
		t.Fatalf("the architect's example files a document in the product manager's home: %s", contract)
	}
	// A role is never told it may write a kind the ownership table gives to
	// somebody else, and the product manager gets its own home rather than the
	// architect's.
	if strings.Contains(contract, `"goals"`) {
		t.Fatalf("the architect's contract offers it the goals: %s", contract)
	}
	product, err := store.Filing(domain.RoleProductManager)
	if err != nil {
		t.Fatalf("Filing() error = %v", err)
	}
	if !strings.Contains(contract, "at most 8 waiting documents. One written beyond that is not refused: the harness keeps it, counted with the documents held for sending, at most 4 of both together") {
		t.Errorf("the contract does not say a document beyond the waiting limit is kept:\n%s", contract)
	}
	for _, says := range []string{
		"A document that has passed review and only waits in the merge queue takes none of those places; if the queue hands it back it counts again",
		"a document that answers an item of an open epic is never kept back behind documents that wait only because epic mode will not publish them",
		"name which documents take a place, which only wait in the merge queue, and which only wait on epic mode",
		EpicModeRule + " One revision needs neither: one that only adds links from the document to its children, each asked for by an open follow-up you own, is let through",
	} {
		if !strings.Contains(contract, says) {
			t.Errorf("the contract does not say %q:\n%s", says, contract)
		}
	}
	intent := WriteContract(domain.RoleProductManager, product)
	if !strings.Contains(intent, `"kind":"brief","title":"one line","supports":["upstream-artifact-id"],"directory":"`+config.DefaultSpecifications+`"`) {
		t.Fatalf("the product manager's example does not file a brief in %s: %s", config.DefaultSpecifications, intent)
	}
	// A role that owns nothing, and a project whose filing the harness does not
	// know, are told nothing at all: a mechanism every attempt would be refused by
	// is an invitation to attempt it.
	developer, err := store.Filing(domain.RoleDeveloper)
	if err != nil || developer != nil {
		t.Fatalf("Filing(developer) = %v, %v, want nothing", developer, err)
	}
	if got := WriteContract(domain.RoleDeveloper, product); got != "" {
		t.Fatalf("the developer was offered a write contract: %s", got)
	}
	if got := WriteContract(domain.RoleArchitect, nil); got != "" {
		t.Fatalf("a conversation with no filing was offered a write contract: %s", got)
	}
	unfiled, err := Store{RepositoryRoot: t.TempDir(), Homes: []string{"docs/product"}}.Filing(domain.RoleProductManager)
	if err != nil || unfiled != nil {
		t.Fatalf("Filing() on a store that says where nothing is filed = %v, %v", unfiled, err)
	}
	// The bound the contract states is the bound the decoder enforces, so a role
	// held to a number it was never told is impossible.
	if MaxWritesPerReply != 1 || maxWritesPerReplyText != "one" {
		t.Fatalf("the stated bound (%s) and the enforced one (%d) disagree", maxWritesPerReplyText, MaxWritesPerReply)
	}
}

// What a document answers and the hold on sending it are checked with the rest
// of the write: a hold names one work item and says why.
func TestAWriteChecksWhatItAnswersAndItsHold(t *testing.T) {
	t.Parallel()

	held := aWrite()
	held.Answers = []string{"yoyodyne-ab2"}
	held.Hold = &SendingHold{UntilClosed: "yoyodyne-ifd.433.21.2", Reason: "a stopped publication is not retried until that fix merges"}
	if err := held.Validate(); err != nil {
		t.Fatalf("Validate() error = %v, want a held write accepted", err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*Write)
		want   string
	}{
		{name: "hold without reason", mutate: func(w *Write) { w.Hold.Reason = " " }, want: "hold.reason is required"},
		{name: "hold without item", mutate: func(w *Write) { w.Hold.UntilClosed = "" }, want: "hold.until_closed names no work item"},
		{name: "hold naming two words", mutate: func(w *Write) { w.Hold.UntilClosed = "the fix" }, want: "is not one work item identifier"},
		{name: "blank answer", mutate: func(w *Write) { w.Answers = []string{""} }, want: "answers[0] names no work item"},
		{name: "too many answers", mutate: func(w *Write) { w.Answers = make([]string, MaxWriteAnswers+1) }, want: "answers names 11 work items"},
	} {
		write := held
		hold := *held.Hold
		write.Hold = &hold
		test.mutate(&write)
		if err := write.Validate(); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: Validate() error = %v, want %q", test.name, err, test.want)
		}
	}
}

// A revision or a retire may name the approved changes it carries; a creation
// may not, and each name is one id, named once, within the limit. Whether each
// is an approved change to this document is the conversation's check against
// the amendment log.
func TestAWriteNamesTheChangesItCarriesOnlyOnARevisionOrARetire(t *testing.T) {
	t.Parallel()

	const carried = "amendment-0123456789abcdef0123456789abcdef"
	revision := Write{Action: WriteRevise, ID: "v1-design", Body: "# Design\n\nNow says which ordering holds.", Reason: "writes the approved change", Carries: []string{carried}}
	if err := revision.Validate(); err != nil {
		t.Fatalf("Validate() of a revision carrying a change = %v", err)
	}
	retire := Write{Action: WriteRetire, ID: "v1-design", Reason: "the approved change retires it", Carries: []string{carried}}
	if err := retire.Validate(); err != nil {
		t.Fatalf("Validate() of a retire carrying a change = %v", err)
	}
	decoded, err := DecodeWrites(`{"documents":[{"action":"revise","id":"v1-design","body":"text","reason":"why","carries":["` + carried + `"]}]}`)
	if err != nil || len(decoded) != 1 || len(decoded[0].Carries) != 1 || decoded[0].Carries[0] != carried {
		t.Fatalf("DecodeWrites() = %#v, %v, want the carried change read from the block", decoded, err)
	}
	for _, test := range []struct {
		name  string
		write Write
		want  string
	}{
		{name: "creation", write: func() Write { w := aWrite(); w.Carries = []string{carried}; return w }(), want: "carries is refused on a creation"},
		{name: "blank", write: func() Write { w := revision; w.Carries = []string{" "}; return w }(), want: "carries[0] names no proposed change"},
		{name: "two words", write: func() Write { w := revision; w.Carries = []string{"the change"}; return w }(), want: "is not one proposed change's id"},
		{name: "twice", write: func() Write { w := revision; w.Carries = []string{carried, carried}; return w }(), want: "carries names " + carried + " twice"},
		{name: "too many", write: func() Write { w := revision; w.Carries = make([]string, MaxWriteCarries+1); return w }(), want: "carries names 11 proposed changes"},
	} {
		if err := test.write.Validate(); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: Validate() error = %v, want %q", test.name, err, test.want)
		}
	}
}

// A document of 128 KiB, with the newlines and quotes a Markdown document
// carries escaped in the block, is taken from a reply whole; one past the
// limit is refused with the limit named.
func TestAWholeDocumentOf128KiBIsTakenFromAReply(t *testing.T) {
	t.Parallel()

	if MaxWriteBodyBytes < 128<<10 {
		t.Fatalf("MaxWriteBodyBytes = %d, want at least 128 KiB", MaxWriteBodyBytes)
	}
	line := "A \"quoted\" line of the design, with a newline after it.\n"
	body := "# Long design\n\n" + strings.Repeat(line, (128<<10)/len(line)-1)
	body += strings.Repeat("x", 128<<10-len(body))
	if len(strings.TrimSpace(body)) != 128<<10 {
		t.Fatalf("test body is %d bytes", len(strings.TrimSpace(body)))
	}
	write := aWrite()
	write.Body = body
	encoded, err := json.Marshal(map[string]any{"documents": []Write{write}})
	if err != nil {
		t.Fatal(err)
	}
	writes, err := DecodeWrites(string(encoded))
	if err != nil {
		t.Fatalf("a 128 KiB document was refused: %v", err)
	}
	if len(writes) != 1 || len(writes[0].Body) != len(body) {
		t.Fatalf("decoded %d writes, body %d bytes", len(writes), len(writes[0].Body))
	}

	write.Body = body + "y"
	encoded, _ = json.Marshal(map[string]any{"documents": []Write{write}})
	if _, err := DecodeWrites(string(encoded)); err == nil || !strings.Contains(err.Error(), "limit is") {
		t.Fatalf("a document past the limit = %v", err)
	}
}
