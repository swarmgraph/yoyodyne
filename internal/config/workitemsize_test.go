package config

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// A project that writes nothing plans to 150, 300, 600 and 1200 changed lines,
// and keeps the revision it had before the key existed.
func TestAProjectThatSetsNoWorkItemSizeKeepsTheDefaults(t *testing.T) {
	t.Parallel()

	resolved := loadProject(t, minimalProjectConfig, nil)
	want := WorkItemSize{CombineBelow: 150, TargetLow: 300, TargetHigh: 600, SplitAbove: 1200}
	if got := resolved.Config.WorkItems.Size.InForce(); got != want {
		t.Fatalf("InForce() = %+v, want %+v", got, want)
	}
	if resolved.Config.WorkItems.Size != (WorkItemSize{}) {
		t.Fatalf("WorkItems.Size = %+v, want every point left unset", resolved.Config.WorkItems.Size)
	}
	encoded, err := json.Marshal(resolved.Config)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"work_items":{`) {
		t.Fatalf("the digested form carries work_items while nothing is set: %s", encoded)
	}
}

func TestTheProjectsWorkItemSizeIsReadFromItsFile(t *testing.T) {
	t.Parallel()

	plain := loadProject(t, minimalProjectConfig, nil)
	resolved := loadProject(t, minimalProjectConfig+"work_items:\n  size:\n    combine_below: 100\n    target_low: 200\n    target_high: 500\n    split_above: 900\n", nil)
	want := WorkItemSize{CombineBelow: 100, TargetLow: 200, TargetHigh: 500, SplitAbove: 900}
	if got := resolved.Config.WorkItems.Size.InForce(); got != want {
		t.Fatalf("InForce() = %+v, want %+v", got, want)
	}
	if resolved.Config.Revision() == plain.Config.Revision() {
		t.Error("setting the work item size did not change the configuration revision")
	}
	for _, key := range []string{"work_items.size.combine_below", "work_items.size.target_low", "work_items.size.target_high", "work_items.size.split_above"} {
		if origin := resolved.Origins[key]; origin == "" || origin == OriginDefault {
			t.Errorf("origin of %s = %q, want the project's file", key, origin)
		}
	}
	// One point set leaves the others at their defaults.
	one := loadProject(t, minimalProjectConfig+"work_items:\n  size:\n    split_above: 2000\n", nil)
	if got := one.Config.WorkItems.Size.InForce(); got != (WorkItemSize{CombineBelow: 150, TargetLow: 300, TargetHigh: 600, SplitAbove: 2000}) {
		t.Fatalf("InForce() = %+v, want only split_above moved", got)
	}
}

// A point outside its bounds is refused as the configuration loads, naming the
// setting, the value and the bound, and so is a point written as zero; each
// point at its bound loads.
func TestAWorkItemSizeOutsideItsBoundsIsRefused(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ body, want string }{
		{"combine_below: 49", "work_items.size.combine_below is 49, and it must be between 50 and 300 changed lines"},
		{"combine_below: 301", "work_items.size.combine_below is 301, and it must be between 50 and 300 changed lines"},
		{"combine_below: 0", "work_items.size.combine_below is 0, and it must be between 50 and 300 changed lines"},
		{"target_low: 99", "work_items.size.target_low is 99, and it must be between 100 and 1000 changed lines"},
		{"target_low: 1001", "work_items.size.target_low is 1001, and it must be between 100 and 1000 changed lines"},
		{"target_high: 199", "work_items.size.target_high is 199, and it must be between 200 and 2000 changed lines"},
		{"target_high: 2001", "work_items.size.target_high is 2001, and it must be between 200 and 2000 changed lines"},
		{"split_above: 399", "work_items.size.split_above is 399, and it must be between 400 and 4000 changed lines"},
		{"split_above: 4001", "work_items.size.split_above is 4001, and it must be between 400 and 4000 changed lines"},
		{"split_above: -1", "work_items.size.split_above is -1, and it must be between 400 and 4000 changed lines"},
	} {
		_, err := loadProjectError(t, minimalProjectConfig+"work_items:\n  size:\n    "+test.body+"\n", nil)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("work_items.size %s: error = %v, want one saying %q", test.body, err, test.want)
		}
	}
	// Each bound, with its neighbours set so the four still stand in order.
	for _, body := range []string{
		"combine_below: 50",
		"combine_below: 300\n    target_low: 301",
		"target_low: 100\n    combine_below: 50",
		"target_low: 1000\n    target_high: 1001\n    split_above: 1002",
		"target_high: 200\n    target_low: 100\n    combine_below: 50",
		"target_high: 2000\n    split_above: 2001",
		"split_above: 601",
		"split_above: 400\n    target_high: 399\n    target_low: 200",
		"split_above: 4000",
	} {
		if _, err := loadProjectError(t, minimalProjectConfig+"work_items:\n  size:\n    "+body+"\n", nil); err != nil {
			t.Errorf("work_items.size %q at its bound was refused: %v", body, err)
		}
	}
}

// The four must stand each smaller than the next, judged on the range in
// force, so a point set past an unset neighbour's default is refused too.
func TestTheFourWorkItemSizePointsMustStandInOrder(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ body, want string }{
		{"combine_below: 300\n    target_low: 300", "work_items.size.combine_below is 300 and work_items.size.target_low is 300, and combine_below must be smaller than target_low"},
		{"target_low: 700", "work_items.size.target_low is 700 and work_items.size.target_high is 600, and target_low must be smaller than target_high"},
		{"target_high: 1500", "work_items.size.target_high is 1500 and work_items.size.split_above is 1200, and target_high must be smaller than split_above"},
		{"split_above: 500", "work_items.size.target_high is 600 and work_items.size.split_above is 500, and target_high must be smaller than split_above"},
	} {
		_, err := loadProjectError(t, minimalProjectConfig+"work_items:\n  size:\n    "+test.body+"\n", nil)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("work_items.size %q: error = %v, want one saying %q", test.body, err, test.want)
		}
	}
}

// The four points are values the development manager may apply, by the typed
// write, and a write outside a bound or out of order is refused when it is
// written, naming the setting, the value and the bound.
func TestTheWorkItemSizeIsTheDevelopmentManagersToApply(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"work_items.size", "work_items.size.combine_below", "work_items.size.target_low", "work_items.size.target_high", "work_items.size.split_above"} {
		if err := RoleMayApply(key); err != nil {
			t.Errorf("RoleMayApply(%q) = %v, want it applicable", key, err)
		}
		found := false
		for _, known := range SchemaKeys() {
			found = found || known == key
		}
		if !found {
			t.Errorf("SchemaKeys() does not list %s", key)
		}
	}
	if err := RoleOwnsKey(domain.RoleProductManager, "work_items.size.target_low"); err == nil {
		t.Error("RoleOwnsKey(product manager) = nil, want the development manager alone to apply it")
	}

	path := roleWriteFixture(t, roleWriteProject)
	write := func(key string, value int) ([]byte, error) {
		return WriteRoleKey(path, []byte(roleWriteProject), RoleWrite{
			Role:  domain.RoleDevelopmentManager,
			Key:   key,
			Value: value,
			Seen:  roleWriteSeen(t, roleWriteProject, key),
		}, nil)
	}
	written, err := write("work_items.size.split_above", 1600)
	if err != nil {
		t.Fatalf("WriteRoleKey(split_above 1600) error = %v", err)
	}
	loaded, err := loadResolvedSource(path, strings.NewReader(string(written)), nil, loadAgents, nil)
	if err != nil {
		t.Fatalf("written content does not load: %v", err)
	}
	if got := loaded.Config.WorkItems.Size.InForce().SplitAbove; got != 1600 {
		t.Fatalf("split_above = %d, want 1600", got)
	}
	for _, test := range []struct {
		key   string
		value int
		want  string
	}{
		{"work_items.size.split_above", 5000, "work_items.size.split_above is 5000, and it must be between 400 and 4000 changed lines"},
		{"work_items.size.target_low", 800, "work_items.size.target_low is 800 and work_items.size.target_high is 600"},
	} {
		if _, err := write(test.key, test.value); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("WriteRoleKey(%s %d) error = %v, want one saying %q", test.key, test.value, err, test.want)
		}
	}
}
