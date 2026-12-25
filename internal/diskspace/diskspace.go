// Package diskspace reads how much free space the disks the factory uses have,
// and measures how much of it the factory's own folders hold
// (docs/designs/low-disk-space.md, section 1).
//
// Reading free space is one call per file system that reads no files, so it is
// cheap enough for every health observation. Measuring a folder walks every
// file in it, so only the maintenance pass does that, at most once an hour, and
// stops a walk at its time limit with what it found recorded as a lower bound.
package diskspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Place is one folder the factory uses, named as a person reads it, such as
// "the state directory".
type Place struct {
	Name string
	Path string
	// Key, where set, names the place in one token, such as "state", for a
	// record that cannot carry a path: the hold on new work for low disk space
	// names the folder whose disk is low by it.
	Key string
}

// The keys of the factory's folders whose disks are read for free space, each
// with the name a person reads it by (NameOfKey).
const (
	KeyState      = "state"
	KeyRepository = "repository"
	KeyTemporary  = "temp"
)

// NameOfKey is the folder a key names, in the words a person reads.
func NameOfKey(key string) string {
	switch key {
	case KeyState:
		return "the state directory"
	case KeyRepository:
		return "the repository"
	case KeyTemporary:
		return "the temporary folder"
	}
	return "the folder called " + key
}

// Disk is one file system holding one or more of the places read, and the
// space it has free for an ordinary user.
type Disk struct {
	// Places is the names of the places on it, in the order they were given.
	Places []string `json:"places"`
	Free   int64    `json:"free_bytes"`
	// At is the folder the disk was read at, for the first place on it: what
	// a later question about the same disk, such as its local snapshots, is
	// asked of. It is not kept in the JSON form.
	At string `json:"-"`
	// Key is the first place's Key, where it has one. It is not kept in the
	// JSON form either.
	Key string `json:"-"`
}

// Holds is the places on the disk in a phrase: "the state directory and the
// repository".
func (d Disk) Holds() string {
	switch len(d.Places) {
	case 0:
		return "nothing the factory uses"
	case 1:
		return d.Places[0]
	}
	return strings.Join(d.Places[:len(d.Places)-1], ", ") + " and " + d.Places[len(d.Places)-1]
}

// Reading is free space on every disk the places are on, and each place whose
// disk could not be read.
type Reading struct {
	Disks    []Disk   `json:"disks"`
	Problems []string `json:"problems,omitempty"`
}

// Lowest is the disk with least free space, which every level is judged on.
func (r Reading) Lowest() (Disk, bool) {
	if len(r.Disks) == 0 {
		return Disk{}, false
	}
	lowest := r.Disks[0]
	for _, disk := range r.Disks[1:] {
		if disk.Free < lowest.Free {
			lowest = disk
		}
	}
	return lowest, true
}

// errNotRead is a system this package has no way to read free space on.
var errNotRead = errors.New("free space is not read on this system")

// Read reads free space once for each file system the places are on. A place
// that does not exist yet is read at the nearest folder above it that does,
// since that is the disk it will be made on.
func Read(places []Place) Reading {
	var reading Reading
	index := map[uint64]int{}
	for _, place := range places {
		path, err := existing(place.Path)
		var device uint64
		var free int64
		if err == nil {
			device, free, err = fileSystem(path)
		}
		if err != nil {
			reading.Problems = append(reading.Problems, fmt.Sprintf("free space on the disk holding %s (%s) could not be read: %v", place.Name, place.Path, err))
			continue
		}
		if at, seen := index[device]; seen {
			reading.Disks[at].Places = append(reading.Disks[at].Places, place.Name)
			continue
		}
		index[device] = len(reading.Disks)
		reading.Disks = append(reading.Disks, Disk{Places: []string{place.Name}, Free: free, At: path, Key: place.Key})
	}
	return reading
}

// existing is the path, or the nearest folder above it that exists.
func existing(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("no folder is named")
	}
	current := filepath.Clean(path)
	for {
		if _, err := os.Stat(current); err == nil {
			return current, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("neither %s nor any folder above it exists", path)
		}
		current = parent
	}
}

// Measured is what one measurement of a folder found.
type Measured struct {
	Bytes int64
	// Stopped says the walk reached its time limit, so Bytes is a lower bound.
	Stopped bool
	// Absent says there is no such folder, which measures as nothing.
	Absent bool
}

// Measure adds up the sizes of the files under path, never following a link,
// for at most limit. A file that goes while it is walked is stepped over, since
// runs come and go beside the walk; any other failure to read ends it.
func Measure(ctx context.Context, path string, limit time.Duration) (Measured, error) {
	var measured Measured
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		measured.Absent = true
		return measured, nil
	} else if err != nil {
		return measured, err
	}
	deadline := time.Now().Add(limit)
	stop := errors.New("stopped at the time limit")
	err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if ctx.Err() != nil || !time.Now().Before(deadline) {
			return stop
		}
		if entry.Type().IsRegular() {
			info, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			measured.Bytes += info.Size()
		}
		return nil
	})
	if errors.Is(err, stop) {
		measured.Stopped = true
		return measured, nil
	}
	return measured, err
}
