package ownership

// KindRerunPassedTest is one test that failed and then passed when the check
// ran it once more, seen three times within seven days and again within the
// last seven (docs/history/designs/recoverable-and-terminal-failures.md, under
// "Nothing is hidden"). The test's name and file are the ID. It is computed
// afresh by every reading from the runs' own records of their reruns and keeps
// no record of its own: it is a reading, not a wait, and holds no work.
const KindRerunPassedTest Kind = "test-passed-on-rerun"

// rerunPassedTestRule is who moves a test that keeps passing only when it is
// run again: the development manager, because it is run reliability she
// already decides about. Admitting the fix, or asking the Lead Product Manager
// to, is inside her authority, and nothing about it is on the operator's
// closed list.
func rerunPassedTestRule(Record) (Answer, bool) {
	return owned(MoverDevelopmentManager, "have the test made to pass on its first run, or have the fix admitted", "")
}
