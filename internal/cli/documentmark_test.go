package cli

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// A document whose header holds a built value that is none of the three is in
// the tree and has its own page, read as the dashboard reads them, and both say
// so. It is not counted due, and one whose header is wrong in another way, or
// whose id another file claims, is still left out.
func TestADocumentWithAMarkThatCannotBeReadIsShownSayingSo(t *testing.T) {
	t.Parallel()

	configPath := writeConfig(t, withOwnProduct(validConfig, "mark-refused"))
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	write := func(path, id, kind, header string) {
		writeArtifact(t, project, path, strings.Replace(artifactDocument(id, kind, id, nil), "status: ", header+"status: ", 1)+"\nProse.\n")
	}
	write("docs/designs/good.md", "good", "design", "built: built\n")
	write("docs/designs/odd.md", "odd", "design", "built: half done\ncovers:\n    - internal/lending\n")
	write("docs/designs/worse.md", "worse", "design", "built: half done\nparent: worse\n")
	write("docs/designs/twice.md", "twice", "design", "built: half done\n")
	write("docs/designs/more/twice.md", "twice", "design", "built: built\n")
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "designs")

	reader := dashboardReader{configPath: configPath}
	reading, err := reader.DesignDocuments(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]doccoverage.Label{}
	for _, line := range reading.Tree {
		if len(line.Labels) > 0 {
			labels[line.ID] = line.Labels[0]
		}
	}
	const why = `its header says "half done", which is none of the values it may hold`
	if odd := labels["odd"]; odd.State != doccoverage.LabelNotRead || !strings.Contains(odd.Detail, why) {
		t.Errorf("the tree says %+v of a mark that cannot be read; labels %+v", odd, labels)
	}
	if labels["good"].State != doccoverage.LabelBuilt {
		t.Errorf("good = %+v", labels["good"])
	}
	if _, shown := labels["worse"]; shown {
		t.Error("a document whose header is wrong in another way is shown")
	}
	if labels["twice"].State != doccoverage.LabelBuilt {
		t.Errorf("an id two files claim is shown as %+v, want the file that can be read", labels["twice"])
	}
	for _, document := range reading.Documents {
		if document.ID == "odd" {
			t.Errorf("it is counted among those checked: %+v", document)
		}
	}
	page, err := readmodel.ReadDocumentPage(context.Background(), reading, "odd", reader.DocumentText)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Labels) != 1 || page.Labels[0].State != doccoverage.LabelNotRead || !strings.Contains(page.Labels[0].Detail, why) || !strings.Contains(page.Text, "Prose.") {
		t.Errorf("page = %+v", page)
	}
}
