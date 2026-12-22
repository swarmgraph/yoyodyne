package config

import (
	"strings"
	"testing"
)

// A factory that names no release setting counts as needing a person's record,
// and each of the three ways is read as written.
func TestReleaseSettingIsReadAndAFactoryWithNoneNeedsAPerson(t *testing.T) {
	t.Parallel()

	unset := loadProject(t, minimalProjectConfig, nil).Config.Release
	if unset.By != "" || unset.InForce() != ReleasePerson {
		t.Fatalf("release = %#v, in force %q; want nothing stated and person in force", unset, unset.InForce())
	}
	for _, way := range []string{ReleasePerson, ReleaseMerged} {
		got := loadProject(t, minimalProjectConfig+"release:\n  by: "+way+"\n", nil)
		if got.Config.Release.InForce() != way {
			t.Fatalf("release.by %s read as %q", way, got.Config.Release.InForce())
		}
		if origin := got.Origins["release"]; origin == OriginDefault || origin == "" {
			t.Errorf("release origin = %q, want the project file", origin)
		}
	}
	checked := loadProject(t, minimalProjectConfig+"release:\n  by: live_check\n  live_check: [scripts/is-live, --service, api]\n", nil).Config.Release
	if checked.InForce() != ReleaseLiveCheck || strings.Join(checked.LiveCheck, " ") != "scripts/is-live --service api" {
		t.Fatalf("release = %#v", checked)
	}
}

func TestReleaseSettingRefusesWhatCannotBeJudged(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ section, want string }{
		"unknown way":            {"release:\n  by: deployed\n", "release.by \"deployed\""},
		"live check, no command": {"release:\n  by: live_check\n", "names no command"},
		"command without check":  {"release:\n  by: merged\n  live_check: [scripts/is-live]\n", "release.live_check is set"},
		"command, nothing named": {"release:\n  live_check: [scripts/is-live]\n", "release.live_check is set"},
	} {
		_, err := loadProjectError(t, minimalProjectConfig+test.section, nil)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error = %v, want it to say %q", name, err, test.want)
		}
	}
}
