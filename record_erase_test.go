package mwanachamacatalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

const photoDoc = `{"photos":["f1","f2"],"answer":"12","nested":{"files":["f3","f1"]}}`

func TestErasingAHolderDeletesTheirRecordsAcrossSubjectsAndLeavesEveryoneElses(t *testing.T) {
	cm, ctx := newManager(t)
	putAll(t, cm,
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w1", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w2", Doc: `{}`},
		catalog.Record{SubjectID: "s2", HolderID: "amina", ScopeID: "", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "amina-2", ScopeID: "w1", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "ami", ScopeID: "w1", Doc: `{}`},
		catalog.Record{SubjectID: "s2", HolderID: "baraka", ScopeID: "w1", Doc: `{}`},
	)
	got, err := cm.EraseRecordsOfHolder(ctx, "amina")
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != 3 {
		t.Fatalf("count = %d, want 3", got.Count)
	}
	for _, subject := range []string{"s1", "s2"} {
		left, err := cm.ListRecords(ctx, subject, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range left {
			if r.HolderID == "amina" {
				t.Fatalf("a record of the erased holder survived: %+v", r)
			}
		}
	}
	others := 0
	for _, subject := range []string{"s1", "s2"} {
		left, _ := cm.ListRecords(ctx, subject, "")
		others += len(left)
	}
	if others != 3 {
		t.Fatalf("%d records of other holders left, want 3", others)
	}
}

func TestAnErasedRecordLeavesNothingBehindToResurrect(t *testing.T) {
	cm, ctx := newManager(t)
	first, err := cm.PutRecord(ctx, catalog.Record{SubjectID: "s1", HolderID: "amina", Doc: `{"a":1}`})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cm.EraseRecordsOfHolder(ctx, "amina"); err != nil {
		t.Fatal(err)
	}
	again, err := cm.PutRecord(ctx, catalog.Record{SubjectID: "s1", HolderID: "amina", Doc: `{"a":2}`})
	if err != nil {
		t.Fatal(err)
	}
	var changes []string
	if err := json.Unmarshal([]byte(again.Changes), &changes); err != nil || len(changes) != 1 {
		t.Fatalf("changes = %q (%v), want one entry for a fresh record", again.Changes, err)
	}
	if again.ID == first.ID {
		t.Fatalf("the erased record came back under its own id %s", first.ID)
	}
}

func TestErasingReturnsTheFileIdsFoundAtTheNamedPathsOnce(t *testing.T) {
	cm, ctx := newManager(t)
	useTickingClock(cm)
	putAll(t, cm,
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w1", Doc: photoDoc},
		catalog.Record{SubjectID: "s2", HolderID: "amina", ScopeID: "w2", Doc: `{"photos":["f4"],"answer":["not","files"]}`},
		catalog.Record{SubjectID: "s2", HolderID: "amina", ScopeID: "w3", Doc: `{"photos":"f5","other":["f6"]}`},
		catalog.Record{SubjectID: "s2", HolderID: "baraka", ScopeID: "w1", Doc: `{"photos":["keep-me"]}`},
	)
	got, err := cm.EraseRecordsOfHolder(ctx, "amina", "photos", "nested.files", "missing.path")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"f1", "f2", "f3", "f4"}
	if got.Count != 3 || !reflect.DeepEqual(got.FileIDs, want) {
		t.Fatalf("got %+v, want count 3 and files %v", got, want)
	}
}

func TestErasingWithNoFilePathReturnsNoFileIds(t *testing.T) {
	cm, ctx := newManager(t)
	putAll(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", Doc: photoDoc})
	got, err := cm.EraseRecordsOfHolder(ctx, "amina")
	if err != nil || got.Count != 1 || got.FileIDs == nil || len(got.FileIDs) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestErasingAHolderWithNoRecordsIsACountOfZero(t *testing.T) {
	cm, ctx := newManager(t)
	got, err := cm.EraseRecordsOfHolder(ctx, "nobody", "photos")
	if err != nil || got.Count != 0 || got.FileIDs == nil || len(got.FileIDs) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestErasingRefusesAnEmptyHolderAndDeletesNothing(t *testing.T) {
	cm, ctx := newManager(t)
	putAll(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", Doc: `{}`})
	if _, err := cm.EraseRecordsOfHolder(ctx, ""); !errors.Is(err, catalog.ErrInvalidRecord) {
		t.Fatalf("err = %v, want ErrInvalidRecord", err)
	}
	left, _ := cm.ListRecords(ctx, "s1", "")
	if len(left) != 1 {
		t.Fatalf("%d records left, want 1", len(left))
	}
}

func TestErasingRefusesABadFilePathAndDeletesNothing(t *testing.T) {
	cm, ctx := newManager(t)
	putAll(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", Doc: photoDoc})
	tooMany := make([]string, 11)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("p%d", i)
	}
	for _, paths := range [][]string{{"photos'; drop"}, {"a..b"}, {""}, tooMany} {
		if _, err := cm.EraseRecordsOfHolder(ctx, "amina", paths...); !errors.Is(err, catalog.ErrInvalidDocPath) {
			t.Fatalf("paths %v: err = %v, want ErrInvalidDocPath", paths, err)
		}
	}
	left, _ := cm.ListRecords(ctx, "s1", "")
	if len(left) != 1 {
		t.Fatalf("%d records left, want 1", len(left))
	}
}

func TestErasingAHolderWithMoreRecordsThanOneBatchDeletesThemAll(t *testing.T) {
	cm, ctx := newManager(t)
	for i := 0; i < 1100; i++ {
		doc := fmt.Sprintf(`{"photos":["p%d"]}`, i)
		if _, err := cm.PutRecord(context.Background(), catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: fmt.Sprintf("w%04d", i), Doc: doc}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := cm.EraseRecordsOfHolder(ctx, "amina", "photos")
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != 1100 || len(got.FileIDs) != 1100 {
		t.Fatalf("count = %d, files = %d, want 1100 each", got.Count, len(got.FileIDs))
	}
	left, _ := cm.ListRecordsOfHolder(ctx, "s1", "amina", "")
	if len(left) != 0 {
		t.Fatalf("%d records left", len(left))
	}
}
