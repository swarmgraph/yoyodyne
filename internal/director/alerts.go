package director

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// AlertsFile is where the watch keeps, for each factory, the last state it
// told the operator about and the last count of decisions waiting on him,
// under DirectoryName, keyed by the factory's project id. It records only what the
// operator has already been told: no work waits on it and nothing is owed
// through it, and losing it costs at most one repeated message, because the
// watch reads every factory again before telling anyone (docs/designs/
// director.md, section 3, which also records why it needs none of the four
// lists of the waiting records rule). The watch, holding the one lease per
// machine, is its only writer.
const AlertsFile = "alerts.json"

// Reminder is how often, at most, the operator is told again about a factory
// that stays in a state he was already told about.
const Reminder = 4 * time.Hour

// Readings is how many readings in a row a factory has to be in a state worth
// telling before it is told. A factory moving onto a new build stops its
// scheduler for a moment, and one reading would alert on that.
const Readings = 2

// StatusCommand is what every message names as the way to see more.
const StatusCommand = "yoyo director status"

// Alerts is the whole of alerts.json.
type Alerts struct {
	Factories map[string]Entry `json:"factories"`
}

// Entry is one factory's line in alerts.json.
type Entry struct {
	// Told is the state the operator was last told about, or the healthy
	// state the factory was last read in where nothing needed telling; Since
	// is when that state began, and ToldAt when he was last told.
	Told   State     `json:"told,omitempty"`
	Since  time.Time `json:"since,omitzero"`
	ToldAt time.Time `json:"told_at,omitzero"`
	// Seen is the state of the latest reading, SeenSince when the readings
	// in a row in that state began, and SeenReadings how many there were.
	Seen         State     `json:"seen,omitempty"`
	SeenSince    time.Time `json:"seen_since,omitzero"`
	SeenReadings int       `json:"seen_readings,omitempty"`
	// Waiting is how many decisions the factory's own status last listed as
	// the operator's (Yours), on the latest reading that could read its list.
	// The ruling of section 3 covers it as one more field of this entry.
	Waiting int `json:"waiting,omitempty"`
}

// Message is one line to tell the operator, and the factories it tells about.
type Message struct {
	Line      string
	Factories []string
	// waiting marks a message about a growing list of decisions, which Untold
	// puts back the count for rather than the state.
	waiting bool
}

// Worth telling: the states a factory is alerted for. Working and Idle are
// the states it recovers into.
func alerting(state State) bool {
	return state == NotReadable || state == Stopped || state == Paused || state == Stuck
}

// LoadAlerts reads alerts.json from the machine home. A home with none is a
// watch that has told nobody anything yet.
func LoadAlerts(home string) (Alerts, error) {
	path := filepath.Join(home, DirectoryName, AlertsFile)
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Alerts{Factories: map[string]Entry{}}, nil
	}
	if err != nil {
		return Alerts{}, fmt.Errorf("the director's record of what it has told %s could not be read: %w", path, err)
	}
	var alerts Alerts
	if err := json.Unmarshal(content, &alerts); err != nil {
		return Alerts{}, fmt.Errorf("the director's record of what it has told %s could not be read: %w", path, err)
	}
	if alerts.Factories == nil {
		alerts.Factories = map[string]Entry{}
	}
	return alerts, nil
}

// SaveAlerts writes alerts.json whole, through the confined writer, so an
// interrupted write leaves the earlier record rather than half of this one.
func SaveAlerts(home string, alerts Alerts) error {
	root, err := repowrite.NewRoot(home)
	if err != nil {
		return err
	}
	content, err := json.MarshalIndent(alerts, "", "  ")
	if err != nil {
		return err
	}
	_, err = root.WriteFile(DirectoryName+"/"+AlertsFile, append(content, '\n'))
	return err
}

// Plan takes one reading of every covered factory and answers what alerts.json
// becomes and what to tell the operator. A factory no longer covered is
// dropped. The caller tells each message and, for one it could not tell
// anywhere, calls Untold so the next reading tries again.
func (a Alerts) Plan(factories []Factory, now time.Time, zone *time.Location) (Alerts, []Message) {
	next := Alerts{Factories: map[string]Entry{}}
	var alerts, reminders, recoveries, earlier []told
	var grown []Message
	for _, factory := range factories {
		entry := a.Factories[factory.ID]
		if factory.State == StillReading {
			// A read still running within its limit is no reading at all: it
			// neither starts nor continues a run of readings in a state, tells
			// nothing, and keeps the last count of decisions, so a slow factory
			// is never alerted on for being slow.
			next.Factories[factory.ID] = entry
			continue
		}
		if entry.Seen == factory.State {
			entry.SeenReadings++
		} else {
			entry.Seen, entry.SeenSince, entry.SeenReadings = factory.State, factory.ReadAt, 1
		}
		item := told{id: factory.ID, state: factory.State, why: factory.Why, since: entry.SeenSince, was: entry.Told}
		switch {
		case factory.State == EarlierHome:
			// Told once, on its first reading, since it is not a stop and does
			// not come and go; it is never reminded, and leaving it is not told.
			if entry.Told != EarlierHome {
				entry.Told, entry.Since, entry.ToldAt = EarlierHome, entry.SeenSince, now
				earlier = append(earlier, item)
			}
		case alerting(factory.State) && entry.Told == factory.State:
			if now.Sub(entry.ToldAt) >= Reminder {
				item.since = entry.Since
				entry.ToldAt = now
				reminders = append(reminders, item)
			}
		case alerting(factory.State):
			if entry.SeenReadings >= Readings {
				entry.Told, entry.Since, entry.ToldAt = factory.State, entry.SeenSince, now
				alerts = append(alerts, item)
			}
		case alerting(entry.Told):
			entry.Told, entry.Since, entry.ToldAt = factory.State, entry.SeenSince, now
			recoveries = append(recoveries, item)
		default:
			entry.Told, entry.Since = factory.State, entry.SeenSince
		}
		if count, read := yoursOn(factory); read {
			if count > entry.Waiting {
				grown = append(grown, Message{
					Line:      waitingLine(factory.ID, count, entry.Waiting),
					Factories: []string{factory.ID},
					waiting:   true,
				})
			}
			entry.Waiting = count
		}
		next.Factories[factory.ID] = entry
	}
	alerts = next.lapsedTogether(alerts, factories, now)
	var messages []Message
	messages = append(messages, grouped(alerts, "", zone)...)
	messages = append(messages, grouped(reminders, "still ", zone)...)
	for _, item := range earlier {
		messages = append(messages, Message{
			Line:      fmt.Sprintf("%s is kept in the earlier home, so the director cannot read its status; `%s` moves it. More: %s", item.id, MigrateCommand, StatusCommand),
			Factories: []string{item.id},
		})
	}
	for _, item := range recoveries {
		messages = append(messages, Message{
			Line:      fmt.Sprintf("%s is %s again since %s, after being %s. More: %s", item.id, item.state.Words(), stamp(item.since, zone), item.was.Words(), StatusCommand),
			Factories: []string{item.id},
		})
	}
	return next, append(messages, grown...)
}

// yoursOn is how many decisions a reading lists as the operator's, and
// whether its list could be read at all. A reading that could not is no
// count, so the count kept is the last one read rather than a drop to none
// that the next good reading would tell again as growth.
func yoursOn(factory Factory) (int, bool) {
	if factory.State == NotReadable || len(factory.Status) == 0 {
		return 0, false
	}
	waiting, _, err := WaitingOf(factory.Status)
	if err != nil {
		return 0, false
	}
	return Yours(waiting), true
}

// waitingLine tells the operator that a factory's list of decisions waiting
// on him has grown, and how many wait now.
func waitingLine(id string, count, was int) string {
	verb := "are"
	if count == 1 {
		verb = "is"
	}
	line := fmt.Sprintf("%s: %s %s waiting on you", id, decisions(count), verb)
	if was > 0 {
		line += fmt.Sprintf(", up from %d", was)
	}
	return line + ". More: " + WaitingCommand
}

// Untold puts back, for the factories a message names, what the operator had
// last been told before it, keeping the readings, so the next reading tells
// it again: the state, or for a message about a growing list, the count.
func (a Alerts) Untold(before Alerts, message Message) {
	for _, id := range message.Factories {
		entry, earlier := a.Factories[id], before.Factories[id]
		if message.waiting {
			entry.Waiting = earlier.Waiting
			a.Factories[id] = entry
			continue
		}
		entry.Told, entry.Since, entry.ToldAt = earlier.Told, earlier.Since, earlier.ToldAt
		a.Factories[id] = entry
	}
}

type told struct {
	id, why    string
	state, was State
	since      time.Time
}

func providerPaused(state State, why string) bool {
	return state == Paused && (why == WhyProviderAway || why == WhyProviderOutOfUsage)
}

// lapsedTogether adds, when any factory is told it has paused on its
// provider, every other factory paused the same way on this reading and not
// yet told so, even on its first reading: a lapsed provider login pauses every
// factory at once, the two-reading rule exists for a move onto a new build
// rather than for this, and the operator is told once, naming them all, rather
// than once now and once a minute later.
func (a Alerts) lapsedTogether(alerts []told, factories []Factory, now time.Time) []told {
	if !slices.ContainsFunc(alerts, func(item told) bool { return providerPaused(item.state, item.why) }) {
		return alerts
	}
	for _, factory := range factories {
		entry := a.Factories[factory.ID]
		if !providerPaused(factory.State, factory.Why) || entry.Told == factory.State {
			continue
		}
		entry.Told, entry.Since, entry.ToldAt = factory.State, entry.SeenSince, now
		a.Factories[factory.ID] = entry
		alerts = append(alerts, told{id: factory.ID, state: factory.State, why: factory.Why, since: entry.SeenSince})
	}
	return alerts
}

// grouped is one message for each factory told, except that every factory
// paused on its provider for the same reason is named in one message.
func grouped(items []told, still string, zone *time.Location) []Message {
	var messages []Message
	byWhy := map[string][]told{}
	var whys []string
	for _, item := range items {
		if providerPaused(item.state, item.why) {
			if _, seen := byWhy[item.why]; !seen {
				whys = append(whys, item.why)
			}
			byWhy[item.why] = append(byWhy[item.why], item)
			continue
		}
		messages = append(messages, Message{
			Line:      fmt.Sprintf("%s is %s%s since %s. More: %s", item.id, still, item.state.Words(), stamp(item.since, zone), StatusCommand),
			Factories: []string{item.id},
		})
	}
	for _, why := range whys {
		group := byWhy[why]
		ids := make([]string, 0, len(group))
		since := group[0].since
		for _, item := range group {
			ids = append(ids, item.id)
			if item.since.Before(since) {
				since = item.since
			}
		}
		cause := "the provider is not logged in or cannot be reached"
		if why == WhyProviderOutOfUsage {
			cause = "the provider is out of usage"
		}
		subject := ids[0] + " is"
		if len(ids) > 1 {
			subject = strings.Join(ids, ", ") + " are"
		}
		messages = append(messages, Message{
			Line:      fmt.Sprintf("%s %sPaused since %s: %s. More: %s", subject, still, stamp(since, zone), cause, StatusCommand),
			Factories: ids,
		})
	}
	return messages
}

// stamp is a time as the operator reads it: local, with the zone named.
func stamp(at time.Time, zone *time.Location) string {
	return at.In(zone).Format("2006-01-02 15:04 MST")
}
