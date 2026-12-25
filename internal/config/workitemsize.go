package config

import "fmt"

// How large a work item should be, in changed lines: lines added plus lines
// deleted across every file a change touches (docs/decisions/work-item-size.md).
// The range is planning advice for the management roles and no check refuses a
// change for its size. A project sets the four points under work_items.size,
// inside bounds held here and not in a project's file
// (docs/decisions/limits-held-in-code.md).

// WorkItems is the project's work_items section. It holds only the size range
// for now; it is not approvals.work_items, which decides who approves an item.
type WorkItems struct {
	// Size is the range a planner aims a work item at. A point left out takes
	// its default, and the section is omitted from the serialized form while
	// empty, so a project that says nothing keeps the revision it had before
	// the key existed.
	Size WorkItemSize `yaml:"size,omitempty" json:"size,omitzero"`
}

// WorkItemSize is the four points of the size range, in changed lines. A zero
// field is one the project did not set, and takes its default; InForce is the
// range with the defaults filled in.
type WorkItemSize struct {
	// CombineBelow: a piece expected under this is combined with a neighbour.
	CombineBelow int `yaml:"combine_below,omitempty" json:"combine_below,omitempty"`
	// TargetLow is where the range a planner aims for starts.
	TargetLow int `yaml:"target_low,omitempty" json:"target_low,omitempty"`
	// TargetHigh is where the range a planner aims for ends.
	TargetHigh int `yaml:"target_high,omitempty" json:"target_high,omitempty"`
	// SplitAbove: a piece expected over this is split.
	SplitAbove int `yaml:"split_above,omitempty" json:"split_above,omitempty"`
}

// The keys the four points are written under, inside work_items.size, in the
// order they must stand.
const (
	WorkItemSizeSection         = "work_items.size"
	WorkItemSizeCombineBelowKey = "combine_below"
	WorkItemSizeTargetLowKey    = "target_low"
	WorkItemSizeTargetHighKey   = "target_high"
	WorkItemSizeSplitAboveKey   = "split_above"
)

// The defaults and bounds of the four points, as section 2 and 3 of the
// decision on work item size rule them.
const (
	DefaultWorkItemSizeCombineBelow = 150
	MinWorkItemSizeCombineBelow     = 50
	MaxWorkItemSizeCombineBelow     = 300

	DefaultWorkItemSizeTargetLow = 300
	MinWorkItemSizeTargetLow     = 100
	MaxWorkItemSizeTargetLow     = 1000

	DefaultWorkItemSizeTargetHigh = 600
	MinWorkItemSizeTargetHigh     = 200
	MaxWorkItemSizeTargetHigh     = 2000

	DefaultWorkItemSizeSplitAbove = 1200
	MinWorkItemSizeSplitAbove     = 400
	MaxWorkItemSizeSplitAbove     = 4000
)

// workItemSizePoint is one point of the range: its key, its value as set (zero
// where unset), and its bounds.
type workItemSizePoint struct {
	key           string
	value         int
	lowest, upper int
}

// points is the four points, in the order they must stand.
func (s WorkItemSize) points() []workItemSizePoint {
	return []workItemSizePoint{
		{WorkItemSizeCombineBelowKey, s.CombineBelow, MinWorkItemSizeCombineBelow, MaxWorkItemSizeCombineBelow},
		{WorkItemSizeTargetLowKey, s.TargetLow, MinWorkItemSizeTargetLow, MaxWorkItemSizeTargetLow},
		{WorkItemSizeTargetHighKey, s.TargetHigh, MinWorkItemSizeTargetHigh, MaxWorkItemSizeTargetHigh},
		{WorkItemSizeSplitAboveKey, s.SplitAbove, MinWorkItemSizeSplitAbove, MaxWorkItemSizeSplitAbove},
	}
}

// InForce is the range with every point left unset at its default.
func (s WorkItemSize) InForce() WorkItemSize {
	inForce := s
	for _, field := range []struct {
		target   *int
		fallback int
	}{
		{&inForce.CombineBelow, DefaultWorkItemSizeCombineBelow},
		{&inForce.TargetLow, DefaultWorkItemSizeTargetLow},
		{&inForce.TargetHigh, DefaultWorkItemSizeTargetHigh},
		{&inForce.SplitAbove, DefaultWorkItemSizeSplitAbove},
	} {
		if *field.target == 0 {
			*field.target = field.fallback
		}
	}
	return inForce
}

// Problems says what is wrong with each point set outside its bounds, naming
// the setting, the value and the bound, and, where every point is inside its
// bounds, with any two neighbouring points in force that do not stand each
// smaller than the next. The order is judged on the range in force, so a point
// set past an unset neighbour's default is refused too.
func (s WorkItemSize) Problems() []string {
	var problems []string
	for _, point := range s.points() {
		if point.value == 0 {
			continue
		}
		if problem := WorkItemSizeProblem(point.key, point.value); problem != "" {
			problems = append(problems, problem)
		}
	}
	if len(problems) > 0 {
		return problems
	}
	inForce := s.InForce().points()
	for index := 1; index < len(inForce); index++ {
		smaller, larger := inForce[index-1], inForce[index]
		if smaller.value < larger.value {
			continue
		}
		problems = append(problems, fmt.Sprintf("%s.%s is %d and %s.%s is %d, and %s must be smaller than %s: the four stand in the order combine_below, target_low, target_high, split_above",
			WorkItemSizeSection, smaller.key, smaller.value, WorkItemSizeSection, larger.key, larger.value, smaller.key, larger.key))
	}
	return problems
}

// WorkItemSizeProblem says what is wrong with one point's value, naming the
// setting and its bounds, or nothing where the value is inside them. Unlike
// Problems it treats zero as a value, so a reader that can tell a point written
// as zero from one left out refuses the first.
func WorkItemSizeProblem(key string, value int) string {
	for _, point := range (WorkItemSize{}).points() {
		if point.key != key {
			continue
		}
		if value >= point.lowest && value <= point.upper {
			return ""
		}
		return fmt.Sprintf("%s.%s is %d, and it must be between %d and %d changed lines", WorkItemSizeSection, key, value, point.lowest, point.upper)
	}
	return fmt.Sprintf("%s.%s is not a point of the work item size range", WorkItemSizeSection, key)
}
