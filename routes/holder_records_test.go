package routes_test

import (
	"encoding/json"
	"net/http"
	"testing"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

func putRecords(t *testing.T, cm catalog.CatalogManager, records ...catalog.Record) {
	t.Helper()
	for _, r := range records {
		if _, err := cm.PutRecord(t.Context(), r); err != nil {
			t.Fatalf("PutRecord(%+v): %v", r, err)
		}
	}
}

func TestOneHoldersRecordsAreListedOverHTTPByExactHolderAndScope(t *testing.T) {
	h, cm, _ := newServer(t)
	putRecords(t, cm,
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w1", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w2", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "amina-2", ScopeID: "w1", Doc: `{}`},
	)
	rec := do(t, h, http.MethodGet, "/records/s1/holders/amina", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var all []catalog.Record
	if err := json.Unmarshal(rec.Body.Bytes(), &all); err != nil || len(all) != 2 {
		t.Fatalf("body = %s (%v)", rec.Body, err)
	}
	rec = do(t, h, http.MethodGet, "/records/s1/holders/amina?scope_id=w2", "")
	var one []catalog.Record
	if err := json.Unmarshal(rec.Body.Bytes(), &one); err != nil || len(one) != 1 || one[0].ScopeID != "w2" {
		t.Fatalf("body = %s (%v)", rec.Body, err)
	}
}

func TestOneHoldersRecordsAreErasedOverHTTPWithTheirFileIds(t *testing.T) {
	h, cm, ctx := newServer(t)
	putRecords(t, cm,
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w1", Doc: `{"photos":["f1"],"scans":["f2"]}`},
		catalog.Record{SubjectID: "s2", HolderID: "amina", ScopeID: "w2", Doc: `{"photos":["f3"]}`},
		catalog.Record{SubjectID: "s2", HolderID: "amina-2", ScopeID: "w2", Doc: `{"photos":["f4"]}`},
	)
	rec := do(t, h, http.MethodDelete, "/holders/amina/records?file_path=photos&file_path=scans", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var got catalog.ErasedRecords
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Count != 2 || len(got.FileIDs) != 3 {
		t.Fatalf("got %+v", got)
	}
	left, _ := cm.ListRecordsOfHolder(ctx, "s2", "amina-2", "")
	if len(left) != 1 {
		t.Fatalf("the other holder lost records: %d left", len(left))
	}
}

func TestErasingOverHTTPRefusesABadFilePathWithA400(t *testing.T) {
	h, cm, ctx := newServer(t)
	putRecords(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", Doc: `{}`})
	rec := do(t, h, http.MethodDelete, "/holders/amina/records?file_path=a..b", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	left, _ := cm.ListRecordsOfHolder(ctx, "s1", "amina", "")
	if len(left) != 1 {
		t.Fatalf("%d records left, want 1", len(left))
	}
}

func putAttempts(t *testing.T, cm catalog.CatalogManager, subject, holder string, count int) {
	t.Helper()
	for i := 0; i < count; i++ {
		doc := `{"topic":"add","photos":["` + holder + `-p` + string(rune('0'+i)) + `"]}`
		putRecords(t, cm, catalog.Record{SubjectID: subject, HolderID: holder, ScopeID: "a" + string(rune('0'+i)), Doc: doc})
	}
}

func TestOneHoldersRecordsAreTrimmedOverHTTPTakingTheSubjectAndHolderFromThePath(t *testing.T) {
	h, cm, ctx := newServer(t)
	cm.UseClock(func() string { return "2026-01-01T00:00:00Z" })
	putAttempts(t, cm, "s1", "amina", 4)
	putAttempts(t, cm, "s2", "amina", 4)
	putAttempts(t, cm, "s1", "baraka", 4)
	body := `{"subject_id":"s2","holder_id":"baraka","group_path":"topic","group_value":"add","keep":1,"file_paths":["photos"]}`
	rec := do(t, h, http.MethodPost, "/records/s1/holders/amina/trim", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var got catalog.ErasedRecords
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Count != 3 || len(got.FileIDs) != 3 {
		t.Fatalf("got %+v", got)
	}
	for _, c := range [][3]string{{"s1", "amina", "1"}, {"s2", "amina", "4"}, {"s1", "baraka", "4"}} {
		left, _ := cm.ListRecordsOfHolder(ctx, c[0], c[1], "")
		if want := c[2]; len(left) != int(want[0]-'0') {
			t.Fatalf("%s/%s has %d records, want %s", c[0], c[1], len(left), want)
		}
	}
}

func TestTrimmingOverHTTPRefusesABadBodyWithA400AndDeletesNothing(t *testing.T) {
	h, cm, ctx := newServer(t)
	putAttempts(t, cm, "s1", "amina", 3)
	for name, body := range map[string]string{
		"keep zero":      `{"group_path":"topic","group_value":"add","keep":0}`,
		"no keep":        `{"group_path":"topic","group_value":"add"}`,
		"bad group path": `{"group_path":"topic..x","group_value":"add","keep":1}`,
		"unknown field":  `{"group_path":"topic","group_value":"add","keep":1,"drop_all":true}`,
		"not an object":  `[1]`,
	} {
		rec := do(t, h, http.MethodPost, "/records/s1/holders/amina/trim", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d: %s", name, rec.Code, rec.Body)
		}
	}
	left, _ := cm.ListRecordsOfHolder(ctx, "s1", "amina", "")
	if len(left) != 3 {
		t.Fatalf("%d records left, want 3", len(left))
	}
}
