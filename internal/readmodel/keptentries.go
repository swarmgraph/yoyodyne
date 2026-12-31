package readmodel

// The entries and rows a page keeps where only some of a section's records
// could not be read.
//
// What waits on a decision, the problems, the program managers, the management
// roles' availability and the epics' cards are each made from many records.
// One that cannot be read must not freeze the rest, so each entry or row lost
// to it is put back by itself, saying when it was read, beside what this
// reading found. It is never put among this reading's own entries, because it
// may have been settled since.
//
// What is put back is from the last time its record was read whole. A record
// read in part gives what it could, and nothing says whether an entry missing
// from it was settled or lost, so that entry is put back too.

import (
	"slices"
	"strings"
	"time"
)

// KeptProblem is one entry put back. A blocked entry carries the group it was
// listed in and its place in it, as BlockedGroups has them.
type KeptProblem struct {
	Problem
	LastReadAt time.Time     `json:"last_read_at"`
	Group      string        `json:"group,omitempty"`
	GroupName  string        `json:"group_name,omitempty"`
	Listed     *BlockedEntry `json:"listed,omitempty"`
	// OnLine reports an entry of the needs-a-human line.
	OnLine bool `json:"on_line,omitempty"`
}

// The records several entries come from, named at more than one place.
const (
	entriesOfSwitches = "holds and directives"
	entriesOfQueue    = "admitted work"
	entriesOfRuns     = "run records"
)

// entrySource is one record a reading's entries come from: why it could not be
// read, where it could not, and the entries it gave.
type entrySource struct {
	name, problem string
	entries       []string
}

// readEntries records what one record gave, or why it could not be read. One
// named more than once is one record.
func (s *Standing) readEntries(name, problem string, entries ...Attention) {
	at := slices.IndexFunc(s.sources, func(source entrySource) bool { return source.name == name })
	if at < 0 {
		at = len(s.sources)
		s.sources = append(s.sources, entrySource{name: name})
	}
	source := &s.sources[at]
	source.problem = joinNew(source.problem, problem)
	for _, entry := range entries {
		source.entries = append(source.entries, attentionIdentity(entry))
	}
}

// joinNew is joinProblems without saying again any part of the second that the
// first already says.
func joinNew(first, second string) string {
	for _, part := range strings.Split(second, "; ") {
		if !strings.Contains(first, part) {
			first = joinProblems(first, part)
		}
	}
	return first
}

// keptEntries is the entries one record gave when it was last read whole.
type keptEntries struct {
	problems []KeptProblem
	names    map[string]string
}

// partSection is the health of a section made from many records, whose problem
// says what this reading lacks.
func (k *KeptSections) partSection(standing *Standing, name, what, problem string) {
	health := SectionHealth{What: what, TakenAt: standing.ObservedAt}
	if problem == "" {
		k.whole[name] = standing.ObservedAt
	} else {
		health = SectionHealth{What: what, TakenAt: k.whole[name], Failure: problem, FailedAt: standing.ObservedAt, Partly: true}
	}
	standing.SectionHealth[name] = health
}

// keepEntries puts back, in KeptProblems, the entries lost to a record this
// reading could not read. The reports not yet handled are left to the reports'
// own section.
func (k *KeptSections) keepEntries(standing *Standing) {
	type place struct {
		group BlockedGroup
		entry BlockedEntry
	}
	places := map[string]place{}
	for _, group := range standing.BlockedGroups {
		for _, entry := range group.Entries {
			places[entry.Identity] = place{group, entry}
		}
	}
	onLine := map[string]bool{}
	for _, entry := range standing.NeedsHuman {
		onLine[attentionIdentity(entry)] = true
	}
	current := map[string]bool{}
	for _, problem := range standing.Problems {
		current[attentionIdentity(problem.Entry)] = true
	}
	blocked, problems := standing.NeedsHumanProblem, standing.ProblemsProblem
	kept := map[string]bool{}
	for _, source := range standing.sources {
		if source.problem == "" {
			whole := keptEntries{names: standing.WorkItemNames}
			for _, problem := range standing.Problems {
				identity := attentionIdentity(problem.Entry)
				if !slices.Contains(source.entries, identity) || (problem.Kind == ProblemBlocked && IsUnhandledReport(problem.Entry)) {
					continue
				}
				entry := KeptProblem{Problem: problem, LastReadAt: standing.ObservedAt, OnLine: onLine[identity]}
				if at, listed := places[problem.Identity]; listed {
					entry.Group, entry.GroupName, entry.Listed = at.group.Key, at.group.Name, &at.entry
				}
				whole.problems = append(whole.problems, entry)
			}
			k.entries[source.name] = whole
			continue
		}
		for _, problem := range k.entries[source.name].problems {
			if current[attentionIdentity(problem.Entry)] || kept[problem.Identity] {
				continue
			}
			kept[problem.Identity] = true
			standing.KeptProblems = append(standing.KeptProblems, problem)
			standing.alsoName(k.entries[source.name].names)
			if problem.Kind == ProblemBlocked {
				blocked = joinNew(blocked, source.problem)
			} else {
				problems = joinNew(problems, source.problem)
			}
		}
	}
	k.partSection(standing, "needs_human", "what waits on a decision", blocked)
	k.partSection(standing, "problems", "the problems", problems)
}

// keepRows puts back the program managers' rows, the unavailable management
// roles and the epics' cards whose records could not be read, each marked with
// when it was read.
func (k *KeptSections) keepRows(standing *Standing) {
	at := standing.ObservedAt
	keepRows(k.managers, at, &standing.ProgramManagers, standing.ProgramManagersProblem != "",
		func(row ProgramManager) string { return row.Agent },
		func(row ProgramManager) bool { return !row.unread },
		func(row *ProgramManager, read time.Time) { row.LastReadAt = &read })
	k.partSection(standing, "program_managers", "the program managers", standing.ProgramManagersProblem)

	keepRows(k.roles, at, &standing.RoleAvailability, standing.RoleAvailabilityProblem != "",
		func(row RoleAvailability) string { return string(row.Role) + ":" + row.Agent },
		func(row RoleAvailability) bool { return row.Unavailable || standing.RoleAvailabilityProblem == "" },
		func(row *RoleAvailability, read time.Time) { row.LastReadAt = &read })
	k.partSection(standing, "role_availability", "which management roles are unavailable", standing.RoleAvailabilityProblem)

	// Where the record of the named epics could not be read, the whole section
	// has been put back already (standingSections).
	if standing.Epics == nil || standing.SectionHealth[sectionEpics].Failure != "" {
		return
	}
	problem := standing.Epics.ItemsProblem
	for _, open := range standing.Epics.Open {
		if open.Problem != "" {
			problem = joinNew(problem, open.Problem)
		}
	}
	keepRows(k.epics, at, &standing.Epics.Open, false,
		func(card OpenEpic) string { return card.WorkItemID },
		func(card OpenEpic) bool { return standing.Epics.ItemsProblem == "" && card.Problem == "" },
		func(card *OpenEpic, read time.Time) { card.LastReadAt = &read })
	k.partSection(standing, sectionEpics, "the open epics", problem)
	k.good[sectionEpics].figures.Epics.Open = standing.Epics.Open
}

// keptRow is one row as it was last read whole, and when.
type keptRow[T any] struct {
	row T
	at  time.Time
}

// keepRows replaces each row that was not read whole with the last one that
// was, marked with when that was, and remembers each that was. Where lost says
// so, a row that is no longer there at all is put back as well.
func keepRows[T any](good map[string]keptRow[T], at time.Time, rows *[]T, lost bool, key func(T) string, whole func(T) bool, mark func(*T, time.Time)) {
	there := map[string]bool{}
	shown := slices.Clone(*rows)
	for index, row := range shown {
		there[key(row)] = true
		if whole(row) {
			good[key(row)] = keptRow[T]{row, at}
		} else if old, found := good[key(row)]; found {
			shown[index] = old.row
			mark(&shown[index], old.at)
		}
	}
	var gone []string
	for name := range good {
		if !there[name] {
			gone = append(gone, name)
		}
	}
	slices.Sort(gone)
	for _, name := range gone {
		if !lost {
			delete(good, name)
			continue
		}
		old := good[name]
		mark(&old.row, old.at)
		shown = append(shown, old.row)
	}
	*rows = shown
}
