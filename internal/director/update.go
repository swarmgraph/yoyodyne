package director

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Updating every factory together (docs/designs/director.md, section 5).
//
// `yoyo director update` asks every covered factory, through its own
// `yoyo update --json`, to take up its newest installed build, all at once,
// and asks again every UpdateEvery until each says it is on the newest build,
// refuses, or cannot move, or until FollowLimit has passed. Each factory moves
// itself as it always does: its scheduler winds down and moves, and its
// supervisor moves the other parts and then itself. The director only asks
// and shows the answers: it signals no process, and builds and installs
// nothing. What it read is printed and dropped; nothing is kept.

// UpdateEvery is how often each factory still moving is asked again.
const UpdateEvery = 15 * time.Second

// FollowLimit is how long `yoyo director update` follows a factory that is
// still moving before it says so and stops asking. A factory's scheduler may
// take its fifteen-minute limit on winding down, and ten minutes more for a
// check already running, before it moves; this leaves room for that and for
// the restart.
const FollowLimit = time.Hour

// UpdateLimit is how long one `yoyo update` may take. It reads one record, so
// it answers at once; the limit is the status read's, because a factory slow
// to answer one command is slow to answer another.
const UpdateLimit = ReadLimit

// failedAsksBeforeGivingUp is how many asks in a row may fail before a
// factory is shown as not asked, so one failed command during a restart is
// asked again rather than reported.
const failedAsksBeforeGivingUp = 3

// Where one factory's move stands, as `yoyo director update` shows it. The
// first four are the factory's own answers, the words `yoyo update --json`
// gives (a test holds them to the factory's); the last two are the
// director's.
const (
	MovedOnNewest = "on_newest"
	MovedMoving   = "moving"
	MovedRefused  = "refused"
	MovedCannot   = "cannot_move"
	// MovedNotAsked is a factory that could not be asked: it cannot be
	// reached, its build has no `yoyo update`, or its command kept failing.
	MovedNotAsked = "not_asked"
	// MovedStillMoving is a factory still moving when FollowLimit passed.
	MovedStillMoving = "still_moving"
)

// MovedWords is a move's state as the director prints it.
func MovedWords(state string) string {
	switch state {
	case MovedOnNewest:
		return "On the newest build"
	case MovedMoving:
		return "Moving"
	case MovedRefused:
		return "Refused"
	case MovedCannot:
		return "Cannot move"
	case MovedNotAsked:
		return "Not asked"
	case MovedStillMoving:
		return "Still moving"
	}
	return state
}

// Moved is one factory's move as `yoyo director update` shows it.
type Moved struct {
	ID    string `json:"id"`
	State string `json:"state"`
	// Says is the factory's own answer, or why it could not be asked.
	Says string `json:"says"`
	// Newest is the build the factory said it moves onto.
	Newest  string   `json:"newest,omitempty"`
	Waiting []string `json:"waiting,omitempty"`
	Notes   []string `json:"notes,omitempty"`
	// Asks is how many times the factory was asked.
	Asks    int       `json:"asks"`
	AskedAt time.Time `json:"asked_at"`
	// AnsweredAt is when its last answer, or the reason it was not asked,
	// came.
	AnsweredAt time.Time `json:"answered_at"`
	Directory  string    `json:"directory,omitempty"`
	Binary     string    `json:"binary,omitempty"`
	BinaryFrom string    `json:"binary_from,omitempty"`
	// EarlierHome marks a factory kept in the earlier home, which is not a
	// fault in it.
	EarlierHome bool `json:"earlier_home,omitempty"`
}

// Settled reports whether nothing more will be asked of the factory.
func (m Moved) Settled() bool { return m.State != MovedMoving }

// UpdateReport is everything `yoyo director update` shows once it is done.
type UpdateReport struct {
	Home      string   `json:"home"`
	LeftOut   []string `json:"left_out,omitempty"`
	Factories []Moved  `json:"factories"`
}

// AllOnNewest reports whether every factory asked is on its newest build.
func (r UpdateReport) AllOnNewest() bool {
	for _, factory := range r.Factories {
		if factory.State != MovedOnNewest {
			return false
		}
	}
	return true
}

// Updater asks every factory to take up its newest build and follows each.
type Updater struct {
	Reader Reader
	// Every and Follow are UpdateEvery and FollowLimit where left zero.
	Every  time.Duration
	Follow time.Duration
	// Sleep waits between asks, and answers false where ctx ended first; nil
	// waits on the clock.
	Sleep func(ctx context.Context, wait time.Duration) bool
	// Progress, where set, is told each answer that differs from the one
	// before it for the same factory. It may be called from several
	// goroutines at once.
	Progress func(Moved)
}

// Update lists the projects, leaves out those the configuration names, and
// asks every other one at once, each on its own, following each until it is
// settled or Follow has passed.
func (u Updater) Update(ctx context.Context, load func(home string) (Config, error)) (UpdateReport, error) {
	listing, err := u.Reader.Projects(ctx)
	if err != nil {
		return UpdateReport{}, err
	}
	config, err := load(listing.Home)
	if err != nil {
		return UpdateReport{}, err
	}
	covered, leftOut := Cover(listing, config)
	report := UpdateReport{Home: listing.Home, LeftOut: leftOut, Factories: make([]Moved, len(covered))}
	// Every factory at once rather than ReadsAtOnce at a time: each winds
	// down on its own clock, and holding one back behind the others would
	// hold back its move.
	var wait sync.WaitGroup
	for index := range covered {
		wait.Add(1)
		go func() {
			defer wait.Done()
			report.Factories[index] = u.follow(ctx, covered[index])
		}()
	}
	wait.Wait()
	return report, nil
}

// follow asks one factory, again every Every while it is moving, until it is
// settled or Follow has passed.
func (u Updater) follow(ctx context.Context, project Project) Moved {
	r := u.Reader
	moved := Moved{ID: project.ID, AskedAt: r.now()}
	reached, unreachable := r.Reach(project)
	moved.Directory, moved.Binary, moved.BinaryFrom = reached.Directory, reached.Binary, reached.BinaryFrom
	if reached.EarlierHome || unreachable != "" {
		moved.State, moved.EarlierHome, moved.AnsweredAt = MovedNotAsked, reached.EarlierHome, r.now()
		moved.Says = unreachable
		if reached.EarlierHome {
			moved.Says = whyEarlierHome("`yoyo update`")
		}
		u.progress(moved)
		return moved
	}
	deadline := moved.AskedAt.Add(u.followLimit())
	failed := 0
	last := ""
	for {
		answer, why := u.ask(ctx, r, reached)
		moved.Asks++
		moved.AnsweredAt = r.now()
		switch {
		case why != "" && strings.Contains(why, "exited with status 2"):
			// Exit status 2 is a command the factory's build does not take.
			moved.State = MovedNotAsked
			moved.Says = "its build is from before `yoyo update` existed, so it cannot be asked; it still moves onto a newer build by itself once one is installed (" + why + ")"
		case why != "":
			failed++
			if failed < failedAsksBeforeGivingUp {
				break
			}
			moved.State, moved.Says = MovedNotAsked, fmt.Sprintf("`yoyo update` failed %d times in a row: %s", failed, why)
		default:
			failed = 0
			moved.State, moved.Says, moved.Newest, moved.Waiting, moved.Notes = answer.State, answer.Says, answer.Newest, answer.Waiting, answer.Notes
		}
		if moved.State != "" && moved.State+moved.Says != last {
			last = moved.State + moved.Says
			u.progress(moved)
		}
		if moved.State != "" && moved.Settled() {
			return moved
		}
		if !r.now().Before(deadline) || ctx.Err() != nil {
			break
		}
		if !u.sleep(ctx, u.every()) {
			break
		}
	}
	if moved.State == "" {
		// Every ask so far failed, fewer times than gives up.
		moved.State, moved.Says = MovedNotAsked, "`yoyo update` did not answer before the director stopped asking"
	} else {
		moved.State = MovedStillMoving
		moved.Says = fmt.Sprintf("still moving when the director stopped asking after %s: %s", u.followLimit(), moved.Says)
	}
	u.progress(moved)
	return moved
}

// updateAnswer is `yoyo update --json` as the director reads it: by field
// name and leniently, so a factory on another build is still read.
type updateAnswer struct {
	State   string   `json:"state"`
	Says    string   `json:"says"`
	Newest  string   `json:"newest"`
	Waiting []string `json:"waiting"`
	Notes   []string `json:"notes"`
	Error   string   `json:"error"`
}

// ask runs the factory's `yoyo update --json` once, through the one way a
// factory is reached. A refusal or a factory that cannot move exits non-zero
// with its answer, so an answer that reads is taken whatever the exit status.
func (u Updater) ask(ctx context.Context, r Reader, reached Reached) (updateAnswer, string) {
	out, err := r.Command(ctx, reached, UpdateLimit, "update", "--json")
	var answer updateAnswer
	if len(out) > 0 && json.Unmarshal(out, &answer) == nil && answer.State != "" {
		switch answer.State {
		case MovedOnNewest, MovedMoving, MovedRefused, MovedCannot:
			return answer, ""
		}
		return answer, fmt.Sprintf("it answered with a state the director does not know, %q: %s", answer.State, answer.Says)
	}
	if answer.Error != "" {
		return answer, "it said: " + answer.Error
	}
	if err != nil {
		return answer, err.Error()
	}
	return answer, "it answered with something that could not be read"
}

func (u Updater) progress(moved Moved) {
	if u.Progress != nil {
		u.Progress(moved)
	}
}

func (u Updater) every() time.Duration {
	if u.Every > 0 {
		return u.Every
	}
	return UpdateEvery
}

func (u Updater) followLimit() time.Duration {
	if u.Follow > 0 {
		return u.Follow
	}
	return FollowLimit
}

func (u Updater) sleep(ctx context.Context, wait time.Duration) bool {
	if u.Sleep != nil {
		return u.Sleep(ctx, wait)
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// ProgressLine is one answer as `yoyo director update` prints it while it
// follows the factories.
func ProgressLine(moved Moved, zone *time.Location) string {
	return fmt.Sprintf("%s %s: %s: %s", moved.AnsweredAt.In(zone).Format("15:04:05 MST"), moved.ID, MovedWords(moved.State), moved.Says)
}

// Render is the report as `yoyo director update` prints it once every
// factory is settled or no longer followed.
func (r UpdateReport) Render(zone *time.Location) string {
	var out strings.Builder
	out.WriteString("\nWhere each factory's move onto its newest build ended. The director only asked, through each factory's own `yoyo update`; it stopped no process and built or installed nothing.\n")
	if len(r.LeftOut) > 0 {
		fmt.Fprintf(&out, "Left out by the director's configuration: %s.\n", strings.Join(r.LeftOut, ", "))
	}
	if len(r.Factories) == 0 {
		out.WriteString("\nNo factory on this machine is covered.\n")
		return out.String()
	}
	for _, factory := range r.Factories {
		fmt.Fprintf(&out, "\n%s: %s\n", factory.ID, MovedWords(factory.State))
		fmt.Fprintf(&out, "  last answer at %s, after %d %s\n", factory.AnsweredAt.In(zone).Format("2006-01-02 15:04:05 MST"), factory.Asks, plural(factory.Asks, "ask", "asks"))
		if factory.Says != "" {
			out.WriteString("  " + factory.Says + "\n")
		}
		for _, note := range factory.Notes {
			out.WriteString("  note: " + note + "\n")
		}
	}
	return out.String()
}

func plural(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}
