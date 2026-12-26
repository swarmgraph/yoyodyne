package doccheck

import (
	"fmt"
	"math"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	// DefaultBudgetShare is the part of the previous week's known provider
	// spend the weekly budget for document upkeep is, where the configuration
	// names no budget of its own.
	DefaultBudgetShare = 0.10
	// MinimumDocumentCost is the least a scheduled pass expects one document
	// to cost: it starts on a document only where what is left of the budget
	// covers the larger of this and what that document's last upkeep cost.
	MinimumDocumentCost = 1.0
)

// Budget is the week's budget for document upkeep: the quick checks after
// each landing and the scheduled document pass together, by provider reported
// cost (docs/designs/design-document-upkeep.md, section 5). The week is the
// one the weekly cost figures count, Monday to Sunday in the zone given.
type Budget struct {
	// WeekStart is the Monday the week began, and NextWeek the Monday the
	// next one begins, when documents waiting on the budget are taken again.
	WeekStart time.Time `json:"week_start"`
	NextWeek  time.Time `json:"next_week"`
	// Unlimited says no limit applies: the configuration names none and no
	// spend is recorded before this week, so there is no previous week to take
	// a tenth of.
	Unlimited bool `json:"unlimited"`
	// Configured says LimitUSD is the configuration's
	// documents.upkeep_weekly_budget rather than a tenth of the previous
	// week's known spend, PreviousWeekUSD.
	Configured      bool    `json:"configured"`
	LimitUSD        float64 `json:"limit_usd"`
	PreviousWeekUSD float64 `json:"previous_week_usd"`
	// SpentUSD is the known cost of document upkeep this week, and Unpriced
	// how many of its calls the provider never priced, which make SpentUSD a
	// floor.
	SpentUSD float64 `json:"spent_usd"`
	Unpriced int     `json:"unpriced,omitempty"`
}

// WeekBudget works out the budget for the week holding now from the spend log
// and the configured limit, nil where the configuration names none.
func WeekBudget(lines []runstate.Spend, configured *float64, now time.Time, zone *time.Location) Budget {
	return WeekBudgetOf(runstate.SpendLog{Lines: lines}, configured, now, zone)
}

// BudgetReadsFrom is the first moment WeekBudgetOf reads a line from: the
// start of the week before the one holding now.
func BudgetReadsFrom(now time.Time, zone *time.Location) time.Time {
	return weekStart(now, zone).AddDate(0, 0, -7)
}

// WeekBudgetOf is WeekBudget over a reading of the spend log, which may be
// narrowed to the lines from BudgetReadsFrom on: a reading that left earlier
// lines out says so, and spend recorded before this week is what that asks.
func WeekBudgetOf(log runstate.SpendLog, configured *float64, now time.Time, zone *time.Location) Budget {
	lines := log.Lines
	if zone == nil {
		zone = time.UTC
	}
	start := weekStart(now, zone)
	budget := Budget{WeekStart: start, NextWeek: start.AddDate(0, 0, 7)}
	previous := start.AddDate(0, 0, -7)
	recordedBefore := log.Earlier
	for _, line := range lines {
		at := line.At
		if at.Before(start) {
			recordedBefore = true
			if !at.Before(previous) && line.Known() {
				budget.PreviousWeekUSD += line.AmountUSD
			}
			continue
		}
		if line.Phase != runstate.SpendPhaseDocumentUpkeep || !at.Before(budget.NextWeek) {
			continue
		}
		if line.Known() {
			budget.SpentUSD += line.AmountUSD
		} else {
			budget.Unpriced++
		}
	}
	switch {
	case configured != nil:
		budget.Configured, budget.LimitUSD = true, *configured
	case recordedBefore:
		budget.LimitUSD = budget.PreviousWeekUSD * DefaultBudgetShare
	default:
		budget.Unlimited = true
	}
	return budget
}

// weekStart is the Monday the week holding now began, in zone, UTC where nil.
func weekStart(now time.Time, zone *time.Location) time.Time {
	if zone == nil {
		zone = time.UTC
	}
	local := now.In(zone)
	back := (int(local.Weekday()) + 6) % 7
	return time.Date(local.Year(), local.Month(), local.Day()-back, 0, 0, 0, 0, zone)
}

// Left is what the week's budget has left, never below zero, and +Inf where
// it is unlimited.
func (b Budget) Left() float64 {
	if b.Unlimited {
		return math.Inf(1)
	}
	return math.Max(0, b.LimitUSD-b.SpentUSD)
}

// Spent says nothing is left of the week's budget, so no quick check and no
// scheduled document pass spends until the next week begins.
func (b Budget) Spent() bool { return !b.Unlimited && b.SpentUSD >= b.LimitUSD }

// Reserved says a round of checks after a landing (round.go) makes no more
// calls: what is left of the week's budget is below the RoundReserveShare of
// its limit kept for the daily pass, or nothing is left at all. An unlimited
// week keeps no reserve.
func (b Budget) Reserved() bool {
	return !b.Unlimited && (b.Spent() || b.Left() < b.LimitUSD*RoundReserveShare)
}

// Covers says what is left covers one more document whose last upkeep cost
// last: the larger of that and MinimumDocumentCost.
func (b Budget) Covers(last float64) bool {
	return b.Unlimited || b.Left() >= math.Max(last, MinimumDocumentCost)
}

// CoversCheck says what is left covers one more check against the code of a
// document whose last check cost last. A check runs on the lightest model and
// costs far less than a writing turn, so it is held to no floor of its own:
// only to something being left, and to that last cost.
func (b Budget) CoversCheck(last float64) bool {
	return b.Unlimited || b.Left() > 0 && b.Left() >= last
}

// Add counts a call just made against the week, so a pass that made several
// does not wait for the spend log to be read again to see them.
func (b *Budget) Add(costUSD float64, known bool) {
	if known {
		b.SpentUSD += costUSD
	} else {
		b.Unpriced++
	}
}

// Line says the budget in one sentence for `yoyo status` and `yoyo document
// due`: the limit and where it comes from, what has been spent, and, once it
// is spent, that documents due wait until the next week begins, in local time.
func (b Budget) Line() string {
	spent := fmt.Sprintf("$%.2f spent", b.SpentUSD)
	if b.Unpriced > 0 {
		spent = fmt.Sprintf("at least $%.2f spent, %d call(s) unpriced", b.SpentUSD, b.Unpriced)
	}
	switch {
	case b.Unlimited:
		return fmt.Sprintf("document upkeep budget: no limit this week, because no earlier week's spend is recorded to take a tenth of; %s since %s", spent, b.WeekStart.Local().Format("Mon Jan 2"))
	case b.Spent():
		return fmt.Sprintf("document upkeep budget: spent, %s of $%.2f %s; documents due wait until the next week begins, %s", spent, b.LimitUSD, b.source(), b.NextWeek.Local().Format("Mon Jan 2 15:04 MST"))
	}
	return fmt.Sprintf("document upkeep budget: $%.2f left this week, %s of $%.2f %s", b.Left(), spent, b.LimitUSD, b.source())
}

func (b Budget) source() string {
	if b.Configured {
		return "set by documents.upkeep_weekly_budget"
	}
	return fmt.Sprintf("(a tenth of last week's known provider spend of $%.2f)", b.PreviousWeekUSD)
}
