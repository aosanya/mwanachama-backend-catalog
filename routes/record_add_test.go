package routes_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

func TestNumbersAreAddedToARecordOverHTTPTakingTheSubjectAndHolderFromThePath(t *testing.T) {
	h, cm, ctx := newServer(t)
	body := `{"subject_id":"s2","holder_id":"baraka","scope_id":"c1","adds":[{"field":"attempted","amount":1},{"field":"right","amount":1}]}`
	for i := 0; i < 2; i++ {
		rec := do(t, h, http.MethodPost, "/records/s1/holders/amina/add", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body)
		}
	}
	var got catalog.Record
	rec := do(t, h, http.MethodPost, "/records/s1/holders/amina/add", body)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.SubjectID != "s1" || got.HolderID != "amina" || got.ScopeID != "c1" || got.Doc != `{"attempted":3,"right":3}` {
		t.Fatalf("got %+v", got)
	}
	if other, _ := cm.ListRecordsOfHolder(ctx, "s2", "baraka", ""); len(other) != 0 {
		t.Fatalf("the body's subject and holder were obeyed: %+v", other)
	}
}

func TestAddingOverHTTPRefusesWhatIsWrongWithA400AndChangesNothing(t *testing.T) {
	h, cm, ctx := newServer(t)
	putRecords(t, cm, catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "c1", Doc: `{"n":1,"label":"x"}`})
	for name, body := range map[string]string{
		"not a number":  `{"scope_id":"c1","adds":[{"field":"label","amount":1}]}`,
		"nothing":       `{"scope_id":"c1","adds":[]}`,
		"dotted field":  `{"scope_id":"c1","adds":[{"field":"a.b","amount":1}]}`,
		"unknown field": `{"scope_id":"c1","adds":[{"field":"n","amount":1}],"drop_all":true}`,
		"fraction":      `{"scope_id":"c1","adds":[{"field":"n","amount":1.5}]}`,
	} {
		rec := do(t, h, http.MethodPost, "/records/s1/holders/amina/add", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d: %s", name, rec.Code, rec.Body)
		}
		if name == "not a number" && !strings.Contains(rec.Body.String(), "label") {
			t.Fatalf("the refusal does not name the field: %s", rec.Body)
		}
	}
	kept, _ := cm.ListRecordsOfHolder(ctx, "s1", "amina", "c1")
	if len(kept) != 1 || kept[0].Doc != `{"n":1,"label":"x"}` {
		t.Fatalf("kept %+v", kept)
	}
}
