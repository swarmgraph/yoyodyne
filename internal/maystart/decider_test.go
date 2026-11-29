package maystart

import "testing"

// The decision read once answers each start as Decide does from the same record,
// so a count of the ready queue leaves out exactly what a start would refuse.
func TestTheDecisionReadOnceAnswersAsDecideDoes(t *testing.T) {
	t.Parallel()

	for _, state := range []struct {
		name  string
		setup func(*testing.T, string)
	}{{"never", never}, {"on", on}, {"off", off}, {"all ended", allEnded}} {
		root := t.TempDir()
		state.setup(t, root)
		decide, err := Decider(root, product)
		if err != nil {
			t.Fatalf("%s: Decider() error = %v", state.name, err)
		}
		for _, item := range []string{member, outside, endedItem} {
			start := Run(ReadyWork, item)
			if got, want := decide(start).Answer, Decide(root, product, start).Answer; got != want {
				t.Errorf("%s: %s decided %q read once and %q by Decide", state.name, item, got, want)
			}
		}
	}
	root := t.TempDir()
	on(t, root)
	decide, err := Decider(root, product)
	if err != nil {
		t.Fatal(err)
	}
	if !decide(Run(ReadyWork, member)).MayStart() || decide(Run(ReadyWork, outside)).Answer != MayNot {
		t.Fatalf("want the member allowed and the item outside the open epic refused")
	}
}
