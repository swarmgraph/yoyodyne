package config

import (
	"fmt"
	"strings"
	"testing"
)

func TestTheMergeQueueCodeBatchDefaultsToFourAndIsHeldFromOneToEight(t *testing.T) {
	t.Parallel()

	inherited := loadProject(t, minimalProjectConfig, nil)
	if got := inherited.Config.Execution.MergeQueueCodeBatch; got != 4 {
		t.Fatalf("merge_queue_code_batch = %d, want the default of 4", got)
	}
	for _, value := range []int{MinMergeQueueCodeBatch, 3, MaxMergeQueueCodeBatch} {
		set := loadProject(t, minimalProjectConfig+fmt.Sprintf("execution:\n  merge_queue_code_batch: %d\n", value), nil)
		if got := set.Config.Execution.MergeQueueCodeBatch; got != value {
			t.Fatalf("merge_queue_code_batch set to %d reads %d", value, got)
		}
		if origin := set.Origins["execution.merge_queue_code_batch"]; origin == "" || origin == OriginDefault {
			t.Fatalf("merge_queue_code_batch origin = %q, want the project file", origin)
		}
	}
	for _, value := range []int{0, -1, 9, 40} {
		_, err := loadProjectError(t, minimalProjectConfig+fmt.Sprintf("execution:\n  merge_queue_code_batch: %d\n", value), nil)
		want := fmt.Sprintf("execution.merge_queue_code_batch is %d, and the most code entries one merge queue candidate carries must be a whole number from 1 to 8", value)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("merge_queue_code_batch %d error = %v, want one saying %q", value, err, want)
		}
	}
}
