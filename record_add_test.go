package mwanachamacatalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
	"github.com/aosanya/mwanachama-backend-shared/spec"
)

func addOf(scope string, adds ...catalog.NumberAdd) catalog.RecordAdd {
	return catalog.RecordAdd{SubjectID: "s1", HolderID: "amina", ScopeID: scope, Adds: adds}
}

func plus(field string, amount int64) catalog.NumberAdd {
	return catalog.NumberAdd{Field: field, Amount: amount}
}

func recordDocOf(t *testing.T, r catalog.Record) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(r.Doc), &out); err != nil {
		t.Fatalf("doc %q: %v", r.Doc, err)
	}
	return out
}

func changeCount(t *testing.T, r catalog.Record) int {
	t.Helper()
	var times []string
	if err := json.Unmarshal([]byte(r.Changes), &times); err != nil {
		t.Fatalf("changes %q: %v", r.Changes, err)
	}
	return len(times)
}

func TestAddingToARecordThatDoesNotExistCreatesItWithTheAmounts(t *testing.T) {
	cm, ctx := newManager(t)
	got, err := cm.AddToRecord(ctx, addOf("c1", plus("attempted", 1), plus("right", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if d := recordDocOf(t, got); d["attempted"] != 1.0 || d["right"] != 1.0 || len(d) != 2 {
		t.Fatalf("doc = %s", got.Doc)
	}
	if got.SubjectID != "s1" || got.HolderID != "amina" || got.ScopeID != "c1" || got.ID == "" || got.CreatedAt == "" || changeCount(t, got) != 1 {
		t.Fatalf("record = %+v", got)
	}
	kept, err := cm.ListRecordsOfHolder(ctx, "s1", "amina", "c1")
	if err != nil || len(kept) != 1 || kept[0].Doc != got.Doc {
		t.Fatalf("kept = %+v (%v)", kept, err)
	}
}

func TestAddingToAnExistingRecordChangesOnlyTheNamedNumbersAndKeepsEveryOtherField(t *testing.T) {
	cm, ctx := newManager(t)
	useTickingClock(cm)
	putAll(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "c1", Doc: `{"attempted":10,"right":7,"label":"add","nested":{"n":1},"list":[1,2]}`})
	before, _ := cm.ListRecordsOfHolder(ctx, "s1", "amina", "c1")
	got, err := cm.AddToRecord(ctx, addOf("c1", plus("attempted", 1), plus("fresh", 5), plus("right", -2)))
	if err != nil {
		t.Fatal(err)
	}
	d := recordDocOf(t, got)
	if d["attempted"] != 11.0 || d["right"] != 5.0 || d["fresh"] != 5.0 || d["label"] != "add" || len(d) != 6 {
		t.Fatalf("doc = %s", got.Doc)
	}
	if !strings.Contains(got.Doc, `"nested":{"n":1}`) || !strings.Contains(got.Doc, `"list":[1,2]`) {
		t.Fatalf("doc lost its structure: %s", got.Doc)
	}
	if got.ID != before[0].ID || got.CreatedAt != before[0].CreatedAt || got.LastUpdated == before[0].LastUpdated || changeCount(t, got) != 2 {
		t.Fatalf("after = %+v, before = %+v", got, before[0])
	}
	reread, _ := cm.ListRecordsOfHolder(ctx, "s1", "amina", "c1")
	if len(reread) != 1 || reread[0].Doc != got.Doc || reread[0].Changes != got.Changes {
		t.Fatalf("stored %+v differs from answer %+v", reread, got)
	}
}

func TestAFractionalNumberIsAddedToAsItStands(t *testing.T) {
	cm, ctx := newManager(t)
	putAll(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "c1", Doc: `{"mean":1.5}`})
	got, err := cm.AddToRecord(ctx, addOf("c1", plus("mean", 2)))
	if err != nil || recordDocOf(t, got)["mean"] != 3.5 {
		t.Fatalf("got %+v (%v)", got, err)
	}
}

func TestAFieldThatIsNotANumberIsRefusedByNameAndNothingInTheCallIsApplied(t *testing.T) {
	for name, doc := range map[string]string{
		"text":    `{"ok":1,"bad":"7"}`,
		"boolean": `{"ok":1,"bad":true}`,
		"null":    `{"ok":1,"bad":null}`,
		"list":    `{"ok":1,"bad":[1]}`,
		"object":  `{"ok":1,"bad":{"n":1}}`,
	} {
		cm, ctx := newManager(t)
		putAll(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "c1", Doc: doc})
		_, err := cm.AddToRecord(ctx, addOf("c1", plus("ok", 1), plus("bad", 1)))
		if !errors.Is(err, catalog.ErrRecordFieldNotNumber) || !strings.Contains(err.Error(), "bad") {
			t.Fatalf("%s: err = %v, want ErrRecordFieldNotNumber naming bad", name, err)
		}
		kept, _ := cm.ListRecordsOfHolder(ctx, "s1", "amina", "c1")
		if len(kept) != 1 || kept[0].Doc != doc || changeCount(t, kept[0]) != 1 {
			t.Fatalf("%s: record changed to %+v", name, kept)
		}
	}
}

func TestACallThatIsMalformedIsRefusedAndWritesNothing(t *testing.T) {
	cm, ctx := newManager(t)
	tooMany := []catalog.NumberAdd{}
	for i := 0; i < 11; i++ {
		tooMany = append(tooMany, plus(fmt.Sprintf("f%d", i), 1))
	}
	for name, c := range map[string]struct {
		add  catalog.RecordAdd
		want error
	}{
		"no subject":       {catalog.RecordAdd{HolderID: "amina", Adds: []catalog.NumberAdd{plus("a", 1)}}, catalog.ErrInvalidRecord},
		"no holder":        {catalog.RecordAdd{SubjectID: "s1", Adds: []catalog.NumberAdd{plus("a", 1)}}, catalog.ErrInvalidRecord},
		"nothing to add":   {addOf("c1"), catalog.ErrInvalidRecord},
		"same field twice": {addOf("c1", plus("a", 1), plus("a", 2)), catalog.ErrInvalidRecord},
		"dotted field":     {addOf("c1", plus("a.b", 1)), catalog.ErrInvalidDocPath},
		"empty field":      {addOf("c1", plus("", 1)), catalog.ErrInvalidDocPath},
		"quote in field":   {addOf("c1", plus("a'b", 1)), catalog.ErrInvalidDocPath},
		"space in field":   {addOf("c1", plus("a b", 1)), catalog.ErrInvalidDocPath},
		"eleven fields":    {addOf("c1", tooMany...), catalog.ErrInvalidDocPath},
	} {
		if _, err := cm.AddToRecord(ctx, c.add); !errors.Is(err, c.want) {
			t.Fatalf("%s: err = %v, want %v", name, err, c.want)
		}
	}
	if kept, _ := cm.ListRecords(ctx, "s1", ""); len(kept) != 0 {
		t.Fatalf("a refused call wrote %+v", kept)
	}
}

func TestAddingUnderASecondStandingIsRefusedWhenTheHolderMayHaveOnlyOne(t *testing.T) {
	cm, ctx := newManager(t)
	if _, err := cm.PutSetting(ctx, catalog.SettingOneRecordPerHolder, "true"); err != nil {
		t.Fatal(err)
	}
	if _, err := cm.AddToRecord(ctx, addOf("c1", plus("n", 1))); err != nil {
		t.Fatal(err)
	}
	if _, err := cm.AddToRecord(ctx, addOf("c1", plus("n", 1))); err != nil {
		t.Fatalf("the same standing again: %v", err)
	}
	if _, err := cm.AddToRecord(ctx, addOf("c2", plus("n", 1))); !errors.Is(err, catalog.ErrRecordHolderSpoke) {
		t.Fatalf("second standing = %v, want ErrRecordHolderSpoke", err)
	}
}

func fileBackedManager(t *testing.T) (catalog.CatalogManager, context.Context) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "catalog.db") + "?_pragma=busy_timeout(20000)"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	s, err := catalog.LoadSpec(filepath.Join(".", "spec", "examples", "agency.catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := spec.Migrate(db, s); err != nil {
		t.Fatal(err)
	}
	cm, err := catalog.NewCatalogManager(db, s)
	if err != nil {
		t.Fatal(err)
	}
	return cm, context.Background()
}

func addInParallel(t *testing.T, cm catalog.CatalogManager, ctx context.Context, callers, each int) {
	t.Helper()
	var wg sync.WaitGroup
	failures := make(chan error, callers*each)
	for c := 0; c < callers; c++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < each; i++ {
				if _, err := cm.AddToRecord(ctx, addOf("c1", plus("attempted", 1), plus("right", 2))); err != nil {
					failures <- err
				}
			}
		}()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Fatalf("a parallel add failed: %v", err)
	}
}

func TestCallsRunningAtTheSameTimeAllCountOnARecordThatDoesNotExistYet(t *testing.T) {
	cm, ctx := fileBackedManager(t)
	addInParallel(t, cm, ctx, 12, 5)
	kept, err := cm.ListRecordsOfHolder(ctx, "s1", "amina", "c1")
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept = %+v (%v)", kept, err)
	}
	if d := recordDocOf(t, kept[0]); d["attempted"] != 60.0 || d["right"] != 120.0 {
		t.Fatalf("doc = %s, want attempted 60 and right 120", kept[0].Doc)
	}
	if changeCount(t, kept[0]) != 60 {
		t.Fatalf("changes = %s, want 60 times", kept[0].Changes)
	}
}

func TestCallsRunningAtTheSameTimeAllCountOnARecordThatExists(t *testing.T) {
	cm, ctx := fileBackedManager(t)
	putAll(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "c1", Doc: `{"attempted":100,"right":0,"label":"add"}`})
	addInParallel(t, cm, ctx, 12, 5)
	kept, _ := cm.ListRecordsOfHolder(ctx, "s1", "amina", "c1")
	if d := recordDocOf(t, kept[0]); d["attempted"] != 160.0 || d["right"] != 120.0 || d["label"] != "add" {
		t.Fatalf("doc = %s", kept[0].Doc)
	}
}
