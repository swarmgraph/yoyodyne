package dashboard

// No browser test is left marked as expected to fail. The browser test design
// (docs/designs/dashboard-browser-tests.md, under checks the page fails today)
// marks each check today's page fails with Playwright's test.fail, through the
// marks object each spec keeps beside its tests (browser/marks.js). A marked
// test passes while the page still has its problem, so a mark left behind
// hides the problem the test was written to find. The dashboard page design
// pass (docs/designs/dashboard-page-design-pass.md) is done only when no mark
// remains, so this test fails, naming the file and line, on any mark under
// browser/tests: an entry in a spec's marks object, or a direct call to
// Playwright's test.fail.

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// browserTests is the folder Playwright reads the browser tests from
// (browser/playwright.config.js).
const browserTests = "browser/tests"

var (
	// marksObject finds where a spec declares its marks object.
	marksObject = regexp.MustCompile(`\b(?:const|let|var)\s+marks\s*=\s*\{`)
	// directFail finds a call to Playwright's own expected-failure mark, on a
	// test or on a group of tests.
	directFail = regexp.MustCompile(`\btest(?:\.describe)?(?:\.serial|\.parallel)?\.fail\b`)
)

// expectedFailureMarks returns, as "file:line: text", every expected-failure
// mark in one spec's source.
func expectedFailureMarks(file, source string) []string {
	lines := strings.Split(source, "\n")
	var found []string
	report := func(index int) {
		found = append(found, file+":"+strconv.Itoa(index+1)+": "+strings.TrimSpace(lines[index]))
	}
	for index, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		if directFail.MatchString(line) {
			report(index)
		}
	}
	for _, at := range marksObject.FindAllStringIndex(source, -1) {
		open := at[1] - 1
		depth, end := 0, -1
		for i := open; i < len(source) && end < 0; i++ {
			switch source[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					end = i
				}
			}
		}
		if end < 0 {
			end = len(source)
		}
		first := strings.Count(source[:open], "\n")
		last := strings.Count(source[:end], "\n")
		if first == last {
			if strings.TrimSpace(source[open+1:end]) != "" {
				report(first)
			}
			continue
		}
		for index := first; index <= last; index++ {
			body := lines[index]
			switch index {
			case first:
				body = body[strings.Index(body, "{")+1:]
			case last:
				body = body[:strings.LastIndex(body, "}")]
			}
			body = strings.TrimSpace(body)
			if body == "" || strings.HasPrefix(body, "//") {
				continue
			}
			report(index)
		}
	}
	return found
}

func TestNoBrowserTestIsMarkedAsExpectedToFail(t *testing.T) {
	t.Parallel()
	specs := 0
	var found []string
	err := filepath.WalkDir(browserTests, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(path) != ".js" {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		specs++
		found = append(found, expectedFailureMarks(filepath.ToSlash(filepath.Join("internal/dashboard", path)), string(source))...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if specs == 0 {
		t.Fatalf("no browser test found under %s, so nothing was checked", browserTests)
	}
	if len(found) > 0 {
		t.Errorf("browser tests still marked as expected to fail; remove each mark whose test now passes:\n%s", strings.Join(found, "\n"))
	}
}

func TestExpectedFailureMarksAreFoundWithTheirFileAndLine(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{
			name:   "an empty marks object",
			source: "// header\nconst marks = {};\nmarksNameTests(marks, names);\n",
		},
		{
			name:   "an empty marks object over two lines",
			source: "const marks = {\n};\n",
		},
		{
			name:   "an entry in the marks object",
			source: "const x = 1;\nconst marks = {\n  // why\n  \"the page\": { reason: designPass },\n};\n",
			want:   []string{"spec.js:4: \"the page\": { reason: designPass },"},
		},
		{
			name:   "an entry on the line the marks object opens",
			source: "const marks = { \"the page\": { reason: \"r\" } };\n",
			want:   []string{"spec.js:1: const marks = { \"the page\": { reason: \"r\" } };"},
		},
		{
			name:   "a direct call to test.fail",
			source: "test(\"x\", async () => {\n  test.fail(true, \"why\");\n});\n",
			want:   []string{"spec.js:2: test.fail(true, \"why\");"},
		},
		{
			name:   "a group marked to fail",
			source: "test.describe.fail(\"group\", () => {});\n",
			want:   []string{"spec.js:1: test.describe.fail(\"group\", () => {});"},
		},
		{
			name:   "test.fail named in a comment",
			source: "// marked with test.fail while the page fails it\ntest(\"x\", () => {});\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := expectedFailureMarks("spec.js", tc.source)
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("marks found:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}
