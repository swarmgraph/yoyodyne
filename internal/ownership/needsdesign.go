package ownership

// ResolveNeedsDesign is who writes the design a work item labelled needs-design
// waits on. It is the owner Resolve gives held work that needs a design, so
// what wakes that role and what says who an item waits for name the same one.
func ResolveNeedsDesign() Mover {
	return Resolve(KindHeldWork, Record{NeedsDesign: true}).Owner
}
