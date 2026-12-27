package readmodel

// How many documents held until epic mode ends sit at each document in the
// tree and below it (docs/designs/documents-pass.md, decisions 16 and 17),
// and how much is unsettled there (docs/designs/document-tree-as-the-
// specification.md, section 7). The read model works these counts out and the
// pages only show them, so no surface keeps a second copy of the rule
// (docs/designs/documents-pass-what-is-shown.md, where the tree's shape and
// counts are worked out).

// countHeldBelow sets each tree line's HeldBelow and returns the count for the
// branch of documents not placed yet.
func countHeldBelow(tree []TreeDocument, overview string, held map[string]bool) int {
	at := map[string]int{}
	for id := range held {
		at[id] = 1
	}
	totals, unplaced := sumBelow(tree, overview, at)
	for i, line := range tree {
		tree[i].HeldBelow = totals[line.ID]
	}
	return unplaced
}

// countUnsettledBelow sets each tree line's UnsettledBelow: at each document,
// one where it is due a review or an update, and one for each problem with
// where it sits in the tree, added up over it and every document below it.
func countUnsettledBelow(tree []TreeDocument, overview string, due map[string]bool) {
	at := map[string]int{}
	for _, line := range tree {
		at[line.ID] = len(line.Problems)
		if due[line.ID] {
			at[line.ID]++
		}
	}
	totals, _ := sumBelow(tree, overview, at)
	for i, line := range tree {
		tree[i].UnsettledBelow = totals[line.ID]
	}
}

// sumBelow adds up at, the count at each document, over each document and
// every document below it, and returns the totals by id with the total for the
// branch of documents not placed yet. It hangs documents exactly as the pages
// draw them: from the overview first, then from each document naming no
// parent the tree holds, then whatever is left in a loop of parents, each
// document once, in the tree's order, so every count matches the branch it is
// shown on.
func sumBelow(tree []TreeDocument, overview string, at map[string]int) (map[string]int, int) {
	totals := make(map[string]int, len(tree))
	index := make(map[string]int, len(tree))
	for i, line := range tree {
		index[line.ID] = i
	}
	hangs := func(line TreeDocument) bool {
		_, found := index[line.Parent]
		return line.Parent != "" && line.Parent != line.ID && found
	}
	children := map[string][]string{}
	for _, line := range tree {
		if hangs(line) {
			children[line.Parent] = append(children[line.Parent], line.ID)
		}
	}
	drawn := map[string]bool{}
	var grow func(id string) int
	grow = func(id string) int {
		drawn[id] = true
		var under []string
		for _, child := range children[id] {
			if !drawn[child] {
				drawn[child] = true
				under = append(under, child)
			}
		}
		count := at[id]
		for _, child := range under {
			count += grow(child)
		}
		totals[id] = count
		return count
	}
	if _, found := index[overview]; overview != "" && found {
		grow(overview)
	}
	unplaced := 0
	for _, line := range tree {
		if !drawn[line.ID] && !hangs(line) {
			unplaced += grow(line.ID)
		}
	}
	for _, line := range tree {
		if !drawn[line.ID] {
			unplaced += grow(line.ID)
		}
	}
	return totals, unplaced
}
