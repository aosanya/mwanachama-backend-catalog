package mwanachamacatalog_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

func attemptDoc(group, file string) string {
	return fmt.Sprintf(`{"topic":%q,"photos":[%q]}`, group, file)
}

func putFive(t *testing.T, cm catalog.CatalogManager, subject, holder, group string) {
	t.Helper()
	for i := 0; i < 5; i++ {
		putAll(t, cm, catalog.Record{SubjectID: subject, HolderID: holder, ScopeID: fmt.Sprintf("%s-%d", group, i), Doc: attemptDoc(group, fmt.Sprintf("%s-%s-p%d", holder, group, i))})
	}
}

func trimOf(group string, keep int) catalog.RecordTrim {
	return catalog.RecordTrim{SubjectID: "s1", HolderID: "amina", GroupPath: "topic", GroupValue: group, Keep: keep, FilePaths: []string{"photos"}}
}

func scopeIDs(t *testing.T, cm catalog.CatalogManager, subject, holder string) []string {
	t.Helper()
	records, err := cm.ListRecordsOfHolder(t.Context(), subject, holder, "")
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, r := range records {
		out = append(out, r.ScopeID)
	}
	return out
}

func TestTrimmingKeepsTheNewestNOfOneGroupAndReturnsTheDroppedFileIds(t *testing.T) {
	cm, ctx := newManager(t)
	useTickingClock(cm)
	putFive(t, cm, "s1", "amina", "add")
	got, err := cm.TrimRecordsOfHolder(ctx, trimOf("add", 2))
	if err != nil {
		t.Fatal(err)
	}
	wantFiles := []string{"amina-add-p2", "amina-add-p1", "amina-add-p0"}
	if got.Count != 3 || !reflect.DeepEqual(got.FileIDs, wantFiles) {
		t.Fatalf("got %+v, want count 3 and files %v", got, wantFiles)
	}
	if left := scopeIDs(t, cm, "s1", "amina"); !reflect.DeepEqual(left, []string{"add-3", "add-4"}) {
		t.Fatalf("left = %v, want the two newest", left)
	}
}

func TestTrimmingTouchesNeitherOtherGroupsNorOtherHoldersNorOtherSubjectsNorRecordsWithoutTheGroup(t *testing.T) {
	cm, _ := newManager(t)
	useTickingClock(cm)
	putFive(t, cm, "s1", "amina", "add")
	putFive(t, cm, "s1", "amina", "sub")
	putFive(t, cm, "s1", "amina-2", "add")
	putFive(t, cm, "s2", "amina", "add")
	putAll(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "ungrouped", Doc: `{"photos":["x"]}`})
	if _, err := cm.TrimRecordsOfHolder(t.Context(), trimOf("add", 1)); err != nil {
		t.Fatal(err)
	}
	if got := len(scopeIDs(t, cm, "s1", "amina")); got != 1+5+1 {
		t.Fatalf("holder under s1 has %d records, want 7", got)
	}
	if got := len(scopeIDs(t, cm, "s1", "amina-2")); got != 5 {
		t.Fatalf("other holder has %d records, want 5", got)
	}
	if got := len(scopeIDs(t, cm, "s2", "amina")); got != 5 {
		t.Fatalf("other subject has %d records, want 5", got)
	}
}

func TestTrimmingAGroupWithinTheWindowDeletesNothing(t *testing.T) {
	cm, ctx := newManager(t)
	useTickingClock(cm)
	putFive(t, cm, "s1", "amina", "add")
	for _, keep := range []int{5, 6, 100} {
		got, err := cm.TrimRecordsOfHolder(ctx, trimOf("add", keep))
		if err != nil || got.Count != 0 || got.FileIDs == nil || len(got.FileIDs) != 0 {
			t.Fatalf("keep %d: got %+v, %v", keep, got, err)
		}
	}
	if got := len(scopeIDs(t, cm, "s1", "amina")); got != 5 {
		t.Fatalf("%d records left, want 5", got)
	}
}

func TestTrimmingTwiceDeletesNothingTheSecondTime(t *testing.T) {
	cm, ctx := newManager(t)
	useTickingClock(cm)
	putFive(t, cm, "s1", "amina", "add")
	if _, err := cm.TrimRecordsOfHolder(ctx, trimOf("add", 2)); err != nil {
		t.Fatal(err)
	}
	again, err := cm.TrimRecordsOfHolder(ctx, trimOf("add", 2))
	if err != nil || again.Count != 0 {
		t.Fatalf("again = %+v, %v", again, err)
	}
}

func TestARecordResentLaterCountsAsNewerThanOneNeverResent(t *testing.T) {
	cm, ctx := newManager(t)
	useTickingClock(cm)
	putFive(t, cm, "s1", "amina", "add")
	putAll(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "add-0", Doc: attemptDoc("add", "amina-add-p0")})
	if _, err := cm.TrimRecordsOfHolder(ctx, trimOf("add", 1)); err != nil {
		t.Fatal(err)
	}
	if left := scopeIDs(t, cm, "s1", "amina"); !reflect.DeepEqual(left, []string{"add-0"}) {
		t.Fatalf("left = %v, want only the one resent last", left)
	}
}

func TestTheGroupValueIsMatchedExactlyAndAsText(t *testing.T) {
	cm, ctx := newManager(t)
	useTickingClock(cm)
	putAll(t, cm,
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "a", Doc: `{"topic":"add-1","level":3}`},
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "b", Doc: `{"topic":"add-10","level":3}`},
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "c", Doc: `{"topic":"add-1","level":4}`},
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "d", Doc: `{"topic":"add-1","level":3}`},
	)
	got, err := cm.TrimRecordsOfHolder(ctx, catalog.RecordTrim{SubjectID: "s1", HolderID: "amina", GroupPath: "topic", GroupValue: "add-1", Keep: 1})
	if err != nil || got.Count != 2 {
		t.Fatalf("got %+v, %v, want 2 deleted from add-1 only", got, err)
	}
	if left := scopeIDs(t, cm, "s1", "amina"); !reflect.DeepEqual(left, []string{"b", "d"}) {
		t.Fatalf("left = %v, want add-10 untouched", left)
	}
	got, err = cm.TrimRecordsOfHolder(ctx, catalog.RecordTrim{SubjectID: "s1", HolderID: "amina", GroupPath: "level", GroupValue: "3", Keep: 1})
	if err != nil || got.Count != 1 {
		t.Fatalf("got %+v, %v, want the older record at level 3 deleted", got, err)
	}
	if left := scopeIDs(t, cm, "s1", "amina"); !reflect.DeepEqual(left, []string{"d"}) {
		t.Fatalf("left = %v", left)
	}
}

func TestTrimmingRefusesWhatItCannotReadAndDeletesNothing(t *testing.T) {
	cm, ctx := newManager(t)
	useTickingClock(cm)
	putFive(t, cm, "s1", "amina", "add")
	invalid := map[string]catalog.RecordTrim{
		"keep zero":      trimOf("add", 0),
		"keep negative":  trimOf("add", -1),
		"no subject":     {HolderID: "amina", GroupPath: "topic", GroupValue: "add", Keep: 1},
		"no holder":      {SubjectID: "s1", GroupPath: "topic", GroupValue: "add", Keep: 1},
		"no group value": {SubjectID: "s1", HolderID: "amina", GroupPath: "topic", Keep: 1},
	}
	for name, trim := range invalid {
		if _, err := cm.TrimRecordsOfHolder(ctx, trim); !errors.Is(err, catalog.ErrInvalidRecord) {
			t.Fatalf("%s: err = %v, want ErrInvalidRecord", name, err)
		}
	}
	badPaths := map[string]catalog.RecordTrim{
		"group path":      {SubjectID: "s1", HolderID: "amina", GroupPath: "topic'); drop", GroupValue: "add", Keep: 1},
		"empty group":     {SubjectID: "s1", HolderID: "amina", GroupPath: "", GroupValue: "add", Keep: 1},
		"file path":       {SubjectID: "s1", HolderID: "amina", GroupPath: "topic", GroupValue: "add", Keep: 1, FilePaths: []string{"a..b"}},
		"too many fields": {SubjectID: "s1", HolderID: "amina", GroupPath: "topic", GroupValue: "add", Keep: 1, FilePaths: make([]string, 11)},
	}
	for name, trim := range badPaths {
		if _, err := cm.TrimRecordsOfHolder(ctx, trim); !errors.Is(err, catalog.ErrInvalidDocPath) {
			t.Fatalf("%s: err = %v, want ErrInvalidDocPath", name, err)
		}
	}
	if got := len(scopeIDs(t, cm, "s1", "amina")); got != 5 {
		t.Fatalf("%d records left, want 5", got)
	}
}

func TestTrimmingMoreThanOneBatchKeepsExactlyTheNewest(t *testing.T) {
	cm, ctx := newManager(t)
	useTickingClock(cm)
	for i := 0; i < 1100; i++ {
		putAll(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: fmt.Sprintf("w%04d", i), Doc: attemptDoc("add", fmt.Sprintf("p%d", i))})
	}
	got, err := cm.TrimRecordsOfHolder(ctx, trimOf("add", 3))
	if err != nil || got.Count != 1097 || len(got.FileIDs) != 1097 {
		t.Fatalf("got count %d, files %d, %v", got.Count, len(got.FileIDs), err)
	}
	if left := scopeIDs(t, cm, "s1", "amina"); !reflect.DeepEqual(left, []string{"w1097", "w1098", "w1099"}) {
		t.Fatalf("left = %v", left)
	}
}
