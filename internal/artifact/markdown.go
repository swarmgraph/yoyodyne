package artifact

import (
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The block rules here follow markdown-it 14.1.0, the library the dashboard's
// page draws a document with, as passages.go explains. Each rule keeps the
// library's name and its order, and the state it reads (where each line begins
// and ends, how far it is indented, and the indent the current block's content
// starts at) is the library's own, so a rule can be checked against the
// library line by line. Only what decides where a block begins and ends is
// kept: HTML is off on the page, so its rule is left out, and a link
// reference definition is read only where it is written on one line.

type blockToken struct {
	// kind is heading, paragraph, item, list, code, cell, quote, hr or table.
	kind    string
	nesting int
	level   int
	heading int
	content string
}

type blockState struct {
	src                                     string
	bMarks, eMarks, tShift, sCount, bsCount []int
	blkIndent, listIndent, line, lineMax    int
	parentType                              string
	level                                   int
	tokens                                  []blockToken
	references                              map[string]bool
}

func newBlockState(text string) *blockState {
	src := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	src = strings.ReplaceAll(src, "\x00", "�")
	s := &blockState{src: src, listIndent: -1, parentType: "root", references: map[string]bool{}}
	start, indent, offset, found := 0, 0, 0, false
	for pos := 0; pos < len(src); pos++ {
		ch := src[pos]
		if !found {
			if ch == ' ' || ch == '\t' {
				indent++
				if ch == '\t' {
					offset += 4 - offset%4
				} else {
					offset++
				}
				continue
			}
			found = true
		}
		if ch == '\n' || pos == len(src)-1 {
			if ch != '\n' {
				pos++
			}
			s.bMarks, s.eMarks = append(s.bMarks, start), append(s.eMarks, pos)
			s.tShift, s.sCount, s.bsCount = append(s.tShift, indent), append(s.sCount, offset), append(s.bsCount, 0)
			found, indent, offset, start = false, 0, 0, pos+1
		}
	}
	s.lineMax = len(s.bMarks)
	s.bMarks, s.eMarks = append(s.bMarks, len(src)), append(s.eMarks, len(src))
	s.tShift, s.sCount, s.bsCount = append(s.tShift, 0), append(s.sCount, 0), append(s.bsCount, 0)
	return s
}

func (s *blockState) push(kind string, nesting int) *blockToken {
	if nesting < 0 {
		s.level--
	}
	s.tokens = append(s.tokens, blockToken{kind: kind, nesting: nesting, level: s.level})
	if nesting > 0 {
		s.level++
	}
	return &s.tokens[len(s.tokens)-1]
}

func (s *blockState) at(pos int) byte {
	if pos < 0 || pos >= len(s.src) {
		return 0
	}
	return s.src[pos]
}

func isTabOrSpace(ch byte) bool { return ch == ' ' || ch == '\t' }

func (s *blockState) isEmpty(line int) bool { return s.bMarks[line]+s.tShift[line] >= s.eMarks[line] }

func (s *blockState) skipEmptyLines(from int) int {
	for ; from < s.lineMax; from++ {
		if !s.isEmpty(from) {
			break
		}
	}
	return from
}

func (s *blockState) skipSpaces(pos int) int {
	for pos < len(s.src) && isTabOrSpace(s.src[pos]) {
		pos++
	}
	return pos
}

func (s *blockState) skipChars(pos int, ch byte) int {
	for pos < len(s.src) && s.src[pos] == ch {
		pos++
	}
	return pos
}

func (s *blockState) skipSpacesBack(pos, min int) int {
	for pos > min {
		pos--
		if !isTabOrSpace(s.src[pos]) {
			return pos + 1
		}
	}
	return pos
}

func (s *blockState) skipCharsBack(pos int, ch byte, min int) int {
	for pos > min {
		pos--
		if s.src[pos] != ch {
			return pos + 1
		}
	}
	return pos
}

func (s *blockState) lineText(line int) string {
	return s.src[s.bMarks[line]+s.tShift[line] : s.eMarks[line]]
}

func (s *blockState) getLines(begin, end, indent int, keepLastLF bool) string {
	var out strings.Builder
	for line := begin; line < end; line++ {
		lineIndent, lineStart := 0, s.bMarks[line]
		first, last := lineStart, s.eMarks[line]
		if line+1 < end || keepLastLF {
			last++
		}
		if last > len(s.src) {
			last = len(s.src)
		}
	scan:
		for first < last && lineIndent < indent {
			ch := s.src[first]
			switch {
			case ch == '\t':
				lineIndent += 4 - (lineIndent+s.bsCount[line])%4
			case ch == ' ' || first-lineStart < s.tShift[line]:
				lineIndent++
			default:
				break scan
			}
			first++
		}
		if lineIndent > indent {
			out.WriteString(strings.Repeat(" ", lineIndent-indent))
		}
		out.WriteString(s.src[first:last])
	}
	return out.String()
}

type blockRule func(s *blockState, start, end int, silent bool) bool

var (
	blockRules            []blockRule
	paragraphTerminators  []blockRule
	blockquoteTerminators []blockRule
	listTerminators       []blockRule
)

func init() {
	blockRules = []blockRule{ruleTable, ruleCode, ruleFence, ruleBlockquote, ruleHr, ruleList, ruleReference, ruleHeading, ruleLheading, ruleParagraph}
	paragraphTerminators = []blockRule{ruleTable, ruleFence, ruleBlockquote, ruleHr, ruleList, ruleHeading}
	blockquoteTerminators = []blockRule{ruleFence, ruleBlockquote, ruleHr, ruleList, ruleHeading}
	listTerminators = []blockRule{ruleFence, ruleBlockquote, ruleHr}
}

func (s *blockState) terminates(rules []blockRule, line, end int) bool {
	for _, rule := range rules {
		if rule(s, line, end, true) {
			return true
		}
	}
	return false
}

func (s *blockState) tokenize(start, end int) {
	line := start
	for line < end {
		line = s.skipEmptyLines(line)
		s.line = line
		if line >= end || s.sCount[line] < s.blkIndent {
			break
		}
		for _, rule := range blockRules {
			if rule(s, line, end, false) {
				break
			}
		}
		if s.line <= line {
			s.line = line + 1
		}
		line = s.line
		if line < end && s.isEmpty(line) {
			line++
			s.line = line
		}
	}
}

func ruleCode(s *blockState, start, end int, _ bool) bool {
	if s.sCount[start]-s.blkIndent < 4 {
		return false
	}
	next, last := start+1, start+1
	for next < end {
		if s.isEmpty(next) {
			next++
			continue
		}
		if s.sCount[next]-s.blkIndent >= 4 {
			next++
			last = next
			continue
		}
		break
	}
	s.line = last
	s.push("code", 0).content = s.getLines(start, last, 4+s.blkIndent, false)
	return true
}

func ruleFence(s *blockState, start, end int, silent bool) bool {
	pos, max := s.bMarks[start]+s.tShift[start], s.eMarks[start]
	if s.sCount[start]-s.blkIndent >= 4 || pos+3 > max {
		return false
	}
	marker := s.src[pos]
	if marker != '~' && marker != '`' {
		return false
	}
	mem := pos
	pos = s.skipChars(pos, marker)
	length := pos - mem
	if length < 3 || (marker == '`' && strings.IndexByte(s.src[pos:max], '`') >= 0) {
		return false
	}
	if silent {
		return true
	}
	next, closed := start, false
	for {
		next++
		if next >= end {
			break
		}
		pos, max = s.bMarks[next]+s.tShift[next], s.eMarks[next]
		mem = pos
		if pos < max && s.sCount[next] < s.blkIndent {
			break
		}
		if s.at(pos) != marker || s.sCount[next]-s.blkIndent >= 4 {
			continue
		}
		pos = s.skipChars(pos, marker)
		if pos-mem < length {
			continue
		}
		if s.skipSpaces(pos) < max {
			continue
		}
		closed = true
		break
	}
	s.line = next
	if closed {
		s.line++
	}
	s.push("code", 0).content = s.getLines(start+1, next, s.sCount[start], true)
	return true
}

// ruleBlockquote reads a quotation as the library does: each line's quotation
// mark and the space after it are taken off for as long as the quotation lasts,
// and its content is read as blocks of its own. What is inside it is never a
// passage, but a heading inside it still takes an anchor.
func ruleBlockquote(s *blockState, start, end int, silent bool) bool {
	pos := s.bMarks[start] + s.tShift[start]
	if s.sCount[start]-s.blkIndent >= 4 || s.at(pos) != '>' {
		return false
	}
	if silent {
		return true
	}
	type saved struct{ bMark, bsCount, sCount, tShift int }
	var kept []saved
	keep := func(line int) {
		kept = append(kept, saved{s.bMarks[line], s.bsCount[line], s.sCount[line], s.tShift[line]})
	}
	oldParent, oldLineMax := s.parentType, s.lineMax
	s.parentType = "blockquote"
	lastLineEmpty := false
	line := start
	for ; line < end; line++ {
		outdented := s.sCount[line] < s.blkIndent
		pos, max := s.bMarks[line]+s.tShift[line], s.eMarks[line]
		if pos >= max {
			break
		}
		if s.src[pos] == '>' && !outdented {
			pos++
			initial, adjustTab, spaceAfterMarker := s.sCount[line]+1, false, false
			switch s.at(pos) {
			case ' ':
				pos++
				initial++
				spaceAfterMarker = true
			case '\t':
				spaceAfterMarker = true
				if (s.bsCount[line]+initial)%4 == 3 {
					pos++
					initial++
				} else {
					adjustTab = true
				}
			}
			offset := initial
			keep(line)
			s.bMarks[line] = pos
			for ; pos < max && isTabOrSpace(s.src[pos]); pos++ {
				if s.src[pos] == '\t' {
					extra := 0
					if adjustTab {
						extra = 1
					}
					offset += 4 - (offset+s.bsCount[line]+extra)%4
				} else {
					offset++
				}
			}
			lastLineEmpty = pos >= max
			s.bsCount[line] = s.sCount[line] + 1
			if spaceAfterMarker {
				s.bsCount[line]++
			}
			s.sCount[line] = offset - initial
			s.tShift[line] = pos - s.bMarks[line]
			continue
		}
		if lastLineEmpty {
			break
		}
		if s.terminates(blockquoteTerminators, line, end) {
			s.lineMax = line
			if s.blkIndent != 0 {
				keep(line)
				s.sCount[line] -= s.blkIndent
			}
			break
		}
		keep(line)
		s.sCount[line] = -1
	}
	oldIndent := s.blkIndent
	s.blkIndent = 0
	s.push("quote", 1)
	s.tokenize(start, line)
	s.push("quote", -1)
	s.lineMax, s.parentType = oldLineMax, oldParent
	for i, each := range kept {
		s.bMarks[start+i], s.bsCount[start+i], s.sCount[start+i], s.tShift[start+i] = each.bMark, each.bsCount, each.sCount, each.tShift
	}
	s.blkIndent = oldIndent
	return true
}

func ruleHr(s *blockState, start, _ int, silent bool) bool {
	pos, max := s.bMarks[start]+s.tShift[start], s.eMarks[start]
	if s.sCount[start]-s.blkIndent >= 4 || pos >= max {
		return false
	}
	marker := s.src[pos]
	if marker != '*' && marker != '-' && marker != '_' {
		return false
	}
	count := 1
	for pos++; pos < max; pos++ {
		ch := s.src[pos]
		if ch != marker && !isTabOrSpace(ch) {
			return false
		}
		if ch == marker {
			count++
		}
	}
	if count < 3 {
		return false
	}
	if !silent {
		s.line = start + 1
		s.push("hr", 0)
	}
	return true
}

func (s *blockState) skipBulletListMarker(line int) int {
	pos, max := s.bMarks[line]+s.tShift[line], s.eMarks[line]
	if pos >= max {
		return -1
	}
	if marker := s.src[pos]; marker != '*' && marker != '-' && marker != '+' {
		return -1
	}
	pos++
	if pos < max && !isTabOrSpace(s.src[pos]) {
		return -1
	}
	return pos
}

func (s *blockState) skipOrderedListMarker(line int) int {
	start, max := s.bMarks[line]+s.tShift[line], s.eMarks[line]
	pos := start
	if pos+1 >= max {
		return -1
	}
	if ch := s.src[pos]; ch < '0' || ch > '9' {
		return -1
	}
	pos++
	for {
		if pos >= max {
			return -1
		}
		ch := s.src[pos]
		pos++
		if ch >= '0' && ch <= '9' {
			if pos-start >= 10 {
				return -1
			}
			continue
		}
		if ch == ')' || ch == '.' {
			break
		}
		return -1
	}
	if pos < max && !isTabOrSpace(s.src[pos]) {
		return -1
	}
	return pos
}

func ruleList(s *blockState, start, end int, silent bool) bool {
	next := start
	if s.sCount[next]-s.blkIndent >= 4 {
		return false
	}
	if s.listIndent >= 0 && s.sCount[next]-s.listIndent >= 4 && s.sCount[next] < s.blkIndent {
		return false
	}
	terminatingParagraph := silent && s.parentType == "paragraph" && s.sCount[next] >= s.blkIndent
	ordered := false
	afterMarker := s.skipOrderedListMarker(next)
	if afterMarker >= 0 {
		ordered = true
		markerStart := s.bMarks[next] + s.tShift[next]
		if terminatingParagraph && strings.TrimLeft(s.src[markerStart:afterMarker-1], "0") != "1" {
			return false
		}
	} else if afterMarker = s.skipBulletListMarker(next); afterMarker < 0 {
		return false
	}
	if terminatingParagraph && s.skipSpaces(afterMarker) >= s.eMarks[next] {
		return false
	}
	if silent {
		return true
	}
	markerChar := s.src[afterMarker-1]
	s.push("list", 1)
	oldParent := s.parentType
	s.parentType = "list"
	for next < end {
		pos, max := afterMarker, s.eMarks[next]
		initial := s.sCount[next] + afterMarker - (s.bMarks[next] + s.tShift[next])
		offset := initial
		for pos < max {
			ch := s.src[pos]
			if ch == '\t' {
				offset += 4 - (offset+s.bsCount[next])%4
			} else if ch == ' ' {
				offset++
			} else {
				break
			}
			pos++
		}
		contentStart := pos
		indentAfterMarker := offset - initial
		if contentStart >= max || indentAfterMarker > 4 {
			indentAfterMarker = 1
		}
		s.push("item", 1)
		oldTShift, oldSCount, oldListIndent := s.tShift[next], s.sCount[next], s.listIndent
		s.listIndent, s.blkIndent = s.blkIndent, initial+indentAfterMarker
		s.tShift[next], s.sCount[next] = contentStart-s.bMarks[next], offset
		if contentStart >= max && s.isEmpty(next+1) {
			s.line = min(s.line+2, end)
		} else {
			s.tokenize(next, end)
		}
		s.blkIndent, s.listIndent = s.listIndent, oldListIndent
		s.tShift[next], s.sCount[next] = oldTShift, oldSCount
		s.push("item", -1)
		next = s.line
		if next >= end || s.sCount[next] < s.blkIndent || s.sCount[next]-s.blkIndent >= 4 || s.terminates(listTerminators, next, end) {
			break
		}
		if ordered {
			afterMarker = s.skipOrderedListMarker(next)
		} else {
			afterMarker = s.skipBulletListMarker(next)
		}
		if afterMarker < 0 || s.src[afterMarker-1] != markerChar {
			break
		}
	}
	s.push("list", -1)
	s.line, s.parentType = next, oldParent
	return true
}

// ruleReference reads a link reference definition written on one line, which
// the page draws as nothing; one carried over several lines is read as text.
func ruleReference(s *blockState, start, _ int, silent bool) bool {
	if silent || s.sCount[start]-s.blkIndent >= 4 {
		return false
	}
	line := s.lineText(start)
	if !strings.HasPrefix(line, "[") {
		return false
	}
	labelEnd := -1
	for i := 1; i < len(line); i++ {
		if line[i] == '[' {
			return false
		}
		if line[i] == ']' {
			labelEnd = i
			break
		}
		if line[i] == '\\' {
			i++
		}
	}
	if labelEnd < 0 || labelEnd+1 >= len(line) || line[labelEnd+1] != ':' {
		return false
	}
	rest := strings.TrimLeft(line[labelEnd+2:], " \t")
	destination, after, ok := linkDestination(rest)
	if !ok || destination == "" && !strings.HasPrefix(rest, "<") || !validLink(destination) {
		return false
	}
	if tail := strings.TrimLeft(after, " \t"); tail != "" {
		if len(tail) == len(after) {
			return false
		}
		if _, left, ok := linkTitle(tail); !ok || strings.TrimSpace(left) != "" {
			return false
		}
	}
	label := normalizeReference(line[1:labelEnd])
	if label == "" {
		return false
	}
	s.references[label] = true
	s.line = start + 1
	return true
}

func ruleHeading(s *blockState, start, _ int, silent bool) bool {
	pos, max := s.bMarks[start]+s.tShift[start], s.eMarks[start]
	if s.sCount[start]-s.blkIndent >= 4 || pos >= max || s.src[pos] != '#' {
		return false
	}
	level := 1
	pos++
	for pos < max && s.src[pos] == '#' && level <= 6 {
		level++
		pos++
	}
	if level > 6 || (pos < max && !isTabOrSpace(s.src[pos])) {
		return false
	}
	if silent {
		return true
	}
	max = s.skipSpacesBack(max, pos)
	if back := s.skipCharsBack(max, '#', pos); back > pos && isTabOrSpace(s.src[back-1]) {
		max = back
	}
	s.line = start + 1
	token := s.push("heading", 0)
	token.heading, token.content = level, strings.TrimSpace(s.src[pos:max])
	return true
}

func ruleLheading(s *blockState, start, end int, _ bool) bool {
	if s.sCount[start]-s.blkIndent >= 4 {
		return false
	}
	oldParent := s.parentType
	s.parentType = "paragraph"
	level, next := 0, start+1
	for ; next < end && !s.isEmpty(next); next++ {
		if s.sCount[next]-s.blkIndent > 3 {
			continue
		}
		if s.sCount[next] >= s.blkIndent {
			pos, max := s.bMarks[next]+s.tShift[next], s.eMarks[next]
			if marker := s.at(pos); pos < max && (marker == '-' || marker == '=') {
				if s.skipSpaces(s.skipChars(pos, marker)) >= max {
					level = 2
					if marker == '=' {
						level = 1
					}
					break
				}
			}
		}
		if s.sCount[next] < 0 {
			continue
		}
		if s.terminates(paragraphTerminators, next, end) {
			break
		}
	}
	s.parentType = oldParent
	if level == 0 {
		return false
	}
	content := strings.TrimSpace(s.getLines(start, next, s.blkIndent, false))
	s.line = next + 1
	token := s.push("heading", 0)
	token.heading, token.content = level, content
	return true
}

func ruleParagraph(s *blockState, start, end int, _ bool) bool {
	oldParent := s.parentType
	s.parentType = "paragraph"
	next := start + 1
	for ; next < end && !s.isEmpty(next); next++ {
		if s.sCount[next]-s.blkIndent > 3 || s.sCount[next] < 0 {
			continue
		}
		if s.terminates(paragraphTerminators, next, end) {
			break
		}
	}
	s.parentType = oldParent
	s.line = next
	s.push("paragraph", 0).content = strings.TrimSpace(s.getLines(start, next, s.blkIndent, false))
	return true
}

func ruleTable(s *blockState, start, end int, silent bool) bool {
	if start+2 > end {
		return false
	}
	next := start + 1
	if s.sCount[next] < s.blkIndent || s.sCount[next]-s.blkIndent >= 4 {
		return false
	}
	pos, max := s.bMarks[next]+s.tShift[next], s.eMarks[next]
	if pos >= max {
		return false
	}
	first := s.src[pos]
	pos++
	if first != '|' && first != '-' && first != ':' || pos >= max {
		return false
	}
	second := s.src[pos]
	pos++
	if second != '|' && second != '-' && second != ':' && !isTabOrSpace(second) || first == '-' && isTabOrSpace(second) {
		return false
	}
	for ; pos < max; pos++ {
		if ch := s.src[pos]; ch != '|' && ch != '-' && ch != ':' && !isTabOrSpace(ch) {
			return false
		}
	}
	columns := strings.Split(s.lineText(next), "|")
	aligns := 0
	for i, column := range columns {
		column = strings.TrimSpace(column)
		if column == "" {
			if i == 0 || i == len(columns)-1 {
				continue
			}
			return false
		}
		if !tableDelimiter.MatchString(column) {
			return false
		}
		aligns++
	}
	header := strings.TrimSpace(s.lineText(start))
	if !strings.Contains(header, "|") || s.sCount[start]-s.blkIndent >= 4 {
		return false
	}
	cells := tableRow(header)
	if len(cells) == 0 || len(cells) != aligns {
		return false
	}
	if silent {
		return true
	}
	oldParent := s.parentType
	s.parentType = "table"
	s.push("table", 1)
	for _, cell := range cells {
		s.push("cell", 0).content = strings.TrimSpace(cell)
	}
	for next = start + 2; next < end && s.sCount[next] >= s.blkIndent; next++ {
		if s.terminates(blockquoteTerminators, next, end) {
			break
		}
		row := strings.TrimSpace(s.lineText(next))
		if row == "" || s.sCount[next]-s.blkIndent >= 4 {
			break
		}
		for _, cell := range tableRow(row) {
			s.push("cell", 0).content = strings.TrimSpace(cell)
		}
	}
	s.push("table", -1)
	s.parentType = oldParent
	s.line = next
	return true
}

var (
	tableDelimiter = regexp.MustCompile(`^:?-+:?$`)
	imageData      = regexp.MustCompile(`^data:image/(gif|png|jpeg|webp);`)
)

// tableRow splits a table row at the bars not escaped by a backslash, without
// the empty cell outside a leading or trailing bar.
func tableRow(row string) []string {
	var cells []string
	var current strings.Builder
	escaped := false
	last := 0
	for pos := 0; pos < len(row); pos++ {
		ch := row[pos]
		if ch == '|' {
			if !escaped {
				cells = append(cells, current.String()+row[last:pos])
				current.Reset()
				last = pos + 1
			} else {
				current.WriteString(row[last : pos-1])
				last = pos
			}
		}
		escaped = ch == '\\'
	}
	cells = append(cells, current.String()+row[last:])
	if len(cells) > 0 && cells[0] == "" {
		cells = cells[1:]
	}
	if len(cells) > 0 && cells[len(cells)-1] == "" {
		cells = cells[:len(cells)-1]
	}
	return cells
}

// linkDestination reads a link's destination at the start of text, in angle
// brackets or as a run with balanced parentheses, and what follows it.
func linkDestination(text string) (string, string, bool) {
	if strings.HasPrefix(text, "<") {
		for i := 1; i < len(text); i++ {
			switch text[i] {
			case '\n', '<':
				return "", "", false
			case '>':
				return text[1:i], text[i+1:], true
			case '\\':
				i++
			}
		}
		return "", "", false
	}
	depth, i := 0, 0
	for ; i < len(text); i++ {
		ch := text[i]
		if ch == ' ' || ch < 0x20 || ch == 0x7f {
			break
		}
		if ch == '\\' && i+1 < len(text) {
			i++
			continue
		}
		if ch == '(' {
			depth++
			if depth > 32 {
				return "", "", false
			}
		}
		if ch == ')' {
			if depth == 0 {
				break
			}
			depth--
		}
	}
	if depth != 0 {
		return "", "", false
	}
	return text[:i], text[i:], true
}

// linkTitle reads a link's title in quotes or parentheses at the start of
// text, and what follows it.
func linkTitle(text string) (string, string, bool) {
	if text == "" {
		return "", "", false
	}
	closing := text[0]
	switch closing {
	case '"', '\'':
	case '(':
		closing = ')'
	default:
		return "", "", false
	}
	for i := 1; i < len(text); i++ {
		switch {
		case text[i] == '\\':
			i++
		case text[i] == closing:
			return text[1:i], text[i+1:], true
		case text[0] == '(' && text[i] == '(':
			return "", "", false
		}
	}
	return "", "", false
}

// validLink refuses the destinations the library refuses: a script, a local
// file, or data other than an image.
func validLink(destination string) bool {
	lower := strings.ToLower(strings.TrimSpace(destination))
	for _, refused := range []string{"javascript:", "vbscript:", "file:", "data:"} {
		if strings.HasPrefix(lower, refused) {
			return refused == "data:" && imageData.MatchString(lower)
		}
	}
	return true
}

func normalizeReference(label string) string {
	return strings.ToUpper(strings.ToLower(strings.Join(strings.Fields(label), " ")))
}

// inlineText is the words one block's inline text draws on the page, as the
// page's text holds them: emphasis marks, code marks and the destinations of
// links left out, escapes and entities read, and a line break inside the
// block kept as a new line.
func inlineText(src string, references map[string]bool) string {
	type piece struct {
		text              string
		marker            byte
		count, original   int
		canOpen, canClose bool
	}
	var pieces []piece
	emit := func(text string) { pieces = append(pieces, piece{text: text}) }
	for i := 0; i < len(src); {
		ch := src[i]
		switch {
		case ch == '\\' && i+1 < len(src) && isASCIIPunctuation(src[i+1]):
			emit(src[i+1 : i+2])
			i += 2
		case ch == '\\' && i+1 < len(src) && src[i+1] == '\n':
			i += 2
			for i < len(src) && isTabOrSpace(src[i]) {
				i++
			}
		case ch == '\n':
			trailing := 0
			if n := len(pieces); n > 0 && pieces[n-1].marker == 0 {
				trimmed := strings.TrimRight(pieces[n-1].text, " ")
				trailing = len(pieces[n-1].text) - len(trimmed)
				pieces[n-1].text = trimmed
			}
			if trailing < 2 {
				emit("\n")
			}
			for i++; i < len(src) && isTabOrSpace(src[i]); i++ {
			}
		case ch == '`':
			run := 0
			for i+run < len(src) && src[i+run] == '`' {
				run++
			}
			if content, after, ok := codeSpan(src, i, run); ok {
				emit(content)
				i = after
			} else {
				emit(src[i : i+run])
				i += run
			}
		case ch == '<':
			if match := autolink.FindStringSubmatch(src[i:]); match != nil && validLink(match[1]) {
				emit(match[1])
				i += len(match[0])
			} else {
				emit("<")
				i++
			}
		case ch == '!' && i+1 < len(src) && src[i+1] == '[':
			if label, after, ok := link(src, i+1, references); ok {
				emit(label)
				i = after
			} else {
				emit("!")
				i++
			}
		case ch == '[':
			if label, after, ok := link(src, i, references); ok {
				emit(inlineText(label, references))
				i = after
			} else {
				emit("[")
				i++
			}
		case ch == '&':
			if match := entity.FindString(src[i:]); match != "" {
				emit(html.UnescapeString(match))
				i += len(match)
			} else {
				emit("&")
				i++
			}
		case ch == '*' || ch == '_' || ch == '~':
			run := 0
			for i+run < len(src) && src[i+run] == ch {
				run++
			}
			before, _ := utf8.DecodeLastRuneInString(src[:i])
			if i == 0 {
				before = ' '
			}
			after, _ := utf8.DecodeRuneInString(src[i+run:])
			if i+run >= len(src) {
				after = ' '
			}
			left := !unicode.IsSpace(after) && (!isPunctuation(after) || unicode.IsSpace(before) || isPunctuation(before))
			right := !unicode.IsSpace(before) && (!isPunctuation(before) || unicode.IsSpace(after) || isPunctuation(after))
			delimiter := piece{marker: ch, count: run, original: run, canOpen: left, canClose: right}
			if ch == '_' {
				delimiter.canOpen = left && (!right || isPunctuation(before))
				delimiter.canClose = right && (!left || isPunctuation(after))
			}
			if ch == '~' && run < 2 {
				delimiter = piece{text: "~"}
			}
			pieces = append(pieces, delimiter)
			i += run
		default:
			next := i + 1
			for next < len(src) && !strings.ContainsRune("\\\n`<![&*_~", rune(src[next])) {
				next++
			}
			emit(src[i:next])
			i = next
		}
	}
	for closer := range pieces {
		for pieces[closer].marker != 0 && pieces[closer].canClose && pieces[closer].count > 0 {
			opener := -1
			for candidate := closer - 1; candidate >= 0; candidate-- {
				each := pieces[candidate]
				if each.marker != pieces[closer].marker || !each.canOpen || each.count == 0 {
					continue
				}
				if each.marker != '~' && (each.canClose || pieces[closer].canOpen) && (each.original+pieces[closer].original)%3 == 0 && (each.original%3 != 0 || pieces[closer].original%3 != 0) {
					continue
				}
				opener = candidate
				break
			}
			if opener < 0 {
				break
			}
			used := 1
			if pieces[opener].count >= 2 && pieces[closer].count >= 2 {
				used = 2
			}
			if pieces[closer].marker == '~' {
				used = min(pieces[opener].count, pieces[closer].count) / 2 * 2
				if used == 0 {
					break
				}
			}
			pieces[opener].count -= used
			pieces[closer].count -= used
			for between := opener + 1; between < closer; between++ {
				pieces[between].canOpen, pieces[between].canClose = false, false
			}
		}
	}
	var out strings.Builder
	for _, each := range pieces {
		if each.marker != 0 {
			out.WriteString(strings.Repeat(string(each.marker), each.count))
		} else {
			out.WriteString(each.text)
		}
	}
	return out.String()
}

var (
	autolink = regexp.MustCompile(`^<([a-zA-Z][a-zA-Z0-9+.\-]{1,31}:[^<>\x00-\x20]*|[a-zA-Z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*)>`)
	entity   = regexp.MustCompile(`^&(?:#[xX][0-9a-fA-F]{1,6}|#[0-9]{1,7}|[a-zA-Z][a-zA-Z0-9]{1,31});`)
)

// codeSpan reads the code span whose opening run of backticks is at start,
// and where the text after it begins.
func codeSpan(src string, start, run int) (string, int, bool) {
	for pos := start + run; pos < len(src); {
		if src[pos] != '`' {
			pos++
			continue
		}
		closing := 0
		for pos+closing < len(src) && src[pos+closing] == '`' {
			closing++
		}
		if closing == run {
			content := strings.ReplaceAll(src[start+run:pos], "\n", " ")
			if len(content) >= 2 && content[0] == ' ' && content[len(content)-1] == ' ' && strings.Trim(content, " ") != "" {
				content = content[1 : len(content)-1]
			}
			return content, pos + closing, true
		}
		pos += closing
	}
	return "", 0, false
}

// link reads the link whose label opens at start: an inline link, or a
// reference the document defines. It answers the label as written and where
// the text after the link begins.
func link(src string, start int, references map[string]bool) (string, int, bool) {
	depth, pos := 1, start+1
	for ; pos < len(src); pos++ {
		switch src[pos] {
		case '\\':
			pos++
		case '`':
			run := 0
			for pos+run < len(src) && src[pos+run] == '`' {
				run++
			}
			if _, after, ok := codeSpan(src, pos, run); ok {
				pos = after - 1
			} else {
				pos += run - 1
			}
		case '[':
			depth++
		case ']':
			depth--
		}
		if depth == 0 {
			break
		}
	}
	if depth != 0 || pos >= len(src) {
		return "", 0, false
	}
	label, after := src[start+1:pos], pos+1
	if after < len(src) && src[after] == '(' {
		rest := strings.TrimLeft(src[after+1:], " \t\n")
		if destination, tail, ok := linkDestination(rest); ok && validLink(destination) {
			trimmed := strings.TrimLeft(tail, " \t\n")
			if len(trimmed) < len(tail) {
				if _, left, ok := linkTitle(trimmed); ok {
					trimmed = strings.TrimLeft(left, " \t\n")
				}
			}
			if strings.HasPrefix(trimmed, ")") {
				return label, len(src) - len(trimmed) + 1, true
			}
		}
	}
	if len(references) == 0 {
		return "", 0, false
	}
	if after < len(src) && src[after] == '[' {
		if end := strings.IndexByte(src[after+1:], ']'); end >= 0 {
			name := src[after+1 : after+1+end]
			if name == "" {
				name = label
			}
			if references[normalizeReference(name)] {
				return label, after + end + 2, true
			}
			return "", 0, false
		}
	}
	if references[normalizeReference(label)] {
		return label, after, true
	}
	return "", 0, false
}

func isASCIIPunctuation(ch byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", ch) >= 0
}

func isPunctuation(r rune) bool {
	return r < 0x80 && isASCIIPunctuation(byte(r)) || unicode.IsPunct(r) || unicode.IsSymbol(r)
}

func isLetterOrNumber(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// scriptSpace is what the page's script counts as a space in a heading's
// words: JavaScript's whitespace, which is not quite Go's.
func scriptSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}
