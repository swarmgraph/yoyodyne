package readmodel

// Where a running copy's build stands against the build on disk.
//
// A copy on a build other than the one the supervisor deployed is not always
// behind it: a copy somebody started from a newer checkout runs a build the
// supervisor has not installed yet. A build is a revision, and only the
// repository's history says which of two revisions came first, so the reading
// asks it rather than calling every build that differs old.

import (
	"context"
)

// BuildPlace is where one build stands against the build on disk.
type BuildPlace string

const (
	// BuildCurrent is the build on disk.
	BuildCurrent BuildPlace = "current"
	// BuildNewer holds every change the build on disk does and more.
	BuildNewer BuildPlace = "newer"
	// BuildOlder is a build the build on disk has moved past.
	BuildOlder BuildPlace = "older"
	// BuildOther differs from the build on disk and could not be placed before
	// or after it: the two are on separate lines of history, or the repository
	// could not be asked.
	BuildOther BuildPlace = "other"
	// BuildUnknown is a copy or a supervisor that recorded no build.
	BuildUnknown BuildPlace = "unknown"
)

// BuildOrder answers how two builds stand in the repository's history: how many
// changes build holds that deployed does not, and how many deployed holds that
// build does not.
type BuildOrder interface {
	Apart(ctx context.Context, build, deployed string) (ahead, behind int, err error)
}

// PlaceBuild is where build stands against deployed. A nil order, or one that
// could not answer, places a differing build as BuildOther, never as older.
func PlaceBuild(ctx context.Context, order BuildOrder, build, deployed string) BuildPlace {
	switch {
	case build == "" || deployed == "":
		return BuildUnknown
	case build == deployed:
		return BuildCurrent
	case order == nil:
		return BuildOther
	}
	ahead, behind, err := order.Apart(ctx, build, deployed)
	switch {
	case err != nil:
		return BuildOther
	case ahead > 0 && behind == 0:
		return BuildNewer
	case behind > 0 && ahead == 0:
		return BuildOlder
	case ahead == 0 && behind == 0:
		// Two names for one revision, such as a short and a full one.
		return BuildCurrent
	default:
		return BuildOther
	}
}

// Against says the place in words, naming the build on disk, for a sentence
// that has already named the copy's own build: "newer than the build on disk
// de570b66". It is empty for the build on disk and for an unknown place.
func (p BuildPlace) Against(deployed string) string {
	switch p {
	case BuildNewer:
		return "newer than the build on disk " + shortRevision(deployed)
	case BuildOlder:
		return "older than the build on disk " + shortRevision(deployed)
	case BuildOther:
		return "not the build on disk " + shortRevision(deployed) + ", and which of the two is newer could not be told"
	}
	return ""
}

// Differs is a place other than the build on disk.
func (p BuildPlace) Differs() bool {
	return p == BuildNewer || p == BuildOlder || p == BuildOther
}

// BuildPlacer places each build once for one reading, however many copies
// share it.
type BuildPlacer struct {
	ctx    context.Context
	order  BuildOrder
	places map[[2]string]BuildPlace
}

// NewBuildPlacer places builds against order for one reading.
func NewBuildPlacer(ctx context.Context, order BuildOrder) *BuildPlacer {
	return &BuildPlacer{ctx: ctx, order: order, places: map[[2]string]BuildPlace{}}
}

// Place is PlaceBuild, asked once for each pair of builds.
func (b *BuildPlacer) Place(build, deployed string) BuildPlace {
	key := [2]string{build, deployed}
	if place, seen := b.places[key]; seen {
		return place
	}
	place := PlaceBuild(b.ctx, b.order, build, deployed)
	b.places[key] = place
	return place
}
