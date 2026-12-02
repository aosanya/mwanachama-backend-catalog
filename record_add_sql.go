package mwanachamacatalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aosanya/mwanachama-backend-shared/spec"
)

const recordColumns = "subject_id, holder_id, scope_id, id, doc, changes, created_at, last_updated"

func (m *catalogManager) addStatement(dialect string, add RecordAdd) (string, []any, error) {
	at := m.now()
	fresh := map[string]int64{}
	for _, a := range add.Adds {
		fresh[a.Field] = a.Amount
	}
	doc, err := json.Marshal(fresh)
	if err != nil {
		return "", nil, err
	}
	table := `"` + m.st.Table(roleRecord) + `"`
	args := []any{add.SubjectID, add.HolderID, add.ScopeID, newID(), string(doc), changesWith("", at), at, at}
	for _, a := range add.Adds {
		args = append(args, a.Amount)
	}
	args = append(args, at, at)
	var b strings.Builder
	fmt.Fprintf(&b, "INSERT INTO %s (%s) VALUES (?, ?, ?, ?, ?, ?, ?, ?) ", table, recordColumns)
	fmt.Fprintf(&b, "ON CONFLICT (subject_id, holder_id, scope_id) DO UPDATE SET ")
	fmt.Fprintf(&b, "doc = %s, changes = %s, last_updated = ? ", addedDoc(dialect, table, add.Adds), appendedChange(dialect, table))
	fmt.Fprintf(&b, "WHERE %s RETURNING *", numberGuard(dialect, table, add.Adds))
	return b.String(), args, nil
}

func addedDoc(dialect, table string, adds []NumberAdd) string {
	column := table + ".doc"
	if dialect != "postgres" {
		parts := []string{column}
		for _, a := range adds {
			read := spec.DocPathExpr(column, a.Field, dialect)
			parts = append(parts, "'$."+a.Field+"'", "COALESCE("+read+", 0) + ?")
		}
		return "json_set(" + strings.Join(parts, ", ") + ")"
	}
	expr := column
	for _, a := range adds {
		read := "(" + spec.DocPathExpr(column, a.Field, dialect) + ")::numeric"
		expr = "jsonb_set(" + expr + ", '{" + a.Field + "}', to_jsonb(COALESCE(" + read + ", 0) + CAST(? AS bigint)))"
	}
	return expr
}

func appendedChange(dialect, table string) string {
	if dialect == "postgres" {
		return "COALESCE(" + table + ".changes, '[]'::jsonb) || to_jsonb(CAST(? AS text))"
	}
	return "json_insert(COALESCE(" + table + ".changes, '[]'), '$[#]', ?)"
}

func numberGuard(dialect, table string, adds []NumberAdd) string {
	column := table + ".doc"
	tests := make([]string, 0, len(adds))
	for _, a := range adds {
		if dialect == "postgres" {
			tests = append(tests, fmt.Sprintf("(%[1]s -> '%[2]s' IS NULL OR jsonb_typeof(%[1]s -> '%[2]s') = 'number')", column, a.Field))
			continue
		}
		kind := fmt.Sprintf("json_type(%s, '$.%s')", column, a.Field)
		tests = append(tests, fmt.Sprintf("(%[1]s IS NULL OR %[1]s IN ('integer', 'real'))", kind))
	}
	return strings.Join(tests, " AND ")
}
