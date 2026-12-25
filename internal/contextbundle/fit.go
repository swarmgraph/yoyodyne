package contextbundle

// Fitting an assembled product context to the provider it is sent to.
//
// AssembleProduct bounds the context by MaxProductBytes, which is one allowance
// for every provider. An endpoint can accept less than that: Codex takes at most
// 1,048,576 characters of input, role contract and turn included. When a turn
// is over its endpoint's bound with no old conversation left to drop, the
// conversation asks FitProductContext for a shorter briefing rather than
// refusing the turn. The context is read back as text because that is what a
// conversation holds: a picture carried across processes is its text alone.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// GiveWayOrder is the order the sections of a briefing give way when it does
// not fit, least current and least authoritative first. Within one kind the
// longest section goes first, so as few documents as possible are touched.
// Every section not named here never gives way: the header and its rules, the
// recorded-intent section, the work items, the docket, the lists of what was
// omitted or malformed, and any specification carrying the standing goals. The
// role contract and the turn's own evidence are outside the briefing and are
// never offered to this at all.
var GiveWayOrder = []string{
	"Shipped documentation",
	"Command help",
	"Decision record",
	"Design",
	"Architectural invariant",
	"Directory index",
	IntentHeading,
}

// FittedHeading opens the list of what a fitted briefing shortened or left out.
const FittedHeading = "## Left out of this briefing to fit the provider"

// PassHeading opens the list of the documents a recurring turn's briefing
// leaves out; see PassContext.
const PassHeading = "## Left out of what a recurring turn starts from"

// RebuildHeading opens the list of the documents a conversation rebuilt from
// its record leaves out; see RebuildContext.
const RebuildHeading = "## Left out of what a rebuilt conversation starts from"

// fitWording is what a briefing that gave way says about it: the heading of
// the list at its end, the sentence opening that list, and why a section in
// place says it is missing.
type fitWording struct {
	heading string
	lead    string
	why     string
}

var (
	providerFitWording = fitWording{
		heading: FittedHeading,
		lead:    "This briefing did not fit beside your instructions and this turn's evidence in what the provider serving this turn accepts, so the harness shortened it. Your own instructions, the standing goals, the section saying whether a brief and goals are recorded, the work items and docket, and this turn's evidence and message are carried whole. These sections gave way, in this order:",
		why:     "to fit the provider serving this turn",
	}
	passWording = fitWording{
		heading: PassHeading,
		lead:    "A recurring turn starts from your instructions, your memories, the product intent whole, the work items and docket, your previous recurring turn's account and this turn's message. The documents below are left out of it, and are there to read when the turn needs one:",
		why:     "of what a recurring turn starts from",
	}
	rebuildWording = fitWording{
		heading: RebuildHeading,
		lead:    "A conversation rebuilt from its record starts from your instructions, your memories, the product intent whole, the work items and docket, what has been said and this turn's message. The documents below are left out of it, and are there to read when the turn needs one:",
		why:     "of what a rebuilt conversation starts from",
	}
)

// minShortenedBytes is how little of a document is worth keeping rather than
// leaving the whole of it out. Below it, a fragment costs the role more reading
// than it tells it.
const minShortenedBytes = 4 << 10

// standingGoalsHeading finds the Standing goals section a goals document
// carries. A document holding it never gives way, because those goals govern
// every role's output whatever the turn is about.
var standingGoalsHeading = regexp.MustCompile(`(?mi)^#{1,6}[ \t]+Standing goals[ \t]*$`)

// briefingTrailers open the notes AssembleProduct writes straight after the
// shipped documentation, with no heading of their own. Splitting on headings
// would attach them to the last document above them, so a section is cut short
// where one begins and the note stays with the fixed part of the briefing.
var briefingTrailers = []string{omittedDocumentationLead, shippedDocumentationSizeLead, noShippedDocumentation, noShippedDocumentationNamed}

// FittedSection is one section a fitted briefing shortened or left out.
type FittedSection struct {
	// Kind is the section's entry in GiveWayOrder.
	Kind string `json:"kind"`
	// Path is the repository path of the document, empty for the command help.
	Path string `json:"path,omitempty"`
	// Bytes is the section's size in full, heading included.
	Bytes int `json:"bytes"`
	// KeptBytes is how much of the document's text is still carried; zero is a
	// section left out.
	KeptBytes int `json:"kept_bytes"`
}

// Fit is what FitProductContext made of a briefing.
type Fit struct {
	Text string
	// Fits is false where every section that may give way has and the text is
	// still past the target. Text is then the shortest briefing available.
	Fits     bool
	Sections []FittedSection
}

// briefingSegment is one consecutive run of a briefing: a section that may give
// way, or fixed text that may not.
type briefingSegment struct {
	text    string
	heading string
	kind    string
	path    string
	rank    int
	// fitted is what replaces the section once it has given way.
	fitted *FittedSection
	order  int
}

// SectionSize is one section of a briefing as it stands, for reporting what a
// briefing is made of.
type SectionSize struct {
	Heading string
	// Kind is the section's entry in GiveWayOrder, empty for one that never gives
	// way.
	Kind  string
	Bytes int
}

// BriefingSections lists a briefing's sections in the order they appear, with
// the kind each gives way as.
func BriefingSections(text string) []SectionSize {
	segments := splitBriefing(text)
	sizes := make([]SectionSize, 0, len(segments))
	for _, segment := range segments {
		heading := strings.TrimSuffix(segment.heading, "\n")
		if heading == "" {
			heading = strings.TrimSpace(firstLine(segment.text))
		}
		sizes = append(sizes, SectionSize{Heading: heading, Kind: segment.kind, Bytes: len(segment.text)})
	}
	return sizes
}

// FitProductContext shortens an assembled product context to at most target
// bytes, by letting sections give way in GiveWayOrder. A section that has to
// lose only part of itself to fit keeps its opening; one that would keep less
// than minShortenedBytes is left out whole. Each one keeps its heading, says in
// place what became of it, and is listed under FittedHeading with how to read it
// in full. A context already within the target comes back unchanged.
func FitProductContext(text string, target int) Fit {
	return fitKeeping(text, target, nil, providerFitWording)
}

// PassContext is the briefing a recurring turn starts from: the product intent
// and the directory indexes whole, and every other document — the role's own
// designs, decision records and invariants, the shipped documentation, the
// command help — left out and listed with how to read it. A recurring turn
// reads the documents it needs on demand rather than starting from all of
// them. A briefing with nothing to leave out comes back unchanged.
func PassContext(text string) Fit {
	return fitKeeping(text, 0, map[string]bool{IntentHeading: true, "Directory index": true}, passWording)
}

// RebuildContext is the briefing a conversation rebuilt from its record starts
// from: what PassContext keeps, the product intent and the directory indexes
// whole and every other document left out and listed, in the rebuild's own
// words. A rebuild replaces a provider session that held the whole picture, and
// a role reads the documents it needs on demand there exactly as a recurring
// turn does. Where target is above zero and that briefing is still past it,
// the product intent and the directory indexes give way too, in GiveWayOrder,
// and are listed with the rest; only the fixed sections and the standing goals
// never give way. A target of zero or less bounds nothing beyond leaving the
// other documents out.
func RebuildContext(text string, target int) Fit {
	kept := map[string]bool{IntentHeading: true, "Directory index": true}
	if target <= 0 {
		return fitKeeping(text, 0, kept, rebuildWording)
	}
	return giveWay(text, target, nil, func(kind string) bool { return !kept[kind] }, rebuildWording)
}

// EventPassHeading opens the list of what a pass an event of a named epic
// started is not given; see EventPassContext.
const EventPassHeading = "## Left out of a pass an epic's event started"

// eventPassLeftOut are the fixed sections a pass an event of a named epic
// started is not given: the rest of the queue and what the product ships.
var eventPassLeftOut = map[string]bool{
	"## What the product ships today": true,
	"## Beads work items":             true,
	"## Triage docket":                true,
}

// eventPassWording is what such a pass is told of the documents left out.
var eventPassWording = fitWording{
	heading: PassHeading,
	lead:    "A pass an event of a named epic started starts from your instructions, your memories, the product intent whole, your previous recurring turn's account and this turn's message, which names the epic, the event, the members it concerns and the reports that are the event. The documents below are left out of it, and are there to read when the turn needs one:",
	why:     "of what a recurring turn starts from",
}

// EventPassContext is the briefing a pass an event of a named epic started
// begins from (docs/designs/epic-mode-design.md, section 9, "What a woken
// role is sent"): what PassContext keeps, without the rest of the queue — the
// work items and the docket — and without what the product ships, its shipped
// documentation and command help, which are not listed either. A closing note
// says what was left out and how to read any of it by name.
func EventPassContext(text string) Fit {
	var kept strings.Builder
	dropping := false
	for _, segment := range splitBriefing(text) {
		heading := strings.TrimSuffix(segment.heading, "\n")
		switch {
		case eventPassLeftOut[heading]:
			dropping = true
			continue
		case segment.kind == "Shipped documentation" || segment.kind == "Command help":
			dropping = true
			continue
		case heading != "":
			dropping = false
		}
		// A note with no heading of its own belongs to the section above it.
		if dropping {
			continue
		}
		kept.WriteString(segment.text)
	}
	fit := fitKeeping(kept.String(), 0, map[string]bool{IntentHeading: true, "Directory index": true}, eventPassWording)
	fit.Text = strings.TrimRight(fit.Text, "\n") + "\n" + eventPassNote
	return fit
}

// eventPassNote closes the briefing of a pass an event of a named epic started.
const eventPassNote = "\n" + EventPassHeading + "\n\n" +
	"This pass is not given the rest of the queue — the work items and the triage docket — or what the product ships, its shipped documentation and command help. " +
	"It is about the events in this turn's message, and each of those is read by name when the pass needs it: a work item with {\"action\":\"read\",\"id\":\"beads-id\"} in your tracker block, the open queue as it stands now with {\"action\":\"survey\"}, a report with {\"action\":\"read\",\"report\":\"report-id\"}, a change a role proposed to a document with {\"action\":\"read\",\"amendment\":\"amendment-id\"}, " +
	"and any document, shipped documentation included, by naming its repository path in a repository read. Until you have read what you need, say that you have not read it rather than reasoning from what you would expect it to say.\n"

// fitKeeping lets every section give way but the kinds kept, and says so in
// wording's words.
func fitKeeping(text string, target int, kept map[string]bool, wording fitWording) Fit {
	if len(text) <= target {
		return Fit{Text: text, Fits: true}
	}
	return giveWay(text, target, kept, nil, wording)
}

// giveWay lets sections give way in GiveWayOrder until the text is within
// target, every kind but the kinds kept offered, and a kind always says gives
// way whole whether or not the text is already within target.
func giveWay(text string, target int, kept map[string]bool, always func(kind string) bool, wording fitWording) Fit {
	segments := splitBriefing(text)
	candidates := make([]int, 0, len(segments))
	for index, segment := range segments {
		if segment.kind != "" && !kept[segment.kind] {
			candidates = append(candidates, index)
		}
	}
	sort.SliceStable(candidates, func(a, b int) bool {
		first, second := segments[candidates[a]], segments[candidates[b]]
		if first.rank != second.rank {
			return first.rank < second.rank
		}
		return len(first.text) > len(second.text)
	})
	given := 0
	fit := Fit{Text: text}
	for _, index := range candidates {
		segment := &segments[index]
		whole := always != nil && always(segment.kind)
		excess := len(fit.Text) - target
		if excess <= 0 && always == nil {
			break
		}
		if excess <= 0 && !whole {
			continue
		}
		// Charged at its longest, so a section that keeps part of itself always
		// saves what it was cut for.
		overhead := len(shortenedNote(wording, len(segment.text), len(segment.text))) +
			len(renderFittedEntry(FittedSection{Kind: segment.kind, Path: segment.path, Bytes: len(segment.text), KeptBytes: len(segment.text)}))
		if given == 0 {
			overhead += len(renderFittedList(wording, nil))
		}
		keep := len(segment.text) - len(segment.heading) - excess - overhead
		if keep < minShortenedBytes || whole {
			keep = 0
		}
		given++
		segment.order = given
		segment.fitted = &FittedSection{Kind: segment.kind, Path: segment.path, Bytes: len(segment.text)}
		segment.text = renderGivenWay(wording, *segment, keep)
		fit.Text = joinBriefing(wording, segments)
	}
	fit.Sections = fittedSections(segments)
	fit.Fits = len(fit.Text) <= target
	return fit
}

// splitBriefing cuts a briefing into segments at the headings SectionHeading
// recognizes. Text before the first heading, and every section not in
// GiveWayOrder, is fixed.
func splitBriefing(text string) []briefingSegment {
	var segments []briefingSegment
	start := 0
	heading := ""
	flush := func(end int) {
		if end > start {
			segments = append(segments, classify(text[start:end], heading)...)
		}
	}
	for offset := 0; offset < len(text); {
		next := strings.IndexByte(text[offset:], '\n')
		lineEnd := len(text)
		if next >= 0 {
			lineEnd = offset + next
		}
		line := text[offset:lineEnd]
		if SectionHeading(line) {
			flush(offset)
			start, heading = offset, line
		}
		if next < 0 {
			break
		}
		offset = lineEnd + 1
	}
	flush(len(text))
	return segments
}

// classify says what one heading-delimited run of a briefing gives way as, and
// keeps any trailing note AssembleProduct wrote under it apart from it.
func classify(section, heading string) []briefingSegment {
	kind, path := sectionKind(heading)
	if kind == IntentHeading || kind == "Directory index" {
		if standingGoalsHeading.MatchString(section) {
			kind = ""
		}
	}
	if kind == "" {
		return []briefingSegment{{text: section, heading: heading}}
	}
	cut := len(section)
	for _, trailer := range briefingTrailers {
		if at := strings.Index(section, trailer); at > len(heading) && at < cut {
			cut = at
		}
	}
	segments := []briefingSegment{{text: section[:cut], heading: heading + "\n", kind: kind, path: path, rank: giveWayRank(kind)}}
	if !strings.HasPrefix(section, heading+"\n") {
		segments[0].heading = heading
	}
	if cut < len(section) {
		segments = append(segments, briefingSegment{text: section[cut:]})
	}
	return segments
}

// sectionKind reads which GiveWayOrder kind a heading opens, and the document
// it names.
func sectionKind(heading string) (kind, path string) {
	if heading == "### Command help" {
		return "Command help", ""
	}
	if rest, ok := strings.CutPrefix(heading, "### Shipped documentation: "); ok {
		return "Shipped documentation", rest
	}
	rest, ok := strings.CutPrefix(heading, "## ")
	if !ok {
		return "", ""
	}
	label, path, found := strings.Cut(rest, ": ")
	if !found || giveWayRank(label) < 0 || label == "Shipped documentation" || label == "Command help" {
		return "", ""
	}
	return label, path
}

func giveWayRank(kind string) int {
	for index, candidate := range GiveWayOrder {
		if candidate == kind {
			return index
		}
	}
	return -1
}

// renderGivenWay is a section after it has given way: its heading, the first
// keep bytes of its text cut back to a line, and a note saying what is missing.
func renderGivenWay(wording fitWording, segment briefingSegment, keep int) string {
	body := strings.TrimPrefix(segment.text, segment.heading)
	var kept string
	if keep > 0 && keep < len(body) {
		if cut := strings.LastIndexByte(body[:keep], '\n'); cut > 0 {
			kept = body[:cut+1]
		}
	}
	segment.fitted.KeptBytes = len(kept)
	if kept == "" {
		return segment.heading + leftOutNote(wording, segment.fitted.Bytes)
	}
	return segment.heading + kept + shortenedNote(wording, len(kept), segment.fitted.Bytes)
}

func leftOutNote(wording fitWording, bytes int) string {
	return fmt.Sprintf("\n[Left out %s: this section is %d bytes. The list under %q, at the end of the briefing, says how to read it.]\n",
		wording.why, bytes, strings.TrimPrefix(wording.heading, "## "))
}

func shortenedNote(wording fitWording, kept, bytes int) string {
	return fmt.Sprintf("\n[Shortened %s: only the first %d of this section's %d bytes are above. The list under %q, at the end of the briefing, says how to read it in full.]\n",
		strings.Replace(wording.why, "of what", "to fit what", 1), kept, bytes, strings.TrimPrefix(wording.heading, "## "))
}

func joinBriefing(wording fitWording, segments []briefingSegment) string {
	var joined strings.Builder
	for _, segment := range segments {
		joined.WriteString(segment.text)
	}
	return joined.String() + renderFittedList(wording, fittedSections(segments))
}

func fittedSections(segments []briefingSegment) []FittedSection {
	var given []briefingSegment
	for _, segment := range segments {
		if segment.fitted != nil {
			given = append(given, segment)
		}
	}
	sort.SliceStable(given, func(a, b int) bool { return given[a].order < given[b].order })
	sections := make([]FittedSection, 0, len(given))
	for _, segment := range given {
		sections = append(sections, *segment.fitted)
	}
	return sections
}

// renderFittedList is the account a role is given of what its briefing lost,
// with how to read each in full. Rendered for no sections, it is what the
// account costs before its entries.
func renderFittedList(wording fitWording, sections []FittedSection) string {
	var rendered strings.Builder
	rendered.WriteString("\n" + wording.heading + "\n\n")
	rendered.WriteString(wording.lead + "\n\n")
	for _, section := range sections {
		rendered.WriteString(renderFittedEntry(section))
	}
	rendered.WriteString("\nEach document named here is in the repository at the path given. To read one, name that path in a repository read, where this conversation has one: the harness returns the file, and a file longer than one read returns comes back cut with the cut said, so ask for what you need rather than reading a long document through. The command help is what the product's commands print when asked for help, and nothing here can show it to you. Until you have read what you need, say that you have not read it rather than reasoning from what you would expect it to say.\n")
	return rendered.String()
}

func renderFittedEntry(section FittedSection) string {
	name := "the command help"
	if section.Path != "" {
		name = section.Path
	}
	what := "left out"
	if section.KeptBytes > 0 {
		what = fmt.Sprintf("shortened to its first %d bytes", section.KeptBytes)
	}
	return fmt.Sprintf("- %s (%s, %d bytes): %s\n", name, strings.ToLower(section.Kind), section.Bytes, what)
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimLeft(text, "\n"), "\n")
	return line
}
