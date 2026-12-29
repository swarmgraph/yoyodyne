package config

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// Heavy checks: the configured checks only so many of may run at once on one
// machine, execution.heavy_checks, and how many of them all together may,
// execution.heavy_checks_total.
//
// A heavy check is named the way the check lists name it — "make race" — and
// a configured command is that check where it is the name, or begins with the
// name and then a space: "make race RACE_PACKAGES=..." is "make race". The
// longest name that matches is the one a command counts under. A command no
// name matches is not heavy and starts as soon as its turn in its own stage
// comes, which is every check of a project that names none.
//
// It selects how many may run at once and nothing else: a heavy check runs
// exactly what it would have run, under the same budget and the same reviewer,
// once it starts. Its budget and its stage's bound start when it launches, never
// while it waits for a place.

// DefaultHeavyCheckLimit is how many of a heavy check may run at once where the
// configuration names the check and gives no number.
const DefaultHeavyCheckLimit = 1

// HeavyCheck is the heavy check a command counts under, and how many of it may
// run at once on this machine; heavy is false for a command no name matches.
func (e Execution) HeavyCheck(command string) (name string, limit int, heavy bool) {
	command = strings.TrimSpace(command)
	for candidate, places := range e.HeavyChecks {
		key := strings.TrimSpace(candidate)
		if !heavyCheckMatches(key, command) || len(key) <= len(name) {
			continue
		}
		name, limit, heavy = key, places, true
	}
	if heavy && limit < 1 {
		limit = DefaultHeavyCheckLimit
	}
	return name, limit, heavy
}

// HeavyCheckTotal is how many heavy checks, of every kind together, may run at
// once on this machine: execution.heavy_checks_total where it is set, and
// otherwise the sum of the counts under execution.heavy_checks, which limits
// nothing the counts did not already. It is zero where no check is heavy.
func (e Execution) HeavyCheckTotal() int {
	if e.HeavyChecksTotal != nil {
		return *e.HeavyChecksTotal
	}
	return e.heavyCheckCountSum()
}

func (e Execution) heavyCheckCountSum() int {
	sum := 0
	for _, places := range e.HeavyChecks {
		if places < 1 {
			places = DefaultHeavyCheckLimit
		}
		sum += places
	}
	return sum
}

func heavyCheckMatches(name, command string) bool {
	if name == "" || !strings.HasPrefix(command, name) {
		return false
	}
	rest := command[len(name):]
	return rest == "" || unicode.IsSpace(rune(rest[0]))
}

// MinimumRunProcessLimit is the least execution.run_process_limit may be.
const MinimumRunProcessLimit = 200

// RunProcesses is the configured limit on one run's processes, and zero where
// none is.
func (e Execution) RunProcesses() int {
	if e.RunProcessLimit == nil {
		return 0
	}
	return *e.RunProcessLimit
}

// heavyCheckProblems refuses a heavy check that names no configured check, a
// number of places that would let none run, and a total that would let none run
// or that is more than the counts together allow. A name nothing matches would
// limit nothing and read as though it did, and so would a total above the sum
// of the counts.
func heavyCheckProblems(c Config) []string {
	var commands []string
	commands = append(commands, c.Checks...)
	commands = append(commands, c.LandingChecks...)
	commands = append(commands, c.DocumentChecks...)
	commands = append(commands, c.MainChecks...)
	commands = append(commands, c.Intent.Checks...)
	for _, check := range c.PathChecks {
		commands = append(commands, check.Command)
	}
	for _, step := range c.Install {
		commands = append(commands, step.Run)
	}
	names := make([]string, 0, len(c.Execution.HeavyChecks))
	for name := range c.Execution.HeavyChecks {
		names = append(names, name)
	}
	sort.Strings(names)
	var problems []string
	for _, name := range names {
		key := strings.TrimSpace(name)
		if key == "" {
			problems = append(problems, "execution.heavy_checks names a check with no name")
			continue
		}
		if places := c.Execution.HeavyChecks[name]; places < 1 {
			problems = append(problems, fmt.Sprintf("execution.heavy_checks gives %q %d places; at least one has to be able to run, and a check named with no number gets %d", key, places, DefaultHeavyCheckLimit))
		}
		matched := false
		for _, command := range commands {
			if heavyCheckMatches(key, strings.TrimSpace(command)) {
				matched = true
				break
			}
		}
		if !matched {
			problems = append(problems, fmt.Sprintf("execution.heavy_checks names %q, which is no configured check: name a check the way checks, landing_checks, document_checks, main_checks, intent.checks, path_checks, or install write it, such as %q for \"make race RACE_PACKAGES=...\"", key, "make race"))
		}
	}
	if total := c.Execution.HeavyChecksTotal; total != nil {
		sum := c.Execution.heavyCheckCountSum()
		switch {
		case *total < 1:
			problems = append(problems, fmt.Sprintf("execution.heavy_checks_total is %d; at least one heavy check has to be able to run, and leaving it out allows the sum of the counts under execution.heavy_checks", *total))
		case sum == 0:
			problems = append(problems, fmt.Sprintf("execution.heavy_checks_total is %d, but execution.heavy_checks names no check, so it would limit nothing: name the heavy checks, or leave the total out", *total))
		case *total > sum:
			problems = append(problems, fmt.Sprintf("execution.heavy_checks_total is %d, more than the %d places the counts under execution.heavy_checks give together, so it would limit nothing: make it at most %d, or leave it out to allow the sum", *total, sum, sum))
		}
	}
	return problems
}
