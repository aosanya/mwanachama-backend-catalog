package routes_test

import (
	"encoding/json"
	"net/http"
	"testing"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

func TestRecordsAreFoundOverHTTPByTestsOnTheirDocumentsAndPagedByCursor(t *testing.T) {
	h, cm, _ := newServer(t)
	putRecords(t, cm,
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w1", Doc: `{"reviewed_at":"2026-01-01T00:00:00Z"}`},
		catalog.Record{SubjectID: "s1", HolderID: "baraka", ScopeID: "w1", Doc: `{"reviewed_at":"2026-01-02T00:00:00Z"}`},
		catalog.Record{SubjectID: "s1", HolderID: "chidi", ScopeID: "w1", Doc: `{"reviewed_at":"2026-05-01T00:00:00Z"}`},
		catalog.Record{SubjectID: "s2", HolderID: "amina", ScopeID: "w1", Doc: `{"reviewed_at":"2026-01-01T00:00:00Z"}`},
	)
	body := `{"subject_id":"s2","tests":[{"path":"reviewed_at","is":"before","value":"2026-03-01T00:00:00Z"}],"limit":1}`
	rec := do(t, h, http.MethodPost, "/records/s1/find", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var first catalog.RecordPage
	if err := json.Unmarshal(rec.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if len(first.Records) != 1 || first.Records[0].SubjectID != "s1" || first.Records[0].HolderID != "amina" || first.Next == "" {
		t.Fatalf("first page = %+v", first)
	}
	next := `{"tests":[{"path":"reviewed_at","is":"before","value":"2026-03-01T00:00:00Z"}],"limit":1,"cursor":"` + first.Next + `"}`
	rec = do(t, h, http.MethodPost, "/records/s1/find", next)
	var second catalog.RecordPage
	if err := json.Unmarshal(rec.Body.Bytes(), &second); err != nil || len(second.Records) != 1 || second.Records[0].HolderID != "baraka" || second.Next != "" {
		t.Fatalf("second page = %s (%v)", rec.Body, err)
	}
}

func TestFindingOverHTTPRefusesABadBodyWithA400(t *testing.T) {
	h, cm, _ := newServer(t)
	putRecords(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", Doc: `{}`})
	for name, body := range map[string]string{
		"unknown test":  `{"tests":[{"path":"a","is":"near","value":"x"}]}`,
		"bad path":      `{"tests":[{"path":"a..b","is":"present"}]}`,
		"bad time":      `{"tests":[{"path":"a","is":"before","value":"soon"}]}`,
		"too large":     `{"limit":201}`,
		"bad cursor":    `{"cursor":"x"}`,
		"unknown field": `{"everything":true}`,
	} {
		rec := do(t, h, http.MethodPost, "/records/s1/find", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d: %s", name, rec.Code, rec.Body)
		}
	}
}
