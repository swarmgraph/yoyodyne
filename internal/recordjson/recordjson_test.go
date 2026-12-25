package recordjson

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

var testKind = Kind{Name: "the test record", Version: 1}

// save loads encoded into an older build's type, lets change alter it, and
// saves it back.
func save[T any](t *testing.T, kind Kind, encoded string, change func(*T)) (string, error) {
	t.Helper()
	var older T
	kept, err := kind.Load("/state/test.json", []byte(encoded), &older)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	change(&older)
	saved, err := kept.Save(older)
	return string(saved), err
}

func field(t *testing.T, saved, path string) any {
	t.Helper()
	var at any
	if err := json.Unmarshal([]byte(saved), &at); err != nil {
		t.Fatalf("the saved record is not JSON: %v\n%s", err, saved)
	}
	for _, step := range strings.Split(path, ".") {
		switch value := at.(type) {
		case map[string]any:
			at = value[step]
		case []any:
			index := int(step[0] - '0')
			if index >= len(value) {
				return nil
			}
			at = value[index]
		default:
			return nil
		}
	}
	return at
}

func TestAFieldAddedAtTheTopIsSavedBackByAnOlderType(t *testing.T) {
	type older struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	saved, err := save(t, testKind, `{"name":"a","added":{"deep":[1,2]},"count":1}`, func(o *older) { o.Count = 2 })
	if err != nil {
		t.Fatal(err)
	}
	if got := field(t, saved, "count"); got != float64(2) {
		t.Fatalf("count = %v, want the older build's change", got)
	}
	if got := field(t, saved, "added.deep.1"); got != float64(2) {
		t.Fatalf("the added field was not kept as written:\n%s", saved)
	}
}

func TestAFieldAddedInsideAMapEntryIsSavedBackByKey(t *testing.T) {
	type inner struct {
		Says string `json:"says"`
	}
	type older struct {
		Entries map[string]inner `json:"entries"`
	}
	saved, err := save(t, testKind, `{"entries":{"x":{"says":"one","added":true},"y":{"says":"two"}}}`, func(o *older) {
		o.Entries["z"] = inner{Says: "three"}
		o.Entries["x"] = inner{Says: "changed"}
	})
	if err != nil {
		t.Fatal(err)
	}
	if field(t, saved, "entries.x.added") != true || field(t, saved, "entries.x.says") != "changed" || field(t, saved, "entries.z.says") != "three" {
		t.Fatalf("the map entry did not keep its added field beside the change:\n%s", saved)
	}
}

type keyedElement struct {
	ID   string `json:"id"`
	Says string `json:"says"`
}

func (e keyedElement) RecordKey() string { return e.ID }

func TestAFieldAddedInsideAKeyedListElementFollowsItsElement(t *testing.T) {
	type older struct {
		List []keyedElement `json:"list"`
	}
	saved, err := save(t, testKind, `{"list":[{"id":"a","says":"1","added":"kept a"},{"id":"b","says":"2","added":"kept b"},{"id":"c","says":"3","added":"gone"}]}`, func(o *older) {
		// Reordered, one taken out and one added: identity still finds each.
		o.List = []keyedElement{{ID: "new", Says: "0"}, o.List[1], o.List[0]}
	})
	if err != nil {
		t.Fatal(err)
	}
	if field(t, saved, "list.1.added") != "kept b" || field(t, saved, "list.2.added") != "kept a" || field(t, saved, "list.0.added") != nil {
		t.Fatalf("the added field did not follow its element:\n%s", saved)
	}
	if strings.Contains(saved, "gone") {
		t.Fatalf("an element the older build took out came back:\n%s", saved)
	}
}

type plainElement struct {
	Says string `json:"says"`
}

func TestAFieldInsideAnUnkeyedListElementIsKeptByPositionWhileTheLengthHolds(t *testing.T) {
	type older struct {
		List []plainElement `json:"list"`
	}
	saved, err := save(t, testKind, `{"list":[{"says":"1"},{"says":"2","added":5}]}`, func(o *older) { o.List[1].Says = "two" })
	if err != nil {
		t.Fatal(err)
	}
	if field(t, saved, "list.1.added") != float64(5) || field(t, saved, "list.1.says") != "two" {
		t.Fatalf("the added field was not kept at its position:\n%s", saved)
	}
}

func TestASaveThatWouldLoseAFieldIsRefusedNamingItAndTheRecord(t *testing.T) {
	type older struct {
		List []plainElement `json:"list"`
	}
	saved, err := save(t, testKind, `{"list":[{"says":"1"},{"says":"2","added":5}]}`, func(o *older) { o.List = append(o.List, plainElement{Says: "3"}) })
	if err == nil {
		t.Fatalf("a save with no place for the added field was not refused:\n%s", saved)
	}
	for _, named := range []string{"list.[].added", "the test record", "/state/test.json"} {
		if !strings.Contains(err.Error(), named) {
			t.Errorf("the refusal does not name %q: %v", named, err)
		}
	}
	if saved != "" {
		t.Fatalf("a refused save answered something to write: %s", saved)
	}
}

func TestAListThatChangedLengthSavesWhereItsElementsCarryNothingUnknown(t *testing.T) {
	type older struct {
		List []plainElement `json:"list"`
	}
	saved, err := save(t, testKind, `{"list":[{"says":"1"}],"other":"kept"}`, func(o *older) { o.List = append(o.List, plainElement{Says: "2"}) })
	if err != nil {
		t.Fatal(err)
	}
	if field(t, saved, "other") != "kept" || field(t, saved, "list.1.says") != "2" {
		t.Fatalf("saved:\n%s", saved)
	}
}

func TestAReadThatOnlyDecidesStepsOverUnknownFieldsAndSaysSoOnce(t *testing.T) {
	var said bytes.Buffer
	notices.Lock()
	notices.to, notices.said = &said, map[string]bool{}
	notices.Unlock()
	t.Cleanup(func() {
		notices.Lock()
		notices.to = os.Stderr
		notices.Unlock()
	})
	type older struct {
		Name string `json:"name"`
	}
	for range 3 {
		var read older
		if err := testKind.Decide("/state/test.json", []byte(`{"name":"a","added":1,"more":{"x":1}}`), &read); err != nil {
			t.Fatalf("a read that only decides refused an unknown field: %v", err)
		}
		if read.Name != "a" {
			t.Fatalf("read = %+v", read)
		}
	}
	if got := strings.Count(said.String(), "\n"); got != 1 || !strings.Contains(said.String(), "added, more") {
		t.Fatalf("the notice was said %d times: %q", got, said.String())
	}
}

func TestARecordWithNoVersionReadsAsVersionOne(t *testing.T) {
	var read struct {
		Name string `json:"name"`
	}
	if err := testKind.Decide("/state/test.json", []byte(`{"name":"a"}`), &read); err != nil {
		t.Fatal(err)
	}
	if err := testKind.Decide("/state/test.json", []byte(`{"record_version":1,"name":"a"}`), &read); err != nil {
		t.Fatal(err)
	}
}

func TestARecordOfAHigherVersionIsRefusedNamingTheVersionTheRecordAndTheBuild(t *testing.T) {
	var read struct {
		Name string `json:"name"`
	}
	encoded := []byte(`{"record_version":3,"record_build":"0123456789ab","name":"a"}`)
	for _, read := range []func() error{
		func() error { return testKind.Decide("/state/test.json", encoded, &read) },
		func() error { _, err := testKind.Load("/state/test.json", encoded, &read); return err },
	} {
		err := read()
		if err == nil {
			t.Fatal("a record of a higher version was read")
		}
		for _, named := range []string{"record version 3", "/state/test.json", "the test record", "0123456789ab", "at most version 1"} {
			if !strings.Contains(err.Error(), named) {
				t.Errorf("the refusal does not name %q: %v", named, err)
			}
		}
	}
}

func TestASaveAboveVersionOneWritesItsVersion(t *testing.T) {
	type record struct {
		Name string `json:"name"`
	}
	kind := Kind{Name: "the test record", Version: 2}
	saved, err := save(t, kind, `{"name":"a"}`, func(r *record) {})
	if err != nil {
		t.Fatal(err)
	}
	if field(t, saved, VersionField) != float64(2) {
		t.Fatalf("saved:\n%s", saved)
	}
	var read record
	if err := kind.Decide("/state/test.json", []byte(saved), &read); err != nil || read.Name != "a" {
		t.Fatalf("the saved record does not read back: %v %+v", err, read)
	}
	version1, err := save(t, testKind, `{"name":"a"}`, func(r *record) {})
	if err != nil || strings.Contains(version1, VersionField) {
		t.Fatalf("a version 1 save wrote its version, which builds before this package refuse: %v\n%s", err, version1)
	}
}

func TestASaveOfARecordNotYetWrittenIsTheEncoding(t *testing.T) {
	type record struct {
		Name string `json:"name"`
	}
	kept, err := testKind.Load("/state/test.json", nil, &record{})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := kept.Save(record{Name: "a"})
	if err != nil || string(saved) != "{\n  \"name\": \"a\"\n}\n" {
		t.Fatalf("saved %q, %v", saved, err)
	}
}
