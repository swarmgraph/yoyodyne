package dashboard

// The rules of docs/parts/dashboard-styles.md that the page files can be read
// for: a colour, a type size and a gap is one of the named ones, a label is in
// ordinary letters, and text can be read on what is behind it in both colour
// schemes. The browser tests hold what is drawn (browser/tests/state-words.spec.js).

import (
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var (
	styleComment     = regexp.MustCompile(`(?s)/\*.*?\*/`)
	styleDeclaration = regexp.MustCompile(`([\w-]+)\s*:\s*([^;{}]+);`)
	writtenColour    = regexp.MustCompile(`(?i)#[0-9a-f]{3,8}\b|\b(?:rgb|hsl)a?\([^)]*\)|\b(?:hwb|lab|lch|oklab|oklch|color|color-mix)\([^)]*\)`)
	colourWord       = regexp.MustCompile(`(?i)\b(?:white|black|gr[ae]y|silver|red|maroon|orange|yellow|gold|olive|lime|green|teal|cyan|aqua|blue|navy|purple|violet|magenta|fuchsia|pink|brown|beige|tan|crimson|coral|salmon|tomato|indigo)\b`)
	colourProperty   = regexp.MustCompile(`color|background|border|outline|shadow|fill|stroke|caret|text-decoration`)
	namedSize        = regexp.MustCompile(`^var\(--size-\d+\)$`)
	namedGap         = regexp.MustCompile(`^(?:0|var\(--gap-\d+\))$`)
)

// dashboardStyle is the style file with its comments taken out, as its names,
// which are the :root blocks at its top, and every rule after them.
func dashboardStyle(t *testing.T) (light, dark map[string]string, rules string) {
	t.Helper()
	read, err := os.ReadFile(filepath.Join("assets", "dashboard.css"))
	if err != nil {
		t.Fatal(err)
	}
	style := styleComment.ReplaceAllString(string(read), "")
	blocks := regexp.MustCompile(`(?s):root\s*\{(.*?)\}`).FindAllStringSubmatchIndex(style, -1)
	if len(blocks) != 2 {
		t.Fatalf("the style file has %d blocks of names, and light and dark make two", len(blocks))
	}
	names := func(block []int) map[string]string {
		found := map[string]string{}
		for _, each := range styleDeclaration.FindAllStringSubmatch(style[block[2]:block[3]], -1) {
			found[each[1]] = strings.TrimSpace(each[2])
		}
		return found
	}
	light, dark = names(blocks[0]), names(blocks[0])
	maps.Copy(dark, names(blocks[1]))
	return light, dark, style[:blocks[0][0]] + style[blocks[0][1]:blocks[1][0]] + style[blocks[1][1]:]
}

// styleProblems is every declaration in rules that writes a type size, a gap,
// a colour or a label's letters some other way than the named ones.
func styleProblems(rules string) []string {
	var found []string
	for _, each := range styleDeclaration.FindAllStringSubmatch(rules, -1) {
		property, value := each[1], strings.TrimSpace(each[2])
		wrong := false
		switch property {
		case "font-size":
			wrong = !namedSize.MatchString(value) && value != "inherit" && value != "var(--reading-size)"
		case "--reading-size":
			wrong = !namedSize.MatchString(value)
		case "font":
			size, _, _ := strings.Cut(value, "/")
			wrong = value != "inherit" && !namedSize.MatchString(size)
		case "gap", "row-gap", "column-gap", "grid-gap":
			wrong = slices.ContainsFunc(strings.Fields(value), func(part string) bool { return !namedGap.MatchString(part) })
		case "letter-spacing":
			wrong = value != "normal"
		case "text-transform":
			wrong = value == "uppercase"
		case "font-variant", "font-variant-caps":
			wrong = strings.Contains(value, "caps")
		}
		if writtenColour.MatchString(value) || (colourProperty.MatchString(property) && colourWord.MatchString(regexp.MustCompile(`var\([^)]*\)`).ReplaceAllString(value, ""))) {
			wrong = true
		}
		if wrong {
			found = append(found, property+": "+value)
		}
	}
	return found
}

func TestTheStyleFileWritesOnlyTheNamedColoursSizesAndGaps(t *testing.T) {
	t.Parallel()
	light, _, rules := dashboardStyle(t)
	for _, problem := range styleProblems(rules) {
		t.Errorf("the style file writes %q, which is none of the named colours, sizes, gaps or label styles in docs/parts/dashboard-styles.md", problem)
	}

	for kind, pixels := range map[string][]int{"size": {13, 14, 16, 18, 22, 30}, "gap": {2, 4, 8, 12, 16, 24}} {
		var want, named []string
		for _, each := range pixels {
			name := fmt.Sprintf("--%s-%d", kind, each)
			want = append(want, name)
			if rem, err := strconv.ParseFloat(strings.TrimSuffix(light[name], "rem"), 64); err != nil || rem*16 != float64(each) {
				t.Errorf("%s is %q, which is not %d pixels written in rem", name, light[name], each)
			}
		}
		for name := range light {
			if strings.HasPrefix(name, "--"+kind+"-") {
				named = append(named, name)
			}
		}
		slices.Sort(want)
		slices.Sort(named)
		if !slices.Equal(want, named) {
			t.Errorf("the style file names %v, and the six are %v", named, want)
		}
	}
}

// Each of these is refused, so the test above cannot pass by finding nothing.
func TestAnUnnamedColourSizeGapOrLabelStyleIsFound(t *testing.T) {
	t.Parallel()
	for _, written := range []string{
		"font-size: 0.9rem;", "font-size: 12px;", "font-size: 0.8em;", "font: 15px/1.4 serif;", "--reading-size: 1.2rem;",
		"gap: 0.5rem;", "gap: var(--gap-8) 1rem;", "column-gap: 10px;",
		"color: #fff;", "background: rgba(0, 0, 0, 0.5);", "border: 1px solid red;", "--tone: hsl(10, 50%, 50%);",
		"text-transform: uppercase;", "letter-spacing: 0.05em;",
	} {
		if found := styleProblems(".any { " + written + " }"); len(found) != 1 {
			t.Errorf("%q gave %v, and is one problem", written, found)
		}
	}
	for _, written := range []string{
		"font-size: var(--size-14);", "font: inherit;", "gap: var(--gap-4) var(--gap-16);", "gap: 0;",
		"color: var(--landed);", "border: 1px solid transparent;", "background: CanvasText;", "white-space: pre-wrap;", "text-transform: capitalize;",
	} {
		if found := styleProblems(".any { " + written + " }"); len(found) != 0 {
			t.Errorf("%q gave %v, and is allowed", written, found)
		}
	}
}

// The chart lines have eight colours of their own, and the backlog chart two
// more for more and fewer, with a faded form of some. No other page file
// writes a colour.
func TestNoPageFileWritesAColourOfItsOwn(t *testing.T) {
	t.Parallel()
	lines := []string{"#0072b2", "#e69f00", "#009e73", "#cc79a7", "#56b4e9", "#d55e00", "#999999", "#f0e442"}
	charts := map[string][]string{
		"backlog.js":  append([]string{"#1a7f37", "#cf222e"}, lines...),
		"delivery.js": lines,
	}
	outside := []string{"chart.umd.js", "markdown-it.min.js"}
	files, err := filepath.Glob(filepath.Join("assets", "*"))
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, file := range files {
		name := filepath.Base(file)
		if extension := filepath.Ext(name); (extension != ".js" && extension != ".html") || slices.Contains(outside, name) {
			continue
		}
		read++
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, colour := range writtenColour.FindAllString(string(content), -1) {
			if !slices.Contains(charts[name], solidColour(colour)) {
				t.Errorf("%s writes the colour %s, which is neither named in dashboard.css nor a chart line's own", name, colour)
			}
		}
	}
	if read < 10 {
		t.Fatalf("read %d page files, so the pages were not looked at", read)
	}
}

// solidColour is an rgb() or rgba() colour as its six digits, without how far
// it is faded; any other is as written.
func solidColour(written string) string {
	parts := regexp.MustCompile(`^rgba?\((\d+), (\d+), (\d+)`).FindStringSubmatch(written)
	if parts == nil {
		return strings.ToLower(written)
	}
	solid := "#"
	for _, part := range parts[1:] {
		value, _ := strconv.Atoi(part)
		solid += fmt.Sprintf("%02x", value)
	}
	return solid
}

// Text has a contrast of at least 4.5 to 1 on what it is drawn on, in light
// and in dark, the five colours of a state word on their papers among them.
func TestTextCanBeReadOnWhatIsBehindItInBothSchemes(t *testing.T) {
	t.Parallel()
	light, dark, rules := dashboardStyle(t)
	pairs := [][2]string{{"--paper", "--accent"}, {"--panel", "--accent"}}
	for _, text := range []string{"--ink", "--ink-soft", "--muted", "--accent-ink", "--attention", "--held", "--landed"} {
		for _, behind := range []string{"--paper", "--panel", "--panel-inset"} {
			pairs = append(pairs, [2]string{text, behind})
		}
	}
	for _, behind := range []string{"--accent-paper", "--attention-paper", "--held-paper", "--landed-paper"} {
		pairs = append(pairs, [2]string{"--ink", behind}, [2]string{"--ink-soft", behind})
	}
	tones := regexp.MustCompile(`\.tone-\w+ \{ --tone: var\((--[\w-]+)\); --tone-paper: var\((--[\w-]+)\); \}`).FindAllStringSubmatch(rules, -1)
	if len(tones) != 5 {
		t.Fatalf("the style file gives a state word %d colours, and there are five", len(tones))
	}
	for _, tone := range tones {
		pairs = append(pairs, [2]string{tone[1], tone[2]})
	}
	for scheme, names := range map[string]map[string]string{"light": light, "dark": dark} {
		for _, pair := range pairs {
			if ratio := contrastOf(t, names[pair[0]], names[pair[1]]); ratio < 4.5 {
				t.Errorf("in %s, %s on %s has a contrast of %.2f to 1, under 4.5", scheme, pair[0], pair[1], ratio)
			}
		}
	}
}

func contrastOf(t *testing.T, one, other string) float64 {
	t.Helper()
	luminance := func(colour string) float64 {
		value, err := strconv.ParseUint(strings.TrimPrefix(colour, "#"), 16, 32)
		if err != nil || len(colour) != 7 {
			t.Fatalf("the colour %q is not written as six digits", colour)
		}
		part := func(shift uint, weight float64) float64 {
			share := float64(value>>shift&0xff) / 255
			if share <= 0.03928 {
				return weight * share / 12.92
			}
			return weight * math.Pow((share+0.055)/1.055, 2.4)
		}
		return part(16, 0.2126) + part(8, 0.7152) + part(0, 0.0722)
	}
	a, b := luminance(one), luminance(other)
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}
