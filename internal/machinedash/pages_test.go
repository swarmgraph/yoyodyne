package machinedash

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// oneItem is a read model that answers a standing with one work item. The
// pages' shells ask it for nothing else.
type oneItem struct{ dashboard.Reader }

func (oneItem) Standing(context.Context) (readmodel.Standing, error) {
	now := time.Now()
	return readmodel.Standing{ObservedAt: now, WorkItems: &readmodel.WorkItemList{ObservedAt: now, Total: 1, States: readmodel.WorkItemStates(), Steps: readmodel.WorkItemSteps(),
		Items: []readmodel.WorkItemRow{{ID: "shop-1", Title: "Sell a lamp", State: readmodel.WorkItemReady, Detail: readmodel.DetailNoSlot}}}}, nil
}

// realFactory starts a real factory's dashboard, on its own address and on the
// port for the one dashboard, and answers its own address, without the last
// slash, and a one dashboard that covers it as shop.
func realFactory(t *testing.T) (string, *Server) {
	t.Helper()
	factory, err := dashboard.New("shop", oneItem{})
	if err != nil {
		t.Fatal(err)
	}
	own, err := factory.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	port, secret, err := factory.ListenMachine()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- factory.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-served; err != nil {
			t.Errorf("the factory's dashboard: %v", err)
		}
	})
	return strings.TrimSuffix(own, "/"), forwardingServer(t, &stubFactories{answers: map[string][]stubAnswer{
		"shop": {{address: Address{Serving: true, Port: port, Secret: secret}}}}})
}

// asABrowser opens an address on the factory's own dashboard with no token.
func asABrowser(t *testing.T, address string) (int, string) {
	t.Helper()
	response, err := http.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

func TestTheWorkItemsAddressLeadsOnWithoutATokenAndItsDataDoesNot(t *testing.T) {
	own, server := realFactory(t)
	page := send(server, http.MethodGet, "/factories/shop/work-items", "", nil)
	if page.Code != http.StatusFound || page.Header().Get("Location") != "./#work-items" || strings.Contains(page.Body.String(), "Sell a lamp") {
		t.Fatalf("the address through the one dashboard = %d to %q %s, want it to lead to the work items on the factory's main page", page.Code, page.Header().Get("Location"), page.Body)
	}
	if answer := send(server, http.MethodGet, "/factories/shop/api/work-items", "", nil); answer.Code != http.StatusUnauthorized || strings.Contains(answer.Body.String(), "Sell a lamp") {
		t.Errorf("the data through the one dashboard without a token = %d %s, want it refused", answer.Code, answer.Body)
	}
	if code, body := asABrowser(t, own+"/api/work-items"); code != http.StatusUnauthorized || strings.Contains(body, "Sell a lamp") {
		t.Errorf("the data on the factory's own dashboard without a token = %d %s, want it refused", code, body)
	}
	if answer := send(server, http.MethodGet, "/factories/shop/api/work-items", "", bearer); answer.Code != http.StatusOK || !strings.Contains(answer.Body.String(), "Sell a lamp") {
		t.Errorf("the data through the one dashboard with its token = %d %s", answer.Code, answer.Body)
	}
}

// Every page a factory's dashboard draws has a shell among its assets, so the
// shells, rather than the list of pages both dashboards read, say which pages
// there are: a page left off that list is found here and named.
func TestEveryPageAFactoryServesOpensThroughTheOneDashboard(t *testing.T) {
	shells, err := filepath.Glob(filepath.Join("..", "dashboard", "assets", "*.html"))
	if err != nil || len(shells) == 0 {
		t.Fatalf("the factory dashboard's page shells = %v, %v", shells, err)
	}
	// A shell is served at its own name, but for these two.
	addresses := map[string]string{"shell": "/", "document": "/documents/brief"}
	own, server := realFactory(t)
	for _, shell := range shells {
		name := strings.TrimSuffix(filepath.Base(shell), ".html")
		path, found := addresses[name]
		if !found {
			path = "/" + name
		}
		code, drawn := asABrowser(t, own+path)
		if code != http.StatusOK {
			t.Errorf("the factory's own dashboard answers %d at %s, where the page %s.html is looked for: add the page to internal/dashboard/pages, or say here where it is served", code, path, name)
		}
		answer := send(server, http.MethodGet, "/factories/shop"+path, "", nil)
		if answer.Code != http.StatusOK || answer.Body.String() != drawn {
			t.Errorf("the one dashboard refuses the page %s to a browser with no token: %d %.200s", path, answer.Code, answer.Body)
		}
		// The bar on the page reads its menu for the page's own address.
		if view := get(server, "/api/view?page=/factories/shop"+path, bearer); view.Code != http.StatusOK {
			t.Errorf("the menu of factories for the page %s = %d %s", path, view.Code, view.Body)
		}
	}
}
