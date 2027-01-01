package dashboard

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/workflow/drawing"
)

// The Workflow page is served without the token and carries nothing of the
// picture. Its reading is served to the token alone, and refused whole when the
// configuration cannot be loaded.
func TestServesTheWorkflowPageAndItsReadingToTheTokenAlone(t *testing.T) {
	t.Parallel()
	picture := readmodel.WorkflowPicture{DrawnFrom: "from the file", Boxes: []readmodel.PictureBox{{ID: "agent:one", Title: "Builder", Called: "the builder", Name: injected}}}
	w := serve(t, stubReader{standing: standingWith("title"), workflow: picture})
	w.server.Product = injected

	response, body := w.get("/workflow", nil)
	if response.StatusCode != http.StatusOK || strings.Contains(body, injected) || strings.Contains(body, "Builder") {
		t.Fatalf("the Workflow page: %d\n%s", response.StatusCode, body)
	}
	for _, expected := range []string{`<main id="page" data-state="signin">`, `href="./"`, `<script src="assets/workflow.js"></script>`} {
		if !strings.Contains(body, expected) {
			t.Errorf("the Workflow page lacks %q", expected)
		}
	}
	for _, forbidden := range []string{"<style", "style=", "onclick", "http://", "https://"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("the Workflow page holds %q, which the policy refuses or which leaves this origin", forbidden)
		}
	}
	if _, main := w.get("/", nil); !strings.Contains(main, `<a class="page-link" href="workflow">Workflow</a>`) {
		t.Error("the main page has no link to the Workflow page")
	}

	if response, body := w.get("/api/workflow", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "Builder") {
		t.Errorf("the reading without the token: %d %s", response.StatusCode, body)
	}
	response, body = w.get("/api/workflow", bearer(w.server.Token()))
	var reading struct {
		ObservedAt string `json:"observed_at"`
		drawing.Page
	}
	if err := json.Unmarshal([]byte(body), &reading); err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("the reading: %d %v\n%s", response.StatusCode, err, body)
	}
	if reading.ObservedAt == "" || reading.DrawnFrom != "from the file" || reading.Outline != drawing.Text(picture) || len(reading.Paths) != 1 {
		t.Errorf("the reading is %+v", reading)
	}
	if response, _ := w.request(http.MethodPost, "/api/workflow", bearer(w.server.Token())); response.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("a post to the reading: %d", response.StatusCode)
	}

	broken := serve(t, stubReader{failure: errors.New("the configuration could not be loaded")})
	response, body = broken.get("/api/workflow", bearer(broken.server.Token()))
	if response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "the configuration could not be loaded") || strings.Contains(body, "paths") {
		t.Errorf("a configuration that cannot be loaded: %d %s", response.StatusCode, body)
	}
}
