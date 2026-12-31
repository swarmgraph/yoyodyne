package readmodel

// The work recorded as building each document and what landed for it, from
// which a document's mark is worked out (doccoverage.WorkOutMarks).

import (
	"context"
	"errors"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/goal"
)

// ReadBuildingWork is, by document id, each work item whose notes say it builds
// the document, with what landed for it as a passage's delivery reads that. It
// fails where the tracker or a record of what landed could not be read, because
// a landing left out would leave a mark wrong with nothing saying so.
func ReadBuildingWork(ctx context.Context, commit string, records DeliveryRecords) (map[string][]doccoverage.BuildingItem, error) {
	items, err := records.Items(ctx)
	if err != nil {
		return nil, err
	}
	var building []beads.WorkItem
	var asked []DeliveryItem
	for _, item := range items {
		if len(goal.BuildsIn(item.Notes)) > 0 {
			building = append(building, item)
			asked = append(asked, DeliveryItem{ID: item.ID})
		}
	}
	reading := &deliveryReading{reading: DesignDocuments{Commit: commit}, records: records}
	landed, _ := reading.landedFor(ctx, asked)
	if len(reading.unread) > 0 {
		return nil, errors.New(strings.Join(reading.unread, "; "))
	}
	work := map[string][]doccoverage.BuildingItem{}
	for _, item := range building {
		entry := doccoverage.BuildingItem{ID: item.ID, Title: oneLineText(item.Title), Unfinished: item.Status != "closed", Admitted: item.CreatedAt}
		if !entry.Unfinished {
			entry.Closed = item.ClosedAt
		}
		for _, landing := range landed[item.ID] {
			entry.Landed = append(entry.Landed, doccoverage.FoundAt{Commit: landing.Commit, At: landing.At})
		}
		for _, document := range goal.BuildsIn(item.Notes) {
			work[document.Document] = append(work[document.Document], entry)
		}
	}
	return work, nil
}
