package runstate

// What each provider account has been spent, which one was spent last, and
// which are held by a run whose record cannot be read.
//
// The answers come out of the run records rather than out of a ledger kept
// beside them. Every run already writes down the account it ran under and every
// run's event log already carries what its invocations cost, so a second store
// counting the same money would be a number that could disagree with the runs it
// was counting — and the one thing an operator cannot adjudicate is two of their
// own surfaces disagreeing about what they spent.
//
// It is also what makes the pool's rotation durable without a cursor of its own.
// The account a run recorded is where the rotation had got to, so it survives a
// crash, a second process, and a machine that was off for a week, for the same
// reason the run itself does.
//
// None of it reads every record. The run index holds each run's account and
// start (runindex.go), so the cursor is read from the index alone, and the
// spend over a window reads only the records the index says started inside it,
// with their event logs. A record that will not read costs that record and
// never the choice: what can still be made out of it says whether it may still
// be going, and so holds its account, or has ended, and so leaves its spend
// unknown and named.

import (
	"errors"
	"os"
	"sort"
	"time"
)

// AccountSpend is what one account has cost over a window, and how much of that
// window's evidence survives. An account with unknown runs has been spent more
// than this says: the total is a floor, exactly as an item's price is.
type AccountSpend struct {
	Alias   string  `json:"alias"`
	CostUSD float64 `json:"cost_usd"`
	// Runs counts the runs the figure covers, unpriceable ones included, because
	// how much work an account served is as much of the answer as what it cost.
	Runs int `json:"runs,omitempty"`
	// UnknownRuns counts the runs whose evidence is gone. While it is non-zero the
	// total is a lower bound, and a budget read against it is generous rather than
	// wrong — which is the direction to be wrong in, since the alternative is
	// standing an account down over money nobody can show was spent.
	UnknownRuns int `json:"unknown_runs,omitempty"`
	// Unreadable names each run counted under UnknownRuns because its record
	// would not read, so an incomplete total says which run it is missing.
	Unreadable []string `json:"unreadable_runs,omitempty"`
}

// Known reports a figure every run behind it could be priced from.
func (a AccountSpend) Known() bool { return a.UnknownRuns == 0 }

// AccountQuery is what account choice asks of the run records: the start of
// the window spend is added up over, and whether to add it up at all. A
// project that budgeted nothing asks for no spend, and its choice reads the
// run index and no run record.
type AccountQuery struct {
	Since  time.Time
	Priced bool
}

// AccountReading is what account choice reads off the run records.
type AccountReading struct {
	// LastServed is the account the most recently started run recorded, which
	// is where the pool's rotation had got to.
	LastServed string
	// Spends is what each account cost over the window, in alias order, where
	// the query asked for it.
	Spends []AccountSpend
	// Held is each account a run holds whose record will not read and whose
	// status does not say it ended, with those runs. Nobody can say such a run
	// is not still spending its account, so the account is not handed to a new
	// run until the record reads.
	Held map[string][]string
	// HeldUnnamed is each such run whose account could not be made out either,
	// so which account it holds is unknown.
	HeldUnnamed []string
	// Unattributed is each finished run whose record will not read, may have
	// started inside the window, and whose account could not be made out: its
	// spend is missing from the window's total and from no account in
	// particular.
	Unattributed []string
}

// Spent is the known spend of each account, the mapping the pool reads its
// budgets against.
func (r AccountReading) Spent() map[string]float64 {
	spent := make(map[string]float64, len(r.Spends))
	for _, spend := range r.Spends {
		spent[spend.Alias] = spend.CostUSD
	}
	return spent
}

// Incomplete reports a reading whose spend leaves out some run's.
func (r AccountReading) Incomplete() bool {
	if len(r.Unattributed) > 0 {
		return true
	}
	for _, spend := range r.Spends {
		if !spend.Known() {
			return true
		}
	}
	return false
}

// ReadAccounts reads what account choice needs from the run index and the
// records it chooses. A run whose invocations were made on more than one
// account — a slot's alternate, or a switch after a usage limit — has each
// invocation's cost put against the account its terminal names (accountSplit),
// never the whole run against the last account it recorded. A run that
// recorded no account is left out rather than pooled under a name nobody
// chose: records written before the alias was carried say nothing about which
// account they spent, and inventing one would put somebody else's money
// against a budget.
func (s *Store) ReadAccounts(query AccountQuery) (AccountReading, error) {
	return rebuildingOnce(s, func(last bool) (AccountReading, error) {
		index, err := s.runIndex()
		if err != nil {
			return AccountReading{}, err
		}
		return s.readAccounts(index, query, last)
	})
}

func (s *Store) readAccounts(index runIndex, query AccountQuery, last bool) (AccountReading, error) {
	reading := AccountReading{LastServed: lastServedOf(index), Held: map[string][]string{}}
	byAlias := make(map[string]*AccountSpend)
	account := func(alias string) *AccountSpend {
		spend, seen := byAlias[alias]
		if !seen {
			spend = &AccountSpend{Alias: alias}
			byAlias[alias] = spend
		}
		return spend
	}
	unknown := func(alias, runID string) {
		if alias == "" {
			reading.Unattributed = append(reading.Unattributed, runID)
			return
		}
		spend := account(alias)
		spend.Runs++
		spend.UnknownRuns++
		spend.Unreadable = append(spend.Unreadable, runID)
	}
	unreadable := make([]string, 0, len(index.Unreadable))
	for runID := range index.Unreadable {
		unreadable = append(unreadable, runID)
	}
	sort.Strings(unreadable)
	for _, runID := range unreadable {
		left := index.Unreadable[runID]
		if mayBeGoing(left) {
			if left.AccountAlias == "" {
				reading.HeldUnnamed = append(reading.HeldUnnamed, runID)
			} else {
				reading.Held[left.AccountAlias] = append(reading.Held[left.AccountAlias], runID)
			}
		}
		// A start that could not be made out could be inside any window.
		if query.Priced && (left.StartedAt.IsZero() || !left.StartedAt.Before(query.Since)) {
			unknown(left.AccountAlias, runID)
		}
	}
	if query.Priced {
		chosen := chosenBy(index, func(entry runIndexEntry) bool {
			return entry.AccountAlias != "" && !entry.StartedAt.Before(query.Since)
		})
		for _, runID := range chosen {
			state, err := s.Read(runID)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil && !last {
				return AccountReading{}, errChosenUnreadable
			}
			if err != nil {
				// Changed again since the index was rebuilt: what the index
				// said of it is all there is.
				entry := index.Runs[runID]
				unknown(entry.AccountAlias, runID)
				if entry.InFlight || !entry.Status.Terminal() {
					reading.Held[entry.AccountAlias] = append(reading.Held[entry.AccountAlias], runID)
				}
				continue
			}
			if state.AccountAlias == "" || state.StartedAt.Before(query.Since) {
				continue
			}
			price, split := s.accountSplit(state)
			if !price.Known() {
				spend := account(state.AccountAlias)
				spend.Runs++
				spend.UnknownRuns++
				continue
			}
			// A run is counted once under every account it was charged to, and
			// under the account it recorded where it was charged nothing.
			if len(split) == 0 {
				account(state.AccountAlias).Runs++
			}
			for alias, cost := range split {
				spend := account(alias)
				spend.Runs++
				spend.CostUSD += cost
			}
		}
	}
	aliases := make([]string, 0, len(byAlias))
	for alias := range byAlias {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)
	reading.Spends = make([]AccountSpend, 0, len(aliases))
	for _, alias := range aliases {
		reading.Spends = append(reading.Spends, *byAlias[alias])
	}
	return reading, nil
}

// SpendByAccountSince reports what each account has cost across the runs started
// at or after a moment, one entry per account in alias order (ReadAccounts).
func (s *Store) SpendByAccountSince(since time.Time) ([]AccountSpend, error) {
	reading, err := s.ReadAccounts(AccountQuery{Since: since, Priced: true})
	if err != nil {
		return nil, err
	}
	return reading.Spends, nil
}

// SpentByAccountSince is the same evidence as the mapping the pool reads its
// budgets against. It exists beside the listing because a caller deciding
// where to send the next run wants a lookup rather than a report.
func (s *Store) SpentByAccountSince(since time.Time) (map[string]float64, error) {
	reading, err := s.ReadAccounts(AccountQuery{Since: since, Priced: true})
	if err != nil {
		return nil, err
	}
	return reading.Spent(), nil
}

// LastAccountAlias is the account the most recently started run recorded, which
// is where the pool's rotation had got to. A product with no run that named one
// answers with nothing, and the rotation starts from the top — which is what a
// first run under a new pool should do. It is read from the run index alone.
func (s *Store) LastAccountAlias() (string, error) {
	index, err := s.runIndex()
	if err != nil {
		return "", err
	}
	return lastServedOf(index), nil
}

// lastServedOf is the account of the most recently started run the index names,
// a record that will not read included where its account and start could be
// made out. Ties are broken on the run id so two runs started in the same
// instant leave the rotation somewhere rather than somewhere different on each
// reading.
func lastServedOf(index runIndex) string {
	var latestID, latestAlias string
	var latestAt time.Time
	consider := func(runID, alias string, started time.Time) {
		if alias == "" {
			return
		}
		newer := started.After(latestAt) || (started.Equal(latestAt) && runID > latestID)
		if latestID == "" || newer {
			latestID, latestAlias, latestAt = runID, alias, started
		}
	}
	for runID, entry := range index.Runs {
		consider(runID, entry.AccountAlias, entry.StartedAt)
	}
	for runID, left := range index.Unreadable {
		if !left.StartedAt.IsZero() {
			consider(runID, left.AccountAlias, left.StartedAt)
		}
	}
	return latestAlias
}

// accountSplit is one run's price and what each account was charged for it, by
// the account each invocation's terminal in the run's event log names. A
// terminal written before terminals named their account is put against the
// account the run recorded, which is the only account such a run could have
// been charged to. The split is empty for a run that could not be priced.
func (s *Store) accountSplit(state State) (RunPrice, map[string]float64) {
	price := s.priceRun(state)
	if !price.Known() {
		return price, nil
	}
	path, err := s.eventPath(state.RunID)
	if err != nil {
		return price, nil
	}
	scanned, err := s.memo.eventSpend(path)
	if err != nil {
		return price, nil
	}
	split := make(map[string]float64, len(scanned.byAccount))
	for alias, cost := range scanned.byAccount {
		if alias == "" {
			alias = state.AccountAlias
		}
		split[alias] += cost
	}
	return price, split
}
