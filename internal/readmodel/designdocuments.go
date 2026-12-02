package readmodel

// The Design Documents page's reading: every document that covers code, where
// it stands against the target branch, and the links the page offers for it.
// It is worked out by internal/doccoverage from document headers and the
// target branch's history alone, so it makes no provider call and spends
// nothing. The one thing it writes is the reading copy of the documents the
// Open links point at, in the harness's state folder, never the project's
// checkout.

import (
	"context"
	"path/filepath"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// DesignDocumentSources is what the reading is taken from.
type DesignDocumentSources struct {
	// Documents lists the documents in force with their headers.
	Documents func() ([]doccoverage.Document, error)
	// Git reads the target branch: the primary checkout, whose HEAD is it.
	Git doccoverage.Git
	// StateRoot is the harness's state folder, where the reading copy of the
	// documents is kept. Empty, the page offers no Open links.
	StateRoot string
	// Editor is the editor kind an Open link is made for.
	Editor string
	// Remote is the Git remote whose web pages the comparison links point at.
	Remote string
	Now    func() time.Time
}

// DesignDocuments is the reading.
type DesignDocuments struct {
	ObservedAt time.Time `json:"observed_at"`
	// Commit is the target branch's commit the reading was taken at.
	Commit string `json:"commit"`
	// Due is how many documents need an update or a review, the number the
	// main page shows beside its link to the page.
	Due         int `json:"due"`
	NeedsUpdate int `json:"needs_update"`
	NeedsReview int `json:"needs_review"`
	Current     int `json:"current"`
	// Documents is every document that covers code: needs update first, then
	// needs review, then current, the latest first within each.
	Documents []DesignDocument `json:"documents"`
	// Editor is the editor kind the Open links are made for.
	Editor string `json:"editor"`
	// LinkProblem says why the Open links are missing, empty where they are
	// there.
	LinkProblem string `json:"link_problem,omitempty"`
}

// DesignDocument is one document on the page.
type DesignDocument struct {
	ID    string            `json:"id"`
	Title string            `json:"title"`
	Kind  string            `json:"kind"`
	Path  string            `json:"path"`
	State doccoverage.State `json:"state"`
	// LateDays is how many whole days it has been behind the code.
	LateDays int `json:"late_days"`
	// Finding is what the last check found.
	Finding string `json:"finding"`
	// Changes is how many commits to the code it covers have landed since it
	// was last checked.
	Changes int `json:"changes"`
	// CompareURL is the forge's comparison of those commits, empty where
	// there are none or the forge's pages cannot be named.
	CompareURL string `json:"compare_url,omitempty"`
	// OpenURL opens the document's reading copy in the configured editor.
	OpenURL string `json:"open_url,omitempty"`
}

// ReadDesignDocuments takes the reading. An error is the documents or the
// target branch not being readable at all; a reading copy that could not be
// refreshed costs the Open links only, and LinkProblem says why.
func ReadDesignDocuments(ctx context.Context, sources DesignDocumentSources) (DesignDocuments, error) {
	now := time.Now
	if sources.Now != nil {
		now = sources.Now
	}
	documents, err := sources.Documents()
	if err != nil {
		return DesignDocuments{}, err
	}
	head, err := sources.Git.Head(ctx)
	if err != nil {
		return DesignDocuments{}, err
	}
	standings, err := doccoverage.Stand(ctx, sources.Git, documents, head)
	if err != nil {
		return DesignDocuments{}, err
	}
	editor := sources.Editor
	if editor == "" {
		editor = doccoverage.DefaultEditor
	}
	reading := DesignDocuments{ObservedAt: now(), Commit: head, Editor: editor, Documents: []DesignDocument{}}
	copyFolder := ""
	if sources.StateRoot == "" {
		reading.LinkProblem = "no state folder is configured, so there is no reading copy to open"
	} else {
		paths := make([]string, 0, len(standings))
		for _, standing := range standings {
			paths = append(paths, standing.Document.Path)
		}
		copyFolder, err = doccoverage.RefreshReadingCopy(ctx, sources.Git, sources.StateRoot, head, paths)
		if err != nil {
			reading.LinkProblem = "the reading copy of the documents could not be refreshed: " + err.Error()
		}
	}
	web := ""
	if sources.Remote != "" {
		web = doccoverage.WebRepository(sources.Git.RemoteURL(ctx, sources.Remote))
	}
	for _, standing := range standings {
		document := DesignDocument{
			ID:       standing.Document.ID,
			Title:    standing.Document.Title,
			Kind:     standing.Document.Kind,
			Path:     standing.Document.Path,
			State:    standing.State,
			LateDays: standing.LateDays(reading.ObservedAt),
			Finding:  standing.Finding,
			Changes:  len(standing.Changes),
		}
		if standing.Behind() {
			document.CompareURL = doccoverage.CompareURL(web, standing.Document.CheckedAt, head)
		}
		if copyFolder != "" && reading.LinkProblem == "" {
			document.OpenURL = doccoverage.OpenURL(editor, filepath.Join(copyFolder, filepath.FromSlash(standing.Document.Path)))
		}
		switch standing.State {
		case doccoverage.StateNeedsUpdate:
			reading.NeedsUpdate++
		case doccoverage.StateNeedsReview:
			reading.NeedsReview++
		default:
			reading.Current++
		}
		reading.Documents = append(reading.Documents, document)
	}
	reading.Due = reading.NeedsUpdate + reading.NeedsReview
	order := map[doccoverage.State]int{}
	for index, state := range doccoverage.States() {
		order[state] = index
	}
	sort.SliceStable(reading.Documents, func(i, j int) bool {
		first, second := reading.Documents[i], reading.Documents[j]
		if order[first.State] != order[second.State] {
			return order[first.State] < order[second.State]
		}
		if first.LateDays != second.LateDays {
			return first.LateDays > second.LateDays
		}
		return first.ID < second.ID
	})
	return reading, nil
}
