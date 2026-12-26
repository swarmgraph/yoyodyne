package ownership

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Checking the step a request to the operator asks him to take.
//
// A reason from the closed list says why only he can act; it does not say the
// step can be taken. A request naming him for "protected-file" can name a
// folder the repository does not have, or a file a developer run may change,
// and either way he is asked for something he cannot do or need not do. A
// request naming a hold he placed himself can outlive the hold. So the step is
// checked against the world when the request is recorded, and again while it
// waits: the paths a "protected-file" step names must exist and be beyond every
// grant, a "repository-setting" step must ask for a change rather than for a
// setting the harness can read (repositorysetting.go), and an "own-hold"
// request must name a hold that still stands. Under
// every reason, a step asking him to restart part of the product is refused:
// Slack, the dashboard, the scheduler and maintenance are started, stopped,
// restarted and moved onto a new build by the product itself (operating rule
// 6de828a8), so a restart is never a step only a person can take.

// OperatorStepRecheckAfter is how long a request naming the operator waits on
// his list before the paths its step names are checked again. A hold is checked
// on every reading, because the moment it is lifted nothing waits on him.
const OperatorStepRecheckAfter = 72 * time.Hour

// StepWorld is what a step is checked against. Each part is optional, and a
// part left out is not checked rather than read as failing: a check that cannot
// look refuses nothing.
type StepWorld struct {
	// Repository is the checkout a relative path in the step is read in.
	Repository string
	// Home is the person's home directory, for a path written from "~/".
	Home string
	// OwnHold says whether a hold or pause the operator placed himself stands
	// now, his epic mode among them. An error is read as standing, because a hold
	// nobody can read must never be treated as lifted, and OwnHoldUnread says it.
	OwnHold func() (bool, error)
	// RepositorySettings reads the repository's settings on the forge — the
	// target branch's protection, the rulesets that apply to it, and its merge
	// settings — as words for a person, for a "repository-setting" step. A
	// caller that checks a step and then records it hands both the same world,
	// and reads the forge once (checkRepositorySettingStep,
	// WithRepositoryReading).
	RepositorySettings func() (string, error)
}

// CheckOperatorStep refuses a request naming the operator for a reason whose
// step cannot be carried out, or is not his: a "protected-file" step naming no
// file, a file that does not exist, or a file a developer run may change, a
// "repository-setting" request that only asks him to confirm a setting the
// harness read, and an "own-hold" request when no hold he placed stands. The step is the request's
// words, and remedy is the person-only remedy it carries, where it carries one.
func CheckOperatorStep(reason OperatorReason, step string, remedy *PersonOnlyRemedy, world StepWorld) error {
	if err := checkNoProductRestart(step, remedy); err != nil {
		return err
	}
	switch reason {
	case OperatorProtectedFile:
		return checkProtectedFileStep(step, remedy, world)
	case OperatorRepositorySetting:
		return checkRepositorySettingStep(step, remedy, world)
	case OperatorOwnHold:
		if world.OwnHold == nil {
			return nil
		}
		if stands, err := world.OwnHold(); err == nil && !stands {
			return errors.New(`it names a hold or pause the operator placed himself, and none stands now, his epic mode included, so nothing waits on him; a request for a hold that is gone is recorded as done rather than put to him`)
		}
	}
	return nil
}

// OwnHoldUnread is why a request naming a hold of the operator's could not be
// checked, as the clause a line about it ends on; empty where it could be, and
// on a request under any other reason. Such a request is let stand, so whoever
// lets it stand says this.
func OwnHoldUnread(reason OperatorReason, world StepWorld) string {
	if reason != OperatorOwnHold || world.OwnHold == nil {
		return ""
	}
	stands, err := world.OwnHold()
	if err == nil || stands {
		return ""
	}
	return fmt.Sprintf("whether a hold of the operator's stands could not be read, so it is taken as standing: %s",
		strings.Join(strings.Fields(err.Error()), " "))
}

// RecheckOperatorStep is CheckOperatorStep for a request already waiting on
// the operator's list since recordedAt: a restart and a hold are checked on
// every reading, and the paths a step names once the request has waited
// OperatorStepRecheckAfter.
func RecheckOperatorStep(reason OperatorReason, step string, remedy *PersonOnlyRemedy, recordedAt, now time.Time, world StepWorld) error {
	if err := checkNoProductRestart(step, remedy); err != nil {
		return err
	}
	if reason != OperatorOwnHold && (now.IsZero() || recordedAt.IsZero() || now.Sub(recordedAt) < OperatorStepRecheckAfter) {
		return nil
	}
	return CheckOperatorStep(reason, step, remedy, world)
}

// ProductRestartIsTheProducts is what a request asking the operator to restart
// part of the product is told, and what is recorded as why it left his list.
const ProductRestartIsTheProducts = `it asks the operator to restart part of the product, which the product does itself under operating rule 6de828a8, so it is never a step only he can take; leave the restart out, and where the product did not restart itself, that is the development manager's to look into`

// restartWords are the words a step asks for a restart in, and productParts
// the words it names a part of the product in. A step asking for one of the
// first about one of the second is asking the operator for what the product
// does itself.
var (
	restartWords = regexp.MustCompile(`(?i)\b(restart|restarts|restarted|restarting|relaunch|relaunches|relaunched|reboot|rebooted|reload|reloaded|start (it|them|.{0,40}) again|move (it|them|.{0,40}) onto (a|the) new build|onto (a|the) new build)\b`)
	productParts = regexp.MustCompile(`(?i)\b(slack|dashboard|scheduler|maintenance|supervisor|yoyo|harness|factory|the product|its services|the services)\b`)
)

// checkNoProductRestart refuses a step asking for a restart of the product.
func checkNoProductRestart(step string, remedy *PersonOnlyRemedy) error {
	texts := []string{step}
	if remedy != nil {
		texts = append(texts, remedy.Target, remedy.Step)
	}
	for _, text := range texts {
		if restartWords.MatchString(text) && productParts.MatchString(text) {
			return errors.New(ProductRestartIsTheProducts)
		}
	}
	return nil
}

func checkProtectedFileStep(step string, remedy *PersonOnlyRemedy, world StepWorld) error {
	named := NamedPaths(step)
	sections := NamedSections(step)
	if remedy != nil {
		named = appendNew(named, NamedPaths(remedy.Target)...)
		if target := strings.TrimSpace(remedy.Target); target != "" && len(NamedSections(target)) == 0 {
			named = appendNew(named, target)
		}
		named = appendNew(named, NamedPaths(remedy.Step)...)
		for _, more := range append(NamedSections(remedy.Target), NamedSections(remedy.Step)...) {
			if !containsString(sections, more) {
				sections = append(sections, more)
			}
		}
	}
	namesConfiguration := len(named) == 0 && len(sections) > 0
	for _, candidate := range named {
		namesConfiguration = namesConfiguration || isConfigurationFile(candidate)
	}
	if len(named) == 0 && len(sections) == 0 {
		return errors.New(`it is given as "protected-file" and names no file, so nobody can tell which file only a person may change; name the file, such as .claude/settings.json, or the configuration section, such as the intake section of .yoyodyne/config.yaml`)
	}
	var problems []error
	sectionsPersonOnly := false
	if namesConfiguration {
		err := checkConfigurationSections(sections)
		if err != nil {
			problems = append(problems, err)
		}
		sectionsPersonOnly = err == nil
	}
	for _, named := range named {
		if err := checkProtectedPath(named, sectionsPersonOnly, world); err != nil {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

// checkConfigurationSections is a step naming the project's configuration: it
// is a step only a person can take where it names at least one section and
// every section it names is one every role's write refuses. The rest of the
// file a grant reaches.
func checkConfigurationSections(sections []string) error {
	if len(sections) == 0 {
		return fmt.Errorf(`it names the project's configuration and no section of it, and a work item may grant a developer run the configuration file; name the section only a person may change, which is %s`, strings.Join(PersonOnlyConfigurationSections, ", "))
	}
	var writable []string
	for _, section := range sections {
		if !personOnlySection(section) {
			writable = append(writable, section)
		}
	}
	if len(writable) == 0 {
		return nil
	}
	return fmt.Errorf(`it names the configuration section %s, which a developer run may change under a grant of the configuration file, so changing it is work to admit rather than a step only a person can take; only the %s section is beyond every grant`,
		strings.Join(writable, ", "), strings.Join(PersonOnlyConfigurationSections, ", "))
}

// checkProtectedPath is one named path: it has to exist, where the check can
// look, and only a person may change it. A path outside the repository is out
// of every developer run's reach, so only its existence is asked. The
// configuration file counts as only a person's where the step names only
// sections of it that every role's write refuses (checkConfigurationSections),
// which sectionsPersonOnly says.
func checkProtectedPath(named string, sectionsPersonOnly bool, world StepWorld) error {
	var onDisk string
	inRepository := true
	switch {
	case strings.HasPrefix(named, "~/"):
		inRepository = false
		if world.Home != "" {
			onDisk = filepath.Join(world.Home, filepath.FromSlash(strings.TrimPrefix(named, "~/")))
		}
	case filepath.IsAbs(named):
		onDisk = filepath.Clean(named)
		inRepository = false
		if world.Repository != "" {
			if relative, err := filepath.Rel(world.Repository, onDisk); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				inRepository, named = true, filepath.ToSlash(relative)
			}
		}
	default:
		if world.Repository != "" {
			onDisk = filepath.Join(world.Repository, filepath.FromSlash(path.Clean(named)))
		}
	}
	if onDisk != "" {
		if _, err := os.Lstat(onDisk); errors.Is(err, os.ErrNotExist) {
			where := "the repository"
			if !inRepository {
				where = "this machine"
			}
			return fmt.Errorf("%s does not exist in %s, so the step naming it cannot be carried out; name the file that is there, or say what has to be created and why only a person may create it", named, where)
		}
	}
	// The folder the role definitions are kept in is as far beyond a grant as
	// the definitions in it.
	if inRepository && isConfigurationFile(named) {
		// What the step asks of the file is judged by the sections it names,
		// and checkConfigurationSections has said why where it fails.
		return nil
	}
	if inRepository && !personOnlyFile(named) && !strings.EqualFold(path.Clean(named), ".yoyodyne/roles") {
		return fmt.Errorf("%s is a file a developer run may change, so changing it is work to admit rather than a step only a person can take; only Claude Code's settings files, the role definitions under .yoyodyne/roles, and the %s section of the project's configuration are beyond every grant", named, strings.Join(PersonOnlyConfigurationSections, ", "))
	}
	return nil
}

// pathPattern is the characters a path in a step is written in.
var pathPattern = regexp.MustCompile(`^[A-Za-z0-9._~/-]+$`)

// NamedPaths is every file or folder path written in a step, in the order
// written. A word counts as a path when it holds a slash and reads as one: it
// starts with ".", "~/" or "/", its last part has an extension, or it ends in a
// slash. That leaves out "and/or", a date, and a link, which hold a slash and
// name no file. The project's configuration file counts however it is written,
// because the name it had before its folder existed holds no slash.
func NamedPaths(step string) []string {
	var paths []string
	for _, word := range strings.Fields(step) {
		word = strings.TrimLeft(word, "\"'`([{<")
		word = strings.TrimRight(word, "\"'`)]}>,;:.!?")
		if isConfigurationFile(word) {
			paths = appendNew(paths, word)
			continue
		}
		if !strings.Contains(word, "/") || strings.Contains(word, "://") || !pathPattern.MatchString(word) {
			continue
		}
		if strings.Trim(word, "/.~") == "" {
			continue
		}
		last := path.Base(word)
		if strings.HasPrefix(word, ".") || strings.HasPrefix(word, "~/") || strings.HasPrefix(word, "/") ||
			strings.HasSuffix(word, "/") || strings.Contains(strings.TrimPrefix(last, "."), ".") {
			paths = appendNew(paths, word)
		}
	}
	return paths
}

func appendNew(paths []string, more ...string) []string {
	for _, candidate := range more {
		seen := false
		for _, existing := range paths {
			if path.Clean(existing) == path.Clean(candidate) {
				seen = true
				break
			}
		}
		if !seen {
			paths = append(paths, candidate)
		}
	}
	return paths
}
