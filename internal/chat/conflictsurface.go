package chat

import (
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/surface"
)

// maxIgnoredSurfaceWords is how many left-out words the result line names
// before it counts the rest, so a whole sentence written after the marker
// does not crowd out the rest of what the action did.
const maxIgnoredSurfaceWords = 8

// ignoredSurfaceClause tells the role that wrote an item's text which words on
// its conflict-surface line the scheduler does not read, because they cannot
// be paths in the repository (surface.Declared says which entries count). It
// is said on the result of the creation or update that wrote the line, which
// is the one moment the author is reading about this item and can rewrite it.
// It is empty where every entry counts or there is no such line.
func ignoredSurfaceClause(texts ...string) string {
	ignored := surface.Ignored(texts...)
	if len(ignored) == 0 {
		return ""
	}
	named := ignored
	more := ""
	if len(named) > maxIgnoredSurfaceWords {
		more = fmt.Sprintf(" and %d more", len(named)-maxIgnoredSurfaceWords)
		named = named[:maxIgnoredSurfaceWords]
	}
	quoted := make([]string, len(named))
	for i, word := range named {
		quoted[i] = fmt.Sprintf("%q", singleLine(word, maxSurveyTitleBytes))
	}
	clause := fmt.Sprintf("; its %s line counts only paths in the repository, so these were left out: %s%s",
		surface.DeclareMarker, strings.Join(quoted, ", "), more)
	if len(surface.Declared(texts...)) == 0 {
		clause += ", and with no path left the line declares nothing, so the item is read as if it had no such line"
	}
	return clause + " (write a top-level file or folder with a slash, such as ./Makefile or docs/)"
}

// releaseFlagClause is what an admission or an update reports of an item that
// reads like a release the harness would not cut (releasecut.AdmissionProblem),
// or nothing.
func releaseFlagClause(flag string) string {
	if flag == "" {
		return ""
	}
	return "; note that " + flag
}
