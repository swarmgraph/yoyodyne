package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// The two disk levels read as 40 and 20 GiB when left out, are left out of the
// digested form so a project that says nothing keeps its revision, are values
// a role may apply, and take what a project sets inside their bounds.
func TestDiskLevelsDefaultAndAreSet(t *testing.T) {
	t.Parallel()

	inherited := loadProject(t, minimalProjectConfig, nil)
	if low, hold := inherited.Config.Execution.DiskLowFreeGiBInForce(), inherited.Config.Execution.DiskHoldFreeGiBInForce(); low != 40 || hold != 20 {
		t.Fatalf("inherited levels = %d and %d GiB, want 40 and 20", low, hold)
	}
	if got := (Execution{}).DiskLowFreeBytes(); got != 40<<30 {
		t.Fatalf("a configuration built in code reads the warning level as %d bytes, want 40 GiB", got)
	}
	encoded, err := json.Marshal(inherited.Config)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "disk_") {
		t.Fatalf("a project that sets no disk level carries one in its digested form: %s", encoded)
	}
	set := loadProject(t, minimalProjectConfig+"execution:\n  disk_low_free_gib: 2000\n  disk_hold_free_gib: 500\n", nil)
	if low, hold := set.Config.Execution.DiskLowFreeGiBInForce(), set.Config.Execution.DiskHoldFreeGiBInForce(); low != 2000 || hold != 500 {
		t.Fatalf("set levels = %d and %d GiB, want 2000 and 500", low, hold)
	}
	set = loadProject(t, minimalProjectConfig+"execution:\n  disk_low_free_gib: 7\n  disk_hold_free_gib: 2\n", nil)
	if low, hold := set.Config.Execution.DiskLowFreeGiBInForce(), set.Config.Execution.DiskHoldFreeGiBInForce(); low != 7 || hold != 2 {
		t.Fatalf("set levels = %d and %d GiB, want 7 and 2", low, hold)
	}
	for _, key := range []string{"execution.disk_low_free_gib", "execution.disk_hold_free_gib"} {
		if err := RoleMayApply(key); err != nil {
			t.Fatalf("RoleMayApply(%s) = %v, want it applicable", key, err)
		}
	}
}

// Loading refuses a hold level under 2 or over 500 GiB, and a warning level
// over 2000 GiB or less than 5 GiB above the hold level in force.
func TestDiskLevelsOutsideTheirBoundsAreRefused(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		execution string
		want      string
	}{
		{"  disk_hold_free_gib: 1\n", "execution.disk_hold_free_gib is 1, and the free space below which new work is held must be at least 2 and at most 500 GiB"},
		{"  disk_hold_free_gib: -3\n", "execution.disk_hold_free_gib is -3"},
		{"  disk_hold_free_gib: 501\n  disk_low_free_gib: 600\n", "execution.disk_hold_free_gib is 501"},
		{"  disk_low_free_gib: 2001\n", "execution.disk_low_free_gib is 2001, and the free space below which low disk space is warned of must be at most 2000 GiB"},
		{"  disk_low_free_gib: 24\n", "execution.disk_low_free_gib is 24, and the free space below which low disk space is warned of must be at least 5 GiB more than execution.disk_hold_free_gib, which is 20"},
		{"  disk_hold_free_gib: 36\n", "execution.disk_low_free_gib is 40, and the free space below which low disk space is warned of must be at least 5 GiB more than execution.disk_hold_free_gib, which is 36"},
		{"  disk_low_free_gib: 14\n  disk_hold_free_gib: 10\n", "must be at least 5 GiB more than execution.disk_hold_free_gib, which is 10"},
	} {
		_, err := loadProjectError(t, minimalProjectConfig+"execution:\n"+test.execution, nil)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("%q: error = %v, want it refused saying %q", test.execution, err, test.want)
		}
	}
}
