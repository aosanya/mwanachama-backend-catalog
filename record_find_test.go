package mwanachamacatalog_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

const cutoff = "2026-03-01T00:00:00Z"

func landed(holder, scope, reviewed, sent string) catalog.Record {
	doc := fmt.Sprintf(`{"photos":["%s-%s"],"sent":{"at":%q}`, holder, scope, sent)
	if reviewed != "" {
		doc += fmt.Sprintf(`,"reviewed_at":%q`, reviewed)
	}
	return catalog.Record{SubjectID: "work", HolderID: holder, ScopeID: scope, Doc: doc + "}"}
}

func seedWork(t *testing.T, cm catalog.CatalogManager) {
	t.Helper()
	putAll(t, cm,
		landed("amina", "w1", "2026-01-10T08:00:00Z", "2026-01-09T08:00:00Z"),
		landed("amina", "w2", "", "2026-01-20T08:00:00Z"),
		landed("baraka", "w1", "2026-03-05T08:00:00Z", "2026-03-04T08:00:00Z"),
		landed("baraka", "w2", "2026-02-27T08:00:00Z", "2026-02-26T08:00:00Z"),
		landed("chidi", "w1", "", "2026-03-02T08:00:00Z"),
		catalog.Record{SubjectID: "other", HolderID: "amina", ScopeID: "w1", Doc: `{"reviewed_at":"2026-01-01T00:00:00Z"}`},
	)
}

func found(t *testing.T, cm catalog.CatalogManager, find catalog.RecordFind) catalog.RecordPage {
	t.Helper()
	if find.SubjectID == "" {
		find.SubjectID = "work"
	}
	page, err := cm.FindRecords(t.Context(), find)
	if err != nil {
		t.Fatalf("FindRecords(%+v): %v", find, err)
	}
	return page
}

func wantScopes(t *testing.T, page catalog.RecordPage, want ...string) {
	t.Helper()
	got := scopesOf(page.Records)
	if len(want) == 0 && len(got) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("found %v, want %v", got, want)
	}
}

func is(path, kind, value string) catalog.DocTest {
	return catalog.DocTest{Path: path, Is: kind, Value: value}
}

func TestRecordsWhoseFieldIsBeforeATimeAreFoundAcrossHoldersInHolderThenScopeOrder(t *testing.T) {
	cm, _ := newManager(t)
	seedWork(t, cm)
	page := found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("reviewed_at", "before", cutoff)}})
	wantScopes(t, page, "amina/w1", "baraka/w2")
	if page.Next != "" {
		t.Fatalf("next = %q on a page that holds everything", page.Next)
	}
	if page.Records[0].Doc == "" || page.Records[0].Changes == "" || page.Records[0].ID == "" {
		t.Fatalf("a found record lacks its stored values: %+v", page.Records[0])
	}
}

func TestRecordsWhoseFieldIsAfterATimeAreFoundAndTheBoundaryItselfIsNeitherBeforeNorAfter(t *testing.T) {
	cm, _ := newManager(t)
	seedWork(t, cm)
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("reviewed_at", "after", cutoff)}}), "baraka/w1")
	edge := "2026-02-27T08:00:00Z"
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("reviewed_at", "before", edge)}}), "amina/w1")
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("reviewed_at", "after", edge)}}), "baraka/w1")
}

func TestATimeGivenWithAnOffsetIsComparedAsTheInstantItNames(t *testing.T) {
	cm, _ := newManager(t)
	seedWork(t, cm)
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("reviewed_at", "before", "2026-02-27T09:00:00+01:00")}}), "amina/w1")
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("reviewed_at", "before", "2026-02-27T09:00:01+01:00")}}), "amina/w1", "baraka/w2")
}

func TestAValueThatIsNotATimeInTheCataloguesFormNeverMatchesBeforeOrAfter(t *testing.T) {
	cm, _ := newManager(t)
	putAll(t, cm,
		catalog.Record{SubjectID: "work", HolderID: "a", ScopeID: "1", Doc: `{"at":"2026-01-01T00:00:00Z"}`},
		catalog.Record{SubjectID: "work", HolderID: "b", ScopeID: "1", Doc: `{"at":"2026-01-01"}`},
		catalog.Record{SubjectID: "work", HolderID: "c", ScopeID: "1", Doc: `{"at":"2026-01-01T00:00:00.5Z"}`},
		catalog.Record{SubjectID: "work", HolderID: "d", ScopeID: "1", Doc: `{"at":"2026-01-01T01:00:00+01:00"}`},
		catalog.Record{SubjectID: "work", HolderID: "e", ScopeID: "1", Doc: `{"at":20260101}`},
		catalog.Record{SubjectID: "work", HolderID: "f", ScopeID: "1", Doc: `{"at":"yesterday"}`},
	)
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("at", "before", cutoff)}}), "a/1")
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("at", "after", "2025-01-01T00:00:00Z")}}), "a/1")
}

func TestATestOnANestedPathReadsInsideTheDocument(t *testing.T) {
	cm, _ := newManager(t)
	seedWork(t, cm)
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("sent.at", "after", "2026-03-01T00:00:00Z")}}), "baraka/w1", "chidi/w1")
}

func TestEqualsMatchesTheValueAsTextAndNumbersMatchTheirDigits(t *testing.T) {
	cm, _ := newManager(t)
	putAll(t, cm,
		catalog.Record{SubjectID: "work", HolderID: "a", ScopeID: "1", Doc: `{"kind":"add","level":3}`},
		catalog.Record{SubjectID: "work", HolderID: "b", ScopeID: "1", Doc: `{"kind":"sub","level":3}`},
		catalog.Record{SubjectID: "work", HolderID: "c", ScopeID: "1", Doc: `{"kind":"add","level":4}`},
	)
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("kind", "equals", "add")}}), "a/1", "c/1")
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("level", "equals", "3"), is("kind", "equals", "add")}}), "a/1")
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("kind", "equals", "add' OR '1'='1")}}))
}

func TestEveryTestMustHoldAndBeforeCombinesWithEqualsAndPresence(t *testing.T) {
	cm, _ := newManager(t)
	seedWork(t, cm)
	reviewedDue := []catalog.DocTest{is("photos", "present", ""), is("reviewed_at", "before", cutoff)}
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: reviewedDue}), "amina/w1", "baraka/w2")
	unreviewedDue := []catalog.DocTest{is("photos", "present", ""), is("reviewed_at", "absent", ""), is("sent.at", "before", cutoff)}
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: unreviewedDue}), "amina/w2")
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: append(reviewedDue, is("photos", "equals", `["amina-w1"]`))}), "amina/w1")
}

func TestPresentMeansHoldingSomethingSoNullEmptyTextEmptyListAndEmptyObjectAreAbsent(t *testing.T) {
	cm, _ := newManager(t)
	putAll(t, cm,
		catalog.Record{SubjectID: "work", HolderID: "a", ScopeID: "1", Doc: `{"f":["x"]}`},
		catalog.Record{SubjectID: "work", HolderID: "b", ScopeID: "1", Doc: `{"f":[]}`},
		catalog.Record{SubjectID: "work", HolderID: "c", ScopeID: "1", Doc: `{"f":null}`},
		catalog.Record{SubjectID: "work", HolderID: "d", ScopeID: "1", Doc: `{"f":""}`},
		catalog.Record{SubjectID: "work", HolderID: "e", ScopeID: "1", Doc: `{"f":{}}`},
		catalog.Record{SubjectID: "work", HolderID: "f", ScopeID: "1", Doc: `{}`},
		catalog.Record{SubjectID: "work", HolderID: "g", ScopeID: "1", Doc: `{"f":0}`},
		catalog.Record{SubjectID: "work", HolderID: "h", ScopeID: "1", Doc: `{"f":false}`},
		catalog.Record{SubjectID: "work", HolderID: "i", ScopeID: "1", Doc: `{"f":"t"}`},
	)
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("f", "present", "")}}), "a/1", "g/1", "h/1", "i/1")
	wantScopes(t, found(t, cm, catalog.RecordFind{Tests: []catalog.DocTest{is("f", "absent", "")}}), "b/1", "c/1", "d/1", "e/1", "f/1")
}

func TestNoTestsListsEveryRecordOfTheSubjectAndNeverAnotherSubjects(t *testing.T) {
	cm, _ := newManager(t)
	seedWork(t, cm)
	wantScopes(t, found(t, cm, catalog.RecordFind{}), "amina/w1", "amina/w2", "baraka/w1", "baraka/w2", "chidi/w1")
	wantScopes(t, found(t, cm, catalog.RecordFind{SubjectID: "nobody"}))
}

func pageThrough(t *testing.T, cm catalog.CatalogManager, find catalog.RecordFind) [][]string {
	t.Helper()
	var pages [][]string
	for i := 0; i < 50; i++ {
		page := found(t, cm, find)
		pages = append(pages, scopesOf(page.Records))
		if page.Next == "" {
			return pages
		}
		find.Cursor = page.Next
	}
	t.Fatal("paging never ended")
	return nil
}

func TestPagingWalksEveryMatchOnceInOrderAndTheLastPageHasNoCursor(t *testing.T) {
	cm, _ := newManager(t)
	for i := 0; i < 7; i++ {
		putAll(t, cm, catalog.Record{SubjectID: "work", HolderID: fmt.Sprintf("h%d", i/2), ScopeID: fmt.Sprintf("s%d", i%2), Doc: `{"n":1}`})
	}
	want := [][]string{{"h0/s0", "h0/s1", "h1/s0"}, {"h1/s1", "h2/s0", "h2/s1"}, {"h3/s0"}}
	if got := pageThrough(t, cm, catalog.RecordFind{Limit: 3}); !reflect.DeepEqual(got, want) {
		t.Fatalf("pages = %v, want %v", got, want)
	}
	if got := pageThrough(t, cm, catalog.RecordFind{Limit: 7}); len(got) != 1 || len(got[0]) != 7 {
		t.Fatalf("a page exactly as long as the matches = %v, want one page of 7", got)
	}
}

func TestACursorIsNotShakenByRecordsChangingBetweenPages(t *testing.T) {
	cm, _ := newManager(t)
	for _, h := range []string{"b", "c", "d", "e"} {
		putAll(t, cm, catalog.Record{SubjectID: "work", HolderID: h, ScopeID: "1", Doc: `{"n":1}`})
	}
	first := found(t, cm, catalog.RecordFind{Limit: 2})
	putAll(t, cm, catalog.Record{SubjectID: "work", HolderID: "a", ScopeID: "1", Doc: `{"n":1}`})
	if _, err := cm.EraseRecordsOfHolder(t.Context(), "b"); err != nil {
		t.Fatal(err)
	}
	wantScopes(t, found(t, cm, catalog.RecordFind{Limit: 2, Cursor: first.Next}), "d/1", "e/1")
}

func TestThePageSizeDefaultsToAHundredAndIsRefusedAboveTwoHundred(t *testing.T) {
	cm, ctx := newManager(t)
	for i := 0; i < 105; i++ {
		putAll(t, cm, catalog.Record{SubjectID: "work", HolderID: fmt.Sprintf("h%03d", i), Doc: `{}`})
	}
	page := found(t, cm, catalog.RecordFind{})
	if len(page.Records) != 100 || page.Next == "" {
		t.Fatalf("default page = %d records, next %q", len(page.Records), page.Next)
	}
	if page := found(t, cm, catalog.RecordFind{Limit: 200}); len(page.Records) != 105 || page.Next != "" {
		t.Fatalf("limit 200 = %d records, next %q", len(page.Records), page.Next)
	}
	for _, limit := range []int{201, -1} {
		if _, err := cm.FindRecords(ctx, catalog.RecordFind{SubjectID: "work", Limit: limit}); !errors.Is(err, catalog.ErrInvalidRecord) {
			t.Fatalf("limit %d: err = %v, want ErrInvalidRecord", limit, err)
		}
	}
}

func TestAFindThatIsMalformedIsRefused(t *testing.T) {
	cm, ctx := newManager(t)
	seedWork(t, cm)
	many := make([]catalog.DocTest, 11)
	for i := range many {
		many[i] = is("a", "present", "")
	}
	for name, c := range map[string]struct {
		find catalog.RecordFind
		want error
	}{
		"no subject":         {catalog.RecordFind{}, catalog.ErrInvalidRecord},
		"unknown test":       {catalog.RecordFind{SubjectID: "work", Tests: []catalog.DocTest{is("a", "near", "x")}}, catalog.ErrInvalidRecord},
		"no test kind":       {catalog.RecordFind{SubjectID: "work", Tests: []catalog.DocTest{is("a", "", "x")}}, catalog.ErrInvalidRecord},
		"before not a time":  {catalog.RecordFind{SubjectID: "work", Tests: []catalog.DocTest{is("a", "before", "2026-03-01")}}, catalog.ErrInvalidRecord},
		"after not a time":   {catalog.RecordFind{SubjectID: "work", Tests: []catalog.DocTest{is("a", "after", "")}}, catalog.ErrInvalidRecord},
		"present with value": {catalog.RecordFind{SubjectID: "work", Tests: []catalog.DocTest{is("a", "present", "x")}}, catalog.ErrInvalidRecord},
		"absent with value":  {catalog.RecordFind{SubjectID: "work", Tests: []catalog.DocTest{is("a", "absent", "x")}}, catalog.ErrInvalidRecord},
		"bad cursor":         {catalog.RecordFind{SubjectID: "work", Cursor: "not-a-cursor"}, catalog.ErrInvalidRecord},
		"bad path":           {catalog.RecordFind{SubjectID: "work", Tests: []catalog.DocTest{is("a..b", "present", "")}}, catalog.ErrInvalidDocPath},
		"path with a quote":  {catalog.RecordFind{SubjectID: "work", Tests: []catalog.DocTest{is("a') OR 1=1 --", "present", "")}}, catalog.ErrInvalidDocPath},
		"empty path":         {catalog.RecordFind{SubjectID: "work", Tests: []catalog.DocTest{is("", "present", "")}}, catalog.ErrInvalidDocPath},
		"eleven tests":       {catalog.RecordFind{SubjectID: "work", Tests: many}, catalog.ErrInvalidDocPath},
	} {
		if _, err := cm.FindRecords(ctx, c.find); !errors.Is(err, c.want) {
			t.Fatalf("%s: err = %v, want %v", name, err, c.want)
		}
	}
}
