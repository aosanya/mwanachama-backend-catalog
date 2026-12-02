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
