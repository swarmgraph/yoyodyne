package testharness

import (
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/report"
)

type KeptMergeReports struct {
	Mu   sync.Mutex
	Kept []report.Report
}

func (k *KeptMergeReports) Append(r report.Report) error {
	k.Mu.Lock()
	defer k.Mu.Unlock()
	k.Kept = append(k.Kept, r)
	return nil
}
