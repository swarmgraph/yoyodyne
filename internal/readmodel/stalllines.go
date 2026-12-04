package readmodel

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// RenderStalls says what the product recorded about having gone quiet, newest
// first and at most limit of them, as `yoyo status` prints it above the runs,
// with every moment in the reader's zone with the zone named.
//
// A product that has never gone quiet says nothing at all rather than saying so:
// the absence is the ordinary state, and a line asserting it on every reading is
// a line every reader learns to skip. A stall that is still standing leads,
// because it is the one thing on this whole listing that is happening now.
func RenderStalls(events []runstate.StallEvent, limit int) string {
	if len(events) == 0 {
		return ""
	}
	var said strings.Builder
	shown := 0
	for index := len(events) - 1; index >= 0 && shown < limit; index-- {
		event := events[index]
		// The age is said as well as the moments, because the moments are what a
		// reader would have to subtract and the age is the fact they are after.
		if event.Open() {
			fmt.Fprintf(&said, "nothing has started on this product since %s (%s ago), noticed %s, with %s ready\n",
				localMoment(event.Since), event.For().Round(time.Minute),
				localMoment(event.OpenedAt), stalledItems(event.Ready))
		} else {
			fmt.Fprintf(&said, "nothing started on this product for %s from %s, with %s ready; it cleared at %s\n",
				event.For().Round(time.Minute), localMoment(event.Since),
				stalledItems(event.Ready), localMoment(*event.ClosedAt))
		}
		// What the thing that chooses work last said (LastWord) is the whole of
		// what tells a dead scheduler from a wedged one, so it is under the stall
		// rather than left to --json.
		if chooser := strings.TrimSpace(event.Chooser); chooser != "" {
			fmt.Fprintf(&said, "  %s\n", chooser)
		}
		if cleared := strings.TrimSpace(event.Cleared); cleared != "" {
			fmt.Fprintf(&said, "  cleared by: %s\n", cleared)
		}
		shown++
	}
	if remaining := len(events) - shown; remaining > 0 {
		fmt.Fprintf(&said, "%d further recorded stall(s) are not listed here; --json carries all of them\n", remaining)
	}
	return said.String()
}

// stalledItems says how much work waited through a stall, and states an
// uncounted queue as uncounted: a stall recorded before the count was carried is
// not a stall over an empty queue, and the two are opposite news.
func stalledItems(ready int) string {
	switch {
	case ready <= 0:
		return "a number of items the record does not carry"
	case ready == 1:
		return "1 item"
	default:
		return fmt.Sprintf("%d items", ready)
	}
}
