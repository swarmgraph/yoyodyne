package report

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func TestParseEpicCommandReadsAnAddOrARemove(t *testing.T) {
	t.Parallel()
	add, err := ParseEpicCommand("yoyo epic add ep ep.1 ep.2")
	if err != nil || add.Verb != "add" || add.Epic != "ep" || len(add.Items) != 2 || !add.Names("ep.2") || add.Names("ep") {
		t.Fatalf("add = %+v, %v", add, err)
	}
	remove, err := ParseEpicCommand(`yoyo epic remove ep ep.1 --words "not needed now"`)
	if err != nil || remove.Verb != "remove" || remove.Epic != "ep" || !remove.Names("ep.1") || remove.Words != "not needed now" {
		t.Fatalf("remove = %+v, %v", remove, err)
	}
	if quoted, err := ParseEpicCommand(`yoyo epic remove ep --words 'done' ep.1`); err != nil || quoted.Words != "done" || !quoted.Names("ep.1") {
		t.Fatalf("remove with its words first = %+v, %v", quoted, err)
	}
}

func TestParseEpicCommandRefusesWhatWouldNotRun(t *testing.T) {
	t.Parallel()
	for command, want := range map[string]string{
		"":                                    "empty",
		"yoyo epic end ep":                    "must be `yoyo epic add` or `yoyo epic remove`",
		"bd update ep.1":                      "must be `yoyo epic add` or `yoyo epic remove`",
		"yoyo epic add ep":                    "names no item",
		"yoyo epic add":                       "names no epic",
		"yoyo epic remove ep ep.1":            "needs --words",
		`yoyo epic remove ep ep.1 --words ""`: "needs --words",
		"yoyo epic remove ep ep.1 --words <text>":      "placeholder",
		`yoyo epic remove ep ep.1 ep.2 --words "x"`:    "takes one item",
		`yoyo epic add ep ep.1 --words "x"`:            "does not take --words",
		`yoyo epic remove ep ep.1 --words "x`:          "quote open",
		"yoyo epic add ep ep.1\nyoyo epic add ep ep.2": "one line",
		"yoyo epic add ep ep/1":                        "not a work item identifier",
	} {
		_, err := ParseEpicCommand(command)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseEpicCommand(%q) = %v, want a refusal saying %q", command, err, want)
		}
	}
}

// A report naming an epic is refused unless its command is an add or remove
// naming that epic, it names no role, and it carries both fields.
func TestAReportCarryingAnEpicCommandIsCheckedAsItIsFiled(t *testing.T) {
	t.Parallel()
	good := Entry{Severity: SeverityNote, Message: "only the operator can take this step", Epic: "ep", EpicCommand: "yoyo epic add ep ep.1"}
	if err := good.Validate(); err != nil {
		t.Fatalf("a report with an add naming its epic is refused: %v", err)
	}
	for name, tc := range map[string]struct {
		change func(*Entry)
		want   string
	}{
		"another epic":    {func(e *Entry) { e.EpicCommand = "yoyo epic add other ep.1" }, "names epic other"},
		"no command":      {func(e *Entry) { e.EpicCommand = "" }, "epic needs epic_command"},
		"no epic":         {func(e *Entry) { e.Epic = "" }, "epic_command needs epic"},
		"addressed":       {func(e *Entry) { e.For = domain.RoleProductManager }, "addressed to no role"},
		"another command": {func(e *Entry) { e.EpicCommand = "yoyo epic end ep" }, "epic_command:"},
		"a placeholder":   {func(e *Entry) { e.EpicCommand = "yoyo epic add ep <item>" }, "placeholder"},
	} {
		entry := good
		tc.change(&entry)
		if err := entry.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want a refusal saying %q", name, err, tc.want)
		}
	}
}

// The fields travel from the block a role wrote to the filed report, and a
// filed report says what it asks of the operator; a block whose command names
// another epic is refused for that entry alone.
func TestAnEpicCommandIsFiledFromTheReportBlock(t *testing.T) {
	t.Parallel()
	reply := "Decided.\n\n" + Fence + "\n" + `{"reports":[` +
		`{"severity":"note","message":"take it out","epic":"ep","epic_command":"yoyo epic remove ep ep.1 --words \"done\""},` +
		`{"severity":"note","message":"wrong epic","epic":"ep","epic_command":"yoyo epic add other ep.1"}]}` + "\n```\n"
	_, entries, refused, err := ExtractKeeping(reply)
	if err != nil || len(entries) != 1 || len(refused) != 1 || !strings.Contains(refused[0].Why, "names epic other") {
		t.Fatalf("ExtractKeeping = %+v, %+v, %v; want the first filed and the second refused", entries, refused, err)
	}
	collected, err := Collect(entries, Attribution{Role: domain.RoleProductManager, RunID: "chat-1", ProductID: "yoyodyne", RepositoryID: "yoyodyne"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	command, asks := collected[0].AsksOperator()
	if !asks || collected[0].Epic != "ep" || command.Verb != "remove" || !command.Names("ep.1") {
		t.Fatalf("filed = %+v, asks %v %+v; want it to ask the operator for the remove", collected[0], asks, command)
	}
	if _, asks := (Report{Role: domain.RoleProductManager}).AsksOperator(); asks {
		t.Fatal("a report with no command asks the operator for one")
	}
	harness := collected[0]
	harness.Role = HarnessReporter
	if err := harness.Validate(); err == nil {
		t.Fatal("the harness may record a command for the operator as a role's ask")
	}
}
