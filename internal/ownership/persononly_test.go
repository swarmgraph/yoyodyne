package ownership_test

import (
	"slices"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/protectedpath"
)

func TestPersonOnlyFilesAreBeyondAnyProtectedPathGrant(t *testing.T) {
	for _, target := range []string{".claude/settings.json", ".claude/settings.local.json", ".yoyodyne/roles/developer.yaml"} {
		remedy := ownership.PersonOnlyRemedy{Reason: ownership.PersonProtectedFile, Target: target, Step: "change the named file by hand"}
		if err := remedy.Validate(); err != nil {
			t.Fatal(err)
		}
		if len(protectedpath.BeyondGrant([]string{target})) == 0 && len(protectedpath.RoleDefinitionsAmong([]string{target})) == 0 {
			t.Fatalf("%s was named as person-only but the protected-path gate permits a grant", target)
		}
	}
}

func TestPersonOnlyReasonsAndStepsAreClosedAndRequired(t *testing.T) {
	for _, remedy := range []ownership.PersonOnlyRemedy{
		{Target: "maintenance", Step: "repair the harness"},
		{Reason: "repair", Target: "maintenance", Step: "repair the harness"},
		{Reason: ownership.PersonCredential, Step: "log in"},
		{Reason: ownership.PersonCredential, Target: "provider login"},
		{Reason: ownership.PersonProtectedFile, Target: "internal/maintain/maintain.go", Step: "fix the pass"},
		{Reason: ownership.PersonProtectedFile, Target: ".CLAUDE/SETTINGS.json", Step: "fix the pass"},
		{Reason: ownership.PersonProtectedFile, Target: ".yoyodyne/roles/../../internal/maintain.go", Step: "fix the pass"},
	} {
		if err := remedy.Validate(); err == nil {
			t.Fatalf("unpermitted remedy accepted: %+v", remedy)
		}
	}
}

// The configuration sections counted as only a person's are exactly the ones
// the protected-path check refuses whatever a grant says, read from the same
// files.
func TestPersonOnlyConfigurationSectionsAreTheOnesNoGrantReaches(t *testing.T) {
	if got, want := ownership.PersonOnlyConfigurationSections, []string{protectedpath.IntakeSection}; !slices.Equal(got, want) {
		t.Fatalf("PersonOnlyConfigurationSections = %q, want %q, the sections the protected-path check refuses", got, want)
	}
	if got, want := ownership.ConfigurationFiles, protectedpath.IntakeConfigurationFiles; !slices.Equal(got, want) {
		t.Fatalf("ConfigurationFiles = %q, want %q, the files the protected-path check reads the section from", got, want)
	}
	for _, section := range ownership.PersonOnlyConfigurationSections {
		if !slices.Contains(ownership.ConfigurationSections, section) {
			t.Fatalf("%s is counted as only a person's but is not a configuration section", section)
		}
	}
}
