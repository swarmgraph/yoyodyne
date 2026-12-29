package dashboard

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Every page a factory's dashboard serves loads the bar it draws when shown
// through the one dashboard (assets/machine-bar.js), carrying the build this
// dashboard runs, so the bar can name the build that drew the page.
func TestEveryPageLoadsTheOneDashboardsBarWithItsBuild(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	w.server.Identify("start-1", "v0.8.0-test")
	for path, script := range map[string]string{
		"/":                `<script src="assets/machine-bar.js" data-build="v0.8.0-test"></script>`,
		"/backlog":         `<script src="assets/machine-bar.js" data-build="v0.8.0-test"></script>`,
		"/delivery":        `<script src="assets/machine-bar.js" data-build="v0.8.0-test"></script>`,
		"/work-items":      `<script src="assets/machine-bar.js" data-build="v0.8.0-test"></script>`,
		"/documents":       `<script src="assets/machine-bar.js" data-build="v0.8.0-test"></script>`,
		"/documents/brief": `<script src="../assets/machine-bar.js" data-build="v0.8.0-test"></script>`,
	} {
		response, body := w.get(path, nil)
		if response.StatusCode != 200 || !strings.Contains(body, script) {
			t.Errorf("%s = %d, want it to load %s:\n%s", path, response.StatusCode, script, body)
		}
	}
	response, body := w.get("/assets/machine-bar.js", nil)
	if response.StatusCode != 200 || !strings.Contains(body, `"/api/view?page="`) {
		t.Errorf("the bar's script = %d %q", response.StatusCode, body)
	}
}

// The bar's words hold under Node: drawn only under /factories/<name>/, the
// one dashboard's menu with this page marked in words, the factory's build,
// and the error in words where the menu could not be read.
func TestTheMachineBarHoldsUnderNode(t *testing.T) {
	node := renderer(t)
	command := exec.CommandContext(context.Background(), node, filepath.Join("testdata", "machine-bar.test.js"))
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("machine-bar.test.js: %v\n%s", err, output)
	}
}
