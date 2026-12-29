package runstate

// The messages a person sent from a document's page that no conversation holds
// yet (docs/designs/messages-sent-from-a-document-page.md).
//
// Each is one file, page-messages/<identity>.json in the product's state,
// beside the conversations and not among them, whose readers take every file
// there for a conversation. It is written before the page is told the message
// was accepted, and removed once the message is on the conversation's log. The
// lock beside it, <identity>.lock, is what makes a message sent at most once:
// only the process holding it sends the message, changes its file or removes
// it, and the system lets it go when that process ends.
//
// The identity goes on the log with the message (PageMessageMark), so a later
// process can tell a message that arrived from one that did not.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/recordjson"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

var pageMessageIDPattern = regexp.MustCompile(`^page-[a-f0-9]{32}$`)

// pageMessageKind is the file as every build running at once shares it.
var pageMessageKind = recordjson.Kind{Name: "a message sent from a document's page", Version: 1}

// ValidPageMessageID reports an identity of the shape Accept gives a message.
func ValidPageMessageID(id string) bool { return pageMessageIDPattern.MatchString(id) }

// PageMessage is one accepted message that no conversation is known to hold.
type PageMessage struct {
	ID         string           `json:"id"`
	ProductID  domain.ProductID `json:"product_id"`
	AcceptedAt time.Time        `json:"accepted_at"`
	// By is the person whose token sent it.
	By string `json:"by,omitempty"`
	// Document, Passage and Identity are the passage it is about.
	Document string `json:"document"`
	Passage  string `json:"passage"`
	Identity string `json:"identity,omitempty"`
	// Role and Agent are whose conversation it goes to. Agent is empty for the
	// role's own.
	Role  domain.AgentRole `json:"role"`
	Agent string           `json:"agent,omitempty"`
	// Message is the whole message, with secrets removed.
	Message string `json:"message"`
	// Replaces is the identity of the failed message this one is sent in place
	// of, where there is one.
	Replaces string `json:"replaces,omitempty"`
	// Attempt is the latest sending begun, and Ending how the message ended
	// where it ended without being recorded.
	Attempt *PageMessageAttempt `json:"attempt,omitempty"`
	Ending  *PageMessageEnding  `json:"ending,omitempty"`
}

// PageMessageAttempt is a sending begun: the conversation, and how many bytes
// its log held just before the message was to be written there.
type PageMessageAttempt struct {
	ConversationID string `json:"conversation_id"`
	LogBytes       int64  `json:"log_bytes"`
}

// PageMessageEnding is a message that ended without being recorded.
type PageMessageEnding struct {
	// NotKnown says it could not be told whether the message was recorded.
	// Otherwise it certainly was not.
	NotKnown bool      `json:"not_known,omitempty"`
	Reason   string    `json:"reason"`
	At       time.Time `json:"at"`
}

func (m PageMessage) validate() error {
	switch {
	case !pageMessageIDPattern.MatchString(m.ID):
		return errors.New("its identity is invalid")
	case m.AcceptedAt.IsZero():
		return errors.New("it does not say when it was accepted")
	case domain.ValidateIdentifier("role", string(m.Role)) != nil:
		return errors.New("it names no role")
	case m.Replaces != "" && !pageMessageIDPattern.MatchString(m.Replaces):
		return errors.New("the message it replaces has an invalid identity")
	case strings.TrimSpace(m.Message) == "":
		return errors.New("it holds no message")
	case m.Attempt != nil && (!conversationIDPattern.MatchString(m.Attempt.ConversationID) || m.Attempt.LogBytes < 0):
		return errors.New("its attempt names no conversation's log")
	case m.Ending != nil && (m.Ending.At.IsZero() || strings.TrimSpace(m.Ending.Reason) == ""):
		return errors.New("its ending does not say when or why")
	}
	return nil
}

// PageMessageStore keeps one product's messages sent from a document's page.
type PageMessageStore struct {
	root      string
	anchor    string
	productID domain.ProductID
}

func NewPageMessageStore(root string, productID domain.ProductID) (*PageMessageStore, error) {
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	stateRoot, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, fmt.Errorf("resolve the state root of messages sent from a document's page: %w", err)
	}
	return &PageMessageStore{
		root:   filepath.Join(home.ProductDirectory(stateRoot, string(productID)), "page-messages"),
		anchor: anchor, productID: productID,
	}, nil
}

// PageMessages is the messages of this product that no conversation is known
// to hold, as PageMessageStore.Messages answers them, for a reader of the
// threads beside passages.
func (s *ConversationStore) PageMessages() ([]PageMessage, []string, error) {
	messages := PageMessageStore{root: filepath.Join(filepath.Dir(s.root), "page-messages"), anchor: s.anchor, productID: s.productID}
	return messages.Messages()
}

// Messages is every message in the folder, the one accepted first ahead, with
// each file that could not be read said in words beside them.
func (s *PageMessageStore) Messages() ([]PageMessage, []string, error) {
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("list the messages sent from a document's page: %w", err)
	}
	var messages []PageMessage
	var unread []string
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !pageMessageIDPattern.MatchString(id) {
			continue
		}
		message, _, err := s.read(id, false)
		if errors.Is(err, os.ErrNotExist) {
			continue // It reached its conversation during this reading.
		}
		if err != nil {
			unread = append(unread, fmt.Sprintf("a message sent from a document's page could not be read: %v", err))
			continue
		}
		messages = append(messages, message)
	}
	sort.SliceStable(messages, func(i, j int) bool { return messages[i].AcceptedAt.Before(messages[j].AcceptedAt) })
	return messages, unread, nil
}

// read reads one message, keeping it as written where a save may follow.
func (s *PageMessageStore) read(id string, keep bool) (PageMessage, *recordjson.Kept, error) {
	path := filepath.Join(s.root, id+".json")
	file, err := os.Open(path)
	if err != nil {
		return PageMessage{}, nil, err
	}
	encoded, err := io.ReadAll(io.LimitReader(file, maxEncodedStateBytes+1))
	file.Close()
	if err != nil {
		return PageMessage{}, nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(encoded) > maxEncodedStateBytes {
		return PageMessage{}, nil, fmt.Errorf("%s is over %d bytes", path, maxEncodedStateBytes)
	}
	var message PageMessage
	var kept *recordjson.Kept
	if keep {
		kept, err = pageMessageKind.Load(path, encoded, &message)
	} else {
		err = pageMessageKind.Decide(path, encoded, &message)
	}
	if err != nil {
		return PageMessage{}, nil, err
	}
	if err := message.validate(); err != nil {
		return PageMessage{}, nil, fmt.Errorf("%s: %w", path, err)
	}
	if message.ID != id || message.ProductID != s.productID {
		return PageMessage{}, nil, fmt.Errorf("%s holds message %s of product %q", path, message.ID, message.ProductID)
	}
	return message, kept, nil
}

// HeldPageMessage is one message under its lock. Release lets the lock go and
// leaves the file as it is.
type HeldPageMessage struct {
	store   *PageMessageStore
	lock    *os.File
	message PageMessage
	kept    *recordjson.Kept
}

// Accept gives a message its identity and saves it to disk under its lock,
// which the caller then holds. Where it returns an error nothing is kept.
func (s *PageMessageStore) Accept(message PageMessage) (*HeldPageMessage, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return nil, fmt.Errorf("generate the message's identity: %w", err)
	}
	message.ID, message.ProductID, message.AcceptedAt = "page-"+hex.EncodeToString(random), s.productID, message.AcceptedAt.UTC()
	lock, held, err := s.lock(message.ID)
	if err != nil {
		return nil, err
	}
	if !held {
		return nil, errors.New("another process holds the message just accepted")
	}
	h := &HeldPageMessage{store: s, lock: lock}
	h.kept, _ = pageMessageKind.Load(message.ID, nil, &message)
	if err := h.save(message); err != nil {
		// A save can fail after the file is in place, so what may be there is
		// removed: a message refused must never be sent.
		h.message = message
		return nil, errors.Join(err, h.Remove())
	}
	return h, nil
}

// Take takes the lock on a message and reads it again. It answers false where
// another process holds it, or where it has gone.
func (s *PageMessageStore) Take(id string) (*HeldPageMessage, bool, error) {
	if !pageMessageIDPattern.MatchString(id) {
		return nil, false, errors.New("the message's identity is invalid")
	}
	lock, held, err := s.lock(id)
	if err != nil || !held {
		return nil, false, err
	}
	h := &HeldPageMessage{store: s, lock: lock, message: PageMessage{ID: id}}
	message, kept, err := s.read(id, true)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, h.Remove()
	}
	if err != nil {
		return nil, false, errors.Join(err, h.Release())
	}
	h.message, h.kept = message, kept
	return h, true, nil
}

func (s *PageMessageStore) lock(id string) (*os.File, bool, error) {
	var file *os.File
	if err := s.pinned(func(root *repowrite.PinnedRoot) (err error) {
		file, err = root.OpenLock(id+".lock", 0o600)
		return err
	}); err != nil {
		return nil, false, fmt.Errorf("open the lock on message %s: %w", id, err)
	}
	held, err := tryLockStateFile(file)
	if err != nil || !held {
		return nil, false, errors.Join(err, closeStateFile(file))
	}
	return file, true, nil
}

func (s *PageMessageStore) pinned(do func(*repowrite.PinnedRoot) error) error {
	root, err := pinStateRoot(s.root, s.anchor)
	if err != nil {
		return err
	}
	return errors.Join(do(root), root.Close())
}

// Message is the message as its file now holds it.
func (h *HeldPageMessage) Message() PageMessage { return h.message }

// Attempt writes that sending has begun.
func (h *HeldPageMessage) Attempt(attempt PageMessageAttempt) error {
	message := h.message
	message.Attempt = &attempt
	return h.save(message)
}

// End writes how the message ended without being recorded.
func (h *HeldPageMessage) End(ending PageMessageEnding) error {
	message := h.message
	ending.At = ending.At.UTC()
	message.Ending = &ending
	return h.save(message)
}

func (h *HeldPageMessage) save(message PageMessage) error {
	if err := message.validate(); err != nil {
		return fmt.Errorf("a message sent from a document's page is not kept: %w", err)
	}
	encoded, err := h.kept.Save(message)
	if err != nil {
		return err
	}
	if len(encoded) > maxEncodedStateBytes {
		return fmt.Errorf("a message sent from a document's page is %d bytes as kept, limit is %d", len(encoded), maxEncodedStateBytes)
	}
	if err := h.store.pinned(func(root *repowrite.PinnedRoot) error {
		if err := root.ReplaceFile(message.ID+".json", encoded, 0o600); err != nil {
			return err
		}
		return root.Sync()
	}); err != nil {
		return fmt.Errorf("save the message sent from a document's page: %w", err)
	}
	h.message = message
	return nil
}

// Remove removes the message's file, then its lock file, and lets the lock go.
// A file that could not be removed keeps its lock file.
func (h *HeldPageMessage) Remove() error {
	err := h.store.pinned(func(root *repowrite.PinnedRoot) error {
		for _, name := range []string{h.message.ID + ".json", h.message.ID + ".lock"} {
			if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err := root.Sync(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		err = fmt.Errorf("remove the message sent from a document's page: %w", err)
	}
	return errors.Join(err, h.Release())
}

// Release lets the lock go. Releasing twice does nothing more.
func (h *HeldPageMessage) Release() error {
	if h == nil || h.lock == nil {
		return nil
	}
	lock := h.lock
	h.lock = nil
	return releaseStateFile(lock)
}

// PageMessageField is the field an operator.message or message.tried_again
// event carries for a message sent from a document's page.
const PageMessageField = "page_message"

// PageMessageMark is what that field holds.
type PageMessageMark struct {
	ID         string    `json:"id"`
	AcceptedAt time.Time `json:"accepted_at"`
}

// PageMessageMarkOf is the mark an event carries, and false where it has none.
func PageMessageMarkOf(event execution.Event) (PageMessageMark, bool) {
	var payload struct {
		Mark PageMessageMark `json:"page_message"`
	}
	if (event.Type != execution.EventOperatorMessage && event.Type != execution.EventMessageTriedAgain) ||
		len(event.Payload) == 0 || json.Unmarshal(event.Payload, &payload) != nil {
		return PageMessageMark{}, false
	}
	return payload.Mark, payload.Mark.ID != ""
}

// LogBytes is how many bytes one conversation's log holds, none where it has
// no log yet.
func (s *ConversationStore) LogBytes(conversationID string) (int64, error) {
	path, err := s.eventPathForConversation(conversationID)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("inspect the conversation's log: %w", err)
	}
	return info.Size(), nil
}

// PageMessageArrived reports whether the log an attempt names holds the
// message with this identity after the byte the attempt names. An error is
// that it cannot be told: the log is missing, is shorter than the attempt
// says, or has a line in that stretch that cannot be read.
func (s *ConversationStore) PageMessageArrived(attempt PageMessageAttempt, id string) (bool, error) {
	path, err := s.eventPathForConversation(attempt.ConversationID)
	if err != nil {
		return false, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("the log of conversation %s is missing", attempt.ConversationID)
	}
	if err != nil {
		return false, fmt.Errorf("the log of conversation %s could not be opened: %w", attempt.ConversationID, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return false, fmt.Errorf("the log of conversation %s could not be inspected: %w", attempt.ConversationID, err)
	}
	if info.Size() < attempt.LogBytes {
		return false, fmt.Errorf("the log of conversation %s is shorter than when the message was being sent", attempt.ConversationID)
	}
	if _, err := file.Seek(attempt.LogBytes, io.SeekStart); err != nil {
		return false, fmt.Errorf("the log of conversation %s could not be read: %w", attempt.ConversationID, err)
	}
	arrived := false
	skipped, _, err := scanLogFrom(file, maxEncodedEventBytes, logCursor{offset: attempt.LogBytes}, false, func(line []byte) error {
		event, err := execution.DecodeEvent(line)
		if err != nil {
			return err
		}
		if mark, ok := PageMessageMarkOf(event); ok && mark.ID == id {
			arrived = true
		}
		return nil
	})
	switch {
	case arrived:
		return true, nil
	case err != nil:
		return false, fmt.Errorf("the log of conversation %s could not be read: %w", attempt.ConversationID, err)
	case len(skipped) > 0:
		return false, fmt.Errorf("a line written to the log of conversation %s since the message was being sent could not be read: %s", attempt.ConversationID, skipped[0].Problem)
	}
	return false, nil
}
