package director

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func TestTheNameOfAFactoryIsItsProjectIdAndAMachineNameIsRefused(t *testing.T) {
	if id, err := ParseName("shop"); err != nil || id != "shop" {
		t.Fatalf("ParseName(shop) = %q, %v; want shop", id, err)
	}
	_, err := ParseName("shop@studio")
	if !errors.Is(err, ErrOtherMachine) || !strings.Contains(err.Error(), "this names a factory on another machine, which no build reaches yet") {
		t.Fatalf("ParseName(shop@studio) = %v; want the refusal of another machine", err)
	}
	for _, bad := range []string{"", "@studio", "shop@", "Shop"} {
		if _, err := ParseName(bad); err == nil || errors.Is(err, ErrOtherMachine) {
			t.Fatalf("ParseName(%q) = %v; want it refused as not a name", bad, err)
		}
	}
	if name, err := Name("shop"); err != nil || name != "shop" {
		t.Fatalf("Name(shop) = %q, %v", name, err)
	}
	if _, err := Name("shop@studio"); err == nil || !strings.Contains(err.Error(), "contains @") {
		t.Fatalf("Name(shop@studio) = %v; want a project id containing @ refused", err)
	}
	// Creating a project goes through the same identifier check, which already
	// refuses @, so no project id can ever be read back as a machine name.
	if err := domain.ValidateIdentifier("product id", "shop@studio"); err == nil {
		t.Fatal("a project id containing @ is accepted where a project is created")
	}
}

func TestTheMarkerIsReadFromItsOwnLineInTheNameForm(t *testing.T) {
	waits := WaitsOnFactory("Some work.\n\n- waits-on-factory: `shop:shop-12`\nA sentence about waits-on-factory: elsewhere:x is not one.\nwaits-on-factory: shop@studio:shop-3\nwaits-on-factory: shop\n")
	if len(waits) != 3 {
		t.Fatalf("read %d markers, want 3: %+v", len(waits), waits)
	}
	if waits[0] != (FactoryWait{Factory: "shop", Item: "shop-12"}) {
		t.Fatalf("first marker = %+v", waits[0])
	}
	if !strings.Contains(waits[1].Problem, "this names a factory on another machine, which no build reaches yet") {
		t.Fatalf("a machine name is not refused: %+v", waits[1])
	}
	if !strings.Contains(waits[2].Problem, "does not read as") {
		t.Fatalf("a marker naming no item is not refused: %+v", waits[2])
	}
	if got := WaitsOnFactory("no marker here"); len(got) != 0 {
		t.Fatalf("read %+v from a description with no marker", got)
	}
}

// liveMachine answers the project listing and `yoyo item live --json`.
type liveMachine struct {
	listing string
	live    string
	liveErr error
	block   bool
	asked   []string
}

func (m *liveMachine) run(ctx context.Context, name string, args []string, dir string, limit time.Duration) ([]byte, error) {
	m.asked = append(m.asked, strings.Join(args, " "))
	if args[0] == "project" {
		return []byte(m.listing), nil
	}
	if m.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return []byte(m.live), m.liveErr
}

func TestAskingAnotherFactoryWhetherItsItemIsLive(t *testing.T) {
	listing := boundListing(t.TempDir(), "", "shop")
	cases := []struct {
		name    string
		machine liveMachine
		live    bool
		says    string
	}{
		{"live", liveMachine{live: `{"work_item_id":"shop-1","answer":"live","words":"live"}`}, true, "shop says shop-1 is live"},
		{"landed and not live", liveMachine{live: `{"work_item_id":"shop-1","answer":"landed_not_live","words":"landed and not live","detail":"the live check says this commit is not live yet"}`}, false,
			"shop says shop-1 is landed and not live: the live check says this commit is not live yet"},
		{"its command fails", liveMachine{live: `{"work_item_id":"shop-1","error":"the tracker could not be read at /Users/x/state"}`, liveErr: errors.New("it exited with status 1")}, false,
			"shop could not say whether shop-1 is live: its `yoyo item live` failed: it exited with status 1: the tracker could not be read at (a path on this machine)"},
		{"its answer cannot be read", liveMachine{live: `not json`}, false, "its `yoyo item live --json` answer could not be read"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			machine := test.machine
			machine.listing = listing
			reader := Reader{Self: "yoyo", Run: machine.run}
			answer := reader.AskLive(context.Background(), "shop", "shop-1")
			if answer.Live != test.live || !strings.Contains(answer.Why, test.says) {
				t.Fatalf("answer = %+v; want live %v saying %q", answer, test.live, test.says)
			}
			if got := machine.asked[len(machine.asked)-1]; got != "item live shop-1 --json --config /repos/shop/config.yaml" {
				t.Fatalf("asked %q", got)
			}
		})
	}
}

func TestAFactoryThatCannotBeReadNeverSaysLive(t *testing.T) {
	listing := boundListing(t.TempDir(), "", "shop")
	reader := Reader{Self: "yoyo", Run: (&liveMachine{listing: listing}).run}
	if answer := reader.AskLive(context.Background(), "garden", "garden-1"); answer.Live || !strings.Contains(answer.Why, "garden is not a factory on this machine") {
		t.Fatalf("a factory not listed answered %+v", answer)
	}
	if answer := reader.AskLive(context.Background(), "shop@studio", "shop-1"); answer.Live || !strings.Contains(answer.Why, "this names a factory on another machine, which no build reaches yet") {
		t.Fatalf("a factory on another machine answered %+v", answer)
	}

	// A launch agent naming a binary that is not there: the reason says so,
	// with no path in it, because the pick keeps the reason.
	missing := filepath.Join(t.TempDir(), "gone", "yoyo")
	reader.Locate = func(string) (Located, bool, error) {
		return Located{Agent: "/Users/x/Library/LaunchAgents/com.yoyodyne.supervisor.shop.plist", Binary: missing, Config: "/repos/shop/config.yaml"}, true, nil
	}
	answer := reader.AskLive(context.Background(), "shop", "shop-1")
	if answer.Live || !strings.Contains(answer.Why, "shop cannot be read, so whether shop-1 is live is not known") {
		t.Fatalf("an unreachable factory answered %+v", answer)
	}
	if strings.Contains(answer.Why, "/") {
		t.Fatalf("the reason keeps a path: %q", answer.Why)
	}

	// The listing itself failing holds too.
	failing := Reader{Self: "yoyo", Run: func(context.Context, string, []string, string, time.Duration) ([]byte, error) {
		return nil, errors.New("it could not be started")
	}}
	if answer := failing.AskLive(context.Background(), "shop", "shop-1"); answer.Live || !strings.Contains(answer.Why, "shop cannot be read") {
		t.Fatalf("an unlisted machine answered %+v", answer)
	}
}

func TestAFactoryThatDoesNotAnswerInTimeLeavesTheItemHeldWithThatReason(t *testing.T) {
	if got := SlowLiveReason("shop", "shop-1", ItemLiveLimit); got != "shop did not say within 30 seconds whether shop-1 is live" {
		t.Fatalf("the reason is %q", got)
	}
	machine := &liveMachine{listing: boundListing(t.TempDir(), "", "shop"), block: true}
	reader := Reader{Self: "yoyo", Run: machine.run, LiveLimit: 20 * time.Millisecond}
	answer := reader.AskLive(context.Background(), "shop", "shop-1")
	if answer.Live || answer.Why != SlowLiveReason("shop", "shop-1", 20*time.Millisecond) {
		t.Fatalf("a slow factory answered %+v", answer)
	}
}
