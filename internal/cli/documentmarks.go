package cli

// How much of each document is built, worked out from the last answer and what
// has landed since (doccoverage.WorkOutMarks), for every surface that shows it.

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// buildingWork reads the work recorded as building each document, and what
// landed for it, from the records a passage's delivery is read from.
func buildingWork(configPath string, git doccoverage.Git) doccheck.BuildingWork {
	return func(ctx context.Context) (map[string][]doccoverage.BuildingItem, error) {
		head, err := git.Head(ctx)
		if err != nil {
			return nil, err
		}
		return readmodel.ReadBuildingWork(ctx, head, dashboardReader{configPath: configPath}.DeliveryRecords())
	}
}

// withMarks is the map with each document's mark worked out. What could not be
// read is said in marksProblem, and each mark is then what was last said of it.
func (m documentMap) withMarks(ctx context.Context) documentMap {
	head, err := m.git.Head(ctx)
	if err == nil {
		var marked []doccoverage.Document
		if marked, m.marksProblem, err = doccheck.WithMarks(ctx, m.git, m.record, m.documents, head, buildingWork(m.configPath, m.git)); err == nil {
			m.documents = marked
		}
	}
	if err != nil {
		m.marksProblem = "how much of each document is built is shown as its header says, because it could not be worked out: " + err.Error()
	}
	return m
}

// documentMarks is each document's mark by id, for a reader of the documents'
// own files.
func documentMarks(configPath string) func(context.Context) (map[string]string, error) {
	return func(ctx context.Context) (map[string]string, error) {
		loaded, err := loadDocumentMap(configPath)
		if err != nil {
			return nil, err
		}
		loaded = loaded.withMarks(ctx)
		marks := map[string]string{}
		for _, document := range loaded.documents {
			marks[document.ID] = document.Built
		}
		if loaded.marksProblem != "" {
			return marks, errors.New(loaded.marksProblem)
		}
		return marks, nil
	}
}

// marked is answer handed the map with its marks worked out, saying first on
// stderr what could not be read for them.
func marked(answer func(context.Context, documentMap, []string, bool, io.Writer, io.Writer) int) func(context.Context, documentMap, []string, bool, io.Writer, io.Writer) int {
	return func(ctx context.Context, loaded documentMap, args []string, jsonOutput bool, stdout, stderr io.Writer) int {
		loaded = loaded.withMarks(ctx)
		if loaded.marksProblem != "" {
			fmt.Fprintln(stderr, loaded.marksProblem)
		}
		return answer(ctx, loaded, args, jsonOutput, stdout, stderr)
	}
}

// operatorPause is the operator's pause as the product's residents read it. A
// store that cannot be opened is a pause that cannot be read.
func (p *product) operatorPause() budget.PauseReader {
	holds, err := runstate.NewOperatorHoldStore(p.stateRoot)
	if err != nil {
		return func() (budget.Pause, error) { return budget.Pause{}, err }
	}
	return operatorPause(holds)
}

// operatorPause reads the operator's pause from the store every provider call
// asks through; nil holds are no pause to read.
func operatorPause(holds *runstate.OperatorHoldStore) budget.PauseReader {
	if holds == nil {
		return nil
	}
	return runstate.PauseOf(holds)
}
