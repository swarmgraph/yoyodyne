package machinedash

// A person's own token for the one dashboard (docs/designs/one-dashboard.md,
// section 3). It is bound by name in the director's configuration, under
// dashboard.people, whose entry names the store that holds it and never the
// token: `keychain`, the file yoyo-director-dashboard.<name> in the machine
// home's services folder under the name the keychain entry had in earlier
// builds (runstate.HarnessSecrets), or `file`, the file person.<name>.token in the one dashboard's folder
// under the machine's services folder, held to the same file rules as the
// shared token's (token.go). For now only the operator may be bound, as in
// each factory, so at most one person is.
//
// A request with a person's own token reads what the shared token reads, and
// what it forwards to a factory names that person, so the factory can check
// them against its own operators settings and grants before any act. The one
// dashboard decides nothing about the person beyond whose token it is.
//
// Who is bound is read as the dashboard starts and again every PeopleInterval
// while it serves (FollowPeople), so a person added to dashboard.people, or a
// token stored after the entry was written, is accepted without anybody having
// to restart the dashboard.

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The stores a person's own token may be kept in.
const (
	StoreKeychain = "keychain"
	StoreFile     = "file"
)

// KeychainAccount is the keychain account earlier builds stored a person's
// token under, the one every yoyo secret used.
const KeychainAccount = "yoyo"

// minPersonToken is the shortest token a person may be bound to, as in each
// factory's dashboard.
const minPersonToken = 64

// SecretReader produces one stored secret by name. runstate.SecretFiles under
// the machine home is the one the command passes; a test supplies its own.
type SecretReader interface {
	Secret(ctx context.Context, name string) (string, error)
}

// Person is one person bound to a token of their own.
type Person struct {
	Name  string
	token string
}

// PersonSecret names a person's token for the `keychain` store.
func PersonSecret(name string) string { return "yoyo-director-dashboard." + name }

// PersonFileName is a person's token file, in the one dashboard's folder.
func PersonFileName(name string) string { return "person." + name + ".token" }

// PersonFile is the path of a person's token file under the machine home.
func PersonFile(home, name string) string {
	return filepath.Join(home, execution.ServicesDirectoryName, TokenFolder, PersonFileName(name))
}

// ReadPeople reads every person the configuration binds from the store their
// entry names. Each one that cannot be bound is left out, with the reason and
// the command that stores the token among the problems; the shared token and
// every other person still work.
func ReadPeople(ctx context.Context, home string, config director.DashboardConfig, keychain SecretReader, shared string) ([]Person, []string) {
	names := make([]string, 0, len(config.People))
	for name := range config.People {
		names = append(names, name)
	}
	slices.Sort(names)
	if len(names) > 1 {
		return nil, []string{fmt.Sprintf("dashboard.people in the director's configuration binds %d people (%s); for now only the operator may be bound, so nobody is, and the one dashboard reads only until one entry is left",
			len(names), strings.Join(names, ", "))}
	}
	var people []Person
	var problems []string
	for _, name := range names {
		token, err := readPerson(ctx, home, name, config.People[name].Token, keychain)
		if err == nil && len(token) < minPersonToken {
			err = fmt.Errorf("the token is %d characters, and a person's own token is at least %d", len(token), minPersonToken)
		}
		if err == nil && subtle.ConstantTimeCompare([]byte(token), []byte(shared)) == 1 {
			err = errors.New("the token is the one dashboard's shared token, which acts for nobody")
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s is not bound to a token of their own, so the one dashboard names nobody for them: %v", name, err))
			continue
		}
		people = append(people, Person{Name: name, token: token})
	}
	return people, problems
}

func readPerson(ctx context.Context, home, name, store string, keychain SecretReader) (string, error) {
	if err := domain.ValidateIdentifier("person", name); err != nil {
		return "", err
	}
	switch store {
	case StoreKeychain:
		if keychain == nil {
			return "", fmt.Errorf("its entry names %q and nothing here reads that store; name %q and store the token in %s", StoreKeychain, StoreFile, PersonFile(home, name))
		}
		value, err := keychain.Secret(ctx, PersonSecret(name))
		if err != nil {
			return "", fmt.Errorf("its entry names %q, kept as the file %s in the services folder, which could not be read (%v)",
				StoreKeychain, runstate.HarnessSecretFile(home, PersonSecret(name)), err)
		}
		return oneLine(value)
	case StoreFile:
		return readPersonFile(home, name)
	}
	return "", fmt.Errorf("its entry names the store %q; the stores are %q and %q", store, StoreKeychain, StoreFile)
}

// readPersonFile reads a person's token file under the checks the shared
// token's file is held to.
func readPersonFile(home, name string) (string, error) {
	path := PersonFile(home, name)
	remedy := fmt.Sprintf("store it with: (umask 077 && mkdir -p %s && openssl rand -hex 32 > %s)", filepath.Dir(path), path)
	directory, err := folder(home, false)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("the file %s is not there; %s", path, remedy)
	}
	if err != nil {
		return "", err
	}
	defer directory.Close()
	info, err := directory.Lstat(PersonFileName(name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("the file %s is not there; %s", path, remedy)
	}
	if err == nil {
		err = safe(info, false)
	}
	if err != nil {
		return "", fmt.Errorf("the file %s %w", path, err)
	}
	content, err := directory.ReadFile(PersonFileName(name))
	if err != nil {
		return "", fmt.Errorf("the file %s could not be read: %w", path, err)
	}
	return oneLine(string(content))
}

// oneLine is a stored value as a token, refused where it is empty or could not
// be sent as a header.
func oneLine(value string) (string, error) {
	token := strings.TrimSpace(value)
	if token == "" {
		return "", errors.New("the store holds no value")
	}
	for _, r := range token {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("the store holds more than one line, and a token is one line sent as a header")
		}
	}
	return token, nil
}

// PeopleInterval is how often a serving one dashboard reads dashboard.people
// again, as each factory's dashboard reads who it accepts.
const PeopleInterval = 10 * time.Second

// ReadBound loads the director's configuration in home and reads every person
// it binds, as ReadPeople does. An error is a configuration that could not be
// loaded, on which the people already bound are kept.
func ReadBound(ctx context.Context, home string, keychain SecretReader, shared string) ([]Person, []string, error) {
	config, err := director.LoadConfig(home)
	if err != nil {
		return nil, nil, err
	}
	people, problems := ReadPeople(ctx, home, config.Dashboard, keychain, shared)
	return people, problems, nil
}

// FollowPeople reads who is bound with read every interval until ctx ends, and
// binds each set whole, so a request after a reading is checked against it.
// A reading whose configuration could not be loaded keeps the people already
// bound. told is given one line for each change: a person now accepted or no
// longer accepted, a person's token replaced, and each problem or load error
// that was not there on the reading before, with problem true for those; known
// is the problems already said as the dashboard started.
func (s *Server) FollowPeople(ctx context.Context, interval time.Duration, read func(context.Context) ([]Person, []string, error), known []string, told func(line string, problem bool)) {
	said := map[string]bool{}
	for _, problem := range known {
		said[problem] = true
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		said = s.readPeopleOnce(ctx, read, said, told)
	}
}

// readPeopleOnce is one reading of FollowPeople: it binds what read returns,
// tells each change, and returns the problems this reading found.
func (s *Server) readPeopleOnce(ctx context.Context, read func(context.Context) ([]Person, []string, error), said map[string]bool, told func(string, bool)) map[string]bool {
	people, problems, err := read(ctx)
	if err != nil {
		problem := fmt.Sprintf("dashboard.people could not be read again, so the one dashboard keeps accepting whom it accepted: %v", err)
		if !said[problem] {
			told(problem, true)
		}
		return map[string]bool{problem: true}
	}
	before := map[string]string{}
	for _, person := range s.boundPeople() {
		before[person.Name] = person.token
	}
	s.BindPeople(people)
	after := map[string]bool{}
	for _, person := range people {
		after[person.Name] = true
		earlier, found := before[person.Name]
		switch {
		case !found:
			told(fmt.Sprintf("%s's own token is now bound, and what they ask of a factory carries their name there", person.Name), false)
		case subtle.ConstantTimeCompare([]byte(earlier), []byte(person.token)) != 1:
			told(fmt.Sprintf("%s's own token was replaced in its store; the new one is accepted and the earlier one no longer is", person.Name), false)
		}
	}
	names := make([]string, 0, len(before))
	for name := range before {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !after[name] {
			told(fmt.Sprintf("%s's own token is no longer accepted: dashboard.people no longer binds them, or their token could not be read, which is said here when it is first found", name), false)
		}
	}
	now := map[string]bool{}
	for _, problem := range problems {
		now[problem] = true
		if !said[problem] {
			told(problem, true)
		}
	}
	return now
}
