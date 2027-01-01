package epicprogress

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/recordjson"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// lockWait bounds the wait for the lock, which is held for at most three small
// writes; epicscope.LockWait says why it is as long as it is.
const lockWait = epicscope.LockWait

// ErrResultUnknown is a paid call that was reserved and whose result cannot be
// known. Status says so and the development manager decides.
var ErrResultUnknown = errors.New("the result of a reserved call cannot be known")

// Store writes the two files. No operator's command opens one, and no role's
// block reaches one (onlywriter_test.go).
type Store struct {
	stateRoot string
	product   domain.ProductID
	now       func() time.Time
	// ended says whether the tracker holds an item closed, or holds none under
	// the identifier. Nil asks nothing, and a correcting piece once written is
	// then never replaced.
	ended func(id string) (bool, error)
}

// Open opens the two files for the harness's writes.
func Open(stateRoot string, product domain.ProductID) (*Store, error) {
	if err := place(stateRoot, product); err != nil {
		return nil, err
	}
	return &Store{stateRoot: filepath.Clean(stateRoot), product: product, now: time.Now}, nil
}

// WithClock is the same store stamping its writes from now rather than the real
// clock, for a caller whose own clock the stamps are compared against. A nil
// clock leaves the store as it is.
func (s *Store) WithClock(now func() time.Time) *Store {
	if now == nil {
		return s
	}
	clocked := *s
	clocked.now = now
	return &clocked
}

// WithEnded is the same store asking ended whether the piece a correction
// already names was closed, or left the tracker, before it joined, so that the
// development manager may write another piece in its place. A nil ended leaves
// the store as it is.
func (s *Store) WithEnded(ended func(id string) (bool, error)) *Store {
	if ended == nil {
		return s
	}
	asking := *s
	asking.ended = ended
	return &asking
}

// endedPiece is the piece the correction written(entry) names where it was
// closed, or left the tracker, before it joined, or a role left it out, and empty
// where there is none or nothing is wired to ask. It asks the tracker, so it is read before the lock
// is taken, and the write under the lock accepts a new piece only in place of
// this same one.
func (s *Store) endedPiece(epic string, written func(Entry) *Correction) (string, error) {
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil {
		return "", err
	}
	view, named, err := s.openNamed(record, epic)
	if err != nil {
		return "", err
	}
	entry, _ := view.Entry(Of(named))
	owed := written(entry)
	if owed == nil || owed.Piece == "" || entry.in(owed.Piece) {
		return "", nil
	}
	if entry.LeftOut(owed.Piece) {
		return owed.Piece, nil
	}
	if s.ended == nil {
		return "", nil
	}
	ended, err := s.ended(owed.Piece)
	if err != nil {
		return "", fmt.Errorf("whether %s, the piece already written for this correction, was closed could not be read: %w", owed.Piece, err)
	}
	if !ended {
		return "", nil
	}
	return owed.Piece, nil
}

// checkCorrection is the correction owed for a check of the entry, where one is.
func checkCorrection(checkID string) func(Entry) *Correction {
	return func(entry Entry) *Correction {
		if at := slices.IndexFunc(entry.Checks, func(check Check) bool { return check.ID == checkID }); at >= 0 {
			return entry.Checks[at].Owed
		}
		return nil
	}
}

// commentCorrection is the correction owed for a review comment of the entry,
// where one is.
func commentCorrection(commentID string) func(Entry) *Correction {
	return func(entry Entry) *Correction {
		comment, _ := entry.Comment(commentID)
		return comment.Owed
	}
}

// Begin writes a naming's empty entry and lists it, before the harness first
// acts on it. One that was begun is left as it is.
func (s *Store) Begin(naming Naming) error {
	return s.change(naming, func(*Entry) error { return errUnchanged })
}

// Join records that a piece joined an open epic. The operator's record is held
// still meanwhile, so an act of the operator cannot take the item between the
// check that it is free and the write.
func (s *Store) Join(epic string, piece Joined) error {
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		named, found := record.Named(epic)
		if !found || !named.Open() {
			return fmt.Errorf("epic %s is not open", epic)
		}
		if named.TakenOut(piece.WorkItemID) {
			return fmt.Errorf("the operator took work item %s out of epic %s, so it cannot join it again", piece.WorkItemID, epic)
		}
		view, err := Read(s.stateRoot, s.product, record)
		if err != nil {
			return err
		}
		if entry, _ := view.Entry(Of(named)); entry.Full(named) != "" {
			return fmt.Errorf("work item %s cannot join epic %s: %s", piece.WorkItemID, epic, entry.Full(named))
		}
		if holders := view.Holders(piece.WorkItemID); len(holders) > 0 {
			return fmt.Errorf("work item %s is already in epic %s, which has not ended", piece.WorkItemID, holders[0].WorkItemID)
		}
		return s.change(Of(named), func(entry *Entry) error {
			entry.Joined = append(entry.Joined, piece)
			return nil
		})
	})
}

// Ask records a piece that may join, made from a member of an open epic. One that
// is already recorded, or in an open epic, is left as it is.
func (s *Store) Ask(naming Naming, piece Piece) error {
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, epic, err := s.open(record, naming)
		if err != nil {
			return err
		}
		entry, _ := view.Entry(naming)
		if comment, correcting := entry.CorrectingComment(piece.WorkItemID); correcting {
			piece.From = FromComment(comment.ID)
		} else if check, correcting := entry.Correcting(piece.WorkItemID); correcting {
			piece.From = FromCheck(check.ID)
		} else if !slices.Contains(view.Items(epic), piece.From) {
			return fmt.Errorf("work item %s is not in epic %s, so a piece of it cannot join", piece.From, epic.WorkItemID)
		}
		if len(view.Holders(piece.WorkItemID)) > 0 {
			return nil
		}
		piece.At, piece.Outcome = s.now().UTC(), nil
		return s.change(naming, func(entry *Entry) error {
			if entry.piece(piece.WorkItemID) >= 0 {
				return errUnchanged
			}
			entry.Pieces = append(entry.Pieces, piece)
			return nil
		})
	})
}

// Judged records what became of a piece that was asked about, and lets it join in
// the same write where the judgment says it may and nothing has happened since
// that keeps it out. The operator's record is held still meanwhile, as in Join.
func (s *Store) Judged(naming Naming, item string, outcome Outcome) error {
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, epic, err := s.open(record, naming)
		if err != nil {
			return err
		}
		return s.change(naming, func(entry *Entry) error {
			at := entry.piece(item)
			if at < 0 {
				return fmt.Errorf("work item %s was not asked about", item)
			}
			piece := &entry.Pieces[at]
			if piece.Outcome != nil {
				return errUnchanged
			}
			outcome.At = s.now().UTC()
			joins := outcome.Answer == AnswerInside
			switch holders := view.Holders(item); {
			case entry.Has(item):
				// A later judgment of a piece that joined keeps its one place.
				joins = false
			case !joins:
			case len(holders) > 0:
				joins = false
				outcome.Why = "it was already in epic " + holders[0].WorkItemID
			case epic.TakenOut(item):
				joins = false
				outcome.Answer, outcome.Why = AnswerTakenOut, "the operator took it out, so it cannot join"
			case !entry.madeInside(view.Items(epic), *piece):
				joins = false
				outcome.Answer, outcome.Why = AnswerOutside, piece.From+", which it was made from, is no longer in the epic"
			case entry.Full(epic) != "":
				joins = false
				outcome.Answer, outcome.Why = AnswerLimit, entry.Full(epic)
			}
			piece.Outcome = &outcome
			if joins {
				entry.Joined = append(entry.Joined, Joined{WorkItemID: item, From: piece.From, Judgment: piece.Judgment + ": " + outcome.Why, Session: outcome.Session, At: outcome.At})
			}
			// A judgment made once more answers the question it carries where it
			// was inside, and otherwise leaves that question standing.
			switch reread := piece.Reread; {
			case reread == nil:
			case outcome.Answer == AnswerInside:
				reread.Answered = true
			case piece.asksQuestion():
				piece.Question = reread.Question
			}
			return nil
		})
	})
}

// Rejudge begins a new judgment of a piece's text, under a new reservation, once
// its latest judgment is settled and no judgment judged that text. The latest is
// kept among the earlier ones. A piece a role left out is judged no more.
func (s *Store) Rejudge(naming Naming, item, judgment, digest string) error {
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		if _, _, err := s.open(record, naming); err != nil {
			return err
		}
		return s.changePiece(naming, item, func(piece *Piece) error {
			if piece.Outcome == nil {
				return fmt.Errorf("the judgment of work item %s is not settled", item)
			}
			if _, judged := piece.JudgedAs(digest); judged || digest == "" || judgment == "" {
				return errUnchanged
			}
			if decided, made := piece.Decided(); made && decided.Answer == AnswerOutside {
				return errUnchanged
			}
			piece.Earlier = append(piece.Earlier, EarlierJudgment{Judgment: piece.Judgment, Digest: piece.Digest, Outcome: *piece.Outcome, Question: piece.Question})
			piece.Judgment, piece.Digest, piece.Outcome, piece.Question, piece.Answered, piece.Seen = judgment, digest, nil, "", nil, nil
			// Every judgment this build makes is given the text of what the piece
			// came from (internal/epicjoin).
			piece.WithSource, piece.Reread = true, nil
			return nil
		})
	})
}

// Reread begins the one judgment made once more, under a new reservation, of a
// piece whose latest judgment was outside or cannot tell, made without the text
// of what it came from, and whose question has no recorded handling
// (Piece.MayReread). The latest is kept among the earlier ones, and its question
// is carried, so that judged outside again the same report stands.
func (s *Store) Reread(naming Naming, item, judgment string) error {
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		if _, _, err := s.open(record, naming); err != nil {
			return err
		}
		return s.changePiece(naming, item, func(piece *Piece) error {
			if !piece.MayReread() || judgment == "" {
				return errUnchanged
			}
			piece.Earlier = append(piece.Earlier, EarlierJudgment{Judgment: piece.Judgment, Digest: piece.Digest, Outcome: *piece.Outcome, Question: piece.Question})
			piece.Reread = &Reread{Question: piece.Question}
			piece.Judgment, piece.Outcome, piece.Question, piece.Seen, piece.WithSource = judgment, nil, "", nil, true
			return nil
		})
	})
}

// JoinForRoom lets in a piece a reviewer judged inside and turned away for the limit
// alone, once there is room (View.HasRoomAgain) and while its text is the one that
// was judged. It makes no judgment. joined is false, and nothing is written, where it
// may not join now. A question filed about the piece is answered by its joining.
func (s *Store) JoinForRoom(naming Naming, item, digest string) (joined bool, err error) {
	err = epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, epic, err := s.open(record, naming)
		if err != nil {
			return err
		}
		return s.change(naming, func(entry *Entry) error {
			at := entry.piece(item)
			if at < 0 || entry.Pieces[at].Digest != digest || !view.HasRoomAgain(epic, entry.Pieces[at]) {
				return errUnchanged
			}
			piece := &entry.Pieces[at]
			piece.Earlier = append(piece.Earlier, EarlierJudgment{Judgment: piece.Judgment, Digest: piece.Digest, Outcome: *piece.Outcome, Question: piece.Question})
			inside := Outcome{At: s.now().UTC(), Answer: AnswerInside, Session: piece.Outcome.Session,
				Why: "a reviewer judged it inside the epic while there was no room for it, and there is room now"}
			if piece.Question != "" {
				piece.Reread = &Reread{Question: piece.Question, Answered: true}
			}
			piece.Outcome, piece.Question, piece.Answered, piece.WithSource = &inside, "", nil, true
			entry.Joined = append(entry.Joined, Joined{WorkItemID: item, From: piece.From, Judgment: piece.Judgment + ": " + inside.Why, Session: inside.Session, At: inside.At})
			joined = true
			return nil
		})
	})
	return joined && err == nil, err
}

// CopyLate copies the text of a member that has no copy in the operator's
// record into the naming's entry, once, and answers the copy that stands, which
// is this one or one made before. A later edit of the member changes nothing.
func (s *Store) CopyLate(naming Naming, item string, text epicscope.Text) (epicscope.Text, error) {
	standing := text
	err := epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		_, epic, err := s.open(record, naming)
		if err != nil {
			return err
		}
		if kept, copied := epic.MemberText(item); copied {
			standing = kept
			return nil
		}
		if !epic.Has(item) {
			return fmt.Errorf("work item %s is not a member of epic %s", item, naming.WorkItemID)
		}
		return s.change(naming, func(entry *Entry) error {
			if kept, _, found := entry.MemberText(epic, item); found {
				standing = kept
				return errUnchanged
			}
			entry.CopiedLate = append(entry.CopiedLate, CopiedLate{WorkItemID: item, Text: text, At: s.now().UTC()})
			return nil
		})
	})
	return standing, err
}

// Questioned writes the identifier of the report that puts a piece's latest
// judgment to the Lead Product Manager, before that report is filed. It answers
// the identifier that stands, which is this one or one written before.
func (s *Store) Questioned(naming Naming, item, judgment, report string) (string, error) {
	standing := report
	err := s.changePiece(naming, item, func(piece *Piece) error {
		if piece.Judgment != judgment || !piece.asksQuestion() {
			return fmt.Errorf("the latest judgment of work item %s is not %s of outside or cannot tell", item, judgment)
		}
		if piece.Question != "" {
			standing = piece.Question
			return errUnchanged
		}
		piece.Question = report
		return nil
	})
	return standing, err
}

// ScopeAnswered writes the Lead Product Manager's recorded handling of the
// question about scope a piece's latest judgment put to her: when it was
// recorded, and the operator's reason and what it said, where it recorded that
// only he can act. An answer already written is left as it is.
func (s *Store) ScopeAnswered(naming Naming, item, reportID, reason string, recorded time.Time, operator ownership.OperatorReason) error {
	if recorded.IsZero() || operator.Valid() && strings.TrimSpace(reason) == "" {
		return errors.New("when the handling was recorded, and its reason where it names the operator, are required")
	}
	return s.changePiece(naming, item, func(piece *Piece) error {
		switch {
		case piece.Question != reportID || reportID == "":
			return fmt.Errorf("the latest judgment of work item %s did not ask its question in %s", item, reportID)
		case piece.Answered != nil:
			return errUnchanged
		}
		answer := ScopeAnswer{At: recorded.UTC()}
		if operator.Valid() {
			answer.Operator, answer.Says = operator, strings.TrimSpace(reason)
		}
		piece.Answered = &answer
		return nil
	})
}

// OperatorAsked writes the identifier of the one question the harness puts to the
// operator about a piece, once the Lead Product Manager's handling of its question
// about scope named him, before that question is filed. It answers the question
// that stands, which is this one or one written before.
func (s *Store) OperatorAsked(naming Naming, item string, asked OperatorQuestion) (OperatorQuestion, error) {
	if !report.ValidID(asked.Report) || asked.At.IsZero() {
		return OperatorQuestion{}, errors.New("the question to the operator needs a report identifier and a time")
	}
	standing := asked
	err := s.changePiece(naming, item, func(piece *Piece) error {
		switch answer := piece.Answered; {
		case answer == nil || answer.Operator == "":
			return fmt.Errorf("the Lead Product Manager's answer about work item %s does not name the operator", item)
		case answer.Asked != nil:
			standing = *answer.Asked
			return errUnchanged
		}
		asked.At = asked.At.UTC()
		piece.Answered.Asked = &asked
		return nil
	})
	return standing, err
}

// SawText writes when a text no judgment judged was first seen, while the piece
// waits on its question. A text already seen keeps its first time.
func (s *Store) SawText(naming Naming, item, digest string) error {
	return s.changePiece(naming, item, func(piece *Piece) error {
		if _, seen := piece.SeenAt(digest); seen || digest == "" {
			return errUnchanged
		}
		piece.Seen = append(piece.Seen, Seen{Digest: digest, At: s.now().UTC()})
		return nil
	})
}

func (s *Store) changePiece(naming Naming, item string, apply func(*Piece) error) error {
	return s.change(naming, func(entry *Entry) error {
		at := entry.piece(item)
		if at < 0 {
			return fmt.Errorf("work item %s was not asked about", item)
		}
		return apply(&entry.Pieces[at])
	})
}

// CommentRead writes a change request on a member's pull request, under the
// forge's identifier, with the identifier its judgment will be reserved under,
// before anything is done with it. It answers the comment that stands, which is
// this one or one written before, whose judgment is then the one to make.
func (s *Store) CommentRead(naming Naming, comment Comment) (Comment, error) {
	if comment.ID == "" || comment.Judgment == "" || !beads.ValidIssueID(comment.Member) {
		return Comment{}, errors.New("a review comment needs the forge's identifier, its member and the identifier of its judgment")
	}
	standing := comment
	err := epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, epic, err := s.open(record, naming)
		if err != nil {
			return err
		}
		if !slices.Contains(view.Items(epic), comment.Member) {
			return fmt.Errorf("work item %s is not in epic %s", comment.Member, epic.WorkItemID)
		}
		return s.change(naming, func(entry *Entry) error {
			if kept, found := entry.Comment(comment.ID); found {
				standing = kept
				return errUnchanged
			}
			standing.At, standing.Outcome, standing.Question = s.now().UTC(), nil, ""
			standing.Became = "read; judgment " + comment.Judgment + " is owed before any repair"
			entry.Comments = append(entry.Comments, standing)
			return nil
		})
	})
	return standing, err
}

// CommentJudged writes what the judgment of a review comment answered. One
// already answered is left as it is.
func (s *Store) CommentJudged(naming Naming, id string, outcome Outcome) error {
	outcome.At = s.now().UTC()
	return s.changeComment(naming, id, func(comment *Comment) error {
		if comment.Outcome != nil {
			return errUnchanged
		}
		comment.Outcome = &outcome
		comment.Became = fmt.Sprintf("judged %s by %s, so the existing repair from pull request feedback answers it on pull request #%d", outcome.Answer, comment.Judgment, comment.PullRequest)
		if outcome.Answer.Asks() {
			comment.Became = fmt.Sprintf("judged %s by %s, so no repair starts and it is a question about scope", outcome.Answer, comment.Judgment)
		}
		return nil
	})
}

// CommentQuestioned writes the identifier of the report that puts a review
// comment judged outside, or that could not be told, to the Lead Product
// Manager, before that report is filed. It answers the identifier that stands.
func (s *Store) CommentQuestioned(naming Naming, id, report string) (string, error) {
	standing := report
	err := s.changeComment(naming, id, func(comment *Comment) error {
		if comment.Outcome == nil || !comment.Outcome.Answer.Asks() {
			return fmt.Errorf("review comment %s was not judged outside or could not be told", id)
		}
		if comment.Question != "" {
			standing = comment.Question
			return errUnchanged
		}
		comment.Question = report
		return nil
	})
	return standing, err
}

// MergedCommentRead writes feedback on a member's merged pull request, under the
// forge's identifier, with the one correction it owes, before anything else is
// done with it: the development manager then writes the piece. It answers the
// comment that stands and whether this write made it, so the same comment read
// twice, or again after a restart, owes one correction.
func (s *Store) MergedCommentRead(naming Naming, comment Comment, missing string) (Comment, bool, error) {
	if comment.ID == "" || comment.PullRequest <= 0 || !beads.ValidIssueID(comment.Member) || strings.TrimSpace(missing) == "" {
		return Comment{}, false, errors.New("feedback on a merged pull request needs the forge's identifier, its member, its pull request and what it asks")
	}
	standing, made := comment, false
	err := epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, epic, err := s.open(record, naming)
		if err != nil {
			return err
		}
		if !slices.Contains(view.Items(epic), comment.Member) {
			return fmt.Errorf("work item %s is not in epic %s", comment.Member, epic.WorkItemID)
		}
		return s.change(naming, func(entry *Entry) error {
			if kept, found := entry.Comment(comment.ID); found {
				standing = kept
				return errUnchanged
			}
			standing.At, standing.Judgment, standing.Outcome, standing.Question = s.now().UTC(), "", nil, ""
			standing.Owed = &Correction{Missing: strings.TrimSpace(missing), At: standing.At}
			standing.Became = fmt.Sprintf("read on merged pull request #%d of %s while the epic was open and not delivered, so one correcting piece is owed for it, for the development manager to write", comment.PullRequest, comment.Member)
			entry.Comments = append(entry.Comments, standing)
			made = true
			return nil
		})
	})
	return standing, made, err
}

// DeliveredCommentRead writes feedback on a member's merged pull request read once
// the epic was delivered, under the forge's identifier, before anything else is
// done with it. It answers the comment that stands, which for one read before
// says whether its item was filed already, so the same comment read twice, or
// again after a restart, files one item. A comment first read while the epic was
// not delivered keeps the correcting piece it owes and becomes no item.
func (s *Store) DeliveredCommentRead(naming Naming, comment Comment, says string) (Comment, error) {
	if comment.ID == "" || comment.PullRequest <= 0 || !beads.ValidIssueID(comment.Member) || strings.TrimSpace(says) == "" {
		return Comment{}, errors.New("feedback on a merged pull request needs the forge's identifier, its member, its pull request and what it says")
	}
	standing := comment
	err := epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, epic, err := s.open(record, naming)
		if err != nil {
			return err
		}
		if !slices.Contains(view.Items(epic), comment.Member) {
			return fmt.Errorf("work item %s is not in epic %s", comment.Member, epic.WorkItemID)
		}
		return s.change(naming, func(entry *Entry) error {
			if kept, found := entry.Comment(comment.ID); found {
				standing = kept
				return errUnchanged
			}
			standing.At, standing.Judgment, standing.Outcome, standing.Question, standing.Owed = s.now().UTC(), "", nil, "", nil
			standing.Later = &Later{Says: strings.TrimSpace(says)}
			standing.Became = fmt.Sprintf("read on merged pull request #%d of %s once the epic was delivered, so it becomes one item that starts nothing, for the Lead Product Manager", comment.PullRequest, comment.Member)
			entry.Comments = append(entry.Comments, standing)
			return nil
		})
	})
	return standing, err
}

// DeliveredCommentFiled writes the item filed for feedback after delivery into
// its comment. Writing the same item again changes nothing, and a different one
// is refused, so a comment names one item.
func (s *Store) DeliveredCommentFiled(naming Naming, id, item string) error {
	if !beads.ValidIssueID(item) {
		return fmt.Errorf("%q is not a work item's identifier", item)
	}
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		if _, _, err := s.open(record, naming); err != nil {
			return err
		}
		return s.changeComment(naming, id, func(comment *Comment) error {
			switch {
			case comment.Later == nil:
				return fmt.Errorf("the review comment %s was not read after delivery", id)
			case comment.Later.Item == item:
				return errUnchanged
			case comment.Later.Item != "":
				return fmt.Errorf("the review comment %s already became %s", id, comment.Later.Item)
			}
			comment.Later.Item = item
			return nil
		})
	})
}

// commentOwedFor is why a piece may not be written for a review comment of an
// open epic, and nil where a correction is owed for it that names no piece, or
// names this one, or names ended, a piece closed before it joined.
func commentOwedFor(view View, epic epicscope.Epic, commentID, piece, ended string) error {
	entry, _ := view.Entry(Of(epic))
	comment, found := entry.Comment(commentID)
	switch {
	case !found:
		return fmt.Errorf("epic %s has read no review comment %s", epic.WorkItemID, commentID)
	case comment.Owed == nil:
		return fmt.Errorf("no correction is owed for the review comment %s of epic %s", commentID, epic.WorkItemID)
	case comment.Owed.Piece != "" && comment.Owed.Piece != piece && (comment.Owed.Piece != ended || entry.in(ended)):
		return fmt.Errorf("the correction owed for the review comment %s of epic %s has already been written, as %s", commentID, epic.WorkItemID, comment.Owed.Piece)
	case slices.Contains(comment.Owed.Closed, piece):
		return fmt.Errorf("%s was closed or left out, and another piece was written in its place in epic %s, so it cannot be written for the review comment %s again", piece, epic.WorkItemID, commentID)
	}
	return nil
}

// MayCorrectComment is why a piece correcting a review comment of the epic may not
// be written, and nil where it may: the epic is open and a correction is owed for
// the comment that no piece has been written for, or whose piece was closed
// before it joined.
func (s *Store) MayCorrectComment(epic, commentID string) error {
	ended, err := s.endedPiece(epic, commentCorrection(commentID))
	if err != nil {
		return err
	}
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil {
		return err
	}
	view, named, err := s.openNamed(record, epic)
	if err != nil {
		return err
	}
	return commentOwedFor(view, named, commentID, "", ended)
}

// CorrectingComment writes the piece written for a review comment's owed
// correction into that correction, and answers the note of fixed form to write on
// the piece after it. Writing the same piece again changes nothing. A piece
// written in place of one closed before it joined keeps that one in the
// correction's Closed.
func (s *Store) CorrectingComment(epic, commentID, piece string) (note string, err error) {
	ended, err := s.endedPiece(epic, commentCorrection(commentID))
	if err != nil {
		return "", err
	}
	err = epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, named, err := s.openNamed(record, epic)
		if err != nil {
			return err
		}
		if err := commentOwedFor(view, named, commentID, piece, ended); err != nil {
			return err
		}
		if holders := view.Holders(piece); len(holders) > 0 {
			return fmt.Errorf("work item %s is already in epic %s", piece, holders[0].WorkItemID)
		}
		return s.changeComment(Of(named), commentID, func(comment *Comment) error {
			note = CommentCorrectionNote(epic, *comment)
			if comment.Owed.Piece == piece {
				return errUnchanged
			}
			comment.Owed.replace(piece)
			return nil
		})
	})
	return note, err
}

// NotedComment writes that the note of fixed form is on the piece a review
// comment's correction names.
func (s *Store) NotedComment(epic, commentID string) error {
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil {
		return err
	}
	named, found := record.Named(epic)
	if !found || !named.Open() {
		return fmt.Errorf("%s is not an open epic the operator named", epic)
	}
	return s.changeComment(Of(named), commentID, func(comment *Comment) error {
		if comment.Owed == nil || comment.Owed.Piece == "" || comment.Owed.Noted {
			return errUnchanged
		}
		comment.Owed.Noted = true
		return nil
	})
}

func (s *Store) changeComment(naming Naming, id string, apply func(*Comment) error) error {
	return s.change(naming, func(entry *Entry) error {
		at := slices.IndexFunc(entry.Comments, func(c Comment) bool { return c.ID == id })
		if at < 0 {
			return fmt.Errorf("review comment %s was not read", id)
		}
		return apply(&entry.Comments[at])
	})
}

// open is a reading of one naming that has not ended.
func (s *Store) open(record epicscope.Record, naming Naming) (View, epicscope.Epic, error) {
	epic, found := record.Named(naming.WorkItemID)
	if !found || !epic.Open() || !Of(epic).same(naming) {
		return View{}, epic, fmt.Errorf("that naming of epic %s is not open", naming.WorkItemID)
	}
	view, err := Read(s.stateRoot, s.product, record)
	return view, epic, err
}

// Alone holds the making of judgments against every other process, so that two do
// not make the same call at once. Nothing is held where another process has it.
func (s *Store) Alone() (release func() error, held bool, err error) {
	root, err := runstate.PinStateRoot(s.stateRoot)
	if err != nil {
		return nil, false, fmt.Errorf("pin the state root: %w", err)
	}
	defer root.Close()
	product, err := root.OpenDirectory(filepath.FromSlash(home.ProductDirectoryWithin(root.Path(), string(s.product))))
	if err != nil {
		return nil, false, fmt.Errorf("open the product's state directory: %w", err)
	}
	defer product.Close()
	lock, err := product.OpenLock(judgingLockName, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("open the lock on joining judgments: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	release, err = runstate.LockFile(ctx, lock)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, false, nil
	}
	return release, err == nil, err
}

// Point reserves something whose reservation another durable record holds, such
// as a run's, before that record is made. The entry points to it, and no result
// is kept here.
func (s *Store) Point(naming Naming, id, purpose, heldBy string) error {
	if heldBy == "" {
		return errors.New("the record that holds the reservation is required")
	}
	_, _, err := s.reserve(naming, Reservation{ID: id, For: purpose, HeldBy: heldBy})
	return err
}

// ReserveRun reserves the start of a run in every epic the operator named that
// it is for, before the run's record is made: the one that holds its item, or,
// for a document, each that holds or is an item it answers. The run's record is
// what holds the reservation, so the entry points to it. While epic mode is off
// nothing is written. A run that is for no open epic is refused: one the decision
// allowed may have been ended since.
func (s *Store) ReserveRun(runID string, items []string) (RunStart, error) {
	return s.ReserveRunOf(runID, items, epicscope.DocumentWrite{}, false)
}

// RunStart is what reserving a run's start came to.
type RunStart struct {
	// Outside says the run may start while epic mode is on though it is for no
	// open epic, so nothing was written into any epic's progress. Whoever makes
	// the run's record says so on it (runstate.State.OutsideEpics).
	Outside bool

	withdraw func() error
}

// Withdraw takes back what was reserved, where the run's record was refused and
// so never made.
func (r RunStart) Withdraw() error {
	if r.withdraw == nil {
		return nil
	}
	return r.withdraw()
}

// ReserveRunOf is ReserveRun for a run that publishes the named write of a
// document. A write the operator let land while it serves no open epic
// (epicscope.Record.LetsLand) is for none of them, so nothing is reserved and
// it is not refused. For a write he let land, the run's start is recorded in
// the record of his answers here, before the run's own record is made and the
// run is handed the document (epicscope.RecordLandStart). letThrough
// says epic mode does not hold the run (runstate.State.LetThroughEpicMode):
// where it serves no open epic, nothing is reserved and it is not refused
// either. A run let start for no epic is answered as Outside.
func (s *Store) ReserveRunOf(runID string, items []string, document epicscope.DocumentWrite, letThrough bool) (RunStart, error) {
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil {
		return RunStart{}, err
	}
	if !record.On() {
		return RunStart{}, nil
	}
	view, err := Read(s.stateRoot, s.product, record)
	if err != nil {
		return RunStart{}, err
	}
	var reserved []Naming
	withdraw := func() error {
		var problems []error
		for _, naming := range reserved {
			problems = append(problems, s.change(naming, func(entry *Entry) error {
				entry.Reservations = slices.DeleteFunc(entry.Reservations, func(r Reservation) bool { return r.ID == runReservation(runID) })
				return nil
			}))
		}
		return errors.Join(problems...)
	}
	found := false
	problem := errors.New("it is in no open epic the operator named")
	for _, epic := range record.OpenEpics() {
		if !slices.ContainsFunc(append(view.Items(epic), epic.WorkItemID), func(item string) bool { return slices.Contains(items, item) }) {
			continue
		}
		// A document may answer a second epic whose progress can be read.
		if why := view.Unreadable(Of(epic)); why != "" {
			problem = fmt.Errorf("the progress of epic %s cannot be read: %s", epic.WorkItemID, why)
			continue
		}
		_, made, err := s.reserve(Of(epic), Reservation{ID: runReservation(runID), For: "run " + runID, HeldBy: "the record of run " + runID})
		if err != nil {
			return RunStart{}, errors.Join(err, withdraw())
		}
		found = true
		if made {
			reserved = append(reserved, Of(epic))
		}
	}
	if record.LetsLand(document) {
		letThrough = true
		if err := epicscope.RecordLandStart(s.stateRoot, s.product, document, runID, s.now()); err != nil {
			return RunStart{}, errors.Join(fmt.Errorf("record the start of the run that lands document %s: %w", document.DocumentID, err), withdraw())
		}
	}
	switch {
	case found:
		return RunStart{withdraw: withdraw}, nil
	case letThrough:
		return RunStart{Outside: true}, nil
	}
	return RunStart{}, problem
}

func runReservation(runID string) string { return "run:" + runID }

// Looked is what looking up a reserved call found.
type Looked int

const (
	// CannotTell is the zero value, so a look-up that says nothing sends nothing.
	CannotTell Looked = iota
	NotSent
	Found
)

// Call makes one paid call for an epic, once. It is reserved before send. A
// reservation already there is never sent again without looking it up first: a
// result kept, or found by lookUp, is the answer; one that was never sent is
// sent; and one that cannot be told is kept as unknown, with what lookUp says of
// it, and is ErrResultUnknown from then on. A send that fails leaves the reservation to be looked up. The
// caller makes sure no other process makes the same call at once.
func (s *Store) Call(naming Naming, id, purpose string, lookUp func() (string, Looked, error), send func() (string, error)) (string, error) {
	return s.call(naming, id, purpose, s.reserve, lookUp, send)
}

// CallWhileOpen is Call for a naming that has not ended. The reservation is made
// while the operator's record is held still, and is refused for a naming that has
// ended, was never made, or whose progress cannot be read, so nothing is paid for
// one whatever the one decision answered. Epic mode being off does not refuse it.
func (s *Store) CallWhileOpen(naming Naming, id, purpose string, lookUp func() (string, Looked, error), send func() (string, error)) (string, error) {
	reserve := func(naming Naming, reservation Reservation) (standing Reservation, made bool, err error) {
		err = epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
			view, _, err := s.open(record, naming)
			if err != nil {
				return err
			}
			if why := view.Unreadable(naming); why != "" {
				return fmt.Errorf("the progress of epic %s cannot be read: %s", naming.WorkItemID, why)
			}
			standing, made, err = s.reserve(naming, reservation)
			return err
		})
		return standing, made, err
	}
	return s.call(naming, id, purpose, reserve, lookUp, send)
}

func (s *Store) call(naming Naming, id, purpose string, reserve func(Naming, Reservation) (Reservation, bool, error), lookUp func() (string, Looked, error), send func() (string, error)) (string, error) {
	reserved, made, err := reserve(naming, Reservation{ID: id, For: purpose})
	if err != nil {
		return "", err
	}
	if reserved.HeldBy != "" {
		return "", fmt.Errorf("%s is already reserved in %s", id, reserved.HeldBy)
	}
	unknown := fmt.Errorf("%w: %s", ErrResultUnknown, purpose)
	if kept := reserved.Result; kept != nil && kept.Unknown {
		return "", unknown
	} else if kept != nil {
		return kept.Says, nil
	}
	if !made && reserved.Renewed {
		// Renewed after the report about its unknown result was handled, and not
		// sent since: it is sent once more, and is looked up as any reservation
		// once the write saying it is being sent is made.
		if err := s.sendingAgain(naming, id); err != nil {
			return "", err
		}
		made = true
	}
	if !made {
		says, looked, err := lookUp()
		if err != nil {
			return "", err
		}
		if looked == Found {
			return says, s.settle(naming, id, Result{Says: says})
		}
		if looked != NotSent {
			if says == "" {
				says = "nothing shows whether it was sent"
			}
			return "", errors.Join(unknown, s.settle(naming, id, Result{Says: says, Unknown: true}))
		}
	}
	says, err := send()
	if err != nil {
		return "", err
	}
	return says, s.settle(naming, id, Result{Says: says})
}

// Checked keeps a check of the whole epic, made under the reservation of the same
// identifier, with what it found worked out from its answers. Where every answer is
// met or taken out, the epic's delivered entry is written in the same write, with
// when and on what evidence; any other answer writes none. A check already kept is
// left as it is. It is refused for a naming that has ended, for a check with no
// answer or one missing what its answer needs, and for an answer of taken out that
// names no item the operator's record holds as taken out. An answer of taken out
// may name the item by its identifier alone or begin with it, as in "yoyodyne-x1,
// its title"; the identifier alone is kept.
//
// Where the answer itself is refused, the reservation's result is written in the
// same write as one whose answer could not be kept (Refused), so the check waits
// for the development manager rather than being started again, and the error is
// ErrAnswerRefused.
func (s *Store) Checked(naming Naming, check Check) (Check, error) {
	err := epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		_, epic, err := s.open(record, naming)
		if err != nil {
			return err
		}
		if strings.TrimSpace(check.Commit) == "" {
			return errors.New("a check of the whole epic needs the commit it read")
		}
		check.Findings = slices.Clone(check.Findings)
		var why error
		if len(check.Findings) == 0 {
			why = errors.New("it gave no answer for any thing the description asks")
		}
		for i, finding := range check.Findings {
			if finding.Answer == TakenOut {
				if item, named := epic.TakenOutNamed(finding.Removal); named {
					check.Findings[i].Removal, finding.Removal = item, item
				}
			}
			if !finding.valid() {
				why = fmt.Errorf("the answer to %q is not met, taken out, not met or cannot be told with what that answer needs", finding.Asks)
				break
			}
			if finding.Answer == TakenOut && !epic.TakenOut(finding.Removal) {
				why = fmt.Errorf("the answer to %q is that the operator took it out, and the operator's record holds no removal of %s from epic %s", finding.Asks, finding.Removal, naming.WorkItemID)
				break
			}
		}
		if why != nil {
			return errors.Join(fmt.Errorf("%w: %w", ErrAnswerRefused, why), s.refuse(naming, check.ID, why.Error()))
		}
		check.Found, check.At, check.Owed = FoundOf(check.Findings), s.now().UTC(), nil
		return s.change(naming, func(entry *Entry) error {
			if at := slices.IndexFunc(entry.Checks, func(kept Check) bool { return kept.ID == check.ID }); at >= 0 {
				check = entry.Checks[at]
				return errUnchanged
			}
			if reserved, found := entry.Reservation(check.ID); !found || reserved.Result == nil || reserved.Result.Unknown {
				return fmt.Errorf("the check %s was not reserved and answered", check.ID)
			}
			// Something missing owes one correction, for the first rounds only. After
			// them the Lead Product Manager decides, and nothing is owed.
			if check.Found == FoundNotMet && entry.Rounds(epic) < MaxRounds {
				check.Owed = &Correction{Missing: Missing(check), At: check.At, Outputs: check.Outputs}
			}
			entry.Checks = append(entry.Checks, check)
			if check.Passed() {
				entry.Deliveries = append(entry.Deliveries, Delivery{At: check.At, Evidence: evidence(check)})
			}
			return nil
		})
	})
	return check, err
}

// ErrAnswerRefused is a check of the whole epic whose answer was refused, so
// nothing of it was kept.
var ErrAnswerRefused = errors.New("the answer of the check of the whole epic was refused, so nothing of it was kept")

// RefusedSays begins what is written as the result of a check whose answer was
// refused.
const RefusedSays = "its answer was refused, so nothing of it was kept: "

// Refused writes that the answer to the check with the identifier id was refused,
// and why. The answer was given and could not be kept, so the call's result is
// written as one that cannot be known: the harness files the report that result
// owes to the development manager, status names it, and the check is made once
// more, under the same reservation, only once that report is handled, as for any
// paid call whose result cannot be known (docs/designs/epic-mode-design.md,
// section 9, step 2 of "The steps that needed a record"). A check started again under a new
// identifier with the same inputs would very likely be refused the same way.
func (s *Store) Refused(naming Naming, id, why string) error {
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		if _, _, err := s.open(record, naming); err != nil {
			return err
		}
		return s.refuse(naming, id, why)
	})
}

// refuse is Refused, under the lock already held. A check already kept, and a
// call with no answer or one whose result already cannot be known, are left as
// they are.
func (s *Store) refuse(naming Naming, id, why string) error {
	return s.change(naming, func(entry *Entry) error {
		if slices.ContainsFunc(entry.Checks, func(kept Check) bool { return kept.ID == id }) {
			return errUnchanged
		}
		at := slices.IndexFunc(entry.Reservations, func(r Reservation) bool { return r.ID == id })
		if at < 0 || entry.Reservations[at].Result == nil {
			return fmt.Errorf("the check %s was not reserved and answered", id)
		}
		if entry.Reservations[at].Result.Unknown {
			return errUnchanged
		}
		entry.Reservations[at].Result = &Result{At: s.now().UTC(), Says: RefusedSays + strings.TrimSpace(why), Unknown: true}
		return nil
	})
}

// AskEvidence writes the identifier of the report asking the Lead Product Manager
// what evidence a check that could not tell lacked, before the report is filed.
// Writing the same report again changes nothing; a second report for the check,
// and a check that did not answer cannot be told, are refused.
func (s *Store) AskEvidence(naming Naming, checkID, reportID string) error {
	if !report.ValidID(reportID) {
		return fmt.Errorf("%q is not a report's identifier", reportID)
	}
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		if _, _, err := s.open(record, naming); err != nil {
			return err
		}
		return s.change(naming, func(entry *Entry) error {
			check, err := entry.check(checkID)
			switch {
			case err != nil:
				return err
			case check.Found != FoundCannotTell:
				return fmt.Errorf("the check %s found %s, and evidence is asked for only for one that could not tell", checkID, check.Found)
			case check.Asked != nil && check.Asked.Report == reportID:
				return errUnchanged
			case check.Asked != nil:
				return fmt.Errorf("the check %s already asked for its evidence, in %s", checkID, check.Asked.Report)
			}
			check.Asked = &Asked{Report: reportID, At: s.now().UTC()}
			return nil
		})
	})
}

// EvidenceAnswered records the Lead Product Manager's handling of the report a
// check asked its evidence in: its reason and when it was recorded, and the
// operator's reason where it recorded that only he can act. A handling naming the
// operator owes nothing; any other owes one correction naming its reason as the
// evidence. An answer already recorded is left as it is.
func (s *Store) EvidenceAnswered(naming Naming, checkID, reportID, reason string, recorded time.Time, operator ownership.OperatorReason) error {
	if strings.TrimSpace(reason) == "" || recorded.IsZero() {
		return errors.New("the handling's reason and when it was recorded are required")
	}
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		if _, _, err := s.open(record, naming); err != nil {
			return err
		}
		return s.change(naming, func(entry *Entry) error {
			check, err := entry.check(checkID)
			switch {
			case err != nil:
				return err
			case check.Asked == nil || check.Asked.Report != reportID:
				return fmt.Errorf("the check %s did not ask for its evidence in %s", checkID, reportID)
			case check.Asked.Answered != nil:
				return errUnchanged
			}
			at := recorded.UTC()
			check.Asked.Answered = &at
			if operator.Valid() {
				check.Asked.Operator, check.Asked.Says = operator, strings.TrimSpace(reason)
				return nil
			}
			check.Owed = &Correction{Missing: strings.TrimSpace(reason), At: s.now().UTC(), Outputs: check.Outputs, Answered: &at}
			return nil
		})
	})
}

// check is the check of the entry with the identifier, to change in place.
func (e *Entry) check(id string) (*Check, error) {
	at := slices.IndexFunc(e.Checks, func(check Check) bool { return check.ID == id })
	if at < 0 {
		return nil, fmt.Errorf("epic %s has no check %s", e.WorkItemID, id)
	}
	return &e.Checks[at], nil
}

// owedFor is why a piece may not be written for the check of an open epic, and nil
// where a correction is owed for it that names no piece, names this one, or
// names ended, a piece closed before it joined.
func owedFor(view View, epic epicscope.Epic, checkID, piece, ended string) error {
	entry, _ := view.Entry(Of(epic))
	at := slices.IndexFunc(entry.Checks, func(check Check) bool { return check.ID == checkID })
	switch {
	case at < 0:
		return fmt.Errorf("epic %s has no check %s", epic.WorkItemID, checkID)
	case entry.Checks[at].Owed == nil:
		return fmt.Errorf("no correction is owed for the check %s of epic %s", checkID, epic.WorkItemID)
	case entry.Checks[at].Owed.Piece != "" && entry.Checks[at].Owed.Piece != piece && (entry.Checks[at].Owed.Piece != ended || entry.in(ended)):
		return fmt.Errorf("the correction owed for the check %s of epic %s has already been written, as %s", checkID, epic.WorkItemID, entry.Checks[at].Owed.Piece)
	case slices.Contains(entry.Checks[at].Owed.Closed, piece):
		return fmt.Errorf("%s was closed or left out, and another piece was written in its place in epic %s, so it cannot be written for the check %s again", piece, epic.WorkItemID, checkID)
	}
	return nil
}

// openNamed is the open epic the operator named, and a reading of its progress.
func (s *Store) openNamed(record epicscope.Record, epic string) (View, epicscope.Epic, error) {
	named, found := record.Named(epic)
	if !found || !named.Open() {
		return View{}, named, fmt.Errorf("%s is not an open epic the operator named", epic)
	}
	view, err := Read(s.stateRoot, s.product, record)
	return view, named, err
}

// MayCorrect is why a piece correcting a check of the epic may not be written, and
// nil where it may: the epic is open and a correction is owed for the check that
// no piece has been written for, or whose piece was closed before it joined.
func (s *Store) MayCorrect(epic, checkID string) error {
	ended, err := s.endedPiece(epic, checkCorrection(checkID))
	if err != nil {
		return err
	}
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil {
		return err
	}
	view, named, err := s.openNamed(record, epic)
	if err != nil {
		return err
	}
	return owedFor(view, named, checkID, "", ended)
}

// Correcting writes the piece written for a check's owed correction into that
// correction, and answers the note of fixed form to write on the piece after it.
// Writing the same piece again changes nothing. A piece written in place of one
// closed before it joined keeps that one in the correction's Closed.
func (s *Store) Correcting(epic, checkID, piece string) (note string, err error) {
	ended, err := s.endedPiece(epic, checkCorrection(checkID))
	if err != nil {
		return "", err
	}
	err = epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, named, err := s.openNamed(record, epic)
		if err != nil {
			return err
		}
		if err := owedFor(view, named, checkID, piece, ended); err != nil {
			return err
		}
		if holders := view.Holders(piece); len(holders) > 0 {
			return fmt.Errorf("work item %s is already in epic %s", piece, holders[0].WorkItemID)
		}
		return s.change(Of(named), func(entry *Entry) error {
			check, err := entry.check(checkID)
			if err != nil {
				return err
			}
			note = CorrectionNote(epic, *check)
			if check.Owed.Piece == piece {
				return errUnchanged
			}
			check.Owed.replace(piece)
			return nil
		})
	})
	return note, err
}

// Noted writes that the note of fixed form is on the piece a correction of the
// open epic's check names.
func (s *Store) Noted(epic, checkID string) error {
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil {
		return err
	}
	named, found := record.Named(epic)
	if !found || !named.Open() {
		return fmt.Errorf("%s is not an open epic the operator named", epic)
	}
	return s.change(Of(named), func(entry *Entry) error {
		check, err := entry.check(checkID)
		if err != nil {
			return err
		}
		if check.Owed == nil || check.Owed.Piece == "" || check.Owed.Noted {
			return errUnchanged
		}
		check.Owed.Noted = true
		return nil
	})
}

// evidence is what a delivery rests on, in words: the check, the commit it read,
// and how many answers were met and which items were taken out.
func evidence(check Check) string {
	met, out := 0, []string{}
	for _, finding := range check.Findings {
		if finding.Answer == Met {
			met++
		} else {
			out = append(out, finding.Removal)
		}
	}
	says := fmt.Sprintf("the check of the whole epic %s read commit %s and found %d of %d asked met", check.ID, check.Commit, met, len(check.Findings))
	if len(out) > 0 {
		says += ", and the rest taken out by the operator with " + strings.Join(slices.Compact(slices.Sorted(slices.Values(out))), ", ")
	}
	return says
}

// reserve writes a reservation and answers the one that stands, and whether this
// made it.
func (s *Store) reserve(naming Naming, reservation Reservation) (standing Reservation, made bool, err error) {
	reservation.At = s.now().UTC()
	err = s.change(naming, func(entry *Entry) error {
		if at := slices.IndexFunc(entry.Reservations, func(r Reservation) bool { return r.ID == reservation.ID }); at >= 0 {
			standing = entry.Reservations[at]
			return errUnchanged
		}
		entry.Reservations = append(entry.Reservations, reservation)
		standing, made = reservation, true
		return nil
	})
	return standing, made, err
}

func (s *Store) settle(naming Naming, id string, result Result) error {
	result.At = s.now().UTC()
	return s.change(naming, func(entry *Entry) error {
		at := slices.IndexFunc(entry.Reservations, func(r Reservation) bool { return r.ID == id })
		if at < 0 {
			return fmt.Errorf("nothing was reserved as %s", id)
		}
		entry.Reservations[at].Result = &result
		return nil
	})
}

// UnknownReported writes the identifier of the report the harness files about a
// reservation's unknown result beside that result, before the report is filed.
// One already written is left as it is.
func (s *Store) UnknownReported(naming Naming, id, reportID string) error {
	if strings.TrimSpace(reportID) == "" {
		return errors.New("a report about an unknown result needs its identifier")
	}
	return s.change(naming, func(entry *Entry) error {
		at := slices.IndexFunc(entry.Reservations, func(r Reservation) bool { return r.ID == id })
		if at < 0 || entry.Reservations[at].Result == nil || !entry.Reservations[at].Result.Unknown {
			return fmt.Errorf("%s has no result that cannot be known", id)
		}
		if entry.Reservations[at].Result.Report != "" {
			return errUnchanged
		}
		entry.Reservations[at].Result.Report = reportID
		return nil
	})
}

// UnknownHandled renews a reservation whose unknown result's report has been
// handled, so the next Call under it sends once more. The unknown result is kept
// among the earlier ones. A reservation whose result is not that is left as it
// is.
func (s *Store) UnknownHandled(naming Naming, id, reportID string) error {
	return s.change(naming, func(entry *Entry) error {
		at := slices.IndexFunc(entry.Reservations, func(r Reservation) bool { return r.ID == id })
		if at < 0 {
			return fmt.Errorf("nothing was reserved as %s", id)
		}
		reserved := &entry.Reservations[at]
		if reserved.Result == nil || !reserved.Result.Unknown || reserved.Result.Report != reportID {
			return errUnchanged
		}
		reserved.Unknowns = append(reserved.Unknowns, *reserved.Result)
		reserved.Result, reserved.Renewed, reserved.At = nil, true, s.now().UTC()
		return nil
	})
}

func (s *Store) sendingAgain(naming Naming, id string) error {
	return s.change(naming, func(entry *Entry) error {
		at := slices.IndexFunc(entry.Reservations, func(r Reservation) bool { return r.ID == id })
		if at < 0 || !entry.Reservations[at].Renewed {
			return errUnchanged
		}
		entry.Reservations[at].Renewed = false
		return nil
	})
}

// errUnchanged is a change that asks for what the entry already says.
var errUnchanged = errors.New("nothing to change")

// change begins the naming where it was not, and then applies one change, each
// write finished before the next.
func (s *Store) change(naming Naming, apply func(*Entry) error) error {
	return s.under(naming, func(product *repowrite.PinnedRoot, kept *recordjson.Kept, progress *Progress, at int) error {
		if err := apply(&progress.Entries[at]); errors.Is(err, errUnchanged) {
			return nil
		} else if err != nil {
			return err
		}
		return write(product, progressName, kept, *progress, func(p Progress) error { return p.validate(s.product) })
	})
}

// under takes the progress lock, reads both files whole, begins the naming where
// it was not, and hands the record and the naming's entry to apply, which writes
// what it changes through kept, the progress file as it was written. The lock is
// held until apply returns.
func (s *Store) under(naming Naming, apply func(product *repowrite.PinnedRoot, kept *recordjson.Kept, progress *Progress, at int) error) error {
	root, err := runstate.PinStateRoot(s.stateRoot)
	if err != nil {
		return fmt.Errorf("pin the state root: %w", err)
	}
	defer root.Close()
	directory := filepath.FromSlash(home.ProductDirectoryWithin(root.Path(), string(s.product)))
	if err := root.MakeDirectory(directory, 0o700); err != nil {
		return fmt.Errorf("create the product's state directory: %w", err)
	}
	product, err := root.OpenDirectory(directory)
	if err != nil {
		return fmt.Errorf("open the product's state directory: %w", err)
	}
	defer product.Close()
	lock, err := product.OpenLock(lockName, 0o600)
	if err != nil {
		return fmt.Errorf("open the lock on the epics' progress: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), lockWait)
	defer cancel()
	release, err := runstate.LockFile(ctx, lock)
	if err != nil {
		return fmt.Errorf("lock the epics' progress: %w", err)
	}
	defer release()

	view, err := readToWrite(root.Path(), s.product)
	if err != nil {
		return err
	}
	if why := view.Unreadable(naming); why != "" {
		return fmt.Errorf("the progress of epic %s cannot be read: %s", naming.WorkItemID, why)
	}
	progress, begun := view.progress, view.begun
	at := progress.index(naming)
	if at < 0 {
		at = len(progress.Entries)
		progress.Entries = append(progress.Entries, Entry{Naming: naming, BegunAt: s.now().UTC(), NamedBeforeKept: naming.NamedAt.Before(keptSince)})
		if err := write(product, progressName, view.progressKept, progress, func(p Progress) error { return p.validate(s.product) }); err != nil {
			return err
		}
	}
	if !begun.has(naming) {
		begun.Namings = append(begun.Namings, naming)
		if err := write(product, begunName, view.begunKept, begun, func(b Begun) error { return b.validate(s.product) }); err != nil {
			return err
		}
	}
	return apply(product, view.progressKept, &progress, at)
}

// write replaces a file whole from kept, the file as it was read, so that every
// field a newer build wrote and this build does not know is written back where
// it was (records-shared-across-builds, rule 2). It writes nothing that a read
// would refuse, and nothing where such a field would be lost.
func write[T any](product *repowrite.PinnedRoot, name string, kept *recordjson.Kept, content T, validate func(T) error) error {
	if err := validate(content); err != nil {
		return fmt.Errorf("refused the epics' progress: %w", err)
	}
	encoded, err := kept.Save(content)
	if err != nil {
		return err
	}
	if len(encoded) > maxFileBytes {
		return fmt.Errorf("refused the epics' progress: it is larger than %d bytes", maxFileBytes)
	}
	// Both sides of the change, as repository-writes-are-physically-confined asks.
	if err := product.Unchanged(); err != nil {
		return err
	}
	if err := product.WriteFile(name, encoded, 0o600, false); err != nil {
		return fmt.Errorf("write the epics' progress: %w", err)
	}
	return errors.Join(product.Unchanged(), product.Sync())
}

// EpicHolding is the open epic an item is in while epic mode is on, as a member,
// a piece that joined, or the epic's own item, and whether another item is in
// that same epic. It answers no epic while epic mode is off or where the item is
// in none. A role's link is checked against it when written
// (docs/designs/epic-mode-design.md, section 5, "An item outside the epic that
// could block a member").
func (s *Store) EpicHolding(item string) (epic string, inside func(string) bool, err error) {
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil || !record.On() {
		return "", nil, err
	}
	view, err := Read(s.stateRoot, s.product, record)
	if err != nil {
		return "", nil, err
	}
	for _, open := range record.OpenEpics() {
		if open.WorkItemID != item && !slices.ContainsFunc(view.Holders(item), func(holder epicscope.Epic) bool { return holder.WorkItemID == open.WorkItemID }) {
			continue
		}
		if why := view.Unreadable(Of(open)); why != "" {
			return "", nil, fmt.Errorf("the progress of epic %s cannot be read: %s", open.WorkItemID, why)
		}
		items := view.Items(open)
		return open.WorkItemID, func(other string) bool { return other == open.WorkItemID || slices.Contains(items, other) }, nil
	}
	return "", nil, nil
}

// BlockerAsked writes that a question about scope is filed for an open item
// outside the epic that could block a member, before it is filed, and answers
// the identifier of the one that stands: an item already asked about keeps its
// first, so a stop between the two writes files that same report again and no
// second one.
func (s *Store) BlockerAsked(naming Naming, blocker Blocker) (string, error) {
	standing := blocker.Report
	err := s.change(naming, func(entry *Entry) error {
		if kept, asked := entry.Blocker(blocker.WorkItemID); asked {
			standing = kept.Report
			return errUnchanged
		}
		if blocker.At.IsZero() {
			blocker.At = s.now().UTC()
		}
		entry.Blockers = append(entry.Blockers, blocker)
		return nil
	})
	return standing, err
}
