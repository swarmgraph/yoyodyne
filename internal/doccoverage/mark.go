package doccoverage

// How much of a document is built, worked out rather than read from its header
// alone (docs/designs/what-is-built-and-what-is-wanted.md, rulings 3 and 4). It
// starts from the last answer: the newer of what the document's owner last
// stated, read from the file's history, and what the daily documents pass last
// found by reading the code. The work recorded as building the document, and
// whether it has landed since, then decides. Nothing here is stored and no
// provider is asked. Every surface that shows the mark reads Document.Built,
// which WorkOutMarks sets.

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// MarkReading is one answer about how much of a document is built.
type MarkReading struct {
	// ID names the reading in the record.
	ID     string
	Commit string
	At     time.Time
	// Built is the answer, empty where the reading could not tell or was not
	// made, and Reason why. NotBuilt is what is missing, in a sentence.
	Built, NotBuilt, Reason string
	// Passages is the built value it gave each agreed passage it could tell, by
	// the passage's identity, or its address where the document records none.
	Passages map[string]string
	// Untrue is what the reading found the document says of what is built that
	// is false.
	Untrue string
	// Answered says a writing turn told of what it found untrue answered that
	// the document is still true.
	Answered bool
	// TooLarge says the document was too large to read, so nothing was asked.
	TooLarge bool
	// ByCheck says a check against the code gave the value, for a document whose
	// header had none, rather than a reading asked for it.
	ByCheck bool
}

// FoundAt is one check that found a document untrue: the commit it read, and
// when it was made.
type FoundAt struct {
	Commit string
	At     time.Time
}

// BuildingItem is one work item recorded as building a document.
type BuildingItem struct {
	ID, Title  string
	Unfinished bool
	Admitted   time.Time
	Closed     time.Time
	// Landed is each change of it that landed. Commit is empty where the record
	// names none.
	Landed []FoundAt
}

// MarkRecords is what the marks are worked out from besides the documents and
// their history, each by document id, readings and checks oldest first.
type MarkRecords struct {
	Readings map[string][]MarkReading
	Untrue   map[string][]FoundAt
	Builds   map[string][]BuildingItem
}

// Mark is how a document's mark was worked out.
type Mark struct {
	// Header is the value its header holds, empty where it holds none.
	Header string `json:"header,omitempty"`
	// Last is the last answer. LastByReading says the daily pass gave it, at
	// LastCommit, and no statement by the owner is newer.
	Last          string `json:"last,omitempty"`
	LastByReading bool   `json:"last_by_reading,omitempty"`
	LastCommit    string `json:"last_commit,omitempty"`
	// Question is why the mark may be wrong, empty where nothing puts it in
	// question, and Since when that began. NeverRead says the only reason is
	// that no reading was ever made, which waits behind every other.
	Question  string    `json:"question,omitempty"`
	Since     time.Time `json:"since,omitzero"`
	NeverRead bool      `json:"never_read,omitempty"`
	// Left is why the last question is left for the document's owner.
	Left string `json:"left,omitempty"`
	// untrue is what readings found untrue that neither a revision nor a
	// writing turn told of it has answered: the words of each, under the newest
	// one's id and since the oldest.
	untrue *MarkReading
	// NotBuilt is what the last answer said is missing from a document partly
	// built, in a sentence, and empty where it gave none.
	NotBuilt string `json:"-"`
	// Stated is the owner's last statement, Read the last time the code was
	// read for how much is built, and LastUntrue the last check that found the
	// document untrue, each nil where there is none. The word beside each agreed
	// passage is worked out from them (readmodel.ReadDocumentWords).
	Stated     *Statement   `json:"-"`
	Read       *MarkReading `json:"-"`
	LastUntrue *FoundAt     `json:"-"`
	// Builds is the work recorded as building the document.
	Builds []BuildingItem `json:"-"`
}

// Statement is what a document's owner said of how much of it is built. Commit
// is empty where the revision that said it is not known.
type Statement struct {
	Built, Commit string
	At            time.Time
	// LandedSince says work recorded as building the document has landed since.
	LandedSince bool
}

// lastAnswer is a point in the history the mark is worked out from: at commit
// where one is known, and otherwise at a time.
type lastAnswer struct {
	built, commit string
	at            time.Time
	// reading says the daily pass gave it, and byCheck in a check against the
	// code rather than a reading.
	reading, byCheck bool
}

// WorkOutMarks is documents with Built set to the mark worked out at head, and
// Mark saying how. A kind that carries no mark is left as it is.
func WorkOutMarks(ctx context.Context, git Git, documents []Document, head string, records MarkRecords) ([]Document, error) {
	git = git.remembering()
	// The listing of history that answers which commit is before which is taken
	// from the first commit asked about, so head is asked first.
	if _, err := git.OnBranch(ctx, head, head); err != nil {
		return nil, err
	}
	stated, err := git.markStatements(ctx, head, documents)
	if err != nil {
		return nil, fmt.Errorf("read which revisions stated how much of each document is built: %w", err)
	}
	marked := slices.Clone(documents)
	asked := map[string]lastAnswer{}
	for index := range marked {
		document := &marked[index]
		if !artifact.CarriesBuilt(artifact.Kind(document.Kind)) {
			continue
		}
		statement, found := stated[document.ID]
		if !found && document.Built != "" {
			statement = lastAnswer{built: document.Built, at: document.Revised}
		}
		mark, point, built, err := workOutMark(ctx, git, *document, head, statement, records)
		if err != nil {
			return nil, fmt.Errorf("work out how much of %s is built: %w", document.ID, err)
		}
		document.Mark, document.Built = &mark, built
		asked[document.ID] = point
	}
	return marked, git.askReworded(ctx, marked, head, asked)
}

// workOutMark is one document's mark, the point its questions are asked since,
// and the value it comes to.
func workOutMark(ctx context.Context, git Git, document Document, head string, statement lastAnswer, records MarkRecords) (Mark, lastAnswer, string, error) {
	mark := Mark{Header: document.Built, Builds: records.Builds[document.ID]}
	if statement.built != "" {
		mark.Stated = &Statement{Built: statement.built, Commit: statement.commit, At: statement.at}
	}
	if untrue := records.Untrue[document.ID]; len(untrue) > 0 {
		mark.LastUntrue = &untrue[len(untrue)-1]
	}
	last, asked, missing := statement, statement, ""
	everRead := false
	var newest *MarkReading
	for _, reading := range records.Readings[document.ID] {
		mark.found(reading, document.Revised)
		if reading.TooLarge && document.Revised.After(reading.At) {
			// Its size may have changed with it, so it is looked at again.
			continue
		}
		everRead = everRead || !reading.ByCheck
		if !reading.ByCheck && !reading.TooLarge {
			mark.Read = &reading
		}
		newer, err := after(ctx, git, statement, reading.Commit, reading.At)
		if err != nil {
			return mark, asked, "", err
		}
		if !newer {
			continue
		}
		at := lastAnswer{built: reading.Built, commit: reading.Commit, at: reading.At, reading: true, byCheck: reading.ByCheck}
		newest, asked = &reading, at
		if reading.Built != "" {
			last, missing = at, reading.NotBuilt
		}
	}
	if !last.reading && document.Built != "" && last.built != document.Built {
		// The header holds an answer a header landing carried whose record is gone.
		last.built = document.Built
	}
	mark.Last, mark.LastByReading, mark.LastCommit = last.built, last.reading && !last.byCheck, last.commit
	if newest != nil && newest.Built == "" && !document.Revised.After(newest.At) {
		mark.Left, mark.Since = newest.Reason, newest.At
	}
	if last.built == "" {
		// A document that says nothing of how much is built is due for that.
		return mark, asked, "", nil
	}

	built, unfinished := last.built, false
	var landedAt time.Time
	landings := 0
	for _, item := range mark.Builds {
		landed := false
		for _, landing := range item.Landed {
			if landing.Commit != "" {
				reached, err := git.OnBranch(ctx, landing.Commit, head)
				if err != nil {
					return mark, asked, "", err
				}
				if !reached {
					// The checkout does not hold it yet, so nothing read here would.
					item.Unfinished = true
					continue
				}
			}
			landed = true
			if mark.Stated != nil && !mark.Stated.LandedSince {
				since, err := landedAfter(ctx, git, statement, landing)
				if err != nil {
					return mark, asked, "", err
				}
				mark.Stated.LandedSince = since
			}
			sinceLast, err := landedAfter(ctx, git, last, landing)
			if err != nil {
				return mark, asked, "", err
			}
			if sinceLast && last.built == string(artifact.BuiltProposed) {
				built = string(artifact.BuiltPartly)
			}
			sinceAsked, err := landedAfter(ctx, git, asked, landing)
			if err != nil {
				return mark, asked, "", err
			}
			if sinceAsked {
				landings++
				landedAt = latest(landedAt, landing.At)
			}
		}
		unfinished = unfinished || item.Unfinished
		if last.built == string(artifact.BuiltBuilt) && item.Admitted.After(last.at) && (item.Unfinished || landed) {
			built = string(artifact.BuiltPartly)
		}
		landedAt = latest(landedAt, item.Closed)
	}

	if built == string(artifact.BuiltPartly) && missing != "" {
		mark.NotBuilt = strings.TrimSuffix(missing, ".") + "."
	}
	if landings > 0 && !unfinished {
		mark.ask(landedAt, "all the work recorded as building it is finished, and some of it landed since that was last said")
	}
	for _, found := range records.Untrue[document.ID] {
		var since bool
		if asked.reading {
			// One that read the same commit found nothing the reading had not seen.
			since = found.At.After(asked.at) && found.Commit != asked.commit
		} else {
			var err error
			if since, err = after(ctx, git, asked, found.Commit, found.At); err != nil {
				return mark, asked, "", err
			}
		}
		if since {
			mark.ask(found.At, "a check found the document untrue on "+found.At.Local().Format("Jan 2, 2006"))
			break
		}
	}
	if mark.Question == "" && mark.Left == "" && !everRead && last.built != string(artifact.BuiltBuilt) {
		mark.ask(document.Revised, "nobody has read the code for it yet")
		mark.NeverRead = true
	}
	return mark, asked, built, nil
}

// found adds what one reading, taken oldest first, found untrue to what is
// still to be answered. Only a revision or a writing turn told of it answers it
// (ruling 7): no check does, nor a later reading that does not repeat it.
func (m *Mark) found(reading MarkReading, revised time.Time) {
	switch {
	case reading.Untrue == "" || revised.After(reading.At):
	case reading.Answered:
		m.untrue = nil
	case m.untrue == nil:
		m.untrue = &reading
	default:
		m.untrue.ID = reading.ID
		if !strings.Contains(m.untrue.Untrue, reading.Untrue) {
			m.untrue.Untrue += " " + reading.Untrue
		}
	}
}

// FoundUntrue is what the daily reading found the document says that is false
// and nothing has answered yet, and the newest reading that found it, both
// empty where there is none.
func (d Document) FoundUntrue() (says, reading string) {
	if d.Mark == nil || d.Mark.untrue == nil {
		return "", ""
	}
	return d.Mark.untrue.Untrue, d.Mark.untrue.ID
}

// ask puts the mark in question for one more reason, from at.
func (m *Mark) ask(at time.Time, why string) {
	switch {
	case m.Question == "" || m.NeverRead:
		m.Question, m.Since = "How much of it is built has to be read from the code, because "+why, at
	default:
		m.Question += ", and " + why
		if at.Before(m.Since) {
			m.Since = at
		}
	}
	m.NeverRead, m.Left = false, ""
}

// after says commit, or at where no commit is known, holds what point said: it
// is that commit or a later one.
func after(ctx context.Context, git Git, point lastAnswer, commit string, at time.Time) (bool, error) {
	if point.commit == "" || commit == "" {
		return !at.Before(point.at), nil
	}
	return git.OnBranch(ctx, point.commit, commit)
}

// landedAfter says landing was not yet on the target branch at point.
func landedAfter(ctx context.Context, git Git, point lastAnswer, landing FoundAt) (bool, error) {
	if point.commit == "" || landing.Commit == "" {
		return landing.At.After(point.at), nil
	}
	held, err := git.OnBranch(ctx, landing.Commit, point.commit)
	return !held, err
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// askReworded puts in question the mark of each document marked partly built or
// built whose agreed passages say something else at head than at the point its
// mark was last asked about. A revision that states the mark is itself that
// point, so it never does.
func (g Git) askReworded(ctx context.Context, documents []Document, head string, asked map[string]lastAnswer) error {
	var specs []string
	for _, document := range documents {
		if point := asked[document.ID]; document.Mark != nil && point.commit != "" && document.Built != string(artifact.BuiltProposed) && document.Built != "" {
			specs = append(specs, point.commit+":"+document.Path, head+":"+document.Path)
		}
	}
	texts, err := g.objects(ctx, specs)
	if err != nil {
		return fmt.Errorf("read which documents changed since how much is built was last said: %w", err)
	}
	for index := range documents {
		document := &documents[index]
		before, held := texts[asked[document.ID].commit+":"+document.Path]
		now, holds := texts[head+":"+document.Path]
		if held && holds && !bytes.Equal(before, now) && reworded(before, now) {
			document.Mark.ask(document.Revised, "a revision changed what one of its passages says without saying how much is built")
		}
	}
	return nil
}

// reworded says an agreed passage was added, removed or changed in more than
// wording between two copies of a document. A copy that cannot be read says
// nothing.
func reworded(before, now []byte) bool {
	first, err := artifact.ParseDocument(before)
	if err != nil {
		return false
	}
	second, err := artifact.ParseDocument(now)
	if err != nil {
		return false
	}
	held := map[string]int{}
	for _, passage := range first.Passages {
		held[passage.ID] = passage.Changed
	}
	if len(held) == 0 {
		// Passages were not recorded then, so nothing says what changed.
		return false
	}
	if len(second.Passages) != len(held) {
		return true
	}
	for _, passage := range second.Passages {
		if changed, found := held[passage.ID]; !found || changed != passage.Changed {
			return true
		}
	}
	return false
}

// blobsAtOnce is how many files one Git process is asked for, so that its
// answer stays inside maxGitOutput.
const blobsAtOnce = 100

// objects is the content of each file specs names, in Git's own words for one:
// a blob's id, or a commit and a path. One Git does not hold is left out.
func (g Git) objects(ctx context.Context, specs []string) (map[string][]byte, error) {
	files := map[string][]byte{}
	for chunk := range slices.Chunk(specs, blobsAtOnce) {
		read, err := g.batch(ctx, chunk)
		if err != nil {
			return nil, err
		}
		for spec, content := range read {
			files[spec] = content
		}
	}
	return files, nil
}

// markChange is one landed change of one document's file,
// before and after naming its blobs, empty for a file created or removed.
type markChange struct {
	commit        string
	at            time.Time
	before, after string
}

// markStatements is the latest statement of the mark by each document's owner:
// the newest landed revision that created the document with one, or changed the
// value in its header. A change that touches only what a weekly header landing
// writes (SameText) is that landing's, and states nothing.
func (g Git) markStatements(ctx context.Context, head string, documents []Document) (map[string]lastAnswer, error) {
	byPath, byName, folders := map[string]string{}, map[string]string{}, []string{}
	for _, document := range documents {
		if document.Path == "" || document.Built == "" || !artifact.CarriesBuilt(artifact.Kind(document.Kind)) {
			continue
		}
		byPath[document.Path] = document.ID
		name := path.Base(document.Path)
		if _, shared := byName[name]; shared {
			byName[name] = ""
		} else {
			byName[name] = document.ID
		}
		if folder, _, _ := strings.Cut(document.Path, "/"); !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	stated := map[string]lastAnswer{}
	if len(byPath) == 0 {
		return stated, nil
	}
	out, err := g.run(ctx, append([]string{"log", "--first-parent", "--raw", "--no-abbrev", "--no-renames", "--format=%H %ct", head, "--"}, pathspecs(folders)...)...)
	if err != nil {
		return nil, err
	}
	changes := map[string][]markChange{}
	var commit Commit
	for _, line := range strings.Split(out, "\n") {
		raw, isRaw := strings.CutPrefix(line, ":")
		if !isRaw {
			if listed, err := listedCommits(line); err != nil {
				return nil, err
			} else if len(listed) == 1 {
				commit = listed[0]
			}
			continue
		}
		fields, file, found := strings.Cut(raw, "\t")
		parts := strings.Fields(fields)
		if !found || len(parts) != 5 {
			return nil, fmt.Errorf("git log answered %q, which names no change of a file", line)
		}
		id := byPath[file]
		if id == "" {
			// A document filed elsewhere then is known by its file's name.
			id = byName[path.Base(file)]
		}
		if id == "" {
			continue
		}
		change := markChange{commit: commit.ID, at: commit.At, before: blobID(parts[2]), after: blobID(parts[3])}
		if known := changes[id]; len(known) > 0 && known[len(known)-1].commit == commit.ID {
			// A file moved is one removed and one added in the same commit. Of
			// any other two, the one at the document's own path is its own.
			last := &known[len(known)-1]
			switch {
			case last.after == "" && change.before == "":
				last.after = change.after
			case last.before == "" && change.after == "":
				last.before = change.before
			case byPath[file] != "":
				*last = change
			}
			continue
		}
		changes[id] = append(changes[id], change)
	}
	// Each document's newest changes are read first, and older ones, twice as
	// many each time, only where none of those stated anything. Asking Git to
	// find the changes of the built line itself takes several times as long.
	for from, count := 0, 4; len(changes) > 0; from, count = from+count, count*2 {
		var blobs []string
		for id, known := range changes {
			if from >= len(known) {
				delete(changes, id)
				continue
			}
			for _, change := range known[from:min(from+count, len(known))] {
				for _, blob := range []string{change.before, change.after} {
					if blob != "" {
						blobs = append(blobs, blob)
					}
				}
			}
		}
		slices.Sort(blobs)
		texts, err := g.objects(ctx, slices.Compact(blobs))
		if err != nil {
			return nil, err
		}
		for id, known := range changes {
			for _, change := range known[from:min(from+count, len(known))] {
				if now := builtIn(texts[change.after]); now != "" && states(texts, change, now) {
					stated[id] = lastAnswer{built: now, commit: change.commit, at: change.at}
					delete(changes, id)
					break
				}
			}
		}
	}
	return stated, nil
}

// states says a change is the owner's: it created the document with the value,
// or changed it with more than what a weekly header landing writes.
func states(texts map[string][]byte, change markChange, now string) bool {
	if change.before == "" {
		return true
	}
	if builtIn(texts[change.before]) == now {
		return false
	}
	same, err := SameText(texts[change.before], texts[change.after])
	return err != nil || !same
}

// blobID is a blob's id, or nothing for the zeros Git writes for no file.
func blobID(id string) string {
	if strings.Trim(id, "0") == "" {
		return ""
	}
	return id
}

// builtIn is the built value in a document's header, empty where it has none.
func builtIn(content []byte) string {
	lines, end, err := headerLines(content)
	if err != nil {
		return ""
	}
	index, found := builtIndex(lines, end)
	if !found {
		return ""
	}
	return unquoted(strings.TrimPrefix(strings.TrimRight(lines[index], "\r\n"), "built:"))
}

// asked puts a document whose mark is in question, or was left for its owner,
// on the list of documents due with that as a reason, and one whose text a
// reading found untrue at needs update (rulings 4, 7 and 14). It is applied
// after CodeState is set, because none of it is a check against the code. Where
// a check found it untrue too, the standing keeps saying what the check found.
func (s Standing) asked(listed bool, document Document) (Standing, bool) {
	mark := document.Mark
	if mark == nil {
		return s, listed
	}
	if !listed {
		s = Standing{Document: document, CheckedAt: document.CheckedAt}
	}
	if found := mark.untrue; found != nil && s.State != StateNeedsUpdate {
		s.State, s.DueSince, s.UntrueByReading, listed = StateNeedsUpdate, found.At, true, true
		s.Finding = "the daily reading of what is built found it untrue: " + found.Untrue
		s.Found = &Found{Says: found.Untrue, At: found.At}
		if document.DescribesCode() {
			s.CodeState, s.CodeFinding = s.State, s.Finding
			s.planned("This was found wrong with the plan by the daily reading of what is built: %s", found.Untrue)
		}
	}
	question := mark.Question
	if mark.Left != "" {
		question = "How much of it is built is left for its owner to say, because " + mark.Left
	}
	if question == "" {
		return s, listed
	}
	s.MarkQuestion = strings.TrimSuffix(question, ".") + "."
	switch s.State {
	case "", StateCurrent:
		s.State, s.DueSince, s.MarkOnly, s.Finding = StateNeedsReview, mark.Since, true, strings.TrimSuffix(question, ".")
	case StateNeedsReview:
		s.Finding += "; " + strings.TrimSuffix(question, ".")
	}
	return s, true
}

// WaitsOnlyForReading says the document is due for nothing but a question about
// its mark that the daily pass will read. Epic mode does not hold it.
func (s Standing) WaitsOnlyForReading() bool {
	return s.MarkOnly && s.Document.Mark.Left == ""
}
