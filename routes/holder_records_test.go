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
