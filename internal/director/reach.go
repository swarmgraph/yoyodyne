package director

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Reached is how one factory's own commands are run: the binary, the
// configuration they are given, and the directory they run from, with where
// the binary was named. It is shown, never kept.
//
// This is the one way the director reaches a factory, and every command it
// runs in a factory goes through Reach and Command: `yoyo director status`,
// `yoyo director documents`, and every later piece that runs a factory's
// command (docs/designs/director.md, sections 2 and 12).
type Reached struct {
	Binary     string
	BinaryFrom string
	Config     string
	Directory  string
	// OnBehalfOf is the words the factory's commands are run with in
	// OnBehalfOfVariable, naming who they are for; empty, it is not set.
	OnBehalfOf string
	// EarlierHome is a project still kept in the earlier home whose
	// repository nothing names, so there is nowhere to run its commands from.
	// It is not a fault in the factory, and each reader shows it as such.
	EarlierHome bool
}

// Reach works out how to run a project's own commands. It answers why not, in
// words that can be shown as they are, where the project cannot be reached;
// Binary and BinaryFrom are still set where a launch agent named a binary
// that is not there, so the reason can be shown beside the path it named.
//
// The binary and configuration come from the factory's launch agent where it
// has one, and are the director's own binary and the configuration the
// project listing names where it has none. A launch agent that names a binary
// no longer there, or no configuration, is the factory saying how it expects
// to be run, so it is never run some other way instead.
func (r Reader) Reach(project Project) (Reached, string) {
	if project.Problem != "" {
		return Reached{}, "its binding to a repository could not be read: " + project.Problem
	}
	reached := Reached{Binary: r.Self, BinaryFrom: FromDirector, Config: project.Configuration, OnBehalfOf: r.OnBehalfOf}
	if r.Locate != nil {
		located, found, err := r.Locate(project.ID)
		if err != nil {
			return Reached{}, "which binary its supervisor runs from could not be read: " + err.Error()
		}
		if found {
			if located.Config == "" {
				return Reached{}, fmt.Sprintf("its launch agent %s names no --config path", located.Agent)
			}
			if _, err := os.Stat(located.Binary); err != nil {
				return Reached{Binary: located.Binary, BinaryFrom: FromLaunchAgent},
					fmt.Sprintf("its launch agent %s names the binary %s, which is not there", located.Agent, located.Binary)
			}
			reached.Binary, reached.Config, reached.BinaryFrom = located.Binary, located.Config, FromLaunchAgent
		}
	}
	reached.Directory = project.Repository()
	if reached.Config == "" && reached.Directory == "" && project.Earlier {
		reached.EarlierHome = true
		return reached, WhyEarlierHome
	}
	if reached.Config == "" && reached.Directory == "" {
		return reached, "it is bound to no repository and keeps no configuration, so there is nothing to run its commands from"
	}
	if reached.Directory == "" {
		reached.Directory = filepath.Dir(reached.Config)
	}
	return reached, ""
}

// Command runs one of the factory's own commands, with the binary and from
// the directory Reach found, given the factory's configuration, under the
// time limit it is given. It answers what the command printed on its standard
// output, and an error that says the command failed, ran out of time, or
// could not be started.
//
// Where Reached names who the command is for, the command is run with
// OnBehalfOfVariable set to those words, so the factory's `yoyo status` names
// its tracker calls for the director rather than for no caller. It is an
// environment variable rather than an option because the factory's binary may
// be older than the director's: an older binary refuses an option it does not
// know, and ignores a variable (docs/designs/director.md, section 2).
func (r Reader) Command(ctx context.Context, reached Reached, limit time.Duration, args ...string) ([]byte, error) {
	full := append([]string(nil), args...)
	if reached.Config != "" {
		full = append(full, "--config", reached.Config)
	}
	if reached.OnBehalfOf != "" {
		ctx = context.WithValue(ctx, onBehalfOfKey{}, reached.OnBehalfOf)
	}
	return r.Run(ctx, reached.Binary, full, reached.Directory, limit)
}

// OnBehalfOfVariable is the environment variable a factory's `yoyo status`
// reads for the words its tracker calls are recorded as being for. The value is
// only words for a record a person reads; nothing decides anything on it.
const OnBehalfOfVariable = "YOYO_ON_BEHALF_OF"

type onBehalfOfKey struct{}

// OnBehalfOfIn is the words Command was given for the command a Run is asked
// to start, which the Run sets as OnBehalfOfVariable; empty where none.
func OnBehalfOfIn(ctx context.Context) string {
	words, _ := ctx.Value(onBehalfOfKey{}).(string)
	return words
}

// each runs read for the factory at every index of ids, at most AtOnce at a
// time, and returns once every one has finished. Where Still is set, it is
// told every StillAfter which factories have been read for at least that long
// and are not finished, so a slow factory is said to be still being read while
// the others are read meanwhile, and is never cut short before its limit.
func (r Reader) each(ids []string, read func(index int)) {
	slots := make(chan struct{}, r.atOnce())
	var wait sync.WaitGroup
	var mu sync.Mutex
	running := map[int]time.Time{}
	finished := make(chan struct{})
	if r.Still != nil {
		ticker := time.NewTicker(r.stillAfter())
		go func() {
			defer ticker.Stop()
			for {
				select {
				case <-finished:
					return
				case <-ticker.C:
				}
				// The machine's clock rather than Now: this measures how long a
				// read has really run, which a test's fixed Now cannot.
				now := time.Now()
				var still []Slow
				mu.Lock()
				for index, since := range running {
					if now.Sub(since) >= r.stillAfter() {
						still = append(still, Slow{ID: ids[index], Since: since})
					}
				}
				mu.Unlock()
				if len(still) > 0 {
					slices.SortFunc(still, func(a, b Slow) int { return strings.Compare(a.ID, b.ID) })
					r.Still(still)
				}
			}
		}()
	}
	for index := range ids {
		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer wait.Done()
			defer func() { <-slots }()
			mu.Lock()
			running[index] = time.Now()
			mu.Unlock()
			read(index)
			mu.Lock()
			delete(running, index)
			mu.Unlock()
		}()
	}
	wait.Wait()
	close(finished)
}
