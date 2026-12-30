package beads

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// The tracker's recent answers, shared by every harness process on this
// machine that reaches one store.
//
// Three questions are shared, because several processes ask each of them within
// seconds of one another: what is unfinished, what is ready, and a read of
// several items in one call (sharesAnswer). The answer to one is kept in a file
// beside the store's own locks, and is handed out only while it is younger than
// sharedListingFresh and no harness process has written to the store since the
// read of it began. A call looks for one before it joins the line (turns.go) and
// again when its turn comes, so a call that waited behind another process's read
// of the same thing is answered from that read.
//
// What says a write was made is the store's mark, a random word in writesName
// that every bd command that is not a read replaces before it runs and again
// once it has ended. An answer carries the mark its read began under, so one
// read before a write, or while one ran, no longer matches. A write also says
// until when it may still be running, because bd outlives a caller that dies
// (execution's owndeadline.go): a read begun while a write may be running is
// never kept.
//
// Nothing here is needed for a call to be right. A file that is missing,
// damaged, cut short, readable by somebody else or from another build is passed
// over and the tracker is asked, and an answer that cannot be kept is only not
// kept. A client that reads afresh (live) never looks here.

const (
	// answersDirectory is where the answers are, relative to the store. It holds
	// a .gitignore of its own, so nothing in it can enter a commit whatever the
	// repository ignores.
	answersDirectory = writeLockDirectory + "/shared-answers"
	writesName       = "writes.json"
	writesLockName   = "writes.lock"
	answerSuffix     = ".answer"

	// answersFormat is the form of both files. It changes when either does.
	answersFormat = 1

	// writesLockWait bounds the wait for the lock the mark is changed under,
	// which is held only while one small file is replaced.
	writesLockWait = 5 * time.Second
	// writeEndGrace is how long past its limit a bd whose caller has gone may
	// still be running.
	writeEndGrace = 15 * time.Second
)

// answersBuild is the build an answer says it was kept by.
var answersBuild = buildinfo.Resolve("") + " " + buildinfo.Commit()

// storeWrites is what is known of the harness's writes to one store.
type storeWrites struct {
	Format int `json:"format"`
	// Mark is replaced before every write and after it.
	Mark string `json:"mark"`
	// UnderWay is each write that has not said it ended, with when bd is
	// certain to have been stopped.
	UnderWay map[string]time.Time `json:"under_way,omitempty"`
}

// keptAnswer is the first line of an answer's file. bd's own bytes follow it.
type keptAnswer struct {
	Format int       `json:"format"`
	Build  string    `json:"build"`
	Asked  string    `json:"asked"`
	Mark   string    `json:"mark"`
	Begun  time.Time `json:"begun"`
	Sum    string    `json:"sum"`
}

var (
	openListingArgs  = []string{"list", "--json", unboundedListing}
	readyListingArgs = []string{"ready", "--json", unboundedListing}
)

// sharesAnswer reports a bd command whose answer is shared.
func sharesAnswer(args []string) bool {
	if slices.Equal(args, openListingArgs) || slices.Equal(args, readyListingArgs) {
		return true
	}
	named, narrowed := strings.CutPrefix(args[len(args)-1], itemsByID)
	return args[0] == "list" && narrowed && strings.Contains(named, ",")
}

// answersStore is the store whose answers this client shares, and empty for a
// client that shares none: one that cannot name its store, one reading a
// measurement's copy, and the rebuild's, which reads the store it is rebuilding.
func (c Client) answersStore() string {
	if c.Dir == "" || c.beadsDir != "" || c.storeLocked {
		return ""
	}
	return storeDirectory(c.Dir, c.beadsDirVariable())
}

func (c Client) askedOf(args []string) string {
	return fmt.Sprintf("%q", append([]string{c.Binary}, args...))
}

func answerName(asked string) string {
	sum := sha256.Sum256([]byte(asked))
	return hex.EncodeToString(sum[:]) + answerSuffix
}

// sharedAnswer is the kept answer to args, and false where there is none this
// client may use.
func (c Client) sharedAnswer(args []string) ([]byte, bool) {
	if c.unshared || !sharesAnswer(args) {
		return nil, false
	}
	directory, err := openAnswers(c.answersStore(), false)
	if err != nil {
		return nil, false
	}
	defer directory.Close()
	asked := c.askedOf(args)
	content, err := readPrivate(directory, answerName(asked))
	if err != nil {
		return nil, false
	}
	line, data, _ := bytes.Cut(content, []byte("\n"))
	var kept keptAnswer
	if json.Unmarshal(line, &kept) != nil || kept.Format != answersFormat || kept.Build != answersBuild || kept.Asked != asked {
		return nil, false
	}
	if age := c.listingNow().Sub(kept.Begun); age < 0 || age >= sharedListingFresh {
		return nil, false
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != kept.Sum {
		return nil, false
	}
	// The mark is read last, so a write that began while the answer was being
	// read is seen.
	writes, ok := readWrites(directory)
	return data, ok && writes.Mark == kept.Mark
}

// answerMark is the mark a read about to begin is made under, and empty where
// its answer must not be kept.
func (c Client) answerMark(args []string) string {
	if !sharesAnswer(args) {
		return ""
	}
	writes := writesTo(c.answersStore())
	now := time.Now()
	for _, until := range writes.UnderWay {
		if now.Before(until) {
			return ""
		}
	}
	return writes.Mark
}

// writesTo is what is known of the harness's writes to store, with a mark made
// to start from where it has none that can be read. Its mark is empty where none
// can be made.
func writesTo(store string) storeWrites {
	directory, err := openAnswers(store, true)
	if err != nil {
		return storeWrites{}
	}
	defer directory.Close()
	writes, ok := readWrites(directory)
	if !ok {
		writes, _ = firstWrites(directory)
	}
	return writes
}

// firstWrites makes a mark where the store has none that can be read. It looks
// again under the lock, because callers that find none at the same moment must
// all be given the one the first of them makes: replacing it would say a write
// was made, and end the use of a read already begun under it.
func firstWrites(directory *repowrite.PinnedRoot) (storeWrites, error) {
	var writes storeWrites
	err := lockedWrites(directory, func() error {
		kept, ok := readWrites(directory)
		if ok {
			writes = kept
			return nil
		}
		made, err := replaceWrites(directory, storeWrites{})
		writes = made
		return err
	})
	return writes, err
}

// keepAnswer keeps data as the answer to args, read under mark from begun, where
// it is an answer a caller can read. It is called while the call still has its
// turn, so the next in the line finds it.
func (c Client) keepAnswer(args []string, mark string, begun time.Time, data []byte) {
	if mark == "" {
		return
	}
	if _, err := decodeWorkListing(data, args[0], c.writerZone()); err != nil {
		return
	}
	directory, err := openAnswers(c.answersStore(), true)
	if err != nil {
		return
	}
	defer directory.Close()
	sum := sha256.Sum256(data)
	asked := c.askedOf(args)
	line, err := json.Marshal(keptAnswer{Format: answersFormat, Build: answersBuild, Asked: asked, Mark: mark, Begun: begun, Sum: hex.EncodeToString(sum[:])})
	if err != nil {
		return
	}
	clearOldAnswers(directory)
	_ = directory.ReplaceFile(answerName(asked), slices.Concat(line, []byte("\n"), data), 0o600)
}

// clearOldAnswers removes the answers too old to be handed out, and what a
// process that died left half written.
func clearOldAnswers(directory *repowrite.PinnedRoot) {
	entries, err := directory.ReadDirectory(".")
	if err != nil {
		return
	}
	for _, entry := range entries {
		switch entry.Name() {
		case writesName, writesLockName, ".gitignore":
			continue
		}
		// The held directory is asked, because an entry's own Info may look its
		// name up from this process's working directory.
		if info, err := directory.Lstat(entry.Name()); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > 2*sharedListingFresh {
			_ = directory.Remove(entry.Name())
		}
	}
}

// noteWrite tells every harness process that a write to this client's store is
// about to run for at most limit, and returns what tells them it has ended.
func (c Client) noteWrite(limit time.Duration) (ended func()) {
	store := c.answersStore()
	if store == "" {
		return func() {}
	}
	id := rand.Text()
	note := func(change func(*storeWrites)) {
		directory, err := openAnswers(store, true)
		if err != nil {
			return
		}
		defer directory.Close()
		if changeWrites(directory, change) != nil {
			// With no mark to match, no answer kept before this is handed out.
			_ = directory.Remove(writesName)
		}
	}
	note(func(writes *storeWrites) { writes.UnderWay[id] = time.Now().Add(limit + writeEndGrace) })
	return func() { note(func(writes *storeWrites) { delete(writes.UnderWay, id) }) }
}

// changeWrites replaces the store's mark, making change to the rest of what is
// known of its writes. What cannot be read is started afresh.
func changeWrites(directory *repowrite.PinnedRoot, change func(*storeWrites)) error {
	return lockedWrites(directory, func() error {
		writes, _ := readWrites(directory)
		if writes.UnderWay == nil {
			writes.UnderWay = map[string]time.Time{}
		}
		now := time.Now()
		for id, until := range writes.UnderWay {
			if !now.Before(until) {
				delete(writes.UnderWay, id)
			}
		}
		change(&writes)
		_, err := replaceWrites(directory, writes)
		return err
	})
}

// lockedWrites runs do holding the lock the mark is changed under.
func lockedWrites(directory *repowrite.PinnedRoot, do func() error) error {
	lock, err := directory.OpenLock(writesLockName, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	waiting, cancel := context.WithTimeout(context.Background(), writesLockWait)
	defer cancel()
	if err := lockWriteFile(waiting, lock); err != nil {
		return err
	}
	defer func() { _ = unlockWriteFile(lock) }()
	return do()
}

// replaceWrites keeps writes under a new mark, and returns what it kept. The
// lock is held by its caller.
func replaceWrites(directory *repowrite.PinnedRoot, writes storeWrites) (storeWrites, error) {
	writes.Format, writes.Mark = answersFormat, rand.Text()
	content, err := json.Marshal(writes)
	if err == nil {
		err = directory.ReplaceFile(writesName, content, 0o600)
	}
	if err != nil {
		return storeWrites{}, err
	}
	return writes, nil
}

func readWrites(directory *repowrite.PinnedRoot) (storeWrites, bool) {
	content, err := readPrivate(directory, writesName)
	if err != nil {
		return storeWrites{}, false
	}
	var writes storeWrites
	if json.Unmarshal(content, &writes) != nil || writes.Format != answersFormat || writes.Mark == "" {
		return storeWrites{}, false
	}
	return writes, true
}

// openAnswers holds the directory store's answers are in, making it where make
// says to.
func openAnswers(store string, create bool) (*repowrite.PinnedRoot, error) {
	if store == "" {
		return nil, fs.ErrNotExist
	}
	root, err := repowrite.OpenPinnedRoot(store)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if create {
		if err := root.MakeDirectory(answersDirectory, 0o700); err != nil {
			return nil, err
		}
	}
	directory, err := root.OpenDirectory(answersDirectory)
	if err != nil || !create {
		return directory, err
	}
	if exists, err := directory.Exists(".gitignore"); err == nil && !exists {
		err = directory.ReplaceFile(".gitignore", []byte("*\n"), 0o600)
		if err != nil {
			directory.Close()
			return nil, err
		}
	}
	return directory, nil
}

// readPrivate reads a file only its owner can read or write, and refuses any
// other.
func readPrivate(directory *repowrite.PinnedRoot, name string) ([]byte, error) {
	info, err := directory.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s is not a file only its owner can read", name)
	}
	return directory.ReadFile(name)
}
