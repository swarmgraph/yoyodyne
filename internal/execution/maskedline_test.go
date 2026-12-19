package execution

import (
	"strings"
	"sync"
	"testing"
)

// A line the runner's masking changed is marked as changed, so a reader that
// cannot decode it knows the harness may have broken it; a line the masking
// left alone is not.
func TestALineTheMaskingChangedIsMarked(t *testing.T) {
	t.Parallel()

	secret := "secret-value-0123456789"
	outputs := make(chan Output, 4)
	scanErrors := make(chan error, 4)
	var group sync.WaitGroup
	group.Add(1)
	scanOutput(strings.NewReader(`{"text":"`+secret+`"}`+"\n"+`{"text":"plain"}`+"\n"), StreamStdout, RealClock{}, NewRedactor(secret), outputs, scanErrors, func() {}, &group)
	group.Wait()
	masked, plain := <-outputs, <-outputs
	if !masked.Masked || strings.Contains(masked.Text, secret) {
		t.Fatalf("masked line = %+v, want it masked and marked", masked)
	}
	if plain.Masked {
		t.Fatalf("plain line = %+v, want it unmarked", plain)
	}
}
