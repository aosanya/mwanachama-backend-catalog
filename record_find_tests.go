package mwanachamacatalog

import (
	"github.com/aosanya/mwanachama-backend-catalog/models"
	"gorm.io/gorm"
)

const emptyLooking = "('', '[]', '{}')"

func (m *catalogManager) narrowedByTests(q *gorm.DB, tests []models.DocTest) (*gorm.DB, error) {
	if len(tests) > models.MaxDocFilters {
		return nil, ErrInvalidDocPath
	}
	for _, t := range tests {
		if !(models.DocFilter{Path: t.Path}).Valid() {
			return nil, ErrInvalidDocPath
		}
	}
	for _, t := range tests {
		clause, arg, err := m.clauseFor(t)
		if err != nil {
			return nil, err
		}
		q = q.Where(clause, arg...)
	}
	return q, nil
}

func (m *catalogManager) clauseFor(t models.DocTest) (string, []any, error) {
	expr := docPathExpr(m.db, models.DocFilter{Path: t.Path})
	switch t.Is {
	case models.DocTestEquals:
		return m.textAt(t.Path) + " = ?", []any{t.Value}, nil
	case models.DocTestPresent, models.DocTestAbsent:
		if t.Value != "" {
			return "", nil, ErrInvalidRecord
		}
		if t.Is == models.DocTestPresent {
			return "(" + expr + " IS NOT NULL AND " + expr + " NOT IN " + emptyLooking + ")", nil, nil
		}
		return "(" + expr + " IS NULL OR " + expr + " IN " + emptyLooking + ")", nil, nil
	case models.DocTestBefore, models.DocTestAfter:
		at, ok := normalizedInstant(t.Value)
		if !ok {
			return "", nil, ErrInvalidRecord
		}
		compare := " < ?"
		if t.Is == models.DocTestAfter {
			compare = " > ?"
		}
		return m.instantShape(expr) + " AND " + expr + compare, []any{at}, nil
	}
	return "", nil, ErrInvalidRecord
}

func (m *catalogManager) instantShape(expr string) string {
	if m.db.Dialector.Name() == "postgres" {
		return expr + " ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$'"
	}
	return expr + " GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'"
}
