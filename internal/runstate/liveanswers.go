package runstate

// The last answer `yoyo item live` gave for each work item, kept for a few
// minutes so several readers asking at once run the factory's live check once
// (docs/designs/director.md, section 8).
//
// It is a cache, as that design rules, not a record of waiting work: nothing
// waits on it, nothing is owed through it, and losing it costs one more run of
// the check. An answer older than its freshness is judged again rather than
// read.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// LiveAnswerSchemaVersion is the shape of a kept answer.
const LiveAnswerSchemaVersion = 1

const liveAnswersDirectory = "item-live"

// liveAnswerLockWait bounds how long one reader waits behind another judging
// the same item: longer than one live check may run, so a reader queued
// behind a check that uses its whole limit still gets that check's answer.
const liveAnswerLockWait = 90 * time.Second

// The answers `yoyo item live` gives.
const (
	LiveNotLanded     = "not_landed"
	LiveLandedNotLive = "landed_not_live"
	LiveLive          = "live"
	LiveCheckFailed   = "check_failed"
)

// LiveAnswer is one answer for one work item.
type LiveAnswer struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	WorkItemID    string           `json:"work_item_id"`
	// Answer is one of LiveNotLanded, LiveLandedNotLive, LiveLive or
	// LiveCheckFailed.
	Answer string `json:"answer"`
	// Release is the setting the answer was judged under, with its command
	// where it has one, so a changed setting is never answered from an answer
	// the old one gave.
	Release string `json:"release"`
	// Commit is the landed commit, empty where nothing landed.
	Commit   string    `json:"commit,omitempty"`
	JudgedAt time.Time `json:"judged_at"`
	// Detail says, in words, why: who recorded the change live, or why the
	// check failed.
	Detail string `json:"detail,omitempty"`
}

func (a LiveAnswer) Validate() error {
	var problems []error
	switch a.Answer {
	case LiveNotLanded, LiveLandedNotLive, LiveLive, LiveCheckFailed:
	default:
		problems = append(problems, fmt.Errorf("answer %q is not one yoyo item live gives", a.Answer))
	}
	if strings.TrimSpace(a.WorkItemID) == "" {
		problems = append(problems, errors.New("work item is required"))
	}
	if a.JudgedAt.IsZero() {
		problems = append(problems, errors.New("judged_at is required"))
	}
	return errors.Join(problems...)
}

// LiveAnswerStore keeps the last answer for each work item of one product.
type LiveAnswerStore struct {
	stateRoot string
	anchor    string
	productID domain.ProductID
}

func NewLiveAnswerStore(root string, productID domain.ProductID) (*LiveAnswerStore, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("state root must be an absolute path")
	}
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	root, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, fmt.Errorf("resolve the kept live answers' state root: %w", err)
	}
	return &LiveAnswerStore{stateRoot: root, anchor: anchor, productID: productID}, nil
}

// Answer is the kept answer for workItemID where one judged under release is
// younger than fresh at now, and otherwise what judge says, which it keeps.
// Readers asking about one item wait for each other, so while one is judging
// the next is given its answer rather than judging again. It says whether the
// answer was the kept one.
func (s *LiveAnswerStore) Answer(ctx context.Context, workItemID, release string, fresh time.Duration, now func() time.Time,
	judge func(context.Context) (LiveAnswer, error)) (LiveAnswer, bool, error) {
	id := strings.TrimSpace(workItemID)
	if id == "" {
		return LiveAnswer{}, false, errors.New("a work item is required")
	}
	root, err := pinStateRoot(s.stateRoot, s.anchor)
	if err != nil {
		return LiveAnswer{}, false, fmt.Errorf("pin the kept live answers' state root: %w", err)
	}
	defer root.Close()
	directory := filepath.Join(filepath.FromSlash(home.ProductDirectoryWithin(s.stateRoot, string(s.productID))), liveAnswersDirectory)
	if err := root.MakeDirectory(directory, 0o700); err != nil {
		return LiveAnswer{}, false, fmt.Errorf("create the kept live answers' directory: %w", err)
	}
	key := liveAnswerKey(id)
	lock, err := root.OpenLock(filepath.Join(directory, key+".lock"), 0o600)
	if err != nil {
		return LiveAnswer{}, false, err
	}
	defer closeStateFile(lock)
	waitCtx, cancel := context.WithTimeout(ctx, liveAnswerLockWait)
	defer cancel()
	if err := lockStateFile(waitCtx, lock); err != nil {
		return LiveAnswer{}, false, fmt.Errorf("wait for another reader judging whether %s is live: %w", id, err)
	}
	defer unlockStateFile(lock)

	file := filepath.Join(directory, key+".json")
	if kept, found := s.read(root, file); found && kept.WorkItemID == id && kept.Release == release {
		if age := now().Sub(kept.JudgedAt); age >= 0 && age < fresh {
			return kept, true, nil
		}
	}
	answer, err := judge(ctx)
	if err != nil {
		return LiveAnswer{}, false, err
	}
	answer.SchemaVersion = LiveAnswerSchemaVersion
	answer.ProductID = s.productID
	answer.WorkItemID = id
	answer.Release = release
	if err := answer.Validate(); err != nil {
		return LiveAnswer{}, false, err
	}
	encoded, err := encodeRecord("kept live answer", answer)
	if err != nil {
		return LiveAnswer{}, false, err
	}
	if err := root.Unchanged(); err != nil {
		return LiveAnswer{}, false, err
	}
	if err := root.WriteFile(file, encoded, 0o600, false); err != nil {
		return LiveAnswer{}, false, fmt.Errorf("keep the live answer for %s: %w", id, err)
	}
	return answer, false, root.Unchanged()
}

// read is the kept answer in file. One that cannot be read is no answer: it is
// judged again and replaced, which is all a cache owes.
func (s *LiveAnswerStore) read(root *repowrite.PinnedRoot, file string) (LiveAnswer, bool) {
	encoded, err := root.ReadFile(file)
	if err != nil || len(encoded) > maxEncodedStateBytes {
		return LiveAnswer{}, false
	}
	var answer LiveAnswer
	if _, err := decodeTolerating(encoded, &answer); err != nil || answer.Validate() != nil || answer.ProductID != s.productID {
		return LiveAnswer{}, false
	}
	return answer, true
}

// liveAnswerKey is the file name for one item: a digest, so any identifier is
// a safe name and no two items share one.
func liveAnswerKey(id string) string {
	digest := sha256.Sum256([]byte(id))
	return hex.EncodeToString(digest[:16])
}
