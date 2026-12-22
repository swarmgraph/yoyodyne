package config

import (
	"fmt"
	"strings"
)

// The ways a factory says how to tell that a change landed on its target
// branch is live (docs/designs/director.md, section 8).
const (
	// ReleaseLiveCheck is a command the harness runs to ask whether the
	// landed commit is live.
	ReleaseLiveCheck = "live_check"
	// ReleasePerson is a person recording that the change is live, with
	// `yoyo gate record`, naming the item.
	ReleasePerson = "person"
	// ReleaseMerged is landing on the target branch being enough.
	ReleaseMerged = "merged"
)

// Release is how this factory tells that a landed change is live, which is
// what `yoyo item live` answers.
type Release struct {
	// By is one of ReleaseLiveCheck, ReleasePerson or ReleaseMerged. Empty is
	// a project that says nothing, which counts as ReleasePerson: the operator
	// decided that merged is enough only for a factory marked that way.
	By string `yaml:"by,omitempty" json:"by,omitempty"`
	// LiveCheck is the command for ReleaseLiveCheck, as a program and its
	// arguments, run without a shell. It is refused with any other By.
	LiveCheck []string `yaml:"live_check,omitempty" json:"live_check,omitempty"`
}

// releaseDocument is the release section as a layer writes it. A layer that
// names it replaces an inherited one whole, because a command assembled from
// two layers is one nobody declared.
type releaseDocument struct {
	By        string   `yaml:"by"`
	LiveCheck []string `yaml:"live_check"`
}

// InForce is the way this factory tells a change is live: By, or
// ReleasePerson where the project says nothing.
func (r Release) InForce() string {
	if strings.TrimSpace(r.By) == "" {
		return ReleasePerson
	}
	return r.By
}

func releaseProblems(release Release) []string {
	var problems []string
	switch release.By {
	case "", ReleasePerson, ReleaseMerged:
		if len(release.LiveCheck) != 0 {
			problems = append(problems, fmt.Sprintf("release.live_check is set, but release.by is %q; a live check is run only with release.by: %s", release.InForce(), ReleaseLiveCheck))
		}
	case ReleaseLiveCheck:
		if len(release.LiveCheck) == 0 || strings.TrimSpace(release.LiveCheck[0]) == "" {
			problems = append(problems, "release.by is live_check, but release.live_check names no command; give the program and its arguments as a list")
		}
	default:
		problems = append(problems, fmt.Sprintf("release.by %q is not one of %s, %s or %s", release.By, ReleaseLiveCheck, ReleasePerson, ReleaseMerged))
	}
	return problems
}
