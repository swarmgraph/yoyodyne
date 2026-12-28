package artifact

// ContinuedPassages pairs the passages of two versions of one document: for
// each passage of after, by index, the one of before it continues. A passage
// in no pair was added or removed.
//
// It is for showing a reader what changed and never for keeping an identity,
// which MatchPassages decides and refuses to guess at. Passages are paired by
// their identity where both carry one, then by the same words, those in the
// same place first, and then, under the same heading and in order, by sharing
// at least half their words.
func ContinuedPassages(before, after []PassageReading) map[int]int {
	continues, taken := map[int]int{}, make([]bool, len(before))
	pair := func(same func(old, now PassageReading) bool) {
		for n, now := range after {
			if _, paired := continues[n]; paired {
				continue
			}
			for o, old := range before {
				if !taken[o] && same(old, now) {
					continues[n], taken[o] = o, true
					break
				}
			}
		}
	}
	apart := func(old, now PassageReading) bool { return old.ID != "" && now.ID != "" && old.ID != now.ID }
	pair(func(old, now PassageReading) bool { return now.ID != "" && old.ID == now.ID })
	pair(func(old, now PassageReading) bool {
		return !apart(old, now) && old.Address == now.Address && old.Words == now.Words
	})
	pair(func(old, now PassageReading) bool { return !apart(old, now) && old.Words == now.Words })
	pair(func(old, now PassageReading) bool {
		return !apart(old, now) && headingOf(old.Address) == headingOf(now.Address) && sharedHalf(old.Words, now.Words)
	})
	return continues
}
