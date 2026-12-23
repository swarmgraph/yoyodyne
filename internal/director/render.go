package director

import (
	"fmt"
	"strings"
	"time"
)

// Render is the report as `yoyo director status` prints it: where the
// readings came from, then one block per factory, each opening with its id
// and its state in words, then when it was read and what the state was judged
// from, then the factory's four lines in brief exactly as it printed them.
// Times are in the zone given, which is the operator's local zone, named.
func (r Report) Render(zone *time.Location) string {
	var out strings.Builder
	out.WriteString(r.Watch + "\n")
	if len(r.LeftOut) > 0 {
		fmt.Fprintf(&out, "Left out by the director's configuration: %s.\n", strings.Join(r.LeftOut, ", "))
	}
	if len(r.Factories) == 0 {
		out.WriteString("\nNo factory on this machine is covered.\n")
	}
	for _, factory := range r.Factories {
		fmt.Fprintf(&out, "\n%s: %s\n", factory.ID, factory.StateSays)
		fmt.Fprintf(&out, "  read at %s\n", factory.ReadAt.In(zone).Format("2006-01-02 15:04:05 MST"))
		if factory.Why != "" {
			label := "  because "
			if factory.State == NotReadable {
				label = "  error: "
			}
			out.WriteString(label + factory.Why + "\n")
		}
		if factory.BinaryFrom == FromDirector {
			out.WriteString("  read with " + FromDirector + "\n")
		}
		for _, line := range strings.Split(strings.TrimRight(factory.Brief, "\n"), "\n") {
			if line != "" {
				out.WriteString("  " + line + "\n")
			}
		}
	}
	if r.AIDirector != nil {
		out.WriteString(r.AIDirector.Render(zone))
	}
	return out.String()
}
