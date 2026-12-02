package mwanachamacatalog_test

import (
	"context"
	"errors"
	"testing"
	"time"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

func putAll(t *testing.T, cm catalog.CatalogManager, records ...catalog.Record) {
	t.Helper()
	for _, r := range records {
		if _, err := cm.PutRecord(context.Background(), r); err != nil {
			t.Fatalf("PutRecord(%+v): %v", r, err)
		}
	}
}

func scopesOf(records []catalog.Record) []string {
	out := make([]string, 0, len(records))
	for _, r := range records {
		out = append(out, r.HolderID+"/"+r.ScopeID)
	}
	return out
}

func TestListingOneHoldersRecordsMatchesTheHolderExactlyUnderOneSubject(t *testing.T) {
	cm, ctx := newManager(t)
	putAll(t, cm,
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w1", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w2", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "amina-2", ScopeID: "w1", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "ami", ScopeID: "w1", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "baraka", ScopeID: "w1", Doc: `{}`},
		catalog.Record{SubjectID: "s2", HolderID: "amina", ScopeID: "w1", Doc: `{}`},
	)
	got, err := cm.ListRecordsOfHolder(ctx, "s1", "amina", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ScopeID != "w1" || got[1].ScopeID != "w2" {
		t.Fatalf("records = %v", scopesOf(got))
	}
	for _, r := range got {
		if r.HolderID != "amina" || r.SubjectID != "s1" {
			t.Fatalf("a record of another holder or subject came back: %+v", r)
		}
	}
}

func TestListingOneHoldersRecordsCanNarrowToOneScopeExactly(t *testing.T) {
	cm, ctx := newManager(t)
	putAll(t, cm,
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w1", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "amina", ScopeID: "w10", Doc: `{}`},
		catalog.Record{SubjectID: "s1", HolderID: "baraka", ScopeID: "w1", Doc: `{}`},
	)
	got, err := cm.ListRecordsOfHolder(ctx, "s1", "amina", "w1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].HolderID != "amina" || got[0].ScopeID != "w1" {
		t.Fatalf("records = %v", scopesOf(got))
	}
}

func TestListingOneHoldersRecordsAnswersAnEmptyListForAHolderWithNone(t *testing.T) {
	cm, ctx := newManager(t)
	got, err := cm.ListRecordsOfHolder(ctx, "s1", "nobody", "")
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestListingOneHoldersRecordsRefusesABlankSubjectOrHolder(t *testing.T) {
	cm, ctx := newManager(t)
	for _, c := range [][2]string{{"", "amina"}, {"s1", ""}} {
		if _, err := cm.ListRecordsOfHolder(ctx, c[0], c[1], ""); !errors.Is(err, catalog.ErrInvalidRecord) {
			t.Fatalf("ListRecordsOfHolder(%q, %q) = %v, want ErrInvalidRecord", c[0], c[1], err)
		}
	}
}

func useTickingClock(cm catalog.CatalogManager) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ticks := 0
	cm.UseClock(func() string {
		ticks++
		return start.Add(time.Duration(ticks) * time.Second).Format(time.RFC3339)
	})
}
