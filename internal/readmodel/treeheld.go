package readmodel

import "fmt"

// How many documents held until epic mode ends sit at each document in the
// tree and below it (docs/designs/documents-pass.md, decisions 16 and 17),
// how much is unsettled there (docs/designs/document-tree-as-the-
// specification.md, section 7), and how many documents sit directly under
// each one. The read model works these counts out and the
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

// countUnsettledBelow sets each tree line's Unsettled: one where the document
// is due a review or an update, one for each problem with where it sits in the
// tree, and one for each edit with no outcome yet. UnsettledBelow is that added
// up over it and every document below it.
func countUnsettledBelow(tree []TreeDocument, overview string, due map[string]bool) {
	at := map[string]int{}
	for _, line := range tree {
		at[line.ID] = len(line.Problems) + len(line.OpenEdits)
		if due[line.ID] {
			at[line.ID]++
		}
	}
	totals, _ := sumBelow(tree, overview, at)
	for i, line := range tree {
		tree[i].Unsettled, tree[i].UnsettledBelow = at[line.ID], totals[line.ID]
	}
}

// countDirectlyUnder says on each tree line how many documents sit directly
// under it, and returns the words for the branch of documents not placed yet.
func countDirectlyUnder(tree []TreeDocument, overview string) string {
	under, unplaced := hangTree(tree, overview)
	for i, line := range tree {
		tree[i].DirectlyUnder = len(under[line.ID])
		tree[i].DirectlyUnderSays = directlyUnderSays(len(under[line.ID]))
	}
	return directlyUnderSays(len(unplaced))
}

// directlyUnderSays is a count of documents directly under another in the
// words every page shows, and nothing where there is none.
func directlyUnderSays(count int) string {
	switch count {
	case 0:
		return ""
	case 1:
		return "1 document directly under it"
	}
	return fmt.Sprintf("%d documents directly under it", count)
}

// sumBelow adds up at, the count at each document, over each document and
// every document below it, and returns the totals by id with the total for the
// branch of documents not placed yet.
func sumBelow(tree []TreeDocument, overview string, at map[string]int) (map[string]int, int) {
	totals := make(map[string]int, len(tree))
	under, loose := hangTree(tree, overview)
	var add func(id string) int
	add = func(id string) int {
		count := at[id]
		for _, child := range under[id] {
			count += add(child)
		}
		totals[id] = count
		return count
	}
	for _, line := range tree {
		if line.ID == overview {
			add(overview)
		}
	}
	unplaced := 0
	for _, id := range loose {
		unplaced += add(id)
	}
	return totals, unplaced
}

// hangTree is the documents directly under each one, by id, and those at the
// top of the branch of documents not placed yet. It hangs documents exactly as
// the pages draw them: from the overview first, then from each document naming
// no parent the tree holds, then whatever is left in a loop of parents, each
// document once, in the tree's order, so every count matches the branch it is
// shown on.
func hangTree(tree []TreeDocument, overview string) (map[string][]string, []string) {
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
	under := map[string][]string{}
	var grow func(id string)
	grow = func(id string) {
		drawn[id] = true
		for _, child := range children[id] {
			if !drawn[child] {
				drawn[child] = true
				under[id] = append(under[id], child)
			}
		}
		for _, child := range under[id] {
			grow(child)
		}
	}
	if _, found := index[overview]; overview != "" && found {
		grow(overview)
	}
	var unplaced []string
	for _, line := range tree {
		if !drawn[line.ID] && !hangs(line) {
			unplaced = append(unplaced, line.ID)
			grow(line.ID)
		}
	}
	for _, line := range tree {
		if !drawn[line.ID] {
			unplaced = append(unplaced, line.ID)
			grow(line.ID)
		}
	}
	return under, unplaced
}
