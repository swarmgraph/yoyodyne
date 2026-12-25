package runstate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
)

// RunIDsBeginning lists the runs of this product whose identifier begins with
// prefix, by the records kept for them. It is for the maintenance step that
// clears the temporary folders checks leave (internal/maintain, checktemp.go),
// which names each folder by only the first characters of its run's
// identifier and so has to find the run, or runs, those characters can belong
// to. A store with no records yet lists none.
func (s *Store) RunIDsBeginning(prefix string) ([]string, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return nil, errors.New("a run identifier's beginning is needed to find its runs")
	}
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the run records: %w", err)
	}
	var ids []string
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !strings.HasPrefix(id, prefix) || !runIDPattern.MatchString(id) || !entry.Type().IsRegular() {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, nil
}
