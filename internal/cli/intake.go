package cli

import (
	"fmt"
	"sort"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

// describeIntakeQueries is one line for each scheduled query, in name order,
// saying what it calls, how often, the time format it writes and reads, or, for
// a source that returns only its newest messages, the count it asks for and the
// argument that carries it, and whose messages it takes. A query that
// takes messages from anybody says so in words and as the line that set it,
// because that is the setting an operator most needs to see.
func describeIntakeQueries(intake config.Intake) []string {
	names := make([]string, 0, len(intake.Queries))
	for name := range intake.Queries {
		names = append(names, name)
	}
	sort.Strings(names)
	lines := make([]string, 0, len(names))
	for _, name := range names {
		query := intake.Queries[name]
		from := fmt.Sprintf("messages from %d listed senders", len(query.Senders))
		if len(query.Senders) == 1 {
			from = "messages from 1 listed sender"
		}
		if query.Anyone {
			from = "messages from anyone (anyone: true)"
		}
		times := "with times written as " + describeIntakeTimeFormat(query.Format())
		if query.Newest() {
			times = fmt.Sprintf("for its newest %d messages, the count put in its %s argument, with each message's time read as %s", query.AskCount(), query.CountArgument, describeIntakeTimeFormat(query.Format()))
		}
		lines = append(lines, fmt.Sprintf("intake query %s: calls %s every %s %s, %s, read by %s on %s and judged by the rules in %s, questions to %s",
			name, query.Tool, query.Every, times, from, query.Reader.Model, query.Reader.Provider, query.Rules, query.Questions))
	}
	return lines
}

// describeIntakeTimeFormat names a query's time format as its setting writes it,
// with what that means in words.
func describeIntakeTimeFormat(format config.IntakeTimeFormat) string {
	switch format {
	case config.IntakeTimeUnixSeconds:
		return "unix_seconds (whole seconds since 1970)"
	case config.IntakeTimeRFC3339:
		return "rfc3339 (a date and time in UTC)"
	}
	return string(format)
}
